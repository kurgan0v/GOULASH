// Package finder finds suppliers of a product in a region, reads their sites, checks them and ranks them, journaling every step.
package finder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"goulash/internal/apify"
	"goulash/internal/fetch"
	"goulash/internal/llm"
	"goulash/internal/storage"
	"goulash/internal/supplier"
	"goulash/internal/yandex"
)

// Maps finds organisations on 2GIS and Yandex Maps and estimates what a run cost.
type Maps interface {
	Search2GIS(ctx context.Context, s apify.Search) ([]apify.Place, float64, error)
	SearchYandex(ctx context.Context, s apify.Search) ([]apify.Place, float64, error)
}

// WebSearch searches the web.
type WebSearch interface {
	Search(ctx context.Context, q yandex.Query) ([]yandex.Result, error)
}

// Pages reads web pages as text.
type Pages interface {
	Text(ctx context.Context, url string) (fetch.Page, error)
}

// Model answers with JSON of a schema.
type Model interface {
	JSON(ctx context.Context, r llm.Request, out any) (llm.Usage, error)
}

// Register finds a company by its INN.
type Register interface {
	FindByINN(ctx context.Context, inn string) (*supplier.Company, error)
}

// Store records the progress, the journal and the outcome of a search.
type Store interface {
	SetProgress(ctx context.Context, id, stage string, found, checked int) error
	AddEvent(ctx context.Context, searchID, kind string, data any) error
	Finish(ctx context.Context, id string, ranked []supplier.Ranked, advice *supplier.Advice, costs storage.Costs) error
	Fail(ctx context.Context, id, code string, costs storage.Costs) error
}

// The stages of a search, in order; the interface names them.
const (
	StageDiscovering = "discovering"
	StageReading     = "reading_sites"
	StageAnalyzing   = "analyzing"
	StageChecking    = "checking_companies"
	StageRanking     = "ranking"
)

// The codes of a failed search; the interface explains them.
const (
	ErrorSourcesUnavailable = "sources_unavailable"
	ErrorAnalysisFailed     = "analysis_failed"
	ErrorTimeout            = "timeout"
	ErrorInterrupted        = "interrupted"
	ErrorInternal           = "internal"
)

// Limits of one search; each bounds a paid or slow step.
const (
	maps2GISItems     = 20
	mapsYandexItems   = 16
	webResults        = 50
	maxCandidates     = 45
	maxResults        = 25
	pagesPerCandidate = 3
	fetchParallel     = 8
	analyzeParallel   = 10
	registerParallel  = 4
	candidateDeadline = 60 * time.Second
)

// Finder runs searches.
type Finder struct {
	Maps     Maps
	Search   WebSearch
	Pages    Pages
	Model    Model
	Register Register
	Store    Store
	Logger   *slog.Logger
	Now      func() time.Time
	// RubPerUSD converts the price of the search engine, in roubles, into dollars.
	RubPerUSD float64
}

// run is one search being run.
type run struct {
	*Finder
	s       storage.Search
	log     *slog.Logger
	journal journal
	spent   *costs
}

// Run runs the search and records its outcome, failure included, in the store.
func (f *Finder) Run(ctx context.Context, s storage.Search) {
	log := f.Logger.With("search", s.ID)
	r := &run{Finder: f, s: s, log: log, journal: journal{store: f.Store, id: s.ID, log: log}, spent: &costs{}}
	ranked, advice, code, err := r.run(ctx)
	// The outcome is recorded even when ctx has ended, so a search never stays running.
	store, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	spent := r.spent.total()
	if err == nil {
		if err = f.Store.Finish(store, s.ID, ranked, advice, spent); err != nil {
			code = ErrorInternal
		}
	}
	if err != nil {
		log.Error("search failed", "code", code, "err", err, "cost_usd", spent.Total())
		r.journal.add(store, EventFailed, failedEvent{Code: code, Costs: spent})
		if err := f.Store.Fail(store, s.ID, code, spent); err != nil {
			log.Error("recording the failure", "err", err)
		}
		return
	}
	r.journal.add(store, EventDone, doneEvent{Suppliers: len(ranked), Costs: spent})
	log.Info("search done", "suppliers", len(ranked), "cost_usd", spent.Total())
}

func (r *run) stage(ctx context.Context, stage string, found, checked int) {
	r.journal.add(ctx, EventStage, stageEvent{Stage: stage})
	r.progress(ctx, stage, found, checked)
}

func (r *run) progress(ctx context.Context, stage string, found, checked int) {
	if err := r.Store.SetProgress(ctx, r.s.ID, stage, found, checked); err != nil {
		r.log.Warn("recording progress", "err", err)
	}
}

func (r *run) run(ctx context.Context) ([]supplier.Ranked, *supplier.Advice, string, error) {
	failure := func(code string, err error) ([]supplier.Ranked, *supplier.Advice, string, error) {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			code = ErrorTimeout
		case errors.Is(err, context.Canceled):
			code = ErrorInterrupted
		}
		return nil, nil, code, err
	}

	r.stage(ctx, StageDiscovering, 0, 0)
	candidates, err := r.discover(ctx)
	if err != nil {
		return failure(ErrorSourcesUnavailable, err)
	}
	r.stage(ctx, StageReading, len(candidates), 0)
	r.readSites(ctx, candidates)
	if ctx.Err() != nil {
		return failure(ErrorInternal, ctx.Err())
	}

	r.stage(ctx, StageAnalyzing, len(candidates), 0)
	cards, err := r.analyze(ctx, candidates)
	if err != nil {
		return failure(ErrorAnalysisFailed, err)
	}

	r.stage(ctx, StageChecking, len(candidates), len(candidates))
	r.checkCompanies(ctx, cards)
	if ctx.Err() != nil {
		return failure(ErrorInternal, ctx.Err())
	}

	r.stage(ctx, StageRanking, len(candidates), len(candidates))
	ranked := supplier.Rank(cards, r.Now())
	ranked = ranked[:min(len(ranked), maxResults)]
	return ranked, r.advise(ctx, ranked), "", nil
}

// discover asks the maps and the search engine at once, sorts the search results and mines the directories they found.
func (r *run) discover(ctx context.Context) ([]*candidate, error) {
	s := r.s
	p := r.makePlan(ctx)

	var (
		mu          sync.Mutex
		groups      = make([][]*candidate, 4)
		directories []*candidate
		failed      []error
	)
	report := func(source string, found int, cost float64, err error) {
		r.journal.add(ctx, EventSource, sourceEvent{Source: source, Found: found, Failed: err != nil, CostUSD: cost})
		if err == nil {
			return
		}
		r.log.Warn("source failed", "source", source, "err", err)
		mu.Lock()
		defer mu.Unlock()
		failed = append(failed, fmt.Errorf("%s: %w", source, err))
	}
	maps := func(source string, kind supplier.SourceKind, group int, search func(context.Context, apify.Search) ([]apify.Place, float64, error), items int) {
		places, cost, err := search(ctx, apify.Search{Queries: p.MapQueries, City: s.Region, MaxItems: items, PerQuery: max(1, items/len(p.MapQueries))})
		r.spent.maps(cost)
		for _, pl := range places {
			groups[group] = append(groups[group], fromPlace(pl, kind))
		}
		report(source, len(places), cost, err)
	}
	var wg sync.WaitGroup
	wg.Go(func() { maps(Source2GIS, supplier.Maps2GIS, 0, r.Maps.Search2GIS, maps2GISItems) })
	wg.Go(func() { maps(SourceYandex, supplier.YandexMaps, 1, r.Maps.SearchYandex, mapsYandexItems) })
	wg.Go(func() {
		results, cost, err := r.searchWeb(ctx, p.WebQueries)
		report(SourceWeb, len(results), cost, err)
		if err != nil {
			return
		}
		groups[2], directories = r.triage(ctx, results)
	})
	wg.Wait()
	if len(failed) == 3 {
		return nil, errors.Join(failed...)
	}

	groups[3] = r.mineDirectories(ctx, directories)
	found := 0
	for _, g := range groups {
		found += len(g)
	}
	all := collect(groups...)
	kept := all[:min(len(all), maxCandidates)]
	r.journal.add(ctx, EventMerged, mergedEvent{Found: found, Companies: len(all), Kept: len(kept)})
	return kept, nil
}

// searchWeb runs every query on the search engine and returns the results, one per site.
func (r *run) searchWeb(ctx context.Context, queries []string) ([]yandex.Result, float64, error) {
	var (
		mu      sync.Mutex
		results = make([][]yandex.Result, len(queries))
		errs    []error
		paid    int
	)
	region := yandex.RegionOf(r.s.Region)
	var wg sync.WaitGroup
	for i, q := range queries {
		wg.Go(func() {
			res, err := r.Search.Search(ctx, yandex.Query{Text: q, Region: region, PerPage: webResults})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				return
			}
			paid++
			results[i] = res
		})
	}
	wg.Wait()
	cost := float64(paid) * yandex.RequestRUB / r.RubPerUSD
	r.spent.web(cost)
	if len(errs) == len(queries) {
		return nil, cost, errors.Join(errs...)
	}
	seen := map[string]bool{}
	var out []yandex.Result
	for _, rs := range results {
		for _, res := range rs {
			d := strings.TrimPrefix(strings.ToLower(res.Domain), "www.")
			if d == "" || seen[d] || isJunk(d) {
				continue
			}
			seen[d] = true
			out = append(out, res)
		}
	}
	return out, cost, nil
}

// triage has the model sort the search results by their snippets into suppliers and directories, dropping the rest unread.
func (r *run) triage(ctx context.Context, results []yandex.Result) (suppliers, directories []*candidate) {
	kinds := make([]string, len(results))
	var cost float64
	for start := 0; start < len(results); start += triageBatch {
		batch := results[start:min(start+triageBatch, len(results))]
		var a triageAnswer
		usage, err := r.Model.JSON(ctx, triageRequest(r.s.Category, r.s.Region, batch), &a)
		r.spent.model(usage)
		cost += usage.Cost
		if err != nil {
			// Unsorted results are read as suppliers: the analysis drops what is not one, at the price of a few more answers.
			r.log.Warn("sorting search results", "err", err)
			for i := range batch {
				kinds[start+i] = resultSupplier
			}
			continue
		}
		copy(kinds[start:], a.kinds(len(batch)))
	}
	ev := triageEvent{Results: len(results), CostUSD: cost}
	for i, k := range kinds {
		if matches(strings.TrimPrefix(strings.ToLower(results[i].Domain), "www."), directorySites) {
			k = resultDirectory
		}
		switch {
		case k == resultSupplier && fromSERP(results[i]) != nil:
			suppliers = append(suppliers, fromSERP(results[i]))
			ev.Suppliers++
		case k == resultDirectory && len(directories) < maxDirectories && fromDirectoryResult(results[i]) != nil:
			directories = append(directories, fromDirectoryResult(results[i]))
			ev.Directories++
		default:
			ev.Dropped++
		}
	}
	r.journal.add(ctx, EventTriage, ev)
	return suppliers, directories
}

// mineDirectories reads the directory pages and turns the companies they list into candidates.
func (r *run) mineDirectories(ctx context.Context, directories []*candidate) []*candidate {
	var (
		mu  sync.Mutex
		out []*candidate
	)
	g, gctx := errgroup.WithContext(ctx)
	for _, d := range directories {
		g.Go(func() error {
			page, err := r.Pages.Text(gctx, d.found)
			if err != nil {
				r.log.Info("reading a directory", "url", d.found, "err", err)
				r.journal.add(gctx, EventDirectory, directoryEvent{Name: d.name, URL: d.found})
				return nil
			}
			d.pages[d.found] = page.Text
			var a directoryAnswer
			usage, err := r.Model.JSON(gctx, directoryRequest(d, r.s.Category, r.s.Region), &a)
			r.spent.model(usage)
			var listed []*candidate
			if err != nil {
				r.log.Warn("reading a directory", "url", d.found, "err", err)
			} else {
				listed = fromListing(d, a.Companies)
			}
			r.journal.add(gctx, EventDirectory, directoryEvent{Name: d.name, URL: d.found, Companies: len(listed), CostUSD: usage.Cost})
			mu.Lock()
			defer mu.Unlock()
			out = append(out, listed...)
			return nil
		})
	}
	_ = g.Wait()
	return out
}

// readSites reads the page the search found, the home page and the contacts page of every candidate with a site.
func (r *run) readSites(ctx context.Context, candidates []*candidate) {
	type job struct {
		c   *candidate
		url string
	}
	var jobs []job
	for _, c := range candidates {
		if c.website == "" {
			continue
		}
		urls := []string{c.found, c.website, strings.TrimSuffix(c.website, "/") + "/contacts"}
		n := 0
		for _, u := range urls {
			if u == "" || n == pagesPerCandidate || slices.ContainsFunc(jobs, func(j job) bool { return j.url == u }) {
				continue
			}
			if _, have := c.pages[u]; have {
				continue
			}
			jobs = append(jobs, job{c, u})
			n++
		}
	}
	var (
		mu   sync.Mutex
		read int
	)
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(fetchParallel)
	for _, j := range jobs {
		g.Go(func() error {
			page, err := r.Pages.Text(gctx, j.url)
			if err != nil || strings.TrimSpace(page.Text) == "" {
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			j.c.pages[j.url] = page.Text
			read++
			return nil
		})
	}
	_ = g.Wait()
	r.journal.add(ctx, EventSites, sitesEvent{Requested: len(jobs), Read: read})
}

// analyze has the model read every candidate; the search fails only when every answer does.
func (r *run) analyze(ctx context.Context, candidates []*candidate) ([]supplier.Card, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	var (
		mu      sync.Mutex
		cards   = make([]*supplier.Card, len(candidates))
		failed  int
		lastErr error
		checked int
	)
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(analyzeParallel)
	for i, c := range candidates {
		g.Go(func() error {
			cctx, cancel := context.WithTimeout(gctx, candidateDeadline)
			defer cancel()
			var e extraction
			usage, err := r.Model.JSON(cctx, extractRequest(c, r.s.Category, r.s.Region), &e)
			r.spent.model(usage)
			ev := candidateEvent{Name: c.name, Website: c.website, Sources: sourceKinds(c), Pages: len(c.pages), CostUSD: usage.Cost}
			var kept *supplier.Card
			switch {
			case err != nil:
				r.log.Warn("reading a candidate", "candidate", c.name, "err", err)
				ev.Verdict = VerdictFailed
			default:
				if card, ok := card(c, e); ok {
					kept = &card
					ev.Verdict = VerdictKept
					if card.CategoryFit == supplier.Likely {
						ev.Verdict = VerdictLikely
					}
				} else {
					ev.Verdict, ev.Reason = VerdictDropped, clean(e.Reason, maxShort)
				}
			}
			r.journal.add(gctx, EventCandidate, ev)

			mu.Lock()
			checked++
			n := checked
			cards[i] = kept
			if err != nil {
				failed++
				lastErr = err
			}
			mu.Unlock()
			r.progress(gctx, StageAnalyzing, len(candidates), n)
			return nil
		})
	}
	_ = g.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if failed == len(candidates) {
		return nil, fmt.Errorf("every answer of the model failed, the last: %w", lastErr)
	}
	var out []supplier.Card
	for _, c := range cards {
		if c != nil {
			out = append(out, *c)
		}
	}
	return out, nil
}

func sourceKinds(c *candidate) []string {
	var out []string
	for _, s := range c.sources {
		if k := string(s.Kind); !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// checkCompanies finds the companies with an INN in the register; one it cannot be asked about keeps no entry.
func (r *run) checkCompanies(ctx context.Context, cards []supplier.Card) {
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(registerParallel)
	for i := range cards {
		if cards[i].INN == "" {
			continue
		}
		g.Go(func() error {
			co, err := r.Register.FindByINN(gctx, cards[i].INN)
			if err != nil {
				r.log.Warn("checking a company", "err", err)
				return nil
			}
			ev := companyEvent{Name: cards[i].Name, INN: cards[i].INN, Status: "not_found"}
			if co != nil {
				ev.Status = string(co.Status)
				cards[i].Company = co
				cards[i].Sources = append(cards[i].Sources, supplier.Source{
					URL: "https://www.rusprofile.ru/search?query=" + cards[i].INN, Title: co.Name, Kind: supplier.Register,
				})
			}
			r.journal.add(gctx, EventCompany, ev)
			return nil
		})
	}
	_ = g.Wait()
}

// advise asks the model whom to contact first; without it the ranking still stands.
func (r *run) advise(ctx context.Context, ranked []supplier.Ranked) *supplier.Advice {
	if len(ranked) == 0 {
		return nil
	}
	var a supplier.Advice
	usage, err := r.Model.JSON(ctx, adviceRequest(ranked, r.s.Category, r.s.Region), &a)
	r.spent.model(usage)
	if err != nil {
		r.log.Warn("writing the advice", "err", err)
		return nil
	}
	return checkAdvice(a, len(ranked))
}

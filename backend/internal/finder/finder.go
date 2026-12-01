// Package finder runs a search for suppliers: it asks the maps and the web who supplies a
// category in a region, merges what they found into companies, reads their sites, has a model
// pull out the terms a buyer needs, checks the companies in the register, ranks them and writes
// a short advice on whom to contact first.
//
// Every value on a card comes from a source: the model only reads and sorts, and what it says
// about contacts and the INN is kept only when the sources contain it. Every step writes an
// event to the journal of the search, with what it found and what it cost.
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
	"goulash/internal/llm"
	"goulash/internal/storage"
	"goulash/internal/supplier"
	"goulash/internal/tavily"
)

// Maps finds organisations on 2GIS and Yandex Maps and estimates what a run cost.
type Maps interface {
	Search2GIS(ctx context.Context, s apify.Search) ([]apify.Place, float64, error)
	SearchYandex(ctx context.Context, s apify.Search) ([]apify.Place, float64, error)
}

// Web searches the web and reads pages, reporting the credits each call cost.
type Web interface {
	Search(ctx context.Context, s tavily.Search) ([]tavily.Result, float64, error)
	Extract(ctx context.Context, urls []string) ([]tavily.Page, float64, error)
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

// Limits of one search. They bound its cost: places are paid on the maps, pages on the web, and
// each candidate is one answer of the model.
const (
	maps2GISItems     = 20
	mapsYandexItems   = 16
	webResults        = 8
	maxCandidates     = 30
	maxResults        = 25
	analyzeParallel   = 6
	registerParallel  = 4
	maxExtractURLs    = 2 * tavily.MaxExtractURLs
	candidateDeadline = 60 * time.Second
)

// Finder runs searches.
type Finder struct {
	Maps     Maps
	Web      Web
	Model    Model
	Register Register
	Store    Store
	Logger   *slog.Logger
	Now      func() time.Time
}

// run is one search being run.
type run struct {
	*Finder
	s       storage.Search
	log     *slog.Logger
	journal journal
	spent   *costs
}

// Run runs the search and records its outcome; it does not return an error because the outcome,
// failure included, is in the store.
func (f *Finder) Run(ctx context.Context, s storage.Search) {
	log := f.Logger.With("search", s.ID)
	r := &run{Finder: f, s: s, log: log, journal: journal{store: f.Store, id: s.ID, log: log}, spent: &costs{}}
	ranked, advice, code, err := r.run(ctx)
	// The outcome is recorded even when ctx has ended: a search must not stay running forever.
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

// discover asks every source at once. A source that fails is logged and skipped; the search
// fails only when all of them do.
func (r *run) discover(ctx context.Context) ([]*candidate, error) {
	s := r.s
	mapQueries := []string{s.Category + " оптом", s.Category + " поставщик"}
	webQueries := []string{
		s.Category + " оптом от производителя " + s.Region,
		s.Category + " оптом поставщик " + s.Region + " прайс",
	}

	var (
		mu     sync.Mutex
		groups = make([][]*candidate, 3)
		failed []error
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
		places, cost, err := search(ctx, apify.Search{Queries: mapQueries, City: s.Region, MaxItems: items})
		r.spent.maps(cost)
		for _, p := range places {
			groups[group] = append(groups[group], fromPlace(p, kind))
		}
		report(source, len(places), cost, err)
	}
	var wg sync.WaitGroup
	wg.Go(func() { maps(Source2GIS, supplier.Maps2GIS, 0, r.Maps.Search2GIS, maps2GISItems) })
	wg.Go(func() { maps(SourceYandex, supplier.YandexMaps, 1, r.Maps.SearchYandex, mapsYandexItems) })
	wg.Go(func() {
		var (
			web     []*candidate
			errs    []error
			credits float64
		)
		for _, q := range webQueries {
			results, c, err := r.Web.Search(ctx, tavily.Search{Query: q, MaxResults: webResults, ExcludeDomains: notSuppliers})
			credits += c
			if err != nil {
				errs = append(errs, err)
				continue
			}
			for _, res := range results {
				web = append(web, fromPage(res))
			}
		}
		cost := credits * tavily.CreditUSD
		r.spent.web(cost)
		var err error
		if len(errs) == len(webQueries) {
			err = errors.Join(errs...)
		}
		groups[2] = web
		report(SourceWeb, len(web), cost, err)
	})
	wg.Wait()

	if len(failed) == len(groups) {
		return nil, errors.Join(failed...)
	}
	found := 0
	for _, g := range groups {
		found += len(g)
	}
	all := collect(groups...)
	kept := all[:min(len(all), maxCandidates)]
	r.journal.add(ctx, EventMerged, mergedEvent{Found: found, Companies: len(all), Kept: len(kept)})
	return kept, nil
}

// readSites reads the home and contacts pages of every candidate with a site. Tavily fetches
// them, so the service itself never requests an address that came from a source. Pages that
// cannot be read are skipped.
func (r *run) readSites(ctx context.Context, candidates []*candidate) {
	owner := map[string]*candidate{}
	var urls []string
	for _, c := range candidates {
		if c.website == "" {
			continue
		}
		for _, u := range []string{c.website, strings.TrimSuffix(c.website, "/") + "/contacts"} {
			if _, have := c.pages[u]; have || len(urls) == maxExtractURLs {
				continue
			}
			owner[u] = c
			urls = append(urls, u)
		}
	}
	var (
		mu      sync.Mutex
		read    int
		credits float64
	)
	g, gctx := errgroup.WithContext(ctx)
	for chunk := range chunks(urls, tavily.MaxExtractURLs) {
		g.Go(func() error {
			pages, c, err := r.Web.Extract(gctx, chunk)
			mu.Lock()
			defer mu.Unlock()
			credits += c
			if err != nil {
				r.log.Warn("reading sites", "err", err, "pages", len(chunk))
				return nil
			}
			for _, p := range pages {
				if c := owner[p.URL]; c != nil && strings.TrimSpace(p.RawContent) != "" {
					c.pages[p.URL] = p.RawContent
					read++
				}
			}
			return nil
		})
	}
	_ = g.Wait()
	cost := credits * tavily.CreditUSD
	r.spent.web(cost)
	r.journal.add(ctx, EventSites, sitesEvent{Requested: len(urls), Read: read, CostUSD: cost})
}

func chunks(s []string, size int) func(func([]string) bool) {
	return func(yield func([]string) bool) {
		for len(s) > 0 {
			n := min(size, len(s))
			if !yield(s[:n]) {
				return
			}
			s = s[n:]
		}
	}
}

// analyze has the model read every candidate. A candidate whose answer fails is dropped; the
// search fails only when every answer does, which means the model itself is unavailable.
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

// checkCompanies finds the companies with an INN in the register. A company the register cannot
// be asked about keeps no entry, which credits nothing.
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

// advise asks the model whom to contact first. Without an advice the ranking still stands, so
// a failure here is logged, not fatal.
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

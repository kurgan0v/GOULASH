// Package finder runs a search for suppliers: it asks the maps and the web who supplies a
// category in a region, merges what they found into companies, reads their sites, has a model
// pull out the terms a buyer needs, checks the companies in the register, ranks them and writes
// a short advice on whom to contact first.
//
// Every value on a card comes from a source: the model only reads and sorts, and what it says
// about contacts and the INN is kept only when the sources contain it.
package finder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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

// Maps finds organisations on 2GIS and Yandex Maps.
type Maps interface {
	Search2GIS(ctx context.Context, s apify.Search) ([]apify.Place, error)
	SearchYandex(ctx context.Context, s apify.Search) ([]apify.Place, error)
}

// Web searches the web and reads pages.
type Web interface {
	Search(ctx context.Context, s tavily.Search) ([]tavily.Result, error)
	Extract(ctx context.Context, urls []string) ([]tavily.Page, error)
}

// Model answers with JSON of a schema.
type Model interface {
	JSON(ctx context.Context, r llm.Request, out any) (llm.Usage, error)
}

// Register finds a company by its INN.
type Register interface {
	FindByINN(ctx context.Context, inn string) (*supplier.Company, error)
}

// Store records the progress and the outcome of a search.
type Store interface {
	SetProgress(ctx context.Context, id, stage string, found, checked int) error
	Finish(ctx context.Context, id string, ranked []supplier.Ranked, advice *supplier.Advice, costUSD float64) error
	Fail(ctx context.Context, id, code string, costUSD float64) error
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

// costs adds up what the model charged during one search.
type costs struct {
	mu  sync.Mutex
	usd float64
}

func (c *costs) add(u llm.Usage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.usd += u.Cost
}

func (c *costs) total() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.usd
}

// Run runs the search and records its outcome; it does not return an error because the outcome,
// failure included, is in the store.
func (f *Finder) Run(ctx context.Context, s storage.Search) {
	log := f.Logger.With("search", s.ID)
	spent := &costs{}
	ranked, advice, code, err := f.run(ctx, s, spent, log)
	// The outcome is recorded even when ctx has ended: a search must not stay running forever.
	store, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err != nil {
		log.Error("search failed", "code", code, "err", err, "cost_usd", spent.total())
		if err := f.Store.Fail(store, s.ID, code, spent.total()); err != nil {
			log.Error("recording the failure", "err", err)
		}
		return
	}
	if err := f.Store.Finish(store, s.ID, ranked, advice, spent.total()); err != nil {
		log.Error("recording the result", "err", err)
		if err := f.Store.Fail(store, s.ID, ErrorInternal, spent.total()); err != nil {
			log.Error("recording the failure", "err", err)
		}
		return
	}
	log.Info("search done", "suppliers", len(ranked), "cost_usd", spent.total())
}

func (f *Finder) progress(ctx context.Context, log *slog.Logger, id, stage string, found, checked int) {
	if err := f.Store.SetProgress(ctx, id, stage, found, checked); err != nil {
		log.Warn("recording progress", "err", err)
	}
}

func (f *Finder) run(ctx context.Context, s storage.Search, spent *costs, log *slog.Logger) ([]supplier.Ranked, *supplier.Advice, string, error) {
	failure := func(code string, err error) ([]supplier.Ranked, *supplier.Advice, string, error) {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			code = ErrorTimeout
		case errors.Is(err, context.Canceled):
			code = ErrorInterrupted
		}
		return nil, nil, code, err
	}

	f.progress(ctx, log, s.ID, StageDiscovering, 0, 0)
	candidates, err := f.discover(ctx, s, log)
	if err != nil {
		return failure(ErrorSourcesUnavailable, err)
	}
	f.progress(ctx, log, s.ID, StageReading, len(candidates), 0)
	f.readSites(ctx, candidates, log)
	if ctx.Err() != nil {
		return failure(ErrorInternal, ctx.Err())
	}

	f.progress(ctx, log, s.ID, StageAnalyzing, len(candidates), 0)
	cards, err := f.analyze(ctx, s, candidates, spent, log)
	if err != nil {
		return failure(ErrorAnalysisFailed, err)
	}

	f.progress(ctx, log, s.ID, StageChecking, len(candidates), len(candidates))
	f.checkCompanies(ctx, cards, log)
	if ctx.Err() != nil {
		return failure(ErrorInternal, ctx.Err())
	}

	f.progress(ctx, log, s.ID, StageRanking, len(candidates), len(candidates))
	ranked := supplier.Rank(cards, f.Now())
	ranked = ranked[:min(len(ranked), maxResults)]
	return ranked, f.advise(ctx, s, ranked, spent, log), "", nil
}

// discover asks every source at once. A source that fails is logged and skipped; the search
// fails only when all of them do.
func (f *Finder) discover(ctx context.Context, s storage.Search, log *slog.Logger) ([]*candidate, error) {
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
	fail := func(source string, err error) {
		mu.Lock()
		defer mu.Unlock()
		log.Warn("source failed", "source", source, "err", err)
		failed = append(failed, fmt.Errorf("%s: %w", source, err))
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		places, err := f.Maps.Search2GIS(ctx, apify.Search{Queries: mapQueries, City: s.Region, MaxItems: maps2GISItems})
		if err != nil {
			fail("2gis", err)
			return
		}
		for _, p := range places {
			groups[0] = append(groups[0], fromPlace(p, supplier.Maps2GIS))
		}
	})
	wg.Go(func() {
		places, err := f.Maps.SearchYandex(ctx, apify.Search{Queries: mapQueries, City: s.Region, MaxItems: mapsYandexItems})
		if err != nil {
			fail("yandex", err)
			return
		}
		for _, p := range places {
			groups[1] = append(groups[1], fromPlace(p, supplier.YandexMaps))
		}
	})
	wg.Go(func() {
		var web []*candidate
		var errs []error
		for _, q := range webQueries {
			results, err := f.Web.Search(ctx, tavily.Search{Query: q, MaxResults: webResults, ExcludeDomains: notSuppliers})
			if err != nil {
				errs = append(errs, err)
				continue
			}
			for _, r := range results {
				web = append(web, fromPage(r))
			}
		}
		if len(errs) == len(webQueries) {
			fail("web", errors.Join(errs...))
			return
		}
		groups[2] = web
	})
	wg.Wait()

	if len(failed) == len(groups) {
		return nil, errors.Join(failed...)
	}
	all := collect(groups...)
	return all[:min(len(all), maxCandidates)], nil
}

// readSites reads the home and contacts pages of every candidate with a site. Tavily fetches
// them, so the service itself never requests an address that came from a source. Pages that
// cannot be read are skipped.
func (f *Finder) readSites(ctx context.Context, candidates []*candidate, log *slog.Logger) {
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
	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	for chunk := range chunks(urls, tavily.MaxExtractURLs) {
		g.Go(func() error {
			pages, err := f.Web.Extract(gctx, chunk)
			if err != nil {
				log.Warn("reading sites", "err", err, "pages", len(chunk))
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			for _, p := range pages {
				if c := owner[p.URL]; c != nil && strings.TrimSpace(p.RawContent) != "" {
					c.pages[p.URL] = p.RawContent
				}
			}
			return nil
		})
	}
	_ = g.Wait()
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
func (f *Finder) analyze(ctx context.Context, s storage.Search, candidates []*candidate, spent *costs, log *slog.Logger) ([]supplier.Card, error) {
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
			usage, err := f.Model.JSON(cctx, extractRequest(c, s.Category, s.Region), &e)
			spent.add(usage)
			if err != nil {
				log.Warn("reading a candidate", "candidate", c.name, "err", err)
			}
			mu.Lock()
			checked++
			n := checked
			if err != nil {
				failed++
				lastErr = err
			} else if card, ok := card(c, e); ok {
				cards[i] = &card
			}
			mu.Unlock()
			f.progress(gctx, log, s.ID, StageAnalyzing, len(candidates), n)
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

// checkCompanies finds the companies with an INN in the register. A company the register cannot
// be asked about keeps no entry, which credits nothing.
func (f *Finder) checkCompanies(ctx context.Context, cards []supplier.Card, log *slog.Logger) {
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(registerParallel)
	for i := range cards {
		if cards[i].INN == "" {
			continue
		}
		g.Go(func() error {
			co, err := f.Register.FindByINN(gctx, cards[i].INN)
			if err != nil {
				log.Warn("checking a company", "err", err)
				return nil
			}
			if co != nil {
				cards[i].Company = co
				cards[i].Sources = append(cards[i].Sources, supplier.Source{
					URL: "https://www.rusprofile.ru/search?query=" + cards[i].INN, Title: co.Name, Kind: supplier.Register,
				})
			}
			return nil
		})
	}
	_ = g.Wait()
}

// advise asks the model whom to contact first. Without an advice the ranking still stands, so
// a failure here is logged, not fatal.
func (f *Finder) advise(ctx context.Context, s storage.Search, ranked []supplier.Ranked, spent *costs, log *slog.Logger) *supplier.Advice {
	if len(ranked) == 0 {
		return nil
	}
	var a supplier.Advice
	usage, err := f.Model.JSON(ctx, adviceRequest(ranked, s.Category, s.Region), &a)
	spent.add(usage)
	if err != nil {
		log.Warn("writing the advice", "err", err)
		return nil
	}
	return checkAdvice(a, len(ranked))
}

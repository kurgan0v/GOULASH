package finder

import (
	"context"
	"log/slog"
	"sync"

	"goulash/internal/llm"
	"goulash/internal/storage"
)

// The kinds of the events a search writes to its journal. The interface shows them as a live
// feed, and they tell afterwards why each candidate was kept or dropped. api/openapi.yaml
// describes their data.
const (
	EventStage     = "stage"
	EventPlan      = "plan"
	EventSource    = "source"
	EventTriage    = "triage"
	EventDirectory = "directory"
	EventMerged    = "merged"
	EventSites     = "sites"
	EventCandidate = "candidate"
	EventCompany   = "company"
	EventDone      = "done"
	EventFailed    = "failed"
)

// The sources of candidates, as the events name them.
const (
	Source2GIS   = "2gis"
	SourceYandex = "yandex_maps"
	SourceWeb    = "web"
)

// The verdicts on a candidate.
const (
	VerdictKept    = "kept"
	VerdictLikely  = "likely"
	VerdictDropped = "dropped"
	VerdictFailed  = "failed"
)

type stageEvent struct {
	Stage string `json:"stage"`
}

type planEvent struct {
	MapQueries []string `json:"map_queries"`
	WebQueries []string `json:"web_queries"`
	CostUSD    float64  `json:"cost_usd"`
}

type sourceEvent struct {
	Source  string  `json:"source"`
	Found   int     `json:"found"`
	Failed  bool    `json:"failed"`
	CostUSD float64 `json:"cost_usd"`
}

type triageEvent struct {
	Results     int     `json:"results"`
	Suppliers   int     `json:"suppliers"`
	Directories int     `json:"directories"`
	Dropped     int     `json:"dropped"`
	CostUSD     float64 `json:"cost_usd"`
}

type directoryEvent struct {
	Name      string  `json:"name"`
	URL       string  `json:"url"`
	Companies int     `json:"companies"`
	CostUSD   float64 `json:"cost_usd"`
}

type mergedEvent struct {
	// Found is how many entries the sources returned, Companies how many companies they are,
	// Kept how many of them the search reads.
	Found     int `json:"found"`
	Companies int `json:"companies"`
	Kept      int `json:"kept"`
}

type sitesEvent struct {
	Requested int     `json:"requested"`
	Read      int     `json:"read"`
	CostUSD   float64 `json:"cost_usd"`
}

type candidateEvent struct {
	Name    string   `json:"name"`
	Website string   `json:"website"`
	Sources []string `json:"sources"`
	// Pages is how many pages of the candidate's site the model read.
	Pages   int    `json:"pages"`
	Verdict string `json:"verdict"`
	// Reason is the model's short explanation of a dropped candidate.
	Reason  string  `json:"reason"`
	CostUSD float64 `json:"cost_usd"`
}

type companyEvent struct {
	Name   string `json:"name"`
	INN    string `json:"inn"`
	Status string `json:"status"`
}

type doneEvent struct {
	Suppliers int           `json:"suppliers"`
	Costs     storage.Costs `json:"costs"`
}

type failedEvent struct {
	Code  string        `json:"code"`
	Costs storage.Costs `json:"costs"`
}

// journal writes the events of one search. A failure to write one is logged, not fatal: the
// search itself matters more than its feed.
type journal struct {
	store Store
	id    string
	log   *slog.Logger
}

func (j journal) add(ctx context.Context, kind string, data any) {
	if err := j.store.AddEvent(context.WithoutCancel(ctx), j.id, kind, data); err != nil {
		j.log.Warn("recording an event", "kind", kind, "err", err)
	}
}

// costs adds up what one search cost by service.
type costs struct {
	mu sync.Mutex
	c  storage.Costs
}

func (c *costs) model(u llm.Usage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.c.ModelUSD += u.Cost
}

func (c *costs) maps(usd float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.c.MapsUSD += usd
}

func (c *costs) web(usd float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.c.WebUSD += usd
}

func (c *costs) total() storage.Costs {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.c
}

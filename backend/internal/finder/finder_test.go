package finder

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"goulash/internal/apify"
	"goulash/internal/fetch"
	"goulash/internal/llm"
	"goulash/internal/storage"
	"goulash/internal/supplier"
	"goulash/internal/yandex"
)

var errDown = errors.New("service down")

type fakeMaps struct {
	gis, yandex []apify.Place
	err         error
}

const placeCost = 0.01

func (m fakeMaps) Search2GIS(context.Context, apify.Search) ([]apify.Place, float64, error) {
	return m.gis, placeCost, m.err
}
func (m fakeMaps) SearchYandex(context.Context, apify.Search) ([]apify.Place, float64, error) {
	return m.yandex, placeCost, m.err
}

type fakeWeb struct {
	results []yandex.Result
	pages   map[string]string
	err     error
}

func (w fakeWeb) Search(context.Context, yandex.Query) ([]yandex.Result, error) {
	return w.results, w.err
}

func (w fakeWeb) Text(_ context.Context, url string) (fetch.Page, error) {
	if t, ok := w.pages[url]; ok {
		return fetch.Page{URL: url, Text: t}, nil
	}
	return fetch.Page{}, errors.New("not found")
}

// fakeModel answers about a candidate by the first line of the material that names it.
type fakeModel struct {
	answers map[string]extraction
	advice  supplier.Advice
	plan    *plan
	listing []listed
	err     error
}

// triageLine is a search result as the triage request lists it.
var triageLine = regexp.MustCompile(`(?m)^(\d+)\. (\S+) \|`)

func (m fakeModel) JSON(_ context.Context, r llm.Request, out any) (llm.Usage, error) {
	if m.err != nil {
		return llm.Usage{}, m.err
	}
	var v any = m.advice
	if r.Name == "plan" {
		v = plan{}
		if m.plan != nil {
			v = *m.plan
		}
	}
	if r.Name == "triage" {
		var a triageAnswer
		for _, m := range triageLine.FindAllStringSubmatch(r.User, -1) {
			n, _ := strconv.Atoi(m[1])
			kind := resultSupplier
			switch {
			case strings.Contains(m[2], "auchan"):
				kind = resultRetail
			}
			a.Items = append(a.Items, struct {
				N    int    `json:"n"`
				Type string `json:"type"`
			}{n, kind})
		}
		v = a
	}
	if r.Name == "directory" {
		v = directoryAnswer{Companies: m.listing}
	}
	if r.Name == "supplier" {
		v = extraction{Fit: "no", Reason: "розничный магазин"}
		for name, e := range m.answers {
			if strings.Contains(r.User, "- название: "+name+"\n") {
				v = e
			}
		}
	}
	b, _ := json.Marshal(v)
	return llm.Usage{Cost: 0.001}, json.Unmarshal(b, out)
}

type fakeRegister map[string]*supplier.Company

func (r fakeRegister) FindByINN(_ context.Context, inn string) (*supplier.Company, error) {
	return r[inn], nil
}

type fakeStore struct {
	mu     sync.Mutex
	stages []string
	events []recorded
	ranked []supplier.Ranked
	advice *supplier.Advice
	failed string
	costs  storage.Costs
}

type recorded struct {
	kind string
	data any
}

func (s *fakeStore) AddEvent(_ context.Context, _, kind string, data any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, recorded{kind, data})
	return nil
}

func (s *fakeStore) of(kind string) []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []any
	for _, e := range s.events {
		if e.kind == kind {
			out = append(out, e.data)
		}
	}
	return out
}

func (s *fakeStore) SetProgress(_ context.Context, _, stage string, _, _ int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.stages) == 0 || s.stages[len(s.stages)-1] != stage {
		s.stages = append(s.stages, stage)
	}
	return nil
}

func (s *fakeStore) Finish(_ context.Context, _ string, r []supplier.Ranked, a *supplier.Advice, c storage.Costs) error {
	s.ranked, s.advice, s.costs = r, a, c
	return nil
}

func (s *fakeStore) Fail(_ context.Context, _, code string, c storage.Costs) error {
	s.failed, s.costs = code, c
	return nil
}

const (
	goodName = "Сыроварня Казань"
	cafeName = "Кафе Сырник"
	goodINN  = "7707083893"
)

var search = storage.Search{ID: "s1", Category: "сыр", Region: "Казань"}

func newFinder(maps Maps, web fakeWeb, model Model) (*Finder, *fakeStore) {
	store := &fakeStore{}
	return &Finder{
		Maps: maps, Search: web, Pages: web, Model: model, Store: store, RubPerUSD: 80,
		Register: fakeRegister{goodINN: {Name: "ООО Сыроварня", Status: supplier.Active, RegisteredAt: time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)}},
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:      func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) },
	}, store
}

func goodSources() (fakeMaps, fakeWeb, fakeModel) {
	maps := fakeMaps{
		gis: []apify.Place{
			{Name: goodName, Phone: "+78432000000", Website: "https://syr-kazan.ru", Rating: 4.8, Reviews: 25, URL: "https://2gis.ru/kazan/firm/1"},
			{Name: cafeName, Phone: "+78432111111", URL: "https://2gis.ru/kazan/firm/2"},
		},
		yandex: []apify.Place{{Name: goodName, Phone: "+7 843 200-00-00", URL: "https://yandex.ru/maps/org/1/"}},
	}
	web := fakeWeb{
		results: []yandex.Result{
			{URL: "https://www.auchan.ru/syr", Domain: "www.auchan.ru", Title: "Сыр в Ашане"},
			{URL: "https://kazan.regtorg.ru/syr", Domain: "kazan.regtorg.ru", Title: "Сыр — 93 предложения в Казани"},
		},
		pages: map[string]string{
			"https://syr-kazan.ru/contacts": "ООО Сыроварня, ИНН " + goodINN + ". Почта opt@syr-kazan.ru. Заказ от 20 кг.",
			"https://kazan.regtorg.ru/syr":  "Поставщики сыра в Казани: Молочный двор (https://moldvor.ru) тел. 8 843 300-00-00",
		},
	}
	model := fakeModel{
		answers: map[string]extraction{goodName: {
			Fit: "exact", Kind: "manufacturer", ServesRegion: "yes", MinOrder: "от 20 кг",
			Certificates: []string{"ХАССП"}, INN: goodINN, Emails: []string{"opt@syr-kazan.ru", "made-up@syr-kazan.ru"},
		}},
		advice: supplier.Advice{Summary: "Начните с сыроварни", Picks: []supplier.Pick{{Position: 1, Why: "производитель"}, {Position: 7, Why: "нет такого"}}},
	}
	return maps, web, model
}

func TestRunFindsChecksAndRanksSuppliers(t *testing.T) {
	maps, web, model := goodSources()
	f, store := newFinder(maps, web, model)
	f.Run(t.Context(), search)

	if store.failed != "" {
		t.Fatalf("failed with %s", store.failed)
	}
	if len(store.ranked) != 1 {
		t.Fatalf("%d suppliers, want only the relevant one", len(store.ranked))
	}
	if want := 2 * yandex.RequestRUB / 80; math.Abs(store.costs.WebUSD-want) > 1e-9 {
		t.Errorf("web cost %v, want the two queries of the fallback plan", store.costs.WebUSD)
	}
	got := store.ranked[0]
	if got.Name != goodName || got.MinOrder != "от 20 кг" || got.Company == nil || got.Company.Status != supplier.Active {
		t.Errorf("card %+v", got.Card)
	}
	if len(got.Emails) != 1 || got.Emails[0] != "opt@syr-kazan.ru" {
		t.Errorf("emails %v", got.Emails)
	}
	if len(got.Sources) != 3 { // 2GIS, Yandex Maps, the register
		t.Errorf("sources %v", got.Sources)
	}
	if store.advice == nil || len(store.advice.Picks) != 1 {
		t.Errorf("advice %+v: a pick outside the list was kept", store.advice)
	}
	want := []string{StageDiscovering, StageReading, StageAnalyzing, StageChecking, StageRanking}
	if strings.Join(store.stages, ",") != strings.Join(want, ",") {
		t.Errorf("stages %v", store.stages)
	}
	if store.costs.ModelUSD <= 0 || store.costs.MapsUSD != 2*placeCost || store.costs.WebUSD <= 0 {
		t.Errorf("costs %+v: a service is missing", store.costs)
	}
}

func TestRunJournalsEveryStepAndEveryVerdict(t *testing.T) {
	maps, web, model := goodSources()
	f, store := newFinder(maps, web, model)
	f.Run(t.Context(), search)

	if n := len(store.of(EventSource)); n != 3 {
		t.Errorf("%d source events, want one per source", n)
	}
	verdicts := map[string]candidateEvent{}
	for _, e := range store.of(EventCandidate) {
		c := e.(candidateEvent)
		verdicts[c.Name] = c
	}
	if verdicts[goodName].Verdict != VerdictKept {
		t.Errorf("the supplier: %+v", verdicts[goodName])
	}
	if c := verdicts[cafeName]; c.Verdict != VerdictDropped || c.Reason != "розничный магазин" {
		t.Errorf("the cafe: %+v, want dropped with the model's reason", c)
	}
	if co := store.of(EventCompany); len(co) != 1 || co[0].(companyEvent).Status != string(supplier.Active) {
		t.Errorf("company events %v", co)
	}
	done := store.of(EventDone)
	if len(done) != 1 || done[0].(doneEvent).Suppliers != 1 || done[0].(doneEvent).Costs != store.costs {
		t.Errorf("done events %v", done)
	}
	if last := store.events[len(store.events)-1]; last.kind != EventDone {
		t.Errorf("the journal ends with %s", last.kind)
	}
}

func TestRunSurvivesOneSourceDown(t *testing.T) {
	_, web, model := goodSources()
	web.results = []yandex.Result{{URL: "https://syr-kazan.ru/opt", Domain: "syr-kazan.ru", Title: goodName, Snippet: "Сыр оптом"}}
	f, store := newFinder(fakeMaps{err: errDown}, web, model)
	f.Run(t.Context(), search)
	if store.failed != "" || len(store.ranked) != 1 {
		t.Errorf("failed %q, %d suppliers", store.failed, len(store.ranked))
	}
}

func TestRunFailsWhenEverySourceIsDown(t *testing.T) {
	_, _, model := goodSources()
	f, store := newFinder(fakeMaps{err: errDown}, fakeWeb{err: errDown}, model)
	f.Run(t.Context(), search)
	if store.failed != ErrorSourcesUnavailable {
		t.Errorf("failed %q", store.failed)
	}
	if f := store.of(EventFailed); len(f) != 1 || f[0].(failedEvent).Code != ErrorSourcesUnavailable {
		t.Errorf("failed events %v", f)
	}
}

func TestRunFailsWhenTheModelIsDown(t *testing.T) {
	maps, web, _ := goodSources()
	f, store := newFinder(maps, web, fakeModel{err: errDown})
	f.Run(t.Context(), search)
	if store.failed != ErrorAnalysisFailed {
		t.Errorf("failed %q", store.failed)
	}
}

func TestRunnerStopsSearchesWhenItsContextEnds(t *testing.T) {
	maps, web, model := goodSources()
	f, store := newFinder(maps, web, model)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := NewRunner(ctx, f, 1)
	r.Start(search)
	r.Wait()
	if store.failed != ErrorInterrupted {
		t.Errorf("failed %q, want %q", store.failed, ErrorInterrupted)
	}
}

func TestRunMinesDirectoriesAndDropsRetailUnread(t *testing.T) {
	maps, web, model := goodSources()
	const dairy = "Молочный двор"
	model.listing = []listed{
		{Name: dairy, Website: "https://moldvor.ru", Phone: "8 843 300-00-00"},
		{Name: "Выдуманная", Website: "https://made-up.ru", Phone: "8 843 999-99-99"},
	}
	model.answers[dairy] = extraction{Fit: "likely", Kind: "wholesaler", ServesRegion: "yes"}
	f, store := newFinder(maps, web, model)
	f.Run(t.Context(), search)

	tr := store.of(EventTriage)
	if len(tr) != 1 || tr[0].(triageEvent).Directories != 1 || tr[0].(triageEvent).Dropped != 1 {
		t.Errorf("triage %v", tr)
	}
	var found *supplier.Ranked
	for i := range store.ranked {
		if store.ranked[i].Name == dairy {
			found = &store.ranked[i]
		}
	}
	if found == nil {
		t.Fatalf("the listed company is not among %d suppliers", len(store.ranked))
	}
	if found.Website != "https://moldvor.ru" || len(found.Phones) != 1 || found.Sources[0].Kind != supplier.Directory {
		t.Errorf("listed card %+v", found.Card)
	}
	for _, e := range store.of(EventCandidate) {
		if c := e.(candidateEvent); c.Name == "Выдуманная" && c.Website != "" {
			t.Errorf("a site not written in the directory was kept: %+v", c)
		}
		if c := e.(candidateEvent); strings.Contains(c.Name, "Ашан") {
			t.Error("a retail result was read")
		}
	}
}

func TestTriageAnswerFailsClosed(t *testing.T) {
	var a triageAnswer
	_ = json.Unmarshal([]byte(`{"items":[{"n":1,"type":"supplier"},{"n":9,"type":"supplier"},{"n":2,"type":"hacked"}]}`), &a)
	if got := a.kinds(3); strings.Join(got, ",") != "supplier,other,other" {
		t.Errorf("kinds %v", got)
	}
}

func TestKnownDirectoriesAreMinedWhateverTheModelSays(t *testing.T) {
	maps, web, model := goodSources()
	model.listing = []listed{{Name: "Молочный двор", Website: "https://moldvor.ru", Phone: "8 843 300-00-00"}}
	f, store := newFinder(maps, web, model)
	f.Run(t.Context(), search)
	if d := store.of(EventDirectory); len(d) != 1 || d[0].(directoryEvent).Companies != 1 {
		t.Errorf("directory events %v", d)
	}
}

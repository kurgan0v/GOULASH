package httpapi

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"goulash/internal/storage"
)

// sse is what a stream sent until it ended or the reader stopped.
type sse struct {
	ids    []string
	events []map[string]any
	ended  bool
}

// readStream reads a stream until it ends or until want events arrived.
func readStream(t *testing.T, resp *http.Response, want int) sse {
	t.Helper()
	var out sse
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "event: end":
			out.ended = true
			return out
		case strings.HasPrefix(line, "id: "):
			out.ids = append(out.ids, strings.TrimPrefix(line, "id: "))
		case strings.HasPrefix(line, "data: "):
			var v map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &v); err != nil {
				t.Fatalf("data %q: %v", line, err)
			}
			out.events = append(out.events, v)
			if want > 0 && len(out.events) == want {
				return out
			}
		}
	}
	return out
}

func openStream(t *testing.T, srv *httptest.Server, path string, lastID string) *http.Response {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+path, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func streamEnv(t *testing.T) (*env, *httptest.Server, string) {
	t.Helper()
	e := newEnv(t, 100)
	id := decode[searchAnswer](t, e.client().do(http.MethodPost, "/api/searches", searchBody(uniqueCategory()))).Search.ID
	srv := httptest.NewServer(e.srv)
	t.Cleanup(srv.Close)
	return e, srv, id
}

func addEvents(t *testing.T, db *storage.DB, id string, stages ...string) {
	t.Helper()
	for _, s := range stages {
		if err := db.AddEvent(t.Context(), id, "stage", map[string]string{"stage": s}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStreamReplaysTheJournalAndFollowsTheSearch(t *testing.T) {
	e, srv, id := streamEnv(t)
	addEvents(t, e.db, id, "discovering", "reading_sites")

	resp := openStream(t, srv, "/api/searches/"+id+"/events", "")
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type %q", ct)
	}
	first := readStream(t, resp, 2)
	if len(first.events) != 2 || first.events[1]["kind"] != "stage" {
		t.Fatalf("replay %+v", first.events)
	}

	addEvents(t, e.db, id, "analyzing")
	if err := e.db.Finish(t.Context(), id, nil, nil, nil, storage.Costs{}); err != nil {
		t.Fatal(err)
	}
	rest := readStream(t, resp, 0)
	if len(rest.events) != 1 || !rest.ended {
		t.Errorf("after the replay: %d events, ended %v", len(rest.events), rest.ended)
	}
}

func TestStreamResumesAfterTheLastSeenEvent(t *testing.T) {
	e, srv, id := streamEnv(t)
	addEvents(t, e.db, id, "discovering", "reading_sites", "analyzing")
	if err := e.db.Finish(t.Context(), id, nil, nil, nil, storage.Costs{}); err != nil {
		t.Fatal(err)
	}
	all := readStream(t, openStream(t, srv, "/api/searches/"+id+"/events", ""), 0)
	if len(all.ids) != 3 || !all.ended {
		t.Fatalf("full replay %+v", all)
	}
	byQuery := readStream(t, openStream(t, srv, "/api/searches/"+id+"/events?after="+all.ids[0], ""), 0)
	byHeader := readStream(t, openStream(t, srv, "/api/searches/"+id+"/events", all.ids[1]), 0)
	if strings.Join(byQuery.ids, ",") != strings.Join(all.ids[1:], ",") {
		t.Errorf("after=%s gave %v", all.ids[0], byQuery.ids)
	}
	if strings.Join(byHeader.ids, ",") != all.ids[2] {
		t.Errorf("Last-Event-ID %s gave %v", all.ids[1], byHeader.ids)
	}
}

func TestStreamEventsMatchTheContract(t *testing.T) {
	e, srv, id := streamEnv(t)
	payloads := map[string]any{
		"stage":     map[string]any{"stage": "analyzing"},
		"source":    map[string]any{"source": "2gis", "found": 18, "failed": false, "cost_usd": 0.01},
		"merged":    map[string]any{"found": 30, "companies": 26, "kept": 26},
		"registry":  map[string]any{"okved": []string{"10.51", "46.33"}, "found": 76, "matched": 3, "shown": 10, "failed": false},
		"sites":     map[string]any{"requested": 40, "read": 31, "cost_usd": 0.05},
		"candidate": map[string]any{"name": "Сыроварня", "website": "", "sources": []string{"2gis"}, "pages": 2, "verdict": "dropped", "reason": "розничный магазин", "cost_usd": 0.001},
		"company":   map[string]any{"name": "Сыроварня", "inn": "7707083893", "status": "active", "found_by": "name", "revenue_rub": 75897000, "revenue_year": 2025},
		"done":      map[string]any{"suppliers": 4, "costs": map[string]any{"model_usd": 0.02, "maps_usd": 0.02, "web_usd": 0.05}},
	}
	for kind, data := range payloads {
		if err := e.db.AddEvent(t.Context(), id, kind, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.db.Finish(t.Context(), id, nil, nil, nil, storage.Costs{}); err != nil {
		t.Fatal(err)
	}
	got := readStream(t, openStream(t, srv, "/api/searches/"+id+"/events", ""), 0)
	schema := loadContract(t).Components.Schemas["SearchEvent"].Value
	for _, ev := range got.events {
		if err := schema.VisitJSON(ev, openapi3.EnableJSONSchema2020()); err != nil {
			t.Errorf("%v does not match the contract: %v", ev["kind"], err)
		}
	}
	if len(got.events) != len(payloads) {
		t.Errorf("%d events", len(got.events))
	}
}

func TestStreamRefusesBadRequests(t *testing.T) {
	_, srv, id := streamEnv(t)
	for path, status := range map[string]int{
		"/api/searches/00000000-0000-0000-0000-000000000000/events": http.StatusNotFound,
		"/api/searches/" + id + "/events?after=-1":                  http.StatusBadRequest,
		"/api/searches/" + id + "/events?after=x":                   http.StatusBadRequest,
	} {
		if resp := openStream(t, srv, path, ""); resp.StatusCode != status {
			t.Errorf("%s: %d, want %d", path, resp.StatusCode, status)
		}
	}
}

func TestStreamsAreLimitedPerAddress(t *testing.T) {
	_, srv, id := streamEnv(t)
	for range streamsPerIP {
		if resp := openStream(t, srv, "/api/searches/"+id+"/events", ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("stream refused: %d", resp.StatusCode)
		}
	}
	resp := openStream(t, srv, "/api/searches/"+id+"/events", "")
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
		t.Errorf("one stream too many: %d", resp.StatusCode)
	}
}

func TestStreamLimiterGivesSlotsBack(t *testing.T) {
	l := newStreamLimiter(1, 2)
	if !l.acquire("a") || l.acquire("a") {
		t.Fatal("the limit is not kept")
	}
	if !l.acquire("b") || l.acquire("c") {
		t.Fatal("the total limit is not kept")
	}
	l.release("b")
	l.release("a")
	if !l.acquire("a") || len(l.open) != 1 {
		t.Error("a released slot was not given back")
	}
	l.release("a")
	if len(l.open) != 0 {
		t.Error("an idle address stays in memory")
	}
}

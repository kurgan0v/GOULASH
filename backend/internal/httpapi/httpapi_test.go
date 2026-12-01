package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"goulash/internal/storage"
	"goulash/internal/storage/storagetest"
	"goulash/internal/supplier"
)

func TestMain(m *testing.M) { os.Exit(storagetest.Run(m)) }

type fakeRunner struct {
	mu      sync.Mutex
	started []storage.Search
}

func (r *fakeRunner) Start(s storage.Search) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.started = append(r.started, s)
}

func (r *fakeRunner) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.started)
}

// isolated keeps the counters of one test apart from the others in the shared database.
type isolated struct {
	*storage.DB
	prefix string
}

func (s isolated) Hit(ctx context.Context, key string, window time.Duration) (storage.Counter, error) {
	return s.DB.Hit(ctx, s.prefix+key, window)
}

func (s isolated) StartOrJoin(ctx context.Context, v storage.Visitor, queryKey, category, region string, freshSince time.Time,
	admit func(context.Context, storage.HitFunc) error) (storage.Search, bool, error) {
	return s.DB.StartOrJoin(ctx, v, queryKey, category, region, freshSince, func(ctx context.Context, hit storage.HitFunc) error {
		return admit(ctx, func(ctx context.Context, key string, window time.Duration) (storage.Counter, error) {
			return hit(ctx, s.prefix+key, window)
		})
	})
}

type env struct {
	t      *testing.T
	srv    *Server
	runner *fakeRunner
	db     *storage.DB
	ip     string
}

func newEnv(t *testing.T, budget int) *env {
	t.Helper()
	db := storagetest.DB(t)
	runner := &fakeRunner{}
	srv := New(Options{
		Store: isolated{DB: db, prefix: rand.Text() + ":"}, Runner: runner,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		CookieSecure: true, DailySearchBudget: budget,
	})
	return &env{t: t, srv: srv, runner: runner, db: db, ip: randomIP()}
}

func randomIP() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return netip.AddrFrom4([4]byte{10, b[1], b[2], b[3]}).String()
}

// client is a browser of a visitor: it keeps its cookie and calls from the same origin.
type client struct {
	e      *env
	cookie *http.Cookie
	ip     string
}

func (e *env) client() *client { return &client{e: e, ip: e.ip} }

func (c *client) do(method, path, body string, edit ...func(*http.Request)) *httptest.ResponseRecorder {
	c.e.t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.RemoteAddr = c.ip + ":40000"
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	for _, f := range edit {
		f(r)
	}
	w := httptest.NewRecorder()
	c.e.srv.ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		if ck.Name == cookieName {
			c.cookie = ck
		}
	}
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("answer %d %q: %v", w.Code, w.Body.String(), err)
	}
	return v
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	return decode[map[string]string](t, w)["error"]
}

func searchBody(category string) string {
	return fmt.Sprintf(`{"category":%q,"region":"Казань"}`, category)
}

func uniqueCategory() string { return "сыр " + strings.ToLower(rand.Text()[:8]) }

type searchAnswer struct {
	Search struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"search"`
}

func TestTheVisitorCookieIsPrivateAndStable(t *testing.T) {
	e := newEnv(t, 100)
	c := e.client()
	c.do(http.MethodGet, "/api/searches", "")
	ck := c.cookie
	if ck == nil || !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" {
		t.Fatalf("cookie %+v", ck)
	}
	if w := c.do(http.MethodGet, "/api/searches", ""); len(w.Result().Cookies()) != 0 {
		t.Error("a known visitor got a new cookie")
	}
	forged := &client{e: e, ip: e.ip, cookie: &http.Cookie{Name: cookieName, Value: "admin"}}
	forged.do(http.MethodGet, "/api/searches", "")
	if forged.cookie.Value == "admin" {
		t.Error("a malformed cookie was accepted")
	}
}

func TestStartSearchRunsANewSearchAndJoinsARunningOne(t *testing.T) {
	e := newEnv(t, 100)
	category := uniqueCategory()
	first := decode[searchAnswer](t, e.client().do(http.MethodPost, "/api/searches", searchBody(category)))
	second := decode[searchAnswer](t, e.client().do(http.MethodPost, "/api/searches", searchBody(" "+strings.ToUpper(category)+" ")))
	if first.Search.ID == "" || first.Search.ID != second.Search.ID || first.Search.Status != "running" {
		t.Errorf("first %+v, second %+v", first, second)
	}
	if e.runner.count() != 1 {
		t.Errorf("%d searches started, want one", e.runner.count())
	}
}

func TestStartSearchValidatesInput(t *testing.T) {
	e := newEnv(t, 100)
	c := e.client()
	cases := map[string]struct {
		body   string
		status int
		code   string
	}{
		"markup":         {`{"category":"<script>alert(1)</script>","region":"Казань"}`, 422, "invalid_category"},
		"too short":      {`{"category":"с","region":"Казань"}`, 422, "invalid_category"},
		"too long":       {`{"category":"` + strings.Repeat("сыр", 40) + `","region":"Казань"}`, 422, "invalid_category"},
		"only digits":    {`{"category":"1234","region":"Казань"}`, 422, "invalid_category"},
		"control":        {`{"category":"сыр\u0000","region":"Казань"}`, 422, "invalid_category"},
		"bad region":     {`{"category":"сыр","region":"{{region}}"}`, 422, "invalid_region"},
		"unknown field":  {`{"category":"сыр","region":"Казань","admin":true}`, 400, "invalid_request"},
		"not json":       {`category=сыр`, 400, "invalid_request"},
		"two values":     {`{"category":"сыр","region":"Казань"}{}`, 400, "invalid_request"},
		"body too large": {`{"category":"` + strings.Repeat("x", maxBody) + `","region":"Казань"}`, 413, "too_large"},
	}
	for name, tc := range cases {
		w := c.do(http.MethodPost, "/api/searches", tc.body)
		if w.Code != tc.status || errorCode(t, w) != tc.code {
			t.Errorf("%s: %d %s, want %d %s", name, w.Code, w.Body.String(), tc.status, tc.code)
		}
	}
	w := c.do(http.MethodPost, "/api/searches", searchBody("сыр"), func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") })
	if w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: %d", w.Code)
	}
	if e.runner.count() != 0 {
		t.Error("an invalid request started a search")
	}
}

func TestCrossOriginChangesAreRefused(t *testing.T) {
	e := newEnv(t, 100)
	w := e.client().do(http.MethodPost, "/api/searches", searchBody(uniqueCategory()), func(r *http.Request) {
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		r.Header.Set("Origin", "https://evil.example")
	})
	if w.Code != http.StatusForbidden || errorCode(t, w) != "cross_origin" {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	if e.runner.count() != 0 {
		t.Error("a cross-site request started a search")
	}
	if w := e.client().do(http.MethodGet, "/api/searches", "", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); w.Code != http.StatusOK {
		t.Errorf("a cross-site read: %d", w.Code)
	}
}

func TestPaidSearchesAreLimitedPerVisitor(t *testing.T) {
	e := newEnv(t, 100)
	c := e.client()
	for i := range paidPerVisitor.count {
		if w := c.do(http.MethodPost, "/api/searches", searchBody(uniqueCategory())); w.Code != http.StatusOK {
			t.Fatalf("search %d: %d %s", i+1, w.Code, w.Body.String())
		}
	}
	w := c.do(http.MethodPost, "/api/searches", searchBody(uniqueCategory()))
	if w.Code != http.StatusTooManyRequests || errorCode(t, w) != "rate_limited" || w.Header().Get("Retry-After") == "" {
		t.Fatalf("over the limit: %d %s, Retry-After %q", w.Code, w.Body.String(), w.Header().Get("Retry-After"))
	}
	if e.runner.count() != paidPerVisitor.count {
		t.Errorf("%d searches started", e.runner.count())
	}
	// Joining a search someone already pays for is still allowed.
	shared := uniqueCategory()
	e.client().do(http.MethodPost, "/api/searches", searchBody(shared), func(r *http.Request) { r.RemoteAddr = randomIP() + ":1" })
	if w := c.do(http.MethodPost, "/api/searches", searchBody(shared)); w.Code != http.StatusOK {
		t.Errorf("joining a running search over the limit: %d %s", w.Code, w.Body.String())
	}
}

func TestPaidSearchesAreLimitedPerAddressAcrossCookies(t *testing.T) {
	e := newEnv(t, 100)
	for i := range paidPerIP.count {
		if w := e.client().do(http.MethodPost, "/api/searches", searchBody(uniqueCategory())); w.Code != http.StatusOK {
			t.Fatalf("search %d: %d", i+1, w.Code)
		}
	}
	if w := e.client().do(http.MethodPost, "/api/searches", searchBody(uniqueCategory())); w.Code != http.StatusTooManyRequests {
		t.Errorf("a new cookie from the same address got %d", w.Code)
	}
}

func TestTheDailyBudgetStopsNewSearchesForEveryone(t *testing.T) {
	const budget = 2
	e := newEnv(t, budget)
	for range budget {
		e.ip = randomIP()
		if w := e.client().do(http.MethodPost, "/api/searches", searchBody(uniqueCategory())); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
	e.ip = randomIP()
	w := e.client().do(http.MethodPost, "/api/searches", searchBody(uniqueCategory()))
	if w.Code != http.StatusTooManyRequests || errorCode(t, w) != "daily_budget_exhausted" {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	if e.runner.count() != budget {
		t.Errorf("%d searches started", e.runner.count())
	}
}

func TestAllRequestsAreLimitedPerAddress(t *testing.T) {
	e := newEnv(t, 100)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	e.srv.api = newMemoryLimiter(apiRequests, func() time.Time { return now })
	c := e.client()
	for range apiRequests.count {
		c.do(http.MethodGet, "/api/searches", "")
	}
	if w := c.do(http.MethodGet, "/api/searches", ""); w.Code != http.StatusTooManyRequests {
		t.Errorf("over the limit: %d", w.Code)
	}
	other := &client{e: e, ip: randomIP()}
	if w := other.do(http.MethodGet, "/api/searches", ""); w.Code != http.StatusOK {
		t.Errorf("another address: %d", w.Code)
	}
	now = now.Add(apiRequests.window)
	if w := c.do(http.MethodGet, "/api/searches", ""); w.Code != http.StatusOK {
		t.Errorf("after the window: %d", w.Code)
	}
}

func TestMemoryLimiterUnderConcurrency(t *testing.T) {
	l := newMemoryLimiter(limit{name: "t", count: 50, window: time.Minute}, time.Now)
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		allowed int
	)
	for range 200 {
		wg.Go(func() {
			if l.allow("k") == nil {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if allowed != 50 {
		t.Errorf("%d allowed, want 50", allowed)
	}
}

func TestClientIP(t *testing.T) {
	proxy := []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}
	cases := []struct {
		name, remote, xff string
		trusted           []netip.Prefix
		want              string
	}{
		{"direct client ignores the header", "203.0.113.7:1", "1.2.3.4", nil, "203.0.113.7"},
		{"behind the proxy", "172.18.0.2:1", "198.51.100.9", proxy, "198.51.100.9"},
		{"a forged entry on the left", "172.18.0.2:1", "1.2.3.4, 198.51.100.9", proxy, "198.51.100.9"},
		{"two proxies", "172.18.0.2:1", "198.51.100.9, 172.18.0.3", proxy, "198.51.100.9"},
		{"garbage", "172.18.0.2:1", "not-an-ip", proxy, "172.18.0.2"},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r, c.trusted).String(); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if got := ipKey(netip.MustParseAddr("2001:db8:1:2::1")); got != "2001:db8:1::/48" {
		t.Errorf("IPv6 key %s", got)
	}
}

func finishedSearch(t *testing.T, e *env, c *client) (string, []string) {
	t.Helper()
	s := decode[searchAnswer](t, c.do(http.MethodPost, "/api/searches", searchBody(uniqueCategory())))
	ranked := []supplier.Ranked{
		supplier.Score(supplier.Card{Name: "Сыроварня", Phones: []string{"+78432000000"}, Website: "https://syr.ru",
			Sources: []supplier.Source{{URL: "https://2gis.ru/kazan/firm/1", Title: "Сыроварня", Kind: supplier.Maps2GIS}}}, time.Now()),
	}
	if err := e.db.Finish(t.Context(), s.Search.ID, ranked, nil, nil, storage.Costs{}); err != nil {
		t.Fatal(err)
	}
	got := decode[struct {
		Suppliers []struct {
			ID string `json:"id"`
		} `json:"suppliers"`
	}](t, c.do(http.MethodGet, "/api/searches/"+s.Search.ID, ""))
	var ids []string
	for _, s := range got.Suppliers {
		ids = append(ids, s.ID)
	}
	return s.Search.ID, ids
}

func TestShortlistIsPrivateToTheVisitor(t *testing.T) {
	e := newEnv(t, 100)
	me, other := e.client(), &client{e: e, ip: randomIP()}
	searchID, ids := finishedSearch(t, e, me)
	const note = "Позвонить Ивану"
	if w := me.do(http.MethodPut, "/api/shortlist/"+ids[0], `{"status":"contacted","note":"`+note+`"}`); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if body := other.do(http.MethodGet, "/api/searches/"+searchID, "").Body.String(); strings.Contains(body, note) {
		t.Error("another visitor sees the note on the search")
	}
	if body := other.do(http.MethodGet, "/api/shortlist", "").Body.String(); strings.Contains(body, note) {
		t.Error("another visitor sees the shortlist")
	}
	mine := me.do(http.MethodGet, "/api/shortlist", "")
	if !strings.Contains(mine.Body.String(), note) {
		t.Errorf("own shortlist %s", mine.Body.String())
	}
	if w := other.do(http.MethodDelete, "/api/shortlist/"+ids[0], ""); w.Code != http.StatusNoContent {
		t.Errorf("delete by another: %d", w.Code)
	}
	if !strings.Contains(me.do(http.MethodGet, "/api/shortlist", "").Body.String(), note) {
		t.Error("another visitor removed my entry")
	}
}

func TestShortlistValidation(t *testing.T) {
	e := newEnv(t, 100)
	c := e.client()
	_, ids := finishedSearch(t, e, c)
	cases := map[string]struct {
		path, body string
		status     int
	}{
		"bad status":   {"/api/shortlist/" + ids[0], `{"status":"hacked","note":""}`, 422},
		"long note":    {"/api/shortlist/" + ids[0], `{"status":"new","note":"` + strings.Repeat("я", storage.MaxNote+1) + `"}`, 422},
		"not a uuid":   {"/api/shortlist/1%20OR%201=1", `{"status":"new","note":""}`, 404},
		"unknown uuid": {"/api/shortlist/00000000-0000-0000-0000-000000000000", `{"status":"new","note":""}`, 404},
	}
	for name, tc := range cases {
		if w := c.do(http.MethodPut, tc.path, tc.body); w.Code != tc.status {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
}

type brokenStore struct{ Store }

func (brokenStore) History(context.Context, storage.Visitor, int) ([]storage.Search, error) {
	return nil, fmt.Errorf("connecting to postgres://goulash:secret-password@db/goulash: refused")
}

func TestErrorsCarryNoInternalDetails(t *testing.T) {
	e := newEnv(t, 100)
	e.srv.store = brokenStore{Store: e.srv.store}
	w := e.client().do(http.MethodGet, "/api/searches", "")
	if w.Code != http.StatusInternalServerError || w.Body.String() != "{\"error\":\"internal\"}\n" {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

func TestSecurityHeaders(t *testing.T) {
	e := newEnv(t, 100)
	w := e.client().do(http.MethodGet, "/api/searches", "")
	for h, want := range map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Cache-Control": "no-store", "Referrer-Policy": "no-referrer",
	} {
		if got := w.Header().Get(h); got != want {
			t.Errorf("%s = %q, want %q", h, got, want)
		}
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP %q", csp)
	}
}

func TestStaticFilesFallBackToTheApp(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(dir+"/index.html", []byte("<html>app</html>"), 0o600)
	_ = os.Mkdir(dir+"/assets", 0o700)
	_ = os.WriteFile(dir+"/assets/app-1.js", []byte("js"), 0o600)
	srv := New(Options{Store: isolated{DB: storagetest.DB(t)}, Runner: &fakeRunner{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), StaticDir: dir, DailySearchBudget: 1})
	for path, want := range map[string]string{"/searches/abc": "<html>app</html>", "/assets/app-1.js": "js", "/etc/passwd": "<html>app</html>"} {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Body.String() != want {
			t.Errorf("%s: %q", path, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/nothing", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown API path: %d", w.Code)
	}
}

func TestStaticFilesStayInsideTheirDirectory(t *testing.T) {
	parent := t.TempDir()
	dir := parent + "/site"
	_ = os.Mkdir(dir, 0o700)
	_ = os.WriteFile(dir+"/index.html", []byte("app"), 0o600)
	_ = os.WriteFile(parent+"/secret.txt", []byte("secret"), 0o600)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.URL.Path = "/../secret.txt"
	w := httptest.NewRecorder()
	staticFiles(dir).ServeHTTP(w, r)
	if strings.Contains(w.Body.String(), "secret") {
		t.Errorf("a file outside the directory was served: %q", w.Body.String())
	}
}

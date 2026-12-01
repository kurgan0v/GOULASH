// Package httpapi is the HTTP API of the service and, when configured, the server of its built
// web interface.
//
// The API is meant to be called from the same origin only: cross-origin requests that change
// something are refused, so another site cannot spend a visitor's searches or edit their notes.
// Every answer is JSON; an error is {"error": "<code>"} and never carries internal details.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"goulash/internal/storage"
)

// freshFor is how long a finished search answers the same query again instead of a new one.
const freshFor = 24 * time.Hour

// Store is the storage the API uses.
type Store interface {
	hitter
	Ping(ctx context.Context) error
	StartOrJoin(ctx context.Context, v storage.Visitor, queryKey, category, region string, freshSince time.Time,
		admit func(context.Context) error) (storage.Search, bool, error)
	GetSearch(ctx context.Context, id string) (storage.Search, error)
	History(ctx context.Context, v storage.Visitor, limit int) ([]storage.Search, error)
	Suppliers(ctx context.Context, v storage.Visitor, searchID string) ([]storage.Supplier, error)
	Save(ctx context.Context, v storage.Visitor, supplierID string, status storage.ShortlistStatus, note string) (storage.Saved, error)
	Unsave(ctx context.Context, v storage.Visitor, supplierID string) error
	Shortlist(ctx context.Context, v storage.Visitor, limit int) ([]storage.ShortlistItem, error)
	Events(ctx context.Context, searchID string, after int64, limit int) ([]storage.Event, error)
}

// Runner runs a new search in the background.
type Runner interface {
	Start(s storage.Search)
}

// Options configure a Server.
type Options struct {
	Store  Store
	Runner Runner
	Logger *slog.Logger
	// TrustedProxies are the networks whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
	// CookieSecure marks the visitor cookie Secure.
	CookieSecure bool
	// DailySearchBudget is how many new searches all visitors may start a day.
	DailySearchBudget int
	// StaticDir, when not empty, is the built web interface to serve.
	StaticDir string
	// Now is the clock; time.Now when nil.
	Now func() time.Time
}

// Server answers the API.
type Server struct {
	store   Store
	runner  Runner
	logger  *slog.Logger
	trusted []netip.Prefix
	daily   limit
	api     *memoryLimiter
	streams *streamLimiter
	now     func() time.Time
	handler http.Handler
}

// New builds the server.
func New(o Options) *Server {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	s := &Server{
		store: o.Store, runner: o.Runner, logger: o.Logger, trusted: o.TrustedProxies, now: now,
		api: newMemoryLimiter(apiRequests, now), streams: newStreamLimiter(streamsPerIP),
	}
	s.daily = paidDaily
	s.daily.count = o.DailySearchBudget

	api := http.NewServeMux()
	api.HandleFunc("GET /api/health", s.health)
	api.HandleFunc("POST /api/searches", s.startSearch)
	api.HandleFunc("GET /api/searches", s.listSearches)
	api.HandleFunc("GET /api/searches/{id}", s.getSearch)
	api.HandleFunc("GET /api/searches/{id}/events", s.streamEvents)
	api.HandleFunc("GET /api/shortlist", s.listShortlist)
	api.HandleFunc("PUT /api/shortlist/{id}", s.saveSupplier)
	api.HandleFunc("DELETE /api/shortlist/{id}", s.unsaveSupplier)
	api.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "not_found") })

	apiHandler := s.crossOrigin(s.limitAPI(withVisitor(o.CookieSecure, api)))

	root := http.NewServeMux()
	root.Handle("/api/", apiHandler)
	if o.StaticDir != "" {
		root.Handle("/", staticFiles(o.StaticDir))
	}
	s.handler = s.recoverPanics(securityHeaders(s.logRequests(root)))
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// crossOrigin refuses requests from other sites that change something. Browsers say where a
// request comes from in Sec-Fetch-Site and Origin; a request without either is not from a
// browser and has no visitor's cookie to abuse.
func (s *Server) crossOrigin(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "cross_origin")
	}))
	return protection.Handler(next)
}

func (s *Server) limitAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := s.api.allow(ipKey(clientIP(r, s.trusted))); err != nil {
			s.fail(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// securityHeaders forbid framing, sniffing and leaking addresses; the page may run only its own
// scripts and talk only to its own origin. Inline styles are allowed because the interface
// library sets them.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
			"img-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the flusher and deadlines of the connection.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// logRequests logs the API requests: method, path, status and time. Query strings and cookies are
// never logged.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		start := s.now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		s.logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status,
			"ms", s.now().Sub(start).Milliseconds(), "ip", clientIP(r, s.trusted).String())
	})
}

func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.logger.Error("panic in a handler", "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "internal")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// fail answers with the error's code; an unexpected error is logged and answered as internal.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if l, ok := errors.AsType[*errLimited](err); ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(l.after.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	switch {
	case errors.Is(err, errBudget):
		writeError(w, http.StatusTooManyRequests, "daily_budget_exhausted")
	case errors.Is(err, storage.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, context.Canceled):
		// The client went away; there is nobody to answer.
	default:
		s.logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

// staticFiles serves the built interface. A path that is not a file is a page of the interface,
// which routes in the browser, so it gets index.html. Hashed assets are cached for a year;
// index.html is checked every time so a release is picked up at once.
func staticFiles(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Clean("/" + r.URL.Path)
		if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(path))); err != nil || info.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		if strings.HasPrefix(path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

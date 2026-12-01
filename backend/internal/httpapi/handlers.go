package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"goulash/internal/storage"
)

// Fixed sizes of the lists the API returns.
const (
	historySize   = 30
	shortlistSize = 200
)

// startTimeout bounds starting a search, so no request can hold a database connection for long.
const startTimeout = 10 * time.Second

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type startRequest struct {
	Category string `json:"category"`
	Region   string `json:"region"`
}

func (s *Server) startSearch(w http.ResponseWriter, r *http.Request) {
	var in startRequest
	if !s.decode(w, r, &in) {
		return
	}
	category, ok := cleanField(in.Category, maxCategory)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "invalid_category")
		return
	}
	region, ok := cleanField(in.Region, maxRegion)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "invalid_region")
		return
	}
	ip := ipKey(clientIP(r, s.trusted))
	v := visitorOf(r)
	if err := check(r.Context(), s.store, searchRequests, ip); err != nil {
		s.fail(w, r, err)
		return
	}
	admit := func(ctx context.Context, hit storage.HitFunc) error {
		h := hitFunc(hit)
		if err := check(ctx, h, paidPerVisitor, visitorSubject(v)); err != nil {
			return err
		}
		if err := check(ctx, h, paidPerIP, ip); err != nil {
			return err
		}
		if err := check(ctx, h, s.daily, "all"); err != nil {
			if _, over := errors.AsType[*errLimited](err); over {
				return errBudget
			}
			return err
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), startTimeout)
	defer cancel()
	search, started, err := s.store.StartOrJoin(ctx, v, queryKey(category, region), category, region,
		s.now().Add(-freshFor), admit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if started {
		s.runner.Start(search)
	}
	writeJSON(w, http.StatusOK, map[string]any{"search": toSearch(search)})
}

func (s *Server) listSearches(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.History(r.Context(), visitorOf(r), historySize)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]searchJSON, 0, len(list))
	for _, it := range list {
		out = append(out, toSearch(it))
	}
	writeJSON(w, http.StatusOK, map[string]any{"searches": out})
}

func (s *Server) getSearch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	search, err := s.store.GetSearch(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.store.Suppliers(r.Context(), visitorOf(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]supplierJSON, 0, len(list))
	for _, it := range list {
		out = append(out, toSupplier(it))
	}
	writeJSON(w, http.StatusOK, map[string]any{"search": toSearch(search), "suppliers": out})
}

func (s *Server) listShortlist(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Shortlist(r.Context(), visitorOf(r), shortlistSize)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]shortlistItemJSON, 0, len(list))
	for _, it := range list {
		item := shortlistItemJSON{supplierJSON: toSupplier(it.Supplier)}
		item.Search.ID, item.Search.Category, item.Search.Region = it.SearchID, it.Category, it.Region
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

type saveRequest struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

func (s *Server) saveSupplier(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in saveRequest
	if !s.decode(w, r, &in) {
		return
	}
	status := storage.ShortlistStatus(in.Status)
	if !status.Valid() {
		writeError(w, http.StatusUnprocessableEntity, "invalid_status")
		return
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > storage.MaxNote || !utf8.ValidString(note) {
		writeError(w, http.StatusUnprocessableEntity, "invalid_note")
		return
	}
	saved, err := s.store.Save(r.Context(), visitorOf(r), id, status, note)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": toSaved(&saved)})
}

func (s *Server) unsaveSupplier(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err := s.store.Unsave(r.Context(), visitorOf(r), id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// maxBody is the largest request body: a note of 2000 characters fits many times over.
const maxBody = 16 << 10

// decode reads a JSON body into v, answering the request itself when it cannot.
func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_request")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	if dec.More() {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

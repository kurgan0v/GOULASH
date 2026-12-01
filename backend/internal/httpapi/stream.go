package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"goulash/internal/storage"
)

// Bounds of the event streams.
const (
	streamPoll      = 700 * time.Millisecond
	streamHeartbeat = 15 * time.Second
	streamMaxAge    = 6 * time.Minute
	streamsPerIP    = 3
	streamsTotal    = 200
	eventsPage      = 200
	streamRetryMS   = 2000
)

// streamLimiter caps the open streams of one address and of the whole service.
type streamLimiter struct {
	mu    sync.Mutex
	open  map[string]int
	total int
	max   int
	limit int
}

func newStreamLimiter(perKey, total int) *streamLimiter {
	return &streamLimiter{open: map[string]int{}, max: perKey, limit: total}
}

// acquire takes a stream slot of the address, false when all are taken.
func (l *streamLimiter) acquire(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open[key] >= l.max || l.total >= l.limit {
		return false
	}
	l.open[key]++
	l.total++
	return true
}

// release gives back a stream slot of the address.
func (l *streamLimiter) release(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total--
	if l.open[key]--; l.open[key] <= 0 {
		delete(l.open, key)
	}
}

type eventJSON struct {
	ID   int64           `json:"id"`
	Kind string          `json:"kind"`
	At   time.Time       `json:"at"`
	Data json.RawMessage `json:"data"`
}

// lastSeen is the id after which a stream resumes: the larger of ?after and Last-Event-ID.
func lastSeen(r *http.Request) (int64, bool) {
	var after int64
	for _, v := range []string{r.URL.Query().Get("after"), r.Header.Get("Last-Event-ID")} {
		if v == "" {
			continue
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return 0, false
		}
		after = max(after, n)
	}
	return after, true
}

// streamEvents sends the journal of a search as server-sent events and ends after the search does.
func (s *Server) streamEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	after, ok := lastSeen(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := s.store.GetSearch(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	ip := ipKey(clientIP(r, s.trusted))
	if !s.streams.acquire(ip) {
		s.fail(w, r, &errLimited{rule: "streams:ip", after: 5 * time.Second})
		return
	}
	defer s.streams.release(ip)

	ctx, cancel := context.WithTimeout(r.Context(), streamMaxAge)
	defer cancel()
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(streamMaxAge + time.Minute))

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "retry: %d\n\n", streamRetryMS)
	_ = rc.Flush()

	tick := time.NewTicker(streamPoll)
	defer tick.Stop()
	lastWrite := time.Now()
	for {
		events, err := s.store.Events(ctx, id, after, eventsPage)
		if err != nil {
			if ctx.Err() == nil {
				s.logger.Error("streaming events", "search", id, "err", err)
			}
			return
		}
		for _, e := range events {
			data, _ := json.Marshal(eventJSON{ID: e.ID, Kind: e.Kind, At: e.At, Data: e.Data})
			_, _ = fmt.Fprintf(w, "id: %d\ndata: %s\n\n", e.ID, data)
			after = e.ID
		}
		if len(events) > 0 {
			lastWrite = time.Now()
			if rc.Flush() != nil {
				return
			}
		}
		if len(events) == eventsPage {
			continue
		}
		if len(events) == 0 {
			search, err := s.store.GetSearch(ctx, id)
			if err != nil {
				return
			}
			if search.Status != storage.Running {
				_, _ = fmt.Fprint(w, "event: end\ndata: {}\n\n")
				_ = rc.Flush()
				return
			}
		}
		if time.Since(lastWrite) >= streamHeartbeat {
			_, _ = fmt.Fprint(w, ": ping\n\n")
			if rc.Flush() != nil {
				return
			}
			lastWrite = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

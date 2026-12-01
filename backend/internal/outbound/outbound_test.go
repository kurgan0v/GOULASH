package outbound

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestAllowedHostsArePinned(t *testing.T) {
	want := []string{"openrouter.ai", "searchapi.api.cloud.yandex.net", "api.apify.com", "suggestions.dadata.ru", "bo.nalog.gov.ru", "pb.nalog.ru"}
	if !slices.Equal(AllowedHosts, want) {
		t.Fatalf("AllowedHosts = %v; a new host is a decision about what leaves the service: update this test with it", AllowedHosts)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, body string, header http.Header) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: header}
}

func testClient(rt roundTripFunc) *Client {
	c := New("test", 5*time.Second)
	c.HTTP.Transport = Guard(rt)
	return c
}

func get(url string) func(context.Context) (*http.Request, error) {
	return func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	}
}

func TestGuardRefusesHostsOutsideTheAllowlist(t *testing.T) {
	var sent atomic.Int32
	c := testClient(func(*http.Request) (*http.Response, error) {
		sent.Add(1)
		return answer(200, "{}", nil), nil
	})
	for _, u := range []string{
		"https://169.254.169.254/latest/meta-data",
		"https://evil.example/",
		"http://api.apify.com/v2/acts",         // plain http
		"https://api.apify.com.evil.example/x", // look-alike
	} {
		if _, err := c.Do(t.Context(), get(u)); !errors.Is(err, ErrHostNotAllowed) {
			t.Errorf("%s: err = %v, want ErrHostNotAllowed", u, err)
		}
	}
	if sent.Load() != 0 {
		t.Errorf("%d requests left the service", sent.Load())
	}
}

func TestDoRetriesABusyServiceAndSucceeds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		c := testClient(func(*http.Request) (*http.Response, error) {
			if calls.Add(1) < 3 {
				return answer(http.StatusTooManyRequests, "slow down", http.Header{"Retry-After": {"2"}}), nil
			}
			return answer(200, `{"ok":true}`, nil), nil
		})
		start := time.Now()
		body, err := c.Do(t.Context(), get("https://api.apify.com/v2/acts"))
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != `{"ok":true}` || calls.Load() != 3 {
			t.Errorf("body %q after %d calls", body, calls.Load())
		}
		if waited := time.Since(start); waited < 4*time.Second {
			t.Errorf("waited %v, want at least the two Retry-After pauses", waited)
		}
	})
}

func TestDoDoesNotRetryAClientError(t *testing.T) {
	var calls atomic.Int32
	c := testClient(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return answer(http.StatusUnauthorized, `{"error":"bad key sk-secret"}`, nil), nil
	})
	_, err := c.Do(t.Context(), get("https://openrouter.ai/api/v1/chat/completions"))
	se, ok := errors.AsType[*StatusError](err)
	if !ok || se.Status != http.StatusUnauthorized {
		t.Fatalf("err = %v, want a 401 StatusError", err)
	}
	if calls.Load() != 1 {
		t.Errorf("a 401 was sent %d times", calls.Load())
	}
	if strings.Contains(err.Error(), "sk-secret") {
		t.Errorf("the error carries the answer body: %v", err)
	}
}

func TestDoErrorDoesNotQuoteTheURL(t *testing.T) {
	c := testClient(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection reset")
	})
	c.Attempts = 1
	_, err := c.Do(t.Context(), get("https://api.apify.com/v2/acts/x/runs?token=apify_api_secret"))
	if err == nil || strings.Contains(err.Error(), "apify_api_secret") {
		t.Fatalf("err = %v; it must fail without the token", err)
	}
}

func TestDoStopsWaitingWhenTheContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := testClient(func(*http.Request) (*http.Response, error) {
			return answer(http.StatusBadGateway, "", nil), nil
		})
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		defer cancel()
		if _, err := c.Do(ctx, get("https://openrouter.ai/x")); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want the deadline", err)
		}
	})
}

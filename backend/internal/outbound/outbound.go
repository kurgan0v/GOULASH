// Package outbound is the one way the service calls the outside world: the AI model, web search,
// scrapers and the company register.
//
// A call can only reach a host on the allowlist, so an address that came from a web page or a
// model can never make the service request it. A call has a deadline, retries a busy or failing
// service with a growing pause, reads at most a bounded body, and its errors carry the HTTP status
// but never the request, the key or the body of the answer, which may echo either.
package outbound

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// AllowedHosts are the only hosts the service calls. Adding one is a decision about what leaves
// the service, so a test pins this list.
var AllowedHosts = []string{
	"openrouter.ai",
	"searchapi.api.cloud.yandex.net",
	"api.apify.com",
	"suggestions.dadata.ru",
}

// ErrHostNotAllowed is returned for a request to a host outside AllowedHosts.
var ErrHostNotAllowed = errors.New("outbound: host is not on the allowlist")

// MaxBody is the largest answer read from a service. A page of search results with the text of
// the pages is about 1 MB; anything far larger is not an answer the service can use.
const MaxBody = 8 << 20

// StatusError is a call that ended with an HTTP status other than 2xx.
type StatusError struct {
	Service string
	Status  int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s answered HTTP %d", e.Service, e.Status)
}

// Retryable reports whether the status means the service is busy or failing for a while, so the
// same request may succeed later.
func (e *StatusError) Retryable() bool {
	return e.Status == http.StatusTooManyRequests || e.Status == http.StatusRequestTimeout || e.Status >= 500
}

// Client calls one service.
type Client struct {
	// Service names the service in errors and logs.
	Service string
	// HTTP sends the requests; New sets one whose transport enforces the allowlist.
	HTTP *http.Client
	// Attempts is how many times a request is sent at most.
	Attempts int
	// Pause is the wait before the second attempt; it doubles after each failure.
	Pause time.Duration
	// MaxPause caps a pause, including one the service asks for with Retry-After.
	MaxPause time.Duration
}

// New returns a client for service whose every attempt must finish within timeout.
func New(service string, timeout time.Duration) *Client {
	return &Client{
		Service:  service,
		HTTP:     &http.Client{Timeout: timeout, Transport: Guard(http.DefaultTransport)},
		Attempts: 3,
		Pause:    time.Second,
		MaxPause: 15 * time.Second,
	}
}

// Guard wraps next so that requests to hosts outside AllowedHosts fail without being sent.
func Guard(next http.RoundTripper) http.RoundTripper {
	return guard{next: next}
}

type guard struct{ next http.RoundTripper }

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || !slices.Contains(AllowedHosts, r.URL.Hostname()) {
		return nil, ErrHostNotAllowed
	}
	return g.next.RoundTrip(r)
}

// Do sends the request newRequest builds, retrying a busy or failing service, and returns the
// body of a 2xx answer. newRequest is called for every attempt, because a request body can be
// read only once.
func (c *Client) Do(ctx context.Context, newRequest func(ctx context.Context) (*http.Request, error)) ([]byte, error) {
	pause := c.Pause
	var last error
	for attempt := range c.Attempts {
		if attempt > 0 {
			wait := min(pause, c.MaxPause)
			if se, ok := errors.AsType[*retryAfterError](last); ok && se.after > 0 {
				wait = min(se.after, c.MaxPause)
			}
			// Jitter keeps parallel calls that failed together from retrying together.
			wait += time.Duration(rand.Int64N(int64(wait)/4 + 1))
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("%s: %w (last attempt: %w)", c.Service, ctx.Err(), last)
			case <-time.After(wait):
			}
			pause *= 2
		}
		body, err := c.once(ctx, newRequest)
		if err == nil {
			return body, nil
		}
		last = err
		if !retryable(err) || ctx.Err() != nil {
			break
		}
	}
	return nil, last
}

// retryAfterError is a retryable status whose answer said when to come back.
type retryAfterError struct {
	*StatusError
	after time.Duration
}

func (e *retryAfterError) Unwrap() error { return e.StatusError }

func retryable(err error) bool {
	if se, ok := errors.AsType[*StatusError](err); ok {
		return se.Retryable()
	}
	// A connection that failed or timed out is worth another attempt; a refused host is not.
	return !errors.Is(err, ErrHostNotAllowed) && !errors.Is(err, context.Canceled)
}

func (c *Client) once(ctx context.Context, newRequest func(ctx context.Context) (*http.Request, error)) ([]byte, error) {
	req, err := newRequest(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: building the request: %w", c.Service, err)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// The *url.Error of net/http quotes the URL, which for some services carries the key in
		// the query, so only the cause is kept.
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		return nil, fmt.Errorf("%s: %w", c.Service, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, MaxBody))
		se := &StatusError{Service: c.Service, Status: resp.StatusCode}
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 && se.Retryable() {
			return nil, &retryAfterError{StatusError: se, after: time.Duration(s) * time.Second}
		}
		return nil, se
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return nil, fmt.Errorf("%s: reading the answer: %w", c.Service, err)
	}
	if len(body) > MaxBody {
		return nil, fmt.Errorf("%s: the answer is larger than %d bytes", c.Service, MaxBody)
	}
	return body, nil
}

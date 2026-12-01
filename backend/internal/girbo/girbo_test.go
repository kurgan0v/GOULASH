package girbo

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"goulash/internal/outbound"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func client(t *testing.T, reply string) *Client {
	t.Helper()
	c := New()
	c.http.Attempts = 1
	c.http.HTTP.Transport = outbound.Guard(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("query") != "1660275719" {
			t.Errorf("query %q", r.URL.RawQuery)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
	}))
	return c
}

func TestRevenueOf(t *testing.T) {
	reply := `{"content":[{"id":9827483,"inn":"<strong>1660275719</strong>","bfo":{"period":"2025","gainSum":1696208}}]}`
	r, err := client(t, reply).RevenueOf(t.Context(), "1660275719")
	if err != nil || r == nil || r.RUB != 1_696_208_000 || r.Year != 2025 {
		t.Errorf("%+v, %v", r, err)
	}
}

func TestRevenueOfFailsClosed(t *testing.T) {
	for name, reply := range map[string]string{
		"no statements": `{"content":[{"inn":"1660275719","bfo":null}]}`,
		"another INN":   `{"content":[{"inn":"<strong>1660275710</strong>","bfo":{"period":"2025","gainSum":5}}]}`,
		"nothing found": `{"content":[]}`,
	} {
		if r, err := client(t, reply).RevenueOf(t.Context(), "1660275719"); err != nil || r != nil {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
	if _, err := client(t, `{"content":[{"inn":"1660275719","bfo":{"period":"год","gainSum":5}}]}`).RevenueOf(t.Context(), "1660275719"); err == nil {
		t.Error("an odd period was accepted")
	}
}

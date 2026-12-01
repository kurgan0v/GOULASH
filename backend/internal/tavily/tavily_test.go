package tavily

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"goulash/internal/config"
	"goulash/internal/outbound"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func client(t *testing.T, reply string, sent *map[string]any) *Client {
	t.Helper()
	c := New(config.NewSecret("tvly-test"))
	c.http.Attempts = 1
	c.http.HTTP.Transport = outbound.Guard(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer tvly-test" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(sent); err != nil {
			t.Error(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
	}))
	return c
}

func TestSearchAsksForRussianPagesWithText(t *testing.T) {
	var sent map[string]any
	c := client(t, `{"results":[{"url":"https://molprom.ru","title":"Молпром","content":"сыр оптом","raw_content":"# Молпром","score":0.9}]}`, &sent)
	got, credits, err := c.Search(t.Context(), Search{Query: "сыр оптом Казань", MaxResults: 10, ExcludeDomains: []string{"avito.ru"}})
	if err != nil {
		t.Fatal(err)
	}
	if credits != advancedSearchCredits {
		t.Errorf("credits %v without a usage in the answer", credits)
	}
	if len(got) != 1 || got[0].RawContent != "# Молпром" {
		t.Errorf("results = %+v", got)
	}
	if sent["include_usage"] != true || sent["country"] != "russia" || sent["include_raw_content"] != "markdown" || sent["query"] != "сыр оптом Казань" {
		t.Errorf("request = %v", sent)
	}
}

func TestExtractRefusesMoreThanTheLimit(t *testing.T) {
	c := New(config.NewSecret("tvly-test"))
	if _, _, err := c.Extract(t.Context(), make([]string, MaxExtractURLs+1)); err == nil {
		t.Error("Extract took more pages than Tavily accepts")
	}
}

func TestExtractReportsTheCreditsOfTheAnswer(t *testing.T) {
	var sent map[string]any
	c := client(t, `{"results":[{"url":"https://a.ru","raw_content":"x"}],"failed_results":[],"usage":{"credits":1}}`, &sent)
	pages, credits, err := c.Extract(t.Context(), []string{"https://a.ru", "https://b.ru"})
	if err != nil || len(pages) != 1 || credits != 1 {
		t.Errorf("pages %v, credits %v, %v", pages, credits, err)
	}
}

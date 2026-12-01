// Package tavily searches the web and reads pages through the Tavily API. Pages are fetched by
// Tavily, never by this service, so an address taken from a search result cannot make the service
// request a host of its own network.
package tavily

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"goulash/internal/config"
	"goulash/internal/outbound"
)

const (
	searchURL  = "https://api.tavily.com/search"
	extractURL = "https://api.tavily.com/extract"
	// MaxExtractURLs is the most pages one Extract request takes.
	MaxExtractURLs = 20
	// CreditUSD is the pay-as-you-go price of a credit.
	CreditUSD = 0.008
	// Credits charged when an answer does not report its usage: an advanced search costs 2, an
	// extract 1 for every 5 pages read.
	advancedSearchCredits = 2
	pagesPerExtractCredit = 5
)

type usage struct {
	Credits *float64 `json:"credits"`
}

// Client calls Tavily.
type Client struct {
	http *outbound.Client
	key  config.Secret
}

// New returns a client with the API key.
func New(key config.Secret) *Client {
	return &Client{http: outbound.New("tavily", 60*time.Second), key: key}
}

// Result is one page found.
type Result struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	// Content is the snippet that matched; RawContent is the text of the whole page in markdown,
	// empty when Tavily could not read it.
	Content    string  `json:"content"`
	RawContent string  `json:"raw_content"`
	Score      float64 `json:"score"`
}

// Search is one web search.
type Search struct {
	Query          string
	MaxResults     int
	ExcludeDomains []string
}

type searchBody struct {
	Query             string   `json:"query"`
	SearchDepth       string   `json:"search_depth"`
	MaxResults        int      `json:"max_results"`
	IncludeRawContent string   `json:"include_raw_content"`
	Country           string   `json:"country"`
	ExcludeDomains    []string `json:"exclude_domains,omitempty"`
	IncludeUsage      bool     `json:"include_usage"`
}

// Search finds pages in Russia for s.Query with the text of each page. It also returns the
// credits the search cost.
func (c *Client) Search(ctx context.Context, s Search) ([]Result, float64, error) {
	var out struct {
		Results []Result `json:"results"`
		Usage   usage    `json:"usage"`
	}
	err := c.post(ctx, searchURL, searchBody{
		Query:             s.Query,
		SearchDepth:       "advanced",
		MaxResults:        s.MaxResults,
		IncludeRawContent: "markdown",
		Country:           "russia",
		ExcludeDomains:    s.ExcludeDomains,
		IncludeUsage:      true,
	}, &out)
	if err != nil {
		return nil, 0, err
	}
	credits := float64(advancedSearchCredits)
	if out.Usage.Credits != nil {
		credits = *out.Usage.Credits
	}
	return out.Results, credits, nil
}

// Page is the text of one page.
type Page struct {
	URL        string `json:"url"`
	RawContent string `json:"raw_content"`
}

// Extract reads up to MaxExtractURLs pages and returns them with the credits it cost. Pages that
// could not be read are left out: a site that is down is not a reason to fail the others, and
// Tavily does not charge for it.
func (c *Client) Extract(ctx context.Context, urls []string) ([]Page, float64, error) {
	if len(urls) == 0 {
		return nil, 0, nil
	}
	if len(urls) > MaxExtractURLs {
		return nil, 0, fmt.Errorf("tavily: %d pages to extract, at most %d", len(urls), MaxExtractURLs)
	}
	var out struct {
		Results []Page `json:"results"`
		Usage   usage  `json:"usage"`
	}
	err := c.post(ctx, extractURL, map[string]any{
		"urls": urls, "format": "markdown", "extract_depth": "basic", "include_usage": true,
	}, &out)
	if err != nil {
		return nil, 0, err
	}
	credits := float64(len(out.Results)) / pagesPerExtractCredit
	if out.Usage.Credits != nil {
		credits = *out.Usage.Credits
	}
	return out.Results, credits, nil
}

func (c *Client) post(ctx context.Context, url string, in, out any) error {
	payload, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("tavily: encoding the request: %w", err)
	}
	raw, err := c.http.Do(ctx, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key.Reveal())
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("tavily: the answer is not the expected JSON: %w", err)
	}
	return nil
}

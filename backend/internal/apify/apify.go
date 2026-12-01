// Package apify runs scrapers of 2GIS and Yandex Maps on Apify and returns the organisations they
// found. A run is paid per place, so every run is capped in places and in dollars, and a failed
// run is not repeated.
package apify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"goulash/internal/config"
	"goulash/internal/outbound"
)

// The actors. Both answer within a minute for a few dozen places and charge per place returned.
const (
	actor2GIS   = "dami_studio~2gis-places-scraper"
	actorYandex = "dami_studio~yandex-maps-scraper"
)

// runTimeout is how long Apify may run an actor before giving up on it; the HTTP call waits a
// little longer for the answer.
const runTimeout = 150 * time.Second

// Client runs actors.
type Client struct {
	http *outbound.Client
	key  config.Secret
	// MaxChargeUSD caps what one run may cost.
	MaxChargeUSD float64
}

// New returns a client with the API token.
func New(key config.Secret) *Client {
	c := outbound.New("apify", runTimeout+30*time.Second)
	// A run is paid: an attempt that timed out may still have charged, so it is not repeated.
	c.Attempts = 1
	return &Client{http: c, key: key, MaxChargeUSD: 0.10}
}

// Search is what to look for on a map.
type Search struct {
	Queries  []string
	City     string
	MaxItems int
}

// Place is an organisation found on a map.
type Place struct {
	Name     string   `json:"name"`
	Category string   `json:"categoryPrimary"`
	Address  string   `json:"address"`
	FullAddr string   `json:"addressFull"`
	City     string   `json:"city"`
	Phone    string   `json:"phone"`
	Phones   []string `json:"phones"`
	Website  string   `json:"website"`
	Websites []string `json:"websites"`
	Email    string   `json:"email"`
	Emails   []string `json:"emails"`
	Rating   float64  `json:"rating"`
	Reviews  int      `json:"reviewCount"`
	URL      string   `json:"url"`
	// Status is "open" for a working organisation on Yandex Maps; 2GIS lists only working ones.
	Status string `json:"status"`
	// Advertiser is filled by Yandex Maps for an organisation that advertises, with its INN.
	Advertiser *Advertiser `json:"advertiser"`
}

// Advertiser is the legal entity that advertises an organisation on Yandex Maps.
type Advertiser struct {
	Name      string `json:"name"`
	TaxNumber string `json:"taxNumber"`
}

// Search2GIS finds organisations on 2GIS.
func (c *Client) Search2GIS(ctx context.Context, s Search) ([]Place, error) {
	return c.run(ctx, actor2GIS, s.MaxItems, map[string]any{
		"searchQueries": s.Queries, "city": s.City, "maxItems": s.MaxItems, "locale": "ru_RU",
	})
}

// SearchYandex finds organisations on Yandex Maps.
func (c *Client) SearchYandex(ctx context.Context, s Search) ([]Place, error) {
	return c.run(ctx, actorYandex, s.MaxItems, map[string]any{
		"searchQueries": s.Queries, "city": s.City, "maxItems": s.MaxItems, "language": "ru_RU",
	})
}

func (c *Client) run(ctx context.Context, actor string, maxItems int, input any) ([]Place, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("apify: encoding the input: %w", err)
	}
	q := url.Values{}
	q.Set("timeout", strconv.Itoa(int(runTimeout.Seconds())))
	q.Set("maxItems", strconv.Itoa(maxItems))
	q.Set("maxTotalChargeUsd", strconv.FormatFloat(c.MaxChargeUSD, 'f', 2, 64))
	q.Set("format", "json")
	q.Set("clean", "true")
	endpoint := "https://api.apify.com/v2/acts/" + actor + "/run-sync-get-dataset-items?" + q.Encode()

	raw, err := c.http.Do(ctx, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key.Reveal())
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	var places []Place
	if err := json.Unmarshal(raw, &places); err != nil {
		return nil, fmt.Errorf("apify %s: the dataset is not the expected JSON: %w", actor, err)
	}
	// A city the map does not know comes back as a row without a name; it is not a place.
	out := places[:0]
	for _, p := range places {
		if p.Name != "" && (p.Status == "" || p.Status == "open") {
			out = append(out, p)
		}
	}
	return out, nil
}

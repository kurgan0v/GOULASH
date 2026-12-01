// Package girbo reads the revenue of a company from the public financial statements of the Federal Tax Service (ГИР БО).
package girbo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"goulash/internal/outbound"
)

const search = "https://bo.nalog.gov.ru/advanced-search/organizations/search"

// Client calls ГИР БО, which needs no key.
type Client struct {
	http *outbound.Client
}

// New returns a client.
func New() *Client {
	return &Client{http: outbound.New("girbo", 10*time.Second)}
}

// Revenue is the revenue of a company for a year.
type Revenue struct {
	RUB  int64
	Year int
}

type answer struct {
	Content []struct {
		INN string `json:"inn"`
		BFO *struct {
			Period string `json:"period"`
			// GainSum is the revenue in thousands of roubles.
			GainSum *int64 `json:"gainSum"`
		} `json:"bfo"`
	} `json:"content"`
}

// RevenueOf returns the latest reported revenue of the company with the INN, or nil when it reported none.
func (c *Client) RevenueOf(ctx context.Context, inn string) (*Revenue, error) {
	u := search + "?" + url.Values{"query": {inn}, "page": {"0"}}.Encode()
	raw, err := c.http.Do(ctx, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; SupplierSearch/1.0)")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	var a answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("girbo: the answer is not the expected JSON: %w", err)
	}
	for _, c := range a.Content {
		// The INN comes wrapped in the highlight of the search.
		if strings.NewReplacer("<strong>", "", "</strong>", "").Replace(c.INN) != inn || c.BFO == nil || c.BFO.GainSum == nil {
			continue
		}
		year, err := strconv.Atoi(c.BFO.Period)
		if err != nil || *c.BFO.GainSum < 0 {
			return nil, fmt.Errorf("girbo: unexpected statement period %q or revenue", c.BFO.Period)
		}
		return &Revenue{RUB: *c.BFO.GainSum * 1000, Year: year}, nil
	}
	return nil, nil
}

// Package pbnalog lists working companies of a region by their activity codes in «Прозрачный бизнес» of the Federal Tax Service.
package pbnalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"goulash/internal/outbound"
)

const endpoint = "https://pb.nalog.ru/search-proc.json"

// Polling of a search, which the service prepares in the background.
const (
	pollEvery = 1500 * time.Millisecond
	pollFor   = 15 * time.Second
	pageSize  = 100
)

// ErrNotReady is a search the service did not prepare in time.
var ErrNotReady = errors.New("pbnalog: the search was not ready in time")

// ErrCaptcha is a search the service wants a captcha for.
var ErrCaptcha = errors.New("pbnalog: the service asks for a captcha")

// Client calls the service, which needs no key.
type Client struct {
	http *outbound.Client
}

// New returns a client.
func New() *Client {
	return &Client{http: outbound.New("pbnalog", 10*time.Second)}
}

// Company is a working legal entity of the register.
type Company struct {
	INN   string
	Name  string
	OKVED string
}

// Query selects companies: activity codes, the region and city by KLADR, and a minimum revenue in roubles.
type Query struct {
	OKVED      []string
	Region     string
	City       string
	MinRevenue int64
}

type row struct {
	INN   string `json:"inn"`
	Name  string `json:"namec"`
	OKVED string `json:"okved2"`
	State string `json:"sulst_ex"`
}

// Search returns up to a hundred working companies that match q, main or additional activity codes included.
func (c *Client) Search(ctx context.Context, q Query) ([]Company, error) {
	form := url.Values{
		"mode":              {"search-ul-ext"},
		"okvedUlExt":        {strings.Join(q.OKVED, ",")},
		"includeOkvedUlExt": {"1"},
		"regionUlExt":       {q.Region},
		"cityUlExt":         {q.City},
		"statusUlExt":       {"10"},
		"page":              {"1"},
		"pageSize":          {fmt.Sprint(pageSize)},
	}
	if q.MinRevenue > 0 {
		form.Set("revenueUlExt", fmt.Sprintf("%d;10000001", q.MinRevenue))
	}
	var started struct {
		ID              string `json:"id"`
		CaptchaRequired bool   `json:"captchaRequired"`
	}
	if err := c.post(ctx, form, &started); err != nil {
		return nil, err
	}
	if started.CaptchaRequired {
		return nil, ErrCaptcha
	}
	if started.ID == "" {
		return nil, errors.New("pbnalog: the search has no id")
	}
	deadline := time.NewTimer(pollFor)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, ErrNotReady
		case <-time.After(pollEvery):
		}
		var ready *struct {
			UL struct {
				Data []row `json:"data"`
			} `json:"ul"`
		}
		if err := c.post(ctx, url.Values{"id": {started.ID}, "method": {"get-response"}}, &ready); err != nil {
			return nil, err
		}
		if ready == nil {
			continue
		}
		var out []Company
		for _, r := range ready.UL.Data {
			// Status 10 is a working company; anything else is not offered as a supplier.
			if r.State == "10" && r.INN != "" && r.Name != "" {
				out = append(out, Company{INN: r.INN, Name: r.Name, OKVED: r.OKVED})
			}
		}
		return out, nil
	}
}

func (c *Client) post(ctx context.Context, form url.Values, out any) error {
	body := form.Encode()
	raw, err := c.http.Do(ctx, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; SupplierSearch/1.0)")
		return req, nil
	})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("pbnalog: the answer is not the expected JSON: %w", err)
	}
	return nil
}

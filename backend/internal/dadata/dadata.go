// Package dadata finds a company in the Russian register by its INN or name through DaData.
package dadata

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"goulash/internal/config"
	"goulash/internal/outbound"
	"goulash/internal/supplier"
)

const (
	findByID       = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/findById/party"
	suggestParty   = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/suggest/party"
	suggestAddress = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/suggest/address"
)

// Client calls DaData.
type Client struct {
	http *outbound.Client
	key  config.Secret
}

// New returns a client with the API key.
func New(key config.Secret) *Client {
	return &Client{http: outbound.New("dadata", 10*time.Second), key: key}
}

type party struct {
	Suggestions []suggestion `json:"suggestions"`
}

type suggestion struct {
	Value string `json:"value"`
	Data  struct {
		INN   string `json:"inn"`
		OKVED string `json:"okved"`
		State struct {
			Status string `json:"status"`
			// RegistrationDate is in milliseconds since the epoch.
			RegistrationDate *int64 `json:"registration_date"`
		} `json:"state"`
		Address *struct {
			Value string `json:"value"`
		} `json:"address"`
	} `json:"data"`
}

var statuses = map[string]supplier.CompanyStatus{
	"ACTIVE":       supplier.Active,
	"LIQUIDATING":  supplier.Liquidating,
	"LIQUIDATED":   supplier.Liquidated,
	"BANKRUPT":     supplier.Bankrupt,
	"REORGANIZING": supplier.Reorganized,
}

// FindByINN returns the head office of the company with the INN, or nil when the register has none.
func (c *Client) FindByINN(ctx context.Context, inn string) (*supplier.Company, error) {
	p, err := c.post(ctx, findByID, map[string]any{"query": inn, "branch_type": "MAIN"})
	if err != nil {
		return nil, err
	}
	for _, s := range p.Suggestions {
		if s.Data.INN == inn {
			return s.company()
		}
	}
	return nil, nil
}

// FindByName returns the one working company with this name and an address in the city, or nil when there is none or more than one.
func (c *Client) FindByName(ctx context.Context, name, city string) (*supplier.Company, error) {
	want := supplier.CompanyName(name)
	place := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(city)), "ё", "е")
	if want == "" || len([]rune(place)) < 3 {
		return nil, nil
	}
	p, err := c.post(ctx, suggestParty, map[string]any{"query": want, "count": 10, "status": []string{"ACTIVE"}})
	if err != nil {
		return nil, err
	}
	var found *supplier.Company
	for _, s := range p.Suggestions {
		if supplier.CompanyName(s.Value) != want || s.Data.Address == nil ||
			!strings.Contains(strings.ReplaceAll(strings.ToLower(s.Data.Address.Value), "ё", "е"), place) {
			continue
		}
		if found != nil {
			return nil, nil
		}
		co, err := s.company()
		if err != nil {
			return nil, err
		}
		if co.Status != supplier.Active {
			continue
		}
		found = co
	}
	return found, nil
}

func (s suggestion) company() (*supplier.Company, error) {
	status, ok := statuses[strings.ToUpper(s.Data.State.Status)]
	if !ok {
		return nil, fmt.Errorf("dadata: unknown company status %q", s.Data.State.Status)
	}
	co := &supplier.Company{Name: s.Value, INN: s.Data.INN, Status: status, OKVED: s.Data.OKVED}
	if d := s.Data.State.RegistrationDate; d != nil {
		co.RegisteredAt = time.UnixMilli(*d).UTC()
	}
	if s.Data.Address != nil {
		co.Address = s.Data.Address.Value
	}
	return co, nil
}

func (c *Client) post(ctx context.Context, url string, body any) (party, error) {
	raw, err := c.http.Do(ctx, c.request(url, body))
	if err != nil {
		return party{}, err
	}
	var p party
	if err := json.Unmarshal(raw, &p); err != nil {
		return party{}, fmt.Errorf("dadata: the answer is not the expected JSON: %w", err)
	}
	return p, nil
}

func (c *Client) request(url string, body any) func(context.Context) (*http.Request, error) {
	return func(ctx context.Context) (*http.Request, error) {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Token "+c.key.Reveal())
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		return req, nil
	}
}

// Place is a city with its KLADR codes.
type Place struct {
	// Region is the two-digit code of the region, like "16" for Tatarstan.
	Region string
	City   string
}

// City returns the KLADR codes of a city, or nil when DaData knows no such city.
func (c *Client) City(ctx context.Context, name string) (*Place, error) {
	raw, err := c.http.Do(ctx, c.request(suggestAddress, map[string]any{
		"query": name, "count": 1, "from_bound": map[string]string{"value": "city"}, "to_bound": map[string]string{"value": "city"},
	}))
	if err != nil {
		return nil, err
	}
	var a struct {
		Suggestions []struct {
			Data struct {
				RegionKLADR string `json:"region_kladr_id"`
				CityKLADR   string `json:"city_kladr_id"`
			} `json:"data"`
		} `json:"suggestions"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("dadata: the answer is not the expected JSON: %w", err)
	}
	if len(a.Suggestions) == 0 {
		return nil, nil
	}
	d := a.Suggestions[0].Data
	if len(d.RegionKLADR) != 13 || len(d.CityKLADR) != 13 {
		return nil, nil
	}
	return &Place{Region: d.RegionKLADR[:2], City: d.CityKLADR}, nil
}

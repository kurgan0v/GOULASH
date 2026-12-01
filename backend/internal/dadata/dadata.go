// Package dadata finds a company in the Russian register by its INN through DaData: whether it
// still works, when it was registered and what it does.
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

const findByID = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/findById/party"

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
	Suggestions []struct {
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
	} `json:"suggestions"`
}

var statuses = map[string]supplier.CompanyStatus{
	"ACTIVE":       supplier.Active,
	"LIQUIDATING":  supplier.Liquidating,
	"LIQUIDATED":   supplier.Liquidated,
	"BANKRUPT":     supplier.Bankrupt,
	"REORGANIZING": supplier.Reorganized,
}

// FindByINN returns the head office of the company with the INN, or nil when the register has
// none. A status the service does not know is an error rather than a guess.
func (c *Client) FindByINN(ctx context.Context, inn string) (*supplier.Company, error) {
	payload, err := json.Marshal(map[string]string{"query": inn, "branch_type": "MAIN"})
	if err != nil {
		return nil, err
	}
	raw, err := c.http.Do(ctx, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, findByID, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Token "+c.key.Reveal())
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	var p party
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("dadata: the answer is not the expected JSON: %w", err)
	}
	for _, s := range p.Suggestions {
		if s.Data.INN != inn {
			continue
		}
		status, ok := statuses[strings.ToUpper(s.Data.State.Status)]
		if !ok {
			return nil, fmt.Errorf("dadata: unknown company status %q", s.Data.State.Status)
		}
		co := &supplier.Company{Name: s.Value, Status: status, OKVED: s.Data.OKVED}
		if d := s.Data.State.RegistrationDate; d != nil {
			co.RegisteredAt = time.UnixMilli(*d).UTC()
		}
		if s.Data.Address != nil {
			co.Address = s.Data.Address.Value
		}
		return co, nil
	}
	return nil, nil
}

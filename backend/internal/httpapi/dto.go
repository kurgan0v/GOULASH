package httpapi

import (
	"time"

	"goulash/internal/storage"
	"goulash/internal/supplier"
)

// The JSON the API answers with.

type searchJSON struct {
	ID         string           `json:"id"`
	Category   string           `json:"category"`
	Region     string           `json:"region"`
	Status     string           `json:"status"`
	Stage      string           `json:"stage"`
	Found      int              `json:"found"`
	Checked    int              `json:"checked"`
	ErrorCode  *string          `json:"error_code"`
	Advice     *supplier.Advice `json:"advice"`
	Registry   []registryJSON   `json:"registry"`
	Costs      costsJSON        `json:"costs"`
	CreatedAt  time.Time        `json:"created_at"`
	FinishedAt *time.Time       `json:"finished_at"`
}

type registryJSON struct {
	Name    string       `json:"name"`
	INN     string       `json:"inn"`
	OKVED   string       `json:"okved"`
	Revenue *revenueJSON `json:"revenue"`
}

type costsJSON struct {
	storage.Costs
	TotalUSD float64 `json:"total_usd"`
}

func toSearch(s storage.Search) searchJSON {
	out := searchJSON{
		ID: s.ID, Category: s.Category, Region: s.Region, Status: string(s.Status), Stage: s.Stage,
		Found: s.Found, Checked: s.Checked, Advice: s.Advice, CreatedAt: s.CreatedAt, FinishedAt: s.FinishedAt,
		Costs:    costsJSON{Costs: s.Costs, TotalUSD: s.Costs.Total()},
		Registry: []registryJSON{},
	}
	for _, e := range s.Registry {
		r := registryJSON{Name: e.Name, INN: e.INN, OKVED: e.OKVED}
		if e.RevenueYear > 0 {
			r.Revenue = &revenueJSON{RUB: e.RevenueRUB, Year: e.RevenueYear}
		}
		out.Registry = append(out.Registry, r)
	}
	if s.ErrorCode != "" {
		out.ErrorCode = &s.ErrorCode
	}
	return out
}

type savedJSON struct {
	Status    string    `json:"status"`
	Note      string    `json:"note"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toSaved(s *storage.Saved) *savedJSON {
	if s == nil {
		return nil
	}
	return &savedJSON{Status: string(s.Status), Note: s.Note, UpdatedAt: s.UpdatedAt}
}

type companyJSON struct {
	Name         string       `json:"name"`
	INN          string       `json:"inn"`
	Revenue      *revenueJSON `json:"revenue"`
	Status       string       `json:"status"`
	RegisteredAt *time.Time   `json:"registered_at"`
	OKVED        string       `json:"okved"`
	Address      string       `json:"address"`
}

type revenueJSON struct {
	RUB  int64 `json:"rub"`
	Year int   `json:"year"`
}

type supplierJSON struct {
	ID           string            `json:"id"`
	Position     int               `json:"position"`
	Score        int               `json:"score"`
	Reasons      []supplier.Reason `json:"reasons"`
	Name         string            `json:"name"`
	Summary      string            `json:"summary"`
	Kind         string            `json:"kind"`
	CategoryFit  string            `json:"category_fit"`
	Products     []string          `json:"products"`
	Website      string            `json:"website"`
	Phones       []string          `json:"phones"`
	Emails       []string          `json:"emails"`
	Address      string            `json:"address"`
	INN          string            `json:"inn"`
	Regions      []string          `json:"regions"`
	ServesRegion string            `json:"serves_region"`
	MinOrder     string            `json:"min_order"`
	Price        string            `json:"price"`
	Certificates []string          `json:"certificates"`
	Delivery     string            `json:"delivery"`
	Rating       *supplier.Rating  `json:"rating"`
	Company      *companyJSON      `json:"company"`
	Sources      []supplier.Source `json:"sources"`
	Saved        *savedJSON        `json:"saved"`
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func toSupplier(s storage.Supplier) supplierJSON {
	out := supplierJSON{
		ID: s.ID, Position: s.Position, Score: s.Score, Reasons: orEmpty(s.Reasons),
		Name: s.Name, Summary: s.Summary, Kind: string(s.Kind), CategoryFit: string(s.CategoryFit), Products: orEmpty(s.Products),
		Website: s.Website, Phones: orEmpty(s.Phones), Emails: orEmpty(s.Emails), Address: s.Address, INN: s.INN,
		Regions: orEmpty(s.Regions), ServesRegion: string(s.ServesRegion), MinOrder: s.MinOrder, Price: s.Price,
		Certificates: orEmpty(s.Certificates), Delivery: s.Delivery, Rating: s.Rating,
		Sources: orEmpty(s.Sources), Saved: toSaved(s.Saved),
	}
	if c := s.Company; c != nil {
		out.Company = &companyJSON{Name: c.Name, INN: c.INN, Status: string(c.Status), OKVED: c.OKVED, Address: c.Address}
		if c.RevenueYear > 0 {
			out.Company.Revenue = &revenueJSON{RUB: c.RevenueRUB, Year: c.RevenueYear}
		}
		if !c.RegisteredAt.IsZero() {
			at := c.RegisteredAt
			out.Company.RegisteredAt = &at
		}
	}
	return out
}

type shortlistItemJSON struct {
	supplierJSON
	Search struct {
		ID       string `json:"id"`
		Category string `json:"category"`
		Region   string `json:"region"`
	} `json:"search"`
}

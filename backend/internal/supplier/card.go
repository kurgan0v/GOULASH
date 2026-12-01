package supplier

import "time"

// Kind is what a supplier does in the chain.
type Kind string

// The kinds of suppliers.
const (
	Manufacturer Kind = "manufacturer"
	Distributor  Kind = "distributor"
	Wholesaler   Kind = "wholesaler"
	Importer     Kind = "importer"
	UnknownKind  Kind = "unknown"
)

// Fit is an answer that the sources may not settle.
type Fit string

// The values of a Fit.
const (
	Yes     Fit = "yes"
	No      Fit = "no"
	Unknown Fit = "unknown"
)

// CategoryFit is how surely a supplier sells the searched product.
type CategoryFit string

// The values of a CategoryFit.
const (
	// Exact means the sources name the product.
	Exact CategoryFit = "exact"
	// Likely means the supplier deals in the group of the product but the sources do not name it.
	Likely CategoryFit = "likely"
)

// Card is everything the service collected about one supplier.
type Card struct {
	Name     string   `json:"name"`
	Summary  string   `json:"summary"`
	Kind     Kind     `json:"kind"`
	Products []string `json:"products"`
	// CategoryFit is whether the sources name the searched product.
	CategoryFit CategoryFit `json:"category_fit"`

	Website string   `json:"website"`
	Phones  []string `json:"phones"`
	Emails  []string `json:"emails"`
	Address string   `json:"address"`
	INN     string   `json:"inn"`

	// Regions are where the supplier says it works or delivers.
	Regions []string `json:"regions"`
	// ServesRegion is whether it works in the region of the search.
	ServesRegion Fit `json:"serves_region"`

	MinOrder     string   `json:"min_order"`
	Price        string   `json:"price"`
	Certificates []string `json:"certificates"`
	Delivery     string   `json:"delivery"`

	// Rating is from a map service, nil when there is none.
	Rating *Rating `json:"rating"`
	// Company is the register entry found by the INN, nil when there is none.
	Company *Company `json:"company"`

	// Sources are the pages the card was collected from.
	Sources []Source `json:"sources"`
}

// Rating is the rating of the supplier on a map service.
type Rating struct {
	Value   float64 `json:"value"`
	Reviews int     `json:"reviews"`
	Source  string  `json:"source"`
}

// CompanyStatus is the state of a company in the register.
type CompanyStatus string

// The states of a company. Only Active is a company one can sign a contract with.
const (
	Active      CompanyStatus = "active"
	Liquidating CompanyStatus = "liquidating"
	Liquidated  CompanyStatus = "liquidated"
	Bankrupt    CompanyStatus = "bankrupt"
	Reorganized CompanyStatus = "reorganizing"
)

// Company is the register entry of a supplier.
type Company struct {
	Name         string        `json:"name"`
	INN          string        `json:"inn"`
	Status       CompanyStatus `json:"status"`
	RegisteredAt time.Time     `json:"registered_at"`
	OKVED        string        `json:"okved"`
	Address      string        `json:"address"`
	// RevenueRUB is the revenue of RevenueYear from the financial statements, zero when there are none.
	RevenueRUB  int64 `json:"revenue_rub"`
	RevenueYear int   `json:"revenue_year"`
}

// SourceKind is where a source came from.
type SourceKind string

// The kinds of sources.
const (
	WebPage    SourceKind = "web"
	Maps2GIS   SourceKind = "2gis"
	YandexMaps SourceKind = "yandex_maps"
	Register   SourceKind = "register"
)

// Source is one page the card was collected from.
type Source struct {
	URL   string     `json:"url"`
	Title string     `json:"title"`
	Kind  SourceKind `json:"kind"`
}

// HasContacts reports whether the supplier can be reached by phone or email.
func (c Card) HasContacts() bool {
	return len(c.Phones) > 0 || len(c.Emails) > 0
}

// Advice is the short answer of the model to "whom should I contact first", written from the ranked cards of a search.
type Advice struct {
	Summary string `json:"summary"`
	Picks   []Pick `json:"picks"`
}

// Pick is one supplier the advice recommends, by its position in the ranking, starting at 1.
type Pick struct {
	Position int    `json:"position"`
	Why      string `json:"why"`
}

// RegistryEntry is a working company of the region with the activity codes of the product, known only from the register.
type RegistryEntry struct {
	Name        string `json:"name"`
	INN         string `json:"inn"`
	OKVED       string `json:"okved"`
	RevenueRUB  int64  `json:"revenue_rub"`
	RevenueYear int    `json:"revenue_year"`
}

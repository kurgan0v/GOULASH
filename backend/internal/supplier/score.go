package supplier

import (
	"cmp"
	"slices"
	"time"
)

// Reason is one rule that moved the score of a supplier. The interface turns its code into words.
type Reason struct {
	Code   string `json:"code"`
	Points int    `json:"points"`
}

// Ranked is a card with its score, from 0 to 100, and the reasons for it.
type Ranked struct {
	Card
	Score   int      `json:"score"`
	Reasons []Reason `json:"reasons"`
}

// The rules of the score, in the order the interface lists them.
const (
	pointsConfirmed     = 10
	pointsUnconfirmed   = -15
	pointsServesRegion  = 25
	pointsWrongRegion   = -30
	pointsPhone         = 10
	pointsEmail         = 5
	pointsWebsite       = 5
	pointsNoContacts    = -25
	pointsCertificates  = 10
	pointsMinOrder      = 8
	pointsPrice         = 8
	pointsDelivery      = 8
	pointsManufacturer  = 8
	pointsDistributor   = 5
	pointsEstablished   = 10
	pointsRevenue       = 5
	solidRevenueRUB     = 10_000_000
	pointsInactive      = -60
	pointsWellRated     = 5
	establishedAfter    = 3 * 365 * 24 * time.Hour
	wellRatedValue      = 4.5
	wellRatedMinReviews = 10
	maxScore, minScore  = 100, 0
	baseScore           = 10
)

// Score rates a card for a search made at now.
func Score(c Card, now time.Time) Ranked {
	var reasons []Reason
	add := func(code string, points int) { reasons = append(reasons, Reason{Code: code, Points: points}) }

	switch c.CategoryFit {
	case Exact:
		add("category_confirmed", pointsConfirmed)
	case Likely:
		add("category_unconfirmed", pointsUnconfirmed)
	}
	switch c.ServesRegion {
	case Yes:
		add("serves_region", pointsServesRegion)
	case No:
		add("wrong_region", pointsWrongRegion)
	}
	if c.Company != nil {
		switch {
		case c.Company.Status != Active:
			add("company_inactive", pointsInactive)
		case !c.Company.RegisteredAt.IsZero() && now.Sub(c.Company.RegisteredAt) >= establishedAfter:
			add("established_company", pointsEstablished)
		}
		if c.Company.Status == Active && c.Company.RevenueRUB >= solidRevenueRUB {
			add("solid_revenue", pointsRevenue)
		}
	}
	switch c.Kind {
	case Manufacturer:
		add("manufacturer", pointsManufacturer)
	case Distributor, Importer, Wholesaler:
		add("distributor", pointsDistributor)
	}
	if len(c.Phones) > 0 {
		add("has_phone", pointsPhone)
	}
	if len(c.Emails) > 0 {
		add("has_email", pointsEmail)
	}
	if !c.HasContacts() {
		add("no_contacts", pointsNoContacts)
	}
	if c.Website != "" {
		add("has_website", pointsWebsite)
	}
	if len(c.Certificates) > 0 {
		add("has_certificates", pointsCertificates)
	}
	if c.MinOrder != "" {
		add("has_min_order", pointsMinOrder)
	}
	if c.Price != "" {
		add("has_price", pointsPrice)
	}
	if c.Delivery != "" {
		add("has_delivery", pointsDelivery)
	}
	if c.Rating != nil && c.Rating.Value >= wellRatedValue && c.Rating.Reviews >= wellRatedMinReviews {
		add("well_rated", pointsWellRated)
	}

	score := baseScore
	for _, r := range reasons {
		score += r.Points
	}
	return Ranked{Card: c, Score: min(max(score, minScore), maxScore), Reasons: reasons}
}

// Rank scores the cards and orders them best first; equal scores keep the more complete card, then the name, so that the order does not change between two looks at one search.
func Rank(cards []Card, now time.Time) []Ranked {
	out := make([]Ranked, 0, len(cards))
	for _, c := range cards {
		out = append(out, Score(c, now))
	}
	slices.SortStableFunc(out, func(a, b Ranked) int {
		return cmp.Or(
			cmp.Compare(b.Score, a.Score),
			cmp.Compare(len(b.Reasons), len(a.Reasons)),
			cmp.Compare(a.Name, b.Name),
		)
	})
	return out
}

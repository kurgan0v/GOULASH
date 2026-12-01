package supplier

import (
	"slices"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func codes(r Ranked) []string {
	out := make([]string, 0, len(r.Reasons))
	for _, reason := range r.Reasons {
		out = append(out, reason.Code)
	}
	return out
}

func TestScoreRules(t *testing.T) {
	contacts := Card{Phones: []string{"+74951234567"}}
	cases := []struct {
		name   string
		card   Card
		code   string
		points int
	}{
		{"category named", Card{CategoryFit: Exact, Phones: contacts.Phones}, "category_confirmed", pointsConfirmed},
		{"category likely", Card{CategoryFit: Likely, Phones: contacts.Phones}, "category_unconfirmed", pointsUnconfirmed},
		{"serves region", Card{ServesRegion: Yes, Phones: contacts.Phones}, "serves_region", pointsServesRegion},
		{"wrong region", Card{ServesRegion: No, Phones: contacts.Phones}, "wrong_region", pointsWrongRegion},
		{"phone", contacts, "has_phone", pointsPhone},
		{"email", Card{Emails: []string{"a@b.ru"}}, "has_email", pointsEmail},
		{"no contacts", Card{Website: "https://a.ru"}, "no_contacts", pointsNoContacts},
		{"website", Card{Website: "https://a.ru", Phones: contacts.Phones}, "has_website", pointsWebsite},
		{"certificates", Card{Certificates: []string{"ХАССП"}, Phones: contacts.Phones}, "has_certificates", pointsCertificates},
		{"min order", Card{MinOrder: "от 50 кг", Phones: contacts.Phones}, "has_min_order", pointsMinOrder},
		{"price", Card{Price: "от 420 ₽/кг", Phones: contacts.Phones}, "has_price", pointsPrice},
		{"delivery", Card{Delivery: "своим транспортом", Phones: contacts.Phones}, "has_delivery", pointsDelivery},
		{"manufacturer", Card{Kind: Manufacturer, Phones: contacts.Phones}, "manufacturer", pointsManufacturer},
		{"importer", Card{Kind: Importer, Phones: contacts.Phones}, "distributor", pointsDistributor},
		{"established", Card{Company: &Company{Status: Active, RegisteredAt: now.AddDate(-5, 0, 0)}, Phones: contacts.Phones}, "established_company", pointsEstablished},
		{"revenue", Card{Company: &Company{Status: Active, RevenueRUB: 75_897_000}, Phones: contacts.Phones}, "solid_revenue", pointsRevenue},
		{"liquidated", Card{Company: &Company{Status: Liquidated, RegisteredAt: now.AddDate(-5, 0, 0)}, Phones: contacts.Phones}, "company_inactive", pointsInactive},
		{"well rated", Card{Rating: &Rating{Value: 4.8, Reviews: 40}, Phones: contacts.Phones}, "well_rated", pointsWellRated},
	}
	for _, c := range cases {
		got := Score(c.card, now)
		i := slices.IndexFunc(got.Reasons, func(r Reason) bool { return r.Code == c.code })
		if i < 0 || got.Reasons[i].Points != c.points {
			t.Errorf("%s: reasons %v, want %s with %d points", c.name, got.Reasons, c.code, c.points)
		}
	}
}

func TestScoreCreditsNothingTheSourcesDidNotShow(t *testing.T) {
	got := Score(Card{Name: "Ромашка", ServesRegion: Unknown, Kind: UnknownKind}, now)
	if want := []string{"no_contacts"}; !slices.Equal(codes(got), want) {
		t.Errorf("reasons %v, want %v", codes(got), want)
	}
	if got.Score != minScore {
		t.Errorf("an empty card scored %d", got.Score)
	}
	young := Score(Card{Company: &Company{Status: Active, RegisteredAt: now.AddDate(0, -6, 0)}, Phones: []string{"+74951234567"}}, now)
	if slices.Contains(codes(young), "established_company") {
		t.Error("a company of six months is credited as established")
	}
	few := Score(Card{Rating: &Rating{Value: 5, Reviews: 2}, Phones: []string{"+74951234567"}}, now)
	if slices.Contains(codes(few), "well_rated") {
		t.Error("two reviews are credited as a good rating")
	}
}

func TestScoreIsCappedAt100(t *testing.T) {
	full := Card{
		Kind: Manufacturer, CategoryFit: Exact, ServesRegion: Yes, Website: "https://a.ru",
		Phones: []string{"+74951234567"}, Emails: []string{"a@a.ru"},
		Certificates: []string{"ХАССП"}, MinOrder: "1 т", Price: "100 ₽", Delivery: "есть",
		Company: &Company{Status: Active, RegisteredAt: now.AddDate(-10, 0, 0)}, Rating: &Rating{Value: 5, Reviews: 100},
	}
	if got := Score(full, now).Score; got != maxScore {
		t.Errorf("score %d, want %d", got, maxScore)
	}
}

func TestRankPutsAnInactiveCompanyBelowAnUnknownOne(t *testing.T) {
	phones := []string{"+74951234567"}
	ranked := Rank([]Card{
		{Name: "Закрыта", ServesRegion: Yes, Phones: phones, Certificates: []string{"ХАССП"}, Company: &Company{Status: Liquidated}},
		{Name: "Новая", ServesRegion: Yes, Phones: phones},
	}, now)
	if ranked[0].Name != "Новая" {
		t.Errorf("order %s, %s", ranked[0].Name, ranked[1].Name)
	}
}

func TestAConfirmedSupplierRanksAboveALikelyOne(t *testing.T) {
	phones := []string{"+74951234567"}
	ranked := Rank([]Card{
		{Name: "Молочный опт", CategoryFit: Likely, ServesRegion: Yes, Phones: phones},
		{Name: "Сыроварня", CategoryFit: Exact, ServesRegion: Yes, Phones: phones},
	}, now)
	if ranked[0].Name != "Сыроварня" {
		t.Errorf("order %s, %s", ranked[0].Name, ranked[1].Name)
	}
}

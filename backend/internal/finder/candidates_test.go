package finder

import (
	"testing"

	"goulash/internal/apify"
	"goulash/internal/supplier"
	"goulash/internal/yandex"
)

const (
	phone     = "+78432000000"
	phoneText = "8 (843) 200-00-00"
	site      = "https://www.syr-kazan.ru"
)

func TestCollectMergesOneCompanyFromEverySource(t *testing.T) {
	gis := fromPlace(apify.Place{
		Name: "Сыроварня Казань", Phones: []string{phoneText}, Websites: []string{"https://vk.com/syr", site},
		Rating: 4.7, Reviews: 30, URL: "https://2gis.ru/kazan/firm/1",
	}, supplier.Maps2GIS)
	ymaps := fromPlace(apify.Place{
		Name: "Сыроварня", Phone: phone, URL: "https://yandex.ru/maps/org/1/",
		Advertiser: &apify.Advertiser{TaxNumber: "7707083893"},
	}, supplier.YandexMaps)
	web := fromSERP(yandex.Result{URL: site + "/opt", Domain: "www.syr-kazan.ru", Title: "Сыр оптом от производителя!", Snippet: "Цены от 450 ₽/кг"})

	got := collect([]*candidate{gis}, []*candidate{ymaps}, []*candidate{web})
	if len(got) != 1 {
		t.Fatalf("%d companies, want one", len(got))
	}
	c := got[0]
	if c.name != "Сыроварня Казань" || c.website != "https://www.syr-kazan.ru" || c.domain != "syr-kazan.ru" {
		t.Errorf("name %q, website %q, domain %q", c.name, c.website, c.domain)
	}
	if len(c.phones) != 1 || c.phones[0] != phone || c.inn != "7707083893" || len(c.sources) != 3 {
		t.Errorf("phones %v, inn %q, sources %v", c.phones, c.inn, c.sources)
	}
	if c.found != "https://www.syr-kazan.ru/opt" || c.snippet != "Цены от 450 ₽/кг" {
		t.Errorf("the search result was lost: found %q, snippet %q", c.found, c.snippet)
	}
}

func TestCollectSkipsDirectoriesAndNamelessEntries(t *testing.T) {
	got := collect(
		[]*candidate{fromSERP(yandex.Result{URL: "https://www.avito.ru/kazan/syr", Title: "Сыр на Авито"})},
		[]*candidate{fromSERP(yandex.Result{URL: "https://kazan.pulscen.ru/price/syr", Title: "Сыр оптом"})},
		[]*candidate{fromPlace(apify.Place{Name: "Без контактов"}, supplier.Maps2GIS)},
		[]*candidate{fromPlace(apify.Place{Phone: phone}, supplier.Maps2GIS)},
	)
	if len(got) != 0 {
		t.Errorf("kept %d candidates: %+v", len(got), got[0])
	}
}

func TestFromPlaceRejectsAnInvalidAdvertiserINN(t *testing.T) {
	c := fromPlace(apify.Place{Name: "x", Phone: phone, Advertiser: &apify.Advertiser{TaxNumber: "1234567890"}}, supplier.YandexMaps)
	if c.inn != "" {
		t.Errorf("inn %q", c.inn)
	}
}

func TestAPageTitleGivesWayToTheCompanyName(t *testing.T) {
	web := fromSERP(yandex.Result{URL: "https://gurman-llc.ru/mozzarella", Domain: "gurman-llc.ru", Title: "Сыр Моцарелла оптом для пиццерий..."})
	if got := web.nameFor("ТД «Гурман»"); got != "ТД «Гурман»" {
		t.Errorf("name %q, want the company name the model read", got)
	}
	gis := fromPlace(apify.Place{Name: "Сыроварня Казань", Phone: phone}, supplier.Maps2GIS)
	if got := gis.nameFor("ООО «Ромашка»"); got != "Сыроварня Казань" {
		t.Errorf("name %q, want the name of the map", got)
	}
}

func TestCollectTakesTheSourcesInTurns(t *testing.T) {
	place := func(name, ph string) *candidate {
		return fromPlace(apify.Place{Name: name, Phone: ph, URL: "https://2gis.ru/firm/" + name}, supplier.Maps2GIS)
	}
	maps := []*candidate{place("A1", "+74951000001"), place("A2", "+74951000002"), place("A3", "+74951000003")}
	web := []*candidate{fromSERP(yandex.Result{URL: "https://b1.ru", Domain: "b1.ru", Title: "B1"})}
	got := collect(maps, web)
	if len(got) != 4 || got[1].name != "B1" {
		t.Errorf("order %v, want the web result second", []string{got[0].name, got[1].name, got[2].name, got[3].name})
	}
}

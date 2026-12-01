package finder

import (
	"testing"

	"goulash/internal/apify"
	"goulash/internal/supplier"
	"goulash/internal/tavily"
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
	yandex := fromPlace(apify.Place{
		Name: "Сыроварня", Phone: phone, URL: "https://yandex.ru/maps/org/1/",
		Advertiser: &apify.Advertiser{TaxNumber: "7707083893"},
	}, supplier.YandexMaps)
	web := fromPage(tavily.Result{URL: site + "/opt", Title: "Сыр оптом от производителя!", RawContent: "Цены от 450 ₽/кг"})

	got := collect([]*candidate{gis}, []*candidate{yandex}, []*candidate{web})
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
	if c.pages["https://www.syr-kazan.ru/opt"] == "" {
		t.Error("the page text was lost")
	}
}

func TestCollectSkipsDirectoriesAndNamelessEntries(t *testing.T) {
	got := collect(
		[]*candidate{fromPage(tavily.Result{URL: "https://www.avito.ru/kazan/syr", Title: "Сыр на Авито"})},
		[]*candidate{fromPage(tavily.Result{URL: "https://kazan.pulscen.ru/price/syr", Title: "Сыр оптом"})},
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

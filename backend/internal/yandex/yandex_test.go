package yandex

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"goulash/internal/config"
	"goulash/internal/outbound"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const key = "AQVN-test-key"

func client(t *testing.T, xmlBody string, sent *map[string]any) *Client {
	t.Helper()
	c := New(config.NewSecret(key), "b1gfolder")
	c.http.Attempts = 1
	c.http.HTTP.Transport = outbound.Guard(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Api-Key "+key {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		if sent != nil {
			_ = json.NewDecoder(r.Body).Decode(sent)
		}
		body, _ := json.Marshal(map[string]string{"rawData": base64.StdEncoding.EncodeToString([]byte(xmlBody))})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body))), Header: http.Header{}}, nil
	}))
	return c
}

const page = `<?xml version="1.0" encoding="utf-8"?>
<yandexsearch version="1.0"><response><results><grouping>
<group><doc id="1"><url>https://nsk.grossfood.ru/kurica</url><domain>nsk.grossfood.ru</domain>
<title>Курица <hlword>оптом</hlword> в Новосибирске - Гросс Фуд</title>
<passages><passage>Поставки &quot;охлаждённой&quot; курицы для <hlword>HoReCa</hlword>.</passage></passages></doc></group>
<group><doc id="2"><url>https://www.avito.ru/x</url><domain>www.avito.ru</domain><title>Филе на Авито</title><headline>Объявления</headline></doc></group>
</grouping></results></response></yandexsearch>`

func TestSearchParsesResults(t *testing.T) {
	var sent map[string]any
	got, err := client(t, page, &sent).Search(t.Context(), Query{Text: "куриное филе оптом Новосибирск", Region: "65", PerPage: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Title != "Курица оптом в Новосибирске - Гросс Фуд" || got[0].Domain != "nsk.grossfood.ru" {
		t.Fatalf("results %+v", got)
	}
	if got[0].Snippet != `Поставки "охлаждённой" курицы для HoReCa.` || got[1].Snippet != "Объявления" {
		t.Errorf("snippets %q, %q", got[0].Snippet, got[1].Snippet)
	}
	if sent["region"] != "65" || sent["folderId"] != "b1gfolder" || sent["groupSpec"].(map[string]any)["groupsOnPage"] != "50" {
		t.Errorf("request %v", sent)
	}
}

func TestSearchWithNothingFoundIsEmpty(t *testing.T) {
	got, err := client(t, `<yandexsearch><response><error code="15">Искомая комбинация слов нигде не встречается</error></response></yandexsearch>`, nil).
		Search(t.Context(), Query{Text: "абв", PerPage: 10})
	if err != nil || len(got) != 0 {
		t.Errorf("%v, %v", got, err)
	}
}

func TestSearchReportsOtherErrors(t *testing.T) {
	_, err := client(t, `<yandexsearch><response><error code="55">limit</error></response></yandexsearch>`, nil).
		Search(t.Context(), Query{Text: "сыр", PerPage: 10})
	if err == nil {
		t.Error("an API error was taken for results")
	}
}

func TestRegionOf(t *testing.T) {
	if RegionOf("  Нижний   Новгород ") != "47" || RegionOf("Урюпинск") != "" {
		t.Error("region lookup")
	}
}

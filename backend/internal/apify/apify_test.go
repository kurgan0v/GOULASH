package apify

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"goulash/internal/config"
	"goulash/internal/outbound"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const token = "apify_api_test"

func client(t *testing.T, status int, reply string, check func(*http.Request)) (*Client, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	c := New(config.NewSecret(token))
	c.http.HTTP.Transport = outbound.Guard(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if check != nil {
			check(r)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
	}))
	return c, &calls
}

func TestSearch2GISCapsTheRunAndKeepsTheTokenOutOfTheURL(t *testing.T) {
	reply := `[{"name":"Сыроварня","phones":["+78432000000"],"websites":["https://syr.ru"],"emails":["opt@syr.ru"],"rating":4.8,"reviewCount":40,"url":"https://2gis.ru/kazan/firm/1"},
		{"placeId":"x","error":"CITY_NOT_FOUND"}]`
	c, _ := client(t, http.StatusCreated, reply, func(r *http.Request) {
		if strings.Contains(r.URL.String(), token) {
			t.Error("the token is in the URL")
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		q := r.URL.Query()
		if q.Get("maxItems") != "20" || q.Get("maxTotalChargeUsd") != "0.10" {
			t.Errorf("query = %v", q)
		}
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["city"] != "Казань" {
			t.Errorf("input = %v", in)
		}
	})
	places, cost, err := c.Search2GIS(t.Context(), Search{Queries: []string{"сыр оптом"}, City: "Казань", MaxItems: 20})
	if err != nil {
		t.Fatal(err)
	}
	if want := tariff2GIS.estimate(2); cost != want {
		t.Errorf("cost %v, want %v for the two rows returned", cost, want)
	}
	if len(places) != 1 || places[0].Name != "Сыроварня" || places[0].Reviews != 40 {
		t.Errorf("places = %+v", places)
	}
}

func TestYandexDropsClosedOrganisations(t *testing.T) {
	reply := `[{"name":"Работает","status":"open","advertiser":{"taxNumber":"7707083893"}},{"name":"Закрыта","status":"permanent_closed"}]`
	c, _ := client(t, http.StatusCreated, reply, nil)
	places, _, err := c.SearchYandex(t.Context(), Search{Queries: []string{"мука"}, City: "Самара", MaxItems: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(places) != 1 || places[0].Advertiser == nil || places[0].Advertiser.TaxNumber != "7707083893" {
		t.Errorf("places = %+v", places)
	}
}

func TestAFailedRunIsNotRepeated(t *testing.T) {
	c, calls := client(t, http.StatusBadGateway, ``, nil)
	if _, _, err := c.Search2GIS(t.Context(), Search{Queries: []string{"x"}, City: "y", MaxItems: 1}); err == nil {
		t.Fatal("no error")
	}
	if calls.Load() != 1 {
		t.Errorf("a paid run was sent %d times", calls.Load())
	}
}

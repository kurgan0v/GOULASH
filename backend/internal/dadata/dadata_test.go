package dadata

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"goulash/internal/config"
	"goulash/internal/outbound"
	"goulash/internal/supplier"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const inn = "7707083893"

func client(t *testing.T, reply string) *Client {
	t.Helper()
	c := New(config.NewSecret("dadata-key"))
	c.http.Attempts = 1
	c.http.HTTP.Transport = outbound.Guard(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Token dadata-key" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
	}))
	return c
}

func TestFindByINN(t *testing.T) {
	registered := time.Date(2009, 3, 2, 0, 0, 0, 0, time.UTC)
	reply := `{"suggestions":[{"value":"ООО \"СЫРОВАРНЯ\"","data":{"inn":"` + inn + `","okved":"10.51",
		"state":{"status":"ACTIVE","registration_date":` + strconv.FormatInt(registered.UnixMilli(), 10) + `},"address":{"value":"г Казань"}}}]}`
	co, err := client(t, reply).FindByINN(t.Context(), inn)
	if err != nil {
		t.Fatal(err)
	}
	if co == nil || co.Status != supplier.Active || !co.RegisteredAt.Equal(registered) || co.OKVED != "10.51" {
		t.Errorf("company = %+v", co)
	}
}

func TestFindByINNFailsClosed(t *testing.T) {
	if co, err := client(t, `{"suggestions":[]}`).FindByINN(t.Context(), inn); err != nil || co != nil {
		t.Errorf("no match: %+v, %v", co, err)
	}
	other := `{"suggestions":[{"value":"x","data":{"inn":"7736207543","state":{"status":"ACTIVE"}}}]}`
	if co, _ := client(t, other).FindByINN(t.Context(), inn); co != nil {
		t.Errorf("a company with another INN was taken: %+v", co)
	}
	odd := `{"suggestions":[{"value":"x","data":{"inn":"` + inn + `","state":{"status":"SOMETHING_NEW"}}}]}`
	if co, err := client(t, odd).FindByINN(t.Context(), inn); err == nil || co != nil {
		t.Errorf("an unknown status was accepted: %+v, %v", co, err)
	}
}

func suggest(name, inn, address string) string {
	return `{"value":"` + name + `","data":{"inn":"` + inn + `","state":{"status":"ACTIVE"},"address":{"value":"` + address + `"}}}`
}

func TestFindByNameTakesOnlyAnUnambiguousMatch(t *testing.T) {
	const kazan = "г Казань, ул Ершова, д 28А"
	vamin := suggest(`ООО \"ПО \"ВАМИН ТАТАРСТАН\"`, "1660275719", kazan)
	cases := []struct {
		name, reply, want string
	}{
		{"one match", `{"suggestions":[` + vamin + `]}`, "1660275719"},
		{"two matches", `{"suggestions":[` + vamin + `,` + suggest(`АО \"ВАМИН ТАТАРСТАН\"`, "1600000001", kazan) + `]}`, ""},
		{"another city", `{"suggestions":[` + suggest(`ООО \"ВАМИН ТАТАРСТАН\"`, "1660275719", "г Москва") + `]}`, ""},
		{"another name", `{"suggestions":[` + suggest(`ООО \"ВАМИН ТАТАРСТАН ПЛЮС\"`, "1660275719", kazan) + `]}`, ""},
	}
	for _, c := range cases {
		co, err := client(t, c.reply).FindByName(t.Context(), "Вамин Татарстан, компания", "Казань")
		got := ""
		if co != nil {
			got = co.INN
		}
		if err != nil || got != c.want {
			t.Errorf("%s: INN %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func TestCity(t *testing.T) {
	p, err := client(t, `{"suggestions":[{"value":"г Казань","data":{"region_kladr_id":"1600000000000","city_kladr_id":"1600000100000"}}]}`).City(t.Context(), "Казань")
	if err != nil || p == nil || p.Region != "16" || p.City != "1600000100000" {
		t.Errorf("%+v, %v", p, err)
	}
	if p, err := client(t, `{"suggestions":[]}`).City(t.Context(), "Нигдеград"); err != nil || p != nil {
		t.Errorf("unknown city: %+v, %v", p, err)
	}
}

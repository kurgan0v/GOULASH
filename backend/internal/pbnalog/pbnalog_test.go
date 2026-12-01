package pbnalog

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"goulash/internal/outbound"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func client(answer func(form string, n int32) string) *Client {
	c := New()
	c.http.Attempts = 1
	var n atomic.Int32
	c.http.HTTP.Transport = outbound.Guard(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(answer(string(b), n.Add(1)))), Header: http.Header{}}, nil
	}))
	return c
}

var query = Query{OKVED: []string{"10.51", "46.33"}, Region: "16", City: "1600000100000", MinRevenue: 10_000_000}

func TestSearchPollsUntilReady(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := client(func(form string, n int32) string {
			switch {
			case n == 1:
				if !strings.Contains(form, "okvedUlExt=10.51%2C46.33") || !strings.Contains(form, "cityUlExt=1600000100000") || !strings.Contains(form, "revenueUlExt=10000000%3B10000001") {
					t.Errorf("form %s", form)
				}
				return `{"id":"abc","captchaRequired":false}`
			case n == 2:
				return `null`
			default:
				return `{"ul":{"data":[{"inn":"1655409942","namec":"ООО \"АГАТ\"","okved2":"46.33.1","sulst_ex":"10"},{"inn":"1","namec":"ЗАКРЫТА","sulst_ex":"101"}],"rowCount":2}}`
			}
		})
		got, err := c.Search(t.Context(), query)
		if err != nil || len(got) != 1 || got[0].INN != "1655409942" || got[0].OKVED != "46.33.1" {
			t.Errorf("%+v, %v", got, err)
		}
	})
}

func TestSearchFailsOnCaptchaAndTimeout(t *testing.T) {
	c := client(func(string, int32) string { return `{"id":"","captchaRequired":true}` })
	if _, err := c.Search(t.Context(), query); !errors.Is(err, ErrCaptcha) {
		t.Errorf("captcha: %v", err)
	}
	synctest.Test(t, func(t *testing.T) {
		c := client(func(_ string, n int32) string {
			if n == 1 {
				return `{"id":"abc","captchaRequired":false}`
			}
			return `null`
		})
		if _, err := c.Search(t.Context(), query); !errors.Is(err, ErrNotReady) {
			t.Errorf("timeout: %v", err)
		}
	})
}

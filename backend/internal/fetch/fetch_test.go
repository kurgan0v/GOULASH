package fetch

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

// local is a fetcher that may reach a test server on loopback at any port, and nothing else internal.
func local() *Fetcher {
	f := New()
	f.allowed = func(a netip.Addr) bool { return a.IsLoopback() || public(a) }
	f.port = func(string) bool { return true }
	return f
}

func TestPublicRefusesInternalAddresses(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "::1", "fd00::1", "fe80::1", "224.0.0.1", "198.18.0.1",
		"2002:7f00:1::1", "2001:0:4136:e378::1", "::7f00:1", "64:ff9b:1::a00:1"} {
		if public(netip.MustParseAddr(s)) {
			t.Errorf("%s counted as public", s)
		}
	}
	for _, s := range []string{"77.88.55.88", "2a02:6b8::2:242"} {
		if !public(netip.MustParseAddr(s)) {
			t.Errorf("%s counted as internal", s)
		}
	}
}

func TestTextRefusesInternalAndOddAddresses(t *testing.T) {
	f := New()
	for _, u := range []string{
		"http://127.0.0.1/", "http://localhost/admin", "http://169.254.169.254/latest/meta-data/",
		"http://[::1]/", "http://example.ru:8080/", "ftp://example.ru/", "http://user:pass@example.ru/", "file:///etc/passwd",
	} {
		if _, err := f.Text(t.Context(), u); err == nil {
			t.Errorf("%s was fetched", u)
		}
	}
}

func TestTextRefusesALoopbackServerByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	f := New()
	f.port = func(string) bool { return true }
	if _, err := f.Text(t.Context(), srv.URL); !errors.Is(err, ErrForbiddenAddress) {
		t.Errorf("err = %v, want the loopback address refused", err)
	}
}

func TestTextRefusesARedirectInside(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer srv.Close()
	if _, err := local().Text(t.Context(), srv.URL); !errors.Is(err, ErrForbiddenAddress) {
		t.Errorf("err = %v, want the redirect refused", err)
	}
}

const page1251 = `<html><head><title>T</title><style>.x{}</style><script>var secret=1</script></head>
<body><h1>Сыроварня «Казань»</h1><p>Телефон: 8 (843) 200-00-00</p>
<a href="https://partner.ru/catalog">Наш партнёр</a> <a href="/contacts">Контакты</a></body></html>`

func TestTextReadsVisibleTextInWindows1251(t *testing.T) {
	encoded, err := charmap.Windows1251.NewEncoder().String(page1251)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=windows-1251")
		_, _ = w.Write([]byte(encoded))
	}))
	defer srv.Close()
	p, err := local().Text(t.Context(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Сыроварня «Казань»", "8 (843) 200-00-00", "Наш партнёр (https://partner.ru)"} {
		if !strings.Contains(p.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, p.Text)
		}
	}
	if strings.Contains(p.Text, "secret") || strings.Contains(p.Text, ".x{}") || strings.Contains(p.Text, "/contacts") {
		t.Errorf("text has scripts, styles or an inner link:\n%s", p.Text)
	}
}

func TestTextRefusesNonHTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF"))
	}))
	defer srv.Close()
	if _, err := local().Text(t.Context(), srv.URL); !errors.Is(err, ErrNotHTML) {
		t.Errorf("err = %v", err)
	}
}

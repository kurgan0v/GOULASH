package supplier

import "testing"

func TestValidINN(t *testing.T) {
	cases := []struct {
		inn  string
		want bool
	}{
		{"7707083893", true},    // Sberbank
		{"7736207543", true},    // Yandex
		{"500100732259", true},  // an individual entrepreneur
		{"7707083894", false},   // wrong check digit
		{"500100732258", false}, // wrong second check digit
		{"770708389", false},
		{"77070838931", false},
		{"77070838 93", false},
		{"", false},
	}
	for _, c := range cases {
		if got := ValidINN(c.inn); got != c.want {
			t.Errorf("ValidINN(%q) = %v, want %v", c.inn, got, c.want)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	const want = "+74951234567"
	for _, in := range []string{"+7 (495) 123-45-67", "8 495 123 45 67", "74951234567", "4951234567", "+7-495-123-45-67"} {
		got, ok := NormalizePhone(in)
		if !ok || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"+1 202 555 0143", "123-45-67", "8 (495) 123-45-67 доб. 5", "+7 195 123 45 67", ""} {
		if got, ok := NormalizePhone(in); ok {
			t.Errorf("NormalizePhone(%q) = %q, want rejected", in, got)
		}
	}
}

func TestPhonesInFindsWrittenNumbers(t *testing.T) {
	text := "Отдел продаж: +7 (495) 123-45-67, склад 8 800 555-35-35. ИНН 7707083893, заказ от 10000 руб."
	got := PhonesIn(text)
	for _, p := range []string{"+74951234567", "+78005553535"} {
		if !got[p] {
			t.Errorf("PhonesIn missed %s, got %v", p, got)
		}
	}
	if len(got) != 2 {
		t.Errorf("PhonesIn found %v, want exactly two numbers", got)
	}
}

func TestNormalizeEmail(t *testing.T) {
	if got, ok := NormalizeEmail(" mailto:Sales@Molprom.RU "); !ok || got != "sales@molprom.ru" {
		t.Errorf("got %q, %v", got, ok)
	}
	for _, in := range []string{"sales@localhost", "Sales <sales@a.ru>", "not-an-email", "a@b.ru, c@d.ru"} {
		if got, ok := NormalizeEmail(in); ok {
			t.Errorf("NormalizeEmail(%q) = %q, want rejected", in, got)
		}
	}
}

func TestNormalizeURLAcceptsOnlyPlainWebLinks(t *testing.T) {
	ok := map[string]string{
		"molprom.ru":                      "https://molprom.ru",
		"HTTP://Molprom.ru/contacts#form": "http://molprom.ru/contacts",
		"https://сыр-опт.рф/catalog":      "https://сыр-опт.рф/catalog",
	}
	for in, want := range ok {
		if got, valid := NormalizeURL(in); !valid || got != want {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	for _, in := range []string{
		"javascript:alert(1)", "data:text/html,x", "ftp://a.ru", "https://user:pass@a.ru",
		"https://localhost", "http://127.0.0.1/admin", "https://a.ru/\nx", "", "https://a .ru",
	} {
		if got, valid := NormalizeURL(in); valid {
			t.Errorf("NormalizeURL(%q) = %q, want rejected", in, got)
		}
	}
}

func TestDomain(t *testing.T) {
	if got := Domain("https://www.Molprom.ru/contacts"); got != "molprom.ru" {
		t.Errorf("Domain = %q", got)
	}
}

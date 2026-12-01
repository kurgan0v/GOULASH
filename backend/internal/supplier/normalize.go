package supplier

import (
	"net"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// ValidINN reports whether s is a Russian taxpayer number with a correct check sum: 10 digits for
// a company, 12 for an individual entrepreneur. A number a model made up almost never passes.
func ValidINN(s string) bool {
	d, ok := digitsOnly(s)
	if !ok {
		return false
	}
	switch len(d) {
	case 10:
		return checkDigit(d, []int{2, 4, 10, 3, 5, 9, 4, 6, 8}) == d[9]
	case 12:
		return checkDigit(d, []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}) == d[10] &&
			checkDigit(d, []int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}) == d[11]
	default:
		return false
	}
}

func checkDigit(d []int, weights []int) int {
	sum := 0
	for i, w := range weights {
		sum += d[i] * w
	}
	return sum % 11 % 10
}

func digitsOnly(s string) ([]int, bool) {
	out := make([]int, 0, len(s))
	for _, r := range s {
		if r < '0' || r > '9' {
			return nil, false
		}
		out = append(out, int(r-'0'))
	}
	return out, len(out) > 0
}

// NormalizePhone brings a Russian phone number to the +7XXXXXXXXXX form. Numbers written as
// 8 (XXX) XXX-XX-XX, +7 XXX XXX XX XX or 7XXXXXXXXXX are accepted; anything else, including
// foreign and short numbers, is rejected, because the service cannot check them.
func NormalizePhone(s string) (string, bool) {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && b.Len() == 0:
		case strings.ContainsRune(" -() .", r):
		default:
			return "", false
		}
	}
	d := b.String()
	switch {
	case len(d) == 11 && (d[0] == '7' || d[0] == '8'):
		d = d[1:]
	case len(d) == 10:
	default:
		return "", false
	}
	// Russian numbers in the plan start with 3, 4, 8 (landlines, toll free) or 9 (mobile).
	if !strings.ContainsRune("3489", rune(d[0])) {
		return "", false
	}
	return "+7" + d, true
}

var phoneInText = regexp.MustCompile(`(?:\+\s?7|\b8|\b7)?[\s\-\x{a0}]*\(?\s*\d{3,5}\s*\)?[\s\-\x{a0}]*\d{1,3}[\s\-\x{a0}]*\d{2}[\s\-\x{a0}]*\d{2}\b`)

// PhonesIn returns the normalized Russian phone numbers written in text.
func PhonesIn(text string) map[string]bool {
	found := map[string]bool{}
	for _, m := range phoneInText.FindAllString(text, -1) {
		if p, ok := NormalizePhone(strings.TrimSpace(m)); ok {
			found[p] = true
		}
	}
	return found
}

// NormalizeEmail returns the address in lower case when it is a plain address with a dotted
// domain, and false otherwise.
func NormalizeEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "mailto:")))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || a.Name != "" {
		return "", false
	}
	_, domain, _ := strings.Cut(s, "@")
	if !strings.Contains(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", false
	}
	return s, true
}

// NormalizeURL returns an absolute http or https URL without credentials and fragment, adding
// https:// to a bare host such as "example.ru". Anything else, javascript: and data: links
// included, is rejected, so every link the service shows is safe to open.
func NormalizeURL(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsFunc(s, unicode.IsSpace) || strings.ContainsFunc(s, unicode.IsControl) {
		return "", false
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Opaque != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") ||
		net.ParseIP(host) != nil {
		return "", false
	}
	// Built by hand rather than with u.String, which would percent-encode a Cyrillic host such as
	// сыр-опт.рф into something no person recognises.
	out := u.Scheme + "://" + strings.ToLower(u.Host) + u.EscapedPath()
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out, true
}

// Domain returns the host of a normalized URL without "www.", the key that joins what different
// sources say about one supplier.
func Domain(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

package supplier

import (
	"strings"
	"unicode"
)

// legalWords are legal forms and generic company words that differ between a map listing and the register.
var legalWords = map[string]bool{
	"ооо": true, "оао": true, "зао": true, "пао": true, "ао": true, "нао": true, "ип": true,
	"по": true, "пк": true, "тд": true, "гк": true, "тпк": true, "нпо": true, "тк": true, "ск": true,
}

// CompanyName reduces a company name to what a map listing and the register share: no legal form, quotes or trailing kind.
func CompanyName(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "ё", "е")
	if before, _, ok := strings.Cut(s, ","); ok {
		s = before
	}
	var words []string
	for w := range strings.FieldsFuncSeq(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !legalWords[w] {
			words = append(words, w)
		}
	}
	return strings.Join(words, " ")
}

// SameCompany reports whether two names plausibly name one company: equal once reduced, or one containing the other as whole words.
func SameCompany(a, b string) bool {
	x, y := CompanyName(a), CompanyName(b)
	if x == "" || y == "" {
		return false
	}
	if x == y {
		return true
	}
	if len([]rune(x)) < 4 || len([]rune(y)) < 4 {
		return false
	}
	return strings.Contains(" "+x+" ", " "+y+" ") || strings.Contains(" "+y+" ", " "+x+" ")
}

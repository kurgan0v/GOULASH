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

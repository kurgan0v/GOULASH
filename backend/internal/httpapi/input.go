package httpapi

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Bounds of the search fields, in characters. They match the checks of the searches table.
const (
	minField    = 2
	maxCategory = 100
	maxRegion   = 80
)

// allowedPunctuation is what a product or place name may contain besides letters, digits and
// spaces: "сыр 45%", "упаковка (крафт)", "Санкт-Петербург", "мука в/с", "кофе «арабика»".
const allowedPunctuation = `.,-–()/&«»"'№+%:`

// cleanField folds the whitespace of s and checks it is a plausible name of length within
// [minField, max] that contains a letter. The fields go into search queries and into the
// model's prompt, so markup and control characters are refused rather than escaped.
func cleanField(s string, max int) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	n := utf8.RuneCountInString(s)
	if n < minField || n > max || !utf8.ValidString(s) {
		return "", false
	}
	hasLetter := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r), r == ' ', strings.ContainsRune(allowedPunctuation, r):
		default:
			return "", false
		}
	}
	return s, hasLetter
}

// queryKey is what makes two searches the same: case, ё and spacing do not matter.
func queryKey(category, region string) string {
	norm := func(s string) string {
		return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(s), " ")), "ё", "е")
	}
	return norm(category) + "|" + norm(region)
}

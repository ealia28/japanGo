package app

import (
	"regexp"
	"strings"
)

var (
	namePattern  = regexp.MustCompile(`^\p{L}[\p{L}\p{M}.'’\- ]*$`)
	phoneCleaner = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
	phonePattern = regexp.MustCompile(`^\+?[0-9]{7,15}$`)
)

// normalizeName accepts a full name of at least two words and tidies the spacing.
func normalizeName(s string) (string, bool) {
	words := strings.Fields(s)
	name := strings.Join(words, " ")
	if len(words) < 2 || len([]rune(name)) > 100 || !namePattern.MatchString(name) {
		return "", false
	}
	return name, true
}

// normalizePhone accepts 7 to 15 digits with an optional leading + and common separators.
func normalizePhone(s string) (string, bool) {
	p := phoneCleaner.Replace(strings.TrimSpace(s))
	if !phonePattern.MatchString(p) {
		return "", false
	}
	return p, true
}

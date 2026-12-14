package app

import (
	"strings"
	"testing"
)

func TestNormalizeName(t *testing.T) {
	good := map[string]string{
		"Иван   Петров":     "Иван Петров",
		"Anne-Marie O'Neil": "Anne-Marie O'Neil",
		"  John Smith  ":    "John Smith",
	}
	for in, want := range good {
		if got, ok := normalizeName(in); !ok || got != want {
			t.Errorf("normalizeName(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"John", "J0hn Smith", "<b>John</b> Smith", "", strings.Repeat("a", 60) + " " + strings.Repeat("b", 60)} {
		if _, ok := normalizeName(bad); ok {
			t.Errorf("normalizeName(%q) accepted", bad)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	good := map[string]string{
		"+7 (900) 123-45-67": "+79001234567",
		"77001234567":        "77001234567",
	}
	for in, want := range good {
		if got, ok := normalizePhone(in); !ok || got != want {
			t.Errorf("normalizePhone(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"12345", "+1234567890123456", "call me", "+7 900 abc", ""} {
		if _, ok := normalizePhone(bad); ok {
			t.Errorf("normalizePhone(%q) accepted", bad)
		}
	}
}

package i18n_test

import (
	"testing"

	"japango/internal/i18n"
)

func TestEveryMessageExistsInBothLanguages(t *testing.T) {
	for _, key := range i18n.Keys() {
		for _, lang := range []i18n.Lang{i18n.RU, i18n.EN} {
			if got := i18n.T(lang, key); got == "" || got == string(key) {
				t.Errorf("message %q is missing in %s", key, lang)
			}
		}
	}
}

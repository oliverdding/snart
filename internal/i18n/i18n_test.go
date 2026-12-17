package i18n

import "testing"

func TestAllMessagesTranslated(t *testing.T) {
	for _, k := range Keys() {
		for _, lang := range []string{"zh", "en"} {
			if got := T(lang, k); got == "" || got == k {
				t.Errorf("T(%q, %q) = %q", lang, k, got)
			}
		}
	}
	if got := T("en", "about.version", "1.2.3"); got != "Version 1.2.3" {
		t.Errorf("formatted message = %q", got)
	}
	if got := T("zh", "about.version", "1.2.3"); got != "版本 1.2.3" {
		t.Errorf("formatted message = %q", got)
	}
	if got := T("en", "no.such.key"); got != "no.such.key" {
		t.Errorf("missing key fallback = %q", got)
	}
}

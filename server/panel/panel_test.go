package panel

import (
	"testing"
	"time"
)

func TestLanguage(t *testing.T) {
	for _, tc := range []struct{ accept, def, want string }{
		{"", "de", "de"}, {"", "en", "en"}, {"fr-FR,en;q=0.5", "de", "en"},
		{"de-AT", "en", "de"}, {"fr", "xx", "de"},
	} {
		if got := language(tc.accept, tc.def); got != tc.want {
			t.Errorf("language(%q, %q) = %q", tc.accept, tc.def, got)
		}
	}
}

func TestParseTTL(t *testing.T) {
	for in, want := range map[string]time.Duration{"7d": 7 * 24 * time.Hour, "36h": 36 * time.Hour, "90m": 90 * time.Minute} {
		if got, err := parseTTL(in); err != nil || got != want {
			t.Errorf("parseTTL(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"x", "d", "1.5d"} {
		if _, err := parseTTL(in); err == nil {
			t.Errorf("parseTTL(%q) accepted", in)
		}
	}
}

// Every page template parses and every text key used by the code exists
// in English; German may fall back.
func TestTexts(t *testing.T) {
	if len(parsePages()) < 9 {
		t.Fatal("pages missing")
	}
	for k := range texts["de"] {
		if _, ok := texts["en"][k]; !ok {
			t.Errorf("%s only in German", k)
		}
	}
}

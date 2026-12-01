package panel

import (
	"io"
	"io/fs"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/measure"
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
	// 213504 days wrap around to 25 minutes in a time.Duration.
	for _, in := range []string{"x", "d", "1.5d", "36501d", "213504d"} {
		if _, err := parseTTL(in); err == nil {
			t.Errorf("parseTTL(%q) accepted", in)
		}
	}
}

func TestFormatTTL(t *testing.T) {
	for d, want := range map[time.Duration]string{7 * 24 * time.Hour: "7d", 36 * time.Hour: "36h", 90 * time.Minute: "1h30m",
		45 * time.Minute: "45m", 90 * time.Second: "1m30s", 0: "0s"} {
		got := formatTTL(d)
		if got != want {
			t.Errorf("formatTTL(%v) = %q, want %q", d, got, want)
		}
		if back, err := parseTTL(got); err != nil || back != d {
			t.Errorf("parseTTL(formatTTL(%v)) = %v, %v", d, back, err)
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

// TestTemplateTexts: every text a template names literally ({{.T "key"}})
// exists, so a typo does not show the bare key on a page.
func TestTemplateTexts(t *testing.T) {
	re := regexp.MustCompile(`\.T "([^"]+)"`)
	n := 0
	err := fs.WalkDir(assets, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(assets, path)
		if err != nil {
			return err
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			n++
			if _, ok := texts["en"][m[1]]; !ok {
				t.Errorf("%s: no text %q", path, m[1])
			}
		}
		return nil
	})
	if err != nil || n < 100 {
		t.Fatalf("%d texts found: %v", n, err)
	}
}

// TestStatsCSVFormulas: no cell of the CSV export starts a formula, also
// not a verdict a worker reported.
func TestStatsCSVFormulas(t *testing.T) {
	w := httptest.NewRecorder()
	rows := []statsRow{{Row: measure.Row{TenantID: 1, Mode: "sync", Verdict: "=HYPERLINK(\"x\")", Checks: 1}, Tenant: "+evil"}}
	q := measure.Query{Group: []string{measure.ByTenant, measure.ByMode, measure.ByVerdict}}
	statsCSV(w, q, rows)
	for _, line := range strings.Split(strings.TrimSpace(w.Body.String()), "\n")[1:] {
		for _, cell := range strings.Split(line, ",") {
			cell = strings.TrimPrefix(cell, `"`)
			if cell != "" && strings.ContainsRune("=+-@", rune(cell[0])) {
				t.Errorf("cell %q starts a formula: %s", cell, line)
			}
		}
	}
}

func TestSniffInput(t *testing.T) {
	for in, want := range map[string][2]string{
		"%PDF-1.7\n%\xe2\xe3\n1 0 obj":      {"application/pdf", "invoice.pdf"},
		"<?xml version=\"1.0\"?><Invoice/>": {"application/xml", "invoice.xml"},
		"<a>%PDF-</a>":                      {"application/xml", "invoice.xml"},
		"":                                  {"application/xml", "invoice.xml"},
	} {
		r, ct, name := sniffInput(strings.NewReader(in))
		b, _ := io.ReadAll(r)
		if ct != want[0] || name != want[1] || string(b) != in {
			t.Errorf("%q: %s %s %q", in, ct, name, b)
		}
	}
}

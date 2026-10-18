package invocheck

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite the golden HTML files in testdata/golden")

// TestGoldenHTML compares the HTML report of a valid and an invalid invoice
// with the files in testdata/golden. Rewrite them after an intended change
// with go test -run TestGoldenHTML -update-golden and look at the diff.
func TestGoldenHTML(t *testing.T) {
	c := shared(t)
	for _, tc := range []struct{ name, input, lang string }{
		{"valid-de", casesDir + "/BASE/valid-header-invoice.xml", "de"},
		{"invalid-de", "testdata/invalid-ubl.xml", "de"},
		{"invalid-en", "testdata/invalid-ubl.xml", "en"},
		{"broken-de", "testdata/broken.xml", "de"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, err := os.ReadFile(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.CheckLanguage(t.Context(), src, tc.lang)
			if err != nil {
				t.Fatal(err)
			}
			golden := filepath.Join("testdata", "golden", tc.name+".html")
			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, r.HTML, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v: write it with go test -run TestGoldenHTML -update-golden", err)
			}
			if !bytes.Equal(r.HTML, want) {
				t.Errorf("HTML differs from %s. If the change is intended, rewrite it with\n  go test -run TestGoldenHTML -update-golden", golden)
			}
		})
	}
}

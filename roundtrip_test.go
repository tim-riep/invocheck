package invocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

// compileFile compiles a stylesheet of en16931-xsd from disk. The mappings
// from BillingDocument to the syntaxes are only needed by the tests and are
// read from there.
func compileFile(t testing.TB, path string) *engine.Stylesheet {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	sheet, diags := engine.Compile(engine.Request{Stylesheet: string(b), BaseDir: filepath.Dir(abs)})
	if sheet == nil {
		t.Fatalf("%s: %v", path, diags)
	}
	return sheet
}

// TestRoundTrip maps every valid test case to UBL and to CII, checks the
// result with invocheck and makes sure it is valid and maps back to the same
// values.
func TestRoundTrip(t *testing.T) {
	c := shared(t)
	for _, tc := range []struct {
		syntax string
		want   []Format
	}{
		{"ubl", []Format{UBLInvoice, UBLCreditNote}},
		{"cii", []Format{CII}},
	} {
		t.Run(tc.syntax, func(t *testing.T) {
			to := compileFile(t, "en16931-xsd/mapping/"+tc.syntax+"/billing-to-"+tc.syntax+".xsl")
			export := compileFile(t, "en16931-xsd/mapping/"+tc.syntax+"/billing-to-"+tc.syntax+"-checks.xsl")
			for _, f := range caseFiles(t, "valid-*.xml") {
				t.Run(strings.TrimPrefix(filepath.ToSlash(f), casesDir+"/"), func(t *testing.T) {
					t.Parallel()
					src, err := os.ReadFile(f)
					if err != nil {
						t.Fatal(err)
					}
					doc, err := transform(to, string(src), nil)
					if err != nil {
						t.Fatal(err)
					}
					r := check(t, c, []byte(doc))
					if r.Format != tc.want[0] && (len(tc.want) < 2 || r.Format != tc.want[1]) {
						t.Errorf("format %v, want one of %v", r.Format, tc.want)
					}
					if !r.Valid {
						t.Fatalf("not valid: %+v\n%s", r.Findings, doc)
					}
					// A document the syntax cannot hold completely loses
					// values on the way, as en16931-xsd reports it.
					report, err := transform(export, string(src), nil)
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(report, "failed-assert") {
						t.Skip("the syntax cannot hold the document completely")
					}
					want, err := leaves(string(src))
					if err != nil {
						t.Fatal(err)
					}
					got, err := leaves(string(r.BillingDocument))
					if err != nil {
						t.Fatal(err)
					}
					if a, b := renderLeaves(want), renderLeaves(got); a != b {
						t.Errorf("values differ\nwant:\n%s\ngot:\n%s", a, b)
					}
				})
			}
		})
	}
}

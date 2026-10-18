package invocheck

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var updateCases = flag.Bool("update-cases", false, "rewrite the UBL and CII test cases in tests/ubl and tests/cii")

// The test cases of tests/cases are BillingDocuments. tests/ubl and tests/cii
// hold the same cases in UBL and CII, written by the mappings, so that the
// checks can also be tried on the syntaxes invoices really come in. Rewrite
// them after a change of a test case or a mapping with
//
//	go test -run TestSyntaxCases -update-cases

// cannotHold lists the cases a syntax cannot hold completely, as its export
// checks report. They have no file in that syntax.
var cannotHold = map[string]bool{
	// CII holds one preceding invoice reference only.
	"cii/BASE/valid-header-invoice.xml":     true,
	"cii/BASE/valid-header-credit-note.xml": true,
}

// syntaxDiffers lists the cases whose findings differ in a syntax from the
// BillingDocument, with the findings there (source:rule, sorted).
var syntaxDiffers = map[string]string{
	// The syntax has no way to say what the case leaves out: it requires the
	// element, or an attribute needs it, so the mapping writes it empty.
	"ubl/BR-22/invalid-quantity-missing.xml":      "schema:", // unitCode needs cbc:InvoicedQuantity
	"cii/BR-22/invalid-quantity-missing.xml":      "schema:",
	"ubl/BR-49/invalid-payment-means-missing.xml": "schema: schema:BT-81", // cbc:PaymentMeansCode is required
	"cii/BR-49/invalid-payment-means-missing.xml": "schema: schema:BT-81",
	"ubl/BR-50/invalid-account-missing.xml":       "schema:",                                                                                     // cbc:ID of the account is required
	"cii/BR-25/invalid-item-name-missing.xml":     "schema:",                                                                                     // ram:Name of the product is required
	"ubl/BR-5/invalid-currency-missing.xml":       "schema:BR-5 schema:BR-CO-15 schema:BR-CO-18 schema:BR-S-1 syntax:UBL-MAP-0 syntax:UBL-MAP-5", // amounts need a currencyID
	"cii/BR-5/invalid-currency-missing.xml":       "schema:BR-5 schema:BR-CO-15 syntax:CII-MAP-0 syntax:CII-MAP-6",
	// Gaps of invocheck for real invoices, still open:
	// the missing specification identifier is reported without BR-1,
	"ubl/BR-1/invalid-specification-missing.xml": "schema:",
	"cii/BR-1/invalid-specification-missing.xml": "schema:",
	// and an empty invoicing period is dropped by the mapping, not reported.
	"ubl/BR-CO-19/invalid-empty-period.xml":      "",
	"cii/BR-CO-19/invalid-empty-period.xml":      "",
	"ubl/BR-CO-20/invalid-empty-line-period.xml": "",
	"cii/BR-CO-20/invalid-empty-line-period.xml": "",
}

// findingKeys returns the distinct source:rule of the findings, sorted.
func findingKeys(r *Report) string {
	seen := map[string]bool{}
	var keys []string
	for _, f := range r.Findings {
		k := f.Source.String() + ":" + f.Rule
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, " ")
}

// TestSyntaxCases makes sure that tests/ubl and tests/cii are what the
// mappings write from tests/cases, and that invocheck finds the same in
// them as in the BillingDocument, apart from syntaxDiffers.
func TestSyntaxCases(t *testing.T) {
	t.Parallel()
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, syntax := range []string{"ubl", "cii"} {
		to := compileFile(t, "mapping/"+syntax+"/billing-to-"+syntax+".xsl")
		export := compileFile(t, "mapping/"+syntax+"/billing-to-"+syntax+"-checks.xsl")
		dir := filepath.Join("tests", syntax)
		if *updateCases {
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
		}
		written := map[string]bool{}
		for _, f := range caseFiles(t, "*.xml") {
			rel := filepath.ToSlash(strings.TrimPrefix(f, casesDir+"/"))
			key := syntax + "/" + rel
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			report, err := transform(export, string(src), nil)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(report, "failed-assert") != cannotHold[key] {
				t.Errorf("%s: export checks fail=%v, listed in cannotHold=%v", key, !cannotHold[key], cannotHold[key])
			}
			if cannotHold[key] {
				continue
			}
			doc, err := transform(to, string(src), nil)
			if err != nil {
				t.Fatalf("%s: %v", key, err)
			}
			out := []byte(strings.Replace(doc, "?>", "?>\n<!-- Generated from tests/cases/"+rel+" by TestSyntaxCases. -->\n", 1))
			file := filepath.Join(dir, filepath.FromSlash(rel))
			written[file] = true
			if *updateCases {
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, out, 0o644); err != nil {
					t.Fatal(err)
				}
			} else if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, out) {
				t.Errorf("%s is not what the mapping writes, rewrite it with go test -run TestSyntaxCases -update-cases", file)
			}

			want, differs := syntaxDiffers[key]
			if !differs {
				want = findingKeys(check(t, c, src))
			}
			if got := findingKeys(check(t, c, out)); got != want {
				t.Errorf("%s: findings %q, want %q", key, got, want)
			}
		}
		// No file without a case.
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && !written[p] {
				t.Errorf("%s has no test case in %s", p, casesDir)
			}
			return nil
		})
	}
	for key := range syntaxDiffers {
		if _, err := os.Stat(filepath.Join(casesDir, key[strings.Index(key, "/")+1:])); err != nil {
			t.Errorf("syntaxDiffers lists %s, which is no test case", key)
		}
	}
}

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
	// UBL holds BT-83 and BT-89 only in cac:PaymentMeans, with a code.
	"ubl/BR-49/valid-remittance-only.xml": true,
	"ubl/BR-49/valid-mandate-only.xml":    true,
}

// enFindings is the file of the findings of every case of tests/ubl and
// tests/cii, one line per case: the case and its findings (source:rule,
// sorted). EN 16931 is checked by the artefacts of CEN, so the findings are
// theirs; the file is rewritten with -update-cases and its diff reviewed.
const enFindings = "testdata/en16931-cases.txt"

// cenStricter lists the valid cases that the artefacts of CEN reject, and
// cenLaxer the invalid ones they accept: where CEN reads EN 16931 otherwise
// than the case. invocheck follows CEN.
var cenStricter = map[string]string{
	"cii/BR-E-1/valid-breakdown-without-line.xml":   "CEN reports BR-E-01 for this case in CII",
	"cii/BT-118/valid-breakdown-category-valid.xml": "the same",
	"cii/BR-IG-5/valid-line-rate-zero.xml":          "CEN reports BR-AF-05 for a rate of zero in CII, although its text allows zero",
	"cii/BR-IG-6/valid-allowance-rate-zero.xml":     "the same",
	"cii/BR-IG-7/valid-charge-rate-zero.xml":        "the same",
}

var cenLaxer = map[string]string{
	// The syntax requires the element, so the mapping writes it empty, and
	// CEN tests only that the element is there.
	"ubl/BR-22/invalid-quantity-missing.xml": "an empty cbc:InvoicedQuantity passes BR-22",
	"cii/BR-22/invalid-quantity-missing.xml": "an empty ram:BilledQuantity passes BR-22",
	"ubl/BR-50/invalid-account-missing.xml":  "an empty account identifier passes BR-50",
	"cii/BR-50/invalid-account-missing.xml":  "the same",
	// CEN reports a full card number as a warning only.
	"ubl/BR-51/invalid-card-number-full.xml": "BR-51 is a warning",
	// CEN allows a difference of up to 1 in the VAT amounts.
	"ubl/BR-CO-17/invalid-vat-amount-truncated.xml": "BR-CO-17 allows a difference of 1",
	"cii/BR-CO-17/invalid-vat-amount-truncated.xml": "the same",
	"ubl/BR-S-9/invalid-vat-truncated.xml":          "CEN accepts the truncated amount",
	"cii/BR-S-9/invalid-vat-truncated.xml":          "the same",
	"ubl/BR-IG-9/invalid-vat-truncated.xml":         "CEN accepts the truncated amount",
	"cii/BR-IG-9/invalid-vat-truncated.xml":         "the same",
	"ubl/BR-IP-9/invalid-vat-truncated.xml":         "CEN accepts the truncated amount",
	"cii/BR-IP-9/invalid-vat-truncated.xml":         "the same",
	// CEN checks these rules less than the cases expect.
	"ubl/BR-CO-25/invalid-no-due-date-no-terms.xml": "BR-CO-25 is not reported by CEN for this case",
	"cii/BR-CO-25/invalid-no-due-date-no-terms.xml": "the same",
	"cii/BR-IG-8/invalid-base-split-wrong.xml":      "CEN does not report BR-AF-08 for this case in CII",
	"cii/BR-IP-8/invalid-base-split-wrong.xml":      "CEN does not report BR-AG-08 for this case in CII",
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
// mappings write from tests/cases, that their findings are those of
// enFindings, and that a valid case has no error of EN 16931 and an invalid
// one has one, apart from cenStricter and cenLaxer.
func TestSyntaxCases(t *testing.T) {
	t.Parallel()
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	findings := map[string]string{} // file -> findings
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

			r := check(t, c, out)
			findings[file] = findingKeys(r)
			fatal := false
			for _, f := range r.Findings {
				fatal = fatal || (f.Severity == Fatal && f.Source == SourceEN16931)
			}
			valid := strings.HasPrefix(filepath.Base(file), "valid-")
			_, stricter := cenStricter[key]
			_, laxer := cenLaxer[key]
			switch {
			case valid && fatal != stricter:
				t.Errorf("%s: errors of EN 16931 %v, listed in cenStricter %v: %s", key, fatal, stricter, findings[file])
			case !valid && strings.HasPrefix(filepath.Base(file), "invalid-") && fatal == laxer:
				t.Errorf("%s: errors of EN 16931 %v, listed in cenLaxer %v: %s", key, fatal, laxer, findings[file])
			}
		}
		// No file without a case.
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".xml") && !written[p] {
				t.Errorf("%s has no test case in %s", p, casesDir)
			}
			return nil
		})
	}
	var lines []string
	for file, keys := range findings {
		lines = append(lines, filepath.ToSlash(file)+": "+keys)
	}
	sort.Strings(lines)
	want := []byte(strings.Join(lines, "\n") + "\n")
	if *updateCases {
		if err := os.WriteFile(enFindings, want, 0o644); err != nil {
			t.Fatal(err)
		}
	} else if got, err := os.ReadFile(enFindings); err != nil || !bytes.Equal(got, want) {
		t.Errorf("the findings of the cases differ from %s; review and rewrite it with go test -run TestSyntaxCases -update-cases", enFindings)
	}
	for key := range cenStricter {
		if _, err := os.Stat(filepath.Join("tests", key)); err != nil {
			t.Errorf("cenStricter lists %s, which is no case", key)
		}
	}
	for key := range cenLaxer {
		if _, err := os.Stat(filepath.Join("tests", key)); err != nil {
			t.Errorf("cenLaxer lists %s, which is no case", key)
		}
	}
}

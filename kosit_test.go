package invocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

// ciusRules are the rules of XRechnung 3.0.2 that invocheck reports: all of
// the Schematron but those of the extension (BR-DEX-n).
var ciusRules = regexp.MustCompile(`^(PEPPOL-EN16931-R|BR-DE-)`)

var (
	kositAssert   = regexp.MustCompile(`(?s)<svrl:failed-assert[^>]*\bid="([^"]+)"[^>]*\bflag="([^"]+)"[^>]*\blocation="([^"]+)"`)
	ublIssue      = regexp.MustCompile(`(<cbc:IssueDate[^>]*>)[^<]*(</cbc:IssueDate>)`)
	xrechnungSpec = regexp.MustCompile(`(CustomizationID|ram:ID)[^>]*>\s*urn:cen\.eu:en16931:2017#compliant#urn:xeinkauf\.de:kosit:xrechnung_3\.0\s*<`)
	ciiIssue      = regexp.MustCompile(`(?s)(<ram:IssueDateTime>\s*<udt:DateTimeString format="102">)[^<]*`)
)

// TestXRechnungKoSIT compares invocheck with the Schematron of KoSIT for
// XRechnung 3.0.2, run directly, on its generated test documents: the same
// rules with the same severity at the same place. Set XRECHNUNG_SCHEMATRON to the directory of the release
// xrechnung-3.0.2-schematron-2.1.0, with schematron/ and generated/. The
// documents are of 2018, before XRechnung 3.0, so both sides check them
// with the issue date 2026-01-01.
func TestXRechnungKoSIT(t *testing.T) {
	root := os.Getenv("XRECHNUNG_SCHEMATRON")
	if root == "" {
		t.Skip("XRECHNUNG_SCHEMATRON not set")
	}
	official := map[Format]*engine.Stylesheet{}
	for f, path := range map[Format]string{UBLInvoice: "schematron/ubl/XRechnung-UBL-validation.xsl", CII: "schematron/cii/XRechnung-CII-validation.xsl"} {
		official[f] = compileFile(t, filepath.Join(root, path))
	}
	official[UBLCreditNote] = official[UBLInvoice]
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	files, _ := filepath.Glob(filepath.Join(root, "generated", "*.xml"))
	if len(files) == 0 {
		t.Fatal("no documents in generated/")
	}
	// The test cases of invocheck for XRechnung, too.
	own, _ := filepath.Glob(filepath.Join(xrechnungDir, "*", "*.xml"))
	files = append(files, own...)
	sort.Strings(files)
	differ, compared := 0, 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// Only XRechnung 3.0: the extension is another CIUS, which invocheck
		// does not know yet, and some documents have a wrong identifier on
		// purpose, so that invocheck applies no CIUS.
		if !xrechnungSpec.Match(b) {
			continue
		}
		compared++
		doc := ublIssue.ReplaceAllString(string(b), "${1}2026-01-01${2}")
		doc = ciiIssue.ReplaceAllString(doc, "${1}20260101")
		r := check(t, c, []byte(doc))
		sheet := official[r.Format]
		if sheet == nil {
			continue
		}
		report, err := transform(sheet, doc, nil)
		if err != nil {
			t.Errorf("%s: official: %v", filepath.Base(f), err)
			continue
		}
		want := map[string]bool{}
		for _, m := range kositAssert.FindAllStringSubmatch(report, -1) {
			if ciusRules.MatchString(m[1]) {
				want[m[1]+"/"+m[2]+"@"+kositLocation(m[3])] = true
			}
		}
		got := map[string]bool{}
		for _, fi := range r.Findings {
			if fi.Source == SourceCIUS {
				sev := map[Severity]string{Fatal: "fatal", Warning: "warning"}[fi.Severity]
				loc := fi.Location
				if r.Format == BillingDocument {
					continue
				}
				got[fi.Rule+"/"+sev+"@"+loc] = true
			}
		}
		if a, b := keys(want), keys(got); a != b {
			differ++
			t.Errorf("%s: KoSIT %q, invocheck %q", filepath.Base(f), a, b)
		}
	}
	t.Logf("%d documents, %d compared, %d differ", len(files), compared, differ)
}

func keys(m map[string]bool) string {
	var l []string
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return strings.Join(l, " ")
}

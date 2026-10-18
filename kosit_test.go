package invocheck

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

// kositDiffers lists the documents of KoSIT on which invocheck finds
// otherwise, because its mapping does not take the content over: CII
// documents with a charge on the price (PEPPOL-EN16931-R043, R044, which
// invocheck does not check), whose net price then differs from the gross
// price less the discount (R046), and CII documents with a base quantity on
// the gross price, which the core model does not have (R121, R130).
var kositDiffers = map[string]string{
	"cii-peppol-en16931-r043-1282-code-true.xml":  "R046",
	"cii-peppol-en16931-r043-1284-code-no.xml":    "R046",
	"cii-peppol-en16931-r043-1285-code-yes.xml":   "R046",
	"cii-peppol-en16931-r043-1286-code-1.xml":     "R046",
	"cii-peppol-en16931-r044-1312-code-true.xml":  "R046",
	"cii-peppol-en16931-r044-1313-code-1.xml":     "R046",
	"cii-peppol-en16931-r044-1314-code-yes.xml":   "R046",
	"cii-peppol-en16931-r044-1316-code-no.xml":    "R046",
	"cii-peppol-en16931-r121-1367-code-0.xml":     "R121",
	"cii-peppol-en16931-r130-1-1370-code-C63.xml": "R130",
	"cii-peppol-en16931-r130-1-1372-code-C63.xml": "R130",
}

// ciusRules are the rules of XRechnung 3.0.2 that invocheck checks.
var ciusRules = regexp.MustCompile(`^PEPPOL-EN16931-R(001|005|008|010|020|040|041|042|046|055|061|110|111|120|121|130)$`)

var (
	kositAssert = regexp.MustCompile(`(?s)<svrl:failed-assert[^>]*\bid="([^"]+)"[^>]*\bflag="([^"]+)"`)
	ublIssue    = regexp.MustCompile(`<cbc:IssueDate>[^<]*</cbc:IssueDate>`)
	ciiIssue    = regexp.MustCompile(`(?s)(<ram:IssueDateTime>\s*<udt:DateTimeString format="102">)[^<]*`)
)

// TestXRechnungKoSIT compares invocheck with the Schematron of KoSIT for
// XRechnung 3.0.2 on its generated test documents, for the rules invocheck
// checks. Set XRECHNUNG_SCHEMATRON to the directory of the release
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
	own, _ := filepath.Glob(filepath.Join(xrechnungDir, "PEPPOL-*", "*.xml"))
	files = append(files, own...)
	sort.Strings(files)
	differ, compared := 0, 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(f)
		// Invoices of the extension of XRechnung name another CIUS, which
		// invocheck does not know yet.
		if bytes.Contains(b, []byte("kosit:extension:xrechnung")) {
			continue
		}
		if _, ok := kositDiffers[name]; ok {
			continue
		}
		compared++
		doc := ublIssue.ReplaceAllString(string(b), "<cbc:IssueDate>2026-01-01</cbc:IssueDate>")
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
				want[m[1]+"/"+m[2]] = true
			}
		}
		got := map[string]bool{}
		for _, fi := range r.Findings {
			if fi.Source == SourceCIUS {
				sev := map[Severity]string{Fatal: "fatal", Warning: "warning"}[fi.Severity]
				got[fi.Rule+"/"+sev] = true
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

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
var ciusRules = regexp.MustCompile(`^(PEPPOL-EN16931-R|BR-DE-[0-9]|BR-DE-TMP-|BR-DE-CVD-|BR-TMP-)`)

var (
	kositAssert   = regexp.MustCompile(`(?s)<svrl:failed-assert[^>]*\bid="([^"]+)"[^>]*\bflag="([^"]+)"[^>]*\blocation="([^"]+)"`)
	ublIssue      = regexp.MustCompile(`(<cbc:IssueDate[^>]*>)[^<]*(</cbc:IssueDate>)`)
	xrechnungSpec = regexp.MustCompile(`(CustomizationID|ram:ID)[^>]*>\s*urn:cen\.eu:en16931:2017#compliant#urn:xeinkauf\.de:kosit:xrechnung_3\.0\s*<`)
	ciiIssue      = regexp.MustCompile(`(?s)(<ram:IssueDateTime>\s*<udt:DateTimeString format="102">)[^<]*`)
)

// TestXRechnungKoSIT compares invocheck with the Schematron of KoSIT,
// run directly, for every release of XRechnung 3.0.2 that invocheck knows:
// the same rules with the same severity at the same place. The documents
// are the test instances that KoSIT generated with XML Mutate up to
// release 2.1.0 (directory generated/ of xrechnung-3.0.2-schematron-2.1.0,
// set with XRECHNUNG_GENERATED) and the test cases of invocheck of the
// release. Every document gets an issue date within the validity of the
// release, so that invocheck selects it.
func TestXRechnungKoSIT(t *testing.T) {
	generated := os.Getenv("XRECHNUNG_GENERATED")
	if generated == "" {
		t.Skip("XRECHNUNG_GENERATED not set")
	}
	kositDocs, _ := filepath.Glob(filepath.Join(generated, "*.xml"))
	if len(kositDocs) == 0 {
		t.Fatalf("no documents in %s", generated)
	}
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, ci := range cius {
		if ci.Specification != xrechnung30 {
			continue
		}
		t.Run(ci.Name, func(t *testing.T) {
			official := map[Format]*engine.Stylesheet{UBLInvoice: compileFile(t, ci.UBL), CII: compileFile(t, ci.CII)}
			official[UBLCreditNote] = official[UBLInvoice]
			on := ci.ValidFrom.AddDate(0, 0, 30)
			files := append([]string(nil), kositDocs...)
			for _, suite := range xrechnungSuites {
				if suite.cius == ci.Name {
					own, _ := filepath.Glob(filepath.Join(suite.dir, "*", "*.xml"))
					files = append(files, own...)
				}
			}
			sort.Strings(files)
			differ, compared, malformed := 0, 0, 0
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				// Only XRechnung 3.0: the extension is another CIUS, which
				// invocheck does not know yet, and some documents have a wrong
				// identifier on purpose, so that invocheck applies no CIUS.
				if !xrechnungSpec.Match(b) {
					continue
				}
				doc := ublIssue.ReplaceAllString(string(b), "${1}"+on.Format("2006-01-02")+"${2}")
				doc = ciiIssue.ReplaceAllString(doc, "${1}"+on.Format("20060102"))
				r := check(t, c, []byte(doc))
				// Some documents of XML Mutate have "--" in a comment, which XML
				// does not allow: invocheck does not check them.
				if r.Format == Unknown {
					malformed++
					continue
				}
				compared++
				if r.CIUS != ci.Name {
					t.Errorf("%s: CIUS %q, want %q", filepath.Base(f), r.CIUS, ci.Name)
					continue
				}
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
						sev := map[Severity]string{Fatal: "fatal", Warning: "warning", Info: "information"}[fi.Severity]
						got[fi.Rule+"/"+sev+"@"+fi.Location] = true
					}
				}
				if a, b := keys(want), keys(got); a != b {
					differ++
					t.Errorf("%s: KoSIT %q, invocheck %q", filepath.Base(f), a, b)
				}
			}
			t.Logf("%d documents, %d compared, %d differ, %d not well-formed", len(files), compared, differ, malformed)
		})
	}
}

func keys(m map[string]bool) string {
	var l []string
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return strings.Join(l, " ")
}

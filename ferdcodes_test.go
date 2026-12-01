package invocheck

import (
	"context"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// ferdBehindCEN are the codes that releases of CEN accept which are newer
// than the release in effect when a profile of FeRD became valid, and which
// the code lists of that profile do not know, by CIUS and rule. FeRD takes
// over new code lists only with a new release of its profiles: until then a
// CII invoice with such a code that names the profile breaks its rules
// (FX-SCH-A-n) although it conforms to EN 16931, and gets the verdict
// reject. See docs/deviations.md.
var ferdBehindCEN = map[string]map[string]string{}

func init() {
	codes18 := map[string]string{
		"BR-CL-10": "0249 0250 0251",
		"BR-CL-11": "0249 0250 0251",
		"BR-CL-21": "0249 0250 0251",
		"BR-CL-26": "0249 0250 0251",
		"BR-CL-25": "9960",
		"BR-CL-22": "VATEX-ES-IGIC11 VATEX-ES-IGIC12 VATEX-ES-IGIC13 VATEX-ES-IGIC1TR VATEX-ES-IGIC25 VATEX-ES-IGIC47 VATEX-ES-IGIC90 VATEX-ES-IPSI7 VATEX-ES-IPSI8 VATEX-ES-IVA140BIS VATEX-ES-IVA20 VATEX-ES-IVA21 VATEX-ES-IVA22 VATEX-ES-IVA23/24 VATEX-ES-IVA25 VATEX-ES-N1 VATEX-ES-N2 VATEX-ES-OTROS",
	}
	ferdBehindCEN["ZUGFeRD 2.5.2 BASIC"] = codes18
	ferdBehindCEN["ZUGFeRD 2.5.2 EN16931"] = codes18
}

var ferdEnum = regexp.MustCompile(`<enumeration value="([^"]*)"`)

// TestFeRDCodesBehindCEN compares the code lists of each profile of FeRD
// with the codes that later releases of CEN add.
func TestFeRDCodesBehindCEN(t *testing.T) {
	for _, ci := range cius {
		if !strings.Contains(ci.CII, "/zugferd-") {
			continue
		}
		b, err := os.ReadFile(strings.Replace(ci.CII, ".xslt", "_codedb.xml", 1))
		if err != nil {
			t.Fatal(err)
		}
		known := map[string]bool{}
		for _, m := range ferdEnum.FindAllStringSubmatch(string(b), -1) {
			known[m[1]] = true
		}
		base, _ := releaseFor(ci.ValidFrom.Format("2006-01-02"))
		baseCodes := cenCodes(t, base.CII)
		got := map[string]map[string]bool{}
		for _, rel := range releases {
			if !rel.ValidFrom.After(base.ValidFrom) {
				continue
			}
			for rule, codes := range cenCodes(t, rel.CII) {
				for c := range codes {
					if !baseCodes[rule][c] && !known[c] {
						if got[rule] == nil {
							got[rule] = map[string]bool{}
						}
						got[rule][c] = true
					}
				}
			}
		}
		want := ferdBehindCEN[ci.Name]
		for rule, codes := range got {
			var list []string
			for c := range codes {
				list = append(list, c)
			}
			sort.Strings(list)
			if g := strings.Join(list, " "); g != want[rule] {
				t.Errorf("%s, %s: FeRD lacks %q of later releases of CEN, want %q", ci.Name, rule, g, want[rule])
			}
		}
		for rule, w := range want {
			if got[rule] == nil {
				t.Errorf("%s, %s: FeRD knows %s now", ci.Name, rule, w)
			}
		}
	}
}

// TestFeRDRejectsNewEAS checks what ferdBehindCEN means for an invoice: a
// CII invoice of the profile EN16931 with the new EAS code 9960 conforms
// to EN 16931 with CEN 1.3.17, but breaks the code list of FeRD.
func TestFeRDRejectsNewEAS(t *testing.T) {
	if !strings.Contains(ferdBehindCEN["ZUGFeRD 2.5.2 EN16931"]["BR-CL-25"], "9960") {
		t.Skip("FeRD knows EAS 9960")
	}
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b, err := os.ReadFile("tests/cii/BT-34/valid-seller-address-scheme-valid.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.Replace(string(b), `<ram:URIID schemeID="9930">`, `<ram:URIID schemeID="9960">`, 1)
	if doc == string(b) {
		t.Fatal("the case has no seller endpoint of scheme 9930")
	}
	for _, tc := range []struct {
		issued, cen string
		valid       bool
		verdict     Verdict
		rules       []string
	}{
		{"20261114", "CEN 1.3.16", false, VerdictInvalid, []string{"BR-CL-25", "FX-SCH-A-000582"}},
		{"20261115", "CEN 1.3.17", true, VerdictReject, []string{"FX-SCH-A-000582"}},
	} {
		r, err := c.Check(context.Background(), []byte(ciiIssue.ReplaceAllString(doc, "${1}"+tc.issued)))
		if err != nil {
			t.Fatal(err)
		}
		var fatal []string
		for _, f := range r.Findings {
			if f.Severity == Fatal {
				fatal = append(fatal, f.Rule)
			}
		}
		sort.Strings(fatal)
		if r.EN16931 != tc.cen || r.Valid != tc.valid || r.Verdict != tc.verdict || strings.Join(fatal, " ") != strings.Join(tc.rules, " ") {
			t.Errorf("issued %s: %s, valid %v, verdict %s, fatal %v; want %s, %v, %s, %v",
				tc.issued, r.EN16931, r.Valid, r.Verdict, fatal, tc.cen, tc.valid, tc.verdict, tc.rules)
		}
	}
}

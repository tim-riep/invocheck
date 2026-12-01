package invocheck

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// cenCodeLists names the list of the HTML view (the ShortName of the
// genericode list, see tools/codelistgen) whose codes a rule BR-CL-n of CEN
// checks. Rules missing here check lists without names in the genericode
// files (UNTDID 2005 of BR-CL-06, MIME of BR-CL-24).
var cenCodeLists = map[string]string{
	"BR-CL-01": "1001",
	"BR-CL-03": "Currency",
	"BR-CL-04": "Currency",
	"BR-CL-05": "Currency",
	"BR-CL-07": "1153",
	"BR-CL-08": "Text",
	"BR-CL-10": "ICD",
	"BR-CL-11": "ICD",
	"BR-CL-13": "Item",
	"BR-CL-14": "Country",
	"BR-CL-15": "Country",
	"BR-CL-16": "Payment",
	"BR-CL-17": "5305",
	"BR-CL-18": "5305",
	"BR-CL-19": "Allowance",
	"BR-CL-20": "Charge",
	"BR-CL-21": "ICD",
	"BR-CL-22": "VATEX",
	"BR-CL-23": "Unit",
	"BR-CL-25": "EAS",
	"BR-CL-26": "ICD",
}

// cenCodesBeyondLists are codes that releases of CEN accept although no
// genericode release has them, by list: the HTML view shows them bare. The
// currencies MRO (up to CEN 1.3.14.2) and STD, withdrawn from ISO 4217;
// category B of UNCL 5305 (split payment in Italy); the scheme SEPA in the
// ICD list of BR-CL-10 in UBL; the country AN in CII; the EAS codes 0219
// and 0220.
var cenCodesBeyondLists = map[string][]string{
	"Currency": {"MRO", "STD"},
	"5305":     {"B"},
	"ICD":      {"SEPA"},
	"Country":  {"AN"},
	"EAS":      {"0219", "0220"},
}

// cenCodesAwaitingList are the codes that CEN 1.3.17 takes over from the
// genericode release 18.0 (effective 15 November 2026). codelistgen has not
// read that release yet: it could not be downloaded when 1.3.17 was taken
// over. Generate visualization/billing-to-html-codes.xsl with it (see Code
// lists in the README) and empty this map; the test fails for every code
// here that has a name.
var cenCodesAwaitingList = map[string][]string{
	"ICD": {"0249", "0250", "0251"},
	"EAS": {"9960"},
	"VATEX": {
		"VATEX-ES-IGIC11", "VATEX-ES-IGIC12", "VATEX-ES-IGIC13", "VATEX-ES-IGIC1TR",
		"VATEX-ES-IGIC25", "VATEX-ES-IGIC47", "VATEX-ES-IGIC90", "VATEX-ES-IPSI7",
		"VATEX-ES-IPSI8", "VATEX-ES-IVA140BIS", "VATEX-ES-IVA20", "VATEX-ES-IVA21",
		"VATEX-ES-IVA22", "VATEX-ES-IVA23/24", "VATEX-ES-IVA25", "VATEX-ES-N1",
		"VATEX-ES-N2", "VATEX-ES-OTROS",
	},
}

var (
	cenTestAttr  = regexp.MustCompile(`<svrl:failed-assert test="([^"]*)"`)
	cenCodeSet   = regexp.MustCompile(`contains\(\s*'([^']*)'`)
	htmlCodeList = regexp.MustCompile(`(?s)<list xmlns="" name="([^"]+)">(.*?)</list>`)
	htmlCode     = regexp.MustCompile(`<c k="([^"]*)">`)
)

// cenCodes returns, per rule BR-CL-n, the codes that the stylesheet at path
// accepts: the space separated lists of its tests.
func cenCodes(t *testing.T, path string) map[string]map[string]bool {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]bool{}
	for _, block := range cenAssert.FindAllString(string(b), -1) {
		id, test := cenID.FindStringSubmatch(block), cenTestAttr.FindStringSubmatch(block)
		if id == nil || test == nil || !strings.HasPrefix(id[1], "BR-CL-") {
			continue
		}
		rule := strings.TrimSpace(id[1])
		for _, set := range cenCodeSet.FindAllStringSubmatch(test[1], -1) {
			for _, code := range strings.Fields(set[1]) {
				if out[rule] == nil {
					out[rule] = map[string]bool{}
				}
				out[rule][code] = true
			}
		}
	}
	return out
}

// TestCENCodesHaveNames makes sure that the HTML view names every code that
// a release of CEN accepts. A new release of CEN brings the code lists of a
// new genericode release; when this test fails, run tools/codelistgen on
// that release (see Code lists in the README).
func TestCENCodesHaveNames(t *testing.T) {
	b, err := os.ReadFile("visualization/billing-to-html-codes.xsl")
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]map[string]bool{}
	for _, m := range htmlCodeList.FindAllStringSubmatch(string(b), -1) {
		named[m[1]] = map[string]bool{}
		for _, c := range htmlCode.FindAllStringSubmatch(m[2], -1) {
			named[m[1]][c[1]] = true
		}
	}
	accepted := map[string]bool{} // list|code accepted by some release
	exempt := map[string]bool{}
	for _, m := range []map[string][]string{cenCodesBeyondLists, cenCodesAwaitingList} {
		for list, codes := range m {
			for _, c := range codes {
				if named[list][c] {
					t.Errorf("%s %s has a name in the HTML view now: remove it from the exceptions", list, c)
				}
				exempt[list+"|"+c] = true
			}
		}
	}
	for _, rel := range releases {
		seen := map[string]bool{}
		for _, path := range []string{rel.UBL, rel.CII} {
			for rule, codes := range cenCodes(t, path) {
				seen[rule] = true
				list, ok := cenCodeLists[rule]
				if !ok {
					continue
				}
				if named[list] == nil {
					t.Errorf("%s: list %s of %s is not in the HTML view", rel.Version, list, rule)
					continue
				}
				var missing []string
				for c := range codes {
					accepted[list+"|"+c] = true
					if !named[list][c] && !exempt[list+"|"+c] {
						missing = append(missing, c)
					}
				}
				if len(missing) > 0 {
					sort.Strings(missing)
					t.Errorf("CEN %s, %s (%s): codes without a name in the HTML view: %s", rel.Version, rule, path, strings.Join(missing, " "))
				}
			}
		}
		// The rules must still be found, or the test checks nothing.
		for rule := range cenCodeLists {
			if !seen[rule] {
				t.Errorf("CEN %s: no codes found for %s", rel.Version, rule)
			}
		}
	}
	for k := range exempt {
		if !accepted[k] {
			t.Errorf("%s is accepted by no release of CEN: remove it from the exceptions", k)
		}
	}
}

// cenSyntaxDiff are the codes that the UBL and the CII stylesheet of a
// release of CEN accept differently, by rule: "UBL only: ... | CII only: ...".
// BR-CL-06 checks UNTDID 2005 in UBL and UNTDID 2475 in CII, by design of
// the bindings; SEPA is in the ICD list of BR-CL-10 in UBL only. Up to CEN
// 1.3.16 the CII stylesheet also had the old text subject codes BAT to CCO
// (BR-CL-08) and the country AN instead of SS (BR-CL-14, BR-CL-15); 1.3.17
// aligned them. invocheck takes the stylesheets over unchanged, so these
// differences are its own as well.
func cenSyntaxDiff(version string) map[string]string {
	d := map[string]string{
		"BR-CL-06": "UBL only: 3 35 432 | CII only: 29 5 72",
		"BR-CL-10": "UBL only: SEPA | CII only: ",
	}
	switch version {
	case "1.3.13", "1.3.14.2", "1.3.15", "1.3.16":
		d["BR-CL-08"] = "UBL only:  | CII only: BAT BAU BAV BAW BAX BAY BAZ BBA BBB BMF BMG BMH CCJ CCK CCL CCM CCN CCO"
		d["BR-CL-14"] = "UBL only: SS | CII only: AN"
		d["BR-CL-15"] = "UBL only: SS | CII only: AN"
	}
	return d
}

// TestCENCodesUBLAndCII compares the code lists of the UBL and the CII
// stylesheet of every release of CEN, so that a new release that lets the
// two syntaxes drift apart (or together) is noticed and documented.
func TestCENCodesUBLAndCII(t *testing.T) {
	for _, rel := range releases {
		u, c := cenCodes(t, rel.UBL), cenCodes(t, rel.CII)
		got := map[string]string{}
		for _, m := range []map[string]map[string]bool{u, c} {
			for rule := range m {
				var ubl, cii []string
				for k := range u[rule] {
					if !c[rule][k] {
						ubl = append(ubl, k)
					}
				}
				for k := range c[rule] {
					if !u[rule][k] {
						cii = append(cii, k)
					}
				}
				if len(ubl)+len(cii) > 0 {
					sort.Strings(ubl)
					sort.Strings(cii)
					got[rule] = "UBL only: " + strings.Join(ubl, " ") + " | CII only: " + strings.Join(cii, " ")
				}
			}
		}
		want := cenSyntaxDiff(rel.Version)
		for rule, g := range got {
			if want[rule] != g {
				t.Errorf("CEN %s, %s: %s, want %q", rel.Version, rule, g, want[rule])
			}
		}
		for rule, w := range want {
			if _, ok := got[rule]; !ok {
				t.Errorf("CEN %s, %s: UBL and CII agree now, want %s", rel.Version, rule, w)
			}
		}
	}
}

package invocheck

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// validVATIDs are VAT identifiers with a right check digit, at least one per
// state, mostly the examples of python-stdnum.
var validVATIDs = []string{
	"ATU13585627",
	"BE0403019261", "BE403019261",
	"BG175074752", "BG7523169263", "BG8032056031",
	"CY10259033P",
	"CZ25123891", "CZ7103192745", "CZ640903926",
	"DE136695976",
	"DK13585628",
	"EE100931558", "EE100594102",
	"EL094259216",
	"ESA13585625", "ES54362315K", "ESX2482300W", "ESB58378431",
	"FI20774740",
	"FR40303265045", "FR23334175221", "FRK7399859412",
	"HR33392005961",
	"HU12892312",
	"IE6433435F", "IE8Z49289F", "IE6433435OA",
	"IT00743110157",
	"LT119511515", "LT100001919017",
	"LU15027442",
	"LV40003521600", "LV16117519997",
	"MT11679112",
	"NL004495445B01", "NL000099998B57",
	"PL8567346215",
	"PT501964843",
	"RO18547290", "RO11198699",
	"SE123456789701",
	"SI50223054",
	"SK2021853504",
	"XI980780684", "XIGD100",
	"de 136.695-976",
}

// vatRules runs the rules on a BillingDocument with the seller VAT
// identifier v and returns the rules that fail.
func vatRules(t *testing.T, c *Checker, v string) []string {
	t.Helper()
	doc := `<BillingDocument xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe"><Seller><VATIdentifier>` + v + `</VATIdentifier></Seller></BillingDocument>`
	out, err := transform(c.rules, doc, nil)
	if err != nil {
		t.Fatalf("%s: %v", v, err)
	}
	fs, err := parseSVRL(out, "en", SourceRules)
	if err != nil {
		t.Fatal(err)
	}
	var rules []string
	for _, f := range fs {
		if f.Severity != Warning || f.Location != "/BillingDocument[1]/Seller[1]/VATIdentifier[1]" || !strings.Contains(f.Message, v) {
			t.Errorf("%s: %+v", v, f)
		}
		rules = append(rules, f.Rule)
	}
	return rules
}

// mistype changes the last character of a VAT identifier.
func mistype(v string) string {
	last := v[len(v)-1]
	switch {
	case last >= '0' && last <= '8':
		last++
	case last == '9':
		last = '0'
	case last >= 'A' && last < 'W':
		last++
	default:
		last = 'A'
	}
	return v[:len(v)-1] + string(last)
}

// TestVATIDsStdnum checks the VAT identifiers that python-stdnum collected
// online as valid, in tests/test_eu_vat.doctest of its repository, set with
// INVOCHECK_STDNUM_VAT. Only the short forms are reported, which stdnum
// fills with zeros and the states do not use, and a Romanian personal
// number (CNP), which is no VAT identifier.
func TestVATIDsStdnum(t *testing.T) {
	path := os.Getenv("INVOCHECK_STDNUM_VAT")
	if path == "" {
		t.Skip("INVOCHECK_STDNUM_VAT not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	s = s[strings.Index(s, "should all be valid numbers."):]
	s = s[strings.Index(s, "'''")+3:]
	s = s[:strings.Index(s, "'''")]
	clean := regexp.MustCompile(`[ ./:()-]`)
	short := map[string]bool{"EL94051189": true, "NL00449544B01": true, "NL4495445B01": true, "NL68357370B01": true, "RO1630615123457": true}
	c := shared(t)
	n := 0
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "..."))
		if l == "" {
			continue
		}
		v := strings.ToUpper(clean.ReplaceAllString(l, ""))
		n++
		want := ""
		if short[v] {
			want = "BR-INVOCHECK-1"
		}
		if got := strings.Join(vatRules(t, c, v), " "); got != want {
			t.Errorf("%s: %q, want %q", v, got, want)
		}
	}
	t.Logf("%d VAT identifiers", n)
}

func TestVATIDs(t *testing.T) {
	c := shared(t)
	// Forms that are only checked for their structure.
	unchecked := map[string]bool{"FRK7399859412": true, "XIGD100": true, "CZ640903926": true, "LV16117519997": true}
	for _, v := range validVATIDs {
		if got := vatRules(t, c, v); len(got) > 0 {
			t.Errorf("%s: %v", v, got)
		}
		if unchecked[v] || strings.Contains(v, " ") {
			continue
		}
		m := mistype(v)
		if strings.HasPrefix(v, "NL") {
			// The suffix B01 is no part of the check.
			m = mistype(v[:11]) + v[11:]
		}
		if got := vatRules(t, c, m); strings.Join(got, " ") != "BR-INVOCHECK-2" && strings.Join(got, " ") != "BR-INVOCHECK-1" {
			t.Errorf("%s (mistyped from %s): %v", m, v, got)
		}
	}
	for v, want := range map[string]string{
		"DE12345678":      "BR-INVOCHECK-1", // too short
		"DE012345678":     "BR-INVOCHECK-1", // leading 0
		"ATU1358562":      "BR-INVOCHECK-1",
		"NL004495445A01":  "BR-INVOCHECK-1",
		"DE123456789":     "BR-INVOCHECK-2",
		"RO1630615123457": "BR-INVOCHECK-1", // a personal number (CNP), no VAT identifier
		"GB123456789":     "",               // not an EU state
		"CHE123456789":    "",
	} {
		if got := strings.Join(vatRules(t, c, v), " "); got != want {
			t.Errorf("%s: %q, want %q", v, got, want)
		}
	}
}

// TestVATRuleInReport checks a mistyped VAT identifier in a UBL invoice: a
// warning at its place in the UBL document, linked to the value in the
// report, and the invoice stays valid.
func TestVATRuleInReport(t *testing.T) {
	src, err := os.ReadFile("tests/ubl/BASE/valid-totals-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.Replace(string(src), "DE123456788", "DE123456789", 1)
	r := check(t, shared(t), []byte(doc))
	if !r.Valid || len(r.Findings) != 1 {
		t.Fatalf("valid=%v %+v", r.Valid, r.Findings)
	}
	f := r.Findings[0]
	if f.Rule != "BR-INVOCHECK-2" || f.Source != SourceRules || f.Severity != Warning ||
		f.Location != "/Invoice[1]/cac:AccountingSupplierParty[1]/cac:Party[1]/cac:PartyTaxScheme[1]/cbc:CompanyID[1]" || f.Line == 0 {
		t.Errorf("%+v", f)
	}
	if !strings.Contains(string(r.HTML), `href="#finding-1"`) {
		t.Error("finding not linked to the value")
	}
}

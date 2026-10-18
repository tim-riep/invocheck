package invocheck

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var updateInvocheckCases = flag.Bool("update-invocheck-cases", false, "rewrite the generated test cases in tests/invocheck")

// tests/invocheck holds the test cases of the rules of invocheck, in UBL and
// CII, one directory per rule, as tests/cases does for EN 16931:
//
//	tests/invocheck/<RULE>/valid-<name>.xml     must be valid
//	tests/invocheck/<RULE>/invalid-<name>.xml   must report exactly <RULE>
//	                                            and the rules of a comment
//	                                            <!-- rules: ... -->
//
// Most cases are generated from the BASE case of tests/ubl and tests/cii
// with another VAT identifier of the seller, by TestInvocheckCases with
// -update-invocheck-cases. The VAT identifiers are made up: fixed digits
// with the right check character. Cases written by hand stay as they are.

const invocheckCasesDir = "tests/invocheck"

// vatCases are the VAT identifiers per state: a valid one, and the same with
// a wrong check character. EL is Greece, XI Northern Ireland.
var vatCases = []struct{ state, valid, wrong string }{
	{"AT", "ATU12345675", "ATU12345676"},
	{"BE", "BE0123456749", "BE0123456748"},
	{"BG", "BG123456786", "BG123456787"},
	{"CY", "CY23456789U", "CY23456789V"},
	{"CZ", "CZ12345679", "CZ12345678"},
	{"DE", "DE123456788", "DE123456789"},
	{"DK", "DK12345674", "DK12345675"},
	{"EE", "EE101234568", "EE101234569"},
	{"EL", "EL123456783", "EL123456784"},
	{"ES", "ESA12345674", "ESA12345675"},
	{"FI", "FI12345671", "FI12345672"},
	{"FR", "FR32123456789", "FR33123456789"},
	{"HR", "HR12345678903", "HR12345678904"},
	{"HU", "HU12345676", "HU12345677"},
	{"IE", "IE1234567T", "IE1234567U"},
	{"IT", "IT12345678903", "IT12345678904"},
	{"LT", "LT123456715", "LT123456716"},
	{"LU", "LU12345613", "LU12345614"},
	{"LV", "LV41234567891", "LV41234567892"},
	{"MT", "MT12345671", "MT12345672"},
	{"NL", "NL123456782B01", "NL123456783B01"},
	{"PL", "PL2234567895", "PL2234567896"},
	{"PT", "PT123456789", "PT123456780"},
	{"RO", "RO12345674", "RO12345675"},
	{"SE", "SE123456789701", "SE123456788701"},
	{"SI", "SI12345679", "SI12345670"},
	{"SK", "SK2123456786", "SK2123456787"},
	{"XI", "XI123456727", "XI123456728"},
}

// generatedCase is a case with the seller VAT identifier vat, the buyer
// VAT identifier buyer, or the specification identifier (BT-24) spec, in
// both syntaxes.
type generatedCase struct {
	rule, name, about string
	vat, buyer        string
	spec              string
}

func generatedCases() []generatedCase {
	var out []generatedCase
	for _, c := range vatCases {
		s := strings.ToLower(c.state)
		out = append(out,
			generatedCase{"BR-INVOCHECK-2", "valid-" + s, "a right VAT identifier of the seller", c.valid, "", ""},
			generatedCase{"BR-INVOCHECK-2", "invalid-" + s, "a VAT identifier of the seller with a wrong check character", c.wrong, "", ""},
			// A letter more is no structure of any state.
			generatedCase{"BR-INVOCHECK-1", "invalid-" + s, "a VAT identifier of the seller with a letter too many", c.valid + "X", "", ""},
		)
	}
	return append(out,
		generatedCase{"BR-INVOCHECK-1", "valid-separators", "spaces, dots and hyphens in the VAT identifier of the seller", "DE 123.456-788", "", ""},
		generatedCase{"BR-INVOCHECK-1", "valid-not-eu", "a VAT identifier of the seller of a state outside the EU", "GB123456789", "", ""},
		generatedCase{"BR-INVOCHECK-1", "invalid-leading-zero", "a German VAT identifier of the seller starting with 0", "DE012345678", "", ""},
		generatedCase{"BR-INVOCHECK-2", "invalid-buyer", "a VAT identifier of the buyer (BT-48) with a wrong check character", "", "FR33123456789", ""},
		generatedCase{"BR-INVOCHECK-4", "invalid-minimum", "the profile MINIMUM of Factur-X / ZUGFeRD 2.1", "", "", "urn:factur-x.eu:1p0:minimum"},
		generatedCase{"BR-INVOCHECK-4", "invalid-basicwl", "the profile BASIC WL of Factur-X / ZUGFeRD 2.1", "", "", "urn:factur-x.eu:1p0:basicwl"},
		generatedCase{"BR-INVOCHECK-4", "invalid-minimum-zugferd-2p0", "the profile MINIMUM of ZUGFeRD 2.0", "", "", "urn:zugferd.de:2p0:minimum"},
		generatedCase{"BR-INVOCHECK-4", "invalid-basicwl-zugferd-2p0", "the profile BASIC WL of ZUGFeRD 2.0", "", "", "urn:zugferd.de:2p0:basicwl"},
	)
}

var generatedComment = regexp.MustCompile(`<!-- Generated from tests/cases/BASE/valid-totals-full.xml by TestSyntaxCases. -->`)

// render writes a generated case in a syntax from its BASE case.
func (g generatedCase) render(t *testing.T, syntax string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("tests", syntax, "BASE", "valid-totals-full.xml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	what := g.vat
	if g.buyer != "" {
		what = g.buyer
	}
	from, to := "DE123456788", g.vat
	if g.buyer != "" {
		from, to = "FR32123456789", g.buyer
	}
	if g.spec != "" {
		what = g.spec
		from, to = ">urn:cen.eu:en16931:2017<", ">"+g.spec+"<"
	}
	if !strings.Contains(s, from) {
		t.Fatalf("%s: %s not found", syntax, from)
	}
	s = strings.Replace(s, from, to, 1)
	if !generatedComment.MatchString(s) {
		t.Fatalf("%s: no comment to replace", syntax)
	}
	header := "<!-- Generated by TestInvocheckCases: " + g.about + ", " + what + ". -->"
	return []byte(generatedComment.ReplaceAllLiteralString(s, header))
}

// TestInvocheckCases keeps the generated cases current and checks every case
// of tests/invocheck.
func TestInvocheckCases(t *testing.T) {
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	generated := map[string]bool{}
	for _, g := range generatedCases() {
		for _, syntax := range []string{"ubl", "cii"} {
			file := filepath.Join(invocheckCasesDir, g.rule, g.name+"-"+syntax+".xml")
			generated[file] = true
			want := g.render(t, syntax)
			if *updateInvocheckCases {
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, want, 0o644); err != nil {
					t.Fatal(err)
				}
			} else if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, want) {
				t.Errorf("%s is not what TestInvocheckCases writes, rewrite it with -update-invocheck-cases", file)
			}
		}
	}

	files, _ := filepath.Glob(filepath.Join(invocheckCasesDir, "*", "*.xml"))
	if len(files) == 0 {
		t.Fatal("no cases in " + invocheckCasesDir)
	}
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte("Generated by TestInvocheckCases")) && !generated[f] {
			t.Errorf("%s was generated but is no longer a case: delete it", f)
		}
		rule := filepath.Base(filepath.Dir(f))
		name := filepath.Base(f)
		var want []string
		switch {
		case strings.HasPrefix(name, "invalid-"):
			want = expectedRules(rule, string(b))
		case !strings.HasPrefix(name, "valid-"):
			t.Errorf("%s: the name must start with valid- or invalid-", f)
			continue
		}
		sort.Strings(want)
		r := check(t, c, b)
		wanted := map[string]bool{}
		for _, w := range want {
			wanted[w] = true
		}
		seen := map[string]bool{}
		var got []string
		for _, f := range r.Findings {
			// Warnings, as R008 of FeRD on every CII invoice without delivery,
			// count only where the case expects them.
			if f.Severity != Fatal && !wanted[f.Rule] {
				continue
			}
			rule := f.Rule
			if rule == "" {
				rule = "(structural)"
			}
			if !seen[rule] {
				seen[rule] = true
				got = append(got, rule)
			}
		}
		sort.Strings(got)
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: %v, want %v", f, got, want)
		}
		if r.Valid != (len(want) == 0) {
			t.Errorf("%s: valid=%v", f, r.Valid)
		}
	}
}

package invocheck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// cenExample is what en16931-xsd expects of an example of the CEN
// repository: the rules of the syntax checks that fail, and whether the
// mapped document is schema valid. It follows en16931-xsd/tests/cii_test.go.
type cenExample struct {
	checks []string
	valid  bool
}

var cenExamples = map[string]map[string]cenExample{
	"ubl": {
		"FT G2G_TD01 con Allegato, Bonifico e Split Payment.xml": {nil, false},
		"guide-example2.xml":        {nil, false},
		"ubl-tc434-example2.xml":    {nil, false},
		"issue116.xml":              {[]string{"UBL-MAP-0"}, false},
		"ubl-tc434-example5.xml":    {[]string{"UBL-MAP-0"}, true},
		"ubl-tc434-creditnote1.xml": {nil, false},
	},
	"cii": {
		"CII_business_example_01.xml":    {[]string{"CII-MAP-1"}, true},
		"CII_example2.xml":               {[]string{"CII-MAP-1"}, true},
		"CII_example5.xml":               {[]string{"CII-MAP-0", "CII-MAP-1"}, true},
		"CII-BR-CO-10-RoundingIssue.xml": {nil, false},
		"CII_business_example_02.xml":    {nil, false},
		"XRechnung-O.xml":                {[]string{"CII-MAP-0"}, false},
		"huf_example_cii.xml":            {[]string{"CII-MAP-0"}, false},
	},
}

// TestCENExamples checks the examples of the CEN repository
// eInvoicing-EN16931, set with EN16931_CEN_EXAMPLES to its root. Its CEN
// validation artefacts (ubl/xslt, cii/xslt) are run as well.
func TestCENExamples(t *testing.T) {
	root := os.Getenv("EN16931_CEN_EXAMPLES")
	if root == "" {
		t.Skip("EN16931_CEN_EXAMPLES not set")
	}
	c, err := New(Options{CENArtefacts: root})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if ubl, cii := c.HasCEN(); !ubl || !cii {
		t.Fatalf("CEN artefacts not found in %s: ubl=%v cii=%v", root, ubl, cii)
	}
	for syntax, expected := range cenExamples {
		t.Run(syntax, func(t *testing.T) {
			files, _ := filepath.Glob(filepath.Join(root, syntax, "examples", "*"))
			if len(files) == 0 {
				t.Fatalf("no examples in %s", filepath.Join(root, syntax, "examples"))
			}
			sort.Strings(files)
			for _, f := range files {
				name := filepath.Base(f)
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				want, listed := expected[name]
				if !listed {
					want = cenExample{nil, true}
				}
				r := check(t, c, b)
				syn := map[string]bool{}
				schemaValid := true
				cen := 0
				for _, f := range r.Findings {
					switch f.Source {
					case SourceSyntax:
						syn[f.Rule] = true
					case SourceSchema:
						schemaValid = false
					case SourceCEN:
						if f.Rule == "" {
							t.Errorf("%s: CEN finding without rule: %+v", name, f)
						}
						cen++
					default:
						t.Errorf("%s: %+v", name, f)
					}
				}
				var got []string
				for r := range syn {
					got = append(got, r)
				}
				sort.Strings(got)
				if strings.Join(got, " ") != strings.Join(want.checks, " ") {
					t.Errorf("%s: syntax checks fail with %v, want %v", name, got, want.checks)
				}
				if schemaValid != want.valid {
					t.Errorf("%s: schema valid=%v, want %v", name, schemaValid, want.valid)
				}
				t.Logf("%s: %d findings of the CEN artefacts", name, cen)
			}
		})
	}
}

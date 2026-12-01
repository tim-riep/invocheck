package invocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	cenTestSet    = regexp.MustCompile(`(?s)<test(?:\s[^>]*)?>(.*?)</test>`)
	cenTestAssert = regexp.MustCompile(`(?s)<assert>(.*?)</assert>`)
	cenTestExpect = regexp.MustCompile(`<(success|error|warning)(?:\s+number="(\d+)")?\s*>\s*([^<\s]+)\s*</(?:success|error|warning)>`)
)

// cenUnitTestsWrong are expectations of the unit tests of a release of CEN
// that its own stylesheets do not meet, as "file/test/rule". In 1.3.13 and
// 1.3.15 the second test of Invoice-unit-UBL/BR-CL-10.xml expects ICD 0233
// and 0241 to be unknown, but the code lists of the release have them; CEN
// changed them to 0280 in later releases.
var cenUnitTestsWrong = map[string]map[string]bool{
	"1.3.13": {"BR-CL-10.xml/2/BR-CL-10": true},
	"1.3.15": {"BR-CL-10.xml/2/BR-CL-10": true},
}

// TestCENUnitTests runs the unit tests of CEN (the folder test/ of
// eInvoicing-EN16931 at the tag of a release) with the stylesheets of that
// release on the XSLT engine of invocheck: every rule that a test expects to
// succeed must not fire, every rule it expects to fail must fire, as often
// as it says. It checks the engine against the expectations of CEN.
//
//	EN16931_CEN_TESTS=.../eInvoicing-EN16931/test [EN16931_CEN_TESTS_RELEASE=1.3.17] go test -run TestCENUnitTests
//
// The release defaults to the latest.
func TestCENUnitTests(t *testing.T) {
	dir := os.Getenv("EN16931_CEN_TESTS")
	if dir == "" {
		t.Skip("EN16931_CEN_TESTS not set")
	}
	rel := releases[len(releases)-1]
	if v := os.Getenv("EN16931_CEN_TESTS_RELEASE"); v != "" {
		found := false
		for _, r := range releases {
			if r.Version == v {
				rel, found = r, true
			}
		}
		if !found {
			t.Fatalf("no release %s", v)
		}
	}
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	suites := []struct{ glob, sheet string }{
		{"Invoice-unit-UBL/*.xml", rel.UBL},
		{"CreditNote-unit-UBL/*.xml", rel.UBL},
		{"cii/*.xml", rel.CII},
	}
	tests, expectations := 0, 0
	wrong := map[string]bool{}
	for _, s := range suites {
		files, _ := filepath.Glob(filepath.Join(dir, s.glob))
		if len(files) == 0 {
			t.Errorf("no tests in %s", filepath.Join(dir, s.glob))
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for i, m := range cenTestSet.FindAllStringSubmatch(string(b), -1) {
				a := cenTestAssert.FindStringSubmatch(m[1])
				if a == nil {
					continue
				}
				doc := `<?xml version="1.0" encoding="UTF-8"?>` + strings.TrimSpace(strings.Replace(m[1], a[0], "", 1))
				report, err := transform(c.cen[s.sheet], doc, nil)
				if err != nil {
					t.Errorf("%s, test %d: %v", filepath.Base(f), i+1, err)
					continue
				}
				findings, err := parseSVRL(report, "en", SourceEN16931)
				if err != nil {
					t.Fatal(err)
				}
				fired := map[string]int{}
				for _, fi := range findings {
					fired[fi.Rule]++
				}
				tests++
				for _, e := range cenTestExpect.FindAllStringSubmatch(a[1], -1) {
					kind, rule := e[1], e[3]
					expectations++
					if key := filepath.Base(f) + "/" + strconv.Itoa(i+1) + "/" + rule; cenUnitTestsWrong[rel.Version][key] {
						wrong[key] = true
						continue
					}
					switch {
					case kind == "success" && fired[rule] > 0:
						t.Errorf("%s, test %d: %s fired %d times, CEN expects success", filepath.Base(f), i+1, rule, fired[rule])
					case kind != "success" && fired[rule] == 0:
						t.Errorf("%s, test %d: %s did not fire, CEN expects %s", filepath.Base(f), i+1, rule, kind)
					case kind != "success" && e[2] != "":
						if n, _ := strconv.Atoi(e[2]); fired[rule] != n {
							t.Errorf("%s, test %d: %s fired %d times, CEN expects %d", filepath.Base(f), i+1, rule, fired[rule], n)
						}
					}
				}
			}
		}
	}
	t.Logf("CEN %s: %d tests, %d expectations", rel.Version, tests, expectations)
	for key := range cenUnitTestsWrong[rel.Version] {
		if !wrong[key] {
			t.Errorf("CEN %s: no test %s, remove it from cenUnitTestsWrong", rel.Version, key)
		}
	}
	if tests == 0 {
		t.Error("no tests run")
	}
}

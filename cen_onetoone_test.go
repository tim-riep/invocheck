package invocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCENOneToOne checks that invocheck reports exactly what the artefacts
// of CEN report, run directly: for every invoice the release that applies on
// its issue date, the same rules with the same severity at the same place.
// The invoices are the cases of tests/ubl and tests/cii, the documents of
// tests/scenarios and, with
// EN16931_CEN_EXAMPLES set to a directory, every XML file below it, for
// example the folders examples/ of the releases of CEN.
func TestCENOneToOne(t *testing.T) {
	files, _ := filepath.Glob("tests/ubl/*/*.xml")
	cii, _ := filepath.Glob("tests/cii/*/*.xml")
	files = append(files, cii...)
	scenarios, _ := filepath.Glob(scenariosDir + "/*/*valid-*.xml")
	files = append(files, scenarios...)
	warned, _ := filepath.Glob(scenariosDir + "/*/warning-*.xml")
	files = append(files, warned...)
	if dir := os.Getenv("EN16931_CEN_EXAMPLES"); dir != "" {
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".xml") {
				files = append(files, p)
			}
			return nil
		})
	}
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	compared, differ, findings := 0, 0, 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		r := check(t, c, b)
		if r.Format != UBLInvoice && r.Format != UBLCreditNote && r.Format != CII {
			continue
		}
		rel, _ := releaseFor(issueDate(b, r.Format))
		if r.EN16931 != rel.Name() {
			t.Errorf("%s: %q checked, want %q", f, r.EN16931, rel.Name())
			continue
		}
		path := rel.UBL
		if r.Format == CII {
			path = rel.CII
		}
		report, err := transform(c.cen[path], string(b), nil)
		if err != nil {
			continue // invocheck reports the failure, see the cases
		}
		cen, err := parseSVRL(report, "en", SourceEN16931)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]bool{}
		for _, fi := range cen {
			want[fi.Rule+"/"+fi.Severity.String()+"@"+kositLocation(fi.Location)] = true
		}
		got := map[string]bool{}
		for _, fi := range r.Findings {
			if fi.Source == SourceEN16931 {
				got[fi.Rule+"/"+fi.Severity.String()+"@"+fi.Location] = true
			}
		}
		compared++
		findings += len(want)
		if a, b := keys(want), keys(got); a != b {
			differ++
			t.Errorf("%s: CEN %q, invocheck %q", f, a, b)
		}
	}
	t.Logf("%d invoices compared, %d differ, %d findings of CEN", compared, differ, findings)
}

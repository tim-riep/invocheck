package invocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestZUGFeRDExamples checks the example invoices of ZUGFeRD (the XML of
// the directory Beispiele of the German package of FeRD, set with
// ZUGFERD_EXAMPLES): those of the profiles MINIMUM and BASIC WL break
// BR-INVOCHECK-4, no other does.
func TestZUGFeRDExamples(t *testing.T) {
	dir := os.Getenv("ZUGFERD_EXAMPLES")
	if dir == "" {
		t.Skip("ZUGFERD_EXAMPLES not set")
	}
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	n := 0
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".xml") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		n++
		s := string(b)
		want := strings.Contains(s, ">urn:factur-x.eu:1p0:minimum<") || strings.Contains(s, ">urn:factur-x.eu:1p0:basicwl<")
		got := false
		for _, f := range check(t, c, b).Findings {
			got = got || f.Rule == "BR-INVOCHECK-4"
		}
		if got != want {
			t.Errorf("%s: BR-INVOCHECK-4 %v, want %v", path, got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatalf("no examples in %s", dir)
	}
	t.Logf("%d examples", n)
}

// TestZUGFeRDFeRD compares invocheck with the Schematron of FeRD for each
// profile of ZUGFeRD it knows, run directly: the same rules of the profile
// (FX-SCH-A-n) with the same severity at the same place. The documents are
// the examples of ZUGFeRD in CII (ZUGFERD_EXAMPLES), each declared in the
// profile and issued within its validity, and the cases of invocheck. The
// profile EN16931 is compared where invocheck checks it: on invoices that
// conform to EN 16931.
func TestZUGFeRDFeRD(t *testing.T) {
	dir := os.Getenv("ZUGFERD_EXAMPLES")
	if dir == "" {
		t.Skip("ZUGFERD_EXAMPLES not set")
	}
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var examples []string
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".xml") {
			examples = append(examples, path)
		}
		return nil
	})
	spec := regexp.MustCompile(`(<ram:GuidelineSpecifiedDocumentContextParameter>\s*<ram:ID>)[^<]*`)
	for _, ci := range cius {
		if !strings.Contains(ci.CII, "/zugferd-") {
			continue
		}
		t.Run(ci.Name, func(t *testing.T) {
			official := compileFile(t, ci.CII)
			files := append([]string(nil), examples...)
			for _, suite := range ciusSuites() {
				if suite.cius == ci.Name {
					own, _ := filepath.Glob(filepath.Join(suite.dir, "*", "*.xml"))
					files = append(files, own...)
				}
			}
			on := ci.ValidFrom.AddDate(0, 0, 30).Format("20060102")
			compared, differ, rules, skipped := 0, 0, 0, 0
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				doc := string(b)
				if !strings.Contains(doc, "CrossIndustryInvoice") || strings.Contains(f, "BR-INVOCHECK-3") {
					continue
				}
				named := false
				for _, a := range ci.Aliases {
					named = named || strings.Contains(doc, ">"+a+"<")
				}
				if !named {
					doc = spec.ReplaceAllString(doc, "${1}"+ci.Specification)
				}
				doc = ciiIssue.ReplaceAllString(doc, "${1}"+on)
				r := check(t, c, []byte(doc))
				if r.CIUS != ci.Name {
					if ci.Shared && !r.Valid {
						skipped++
						continue
					}
					t.Errorf("%s: CIUS %q", f, r.CIUS)
					continue
				}
				report, err := transform(official, doc, nil)
				if err != nil {
					t.Fatalf("%s: FeRD: %v", f, err)
				}
				ferd, err := parseSVRL(report, "en", SourceCIUS)
				if err != nil {
					t.Fatal(err)
				}
				want := map[string]bool{}
				for _, fi := range ferd {
					if strings.HasPrefix(fi.Rule, "FX-") {
						want[fi.Rule+"/"+fi.Severity.String()+"@"+kositLocation(fi.Location)] = true
					}
				}
				got := map[string]bool{}
				for _, fi := range r.Findings {
					if fi.Source == SourceCIUS && fi.Rule != "" {
						got[fi.Rule+"/"+fi.Severity.String()+"@"+fi.Location] = true
					}
				}
				compared++
				rules += len(want)
				if a, b := keys(want), keys(got); a != b {
					differ++
					t.Errorf("%s: FeRD %q, invocheck %q", filepath.Base(f), a, b)
				}
			}
			t.Logf("%d documents compared, %d differ, %d findings of FeRD, %d not checked (not EN 16931)", compared, differ, rules, skipped)
		})
	}
}

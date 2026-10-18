package invocheck

import (
	"os"
	"path/filepath"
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

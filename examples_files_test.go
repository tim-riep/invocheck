package invocheck

import (
	"os"
	"testing"
)

// TestExampleFiles keeps the examples in examples/ as their comments
// describe them.
func TestExampleFiles(t *testing.T) {
	for file, want := range map[string]string{
		"examples/invalid-ubl.xml": "rules:BR-INVOCHECK-2 schema:BR-CO-10 schema:BR-CO-13 schema:BR-S-8 schema:BT-55 syntax:UBL-MAP-0",
		"examples/invalid-cii.xml": "rules:BR-INVOCHECK-2 schema:BR-CO-10 schema:BR-CO-13 schema:BR-S-8 schema:BT-55 syntax:CII-MAP-0",
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		r := check(t, shared(t), b)
		if r.Valid {
			t.Errorf("%s is valid", file)
		}
		if got := findingKeys(r); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
}

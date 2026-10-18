package invocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCases runs every test case of tests/cases through invocheck. A valid
// case must be valid. An invalid case must be reported with exactly the
// rules that its directory and its rules comment name, by the logic of
// tests/rules_test.go.
func TestCases(t *testing.T) {
	c := shared(t)
	schemas := loadSchemas(t)
	for _, f := range caseFiles(t, "*.xml") {
		rule := filepath.Base(filepath.Dir(f))
		name := strings.TrimSuffix(filepath.Base(f), ".xml")
		wantValid := strings.HasPrefix(name, "valid-")
		t.Run(rule+"/"+name, func(t *testing.T) {
			t.Parallel()
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			rep := check(t, c, b)
			if rep.Format != BillingDocument {
				t.Fatalf("format %v, want %v", rep.Format, BillingDocument)
			}
			if rep.Valid != wantValid {
				t.Fatalf("valid=%v, want %v\n%+v", rep.Valid, wantValid, rep.Findings)
			}
			// The VAT identifiers of the cases are right, or of no EU state.
			for _, f := range rep.Findings {
				if f.Source == SourceRules {
					t.Errorf("rule of invocheck: %+v", f)
				}
			}
			if wantValid || rule == "BASE" {
				return
			}

			rules := expectedRules(rule, string(b))
			want := map[string][]string{}
			allowed := map[string]bool{}
			structural := false
			for _, r := range rules {
				if !schemas.mentions(r) {
					t.Fatalf("%s is neither checked nor documented in the schema", r)
				}
				ids := schemas.reportedAs(r)
				if schemas.cardinal(r) {
					ids = append(ids, r)
				}
				if len(ids) == 0 {
					structural = true
					continue
				}
				want[r] = ids
				for _, id := range ids {
					allowed[id] = true
				}
			}

			got := map[string]bool{}
			for _, f := range rep.Findings {
				if f.Source == SourceRules {
					continue
				}
				if f.Source != SourceSchema {
					t.Errorf("finding of source %v: %+v", f.Source, f)
				}
				if f.Severity != Fatal {
					t.Errorf("finding of severity %v: %+v", f.Severity, f)
				}
				if f.Message == "" {
					t.Errorf("finding without message: %+v", f)
				}
				if f.Rule != "" {
					got[f.Rule] = true
				} else if !structural {
					t.Errorf("unexpected finding without rule, expected only %v: %s at %s", rules, f.Message, f.Location)
				}
			}
			for id := range got {
				if !allowed[id] {
					t.Errorf("rejected by %s, expected %v", id, rules)
				}
			}
			for wr, ids := range want {
				hit := false
				for _, id := range ids {
					hit = hit || got[id]
				}
				if !hit {
					t.Errorf("%s not reported: %+v", wr, rep.Findings)
				}
			}
		})
	}
}

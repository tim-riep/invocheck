// Package tests checks the EN 16931 schema against a fixed set of instance
// documents, one directory per business rule.
//
// Layout:
//
//	cases/<RULE>/valid-<name>.xml     must be valid
//	cases/<RULE>/invalid-<name>.xml   must be invalid, because of <RULE>
//
// For an invalid case the test makes sure the document fails for exactly the
// expected reasons. go-xslt reports every error of a document (from v0.0.11),
// and every assertion carries a msg:message with its rule identifier:
//
//   - The set of rules named by the diagnostics must equal the expected set,
//     restricted to the rules that are checked by assertions.
//   - Some rules of the standard say the same as another one, for example
//     BR-CO-21 and BR-33. Their assertion is documented with both identifiers
//     but reports only one of them. A rule therefore counts as reported if
//     one of the assertions documented with it fails.
//   - Rules that make an element mandatory are enforced by its cardinality.
//     Its declaration carries a msg:message with on="missing", so go-xslt
//     (from v0.1.1) reports the error with the rule identifier as well.
//   - Other rules without an assertion are enforced by the structure of the
//     schema (required attributes, types). Their errors carry no rule
//     identifier. Such errors are only accepted if one of the expected rules
//     is structural, and the identifier must at least appear in the
//     documentation, so a typo in a directory name cannot go unnoticed.
//
// Optionally, with EN16931_MUTATION=1, the document is also validated against
// a copy of the schema without the assertions of the expected rules and must
// then be valid, unless one of them is structural. This was the only proof of the cause before go-xslt reported
// all errors and is kept as an independent cross-check.
//
// Some rules cannot be broken alone, because the same defect necessarily
// violates a second rule as well. Such a case names all of them in a comment
// directly after the XML declaration, for example
//
//	<!-- rules: BR-S-9 BR-CO-17 -->
//
// The reduced schema then lacks the assertions of every listed rule.
//
// Code list rules use the business term as directory name, for example BT-3.
// Their generated assertions are documented as "BT-3: ...".
//
// The schema directory defaults to ../schema and can be changed with
// EN16931_SCHEMA_DIR.
package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

const entrySchema = "en16931-billing-document.xsd"

func schemaDir() string {
	if d := os.Getenv("EN16931_SCHEMA_DIR"); d != "" {
		return d
	}
	return filepath.Join("..", "schema")
}

// schemaSet holds the text of every schema file, keyed by file name.
type schemaSet map[string]string

func loadSchemas(t *testing.T, dir string) schemaSet {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.xsd"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no schema files in %s", dir)
	}
	set := schemaSet{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		set[filepath.Base(f)] = string(b)
	}
	if _, ok := set[entrySchema]; !ok {
		t.Fatalf("%s not found in %s", entrySchema, dir)
	}
	return set
}

// assertBlock matches an assertion on a complex type (xs:assert) or on a
// simple type (xs:assertion facet).
var assertBlock = regexp.MustCompile(`(?s)[ \t]*<xs:assert(?:ion)?\b.*?</xs:assert(?:ion)?>\n?`)

// checks reports whether an assertion block checks rule: its documentation
// names the rule, or one of its messages carries it.
func checks(block, rule string) bool {
	return mentions(block, rule) || strings.Contains(block, `<msg:message rule="`+rule+`"`)
}

// mentions reports whether the normalized text names rule as a reference,
// either inside parentheses such as "(BR-33)" or "(BR-33, BR-CO-21)", as a
// leading "BT-3:" in generated code list assertions, or as "according to
// BR-2" in the documentation of structural rules.
func mentions(text, rule string) bool {
	norm := strings.Join(strings.Fields(text), " ")
	norm = strings.ReplaceAll(norm, "- ", "-") // undo wrapping inside identifiers
	q := regexp.QuoteMeta(rule)
	re := regexp.MustCompile(`\((?:[^()]*, )?` + q + `(?:, [^()]*)?\)|>\s*` + q + `:|according to ` + q + `\b|implements ` + q + `\b`)
	return re.MatchString(norm)
}

// withoutRule returns a copy of the schemas with every assertion removed
// that names rule, and the number of assertions removed.
func (s schemaSet) withoutRules(rules []string) (schemaSet, int) {
	out := schemaSet{}
	removed := 0
	for name, text := range s {
		out[name] = assertBlock.ReplaceAllStringFunc(text, func(block string) string {
			for _, rule := range rules {
				if checks(block, rule) {
					removed++
					return ""
				}
			}
			return block
		})
	}
	return out, removed
}

var messageRule = regexp.MustCompile(`<msg:message rule="([^"]+)"`)

// reportedAs returns the distinct rule identifiers carried by the messages of
// all assertions that are documented with rule.
func (s schemaSet) reportedAs(rule string) []string {
	seen := map[string]bool{}
	var ids []string
	for _, text := range s {
		for _, block := range assertBlock.FindAllString(text, -1) {
			if !checks(block, rule) {
				continue
			}
			for _, m := range messageRule.FindAllStringSubmatch(block, -1) {
				if !seen[m[1]] {
					seen[m[1]] = true
					ids = append(ids, m[1])
				}
			}
		}
	}
	sort.Strings(ids)
	return ids
}

// cardinal reports whether rule is checked by the cardinality of an element
// declaration that carries a msg:message for it, as BR-2 by DocumentNumber.
func (s schemaSet) cardinal(rule string) bool {
	for _, text := range s {
		if strings.Contains(text, `<msg:message rule="`+rule+`" on=`) {
			return true
		}
	}
	return false
}

var rulesComment = regexp.MustCompile(`<!--\s*rules:\s*([^>]*?)\s*-->`)

// expectedRules returns the rule of the directory plus any rules listed in
// a rules comment of the instance.
func expectedRules(dirRule, instance string) []string {
	rules := []string{dirRule}
	if m := rulesComment.FindStringSubmatch(instance); m != nil {
		for _, r := range strings.Fields(m[1]) {
			if r != dirRule {
				rules = append(rules, r)
			}
		}
	}
	return rules
}

func (s schemaSet) mentions(rule string) bool {
	for _, text := range s {
		if mentions(text, rule) {
			return true
		}
	}
	return false
}

func (s schemaSet) write(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "en16931-schema-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for name, text := range s {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func validate(set schemaSet, dir, instance string) engine.ValidateResult {
	return engine.Validate(engine.ValidateRequest{
		Schemas:  []string{set[entrySchema]},
		Instance: instance,
		Version:  engine.XSD11,
		BaseDir:  dir,
	})
}

func TestRules(t *testing.T) {
	full := loadSchemas(t, schemaDir())
	fullDir := full.write(t)

	files, err := filepath.Glob(filepath.Join("cases", "*", "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no test cases found")
	}
	sort.Strings(files)

	// One reduced schema per rule, built on first use.
	type reduced struct {
		set     schemaSet
		dir     string
		removed int
	}
	var mu sync.Mutex
	reducedFor := map[string]*reduced{}
	// Reduced schemas live as long as the parent test, not a single case.
	parent := t
	getReduced := func(rules []string) *reduced {
		mu.Lock()
		defer mu.Unlock()
		key := strings.Join(rules, " ")
		if r, ok := reducedFor[key]; ok {
			return r
		}
		set, n := full.withoutRules(rules)
		r := &reduced{set: set, removed: n}
		if n > 0 {
			r.dir = set.write(parent)
		}
		reducedFor[key] = r
		return r
	}

	// reportedAs returns the rule identifiers of the assertions documented
	// with rule, empty for structural rules.
	reportedCache := map[string][]string{}
	reportedAs := func(rule string) []string {
		mu.Lock()
		defer mu.Unlock()
		if v, ok := reportedCache[rule]; ok {
			return v
		}
		v := full.reportedAs(rule)
		reportedCache[rule] = v
		return v
	}

	for _, f := range files {
		rule := filepath.Base(filepath.Dir(f))
		name := strings.TrimSuffix(filepath.Base(f), ".xml")
		wantValid := strings.HasPrefix(name, "valid-")
		if !wantValid && !strings.HasPrefix(name, "invalid-") {
			t.Errorf("%s: file name must start with valid- or invalid-", f)
			continue
		}
		t.Run(rule+"/"+name, func(t *testing.T) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			instance := string(b)
			res := validate(full, fullDir, instance)
			if res.Valid != wantValid {
				t.Fatalf("valid=%v, want %v\n%v", res.Valid, wantValid, res.Diagnostics)
			}
			if wantValid || rule == "BASE" {
				return
			}

			rules := expectedRules(rule, instance)

			want := map[string][]string{} // rule -> identifiers its assertions report
			allowed := map[string]bool{}
			structural := false
			cardinal := false
			for _, r := range rules {
				if !full.mentions(r) {
					t.Fatalf("%s is neither checked by an assertion nor mentioned in the schema documentation", r)
				}
				ids := reportedAs(r)
				if full.cardinal(r) {
					// Reported with its rule, but not by an assertion: the
					// cross-check without assertions does not apply.
					ids = append(ids, r)
					cardinal = true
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
			for _, d := range res.Diagnostics {
				if d.Rule != "" {
					got[d.Rule] = true
				} else if !structural {
					t.Errorf("unexpected error without rule, expected only %v: %s at %s", rules, d.Message, d.Path)
				}
			}
			for r := range got {
				if !allowed[r] {
					t.Errorf("rejected by %s, expected %v", r, rules)
				}
			}
			for r, ids := range want {
				hit := false
				for _, id := range ids {
					hit = hit || got[id]
				}
				if !hit {
					t.Errorf("%s not reported: %v", r, res.Diagnostics)
				}
			}

			// A structural error remains without any assertion, so the
			// cross-check only applies to cases of assertion rules alone.
			if os.Getenv("EN16931_MUTATION") == "1" && !structural && !cardinal {
				if r := getReduced(rules); r.removed > 0 {
					if again := validate(r.set, r.dir, instance); !again.Valid {
						t.Errorf("still invalid without the assertions of %v:\n%v", rules, again.Diagnostics)
					}
				}
			}
		})
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// notCheckable lists rules that are documented in the schema but cannot be
// checked by it, so no test case can exist for them.
var notCheckable = map[string]string{
	"BR-CO-5": "meaning of BT-97 and BT-98 must match",
	"BR-CO-6": "meaning of BT-104 and BT-105 must match",
	"BR-CO-7": "meaning of BT-139 and BT-140 must match",
	"BR-CO-8": "meaning of BT-144 and BT-145 must match",
}

var (
	documentedRule = regexp.MustCompile(`\b(BR-(?:[A-Z]{1,2}-)?\d+)\b`)
	codeListRule   = regexp.MustCompile(`<msg:message rule="(BT-\d+)"`)
)

// TestCoverage makes sure that every rule the schema documents or checks has
// at least one invalid test case, apart from the rules it cannot check.
func TestCoverage(t *testing.T) {
	full := loadSchemas(t, schemaDir())
	rules := map[string]bool{}
	for _, text := range full {
		norm := strings.Join(strings.Fields(text), " ")
		norm = strings.ReplaceAll(norm, "- ", "-")
		for _, m := range documentedRule.FindAllStringSubmatch(norm, -1) {
			rules[m[1]] = true
		}
		for _, m := range codeListRule.FindAllStringSubmatch(text, -1) {
			rules[m[1]] = true
		}
	}
	var missing []string
	for r := range rules {
		if _, ok := notCheckable[r]; ok {
			continue
		}
		files, _ := filepath.Glob(filepath.Join("cases", r, "invalid-*.xml"))
		if len(files) == 0 {
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("%d rules without an invalid test case: %v", len(missing), missing)
	}
	for r := range notCheckable {
		if !rules[r] {
			t.Errorf("%s is listed as not checkable but not documented in the schema", r)
		}
	}
}

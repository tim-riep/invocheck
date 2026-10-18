package invocheck

import (
	"context"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
)

// The helpers in this file follow tests/rules_test.go, which decides what a
// test case expects.

const casesDir = "tests/cases"

var (
	sharedOnce    sync.Once
	sharedChecker *Checker
	sharedErr     error
)

// shared returns one Checker for all tests, with HTML.
func shared(t testing.TB) *Checker {
	t.Helper()
	sharedOnce.Do(func() { sharedChecker, sharedErr = New(Options{}) })
	if sharedErr != nil {
		t.Fatal(sharedErr)
	}
	return sharedChecker
}

func TestMain(m *testing.M) {
	code := m.Run()
	if sharedChecker != nil {
		sharedChecker.Close()
	}
	os.Exit(code)
}

func check(t testing.TB, c *Checker, data []byte) *Report {
	t.Helper()
	r, err := c.Check(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func caseFiles(t testing.TB, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(casesDir, "*", pattern))
	if err != nil || len(files) == 0 {
		t.Fatalf("no test cases %s in %s", pattern, casesDir)
	}
	sort.Strings(files)
	return files
}

// schemaSet holds the text of every embedded schema file.
type schemaSet map[string]string

func loadSchemas(t testing.TB) schemaSet {
	t.Helper()
	entries, err := assets.ReadDir(schemaDir)
	if err != nil {
		t.Fatal(err)
	}
	set := schemaSet{}
	for _, e := range entries {
		b, err := assets.ReadFile(schemaDir + "/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		set[e.Name()] = string(b)
	}
	return set
}

var (
	assertBlock = regexp.MustCompile(`(?s)[ \t]*<xs:assert(?:ion)?\b.*?</xs:assert(?:ion)?>\n?`)
	messageRule = regexp.MustCompile(`<msg:message rule="([^"]+)"`)
	rulesNote   = regexp.MustCompile(`<!--\s*rules:\s*([^>]*?)\s*-->`)
)

func checksRule(block, rule string) bool {
	return mentions(block, rule) || strings.Contains(block, `<msg:message rule="`+rule+`"`)
}

func mentions(text, rule string) bool {
	norm := strings.Join(strings.Fields(text), " ")
	norm = strings.ReplaceAll(norm, "- ", "-")
	q := regexp.QuoteMeta(rule)
	re := regexp.MustCompile(`\((?:[^()]*, )?` + q + `(?:, [^()]*)?\)|>\s*` + q + `:|according to ` + q + `\b|implements ` + q + `\b`)
	return re.MatchString(norm)
}

// reportedAs returns the rule identifiers of the assertions documented with
// rule.
func (s schemaSet) reportedAs(rule string) []string {
	seen := map[string]bool{}
	var ids []string
	for _, text := range s {
		for _, block := range assertBlock.FindAllString(text, -1) {
			if !checksRule(block, rule) {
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

// cardinal reports whether rule is checked by the cardinality of an element.
func (s schemaSet) cardinal(rule string) bool {
	for _, text := range s {
		if strings.Contains(text, `<msg:message rule="`+rule+`" on=`) {
			return true
		}
	}
	return false
}

func (s schemaSet) mentions(rule string) bool {
	for _, text := range s {
		if mentions(text, rule) {
			return true
		}
	}
	return false
}

// expectedRules returns the rule of the directory plus those of a rules
// comment.
func expectedRules(dirRule, instance string) []string {
	rules := []string{dirRule}
	if m := rulesNote.FindStringSubmatch(instance); m != nil {
		for _, r := range strings.Fields(m[1]) {
			if r != dirRule {
				rules = append(rules, r)
			}
		}
	}
	return rules
}

// leaf is one value of a document, identified by its path of local names.
type leaf struct {
	path, value string
}

// leaves lists the values of a document in document order.
func leaves(doc string) ([]leaf, error) {
	dec := xml.NewDecoder(strings.NewReader(doc))
	var stack []string
	var text strings.Builder
	var out []leaf
	children := []int{0}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			children[len(children)-1]++
			stack = append(stack, tok.Name.Local)
			children = append(children, 0)
			text.Reset()
			p := "/" + strings.Join(stack, "/")
			for _, a := range tok.Attr {
				if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
					continue
				}
				out = append(out, leaf{p + "/@" + a.Name.Local, a.Value})
			}
		case xml.CharData:
			text.Write(tok)
		case xml.EndElement:
			p := "/" + strings.Join(stack, "/")
			if children[len(children)-1] == 0 {
				out = append(out, leaf{p, text.String()})
			}
			text.Reset()
			stack = stack[:len(stack)-1]
			children = children[:len(children)-1]
		}
	}
}

func renderLeaves(ls []leaf) string {
	var b strings.Builder
	for _, l := range ls {
		b.WriteString("  " + l.path + " = " + `"` + l.value + `"` + "\n")
	}
	return b.String()
}

// syntaxCase returns the case of tests/cases f in UBL, or in CII where UBL
// cannot hold it, as TestSyntaxCases writes them: invocheck checks UBL and
// CII only.
func syntaxCase(t *testing.T, f string) (string, []byte) {
	t.Helper()
	rel := strings.TrimPrefix(filepath.ToSlash(f), casesDir+"/")
	for _, syntax := range []string{"ubl", "cii"} {
		p := filepath.Join("tests", syntax, filepath.FromSlash(rel))
		if b, err := os.ReadFile(p); err == nil {
			return p, b
		}
	}
	t.Fatalf("%s has no case in tests/ubl or tests/cii", f)
	return "", nil
}

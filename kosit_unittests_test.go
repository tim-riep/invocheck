package invocheck

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The unit tests of KoSIT (test/instances of xrechnung-schematron) are
// invoices with processing instructions of XML-Mutate: each instruction
// mutates the element after it and names the rules that must fire
// (schematron-invalid) or must not fire (schematron-valid) on the result.
var (
	xmutePI    = regexp.MustCompile(`(?s)<\?xmute(.*?)\?>`)
	xmuteAttr  = regexp.MustCompile(`([a-z-]+)\s*=\s*"([^"]*)"`)
	xmlStart   = regexp.MustCompile(`^<([A-Za-z_][\w.:-]*)[^>]*?(/?)>`)
	xmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	xmlSkipped = regexp.MustCompile(`(?s)^(?:\s+|<!--.*?-->|<\?.*?\?>)`)
)

type xmuteCase struct {
	id, mutator string
	value       string // the value of a mutator code
	doc         string // the mutated document
	valid       []string
	invalid     []string
}

// xmuteElement returns the start and end of the element that follows pos,
// and the end of its start tag; ok is false if there is none.
func xmuteElement(doc string, pos int) (start, tagEnd, end int, ok bool) {
	for {
		m := xmlSkipped.FindStringIndex(doc[pos:])
		if m == nil || m[1] == 0 {
			break
		}
		pos += m[1]
	}
	m := xmlStart.FindStringSubmatchIndex(doc[pos:])
	if m == nil {
		return 0, 0, 0, false
	}
	start, tagEnd = pos, pos+m[1]
	if doc[pos+m[4]:pos+m[5]] == "/" {
		return start, tagEnd, tagEnd, true
	}
	name := doc[pos+m[2] : pos+m[3]]
	open := regexp.MustCompile(`<` + regexp.QuoteMeta(name) + `[\s/>]`)
	depth, i := 1, tagEnd
	for depth > 0 {
		c := strings.Index(doc[i:], "</"+name+">")
		if c < 0 {
			return 0, 0, 0, false
		}
		// Nested elements of the same name before the closing tag.
		for _, o := range open.FindAllStringIndex(doc[i:i+c], -1) {
			if !strings.HasPrefix(doc[i+o[0]:], "</") && !strings.HasSuffix(strings.SplitN(doc[i+o[0]:], ">", 2)[0], "/") {
				depth++
			}
		}
		depth--
		i += c + len("</"+name+">")
	}
	return start, tagEnd, i, true
}

// xmuteRules splits a list of rules, separated by spaces or commas.
func xmuteRules(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' })
}

// xmuteCases applies each instruction of doc to doc on its own, with all
// instructions removed. It reports instructions it cannot apply.
func xmuteCases(doc string) (cases []xmuteCase, skipped []string) {
	comments := xmlComment.FindAllStringIndex(doc, -1)
	inComment := func(p int) bool {
		for _, c := range comments {
			if p >= c[0] && p < c[1] {
				return true
			}
		}
		return false
	}
	for _, pi := range xmutePI.FindAllStringSubmatchIndex(doc, -1) {
		if inComment(pi[0]) {
			continue
		}
		attrs := map[string]string{}
		for _, a := range xmuteAttr.FindAllStringSubmatch(doc[pi[2]:pi[3]], -1) {
			attrs[a[1]] = html.UnescapeString(a[2])
		}
		base := xmuteCase{id: attrs["id"], mutator: attrs["mutator"], valid: xmuteRules(attrs["schematron-valid"]), invalid: xmuteRules(attrs["schematron-invalid"])}
		start, tagEnd, end, ok := xmuteElement(doc, pi[1])
		var docs, values []string
		attr := attrs["attribute"]
		attrRe := regexp.MustCompile(`\s` + regexp.QuoteMeta(attr) + `\s*=\s*("[^"]*"|'[^']*')`)
		switch {
		case base.mutator == "identity":
			docs = []string{doc}
		case !ok:
			skipped = append(skipped, base.id+": no element after the instruction")
			continue
		case base.mutator == "remove" && attr == "":
			docs = []string{doc[:start] + doc[end:]}
		case base.mutator == "remove":
			tag := attrRe.ReplaceAllString(doc[start:tagEnd], "")
			docs = []string{doc[:start] + tag + doc[tagEnd:]}
		case base.mutator == "empty" && attr != "":
			tag := attrRe.ReplaceAllLiteralString(doc[start:tagEnd], " "+attr+`=""`)
			docs = []string{doc[:start] + tag + doc[tagEnd:]}
		case base.mutator == "empty" && end > tagEnd:
			closing := doc[strings.LastIndex(doc[:end], "</"):end]
			docs = []string{doc[:tagEnd] + closing + doc[end:]}
		case base.mutator == "empty":
			docs = []string{doc}
		case base.mutator == "code":
			sep := attrs["separator"]
			if sep == "" {
				sep = ","
			}
			for _, v := range strings.Split(attrs["values"], sep) {
				v = strings.TrimSpace(v)
				esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", `"`, "&quot;").Replace(v)
				if attr != "" {
					tag := doc[start:tagEnd]
					if !attrRe.MatchString(tag) {
						skipped = append(skipped, base.id+": no attribute "+attr)
						continue
					}
					tag = attrRe.ReplaceAllLiteralString(tag, " "+attr+`="`+esc+`"`)
					docs = append(docs, doc[:start]+tag+doc[tagEnd:])
					values = append(values, v)
				} else if end > tagEnd {
					closing := doc[strings.LastIndex(doc[:end], "</"):end]
					docs = append(docs, doc[:tagEnd]+esc+closing+doc[end:])
					values = append(values, v)
				}
			}
		default:
			skipped = append(skipped, base.id+": mutator "+base.mutator)
			continue
		}
		for i, d := range docs {
			c := base
			if i < len(values) {
				c.value = values[i]
			}
			c.doc = xmutePI.ReplaceAllString(d, "")
			cases = append(cases, c)
		}
	}
	return cases, skipped
}

// kositUnitTestsEngine are expectations of the unit tests of KoSIT that the
// XSLT engine of invocheck does not meet, as "file/id/value". go-xslt
// v0.4.3 compares xs:decimal values as doubles: 563.2857142857143 <=
// 563.285714285714285714 is true there, so PEPPOL-EN16931-R120 lets a line
// net amount pass that is off by 1.000000000000015 HUF against a slack of
// 0.5 + 0.5. See docs/go-xslt-notes.md.
var kositUnitTestsEngine = map[string]bool{
	"ubl-inv-peppol-en16931-r040-r120-HUF-slack.xml/ubl-inv-line-net-amount-is-incorrect/563.7857142857143": true,
	"ubl-cn-peppol-en16931-r040-r120-HUF-slack.xml/ubl-cn-line-net-amount-is-incorrect/563.7857142857143":   true,
}

// TestXRechnungKoSITUnitTests runs the unit tests of KoSIT of a release
// with its Schematron on the XSLT engine of invocheck and checks the
// expectations of KoSIT.
//
//	XRECHNUNG_KOSIT_TESTS=.../xrechnung-schematron/test/instances [XRECHNUNG_KOSIT_TESTS_RELEASE=2.6.0] go test -run TestXRechnungKoSITUnitTests
//
// The release defaults to the latest one of XRechnung 3.0.
func TestXRechnungKoSITUnitTests(t *testing.T) {
	dir := os.Getenv("XRECHNUNG_KOSIT_TESTS")
	if dir == "" {
		t.Skip("XRECHNUNG_KOSIT_TESTS not set")
	}
	var ci *CIUS
	for i := range cius {
		if cius[i].Specification != xrechnung30 {
			continue
		}
		if v := os.Getenv("XRECHNUNG_KOSIT_TESTS_RELEASE"); v == "" || strings.Contains(cius[i].UBL, "-schematron-"+v+"/") {
			ci = &cius[i]
		}
	}
	if ci == nil {
		t.Fatal("no such release of KoSIT")
	}
	sheets := map[string]string{"ubl-inv": ci.UBL, "ubl-cn": ci.UBL, "cii": ci.CII}
	checks, expectations := 0, 0
	engineMissed := map[string]bool{}
	for sub, path := range sheets {
		sheet := compileFile(t, path)
		files, _ := filepath.Glob(filepath.Join(dir, sub, "*.xml"))
		if len(files) == 0 {
			t.Errorf("no tests in %s", filepath.Join(dir, sub))
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			cases, skipped := xmuteCases(string(b))
			for _, s := range skipped {
				t.Logf("%s: skipped %s", filepath.Base(f), s)
			}
			for _, c := range cases {
				report, err := transform(sheet, c.doc, nil)
				if err != nil {
					t.Errorf("%s, %s: %v", filepath.Base(f), c.id, err)
					continue
				}
				findings, err := parseSVRL(report, "de", SourceCIUS)
				if err != nil {
					t.Fatal(err)
				}
				fired := map[string]bool{}
				for _, fi := range findings {
					fired[fi.Rule] = true
				}
				checks++
				for _, r := range c.valid {
					expectations++
					if rule := r[strings.Index(r, ":")+1:]; fired[rule] {
						t.Errorf("%s, %s (%s %q): %s fired, KoSIT expects it not to", filepath.Base(f), c.id, c.mutator, c.value, rule)
					}
				}
				for _, r := range c.invalid {
					expectations++
					if key := filepath.Base(f) + "/" + c.id + "/" + c.value; kositUnitTestsEngine[key] {
						engineMissed[key] = !fired[r[strings.Index(r, ":")+1:]]
						continue
					}
					if rule := r[strings.Index(r, ":")+1:]; !fired[rule] {
						t.Errorf("%s, %s (%s %q): %s did not fire, KoSIT expects it to", filepath.Base(f), c.id, c.mutator, c.value, rule)
					}
				}
			}
		}
	}
	for key := range kositUnitTestsEngine {
		if missed, ok := engineMissed[key]; ok && !missed {
			t.Errorf("%s passes now: remove it from kositUnitTestsEngine", key)
		}
	}
	t.Logf("%s: %d mutated documents, %d expectations", ci.Name, checks, expectations)
	if checks == 0 {
		t.Error("no tests run")
	}
}

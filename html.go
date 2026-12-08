package invocheck

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// The HTML report is one self-contained page: the findings on top, below
// them the invoice as billing-to-html.xsl renders it. A finding that can be
// related to a value of the invoice (see target) is linked to it in both
// directions: the finding links to the value, and a numbered mark behind
// the value links back.

// reportCSS styles the findings with the colours and fonts of the invoice
// view. Green stays the only accent; fatal findings and warnings get a
// muted colour each, and always a word as well.
const reportCSS = `
:root {
  --fatal: #9a3324;
  --fatal-tint: #f7ebe7;
  --warning: #85620b;
  --warning-tint: #f6f0dd;
}
.report { max-width: 210mm; margin: 0 auto 24px; background: var(--paper); padding: 12mm 16mm 10mm; box-shadow: 0 1px 2px rgba(34, 35, 31, .18), 0 8px 24px rgba(34, 35, 31, .08); }
.report h1 { font: 400 26px/1.15 var(--serif); }
.report h2 { margin: 18px 0 8px; font: 600 13px/1.3 var(--sans); color: var(--ink-soft); }
.verdict { display: grid; grid-template-columns: 1fr auto; gap: 4px 24px; align-items: baseline; margin-top: 12px; padding: 14px 16px; border-left: 4px solid var(--ledger); background: var(--ledger-tint); }
.verdict.invalid { border-left-color: var(--fatal); background: var(--fatal-tint); }
.verdict-word { font: 600 22px/1.2 var(--serif); color: var(--ledger); }
.verdict.invalid .verdict-word { color: var(--fatal); }
.verdict.reject { border-left-color: var(--warning); background: var(--warning-tint); }
.verdict.reject .verdict-word { color: var(--warning); }
.verdict-counts { font-variant-numeric: tabular-nums; text-align: right; }
.verdict-meta { grid-column: 1 / -1; color: var(--ink-soft); font-size: 12.5px; }
.findings { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.finding { display: grid; grid-template-columns: 2.2em minmax(0, 1fr); gap: 2px 8px; padding: 8px 10px 8px 0; border-top: 1px solid var(--rule); }
.finding:target { background: var(--ledger-tint); }
.finding-no { text-align: right; color: var(--ink-soft); font-variant-numeric: tabular-nums; }
.finding-head { display: flex; flex-wrap: wrap; gap: 4px 10px; align-items: baseline; }
.badge { font: 600 11px/1.6 var(--sans); padding: 0 6px; border-radius: 3px; border: 1px solid currentColor; text-transform: uppercase; letter-spacing: .03em; }
.fatal .badge { color: var(--fatal); }
.warning .badge { color: var(--warning); }
.info .badge { color: var(--ink-soft); }
.rule { font-weight: 600; }
.finding-text { grid-column: 2; overflow-wrap: anywhere; }
.finding-meta { grid-column: 2; display: flex; flex-wrap: wrap; gap: 2px 14px; color: var(--ink-soft); font-size: 12px; }
.finding-meta code { font-size: 11.5px; overflow-wrap: anywhere; }
.none { color: var(--ink-soft); }
[data-finding] { border-radius: 2px; box-shadow: 0 0 0 2px var(--warning-tint); background: var(--warning-tint); }
[data-finding="fatal"] { box-shadow: 0 0 0 2px var(--fatal-tint); background: var(--fatal-tint); }
.mark { margin-left: 2px; font: 600 10px/1 var(--sans); vertical-align: super; text-decoration: none; color: var(--warning); }
.mark.fatal { color: var(--fatal); }
.mark:target { outline: 2px solid var(--ledger); outline-offset: 1px; }
.no-invoice { margin-top: 16px; color: var(--ink-soft); }
.report-foot { margin-top: 16px; font-size: 12px; color: var(--ink-soft); }
@media (max-width: 720px) {
  .report { padding: 20px 16px; box-shadow: none; margin-bottom: 0; border-bottom: 2px solid var(--rule-strong); }
  .verdict { grid-template-columns: 1fr; }
  .verdict-counts { text-align: left; }
}
@media print {
  .report { box-shadow: none; max-width: none; padding: 0; margin: 0; break-after: page; }
  .finding { break-inside: avoid; }
  .finding:target { background: none; }
}
`

var (
	baseCSSOnce sync.Once
	baseCSS     string
)

// invoiceCSS returns the style of billing-to-html.xsl, for a page without
// the invoice, so that it looks the same.
func invoiceCSS() string {
	baseCSSOnce.Do(func() {
		b, err := assets.ReadFile(visualDir + "/billing-to-html.xsl")
		if err != nil {
			return
		}
		s := string(b)
		const open = `<xsl:variable name="css">`
		if i := strings.Index(s, open); i >= 0 {
			s = s[i+len(open):]
			if j := strings.Index(s, "</xsl:variable>"); j >= 0 {
				baseCSS = html.UnescapeString(s[:j])
			}
		}
	})
	return baseCSS
}

// renderView renders a BillingDocument with billing-to-html.xsl, or returns
// "" if that fails.
func (c *Checker) renderView(ctx context.Context, doc []byte, lang string) string {
	out, err := transformContext(ctx, c.html, string(doc), map[string]string{"lang": lang})
	if err != nil || !strings.Contains(out, "<body") {
		return ""
	}
	return out
}

// renderHTML builds the report page around the view of the invoice, which
// is empty if there is none.
func (c *Checker) renderHTML(r *Report, lang, page string) []byte {

	order := displayOrder(r.Findings)
	targets := map[int]string{} // finding -> id of the value it links to
	if page != "" {
		page = markValues(page, r.Findings, order, targets)
	}
	section := findingsSection(r, lang, order, targets, page != "")

	if page == "" {
		title := msg(lang, "report")
		return []byte(`<!DOCTYPE html><html lang="` + lang + `"><head><meta charset="UTF-8"/>` +
			`<meta name="viewport" content="width=device-width, initial-scale=1"/><title>` + html.EscapeString(title) + `</title>` +
			`<style>` + invoiceCSS() + reportCSS + `</style></head><body>` + section + `</body></html>`)
	}
	if i := strings.Index(page, "</head>"); i >= 0 {
		page = page[:i] + "<style>" + reportCSS + "</style>" + page[i:]
	}
	if i := strings.Index(page, "<body"); i >= 0 {
		if j := strings.Index(page[i:], ">"); j >= 0 {
			k := i + j + 1
			page = page[:k] + section + page[k:]
		}
	}
	return []byte(page)
}

// displayOrder returns the indexes of the findings grouped by severity,
// fatal first, in the order of the check within a group.
func displayOrder(fs []Finding) []int {
	order := make([]int, len(fs))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return group(fs[order[a]]) < group(fs[order[b]]) })
	return order
}

// group is the group of a finding in the report: errors against EN 16931,
// errors against the CIUS, warnings, notes.
func group(f Finding) int {
	switch {
	case f.Severity == Fatal && f.Source != SourceCIUS && f.Source != SourceProfile:
		return 0
	case f.Severity == Fatal:
		return 1
	case f.Severity == Warning:
		return 2
	}
	return 3
}

// groupTitle is the heading of a group.
func groupTitle(g int, r *Report, lang string) string {
	switch g {
	case 0:
		return msg(lang, "fatal")
	case 1:
		if r.CIUS == "" || !r.fatalOf(SourceCIUS) {
			return msg(lang, "profile-fatal")
		}
		if r.fatalOf(SourceProfile) {
			return msg(lang, "cius-fatal", r.CIUS) + " · " + msg(lang, "profile-fatal")
		}
		return msg(lang, "cius-fatal", r.CIUS)
	case 2:
		return msg(lang, "warning")
	}
	return msg(lang, "info")
}

var prefixStep = regexp.MustCompile(`/[^/\[\]:]*:`)

// normPath removes namespace prefixes from the steps of a path, the
// data-path of the page uses local names.
func normPath(p string) string { return prefixStep.ReplaceAllString(p, "/") }

// valueTag is a value of the invoice view: an element with data-path.
type valueTag struct {
	start, end int    // the element, from its start tag to after its end tag
	path, term string // data-path, and the business term of its title
}

var (
	dataPathAttr = regexp.MustCompile(`data-path="([^"]*)"`)
	titleTerm    = regexp.MustCompile(` title="(BT-\d+)[":,]`)
	termRule     = regexp.MustCompile(`^BT-\d+$`)
)

// valueTags lists the values of the page in document order.
func valueTags(page string) []valueTag {
	var out []valueTag
	for _, m := range dataPathAttr.FindAllStringSubmatchIndex(page, -1) {
		start := strings.LastIndex(page[:m[0]], "<")
		end := elementEnd(page, start)
		if start < 0 || end < 0 {
			continue
		}
		v := valueTag{start: start, end: end, path: page[m[2]:m[3]]}
		tag := page[start:m[0]]
		if t := titleTerm.FindStringSubmatch(tag); t != nil {
			v.term = t[1]
		}
		out = append(out, v)
	}
	return out
}

// target returns the value a finding refers to, or nil. A finding of the
// schema refers to the value at its location, or to the first value of the
// element at its location, but not of the whole document. Otherwise it
// refers to the value of the first business term of its rule (see termsOf)
// that occurs exactly once in the invoice: the rules that stand on the
// whole document, as the totals or the code lists, cannot say which of
// several values is wrong.
func target(f Finding, values []valueTag) *valueTag {
	if v := targetByPath(f, values); v != nil {
		return v
	}
	return targetByTerms(f, values)
}

// targetByPath returns the value at the location of a finding of the
// schema, or the first value of the element there.
func targetByPath(f Finding, values []valueTag) *valueTag {
	if !linked(f.Source) {
		return nil
	}
	if f.BillingLocation != "" {
		loc := normPath(f.BillingLocation)
		for i := range values {
			if values[i].path == loc {
				return &values[i]
			}
		}
		if strings.Count(loc, "/") > 1 {
			for i := range values {
				if strings.HasPrefix(values[i].path, loc+"/") {
					return &values[i]
				}
			}
		}
	}
	return nil
}

// targetByTerms returns the value of the first business term of the rule of
// a finding of the schema that occurs exactly once.
func targetByTerms(f Finding, values []valueTag) *valueTag {
	if !linked(f.Source) {
		return nil
	}
	for _, term := range termsOf(f.Rule) {
		var found *valueTag
		n := 0
		for i := range values {
			if values[i].term == term {
				n++
				found = &values[i]
			}
		}
		if n == 1 {
			return found
		}
	}
	return nil
}

// markValues marks the values the findings refer to and puts a numbered
// link to the finding behind each. targets gets the id of the mark of every
// linked finding.
func markValues(page string, fs []Finding, order []int, targets map[int]string) string {
	type insert struct {
		pos  int
		text string
	}
	values := valueTags(page)
	var inserts []insert
	marked := map[int]Severity{} // start of a value tag -> severity of its mark
	for no, i := range order {
		f := fs[i]
		v := target(f, values)
		if v == nil {
			continue
		}
		if sev, ok := marked[v.start]; !ok || f.Severity < sev {
			marked[v.start] = f.Severity
		}
		id := fmt.Sprintf("value-%d", no+1)
		targets[i] = id
		inserts = append(inserts, insert{v.end, fmt.Sprintf(`<a class="mark %s" id="%s" href="#finding-%d" title="%s">%d</a>`,
			f.Severity, id, no+1, html.EscapeString(ruleText(f)), no+1)})
	}
	for start, sev := range marked {
		// After the tag name: <span data-finding="fatal" class="v ...">.
		name := tagName(page, start)
		inserts = append(inserts, insert{start + 1 + len(name), fmt.Sprintf(` data-finding="%s"`, sev)})
	}
	// Apply from the end, so that earlier positions stay valid. Marks of
	// one value keep the order of the findings.
	sort.SliceStable(inserts, func(a, b int) bool { return inserts[a].pos > inserts[b].pos })
	for a := 0; a < len(inserts); {
		b := a
		for b < len(inserts) && inserts[b].pos == inserts[a].pos {
			b++
		}
		var text strings.Builder
		for _, in := range inserts[a:b] {
			text.WriteString(in.text)
		}
		p := inserts[a].pos
		page = page[:p] + text.String() + page[p:]
		a = b
	}
	return page
}

func tagName(page string, start int) string {
	end := start + 1
	for end < len(page) && page[end] != ' ' && page[end] != '>' && page[end] != '/' {
		end++
	}
	return page[start+1 : end]
}

// elementEnd returns the position after the end tag of the element that
// starts at start, in well-formed XHTML.
func elementEnd(page string, start int) int {
	if start < 0 {
		return -1
	}
	name := tagName(page, start)
	open, close := "<"+name, "</"+name+">"
	depth := 0
	for p := start; p < len(page); {
		o := strings.Index(page[p:], open)
		c := strings.Index(page[p:], close)
		if c < 0 {
			return -1
		}
		if o >= 0 && o < c {
			// Only a tag of this name, not one that starts with it.
			q := p + o + len(open)
			if q < len(page) && (page[q] == ' ' || page[q] == '>') {
				depth++
			}
			p = q
			continue
		}
		depth--
		p += c + len(close)
		if depth == 0 {
			return p
		}
	}
	return -1
}

func ruleText(f Finding) string {
	if f.Rule == "" || strings.HasPrefix(f.Message, f.Rule) {
		return f.Message
	}
	return f.Rule + ": " + f.Message
}

// findingsSection renders the verdict and the findings.
func findingsSection(r *Report, lang string, order []int, targets map[int]string, withInvoice bool) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<section class="report" id="report"><h1>` + e(msg(lang, "report")) + `</h1>`)

	verdict, cls, text := msg(lang, "valid"), "verdict", r.Explanation()
	switch r.Verdict {
	case VerdictUnchecked:
		verdict, cls = msg(lang, "unchecked"), "verdict invalid"
	case VerdictInvalid:
		verdict, cls = msg(lang, "invalid"), "verdict invalid"
	case VerdictReject:
		verdict, cls = msg(lang, "reject"), "verdict reject"
	}
	b.WriteString(`<div class="` + cls + `"><p><span class="verdict-word">` + e(verdict) + `</span>`)
	if text != "" {
		b.WriteString(` <span class="verdict-text">` + e(text) + `</span>`)
	}
	b.WriteString(`</p><p class="verdict-counts">`)
	var counts []string
	for _, s := range []Severity{Fatal, Warning, Info} {
		if n := r.Count(s); n > 0 || s == Fatal {
			counts = append(counts, fmt.Sprintf("%d %s", n, e(msg(lang, s.String()))))
		}
	}
	b.WriteString(strings.Join(counts, " · ") + `</p>`)
	if r.Format != Unknown {
		meta := e(msg(lang, "format")) + `: ` + e(r.Format.Title())
		if c := r.Container; c != nil && c.File != "" {
			meta += ` (` + e(msg(lang, "from-pdf", c.File)) + `)`
		}
		if r.EN16931 != "" {
			meta += ` · EN 16931: ` + e(r.EN16931)
		}
		if r.CIUS != "" {
			meta += ` · ` + e(msg(lang, "cius")) + `: ` + e(r.CIUS)
		}
		b.WriteString(`<p class="verdict-meta">` + meta + `</p>`)
	}
	if p := r.Profile; p != nil {
		meta := e(msg(lang, "profile"))
		if p.Name != "" {
			meta += ` „` + e(p.Name) + `“`
		}
		var parts []string
		if p.CIUS != "" {
			t := e(msg(lang, "profile-cius")) + `: ` + e(p.CIUS)
			if p.Forced {
				t += ` (` + e(msg(lang, "profile-forced")) + `)`
			}
			parts = append(parts, t)
		}
		if p.Rules != "" {
			parts = append(parts, e(msg(lang, "profile-rules"))+`: `+e(p.Rules))
		}
		var ov []string
		for _, o := range p.Overrides {
			if o.Changed > 0 {
				ov = append(ov, e(o.Rule)+` → `+e(o.Severity.Title(lang)))
			}
		}
		if len(ov) > 0 {
			parts = append(parts, e(msg(lang, "profile-overrides"))+`: `+strings.Join(ov, ", "))
		}
		if len(parts) > 0 {
			meta += `: ` + strings.Join(parts, ` · `)
		}
		b.WriteString(`<p class="verdict-meta profile">` + meta + `</p>`)
	}
	b.WriteString(`</div>`)

	if len(r.Findings) == 0 {
		b.WriteString(`<p class="none">` + e(msg(lang, "no-findings")) + `</p>`)
	}
	for no := 0; no < len(order); {
		g := group(r.Findings[order[no]])
		b.WriteString(`<h2>` + e(groupTitle(g, r, lang)) + `</h2><ol class="findings">`)
		for ; no < len(order) && group(r.Findings[order[no]]) == g; no++ {
			i := order[no]
			f := r.Findings[i]
			fmt.Fprintf(&b, `<li class="finding %s" id="finding-%d"><span class="finding-no">%d</span><div class="finding-head">`, f.Severity, no+1, no+1)
			b.WriteString(`<span class="badge">` + e(f.Severity.Title(lang)) + `</span>`)
			if f.Rule != "" {
				b.WriteString(`<span class="rule">` + e(f.Rule) + `</span>`)
			}
			b.WriteString(`</div><p class="finding-text">` + e(f.Message) + `</p><p class="finding-meta">`)
			b.WriteString(`<span>` + e(msg(lang, "source")) + `: ` + e(f.Source.Title(lang)) + `</span>`)
			if f.Original != nil {
				b.WriteString(`<span class="overridden">` + e(msg(lang, "overridden", f.Original.Title(lang))) + `</span>`)
			}
			if f.Location != "" {
				b.WriteString(`<span>` + e(msg(lang, "location")) + `: <code>` + e(f.Location) + `</code></span>`)
			}
			if f.Line > 0 {
				b.WriteString(fmt.Sprintf(`<span>%s %d</span>`, e(msg(lang, "line")), f.Line))
			}
			if id, ok := targets[i]; ok {
				b.WriteString(`<a href="#` + id + `">` + e(msg(lang, "show-value")) + ` ↓</a>`)
			}
			b.WriteString(`</p></li>`)
		}
		b.WriteString(`</ol>`)
	}
	if !withInvoice {
		b.WriteString(`<p class="no-invoice">` + e(msg(lang, "no-invoice")) + `</p>`)
	}
	b.WriteString(`<p class="report-foot">` + e(msg(lang, "generated-by")) + `</p></section>`)
	return b.String()
}

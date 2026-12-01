package app

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// The panels' pages are checked for basic accessibility rules on the
// rendered HTML, without a browser: the document's language, a label for
// every form control, a text alternative for every image and chart, a
// name for every button and link, one heading of level one, a title for
// every frame, a name for every navigation, and a table beside every
// chart with the same numbers.

// a11yProblems returns the rule violations of the page body in language
// lang.
func a11yProblems(body, lang string) []string {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return []string{"parse: " + err.Error()}
	}
	var probs []string
	add := func(format string, args ...any) { probs = append(probs, fmt.Sprintf(format, args...)) }
	attr := func(n *html.Node, key string) (string, bool) {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val, true
			}
		}
		return "", false
	}
	var all []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			all = append(all, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	text := func(n *html.Node) string {
		var b strings.Builder
		var f func(*html.Node)
		f = func(n *html.Node) {
			if n.Type == html.TextNode {
				b.WriteString(n.Data)
			}
			if n.Type == html.ElementNode {
				if v, ok := attr(n, "aria-hidden"); ok && v == "true" {
					return
				}
				if n.DataAtom == atom.Img {
					alt, _ := attr(n, "alt")
					b.WriteString(alt)
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				f(c)
			}
		}
		f(n)
		return strings.TrimSpace(b.String())
	}
	inside := func(n *html.Node, a atom.Atom) *html.Node {
		for p := n.Parent; p != nil; p = p.Parent {
			if p.DataAtom == a {
				return p
			}
		}
		return nil
	}
	ids := map[string]*html.Node{}
	labelFor := map[string]bool{}
	for _, n := range all {
		if id, ok := attr(n, "id"); ok {
			if ids[id] != nil {
				add("duplicate id %q", id)
			}
			ids[id] = n
		}
		if n.DataAtom == atom.Label {
			if f, ok := attr(n, "for"); ok {
				labelFor[f] = true
			}
		}
	}
	named := func(n *html.Node) bool {
		if v, ok := attr(n, "aria-label"); ok && strings.TrimSpace(v) != "" {
			return true
		}
		if v, ok := attr(n, "aria-labelledby"); ok {
			for _, id := range strings.Fields(v) {
				if ids[id] != nil && text(ids[id]) != "" {
					return true
				}
			}
		}
		return false
	}
	desc := func(n *html.Node) string {
		var b strings.Builder
		html.Render(&b, &html.Node{Type: html.ElementNode, Data: n.Data, DataAtom: n.DataAtom, Attr: n.Attr})
		s := b.String()
		return s[:strings.Index(s, ">")+1]
	}

	h1, charts, tables := 0, 0, 0
	for _, n := range all {
		switch n.DataAtom {
		case atom.Html:
			if v, _ := attr(n, "lang"); v != lang {
				add("<html lang=%q>, want %q", v, lang)
			}
		case atom.Title:
			if inside(n, atom.Head) != nil && text(n) == "" {
				add("empty <title>")
			}
		case atom.H1:
			h1++
		case atom.Input, atom.Select, atom.Textarea:
			typ, _ := attr(n, "type")
			switch typ {
			case "hidden", "submit", "button", "reset", "image":
				continue
			}
			id, _ := attr(n, "id")
			if l := inside(n, atom.Label); (l == nil || text(l) == "") && !(id != "" && labelFor[id]) && !named(n) {
				add("form control without a label: %s", desc(n))
			}
		case atom.Button:
			if text(n) == "" && !named(n) {
				add("button without a name: %s", desc(n))
			}
		case atom.A:
			if _, ok := attr(n, "href"); ok && text(n) == "" && !named(n) {
				add("link without a name: %s", desc(n))
			}
		case atom.Img:
			if _, ok := attr(n, "alt"); !ok {
				add("image without alt: %s", desc(n))
			}
		case atom.Iframe:
			if v, _ := attr(n, "title"); strings.TrimSpace(v) == "" {
				add("frame without a title: %s", desc(n))
			}
		case atom.Nav:
			if !named(n) {
				add("navigation without a name: %s", desc(n))
			}
		case atom.Table:
			tables++
			if inside(n, atom.Table) == nil {
				hasTH := false
				for _, m := range all {
					if m.DataAtom == atom.Th && inside(m, atom.Table) == n {
						hasTH = true
						break
					}
				}
				if !hasTH {
					add("table without header cells")
				}
			}
		case atom.Svg:
			if v, _ := attr(n, "aria-hidden"); v == "true" {
				continue
			}
			role, _ := attr(n, "role")
			hasTitle := false
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && c.Data == "title" && text(c) != "" {
					hasTitle = true
				}
			}
			if role != "img" || !(named(n) || hasTitle) {
				add("svg is neither hidden nor an image with a name: %s", desc(n))
			}
			// A chart in a figure carries its numbers as a table too, or
			// the note that it has none.
			if fig := inside(n, atom.Figure); fig != nil {
				hasTable := false
				for _, m := range all {
					cls, _ := attr(m, "class")
					if (m.DataAtom == atom.Table || m.DataAtom == atom.P && cls == "note") && inside(m, atom.Figure) == fig {
						hasTable = true
						break
					}
				}
				if !hasTable {
					add("chart without a table of its numbers: %s", desc(n))
				}
			}
			charts++
		}
	}
	if h1 != 1 {
		add("%d headings of level one, want 1", h1)
	}
	if charts > 0 && tables == 0 {
		add("charts without a table of the same numbers")
	}
	return probs
}

func TestA11yRules(t *testing.T) {
	bad := `<!doctype html><html><head><title></title></head><body><nav><a href="/x"></a></nav>
<input name="q"><select name="s"></select><button></button><img src="a.png"><iframe src="r"></iframe>
<svg viewBox="0 0 1 1"></svg><figure><svg role="img" aria-label="C"></svg></figure><table><tr><td>1</td></tr></table></body></html>`
	got := strings.Join(a11yProblems(bad, "en"), "\n")
	for _, want := range []string{`<html lang="">`, "empty <title>", "form control without a label: <input name=\"q\"/>",
		"form control without a label: <select name=\"s\">", "button without a name", "link without a name",
		"image without alt", "frame without a title", "navigation without a name", "table without header cells",
		"svg is neither hidden", "chart without a table of its numbers", "0 headings of level one"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	good := `<!doctype html><html lang="en"><head><title>T</title></head><body><nav aria-label="Main"><a href="/x">X</a></nav><h1>T</h1>
<label>Q <input name="q"></label><label for="s">S</label><select id="s" name="s"></select><input type="search" aria-label="Find">
<button>Go</button><button aria-label="Close"><svg aria-hidden="true"></svg></button><img src="a.png" alt="">
<iframe src="r" title="Report"></iframe><figure><svg role="img" aria-label="Chart"><title>Bar</title></svg><table><tr><th>N</th></tr></table></figure>
<table><tr><th>N</th></tr><tr><td>1</td></tr></table></body></html>`
	if p := a11yProblems(good, "en"); len(p) != 0 {
		t.Errorf("problems in a good page: %q", p)
	}
}

// TestPanelsAccessible renders every page of the tenant and the admin
// panel, logged out and in, in German and English, and checks the rules.
func TestPanelsAccessible(t *testing.T) {
	f, pf, _, ob := measuredServer(t)
	valid, invalid := read(t, validCase), read(t, invalidCase)
	for _, body := range [][]byte{valid, invalid, valid} {
		resp, b := post(t, f.URL+"/acme/api/v1/check", "application/xml", body, "Authorization", f.bearer("acme"))
		if resp.StatusCode != 200 {
			t.Fatalf("check: %s %s", resp.Status, b)
		}
	}
	job := f.submit(t, "acme", invalid, "")
	f.wait(t, "acme", job)
	if err := ob.Step(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	tenantPages := []string{"login"}
	tenantIn := []string{"", "upload", "jobs", "jobs/" + job, "retention", "stats", "stats?period=day&by=mode&by=verdict", "api",
		"users", "keys", "secret", "oidc", "settings", "audit"}
	adminIn := []string{"", "tenants", "tenants/acme", "stats", "stats?period=day&by=tenant&by=mode", "stats?tenant=acme",
		"measurement", "workers", "usage", "domains", "audit"}
	check := func(t *testing.T, b *browser, path, lang string) {
		t.Helper()
		resp, body := b.get(path)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s %s: %s", lang, path, resp.Status)
			return
		}
		for _, p := range a11yProblems(body, lang) {
			t.Errorf("%s %s: %s", lang, path, p)
		}
	}
	for _, lang := range []string{"de", "en"} {
		out := pf.browser(t)
		out.lang = lang
		for _, p := range tenantPages {
			check(t, out, "/acme/panel/"+p, lang)
		}
		check(t, out, "/admin/login", lang)

		b := pf.browser(t)
		b.lang = lang
		b.login("acme", "owner@acme.test")
		for _, p := range tenantIn {
			check(t, b, "/acme/panel/"+p, lang)
		}
		checkNav(t, b, "/acme/panel/")
		a := pf.browser(t)
		a.lang = lang
		a.adminLogin()
		for _, p := range adminIn {
			check(t, a, "/admin/"+p, lang)
		}
		checkNav(t, a, "/admin/")
	}
	// The shared entry point is not on the measured server.
	sp := newPanelServer(t, nil, true)
	for _, lang := range []string{"de", "en"} {
		b := sp.browser(t)
		b.lang = lang
		check(t, b, "/shared/login", lang)
	}
}

var navLinks = regexp.MustCompile(`(?s)<nav aria-label="[^"]*">(.*?)</nav>`)
var hrefs = regexp.MustCompile(`href="([^"#]+)"`)

// checkNav follows every link of the main navigation of page: none of
// them may lead to a page that is not there.
func checkNav(t *testing.T, b *browser, page string) {
	t.Helper()
	_, body := b.get(page)
	m := navLinks.FindStringSubmatch(body)
	if m == nil {
		t.Errorf("%s: no main navigation", page)
		return
	}
	for _, h := range hrefs.FindAllStringSubmatch(m[1], -1) {
		if resp, _ := b.get(h[1]); resp.StatusCode != http.StatusOK {
			t.Errorf("%s: the navigation links %s: %s", page, h[1], resp.Status)
		}
	}
}

// TestPanelCSSContrast checks the colour pairs of the stylesheet that
// carry text against WCAG 2.1 AA (4.5:1), in the light and the dark
// scheme.
func TestPanelCSSContrast(t *testing.T) {
	b, err := os.ReadFile("../panel/static/panel.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	light := cssVars(css[:strings.Index(css, "@media (prefers-color-scheme: dark)")])
	darkBlock := css[strings.Index(css, "@media (prefers-color-scheme: dark)"):]
	dark := cssVars(darkBlock)
	if len(dark) == 0 {
		t.Fatal("no dark scheme")
	}
	for name, v := range light {
		if _, ok := dark[name]; !ok {
			dark[name] = v
		}
	}
	pairs := [][2]string{
		{"--fg", "--bg"}, {"--fg", "--card"}, {"--muted", "--bg"}, {"--muted", "--card"},
		{"--accent", "--bg"}, {"--accent", "--card"}, {"--ok", "--card"}, {"--bad", "--card"}, {"--warn", "--card"},
		{"--on-accent", "--accent"}, {"--fg", "--error-bg"}, {"--fg", "--flash-bg"}, {"--fg", "--secret-bg"},
	}
	for scheme, vars := range map[string]map[string]string{"light": light, "dark": dark} {
		for _, p := range pairs {
			fg, bg := vars[p[0]], vars[p[1]]
			if fg == "" || bg == "" {
				t.Errorf("%s: %s or %s not defined", scheme, p[0], p[1])
				continue
			}
			if r := contrast(fg, bg); r < 4.5 {
				t.Errorf("%s: %s %s on %s %s: contrast %.2f, want at least 4.5", scheme, p[0], fg, p[1], bg, r)
			}
		}
	}
}

var cssVar = regexp.MustCompile(`(--[a-z-]+):\s*(#[0-9a-fA-F]{6}|#[0-9a-fA-F]{3})\b`)

// cssVars returns the first definition of each custom property in css.
func cssVars(css string) map[string]string {
	m := map[string]string{}
	for _, s := range cssVar.FindAllStringSubmatch(css, -1) {
		if _, ok := m[s[1]]; !ok {
			m[s[1]] = s[2]
		}
	}
	return m
}

// contrast is the WCAG contrast ratio of two #rrggbb colours.
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(hex string) float64 {
	if len(hex) == 4 {
		hex = string([]byte{'#', hex[1], hex[1], hex[2], hex[2], hex[3], hex[3]})
	}
	var r, g, b int
	fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	ch := func(v int) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

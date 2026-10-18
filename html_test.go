package invocheck

import (
	"encoding/xml"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

// pageContent collects all text and attribute values of an XHTML page, as
// tests/visualization_test.go does.
func pageContent(page string) (string, error) {
	dec := xml.NewDecoder(strings.NewReader(page))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return b.String(), nil
		}
		if err != nil {
			return "", err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			for _, a := range tok.Attr {
				b.WriteString(a.Value + "\x00")
			}
		case xml.CharData:
			b.Write(tok)
		}
	}
}

// TestHTMLKeepsValues makes sure that the report, with its marks, still
// shows every value of the valid test cases, and of the invalid ones, checked
// in UBL or CII.
func TestHTMLKeepsValues(t *testing.T) {
	c := shared(t)
	for _, f := range caseFiles(t, "*.xml") {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		values, err := leaves(string(src))
		if err != nil {
			t.Fatal(err)
		}
		_, doc := syntaxCase(t, f)
		r := check(t, c, doc)
		content, err := pageContent(string(r.HTML))
		if err != nil {
			t.Errorf("%s: page is not well-formed: %v", f, err)
			continue
		}
		for _, l := range values {
			if !strings.Contains(content, l.value) {
				t.Errorf("%s: %s = %q is not shown", f, l.path, l.value)
			}
		}
	}
}

var markRef = regexp.MustCompile(`<a class="mark (fatal|warning|info)" id="value-(\d+)" href="#finding-(\d+)"`)

// TestHTMLLinks checks that findings and values link to each other.
func TestHTMLLinks(t *testing.T) {
	c := shared(t)
	marks := 0
	for _, f := range caseFiles(t, "invalid-*.xml") {
		_, src := syntaxCase(t, f)
		r := check(t, c, src)
		page := string(r.HTML)
		for _, m := range markRef.FindAllStringSubmatch(page, -1) {
			marks++
			if m[2] != m[3] {
				t.Errorf("%s: mark value-%s links to finding-%s", f, m[2], m[3])
			}
			if !strings.Contains(page, `id="finding-`+m[3]+`"`) || !strings.Contains(page, `href="#value-`+m[2]+`"`) {
				t.Errorf("%s: finding %s and its value are not linked both ways", f, m[2])
			}
			// A value with several findings is marked as its worst.
			if !strings.Contains(page, `data-finding="`) {
				t.Errorf("%s: value of finding %s is not marked", f, m[2])
			}
		}
	}
	if marks < 50 {
		t.Errorf("only %d findings linked to values", marks)
	}
}

func TestHTMLLinkByPath(t *testing.T) {
	values := []valueTag{
		{path: "/BillingDocument[1]/Seller[1]/Name[1]", term: "BT-27"},
		{path: "/BillingDocument[1]/Line[1]/NetAmount[1]", term: "BT-131"},
		{path: "/BillingDocument[1]/Line[2]/LineIdentifier[1]", term: "BT-126"},
		{path: "/BillingDocument[1]/Line[2]/NetAmount[1]", term: "BT-131"},
		{path: "/BillingDocument[1]/Buyer[1]/PostalAddress[1]/CountryCode[1]", term: "BT-55"},
	}
	for _, tc := range []struct {
		f    Finding
		want string
	}{
		{Finding{Source: SourceSchema, BillingLocation: "/BillingDocument[1]/Line[2]/NetAmount[1]"}, values[3].path},
		{Finding{Source: SourceSchema, BillingLocation: "/en:BillingDocument[1]/en:Line[2]/en:NetAmount[1]"}, values[3].path},
		{Finding{Source: SourceSchema, BillingLocation: "/BillingDocument[1]/Line[2]"}, values[2].path},
		{Finding{Source: SourceSchema, BillingLocation: "/BillingDocument[1]"}, ""},
		{Finding{Source: SourceSchema, BillingLocation: "/BillingDocument[1]", Rule: "BT-55"}, values[4].path},
		{Finding{Source: SourceSchema, BillingLocation: "/BillingDocument[1]", Rule: "BT-131"}, ""}, // ambiguous
		// BR-CO-10 is about BT-106 and BT-131. BT-106 is not shown, BT-131 twice.
		{Finding{Source: SourceSchema, BillingLocation: "/BillingDocument[1]", Rule: "BR-CO-10"}, ""},
		{Finding{Source: SourceSyntax, BillingLocation: "/BillingDocument[1]/Seller[1]/Name[1]"}, ""},
	} {
		got := ""
		if v := target(tc.f, values); v != nil {
			got = v.path
		}
		if got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.f, got, tc.want)
		}
	}
}

func TestTermsOf(t *testing.T) {
	if got := strings.Join(termsOf("BR-CO-10"), " "); got != "BT-106 BT-131" {
		t.Errorf("BR-CO-10: %q", got)
	}
	if got := strings.Join(termsOf("BT-55"), " "); got != "BT-55" {
		t.Errorf("BT-55: %q", got)
	}
	if got := termsOf("BR-2"); got != nil {
		t.Errorf("BR-2: %q", got)
	}
	values := []valueTag{
		{path: "/BillingDocument[1]/DocumentTotals[1]/LineNetTotal[1]", term: "BT-106"},
		{path: "/BillingDocument[1]/Line[1]/NetAmount[1]", term: "BT-131"},
	}
	if v := target(Finding{Source: SourceSchema, BillingLocation: "/BillingDocument[1]", Rule: "BR-CO-10"}, values); v == nil || v.term != "BT-106" {
		t.Errorf("BR-CO-10 links to %+v", v)
	}
}

func TestElementEnd(t *testing.T) {
	page := `<p><span class="v" data-path="/a[1]">x<span class="code">1</span></span><a class="v">y</a><abbr>z</abbr></p>`
	start := strings.Index(page, "<span")
	if got := page[start:elementEnd(page, start)]; got != `<span class="v" data-path="/a[1]">x<span class="code">1</span></span>` {
		t.Errorf("%q", got)
	}
	start = strings.Index(page, "<a ")
	if got := page[start:elementEnd(page, start)]; got != `<a class="v">y</a>` {
		t.Errorf("%q", got)
	}
}

package tests

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

// The visualization renders a BillingDocument as HTML. It must leave nothing
// out: every value of every valid test case, text or attribute, appears in
// the page, as text or in an attribute (formatted numbers and dates keep
// the value as written in data-value).

func visualizationSheet(t *testing.T) *engine.Stylesheet {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "visualization"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "billing-to-html.xsl"))
	if err != nil {
		t.Fatal(err)
	}
	// BaseDir resolves the include of the generated code lists.
	sheet, diags := engine.Compile(engine.Request{Stylesheet: string(b), BaseDir: dir})
	for _, d := range diags {
		if d.Severity == engine.SeverityError {
			t.Fatal(d.Message)
		}
	}
	return sheet
}

// pageContent collects all text and attribute values of an XHTML page.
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
				b.WriteString(a.Value)
				b.WriteString("\x00")
			}
		case xml.CharData:
			b.Write(tok)
		}
	}
}

func TestVisualization(t *testing.T) {
	sheet := visualizationSheet(t)
	for _, f := range validCases(t) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		values, err := leaves(string(src))
		if err != nil {
			t.Fatal(err)
		}
		for _, lang := range []string{"de", "en"} {
			res := sheet.Transform(engine.TransformRequest{Source: string(src), Params: map[string]string{"lang": lang}})
			for _, d := range res.Diagnostics {
				if d.Severity == engine.SeverityError {
					t.Fatalf("%s (%s): %s", f, lang, d.Message)
				}
			}
			content, err := pageContent(res.Output)
			if err != nil {
				t.Errorf("%s (%s): page is not well-formed: %v", f, lang, err)
				continue
			}
			for _, l := range values {
				if !strings.Contains(content, l.value) {
					t.Errorf("%s (%s): %s = %q is not shown", f, lang, l.path, l.value)
				}
			}
		}
	}
}

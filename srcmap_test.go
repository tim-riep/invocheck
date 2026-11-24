package invocheck

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestSourcePaths(t *testing.T) {
	doc := []byte(`<?xml version="1.0"?>
<?src /Invoice[1]?>
<BillingDocument xmlns="urn:x">
  <?src /Invoice[1]/cbc:ID[1]?>
  <DocumentNumber>1</DocumentNumber>
  <Note><Content>a</Content></Note>
  <?src /Invoice[1]/cac:InvoiceLine[2]?>
  <Line><?src /Invoice[1]/cac:InvoiceLine[2]/cbc:ID[1]?><LineIdentifier>2</LineIdentifier></Line>
</BillingDocument>`)
	paths := sourcePaths(doc)
	for loc, want := range map[string]string{
		"/BillingDocument[1]":                           "/Invoice[1]",
		"/BillingDocument[1]/DocumentNumber[1]":         "/Invoice[1]/cbc:ID[1]",
		"/BillingDocument[1]/Note[1]/Content[1]":        "/Invoice[1]", // no counterpart: the document
		"/en:BillingDocument[1]/en:Line[1]":             "/Invoice[1]/cac:InvoiceLine[2]",
		"/BillingDocument[1]/Line[1]/LineIdentifier[1]": "/Invoice[1]/cac:InvoiceLine[2]/cbc:ID[1]",
	} {
		if got := sourcePath(paths, loc); got != want {
			t.Errorf("%s: %q, want %q", loc, got, want)
		}
	}
	if bytes.Contains(withoutSourcePaths(doc), []byte("<?src")) {
		t.Error("source paths not removed")
	}
}

// TestSourceLocations checks that the findings of the schema for a UBL
// invoice name the place in the UBL document, with its line.
func TestSourceLocations(t *testing.T) {
	src, err := os.ReadFile(casesDir + "/BASE/valid-totals-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	ubl, err := transform(compileFile(t, "mapping/ubl/billing-to-ubl.xsl"), string(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	// The line has category S, a rate of 0 breaks BR-S-5 on the line.
	i := strings.Index(ubl, "<cac:ClassifiedTaxCategory>")
	j := i + strings.Index(ubl[i:], "<cbc:Percent>19</cbc:Percent>")
	ubl = ubl[:j] + "<cbc:Percent>0</cbc:Percent>" + ubl[j+len("<cbc:Percent>19</cbc:Percent>"):]
	r := check(t, shared(t), []byte(ubl))
	if bytes.Contains(r.BillingDocument, []byte("<?src")) {
		t.Error("BillingDocument keeps the source paths")
	}
	lines := strings.Split(ubl, "\n")
	found := false
	for _, f := range r.Findings {
		if f.Source != SourceEN16931 {
			continue
		}
		if !strings.HasPrefix(f.Location, "/Invoice[1]") || !strings.HasPrefix(f.BillingLocation, "/BillingDocument[1]") {
			t.Errorf("%s: location %q, billing location %q", f.Rule, f.Location, f.BillingLocation)
		}
		if f.Rule != "BR-S-05" {
			continue
		}
		found = true
		if f.Location != "/Invoice[1]/cac:InvoiceLine[1]/cac:Item[1]/cac:ClassifiedTaxCategory[1]" || f.BillingLocation != "/BillingDocument[1]/Line[1]/VATInformation[1]" {
			t.Errorf("BR-S-05 at %q, %q", f.Location, f.BillingLocation)
		}
		if f.Line < 1 || f.Line > len(lines) || !strings.Contains(lines[f.Line-1], "<cac:ClassifiedTaxCategory>") || f.Col < 1 {
			t.Errorf("BR-S-05 at line %d col %d", f.Line, f.Col)
		}
	}
	if !found {
		t.Fatalf("BR-S-05 not reported: %+v", r.Findings)
	}
}

// TestTermLocations checks the places of findings of CEN: their location in
// the invoice as CEN reports it, with line and column, and the place in the
// BillingDocument, also without the HTML report.
func TestTermLocations(t *testing.T) {
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	src, err := os.ReadFile("testdata/invalid-ubl.xml")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(src), "\n")
	want := map[string]string{
		"BR-CO-10": "/Invoice[1]/cac:LegalMonetaryTotal[1]",
		"BR-CL-14": "/Invoice[1]/cac:AccountingCustomerParty[1]/cac:Party[1]/cac:PostalAddress[1]/cac:Country[1]/cbc:IdentificationCode[1]",
	}
	billing := map[string]string{
		"BR-CO-10": "/BillingDocument[1]",
		"BR-CL-14": "/BillingDocument[1]/Buyer[1]/PostalAddress[1]/CountryCode[1]",
	}
	for _, f := range check(t, c, src).Findings {
		w, ok := want[f.Rule]
		if !ok {
			continue
		}
		delete(want, f.Rule)
		if f.Location != w || f.BillingLocation != billing[f.Rule] {
			t.Errorf("%s: location %q, billing location %q", f.Rule, f.Location, f.BillingLocation)
		}
		name := w[strings.LastIndex(w, "/")+1 : strings.LastIndex(w, "[")]
		if f.Line < 1 || f.Line > len(lines) || !strings.Contains(lines[f.Line-1], "<"+name) {
			t.Errorf("%s: line %d does not hold %s", f.Rule, f.Line, name)
		}
	}
	if len(want) > 0 {
		t.Errorf("not reported: %v", want)
	}
}

// TestPositioner compares the positions of positioner with those of
// positionAt for every offset of a document, also past its end.
func TestPositioner(t *testing.T) {
	for _, doc := range []string{"", "a", "\n", "ab\ncd\n\nef", "\n\nx\r\ny\n"} {
		p := positioner{doc: []byte(doc), line: 1}
		for o := int64(0); o <= int64(len(doc))+1; o++ {
			if got, want := p.at(o), positionAt([]byte(doc), o); got != want {
				t.Errorf("%q at %d: %v, want %v", doc, o, got, want)
			}
		}
		// Every second offset only, as elementPositions asks.
		p = positioner{doc: []byte(doc), line: 1}
		for o := int64(0); o <= int64(len(doc)); o += 2 {
			if got, want := p.at(o), positionAt([]byte(doc), o); got != want {
				t.Errorf("%q at %d after a gap: %v, want %v", doc, o, got, want)
			}
		}
	}
}

// FuzzWithoutSourcePaths: the scanner removes what srcInstruction matches.
func FuzzWithoutSourcePaths(f *testing.F) {
	for _, s := range []string{
		"", "<a/>", `<?src /a[1]?><a><?src /a[1]/b[1]?><b/></a>`, "<?src?>", "<?srcx /a?>", "<?src /a", "<?src /a?<?src /b?>",
		"<?src\t/a?>x<?src\n?>", "<?src /a??>", "<<?src /a?>?src /b?>", "<?src /a?", "<?src \f?>",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, doc []byte) {
		want := srcInstruction.ReplaceAll(doc, nil)
		if got := withoutSourcePaths(doc); !bytes.Equal(got, want) {
			t.Errorf("%q: %q, want %q", doc, got, want)
		}
	})
}

func BenchmarkWithoutSourcePaths(b *testing.B) {
	c := shared(b)
	rep, err := c.Check(b.Context(), benchInput(b))
	if err != nil {
		b.Fatal(err)
	}
	// The BillingDocument with its source paths again.
	doc, err := transform(c.ubl.toBilling, string(benchInput(b)), nil)
	if err != nil || rep == nil {
		b.Fatal(err)
	}
	for b.Loop() {
		withoutSourcePaths([]byte(doc))
	}
}

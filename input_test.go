package invocheck

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestDetect(t *testing.T) {
	for name, tc := range map[string]struct {
		doc  string
		want Format
	}{
		"ubl invoice":               {`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`, UBLInvoice},
		"ubl credit note":           {`<?xml version="1.0"?><!-- c --><cn:CreditNote xmlns:cn="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"/>`, UBLCreditNote},
		"cii":                       {`<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"/>`, CII},
		"billing":                   {`<BillingDocument xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe"/>`, BillingDocument},
		"latin-1":                   {"<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><BillingDocument xmlns=\"https://xsd.riep-tech.de/electronic-invoicing/europe\"><Note>M\xfcller</Note></BillingDocument>", BillingDocument},
		"invoice without namespace": {`<Invoice/>`, Unknown},
		"wrong root in namespace":   {`<Order xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`, Unknown},
	} {
		got, _ := detect([]byte(tc.doc))
		if got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// TestBrokenInput checks that input that is no e-invoice comes back as a
// report with one fatal finding, and the HTML shows only the findings.
func TestBrokenInput(t *testing.T) {
	c := shared(t)
	for name, tc := range map[string]struct {
		doc  []byte
		text string // part of the German message
	}{
		"empty":             {nil, "leer"},
		"only spaces":       {[]byte(" \n\t "), "leer"},
		"not well-formed":   {[]byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"><cbc:ID>1</Invoice>`), "wohlgeformt"},
		"truncated":         {[]byte(`<BillingDocument xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe"><Seller>`), "wohlgeformt"},
		"no element":        {[]byte(`<?xml version="1.0"?><!-- nothing -->`), "kein XML-Element"},
		"text":              {[]byte("Rechnung 4711"), "kein XML-Element"},
		"pdf":               {[]byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n"), "wohlgeformt"},
		"foreign namespace": {[]byte(`<Invoice xmlns="urn:example:invoice"><ID>1</ID></Invoice>`), "{urn:example:invoice}Invoice"},
		"xhtml":             {[]byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body/></html>`), "keine unterstützte E-Rechnung"},
	} {
		t.Run(name, func(t *testing.T) {
			r := check(t, c, tc.doc)
			if r.Valid || r.Format != Unknown {
				t.Fatalf("valid=%v format=%v", r.Valid, r.Format)
			}
			if len(r.Findings) != 1 || r.Findings[0].Source != SourceInput || r.Findings[0].Severity != Fatal {
				t.Fatalf("findings %+v", r.Findings)
			}
			if !strings.Contains(r.Findings[0].Message, tc.text) {
				t.Errorf("message %q does not contain %q", r.Findings[0].Message, tc.text)
			}
			if r.BillingDocument != nil {
				t.Errorf("BillingDocument is set")
			}
			if len(r.HTML) == 0 || bytes.Contains(r.HTML, []byte(`class="sheet"`)) {
				t.Errorf("HTML must show the findings only:\n%s", r.HTML)
			}
		})
	}
}

func TestEnglishMessages(t *testing.T) {
	c := shared(t)
	r, err := c.CheckLanguage(context.Background(), nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	if r.Language != "en" || !strings.Contains(r.Findings[0].Message, "empty") {
		t.Errorf("%+v", r)
	}
	b, err := os.ReadFile(casesDir + "/BR-2/invalid-number-missing.xml")
	if err != nil {
		t.Fatal(err)
	}
	r, err = c.CheckLanguage(context.Background(), b, "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "number") {
		t.Errorf("%+v", r.Findings)
	}
	if _, err := c.CheckLanguage(context.Background(), b, "fr"); err == nil {
		t.Error("language fr accepted")
	}
	if _, err := New(Options{Language: "fr"}); err == nil {
		t.Error("New accepted language fr")
	}
}

func TestTooLarge(t *testing.T) {
	c, err := New(Options{MaxInputSize: 100, SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := check(t, c, bytes.Repeat([]byte(" "), 101))
	if r.Valid || len(r.Findings) != 1 || r.Findings[0].Source != SourceInput {
		t.Errorf("%+v", r)
	}
}

// TestLargeInvoice checks an invoice with many lines.
func TestLargeInvoice(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	src, err := os.ReadFile(casesDir + "/BR-2/invalid-number-missing.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(src)
	start := strings.Index(doc, "<Line>")
	end := strings.LastIndex(doc, "</Line>") + len("</Line>")
	line := doc[start:end]
	const n = 4000 // go-xslt explains content-model errors of up to about 5000 children
	var b strings.Builder
	b.WriteString(doc[:start])
	for i := 0; i < n; i++ {
		b.WriteString(line)
	}
	b.WriteString(doc[end:])
	big := []byte(b.String())
	r := check(t, shared(t), big)
	t.Logf("%d lines, %d bytes, %v, %d findings", n, len(big), r.Duration, len(r.Findings))
	if r.Valid {
		t.Fatal("valid")
	}
	// BR-2 for the missing number, and the duplicate line identifiers and
	// the totals no longer fit.
	rules := map[string]bool{}
	for _, f := range r.Findings {
		rules[f.Rule] = true
	}
	if !rules["BR-2"] {
		t.Errorf("BR-2 not reported: %+v", r.Findings)
	}
	if !bytes.Contains(r.HTML, []byte("Item 1")) {
		t.Error("HTML does not show the lines")
	}
}

// TestSyntaxFindings checks that the findings of the syntax checks are
// fatal and that the mapping still runs.
func TestSyntaxFindings(t *testing.T) {
	c := shared(t)
	to := compileFile(t, "en16931-xsd/mapping/ubl/billing-to-ubl.xsl")
	src, err := os.ReadFile(casesDir + "/BASE/valid-totals-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	ubl, err := transform(to, string(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	// cbc:UUID is not part of EN 16931 and would be lost.
	ubl = strings.Replace(ubl, "<cbc:ID>", "<cbc:UUID>x</cbc:UUID><cbc:ID>", 1)
	r := check(t, c, []byte(ubl))
	if r.Valid {
		t.Fatal("valid")
	}
	if len(r.Findings) != 1 {
		t.Fatalf("%+v", r.Findings)
	}
	f := r.Findings[0]
	if f.Rule != "UBL-MAP-0" || f.Severity != Fatal || f.Source != SourceSyntax || !strings.Contains(f.Location, "cbc:UUID") || !strings.Contains(f.Message, "cbc:UUID") {
		t.Errorf("%+v", f)
	}
	if len(r.BillingDocument) == 0 || !bytes.Contains(r.HTML, []byte(`class="sheet"`)) {
		t.Error("the invoice is not mapped and shown")
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := shared(t).Check(ctx, []byte("<x/>")); err == nil {
		t.Error("no error for a cancelled context")
	}
}

// TestConcurrent runs checks of all formats at once. Run it with -race.
func TestConcurrent(t *testing.T) {
	c := shared(t)
	var docs [][]byte
	for _, f := range caseFiles(t, "*.xml")[:40] {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, b)
	}
	want := make([]bool, len(docs))
	for i, d := range docs {
		want[i] = check(t, c, d).Valid
	}
	var wg sync.WaitGroup
	for round := 0; round < 4; round++ {
		for i, d := range docs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				lang := []string{"de", "en"}[(i+round)%2]
				r, err := c.CheckLanguage(context.Background(), d, lang)
				if err != nil {
					t.Error(err)
					return
				}
				if r.Valid != want[i] || r.Language != lang {
					t.Errorf("doc %d: valid=%v lang=%s", i, r.Valid, r.Language)
				}
			}()
		}
	}
	wg.Wait()
}

func TestCloseRemovesFiles(t *testing.T) {
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := c.dir
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("%s still exists", dir)
	}
}

func TestCENNotFound(t *testing.T) {
	if _, err := New(Options{CENArtefacts: t.TempDir()}); !errors.Is(err, ErrCENNotFound) {
		t.Errorf("error %v, want ErrCENNotFound", err)
	}
}

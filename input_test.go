package invocheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"golang.org/x/text/encoding/charmap"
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
		got, _ := detect([]byte(tc.doc), 0)
		if got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	// The root and maxNesting-1 elements in it are as deep as it goes.
	if got, err := detect(nested(maxNesting-1), 0); got != UBLInvoice || err != nil {
		t.Errorf("%d levels: %v %v", maxNesting, got, err)
	}
	if got, err := detect(nested(maxNesting), 0); got != Unknown || err == nil || err.key != "toodeep" {
		t.Errorf("%d levels: %v %+v", maxNesting+1, got, err)
	}
}

// nested is a UBL invoice root with n elements nested in it.
func nested(n int) []byte {
	return []byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2">` +
		strings.Repeat("<x>", n) + strings.Repeat("</x>", n) + `</Invoice>`)
}

// TestDeepInputMemory checks that a document of nothing but nested start
// tags is refused before it takes many times its size in memory.
func TestDeepInputMemory(t *testing.T) {
	doc := []byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2">` + strings.Repeat("<x>", 4<<20))
	allocs := testing.AllocsPerRun(1, func() {
		if _, err := detect(doc, 0); err == nil || err.key != "toodeep" {
			t.Fatalf("%+v", err)
		}
	})
	// Without the limit, every start tag allocates.
	if allocs > 10*maxNesting {
		t.Errorf("%.0f allocations for %d start tags", allocs, 4<<20)
	}
}

// TestNodeLimit checks the count of nodes: elements, attributes and texts,
// but not end tags.
func TestNodeLimit(t *testing.T) {
	// The root, its attribute (xmlns), and three children with one
	// attribute and one text each: 1 + 1 + 3*3 = 11 nodes.
	doc := []byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2">` +
		strings.Repeat(`<x a="1">t</x>`, 3) + `</Invoice>`)
	if got, err := detect(doc, 11); got != UBLInvoice || err != nil {
		t.Errorf("11 nodes, limit 11: %v %+v", got, err)
	}
	if got, err := detect(doc, 10); got != Unknown || err == nil || err.key != "toomany" {
		t.Errorf("11 nodes, limit 10: %v %+v", got, err)
	}
	if _, err := detect(doc, -1); err != nil {
		t.Errorf("no limit: %+v", err)
	}
	// Wide input stops at the limit, before the engine builds its tree
	// of it.
	wide := []byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2">` + strings.Repeat("<x/>", 1<<20))
	if _, err := detect(wide, 1000); err == nil || err.key != "toomany" || err.args[0] != 1 {
		t.Errorf("wide: %+v", err)
	}
	c, err := New(Options{MaxNodes: 1000, SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := check(t, c, wide)
	if r.Valid || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "mehr als 1000 Knoten") {
		t.Errorf("%+v", r.Findings)
	}
	// The default lets a large invoice pass: TestLargeInvoice.
}

// TestAttributeLimit checks that a start tag of too many attributes is
// refused before encoding/xml reads it, and that quotes, comments, CDATA
// and processing instructions do not count.
func TestAttributeLimit(t *testing.T) {
	attrs := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, ` a%d=""`, i)
		}
		return b.String()
	}
	root := `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"`
	ok := []byte(root + attrs(maxAttrs-1) + `><!-- a=1 a=2 > --><![CDATA[ <x a=1 b=2> ]]><?pi a=1 b=2?><x a="=>=" b='=>'/>` + strings.Repeat("=", 2*maxAttrs) + `</Invoice>`)
	if line, within := attrsWithin(ok, maxAttrs); !within {
		t.Errorf("refused at line %d", line)
	}
	if _, err := detect(ok, 0); err != nil {
		t.Errorf("%+v", err)
	}
	bad := []byte(root + ">\n<x\n" + attrs(maxAttrs+1) + "/></Invoice>")
	allocs := testing.AllocsPerRun(1, func() {
		if _, err := detect(bad, 0); err == nil || err.key != "toomanyattrs" || err.line != 2 {
			t.Fatalf("%+v", err)
		}
	})
	if allocs > 100 {
		t.Errorf("%.0f allocations before the refusal", allocs)
	}
	// A declaration is skipped as encoding/xml reads it: quotes, nested
	// declarations and comments in an internal subset do not end it
	// early, so a > in an entity value cannot make the scan take the
	// rest of the subset for text and a comment in it hide the root.
	dtd := `<!DOCTYPE Invoice [<!ENTITY a "x>y<!--"><!-- ' --><!ENTITY b '>'>]>` + "\n"
	for name, doc := range map[string][]byte{
		"start tag after a subset": []byte(`<!DOCTYPE Invoice [<!ENTITY a "x>y<!--">]>` + "\n" + root + attrs(maxAttrs+1) + "/><!-- -->"),
		"element in an entity":     []byte(`<!DOCTYPE Invoice [<!ENTITY e "<x` + strings.Repeat(` a=''`, 5) + `>">]>` + "\n" + root + attrs(maxAttrs+1) + "/>"),

		// encoding/xml takes the byte after <! as it is: this quote
		// opens nothing, the declaration ends at the first >.
		"quote after the bang": []byte(`<!'x>` + "\n" + root + attrs(maxAttrs+1) + "/>"),
	} {
		if line, within := attrsWithin(doc, maxAttrs); within || line != 2 {
			t.Errorf("%s: within=%v at line %d", name, within, line)
		}
	}
	if _, within := attrsWithin([]byte(dtd+root+"/>"), maxAttrs); !within {
		t.Error("a subset with quotes and comments refused")
	}
	// encoding/xml takes the first byte after <! as it is, without
	// reading it as a quote, a nesting < or the start of a comment; the
	// scan must too, or <!"> leaves it in quotes for the rest of the input
	// while the decoder reads the next start tag whole.
	for name, decl := range map[string]string{"quote": `<!">`, "apostrophe": `<!'>`, "nesting": `<!<>`, "comment": `<!<!-- > -->`} {
		doc := []byte(root + ">" + decl + "\n<x" + attrs(maxAttrs+1) + "/></Invoice>")
		if line, within := attrsWithin(doc, maxAttrs); within || line != 2 {
			t.Errorf("%s: within=%v at line %d", name, within, line)
		}
		if _, err := detect(doc, 0); err == nil || err.key != "toomanyattrs" {
			t.Errorf("%s: %+v", name, err)
		}
	}
	// UTF-16 is not scanned byte by byte.
	if _, within := attrsWithin(append([]byte{0xff, 0xfe, '<', 0}, bad...), maxAttrs); !within {
		t.Error("UTF-16 input scanned")
	}
}

// TestAttributeLimitEncoded checks the limit of attributes in a declared
// encoding that is not ASCII compatible: in EBCDIC the raw bytes hold no
// start tag the raw scan could see, so the decoded characters count.
func TestAttributeLimitEncoded(t *testing.T) {
	ebcdic := func(body string) []byte {
		enc, err := charmap.CodePage037.NewEncoder().String("\n" + body)
		if err != nil {
			t.Fatal(err)
		}
		return []byte(`<?xml version="1.0" encoding="IBM037"?>` + enc)
	}
	root := `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"`
	ok := ebcdic(root + `><!-- a=1 > b=2 --><![CDATA[ <x a=1 b=2> ]]]><?pi a=1 b=2?>` +
		`<x` + attrsOf(maxAttrs-2) + ` b="=>=" c='=>'/>` + strings.Repeat("=", 2*maxAttrs) + `</Invoice>`)
	if got, err := detect(ok, 0); got != UBLInvoice || err != nil {
		t.Errorf("refused: %v %+v", got, err)
	}
	bad := ebcdic(root + ">\n<x\n" + attrsOf(maxAttrs+1) + "/></Invoice>")
	if _, within := attrsWithin(bad, maxAttrs); !within {
		t.Fatal("the raw scan sees the EBCDIC start tag; the test proves nothing")
	}
	allocs := testing.AllocsPerRun(1, func() {
		if _, err := detect(bad, 0); err == nil || err.key != "toomanyattrs" || err.line != 3 {
			t.Fatalf("%+v", err)
		}
	})
	// The decoder reads behind the scan: it may hold up to maxAttrs
	// attributes of the tag, not millions.
	if allocs > 4*maxAttrs {
		t.Errorf("%.0f allocations before the refusal", allocs)
	}
}

// TestAttrScanner checks the streaming scan byte by byte, so every
// construct is split across reads.
func TestAttrScanner(t *testing.T) {
	for name, tc := range map[string]struct {
		doc  string
		fail bool
	}{
		"within":        {"<x" + attrsOf(3) + "/>", false},
		"over":          {"<x" + attrsOf(4) + "/>", true},
		"quoted":        {`<x a="==>" b='=>=' c="'"/>`, false},
		"comment":       {"<!-- <x a=1 b=2 c=3 d=4> --->", false},
		"cdata":         {"<![CDATA[ <x a=1 b=2 c=3 d=4> ]]]>", false},
		"pi":            {"<?pi a=1 b=2 c=3 d=4 ?>", false},
		"declaration":   {"<!ENTITY a=1 b=2 c=3 d=4>", false},
		"end tag":       {"</x a=1 b=2 c=3 d=4>", false},
		"text":          {"<x>a=1 b=2 c=3 d=4</x>", false},
		"after comment": {"<!-- \" --><x" + attrsOf(4) + "/>", true},
		"after cdata":   {"<![CDATA[ ' ]]><x" + attrsOf(4) + "/>", true},
		"two tags":      {"<x" + attrsOf(3) + "><y" + attrsOf(3) + "/></x>", false},
		// encoding/xml reads <!> as the start of a declaration; the tag is in it.
		"short bang":    {"<!>" + "<x" + attrsOf(4) + "/>", false},
		"subset":        {`<!DOCTYPE I [<!ENTITY a "x>y<!--"><!-- ' > --><!ENTITY b '>'>]><x` + attrsOf(4) + "/>", true},
		"subset within": {`<!DOCTYPE I [<!ENTITY a "x>y<!--"><!-- ' > --><!ENTITY b '>'>]><x` + attrsOf(3) + "/>", false},
		"bang quote":    {`<!'x><x` + attrsOf(4) + "/>", true},
		"nested <>":     {`<!DOCTYPE I [<>]><x` + attrsOf(4) + "/>", true},
	} {
		s := &attrScanner{r: iotest.OneByteReader(strings.NewReader(tc.doc)), max: 3, line: 1}
		_, err := io.ReadAll(s)
		var many *tooManyAttrs
		if got := errors.As(err, &many); got != tc.fail {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func attrsOf(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, ` a%d=""`, i)
	}
	return b.String()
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
		"too deep":          {nested(maxNesting), "tiefer als 10000 Ebenen"},
		"too many attrs":    {[]byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"` + strings.Repeat(` a=""`, maxAttrs+1) + `/>`), "mehr als 10000 Attribute"},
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
	_, b := syntaxCase(t, casesDir+"/BR-2/invalid-number-missing.xml")
	r, err = c.CheckLanguage(context.Background(), b, "en")
	if err != nil {
		t.Fatal(err)
	}
	if r.Count(Fatal) != 1 || r.Findings[0].Rule != "BR-02" || !strings.Contains(r.Findings[0].Message, "number") {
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
	_, src := syntaxCase(t, casesDir+"/BR-2/invalid-number-missing.xml")
	doc := string(src)
	start := strings.Index(doc, "<cac:InvoiceLine>")
	end := strings.LastIndex(doc, "</cac:InvoiceLine>") + len("</cac:InvoiceLine>")
	line := doc[start:end]
	const n = 4000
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
	// BR-02 for the missing number, and the totals no longer fit.
	rules := map[string]bool{}
	for _, f := range r.Findings {
		rules[f.Rule] = true
	}
	if !rules["BR-02"] || !rules["BR-CO-10"] {
		t.Errorf("BR-02 or BR-CO-10 not reported: %v", rules)
	}
	if !bytes.Contains(r.HTML, []byte("Item 1")) {
		t.Error("HTML does not show the lines")
	}
}

// TestSyntaxFindings checks that the findings of the syntax checks are
// warnings, which leave an invoice valid, and that the mapping still runs.
func TestSyntaxFindings(t *testing.T) {
	c := shared(t)
	to := compileFile(t, "mapping/ubl/billing-to-ubl.xsl")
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
	if !r.Valid {
		t.Fatalf("invalid: %+v", r.Findings)
	}
	var f *Finding
	for i := range r.Findings {
		if r.Findings[i].Source == SourceSyntax {
			f = &r.Findings[i]
		}
	}
	if f == nil || f.Rule != "UBL-MAP-0" || f.Severity != Warning || !strings.Contains(f.Location, "cbc:UUID") || !strings.Contains(f.Message, "cbc:UUID") {
		t.Errorf("%+v", r.Findings)
	}
	if len(r.BillingDocument) == 0 || !bytes.Contains(r.HTML, []byte(`class="sheet"`)) {
		t.Error("the invoice is not mapped and shown")
	}
}

// TestBillingDocumentInput checks that a BillingDocument is not checked:
// EN 16931 is checked with the artefacts of CEN, for UBL and CII.
func TestBillingDocumentInput(t *testing.T) {
	b, err := os.ReadFile(casesDir + "/BASE/valid-totals-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	r := check(t, shared(t), b)
	if r.Valid || r.Verdict != VerdictUnchecked || len(r.Findings) != 1 || r.Findings[0].Source != SourceInput || !strings.Contains(r.Findings[0].Message, "BillingDocument") {
		t.Errorf("%+v", r)
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := shared(t).Check(ctx, []byte("<x/>")); err == nil {
		t.Error("no error for a cancelled context")
	}
}

// manyLines is the UBL invoice valid-header-invoice.xml with its invoice
// line repeated n more times.
func manyLines(t *testing.T, n int) []byte {
	t.Helper()
	src, err := os.ReadFile("tests/ubl/BASE/valid-header-invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(src, []byte("<cac:InvoiceLine>"))
	end := bytes.Index(src, []byte("</cac:InvoiceLine>"))
	if start < 0 || end < 0 {
		t.Fatal("no invoice line")
	}
	end += len("</cac:InvoiceLine>")
	var big []byte
	big = append(big, src[:end]...)
	big = append(big, bytes.Repeat(src[start:end], n)...)
	return append(big, src[end:]...)
}

// TestCancelledWhileRunning cancels a check of a large invoice while it
// runs: the check returns the error of ctx instead of a report with failed
// stages.
func TestCancelledWhileRunning(t *testing.T) {
	big := manyLines(t, 1000)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	r, err := shared(t).Check(ctx, big)
	if err == nil {
		t.Fatalf("no error, report with %d findings", len(r.Findings))
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
}

// TestCancelledInsideStylesheet cancels the stylesheet of CEN, the longest
// stage of a check, while it runs: it stops within a fraction of the
// seconds it takes on 1000 lines.
func TestCancelledInsideStylesheet(t *testing.T) {
	big := manyLines(t, 1000)
	c := shared(t)
	rel, _ := releaseFor(issueDate(big, UBLInvoice))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	began := time.Now()
	_, err := transformContext(ctx, c.cen[rel.UBL], string(big), nil)
	took := time.Since(began)
	if err == nil {
		t.Fatal("no error for a cancelled run")
	}
	if took > 2*time.Second {
		t.Errorf("the run took %v after a deadline of 100ms", took)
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

func TestCheckWith(t *testing.T) {
	c := shared(t)
	_, b := syntaxCase(t, casesDir+"/BR-2/invalid-number-missing.xml")
	r, err := c.CheckWith(context.Background(), b, Options{Language: "en", SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Language != "en" || len(r.HTML) != 0 || r.Findings[0].Rule != "BR-02" {
		t.Errorf("SkipHTML: language %q, %d bytes of HTML, %+v", r.Language, len(r.HTML), r.Findings)
	}
	r, err = c.CheckWith(context.Background(), b, Options{Language: "de"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Language != "de" || len(r.HTML) == 0 {
		t.Errorf("with HTML: language %q, %d bytes of HTML", r.Language, len(r.HTML))
	}
	if _, err := c.CheckWith(context.Background(), b, Options{Language: "fr"}); err == nil {
		t.Error("language fr accepted")
	}
}

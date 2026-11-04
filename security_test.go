package invocheck

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// secretFile writes a file outside the artefacts of the Checker whose
// content no check may show.
func secretFile(t *testing.T) (path, content string) {
	t.Helper()
	content = "SECRET-7f3a9c"
	path = filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, content
}

// withDoctype puts doctype in front of the root element of the UBL invoice
// valid-header-invoice.xml and replaces its first note by note.
func withDoctype(t *testing.T, doctype, note string) []byte {
	t.Helper()
	src, err := os.ReadFile("tests/ubl/BASE/valid-header-invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	i := strings.Index(s, "<Invoice ")
	j := strings.Index(s, "<cbc:Note>")
	k := strings.Index(s, "</cbc:Note>")
	if i < 0 || j < 0 || k < j {
		t.Fatal("unexpected test invoice")
	}
	return []byte(s[:i] + doctype + "\n" + s[i:j] + "<cbc:Note>" + note + s[k:])
}

// TestNoFileReadThroughDTD checks invoices whose DTD names a local file: an
// external entity, an external DTD subset and an attribute default from
// such a subset. None may bring the content of the file into the report,
// the BillingDocument or a finding.
func TestNoFileReadThroughDTD(t *testing.T) {
	secret, content := secretFile(t)
	dtd := filepath.Join(filepath.Dir(secret), "invoice.dtd")
	if err := os.WriteFile(dtd, []byte(`<!ENTITY leak SYSTEM "file://`+secret+`">`+"\n"+
		`<!ATTLIST cbc:ID schemeID CDATA "`+content+`"><!ATTLIST cbc:EndpointID schemeID CDATA "`+content+`"><!ATTLIST cbc:CompanyID schemeID CDATA "`+content+`">`), 0o644); err != nil {
		t.Fatal(err)
	}
	c := shared(t)
	for name, doc := range map[string][]byte{
		"external entity":   withDoctype(t, `<!DOCTYPE Invoice [<!ENTITY leak SYSTEM "file://`+secret+`">]>`, "&leak;"),
		"external subset":   withDoctype(t, `<!DOCTYPE Invoice SYSTEM "file://`+dtd+`">`, "&leak;"),
		"attribute default": withDoctype(t, `<!DOCTYPE Invoice SYSTEM "file://`+dtd+`">`, "plain"),
		"parameter entity":  withDoctype(t, `<!DOCTYPE Invoice [<!ENTITY % p SYSTEM "file://`+dtd+`"> %p;]>`, "plain"),
	} {
		t.Run(name, func(t *testing.T) {
			r := check(t, c, doc)
			if bytes.Contains(r.HTML, []byte(content)) || bytes.Contains(r.BillingDocument, []byte(content)) {
				t.Fatalf("the content of %s is in the report", secret)
			}
			for _, f := range r.Findings {
				if strings.Contains(f.Message, content) {
					t.Fatalf("the content of %s is in a finding: %s", secret, f.Message)
				}
			}
		})
	}
}

// TestEntityExpansion checks an invoice whose entities expand to a
// gigabyte ("billion laughs"): it is refused as input, without expanding
// them.
func TestEntityExpansion(t *testing.T) {
	var d strings.Builder
	d.WriteString(`<!DOCTYPE Invoice [<!ENTITY a0 "` + strings.Repeat("a", 100) + `">`)
	for i := 1; i <= 7; i++ {
		d.WriteString(`<!ENTITY a` + string(rune('0'+i)) + ` "` + strings.Repeat("&a"+string(rune('0'+i-1))+";", 10) + `">`)
	}
	d.WriteString(`]>`)
	r := check(t, shared(t), withDoctype(t, d.String(), "&a7;"))
	if r.Verdict != VerdictUnchecked {
		t.Errorf("verdict %q, want %q", r.Verdict, VerdictUnchecked)
	}
	if len(r.HTML) > 1<<20 {
		t.Errorf("the report has %d bytes", len(r.HTML))
	}
}

// TestDTD checks invoices with a DTD that the XSLT engine would amplify:
// attribute defaults it adds to every element they name (200 defaults on
// 20,000 empty elements, 80 KB, took minutes and gigabytes), and an
// entity of markup it splices into a CDATA section, where encoding/xml
// sees no reference (14 KB became 4 million elements). Any DOCTYPE is
// refused as input, also in a comment or a CDATA section, where the
// engine finds it too.
func TestDTD(t *testing.T) {
	var attlist strings.Builder
	attlist.WriteString(`<!ATTLIST x`)
	for i := range 200 {
		fmt.Fprintf(&attlist, ` a%d CDATA "v"`, i)
	}
	attlist.WriteString(`>`)
	body := strings.Repeat("<x/>", 20000)
	entity := `<!ENTITY e "]]>` + strings.Repeat("<x/>", 2000) + `<![CDATA[">`
	refs := `<y><![CDATA[` + strings.Repeat("&e;", 1900) + `]]></y>`
	c := shared(t)
	for name, doc := range map[string]string{
		"attribute defaults":    `<?xml version="1.0"?>` + "\n<!DOCTYPE Invoice [" + attlist.String() + "]>" + ublRoot + body + `</Invoice>`,
		"defaults in a comment": ublRoot + "\n<!-- <!DOCTYPE Invoice [" + attlist.String() + "]> -->" + body + `</Invoice>`,
		"defaults in CDATA":     ublRoot + "\n<x><![CDATA[<!DOCTYPE Invoice [" + attlist.String() + "]>]]></x>" + body + `</Invoice>`,
		"markup in CDATA":       `<?xml version="1.0"?>` + "\n<!DOCTYPE Invoice [" + entity + "]>" + ublRoot + refs + `</Invoice>`,
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			r := check(t, c, []byte(doc))
			if r.Verdict != VerdictUnchecked || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "DOCTYPE, Zeile 2") {
				t.Errorf("verdict %q, findings %+v", r.Verdict, r.Findings)
			}
			if d := time.Since(start); d > 10*time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
}

const ublRoot = `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2">`

// TestNamespaceCopies checks an invoice of many namespace prefixes on the
// root and a new one on each of many children: the engine copies the
// bindings in scope for each child, 460 KB took 48 GB of allocations in a
// minute. It is refused as input; declaring the same few prefixes again
// on every element, as some writers do, is not.
func TestNamespaceCopies(t *testing.T) {
	var b strings.Builder
	b.WriteString(ublRoot[:len(ublRoot)-1])
	for i := range 9000 {
		fmt.Fprintf(&b, ` xmlns:p%d="u"`, i)
	}
	b.WriteString(">" + strings.Repeat(`<x xmlns:q="u"/>`, 20000) + "</Invoice>")
	start := time.Now()
	r := check(t, shared(t), []byte(b.String()))
	if r.Verdict != VerdictUnchecked || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "zu viele Namensräume") {
		t.Errorf("verdict %q, findings %+v", r.Verdict, r.Findings)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
	again := ublRoot + strings.Repeat(`<x xmlns:a="a" xmlns:b="b" xmlns:c="c" xmlns:d="d" xmlns:e="e" xmlns:f="f" xmlns:g="g" xmlns:h="h" xmlns:i="i"/>`, 200000) + "</Invoice>"
	if _, err := detect([]byte(again), -1); err != nil {
		t.Errorf("the same prefixes on every element: %+v", err)
	}
}

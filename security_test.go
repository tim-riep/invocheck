package invocheck

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
)

const cases = "../../tests/ubl"

func invoke(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestExitCodes(t *testing.T) {
	valid := cases + "/BASE/valid-totals-full.xml"
	invalid := cases + "/BR-2/invalid-number-missing.xml"
	broken := filepath.Join(t.TempDir(), "broken.xml")
	if err := os.WriteFile(broken, []byte("<a>"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		args []string
		code int
		out  string
	}{
		"valid":              {[]string{valid}, 0, "GÜLTIG (UBL 2.1 Invoice, CEN 1.3.16)"},
		"invalid":            {[]string{invalid}, 1, "BR-02: Die Rechnungsnummer"},
		"english":            {[]string{"-lang", "en", invalid}, 1, "INVALID"},
		"broken":             {[]string{broken}, 2, "NICHT GEPRÜFT"},
		"missing file":       {[]string{"does-not-exist.xml"}, 2, ""},
		"valid and broken":   {[]string{valid, broken}, 2, "GÜLTIG"},
		"valid and invalid":  {[]string{valid, invalid}, 1, "UNGÜLTIG"},
		"reject":             {[]string{"../../tests/cius/xrechnung-3.0.2-schematron-2.2.0/BR-DE-15/invalid-buyer-reference-missing-ubl.xml"}, 3, "ABLEHNUNG EMPFOHLEN"},
		"reject and invalid": {[]string{"../../tests/cius/xrechnung-3.0.2-schematron-2.2.0/BR-DE-15/invalid-buyer-reference-missing-ubl.xml", invalid}, 1, "UNGÜLTIG"},
		"no file":            {nil, 2, ""},
		"bad language":       {[]string{"-lang", "fr", valid}, 2, ""},
		"unknown flag":       {[]string{"-cen", t.TempDir(), valid}, 2, ""},
		"enough time":        {[]string{"-timeout", "1m", valid}, 0, "GÜLTIG"},
		"bad timeout":        {[]string{"-timeout", "soon", valid}, 2, ""},
	} {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := invoke(t, "", tc.args...)
			if code != tc.code {
				t.Errorf("exit %d, want %d\n%s%s", code, tc.code, out, errOut)
			}
			if !strings.Contains(out, tc.out) {
				t.Errorf("output does not contain %q:\n%s", tc.out, out)
			}
		})
	}
}

func TestStdin(t *testing.T) {
	b, err := os.ReadFile(cases + "/BASE/valid-totals-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := invoke(t, string(b), "-"); code != 0 {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
}

func TestJSON(t *testing.T) {
	code, out, _ := invoke(t, "", "-json", cases+"/BR-2/invalid-number-missing.xml", cases+"/BASE/valid-totals-full.xml")
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	var reports []struct {
		File     string
		Format   string
		Valid    bool
		Findings []struct{ Rule, Severity, Source string }
		HTML     any
	}
	if err := json.Unmarshal([]byte(out), &reports); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(reports) != 2 || reports[0].Valid || !reports[1].Valid || reports[0].Format != "ubl-invoice" {
		t.Fatalf("%+v", reports)
	}
	if f := reports[0].Findings; len(f) != 1 || f[0].Rule != "BR-02" || f[0].Severity != "fatal" || f[0].Source != "en16931" {
		t.Errorf("%+v", f)
	}
	if strings.Contains(out, "<html") {
		t.Error("JSON contains HTML")
	}
}

func TestHTML(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "report.html")
	if code, stdout, errOut := invoke(t, "", "-html", out, cases+"/BR-2/invalid-number-missing.xml"); code != 1 {
		t.Fatalf("exit %d\n%s%s", code, stdout, errOut)
	}
	b, err := os.ReadFile(out)
	if err != nil || !bytes.Contains(b, []byte("BR-02")) {
		t.Fatalf("%v %d bytes", err, len(b))
	}
	// Several files: one report per file.
	invoke(t, "", "-html", out, cases+"/BR-2/invalid-number-missing.xml", cases+"/BASE/valid-totals-full.xml")
	for _, name := range []string{"report-invalid-number-missing.html", "report-valid-totals-full.html"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}

// TestTimeout checks a large invoice that takes seconds with a timeout far
// below that: it counts as not checked, and the next file is checked.
func TestTimeout(t *testing.T) {
	src, err := os.ReadFile(cases + "/BASE/valid-header-invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(src, []byte("<cac:InvoiceLine>"))
	end := bytes.Index(src, []byte("</cac:InvoiceLine>")) + len("</cac:InvoiceLine>")
	if start < 0 || end < start {
		t.Fatal("no invoice line")
	}
	var big []byte
	big = append(big, src[:end]...)
	big = append(big, bytes.Repeat(src[start:end], 1000)...)
	big = append(big, src[end:]...)
	file := filepath.Join(t.TempDir(), "big.xml")
	if err := os.WriteFile(file, big, 0o644); err != nil {
		t.Fatal(err)
	}
	valid := cases + "/BASE/valid-totals-full.xml"
	code, out, errOut := invoke(t, "", "-lang", "en", "-timeout", "200ms", file, valid)
	if code != 2 {
		t.Errorf("exit %d, want 2\n%s%s", code, out, errOut)
	}
	if !strings.Contains(errOut, "big.xml: check stopped after 200ms") {
		t.Errorf("stderr: %q", errOut)
	}
	if !strings.Contains(out, "valid-totals-full.xml") || !strings.Contains(out, "VALID") {
		t.Errorf("the second file was not checked:\n%s", out)
	}
}

func TestPDF(t *testing.T) {
	x, err := os.ReadFile("../../tests/cius/zugferd-2.5.2-en16931/SCHEMA/valid-en16931-cii.xml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.pdf")
	empty := filepath.Join(dir, "empty.pdf")
	os.WriteFile(ok, pdfgen.Build(pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: x, AFRelationship: "Data"}}, Level: "EN 16931", FileName: "factur-x.xml"}), 0o600)
	os.WriteFile(empty, pdfgen.Build(pdfgen.Options{}), 0o600)
	code, out, errOut := invoke(t, "", "-lang", "en", ok)
	if code != 0 || !strings.Contains(out, "(PDF: factur-x.xml)") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
	code, out, errOut = invoke(t, "", "-lang", "en", empty)
	if code != 2 || !strings.Contains(out, "PDF container: The PDF file embeds no invoice XML") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
}

func TestProfileFlags(t *testing.T) {
	const xr = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0"
	valid := cases + "/BASE/valid-header-invoice.xml"
	rules := filepath.Join(t.TempDir(), "acme.sch")
	os.WriteFile(rules, []byte(`<schema xmlns="http://purl.oclc.org/dsdl/schematron"><ns prefix="en" uri="https://xsd.riep-tech.de/electronic-invoicing/europe"/>
	  <pattern><rule context="en:BillingDocument"><report id="ACME-1" test="true()">Always.</report></rule></pattern></schema>`), 0o644)
	evil := filepath.Join(t.TempDir(), "evil.xsl")
	os.WriteFile(evil, []byte(`<xsl:stylesheet version="3.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform"><xsl:include href="x.xsl"/></xsl:stylesheet>`), 0o644)
	for name, tc := range map[string]struct {
		args []string
		code int
		out  string
	}{
		"cius":          {[]string{"-lang", "en", "-cius", xr, valid}, 3, "REJECTION RECOMMENDED"},
		"cius lowered":  {[]string{"-lang", "en", "-cius", xr, "-severity", "BR-DE-23-b=warning", valid}, 0, "VALID"},
		"unknown cius":  {[]string{"-cius", "urn:x", valid}, 2, ""},
		"bad severity":  {[]string{"-severity", "BR-1=loud", valid}, 2, ""},
		"rules":         {[]string{"-lang", "en", "-rules", rules, valid}, 3, "ACME-1"},
		"rules lowered": {[]string{"-lang", "en", "-rules", rules, "-severity", "ACME-1=info", valid}, 0, "VALID"},
		"refused rules": {[]string{"-rules", evil, valid}, 2, ""},
	} {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := invoke(t, "", tc.args...)
			if code != tc.code || !strings.Contains(out, tc.out) {
				t.Errorf("exit %d, want %d; want %q in\n%s%s", code, tc.code, tc.out, out, errOut)
			}
		})
	}
}

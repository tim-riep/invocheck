// Package pdfscenarios lists the test scenarios of invoices in PDF files
// (ZUGFeRD, Factur-X) with the exact findings a check in English must
// give: every profile with the conformance level of the XMP metadata
// matching and not matching, attachments that break the rules,
// damaged, updated, encrypted and very large files. The tests of the
// library and those of the server API run the same scenarios, so that
// both give the same answer.
package pdfscenarios

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
)

// Finding is an expected finding, in the spelling of the JSON report.
type Finding struct {
	Severity, Source, Rule, Message string
}

// Scenario is a PDF and what a check of it in English must report.
type Scenario struct {
	Name string
	PDF  []byte
	// Verdict is that of the JSON report: valid, invalid or unchecked.
	Verdict string
	// CIUS is the name of the CIUS the invoice was checked by, "" for
	// none.
	CIUS string
	// File, AFRelationship and Level are those of the container in the
	// report; Attachments the names of all embedded files.
	File, AFRelationship, Level string
	Attachments                 []string
	// Findings are all findings of the report, in order.
	Findings []Finding
}

// The invoices, relative to the root of the repository: valid ones of the
// profiles, apart from MINIMUM and BASIC WL, which are no invoice.
const (
	xmlMinimum  = "tests/invocheck/BR-INVOCHECK-4/invalid-minimum-cii.xml"
	xmlBasicWL  = "tests/invocheck/BR-INVOCHECK-4/invalid-basicwl-cii.xml"
	xmlBasic    = "tests/cius/zugferd-2.5.2-basic/SCHEMA/valid-basic-cii.xml"
	xmlEN16931  = "tests/cius/zugferd-2.5.2-en16931/SCHEMA/valid-en16931-cii.xml"
	xmlXRechung = "tests/cius/xrechnung-3.0.2-schematron-2.6.0/BR-DE-1/valid-payment-cii.xml"
	xmlUBL      = "tests/cius/xrechnung-3.0.2-schematron-2.6.0/BR-DE-1/valid-payment-ubl.xml"
)

// The specification identifiers (BT-24) of the invoices.
const (
	idMinimum   = "urn:factur-x.eu:1p0:minimum"
	idBasicWL   = "urn:factur-x.eu:1p0:basicwl"
	idBasic     = "urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic"
	idEN16931   = "urn:cen.eu:en16931:2017"
	idExtended  = "urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended"
	idXRechnung = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0"
)

// The CIUS the invoices are checked by.
const (
	ciusBasic     = "ZUGFeRD 2.5.2 BASIC"
	ciusEN16931   = "ZUGFeRD 2.5.2 EN16931"
	ciusXRechnung = "XRechnung 3.0.2 Summer 2026 Bugfix"
)

var (
	// The findings of the XML of the invoices.
	minimum = Finding{"fatal", "rules", "BR-INVOCHECK-4", "The profile MINIMUM of ZUGFeRD / Factur-X (" + idMinimum + ", BT-24) is no e-invoice under § 14 UStG, as the letter of the German Federal Ministry of Finance (BMF) on the e-invoice says: it lacks required content of an invoice. The invoice is not admissible."}
	basicWL = Finding{"fatal", "rules", "BR-INVOCHECK-4", "The profile BASIC WL of ZUGFeRD / Factur-X (" + idBasicWL + ", BT-24) is no e-invoice under § 14 UStG, as the letter of the German Federal Ministry of Finance (BMF) on the e-invoice says: it lacks required content of an invoice, such as the invoice lines. The invoice is not admissible."}
	r008    = Finding{"warning", "cius", "PEPPOL-EN16931-R008", "Document MUST not contain empty elements. (still status warning)"}
)

func pdfWarning(msg string) Finding { return Finding{"warning", "pdf", "", msg} }
func pdfFatal(msg string) Finding   { return Finding{"fatal", "pdf", "", msg} }

func levelMismatch(xmp, profile, id string) Finding {
	return pdfWarning(fmt.Sprintf("The XMP metadata of the PDF file name the profile %s, the XML invoice the profile %s (BT-24 %s).", xmp, profile, id))
}

const names = "factur-x.xml, zugferd-invoice.xml, ZUGFeRD-invoice.xml, xrechnung.xml"

// LargePadding is the size of the image of the very large PDF.
const LargePadding = 40 << 20

// All returns the scenarios; root is the root of the repository.
func All(root string) ([]Scenario, error) {
	read := func(p string) ([]byte, error) { return os.ReadFile(filepath.Join(root, filepath.FromSlash(p))) }
	files := map[string][]byte{}
	for _, p := range []string{xmlMinimum, xmlBasicWL, xmlBasic, xmlEN16931, xmlXRechung, xmlUBL} {
		b, err := read(p)
		if err != nil {
			return nil, err
		}
		files[p] = b
	}
	en := files[xmlEN16931]
	extended := bytes.Replace(en, []byte("<ram:ID>"+idEN16931+"</ram:ID>"), []byte("<ram:ID>"+idExtended+"</ram:ID>"), 1)
	if bytes.Equal(extended, en) {
		return nil, fmt.Errorf("%s: no BT-24 %s", xmlEN16931, idEN16931)
	}

	// A PDF of one factur-x.xml with that level in the XMP.
	single := func(xml []byte, rel, level string) pdfgen.Options {
		return pdfgen.Options{
			Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: xml, AFRelationship: rel}},
			Level:       level, FileName: "factur-x.xml",
		}
	}
	type profile struct {
		name     string
		xml      []byte
		level    string // of the XMP, matching
		other    string // of the XMP, not matching
		id       string
		verdict  string
		cius     string
		findings []Finding
	}
	profiles := []profile{
		{"minimum", files[xmlMinimum], "MINIMUM", "BASIC WL", idMinimum, "invalid", "", []Finding{minimum}},
		{"basic-wl", files[xmlBasicWL], "BASIC WL", "MINIMUM", idBasicWL, "invalid", "", []Finding{basicWL}},
		{"basic", files[xmlBasic], "BASIC", "EN 16931", idBasic, "valid", ciusBasic, []Finding{r008}},
		{"en16931", en, "EN 16931", "BASIC", idEN16931, "valid", ciusEN16931, []Finding{r008}},
		{"extended", extended, "EXTENDED", "EN 16931", idExtended, "valid", "", nil},
		{"xrechnung", files[xmlXRechung], "XRECHNUNG", "EN 16931", idXRechnung, "valid", ciusXRechnung, nil},
	}
	var out []Scenario
	// add adds a scenario whose container has the level of the XMP;
	// unread one whose PDF is refused before the XMP is read, or whose
	// XMP is given, with the level of the scenario.
	add := func(name string, o pdfgen.Options, s Scenario) {
		s.Name, s.PDF, s.Level = name, pdfgen.Build(o), o.Level
		out = append(out, s)
	}
	unread := func(name string, o pdfgen.Options, s Scenario) {
		s.Name, s.PDF = name, pdfgen.Build(o)
		out = append(out, s)
	}
	for _, p := range profiles {
		ok := Scenario{Verdict: p.verdict, CIUS: p.cius, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"}}
		ok.Findings = p.findings
		add("profile-"+p.name, single(p.xml, "Alternative", p.level), ok)
		// The same in the spelling of the ZUGFeRD 2.0 XMP, without spaces
		// and in lower case: still matching.
		add("profile-"+p.name+"-spelling", single(p.xml, "Alternative", lowerNoSpace(p.level)), ok)
		bad := ok
		bad.Findings = append([]Finding{levelMismatch(p.other, p.level, p.id)}, p.findings...)
		add("profile-"+p.name+"-level-mismatch", single(p.xml, "Alternative", p.other), bad)
	}
	// COMFORT of ZUGFeRD 1 is EN 16931.
	add("profile-en16931-comfort", single(en, "Alternative", "COMFORT"), Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{r008},
	})

	// AFRelationship.
	add("afrelationship-missing", single(en, "", "EN 16931"), Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{pdfWarning(`The embedded file "factur-x.xml" has no AFRelationship. ZUGFeRD and Factur-X require Data, Source or Alternative.`), r008},
	})
	add("afrelationship-invalid", single(en, "Supplement", "EN 16931"), Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Supplement", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{pdfWarning(`The embedded file "factur-x.xml" has the AFRelationship Supplement. ZUGFeRD and Factur-X allow Data, Source or Alternative.`), r008},
	})
	for _, rel := range []string{"Data", "Source"} {
		add("afrelationship-"+rel, single(en, rel, "EN 16931"), Scenario{
			Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: rel, Attachments: []string{"factur-x.xml"},
			Findings: []Finding{r008},
		})
	}

	// Two embedded XMLs: factur-x.xml is preferred, whichever comes
	// first; the other is not checked, even when it is broken.
	add("two-xml", pdfgen.Options{
		Attachments: []pdfgen.Attachment{
			{Name: "xrechnung.xml", Data: files[xmlMinimum], AFRelationship: "Alternative"},
			{Name: "factur-x.xml", Data: en, AFRelationship: "Alternative"},
		},
		Level: "EN 16931", FileName: "factur-x.xml",
	}, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"xrechnung.xml", "factur-x.xml"},
		Findings: []Finding{pdfWarning(`The PDF file embeds several invoice XMLs ("factur-x.xml", "xrechnung.xml"); "factur-x.xml" was checked.`), r008},
	})
	add("two-xml-same-name", pdfgen.Options{
		Attachments: []pdfgen.Attachment{
			{Name: "factur-x.xml", Data: files[xmlMinimum], AFRelationship: "Alternative"},
			{Name: "factur-x.xml", Data: en, AFRelationship: "Alternative"},
		},
		Level: "MINIMUM", FileName: "factur-x.xml",
	}, Scenario{
		Verdict: "invalid", File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml", "factur-x.xml"},
		Findings: []Finding{pdfWarning(`The PDF file embeds several invoice XMLs ("factur-x.xml", "factur-x.xml"); "factur-x.xml" was checked.`), minimum},
	})
	add("two-xml-other-names", pdfgen.Options{
		Attachments: []pdfgen.Attachment{
			{Name: "invoice.xml", Data: en, AFRelationship: "Alternative"},
			{Name: "order.xml", Data: en, AFRelationship: "Supplement"},
		},
		Level: "EN 16931", FileName: "invoice.xml",
	}, Scenario{
		Verdict: "unchecked", Attachments: []string{"invoice.xml", "order.xml"},
		Findings: []Finding{pdfFatal(`The PDF file embeds no invoice XML (` + names + `). Embedded files: "invoice.xml", "order.xml". A PDF without XML is no e-invoice.`)},
	})

	// No XML.
	add("no-attachment", pdfgen.Options{Level: "EN 16931", FileName: "factur-x.xml"}, Scenario{
		Verdict:  "unchecked",
		Findings: []Finding{pdfFatal(`The PDF file embeds no invoice XML (` + names + `). Embedded files: none. A PDF without XML is no e-invoice.`)},
	})
	add("no-xml", pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "logo.png", Data: []byte("\x89PNG"), AFRelationship: "Supplement"}}}, Scenario{
		Verdict: "unchecked", Attachments: []string{"logo.png"},
		Findings: []Finding{pdfFatal(`The PDF file embeds no invoice XML (` + names + `). Embedded files: "logo.png". A PDF without XML is no e-invoice.`)},
	})

	// A broken cross-reference is rebuilt by a scan of the file.
	for _, compact := range []bool{false, true} {
		o := single(en, "Alternative", "EN 16931")
		o.BadXref, o.Compact = true, compact
		add("broken-xref"+suffix(compact), o, Scenario{
			Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
			Findings: []Finding{r008},
		})
	}

	// Incremental updates: the newest version of the XML is checked.
	for _, compact := range []bool{false, true} {
		o := single(files[xmlMinimum], "Alternative", "EN 16931")
		o.Replace, o.Compact = [][]byte{en}, compact
		add("update-replaces-xml"+suffix(compact), o, Scenario{
			Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
			Findings: []Finding{r008},
		})
		o = single(en, "Alternative", "EN 16931")
		o.Replace, o.Compact = [][]byte{files[xmlMinimum]}, compact
		add("update-replaces-xml-with-minimum"+suffix(compact), o, Scenario{
			Verdict: "invalid", File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
			Findings: []Finding{levelMismatch("EN 16931", "MINIMUM", idMinimum), minimum},
		})
	}
	// The same with a /Prev that points nowhere: the scan that rebuilds
	// the cross-reference finds the newest version too.
	o := single(files[xmlMinimum], "Alternative", "EN 16931")
	o.Replace, o.BadXref = [][]byte{en}, true
	add("update-replaces-xml-broken-xref", o, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{r008},
	})
	// An update that adds the attachments to the catalog, and one more
	// that replaces the XML.
	o = single(files[xmlBasic], "Alternative", "EN 16931")
	o.Update, o.Replace = true, [][]byte{en}
	add("update-adds-then-replaces", o, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{r008},
	})

	// The names of the other standards, and the XMP that goes with them.
	for _, name := range []string{"zugferd-invoice.xml", "ZUGFeRD-invoice.xml"} {
		add("name-"+name, pdfgen.Options{
			Attachments: []pdfgen.Attachment{{Name: name, Data: en, AFRelationship: "Alternative"}},
			Level:       "EN 16931", FileName: name,
		}, Scenario{
			Verdict: "valid", CIUS: ciusEN16931, File: name, AFRelationship: "Alternative", Attachments: []string{name},
			Findings: []Finding{r008},
		})
	}
	// An XRechnung in UBL embedded as xrechnung.xml: the level of the XMP
	// is compared with CII only.
	add("xrechnung-ubl", pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "xrechnung.xml", Data: files[xmlUBL], AFRelationship: "Alternative"}},
		Level:       "EN 16931", FileName: "xrechnung.xml",
	}, Scenario{
		Verdict: "valid", CIUS: ciusXRechnung, File: "xrechnung.xml", AFRelationship: "Alternative", Attachments: []string{"xrechnung.xml"},
	})
	// A single XML of another name is checked.
	add("other-name", pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "invoice.xml", Data: en, AFRelationship: "Alternative"}, {Name: "logo.png", Data: []byte("\x89PNG"), AFRelationship: "Supplement"}},
		Level:       "EN 16931", FileName: "invoice.xml",
	}, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "invoice.xml", AFRelationship: "Alternative", Attachments: []string{"invoice.xml", "logo.png"},
		Findings: []Finding{pdfWarning(`The embedded XML file "invoice.xml" has none of the names of the standards (` + names + `); it was checked as the invoice.`), r008},
	})
	// The file is not in AF of the catalog.
	add("not-in-af", pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: en, AFRelationship: "Alternative", NotInAF: true}},
		Level:       "EN 16931", FileName: "factur-x.xml",
	}, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{pdfWarning(`The embedded file "factur-x.xml" is not listed in the associated files (AF) of the document, as PDF/A-3 requires.`), r008},
	})
	// XMP metadata.
	add("xmp-missing", pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: en, AFRelationship: "Alternative"}},
	}, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{pdfWarning("The XMP metadata of the PDF file hold no data of ZUGFeRD / Factur-X (ConformanceLevel, DocumentFileName)."), r008},
	})
	unread("xmp-pdfa-2", pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: en, AFRelationship: "Alternative"}},
		XMP:         bytes.Replace(pdfgen.XMP("EN 16931", "factur-x.xml"), []byte("<pdfaid:part>3<"), []byte("<pdfaid:part>2<"), 1),
	}, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"}, Level: "EN 16931",
		Findings: []Finding{pdfWarning("The XMP metadata do not declare the PDF file as PDF/A-3 (pdfaid:part 2). ZUGFeRD and Factur-X require PDF/A-3, which alone allows attachments of any kind."), r008},
	})
	add("xmp-filename-mismatch", pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: en, AFRelationship: "Alternative"}},
		Level:       "EN 16931", FileName: "zugferd-invoice.xml",
	}, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{pdfWarning(`The XMP metadata name the file "zugferd-invoice.xml", the embedded file is "factur-x.xml".`), r008},
	})
	// An embedded stream that does not inflate.
	add("xml-stream-broken", pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: en, AFRelationship: "Alternative", RawStream: []byte("garbage")}},
		Level:       "EN 16931", FileName: "factur-x.xml",
	}, Scenario{
		Verdict: "unchecked", File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{pdfFatal(`The embedded file "factur-x.xml" could not be read: FlateDecode: zlib: invalid header`)},
	})

	// Encryption is refused.
	for _, compact := range []bool{false, true} {
		o := single(en, "Alternative", "EN 16931")
		o.Encrypt, o.Compact = true, compact
		unread("encrypted"+suffix(compact), o, Scenario{
			Verdict:  "unchecked",
			Findings: []Finding{pdfFatal("The PDF file is encrypted. PDF/A allows no encryption; the embedded invoice is not read.")},
		})
	}

	// A very large PDF: an image of 40 MiB and 2,000 pages.
	o = single(en, "Alternative", "EN 16931")
	o.Padding, o.Pages = LargePadding, 2000
	add("very-large", o, Scenario{
		Verdict: "valid", CIUS: ciusEN16931, File: "factur-x.xml", AFRelationship: "Alternative", Attachments: []string{"factur-x.xml"},
		Findings: []Finding{r008},
	})
	// A small PDF whose XML inflates to more than the 64 MiB a check
	// reads.
	unread("xml-bomb", pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: bytes.Repeat([]byte(" "), 65<<20), AFRelationship: "Alternative"}},
		Level:       "EN 16931", FileName: "factur-x.xml",
	}, Scenario{
		Verdict:  "unchecked",
		Findings: []Finding{pdfFatal("The PDF file exceeds a limit of the check (a stream that inflates to more than 67108864 bytes); it is not checked.")},
	})
	return out, nil
}

func suffix(compact bool) string {
	if compact {
		return "-compact"
	}
	return ""
}

func lowerNoSpace(s string) string {
	return string(bytes.ToLower(bytes.ReplaceAll([]byte(s), []byte(" "), nil)))
}

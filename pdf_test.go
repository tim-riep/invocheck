package invocheck

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
)

// The invoice of the PDF tests: a valid CII of the profile EN 16931.
const pdfInvoice = "tests/cius/zugferd-2.5.2-en16931/SCHEMA/valid-en16931-cii.xml"

func pdfXML(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(pdfInvoice)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// pdfFindings returns the findings of the PDF container.
func pdfFindings(r *Report) []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Source == SourcePDF {
			out = append(out, f)
		}
	}
	return out
}

func TestPDFValid(t *testing.T) {
	c := shared(t)
	x := pdfXML(t)
	plain := check(t, c, x)
	for _, compact := range []bool{false, true} {
		pdf := pdfgen.Build(pdfgen.Options{
			Compact:     compact,
			Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: x, AFRelationship: "Alternative"}},
			Level:       "EN 16931", FileName: "factur-x.xml",
		})
		r := check(t, c, pdf)
		if r.Verdict != plain.Verdict || r.Format != CII || len(r.Findings) != len(plain.Findings) {
			t.Errorf("compact %v: verdict %v (XML %v), %d findings (XML %d): %+v", compact, r.Verdict, plain.Verdict, len(r.Findings), len(plain.Findings), r.Findings)
		}
		want := Container{Kind: "pdf", PDFVersion: "1.7", File: "factur-x.xml", AFRelationship: "Alternative", ConformanceLevel: "EN 16931", Attachments: []string{"factur-x.xml"}}
		if r.Container == nil || r.Container.File != want.File || r.Container.AFRelationship != want.AFRelationship || r.Container.ConformanceLevel != want.ConformanceLevel || r.Container.PDFVersion != want.PDFVersion {
			t.Errorf("container %+v", r.Container)
		}
		if !strings.Contains(string(r.HTML), "embedded as factur-x.xml") && !strings.Contains(string(r.HTML), "eingebettet als factur-x.xml") {
			t.Error("the HTML does not say the XML came from a PDF")
		}
		j, _ := json.Marshal(r)
		if !bytes.Contains(j, []byte(`"container":{"kind":"pdf"`)) {
			t.Errorf("JSON %s", j[:200])
		}
	}
	if plain.Container != nil {
		t.Errorf("container of an XML: %+v", plain.Container)
	}
}

func TestPDFContainerFindings(t *testing.T) {
	c := shared(t)
	x := pdfXML(t)
	att := func(name, rel string) pdfgen.Attachment {
		return pdfgen.Attachment{Name: name, Data: x, AFRelationship: rel}
	}
	for _, tc := range []struct {
		name  string
		o     pdfgen.Options
		fatal bool
		want  []string // parts of the messages of the PDF findings, in order
		file  string   // the file checked
	}{
		{"level-mismatch", pdfgen.Options{Attachments: []pdfgen.Attachment{att("factur-x.xml", "Data")}, Level: "BASIC", FileName: "factur-x.xml"},
			false, []string{"profile BASIC, the XML invoice the profile EN 16931"}, "factur-x.xml"},
		{"level-spelling", pdfgen.Options{Attachments: []pdfgen.Attachment{att("zugferd-invoice.xml", "Data")}, Level: "EN16931", FileName: "zugferd-invoice.xml"},
			false, nil, "zugferd-invoice.xml"},
		{"pdfa-2", pdfgen.Options{Attachments: []pdfgen.Attachment{att("factur-x.xml", "Data")}, XMP: bytes.Replace(pdfgen.XMP("EN 16931", "factur-x.xml"), []byte("<pdfaid:part>3<"), []byte("<pdfaid:part>2<"), 1)},
			false, []string{"do not declare the PDF file as PDF/A-3 (pdfaid:part 2)"}, "factur-x.xml"},
		{"xmp-without-fx", pdfgen.Options{Attachments: []pdfgen.Attachment{att("factur-x.xml", "Data")}, XMP: []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/" pdfaid:part="3"/></rdf:RDF></x:xmpmeta>`)},
			false, []string{"XMP metadata of the PDF file hold no data"}, "factur-x.xml"},
		{"no-xmp", pdfgen.Options{Attachments: []pdfgen.Attachment{att("factur-x.xml", "Data")}},
			false, []string{"XMP metadata of the PDF file hold no data"}, "factur-x.xml"},
		{"xmp-filename", pdfgen.Options{Attachments: []pdfgen.Attachment{att("factur-x.xml", "Data")}, Level: "EN 16931", FileName: "zugferd-invoice.xml"},
			false, []string{`name the file "zugferd-invoice.xml"`}, "factur-x.xml"},
		{"no-afrelationship", pdfgen.Options{Attachments: []pdfgen.Attachment{att("factur-x.xml", "")}, Level: "EN 16931", FileName: "factur-x.xml"},
			false, []string{"has no AFRelationship"}, "factur-x.xml"},
		{"bad-afrelationship", pdfgen.Options{Attachments: []pdfgen.Attachment{att("factur-x.xml", "Supplement")}, Level: "EN 16931", FileName: "factur-x.xml"},
			false, []string{"AFRelationship Supplement"}, "factur-x.xml"},
		{"not-in-af", pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: x, AFRelationship: "Data", NotInAF: true}}, Level: "EN 16931", FileName: "factur-x.xml"},
			false, []string{"not listed in the associated files"}, "factur-x.xml"},
		{"several", pdfgen.Options{Attachments: []pdfgen.Attachment{att("xrechnung.xml", "Data"), att("factur-x.xml", "Data")}, Level: "EN 16931", FileName: "factur-x.xml"},
			false, []string{`several invoice XMLs ("factur-x.xml", "xrechnung.xml"); "factur-x.xml" was checked`}, "factur-x.xml"},
		{"other-name", pdfgen.Options{Attachments: []pdfgen.Attachment{att("invoice.xml", "Data"), {Name: "logo.png", Data: []byte("png")}}, Level: "EN 16931", FileName: "invoice.xml"},
			false, []string{`"invoice.xml" has none of the names`}, "invoice.xml"},
		{"no-xml", pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "logo.png", Data: []byte("png")}}},
			true, []string{`embeds no invoice XML (factur-x.xml, zugferd-invoice.xml, ZUGFeRD-invoice.xml, xrechnung.xml). Embedded files: "logo.png"`}, ""},
		{"nothing-embedded", pdfgen.Options{},
			true, []string{"Embedded files: none."}, ""},
		{"two-other-xml", pdfgen.Options{Attachments: []pdfgen.Attachment{att("a.xml", "Data"), att("b.xml", "Data")}},
			true, []string{"embeds no invoice XML"}, ""},
		{"broken-stream", pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: x, RawStream: []byte("garbage")}}},
			true, []string{`The embedded file "factur-x.xml" could not be read`}, "factur-x.xml"},
		{"encrypted", pdfgen.Options{Encrypt: true, Attachments: []pdfgen.Attachment{att("factur-x.xml", "Data")}},
			true, []string{"The PDF file is encrypted"}, ""},
		{"rebuilt", pdfgen.Options{BadXref: true, Update: true, Attachments: []pdfgen.Attachment{att("factur-x.xml", "Data")}, Level: "EN 16931", FileName: "factur-x.xml"},
			false, nil, "factur-x.xml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := c.CheckLanguage(context.Background(), pdfgen.Build(tc.o), "en")
			if err != nil {
				t.Fatal(err)
			}
			fs := pdfFindings(r)
			if len(fs) != len(tc.want) {
				t.Fatalf("PDF findings %+v, want %q", fs, tc.want)
			}
			for i, w := range tc.want {
				if !strings.Contains(fs[i].Message, w) {
					t.Errorf("finding %q, want %q", fs[i].Message, w)
				}
				if (fs[i].Severity == Fatal) != tc.fatal {
					t.Errorf("severity %v", fs[i].Severity)
				}
			}
			if tc.fatal && r.Verdict != VerdictUnchecked {
				t.Errorf("verdict %v", r.Verdict)
			}
			if !tc.fatal && r.Verdict != VerdictValid {
				t.Errorf("verdict %v: %+v", r.Verdict, r.Findings)
			}
			if r.Container == nil || r.Container.File != tc.file {
				t.Errorf("container %+v", r.Container)
			}
		})
	}
}

// A PDF that is no more than its header is read as a PDF, not as XML,
// and cannot be read. (TestBrokenInput had it as malformed XML before
// PDFs were read.)
func TestPDFHeaderOnly(t *testing.T) {
	r, err := shared(t).CheckLanguage(context.Background(), []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n"), "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 1 || r.Findings[0].Source != SourcePDF || r.Findings[0].Severity != Fatal ||
		!strings.Contains(r.Findings[0].Message, "The PDF file could not be read") || r.Verdict != VerdictUnchecked || r.Container == nil {
		t.Errorf("%+v", r)
	}
}

func TestPDFLevelLine(t *testing.T) {
	c := shared(t)
	r := check(t, c, pdfgen.Build(pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: pdfXML(t), AFRelationship: "Data"}}, Level: "XRECHNUNG", FileName: "factur-x.xml"}))
	fs := pdfFindings(r)
	if len(fs) != 1 || fs[0].Line == 0 || !strings.Contains(fs[0].Location, "GuidelineSpecifiedDocumentContextParameter") {
		t.Errorf("%+v", fs)
	}
}

func TestPDFLimits(t *testing.T) {
	c, err := New(Options{SkipHTML: true, MaxInputSize: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	bomb := pdfgen.Build(pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: bytes.Repeat([]byte(" "), 4<<20)}}})
	r, err := c.CheckLanguage(context.Background(), bomb, "en")
	if err != nil {
		t.Fatal(err)
	}
	fs := pdfFindings(r)
	if len(fs) != 1 || fs[0].Severity != Fatal || !strings.Contains(fs[0].Message, "exceeds a limit") {
		t.Errorf("%+v", r.Findings)
	}
}

func TestProfileOf(t *testing.T) {
	for id, want := range map[string]string{
		"urn:cen.eu:en16931:2017":                                               "EN 16931",
		"urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic":           "BASIC",
		"urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended":       "EXTENDED",
		"urn:factur-x.eu:1p0:minimum":                                           "MINIMUM",
		"urn:factur-x.eu:1p0:basicwl":                                           "BASIC WL",
		"urn:zugferd.de:2p0:basicwl":                                            "BASIC WL",
		"urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0": "XRECHNUNG",
		"urn:something:else":                                                    "",
	} {
		if got := profileOf(id); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	if !sameLevel("EN16931", "en 16931") || !sameLevel("COMFORT", "EN 16931") || sameLevel("BASIC", "BASIC WL") {
		t.Error("sameLevel")
	}
}

func TestReadXMPAttributes(t *testing.T) {
	x := readXMP([]byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:zf="urn:zugferd:pdfa:CrossIndustryDocument:invoice:2p0#" zf:ConformanceLevel="BASIC" zf:DocumentFileName="zugferd-invoice.xml"/></rdf:RDF></x:xmpmeta>`))
	if !x.found || x.level != "BASIC" || x.fileName != "zugferd-invoice.xml" {
		t.Errorf("%+v", x)
	}
}

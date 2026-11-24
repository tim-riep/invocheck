package invocheck

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strings"

	"github.com/tim-riep/invocheck/internal/pdfattach"
)

// Container describes the PDF an invoice was embedded in (ZUGFeRD,
// Factur-X, XRechnung in a PDF/A-3). Report.Container is nil for an XML
// input.
type Container struct {
	// Kind is "pdf".
	Kind string `json:"kind"`
	// PDFVersion is the version of the header, for example "1.7".
	PDFVersion string `json:"pdfVersion,omitempty"`
	// File is the name of the embedded XML that was checked, empty if
	// none was.
	File string `json:"file,omitempty"`
	// AFRelationship is that of File: Data, Source, Alternative, ...
	AFRelationship string `json:"afRelationship,omitempty"`
	// ConformanceLevel is the fx:ConformanceLevel of the XMP metadata,
	// for example "EN 16931".
	ConformanceLevel string `json:"conformanceLevel,omitempty"`
	// Attachments are the names of all embedded files.
	Attachments []string `json:"attachments,omitempty"`
}

// invoiceNames are the names of the invoice XML in a PDF, in the order of
// preference when there are several: Factur-X and ZUGFeRD 2.1 and later,
// ZUGFeRD 2.0, ZUGFeRD 1, XRechnung in ZUGFeRD.
var invoiceNames = []string{"factur-x.xml", "zugferd-invoice.xml", "ZUGFeRD-invoice.xml", "xrechnung.xml"}

// IsPDF reports whether data is a PDF: %PDF- in its first KiB, after
// bytes that are no XML. Check reads such an input as a PDF with an
// embedded invoice XML (ZUGFeRD, Factur-X).
func IsPDF(data []byte) bool {
	i := pdfattach.Header(data)
	return i == 0 || (i > 0 && bytes.IndexByte(data[:i], '<') < 0)
}

// pdfLimits are the limits of reading a PDF, derived from those of the
// check.
func (c *Checker) pdfLimits() pdfattach.Limits {
	l := pdfattach.Limits{}
	if max := c.opts.MaxInputSize; max > 0 {
		l.MaxStream = max
		l.MaxTotal = 4 * max
	}
	return l
}

// fromPDF reads the invoice XML of a PDF. It returns the XML, or nil with
// a fatal finding if there is none to check, and the findings about the
// container.
func (c *Checker) fromPDF(data []byte, lang string) ([]byte, *Container, []Finding) {
	cont := &Container{Kind: "pdf"}
	fatal := func(key string, args ...any) ([]byte, *Container, []Finding) {
		return nil, cont, []Finding{{Severity: Fatal, Source: SourcePDF, Message: msg(lang, key, args...)}}
	}
	doc, err := pdfattach.Read(data, c.pdfLimits())
	var le *pdfattach.LimitError
	switch {
	case errors.Is(err, pdfattach.ErrEncrypted):
		return fatal("pdf-encrypted")
	case errors.As(err, &le):
		return fatal("pdf-limit", le.What)
	case err != nil:
		return fatal("pdf-unreadable", err.Error())
	}
	cont.PDFVersion = doc.Version
	var all []string
	for _, f := range doc.Files {
		all = append(all, f.Name)
	}
	cont.Attachments = all
	xmp := readXMP(doc.XMP)
	cont.ConformanceLevel = xmp.level

	// The candidates: files of the names of the standards, else a single
	// XML file of another name.
	var cands []int
	for _, want := range invoiceNames {
		for i, f := range doc.Files {
			if f.Name == want {
				cands = append(cands, i)
			}
		}
	}
	var fs []Finding
	warn := func(key string, args ...any) {
		fs = append(fs, Finding{Severity: Warning, Source: SourcePDF, Message: msg(lang, key, args...)})
	}
	if len(cands) == 0 {
		var xmls []int
		for i, f := range doc.Files {
			if strings.EqualFold(path.Ext(f.Name), ".xml") {
				xmls = append(xmls, i)
			}
		}
		if len(xmls) != 1 {
			list := strings.Join(quoted(all), ", ")
			if list == "" {
				list = msg(lang, "pdf-none")
			}
			return fatal("pdf-noxml", strings.Join(invoiceNames, ", "), list)
		}
		cands = xmls
		warn("pdf-othername", doc.Files[xmls[0]].Name, strings.Join(invoiceNames, ", "))
	}
	if len(cands) > 1 {
		var names []string
		for _, i := range cands {
			names = append(names, doc.Files[i].Name)
		}
		warn("pdf-several", strings.Join(quoted(names), ", "), doc.Files[cands[0]].Name)
	}
	f := doc.Files[cands[0]]
	cont.File, cont.AFRelationship = f.Name, f.AFRelationship
	if f.Err != nil {
		return fatal("pdf-xml-bad", f.Name, f.Err.Error())
	}
	if !f.InAF {
		warn("pdf-notinaf", f.Name)
	}
	switch f.AFRelationship {
	case "Data", "Source", "Alternative":
	case "":
		warn("pdf-afrel-missing", f.Name)
	default:
		warn("pdf-afrel-invalid", f.Name, f.AFRelationship)
	}
	if xmp.xmp && xmp.part != "3" {
		part := xmp.part
		if part == "" {
			part = "-"
		}
		warn("pdf-pdfa", part)
	}
	switch {
	case !xmp.found:
		warn("pdf-noxmp")
	case xmp.fileName != "" && xmp.fileName != f.Name:
		warn("pdf-xmp-filename", xmp.fileName, f.Name)
	}
	return f.Data, cont, fs
}

func quoted(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = `"` + s + `"`
	}
	return out
}

// xmpFacts are the facts of the XMP extension schema of Factur-X and
// ZUGFeRD.
type xmpFacts struct {
	found           bool // the schema is there
	level, fileName string
	xmp             bool   // there is XMP metadata at all
	part            string // pdfaid:part, the part of PDF/A
}

const nsPDFAID = "http://www.aiim.org/pdfa/ns/id/"

// readXMP reads fx:ConformanceLevel and fx:DocumentFileName, as elements
// or as attributes of rdf:Description, in any of the namespaces of
// Factur-X, ZUGFeRD 1 and 2 and XRechnung: the local names are the same.
func readXMP(b []byte) xmpFacts {
	var x xmpFacts
	if len(b) == 0 {
		return x
	}
	x.xmp = true
	isFX := func(space string) bool {
		return strings.Contains(space, "CrossIndustryDocument") || strings.Contains(space, "factur-x") || strings.Contains(space, "zugferd") || strings.Contains(space, "xrechnung")
	}
	set := func(local, v string) {
		v = strings.TrimSpace(v)
		switch local {
		case "ConformanceLevel":
			x.level, x.found = v, true
		case "DocumentFileName":
			x.fileName, x.found = v, true
		case "DocumentType", "Version":
			x.found = true
		}
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	dec.CharsetReader = charsetReader
	var cur string
	var buf strings.Builder
	for n := 0; n < 100000; n++ {
		tok, err := dec.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			for _, a := range t.Attr {
				if isFX(a.Name.Space) {
					set(a.Name.Local, a.Value)
				}
				if a.Name.Space == nsPDFAID && a.Name.Local == "part" {
					x.part = strings.TrimSpace(a.Value)
				}
			}
			cur = ""
			if t.Name.Space == nsPDFAID && t.Name.Local == "part" {
				cur = "pdfa:part"
				buf.Reset()
			}
			if isFX(t.Name.Space) {
				cur = t.Name.Local
				buf.Reset()
			}
		case xml.CharData:
			if cur != "" && buf.Len() < 1000 {
				buf.Write(t)
			}
		case xml.EndElement:
			switch {
			case cur == "pdfa:part" && t.Name.Local == "part":
				x.part = strings.TrimSpace(buf.String())
			case cur != "" && t.Name.Local == cur:
				set(cur, buf.String())
			}
			cur = ""
		}
	}
	return x
}

// profileOf returns the conformance level that the specification
// identifier (BT-24) of a CII names, in the spelling of the XMP metadata,
// or "" if it names none.
func profileOf(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	switch {
	case id == "":
		return ""
	case strings.Contains(id, "xrechnung"):
		return "XRECHNUNG"
	case strings.HasSuffix(id, ":minimum"):
		return "MINIMUM"
	case strings.HasSuffix(id, ":basicwl"):
		return "BASIC WL"
	case strings.HasSuffix(id, ":basic"):
		return "BASIC"
	case strings.HasSuffix(id, ":extended"):
		return "EXTENDED"
	case id == "urn:cen.eu:en16931:2017":
		return "EN 16931"
	}
	return ""
}

// sameLevel compares conformance levels without spaces and case; the
// level COMFORT of ZUGFeRD 1 is EN 16931.
func sameLevel(a, b string) bool {
	norm := func(s string) string {
		s = strings.ToUpper(strings.ReplaceAll(s, " ", ""))
		if s == "COMFORT" {
			s = "EN16931"
		}
		return s
	}
	return norm(a) == norm(b)
}

// guideline returns the specification identifier (BT-24) of a CII: the ID
// of GuidelineSpecifiedDocumentContextParameter.
func guideline(data []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = charsetReader
	in, id := false, false
	var buf strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Local == "GuidelineSpecifiedDocumentContextParameter":
				in = true
			case in && t.Name.Local == "ID":
				id = true
			}
		case xml.CharData:
			if id {
				buf.Write(t)
			}
		case xml.EndElement:
			if id {
				return strings.TrimSpace(buf.String())
			}
			if t.Name.Local == "GuidelineSpecifiedDocumentContextParameter" {
				in = false
			}
		}
	}
}

// levelFinding compares the conformance level of the XMP metadata with the
// profile the XML names; it returns a warning when they disagree.
func levelFinding(cont *Container, data []byte, format Format, lang string) []Finding {
	if cont == nil || cont.ConformanceLevel == "" || format != CII {
		return nil
	}
	id := guideline(data)
	p := profileOf(id)
	if p == "" || sameLevel(p, cont.ConformanceLevel) {
		return nil
	}
	return []Finding{{
		Severity: Warning, Source: SourcePDF,
		Message:  msg(lang, "pdf-level", cont.ConformanceLevel, p, id),
		Location: "/rsm:CrossIndustryInvoice[1]/rsm:ExchangedDocumentContext[1]/ram:GuidelineSpecifiedDocumentContextParameter[1]/ram:ID[1]",
	}}
}

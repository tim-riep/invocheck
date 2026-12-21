package invocheck

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"testing"

	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
)

var (
	pdfLength    = regexp.MustCompile(`/Length \d+`)
	pdfXrefTable = regexp.MustCompile(`(?s)\nxref\n.*?trailer`)
	pdfStartxref = regexp.MustCompile(`startxref\n\d+`)
)

// normalizePDF makes a PDF of pdfgen comparable across Go releases, whose
// compress/flate may write other bytes for the same data: every stream is
// replaced by its inflated data, and what follows from the deflated sizes
// (the lengths of the streams, the cross-reference with its offsets) is
// masked. Two PDFs with equal normal forms hold the same objects with the
// same decoded contents.
func normalizePDF(pdf []byte) []byte {
	var out bytes.Buffer
	rest := pdf
	for {
		i := bytes.Index(rest, []byte("\nstream\n"))
		if i < 0 {
			out.Write(rest)
			break
		}
		head := rest[:i+len("\nstream\n")]
		body := rest[len(head):]
		j := bytes.Index(body, []byte("\nendstream"))
		if j < 0 {
			out.Write(rest)
			break
		}
		data := body[:j]
		dict := head
		if k := bytes.LastIndex(dict, []byte(" obj\n")); k >= 0 {
			dict = dict[k:]
		}
		out.Write(head)
		switch {
		case bytes.Contains(dict, []byte("/Type /XRef")):
			out.WriteString("<cross-reference>")
		case bytes.Contains(dict, []byte("/FlateDecode")):
			if inflated, err := inflateAll(data); err == nil {
				out.WriteString("<inflated>")
				out.Write(inflated)
			} else {
				out.Write(data)
			}
		default:
			out.Write(data)
		}
		rest = body[j:]
	}
	b := pdfLength.ReplaceAll(out.Bytes(), []byte("/Length _"))
	b = pdfXrefTable.ReplaceAll(b, []byte("\nxref\n<cross-reference>\ntrailer"))
	return pdfStartxref.ReplaceAll(b, []byte("startxref\n_"))
}

func inflateAll(data []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

// samePDF tells whether two PDFs of pdfgen are equal but for the bytes of
// their deflated streams.
func samePDF(a, b []byte) bool {
	return bytes.Equal(a, b) || bytes.Equal(normalizePDF(a), normalizePDF(b))
}

func TestNormalizePDF(t *testing.T) {
	var x bytes.Buffer
	x.WriteString(`<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100">`)
	for i := 0; i < 400; i++ {
		x.WriteString("<ram:Note>a note of a line, " + string(rune('a'+i%26)) + "</ram:Note>\n")
	}
	x.WriteString("</rsm:CrossIndustryInvoice>")
	doc := x.Bytes()
	for _, compact := range []bool{false, true} {
		o := pdfgen.Options{
			Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: doc, AFRelationship: "Alternative"}},
			Level:       "EN 16931", FileName: "factur-x.xml", Compact: compact,
		}
		a := pdfgen.Build(o)
		if !samePDF(a, a) {
			t.Fatalf("compact=%v: a PDF differs from itself", compact)
		}
		// The same data deflated at another level: other bytes, other
		// lengths and offsets, the same PDF.
		other := pdfgen.Build(o)
		other = bytes.Replace(other, deflateAt(doc, zlib.DefaultCompression), deflateAt(doc, zlib.BestSpeed), 1)
		if bytes.Equal(a, other) {
			t.Fatalf("compact=%v: the replacement did not change the PDF", compact)
		}
		if !samePDF(a, other) {
			t.Errorf("compact=%v: a PDF with its stream deflated otherwise is not the same", compact)
		}
		// Another invoice is another PDF.
		o.Attachments[0].Data = append(append([]byte{}, doc...), ' ')
		if samePDF(a, pdfgen.Build(o)) {
			t.Errorf("compact=%v: PDFs of different invoices are the same", compact)
		}
	}
}

func deflateAt(b []byte, level int) []byte {
	var buf bytes.Buffer
	w, _ := zlib.NewWriterLevel(&buf, level)
	w.Write(b)
	w.Close()
	return buf.Bytes()
}

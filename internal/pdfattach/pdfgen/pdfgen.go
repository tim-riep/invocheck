// Package pdfgen writes small PDF/A-3 like files with embedded files, the
// test input of invocheck for ZUGFeRD and Factur-X. It writes what the
// reader needs, in the variants the tests need: classic cross-reference
// tables or cross-reference streams with object streams, incremental
// updates, and deliberate damage. The files are not meant to pass a PDF/A
// validator.
package pdfgen

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"unicode/utf16"
)

// Attachment is an embedded file.
type Attachment struct {
	Name string
	Data []byte
	// AFRelationship is written as given; "" leaves it out.
	AFRelationship string
	// NotInAF leaves the file specification out of the array AF of the
	// catalog, NotInNames out of the name tree EmbeddedFiles.
	NotInAF, NotInNames bool
	// Plain stores the data without FlateDecode.
	Plain bool
	// RawStream replaces the encoded stream data; its dictionary still
	// says FlateDecode unless Plain is set.
	RawStream []byte
}

// Options describe a file.
type Options struct {
	Attachments []Attachment
	// Level is the fx:ConformanceLevel of the XMP metadata; with
	// FileName the fx:DocumentFileName. No XMP is written if both are
	// empty and XMP is nil.
	Level, FileName string
	// XMP replaces the metadata stream.
	XMP []byte
	// Compact writes the dictionaries into an object stream and the
	// cross-reference as a stream with a PNG predictor.
	Compact bool
	// Update appends an incremental update that replaces the catalog.
	Update bool
	// BadXref writes a startxref that points nowhere.
	BadXref bool
	// Encrypt adds an /Encrypt entry to the trailer.
	Encrypt bool
	// NamesKids puts the name tree into a kid node.
	NamesKids bool
	// Replace appends an incremental update that writes new versions of
	// the embedded file streams, under the numbers of the old ones:
	// Replace[i] is the new data of attachment i, nil keeps it. It goes
	// after the update of Update.
	Replace [][]byte
	// Pages is the number of pages, 1 if 0.
	Pages int
	// Padding adds an image of that many bytes of uncompressible data to
	// the first page, to make a large file.
	Padding int
}

// XMP returns metadata of Factur-X with the given conformance level and
// file name.
func XMP(level, fileName string) []byte {
	return []byte(`<?xpacket begin="` + "\ufeff" + `" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about="" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/">
   <pdfaid:part>3</pdfaid:part>
   <pdfaid:conformance>B</pdfaid:conformance>
  </rdf:Description>
  <rdf:Description rdf:about="" xmlns:fx="urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#">
   <fx:DocumentType>INVOICE</fx:DocumentType>
   <fx:DocumentFileName>` + fileName + `</fx:DocumentFileName>
   <fx:Version>1.0</fx:Version>
   <fx:ConformanceLevel>` + level + `</fx:ConformanceLevel>
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`)
}

type object struct {
	body   string // a dictionary or other value
	stream []byte // stream data, nil for none
}

// Text writes a PDF text string: literal for ASCII, UTF-16 otherwise.
func Text(s string) string {
	ascii := true
	for _, r := range s {
		if r > 126 || r < 32 {
			ascii = false
		}
	}
	if ascii {
		r := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`)
		return "(" + r.Replace(s) + ")"
	}
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", u)
	}
	b.WriteString(">")
	return b.String()
}

func deflate(b []byte) []byte {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	w.Write(b)
	w.Close()
	return buf.Bytes()
}

// Build writes the file.
func Build(o Options) []byte {
	objs := []object{{}} // objects by number; 0 is unused
	add := func(ob object) int {
		objs = append(objs, ob)
		return len(objs) - 1
	}
	catalog := add(object{})
	pages := add(object{})
	content := []byte("BT /F1 12 Tf 72 720 Td (Invoice) Tj ET")
	contents := add(object{body: fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>", len(deflate(content))), stream: deflate(content)})
	res := ""
	if o.Padding > 0 {
		// A gray image of pseudo-random bytes, which no filter makes
		// smaller.
		data := make([]byte, o.Padding)
		x := uint32(2463534242)
		for i := range data {
			x ^= x << 13
			x ^= x >> 17
			x ^= x << 5
			data[i] = byte(x)
		}
		im := add(object{body: fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length %d >>", o.Padding, len(data)), stream: data})
		res = fmt.Sprintf(" /Resources << /XObject << /Im0 %d 0 R >> >>", im)
	}
	n := max(o.Pages, 1)
	kids := make([]string, n)
	for i := range kids {
		r := ""
		if i == 0 {
			r = res
		}
		kids[i] = fmt.Sprintf("%d 0 R", add(object{body: fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 595 842] /Contents %d 0 R%s >>", pages, contents, r)}))
	}
	objs[pages] = object{body: fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n)}

	var names, af []string
	efs := make([]int, len(o.Attachments)) // the numbers of the embedded file streams
	for i, a := range o.Attachments {
		data, filter := a.Data, ""
		if !a.Plain {
			data, filter = deflate(a.Data), " /Filter /FlateDecode"
		}
		if a.RawStream != nil {
			data = a.RawStream
		}
		ef := add(object{body: embeddedFile(len(a.Data), len(data), filter), stream: data})
		efs[i] = ef
		rel := ""
		if a.AFRelationship != "" {
			rel = " /AFRelationship /" + a.AFRelationship
		}
		spec := add(object{body: fmt.Sprintf("<< /Type /Filespec /F %s /UF %s /Desc (Invoice)%s /EF << /F %d 0 R /UF %d 0 R >> >>", Text(a.Name), Text(a.Name), rel, ef, ef)})
		if !a.NotInNames {
			names = append(names, fmt.Sprintf("%s %d 0 R", Text(a.Name), spec))
		}
		if !a.NotInAF {
			af = append(af, fmt.Sprintf("%d 0 R", spec))
		}
	}
	cat := fmt.Sprintf("/Type /Catalog /Pages %d 0 R", pages)
	xmp := o.XMP
	if xmp == nil && (o.Level != "" || o.FileName != "") {
		xmp = XMP(o.Level, o.FileName)
	}
	if xmp != nil {
		md := add(object{body: fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>", len(xmp)), stream: xmp})
		cat += fmt.Sprintf(" /Metadata %d 0 R", md)
	}
	if len(names) > 0 {
		tree := fmt.Sprintf("<< /Names [%s] >>", strings.Join(names, " "))
		if o.NamesKids {
			kid := add(object{body: tree})
			tree = fmt.Sprintf("<< /Kids [%d 0 R] >>", kid)
		}
		cat += " /Names << /EmbeddedFiles " + tree + " >>"
	}
	if len(af) > 0 {
		cat += " /AF [" + strings.Join(af, " ") + "]"
	}
	if o.Update {
		// The first version of the catalog has no attachments; the update
		// adds them.
		objs[catalog] = object{body: fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages)}
	} else {
		objs[catalog] = object{body: "<< " + cat + " >>"}
	}
	encrypt := ""
	if o.Encrypt {
		e := add(object{body: "<< /Filter /Standard /V 2 /R 3 /O <00> /U <00> /P -4 >>"})
		encrypt = fmt.Sprintf(" /Encrypt %d 0 R /ID [<01> <01>]", e)
	}

	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objs)+2)
	inStm := make([]int, len(objs)) // index+1 in the object stream
	writeObj := func(n int, ob object) {
		offsets[n] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s", n, ob.body)
		if ob.stream != nil {
			b.WriteString("\nstream\n")
			b.Write(ob.stream)
			b.WriteString("\nendstream")
		}
		b.WriteString("\nendobj\n")
	}
	size := len(objs)
	var xrefOff int
	if o.Compact {
		var head, body bytes.Buffer
		var packed []int
		for n := 1; n < len(objs); n++ {
			if objs[n].stream == nil {
				fmt.Fprintf(&head, "%d %d ", n, body.Len())
				body.WriteString(objs[n].body + "\n")
				packed = append(packed, n)
				inStm[n] = len(packed)
			} else {
				writeObj(n, objs[n])
			}
		}
		data := deflate(append(head.Bytes(), body.Bytes()...))
		stm := size
		writeObj(stm, object{body: fmt.Sprintf("<< /Type /ObjStm /N %d /First %d /Length %d /Filter /FlateDecode >>", len(packed), head.Len(), len(data)), stream: data})
		xref := stm + 1
		size = xref + 1
		xrefOff = b.Len()
		offsets[xref] = xrefOff
		var rows []byte
		for n := 0; n < size; n++ {
			var row [7]byte
			switch {
			case n == 0:
				row = [7]byte{0, 0, 0, 0, 0, 0xFF, 0xFF}
			case n < len(inStm) && inStm[n] > 0:
				row = [7]byte{2, byte(stm >> 24), byte(stm >> 16), byte(stm >> 8), byte(stm), 0, byte(inStm[n] - 1)}
			default:
				off := offsets[n]
				row = [7]byte{1, byte(off >> 24), byte(off >> 16), byte(off >> 8), byte(off), 0, 0}
			}
			rows = append(rows, row[:]...)
		}
		// PNG predictor Up, as writers of PDF use it.
		var pred []byte
		prev := make([]byte, 7)
		for i := 0; i < len(rows); i += 7 {
			pred = append(pred, 2)
			for k := 0; k < 7; k++ {
				pred = append(pred, rows[i+k]-prev[k])
			}
			prev = rows[i : i+7]
		}
		data = deflate(pred)
		fmt.Fprintf(&b, "%d 0 obj\n<< /Type /XRef /Size %d /W [1 4 2] /Root %d 0 R%s /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 7 >> /Length %d >>\nstream\n", xref, size, catalog, encrypt, len(data))
		b.Write(data)
		b.WriteString("\nendstream\nendobj\n")
	} else {
		for n := 1; n < len(objs); n++ {
			writeObj(n, objs[n])
		}
		xrefOff = b.Len()
		fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", size)
		for n := 1; n < size; n++ {
			fmt.Fprintf(&b, "%010d 00000 n \n", offsets[n])
		}
		fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R%s >>\n", size, catalog, encrypt)
	}
	if o.BadXref {
		xrefOff = b.Len() + 1000
	}
	fmt.Fprintf(&b, "startxref\n%d\n%%%%EOF\n", xrefOff)
	if o.Update {
		off := b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n<< %s >>\nendobj\n", catalog, cat)
		x := b.Len()
		fmt.Fprintf(&b, "xref\n0 1\n0000000000 65535 f \n%d 1\n%010d 00000 n \n", catalog, off)
		fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", size, catalog, xrefOff, x)
		xrefOff = x
	}
	if len(o.Replace) > 0 {
		var rows []string
		for i, data := range o.Replace {
			if data == nil || i >= len(efs) {
				continue
			}
			off := b.Len()
			enc := deflate(data)
			fmt.Fprintf(&b, "%d 0 obj\n%s\nstream\n", efs[i], embeddedFile(len(data), len(enc), " /Filter /FlateDecode"))
			b.Write(enc)
			b.WriteString("\nendstream\nendobj\n")
			rows = append(rows, fmt.Sprintf("%d 1\n%010d 00000 n \n", efs[i], off))
		}
		x := b.Len()
		fmt.Fprintf(&b, "xref\n0 1\n0000000000 65535 f \n%s", strings.Join(rows, ""))
		fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", size, catalog, xrefOff, x)
	}
	return b.Bytes()
}

func embeddedFile(size, length int, filter string) string {
	return fmt.Sprintf("<< /Type /EmbeddedFile /Subtype /text#2Fxml /Params << /Size %d >> /Length %d%s >>", size, length, filter)
}

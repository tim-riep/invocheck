package pdfattach

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
)

var invoice = []byte(`<?xml version="1.0" encoding="UTF-8"?><rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"/>`)

func read(t *testing.T, b []byte) *Document {
	t.Helper()
	d, err := Read(b, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestVariants(t *testing.T) {
	att := pdfgen.Attachment{Name: "factur-x.xml", Data: invoice, AFRelationship: "Data"}
	for _, tc := range []struct {
		name    string
		o       pdfgen.Options
		rebuilt bool
	}{
		{"classic", pdfgen.Options{}, false},
		{"compact", pdfgen.Options{Compact: true}, false},
		{"update", pdfgen.Options{Update: true}, false},
		{"compact-update", pdfgen.Options{Compact: true, Update: true}, false},
		{"bad-xref", pdfgen.Options{BadXref: true}, true},
		{"bad-xref-compact", pdfgen.Options{BadXref: true, Compact: true}, true},
		{"kids", pdfgen.Options{NamesKids: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := tc.o
			o.Attachments = []pdfgen.Attachment{att}
			o.Level, o.FileName = "EN 16931", "factur-x.xml"
			d := read(t, pdfgen.Build(o))
			if d.Version != "1.7" || d.Rebuilt != tc.rebuilt {
				t.Errorf("version %q, rebuilt %v", d.Version, d.Rebuilt)
			}
			if len(d.Files) != 1 {
				t.Fatalf("%d files", len(d.Files))
			}
			f := d.Files[0]
			if f.Err != nil || !bytes.Equal(f.Data, invoice) || f.Name != "factur-x.xml" || f.AFRelationship != "Data" || !f.InAF || !f.InNames || f.Subtype != "text/xml" {
				t.Errorf("%+v", f)
			}
			if !bytes.Contains(d.XMP, []byte("<fx:ConformanceLevel>EN 16931<")) {
				t.Errorf("XMP %q", d.XMP)
			}
		})
	}
}

// An offset of the cross-reference that is wrong is repaired by a scan
// for that object; the rest of the cross-reference is used.
func TestWrongOffset(t *testing.T) {
	b := pdfgen.Build(pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: invoice, AFRelationship: "Data"}}})
	// Object 5 is the embedded file stream: shift its entry by 3 bytes.
	x := bytes.LastIndex(b, []byte("\nxref\n")) + 1
	lines := bytes.Split(b[x:], []byte("\n"))
	entry := lines[2+5]
	off := 0
	fmt.Sscanf(string(entry), "%d", &off)
	bad := []byte(fmt.Sprintf("%010d", off+3))
	i := x + bytes.Index(b[x:], entry)
	copy(b[i:], bad)
	d := read(t, b)
	if d.Rebuilt || len(d.Files) != 1 || !bytes.Equal(d.Files[0].Data, invoice) {
		t.Errorf("rebuilt %v, %+v", d.Rebuilt, d.Files)
	}
}

func TestJunkBeforeHeader(t *testing.T) {
	b := pdfgen.Build(pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "a.xml", Data: invoice}}})
	d := read(t, append([]byte("junk\n"), b...))
	if len(d.Files) != 1 || !bytes.Equal(d.Files[0].Data, invoice) {
		t.Errorf("%+v", d.Files)
	}
}

func TestFilesAndNames(t *testing.T) {
	d := read(t, pdfgen.Build(pdfgen.Options{Attachments: []pdfgen.Attachment{
		{Name: "Rechnung-ä.xml", Data: []byte("x"), NotInAF: true, Plain: true},
		{Name: "only-af.xml", Data: []byte("y"), NotInNames: true, AFRelationship: "Alternative"},
		{Name: "broken.xml", Data: []byte("z"), RawStream: []byte("no zlib")},
	}}))
	if len(d.Files) != 3 {
		t.Fatalf("%+v", d.Files)
	}
	a, c, b := d.Files[0], d.Files[1], d.Files[2]
	if a.Name != "Rechnung-ä.xml" || a.InAF || !a.InNames || string(a.Data) != "x" {
		t.Errorf("%+v", a)
	}
	if b.Name != "only-af.xml" || !b.InAF || b.InNames || b.AFRelationship != "Alternative" || string(b.Data) != "y" {
		t.Errorf("%+v", b)
	}
	if c.Err == nil {
		t.Errorf("broken stream read: %+v", c)
	}
	if d.XMP != nil {
		t.Errorf("XMP %q", d.XMP)
	}
}

func TestErrors(t *testing.T) {
	if _, err := Read([]byte("<xml/>"), Limits{}); err != ErrNotPDF {
		t.Errorf("not PDF: %v", err)
	}
	for _, compact := range []bool{false, true} {
		b := pdfgen.Build(pdfgen.Options{Encrypt: true, Compact: compact, Attachments: []pdfgen.Attachment{{Name: "a.xml", Data: invoice}}})
		if _, err := Read(b, Limits{}); err != ErrEncrypted {
			t.Errorf("encrypted (compact %v): %v", compact, err)
		}
	}
	if _, err := Read([]byte("%PDF-1.7\nnothing at all"), Limits{}); err == nil {
		t.Error("no error for a PDF without objects")
	}
}

func isLimit(err error) bool {
	var le *LimitError
	return errors.As(err, &le)
}

func TestBomb(t *testing.T) {
	big := bytes.Repeat([]byte{' '}, 8<<20)
	b := pdfgen.Build(pdfgen.Options{Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: big}}})
	if len(b) > 64<<10 {
		t.Fatalf("bomb of %d bytes", len(b))
	}
	if _, err := Read(b, Limits{MaxStream: 1 << 20}); !isLimit(err) {
		t.Errorf("per stream: %v", err)
	}
	// Many small streams beyond the total.
	var atts []pdfgen.Attachment
	for i := range 10 {
		atts = append(atts, pdfgen.Attachment{Name: fmt.Sprintf("%d.xml", i), Data: big[:1<<20]})
	}
	if _, err := Read(pdfgen.Build(pdfgen.Options{Attachments: atts}), Limits{MaxTotal: 4 << 20}); !isLimit(err) {
		t.Errorf("total: %v", err)
	}
}

// hand writes a file of the given objects with a correct cross-reference
// table.
func hand(root int, objs ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offs := []int{}
	for i, o := range objs {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, root, x)
	return b.Bytes()
}

func TestHostile(t *testing.T) {
	deep := strings.Repeat("[", 100000) + strings.Repeat("]", 100000)
	cases := map[string]struct {
		data  []byte
		limit bool
	}{
		"deep-arrays":  {hand(1, "<< /Type /Catalog /X "+deep+" >>"), true},
		"ref-cycle":    {hand(1, "<< /Type /Catalog /Names 2 0 R >>", "3 0 R", "2 0 R"), false},
		"self-length":  {hand(1, "<< /Type /Catalog /Metadata 2 0 R >>", "<< /Length 2 0 R >>\nstream\nabc\nendstream"), false},
		"kids-loop":    {hand(1, "<< /Type /Catalog /Names << /EmbeddedFiles 2 0 R >> >>", "<< /Kids [2 0 R 3 0 R] >>", "<< /Kids [2 0 R] >>"), false},
		"huge-xref":    {[]byte("%PDF-1.7\nxref\n0 999999999\ntrailer << >>\nstartxref\n9\n%%EOF"), true},
		"no-catalog":   {hand(1, "<< /Type /Pages >>"), false},
		"objstm-cycle": {hand(1, "<< /Type /Catalog /Names 2 0 R >>", "<< /Type /ObjStm /N 1 /First 4 /Length 8 >>\nstream\n2 0 3 0 R\nendstream"), false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, err := Read(tc.data, Limits{MaxObjects: 1000})
			if tc.limit && !isLimit(err) {
				t.Errorf("no limit error: %v", err)
			}
			if time.Since(start) > 5*time.Second {
				t.Errorf("took %v", time.Since(start))
			}
		})
	}
}

// A chain of streams whose /Length is the next stream is bounded, not
// followed into a deep recursion: past the limit the /Length is not
// used, and the data ends before endstream.
func TestLengthChain(t *testing.T) {
	var objs []string
	objs = append(objs, "<< /Type /Catalog /Metadata 2 0 R >>")
	for i := 2; i < 5000; i++ {
		objs = append(objs, fmt.Sprintf("<< /Length %d 0 R >>\nstream\nx\nendstream", i+1))
	}
	objs = append(objs, "1")
	d, err := Read(hand(1, objs...), Limits{})
	if err != nil || string(d.XMP) != "x" {
		t.Errorf("%v %+v", err, d)
	}
}

func TestManyObjectsScanned(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	for i := 1; i <= 2000; i++ {
		fmt.Fprintf(&b, "%d 0 obj\nnull\nendobj\n", i)
	}
	if _, err := Read(b.Bytes(), Limits{MaxObjects: 1000}); !isLimit(err) {
		t.Errorf("no limit error: %v", err)
	}
}

func TestPredictors(t *testing.T) {
	// Rows of 3 bytes, filters None, Sub, Up, Average, Paeth.
	rows := [][]byte{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}, {10, 20, 30}, {5, 5, 5}}
	var enc []byte
	prev := []byte{0, 0, 0}
	for ft, row := range rows {
		enc = append(enc, byte(ft))
		for i := range row {
			var a, b, c int
			if i > 0 {
				a, c = int(row[i-1]), int(prev[i-1])
			}
			b = int(prev[i])
			var p int
			switch ft {
			case 1:
				p = a
			case 2:
				p = b
			case 3:
				p = (a + b) / 2
			case 4:
				q := a + b - c
				pa, pb, pc := abs(q-a), abs(q-b), abs(q-c)
				switch {
				case pa <= pb && pa <= pc:
					p = a
				case pb <= pc:
					p = b
				default:
					p = c
				}
			}
			enc = append(enc, row[i]-byte(p))
		}
		prev = row
	}
	got, err := unpredict(enc, dict{"Predictor": int64(15), "Columns": int64(3)}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.Join(rows, nil)) {
		t.Errorf("got %v", got)
	}
}

func TestTextString(t *testing.T) {
	for in, want := range map[string]string{
		"\xfe\xff\x00a\x00\xe4": "aä",
		"\xff\xfea\x00":         "a",
		"\xef\xbb\xbfä":         "ä",
		"caf\xe9":               "café",
	} {
		if got := textString([]byte(in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func seeds() [][]byte {
	var out [][]byte
	att := []pdfgen.Attachment{{Name: "factur-x.xml", Data: invoice, AFRelationship: "Data"}}
	out = append(out, pdfgen.Build(pdfgen.Options{Attachments: att, Level: "BASIC"}))
	out = append(out, pdfgen.Build(pdfgen.Options{Attachments: att, Compact: true}))
	out = append(out, pdfgen.Build(pdfgen.Options{Attachments: att, Update: true, BadXref: true}))
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write([]byte("1 0 2 5 << >> [1 2 3]"))
	w.Close()
	out = append(out, []byte(fmt.Sprintf("%%PDF-1.5\n1 0 obj << /Type /ObjStm /N 2 /First 8 /Filter /FlateDecode >>\nstream\n%s\nendstream endobj trailer << /Root 2 0 R >>", z.Bytes())))
	return out
}

// FuzzRead reads arbitrary data; it must neither panic nor hang.
func FuzzRead(f *testing.F) {
	for _, s := range seeds() {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		Read(b, Limits{MaxObjects: 10000, MaxStream: 1 << 20, MaxTotal: 4 << 20})
	})
}

// An incremental update that writes a new version of the embedded file
// under its number replaces it: the newest version is read, also when the
// cross-reference has to be rebuilt by a scan.
func TestReplacedFile(t *testing.T) {
	old := []byte(`<?xml version="1.0"?><old/>`)
	for _, tc := range []struct {
		name string
		o    pdfgen.Options
	}{
		{"classic", pdfgen.Options{}},
		{"compact", pdfgen.Options{Compact: true}},
		{"after-update", pdfgen.Options{Update: true}},
		{"compact-after-update", pdfgen.Options{Compact: true, Update: true}},
		{"bad-xref", pdfgen.Options{BadXref: true}},
		{"bad-xref-compact", pdfgen.Options{BadXref: true, Compact: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := tc.o
			o.Attachments = []pdfgen.Attachment{{Name: "factur-x.xml", Data: old, AFRelationship: "Data"}, {Name: "b.xml", Data: old}}
			o.Replace = [][]byte{invoice}
			d := read(t, pdfgen.Build(o))
			if len(d.Files) != 2 {
				t.Fatalf("%d files", len(d.Files))
			}
			if f := d.Files[0]; f.Err != nil || !bytes.Equal(f.Data, invoice) || f.Name != "factur-x.xml" {
				t.Errorf("replaced: %+v", f)
			}
			if f := d.Files[1]; f.Err != nil || !bytes.Equal(f.Data, old) {
				t.Errorf("kept: %+v", f)
			}
		})
	}
}

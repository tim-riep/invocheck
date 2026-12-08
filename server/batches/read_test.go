package batches

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

type entry struct {
	name   string
	data   []byte
	method uint16
	flags  uint16
}

func makeZIP(t *testing.T, es ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range es {
		h := &zip.FileHeader{Name: e.name, Method: e.method, Flags: e.flags}
		if h.Method == 0 && e.method == 0 && !strings.HasSuffix(e.name, "/") {
			h.Method = zip.Deflate
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(e.data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

var limits = Limits{MaxFiles: 3, MaxBytes: 4 << 20, MaxFile: 2 << 20}

func TestReadZIP(t *testing.T) {
	z := makeZIP(t,
		entry{name: "in/a.xml", data: []byte("<a/>")},
		entry{name: "in/", data: nil},
		entry{name: "__MACOSX/in/._a.xml", data: []byte("x")},
		entry{name: "in/.hidden.xml", data: []byte("x")},
		entry{name: "in/b.PDF", data: []byte("%PDF-1.7")},
		entry{name: "readme.txt", data: []byte("hi")},
		entry{name: "inner.zip", data: []byte("PK\x03\x04")},
		entry{name: `win\c.xml`, data: []byte("<c/>")},
	)
	u, err := ReadZIP(z, limits)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range u.Files {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, ","); got != "in/a.xml,in/b.PDF,win/c.xml" {
		t.Errorf("files %s", got)
	}
	if len(u.Skipped) != 2 || u.Skipped[0].Name != "readme.txt" || u.Skipped[1].Reason != "a nested archive is not read" {
		t.Errorf("skipped %+v", u.Skipped)
	}
	data, err := u.Files[0].Read()
	if err != nil || string(data) != "<a/>" {
		t.Errorf("read: %q %v", data, err)
	}
}

func TestReadZIPRefuses(t *testing.T) {
	zeros := make([]byte, 2<<20)
	for _, c := range []struct {
		name string
		zip  []byte
		kind error
	}{
		{"dot dot", makeZIP(t, entry{name: "../evil.xml", data: []byte("<a/>")}), ErrBad},
		{"dot dot inside", makeZIP(t, entry{name: "a/../../evil.xml", data: []byte("<a/>")}), ErrBad},
		{"absolute", makeZIP(t, entry{name: "/etc/evil.xml", data: []byte("<a/>")}), ErrBad},
		{"drive", makeZIP(t, entry{name: "C:/evil.xml", data: []byte("<a/>")}), ErrBad},
		{"control", makeZIP(t, entry{name: "a\x01.xml", data: []byte("<a/>")}), ErrBad},
		{"too many files", makeZIP(t, entry{name: "1.xml"}, entry{name: "2.xml"}, entry{name: "3.xml"}, entry{name: "4.xml"}), ErrTooLarge},
		{"bomb", makeZIP(t, entry{name: "bomb.xml", data: zeros}), ErrTooLarge},
		{"file too large", makeZIP(t, entry{name: "big.xml", data: append(zeros, 'x'), method: zip.Store}), ErrTooLarge},
		{"empty", makeZIP(t, entry{name: "readme.txt", data: []byte("x")}), ErrEmpty},
		{"not a zip", []byte("PK\x03\x04 nonsense"), ErrBad},
	} {
		_, err := ReadZIP(c.zip, limits)
		var e *Error
		if !errors.Is(err, c.kind) || !errors.As(err, &e) || e.Message == "" {
			t.Errorf("%s: %v, want %v", c.name, err, c.kind)
		}
	}
	many := make([]entry, 13)
	for i := range many {
		many[i] = entry{name: "x" + strings.Repeat("y", i) + ".txt"}
	}
	if _, err := ReadZIP(makeZIP(t, many...), limits); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too many entries: %v", err)
	}
	// All files together beyond MaxBytes.
	l := limits
	l.MaxBytes = 10
	if _, err := ReadZIP(makeZIP(t, entry{name: "a.xml", data: []byte("<aaaaaa/>")}, entry{name: "b.xml", data: []byte("<bbbbbb/>")}), l); !errors.Is(err, ErrTooLarge) {
		t.Errorf("total size: %v", err)
	}
}

// An entry whose header says it is smaller than it is is not read past
// what it says.
func TestReadZIPLyingSize(t *testing.T) {
	z := makeZIP(t, entry{name: "a.xml", data: []byte("<aaaaaaaaaaaaaaaaaaaa/>"), method: zip.Store})
	// The sizes are in the local header (offset 22) and the central
	// directory (offset 24 of its entry); a stored entry's data is read
	// by the central directory's size.
	cd := bytes.LastIndex(z, []byte("PK\x01\x02"))
	z[cd+24] = 4
	u, err := ReadZIP(z, limits)
	if err != nil {
		t.Fatal(err)
	}
	data, err := u.Files[0].Read()
	if err == nil && len(data) > 4 {
		t.Errorf("read %d bytes of an entry that says it has 4", len(data))
	}
}

func TestAddFile(t *testing.T) {
	u := &Upload{}
	if err := u.AddFile("../../a.xml", []byte("<a/>"), limits); err != nil {
		t.Fatal(err)
	}
	if err := u.AddFile("set.zip", makeZIP(t, entry{name: "b.xml", data: []byte("<b/>")}), limits); err != nil {
		t.Fatal(err)
	}
	if err := u.AddFile("empty.xml", nil, limits); err != nil {
		t.Fatal(err)
	}
	if len(u.Files) != 2 || u.Files[0].Name != "file-1" || u.Files[1].Name != "set/b.xml" || len(u.Skipped) != 1 {
		t.Errorf("files %+v skipped %+v", u.Files, u.Skipped)
	}
	if err := u.AddFile("big.xml", make([]byte, limits.MaxFile+1), limits); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a file too large: %v", err)
	}
}

func TestCSVSafe(t *testing.T) {
	if csvSafe("=cmd()") != "'=cmd()" || csvSafe("a.xml") != "a.xml" {
		t.Error("csvSafe")
	}
}

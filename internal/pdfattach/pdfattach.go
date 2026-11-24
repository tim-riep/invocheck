// Package pdfattach reads the embedded files of a PDF, the attachments of a
// PDF/A-3 such as the XML of ZUGFeRD and Factur-X, and its XMP metadata.
//
// It reads only what it needs: the cross-reference table or streams, the
// catalog, the name tree EmbeddedFiles, the array AF and the metadata
// stream. It knows classic cross-reference tables, cross-reference streams,
// object streams, incremental updates and the filter FlateDecode with PNG
// predictors; a damaged cross-reference is rebuilt by scanning the file
// for objects. It is written for hostile input: the number of objects, the
// nesting of objects and references and the decoded size of every stream
// and of all streams together are limited, see Limits.
package pdfattach

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"unicode/utf16"
)

// Limits bound the work Read does on one file. A zero field takes its
// default.
type Limits struct {
	// MaxObjects is the most objects of a file: entries of the
	// cross-reference, or objects found by scanning. Default 500,000.
	MaxObjects int
	// MaxStream is the largest decoded stream in bytes. Default 64 MiB.
	MaxStream int64
	// MaxTotal is the most bytes decoded from all streams of a file
	// together. Default 256 MiB.
	MaxTotal int64
	// MaxDepth is the deepest nesting of arrays and dictionaries, and the
	// longest chain of references, name tree levels and the like.
	// Default 64.
	MaxDepth int
}

func (l Limits) withDefaults() Limits {
	if l.MaxObjects <= 0 {
		l.MaxObjects = 500_000
	}
	if l.MaxStream <= 0 {
		l.MaxStream = 64 << 20
	}
	if l.MaxTotal <= 0 {
		l.MaxTotal = 256 << 20
	}
	if l.MaxDepth <= 0 {
		l.MaxDepth = 64
	}
	return l
}

// LimitError says that the file exceeds a limit.
type LimitError struct{ What string }

func (e *LimitError) Error() string { return "limit exceeded: " + e.What }

var (
	// ErrNotPDF: the data does not start with a PDF header.
	ErrNotPDF = errors.New("no PDF header")
	// ErrEncrypted: the file is encrypted. PDF/A does not allow that.
	ErrEncrypted = errors.New("the PDF is encrypted")
	errEOF       = errors.New("unexpected end of the file")
)

// File is an embedded file.
type File struct {
	// Name is the file name of the file specification: /UF, else /F.
	Name string
	// AFRelationship is the relation of the file to the document (Data,
	// Source, Alternative, Supplement, Unspecified), "" if not given.
	AFRelationship string
	// Subtype is the MIME type of the embedded file stream, if given.
	Subtype string
	// InAF: the file specification is in the array AF of the catalog.
	InAF bool
	// InNames: the file specification is in the name tree EmbeddedFiles.
	InNames bool
	// Data is the decoded content; nil if Err is set.
	Data []byte
	// Err says why the content could not be read.
	Err error
}

// Document is what Read found in a PDF.
type Document struct {
	// Version is the version of the header, for example "1.7".
	Version string
	// Files are the embedded files of the name tree EmbeddedFiles and the
	// array AF of the catalog, in this order, each once.
	Files []File
	// XMP is the metadata stream of the catalog, nil if there is none.
	XMP []byte
	// Rebuilt: the cross-reference was damaged and rebuilt by a scan.
	Rebuilt bool
}

// Header returns the offset of the PDF header %PDF- in the first KiB of
// data, or -1.
func Header(data []byte) int {
	i := bytes.Index(data[:min(len(data), 1024)], []byte("%PDF-"))
	return i
}

type entry struct {
	kind   int // 1: at offset; 2: in object stream
	off    int // offset, or number of the object stream
	idx    int // index in the object stream
	inScan bool
}

type reader struct {
	b       []byte
	lim     Limits
	xref    map[int]entry
	trailer dict
	cache   map[int]any
	busy    map[int]bool // objects being read, against cycles
	decoded int64
	objstm  map[int][]int // offsets of the objects of a decoded object stream
	stmData map[int][]byte
	ends    []int       // offsets of all "endstream", once needed
	offsets map[int]int // offsets of the objects a scan finds, once needed
}

// nextEndstream finds the first "endstream" at or after start. The
// offsets of all are found once, so that a file of many streams without
// a usable /Length is not searched again for each.
func (r *reader) nextEndstream(start int) (int, error) {
	if r.ends == nil {
		r.ends = []int{}
		for i := 0; ; {
			k := bytes.Index(r.b[i:], []byte("endstream"))
			if k < 0 {
				break
			}
			if len(r.ends) >= r.lim.MaxObjects {
				return -1, &LimitError{What: fmt.Sprintf("more than %d streams", r.lim.MaxObjects)}
			}
			r.ends = append(r.ends, i+k)
			i += k + 9
		}
	}
	i := sort.SearchInts(r.ends, start)
	if i == len(r.ends) {
		return -1, nil
	}
	return r.ends[i], nil
}

// Read reads the embedded files and the XMP metadata of a PDF. The error
// is ErrNotPDF, ErrEncrypted, a *LimitError or a description of the
// damage; problems of a single embedded file are in its File.Err.
func Read(data []byte, lim Limits) (*Document, error) {
	h := Header(data)
	if h < 0 {
		return nil, ErrNotPDF
	}
	r := &reader{b: data[h:], lim: lim.withDefaults(), cache: map[int]any{}, busy: map[int]bool{}, objstm: map[int][]int{}, stmData: map[int][]byte{}}
	doc := &Document{}
	if m := regexp.MustCompile(`^%PDF-(\d\.\d)`).FindSubmatch(r.b); m != nil {
		doc.Version = string(m[1])
	}
	if err := r.readXref(); err != nil {
		var le *LimitError
		if errors.As(err, &le) {
			return nil, err
		}
		if err := r.scan(); err != nil {
			return nil, err
		}
		doc.Rebuilt = true
	}
	if _, ok := r.trailer["Encrypt"]; ok && r.trailer["Encrypt"] != nil {
		return nil, ErrEncrypted
	}
	root, err := r.dictOf(r.trailer["Root"])
	if (err != nil || root == nil) && !doc.Rebuilt {
		// A cross-reference that names no catalog is as good as none.
		var le *LimitError
		if errors.As(err, &le) {
			return nil, err
		}
		if err := r.scan(); err != nil {
			return nil, err
		}
		doc.Rebuilt = true
		root, err = r.dictOf(r.trailer["Root"])
	}
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errors.New("no document catalog")
	}
	if md, err := r.resolve(root["Metadata"], 0); err == nil {
		if s, ok := md.(*stream); ok {
			if x, err := r.decode(s); err == nil {
				doc.XMP = x
			} else {
				var le *LimitError
				if errors.As(err, &le) {
					return nil, err
				}
			}
		}
	}
	if err := r.files(root, doc); err != nil {
		return nil, err
	}
	return doc, nil
}

var (
	startxrefRe = regexp.MustCompile(`startxref\s+(\d+)`)
	objRe       = regexp.MustCompile(`(?:^|[\r\n\s])(\d{1,10})[ \t\r\n\f\x00]+(\d{1,5})[ \t\r\n\f\x00]+obj\b`)
)

// readXref reads the cross-reference from the last startxref, along /Prev.
func (r *reader) readXref() error {
	tail := r.b[max(0, len(r.b)-4096):]
	ms := startxrefRe.FindAllSubmatch(tail, -1)
	if ms == nil {
		return errors.New("no startxref")
	}
	off, err := strconv.Atoi(string(ms[len(ms)-1][1]))
	if err != nil {
		return err
	}
	r.xref = map[int]entry{}
	seen := map[int]bool{}
	for off != 0 {
		if seen[off] {
			break // a loop of /Prev
		}
		if len(seen) >= r.lim.MaxDepth {
			return &LimitError{What: fmt.Sprintf("more than %d cross-reference sections", r.lim.MaxDepth)}
		}
		seen[off] = true
		if off < 0 || off >= len(r.b) {
			return fmt.Errorf("cross-reference offset %d out of the file", off)
		}
		tr, err := r.section(off)
		if err != nil {
			return err
		}
		if r.trailer == nil {
			r.trailer = tr
		}
		// A hybrid file has the objects of its object streams in a
		// cross-reference stream, too.
		if x, ok := tr["XRefStm"].(int64); ok && x > 0 && int(x) < len(r.b) && !seen[int(x)] {
			seen[int(x)] = true
			if _, err := r.section(int(x)); err != nil {
				return err
			}
		}
		prev, _ := tr["Prev"].(int64)
		off = int(prev)
	}
	if r.trailer == nil {
		return errors.New("no trailer")
	}
	return nil
}

// add records an entry, unless a newer section has the object already.
func (r *reader) add(num int, e entry) error {
	if _, ok := r.xref[num]; ok {
		return nil
	}
	if len(r.xref) >= r.lim.MaxObjects {
		return &LimitError{What: fmt.Sprintf("more than %d objects", r.lim.MaxObjects)}
	}
	r.xref[num] = e
	return nil
}

// section reads one cross-reference section at off: a table with its
// trailer, or a cross-reference stream.
func (r *reader) section(off int) (dict, error) {
	p := r.parser(off)
	p.skip()
	if bytes.HasPrefix(p.b[p.pos:], []byte("xref")) {
		p.pos += 4
		for {
			t, err := p.token()
			if err != nil {
				return nil, err
			}
			if t == keyword("trailer") {
				v, err := p.value(0)
				if err != nil {
					return nil, err
				}
				d, ok := v.(dict)
				if !ok {
					return nil, errors.New("trailer is no dictionary")
				}
				return d, nil
			}
			first, ok := t.(int64)
			c, err := p.token()
			count, ok2 := c.(int64)
			if err != nil || !ok || !ok2 || first < 0 || count < 0 {
				return nil, errors.New("bad cross-reference subsection")
			}
			if count > int64(r.lim.MaxObjects) {
				return nil, &LimitError{What: fmt.Sprintf("more than %d objects", r.lim.MaxObjects)}
			}
			for i := int64(0); i < count; i++ {
				o, _ := p.token()
				g, _ := p.token()
				k, err := p.token()
				oi, ok1 := o.(int64)
				_, ok2 := g.(int64)
				if err != nil || !ok1 || !ok2 || (k != keyword("n") && k != keyword("f")) {
					return nil, errors.New("bad cross-reference entry")
				}
				e := entry{kind: 0}
				if k == keyword("n") {
					e = entry{kind: 1, off: int(oi)}
				}
				if err := r.add(int(first+i), e); err != nil {
					return nil, err
				}
			}
		}
	}
	v, err := p.object(-1)
	if err != nil {
		return nil, err
	}
	s, ok := v.(*stream)
	if !ok || s.dict["Type"] != name("XRef") {
		return nil, errors.New("no cross-reference at the offset of startxref")
	}
	data, err := r.decode(s)
	if err != nil {
		return nil, err
	}
	w, _ := s.dict["W"].(array)
	if len(w) != 3 {
		return nil, errors.New("cross-reference stream without /W")
	}
	var ws [3]int
	for i := range ws {
		n, ok := w[i].(int64)
		if !ok || n < 0 || n > 8 {
			return nil, errors.New("bad /W of a cross-reference stream")
		}
		ws[i] = int(n)
	}
	size, _ := s.dict["Size"].(int64)
	index := []int64{0, size}
	if ix, ok := s.dict["Index"].(array); ok {
		index = index[:0]
		for _, v := range ix {
			n, ok := v.(int64)
			if !ok || n < 0 {
				return nil, errors.New("bad /Index of a cross-reference stream")
			}
			index = append(index, n)
		}
	}
	row := ws[0] + ws[1] + ws[2]
	if row == 0 {
		return nil, errors.New("empty rows in a cross-reference stream")
	}
	field := func(b []byte) int64 {
		var v int64
		for _, c := range b {
			v = v<<8 | int64(c)
		}
		return v
	}
	pos := 0
	for i := 0; i+1 < len(index); i += 2 {
		if index[i+1] > int64(r.lim.MaxObjects) {
			return nil, &LimitError{What: fmt.Sprintf("more than %d objects", r.lim.MaxObjects)}
		}
		for k := int64(0); k < index[i+1]; k++ {
			if pos+row > len(data) {
				return s.dict, nil // a short stream: what is there
			}
			rec := data[pos : pos+row]
			pos += row
			typ := int64(1)
			if ws[0] > 0 {
				typ = field(rec[:ws[0]])
			}
			f2, f3 := field(rec[ws[0]:ws[0]+ws[1]]), field(rec[ws[0]+ws[1]:])
			var e entry
			switch typ {
			case 1:
				e = entry{kind: 1, off: int(f2)}
			case 2:
				e = entry{kind: 2, off: int(f2), idx: int(f3)}
			}
			if err := r.add(int(index[i]+k), e); err != nil {
				return nil, err
			}
		}
	}
	return s.dict, nil
}

// scan rebuilds the cross-reference from the objects of the file: a later
// definition of an object wins, as in an incremental update; the objects
// of object streams are added where no object of the number was found.
func (r *reader) scan() error {
	r.xref = map[int]entry{}
	r.cache = map[int]any{}
	r.trailer = nil
	locs := objRe.FindAllSubmatchIndex(r.b, r.lim.MaxObjects+1)
	if len(locs) > r.lim.MaxObjects {
		return &LimitError{What: fmt.Sprintf("more than %d objects", r.lim.MaxObjects)}
	}
	for _, m := range locs {
		num, _ := strconv.Atoi(string(r.b[m[2]:m[3]]))
		r.xref[num] = entry{kind: 1, off: m[2], inScan: true}
	}
	// The trailers: the last that names a catalog.
	for _, m := range regexp.MustCompile(`trailer`).FindAllIndex(r.b, -1) {
		p := r.parser(m[1])
		if v, err := p.value(0); err == nil {
			if d, ok := v.(dict); ok && d["Root"] != nil {
				r.trailer = d
			}
		}
	}
	var stms []int
	for num, e := range r.xref {
		v, err := r.resolve(ref{num, 0}, 0)
		if err != nil {
			var le *LimitError
			if errors.As(err, &le) {
				return err
			}
			continue
		}
		s, ok := v.(*stream)
		if !ok {
			continue
		}
		switch s.dict["Type"] {
		case name("ObjStm"):
			stms = append(stms, num)
		case name("XRef"):
			if r.trailer == nil && s.dict["Root"] != nil {
				r.trailer = s.dict
			}
		}
		_ = e
	}
	for _, num := range stms {
		offs, err := r.objStream(num)
		if err != nil {
			var le *LimitError
			if errors.As(err, &le) {
				return err
			}
			continue
		}
		for i, n := range offs {
			if _, ok := r.xref[n]; !ok {
				if len(r.xref) >= r.lim.MaxObjects {
					return &LimitError{What: fmt.Sprintf("more than %d objects", r.lim.MaxObjects)}
				}
				r.xref[n] = entry{kind: 2, off: num, idx: i}
			}
		}
	}
	if r.trailer == nil {
		// No trailer: the catalog is found by its type.
		for num := range r.xref {
			if d, err := r.dictOf(ref{num, 0}); err == nil && d["Type"] == name("Catalog") {
				r.trailer = dict{"Root": ref{num, 0}}
				break
			}
		}
	}
	if r.trailer == nil {
		return errors.New("no trailer and no document catalog")
	}
	return nil
}

func (r *reader) parser(off int) *parser {
	p := &parser{lexer: lexer{b: r.b, pos: off}, maxDepth: r.lim.MaxDepth, endstream: r.nextEndstream}
	p.length = func(v any) (int64, bool) {
		v, err := r.resolve(v, 0)
		n, ok := v.(int64)
		return n, err == nil && ok
	}
	return p
}

// resolve follows a reference to its object; other values are returned
// as they are.
func (r *reader) resolve(v any, depth int) (any, error) {
	rf, ok := v.(ref)
	if !ok {
		return v, nil
	}
	if depth > r.lim.MaxDepth {
		return nil, &LimitError{What: fmt.Sprintf("a chain of more than %d references", r.lim.MaxDepth)}
	}
	if o, ok := r.cache[rf.num]; ok {
		return r.resolve(o, depth+1)
	}
	if r.busy[rf.num] {
		return nil, fmt.Errorf("object %d refers to itself", rf.num)
	}
	e, ok := r.xref[rf.num]
	if !ok || e.kind == 0 {
		return nil, nil // a missing object is null
	}
	// Reading an object can read others (the /Length of a stream, an
	// object stream): their nesting is bounded like that of references.
	if len(r.busy) >= r.lim.MaxDepth {
		return nil, &LimitError{What: fmt.Sprintf("objects that need more than %d others to be read", r.lim.MaxDepth)}
	}
	r.busy[rf.num] = true
	defer delete(r.busy, rf.num)
	var o any
	var err error
	switch e.kind {
	case 1:
		if e.off < 0 || e.off >= len(r.b) {
			return nil, fmt.Errorf("object %d out of the file", rf.num)
		}
		o, err = r.parser(e.off).object(rf.num)
		if err != nil && !e.inScan {
			// A wrong offset in the cross-reference: the object is
			// looked for where a scan of the file finds it.
			if off, ok := r.scanned()[rf.num]; ok && off != e.off {
				o, err = r.parser(off).object(rf.num)
			}
		}
	case 2:
		o, err = r.inStream(e.off, e.idx, rf.num)
	}
	if err != nil {
		return nil, err
	}
	r.cache[rf.num] = o
	return r.resolve(o, depth+1)
}

// scanned returns the offsets of the objects found by a scan of the
// file, the last definition of each number; found once, for at most
// MaxObjects objects.
func (r *reader) scanned() map[int]int {
	if r.offsets == nil {
		r.offsets = map[int]int{}
		for _, m := range objRe.FindAllSubmatchIndex(r.b, r.lim.MaxObjects) {
			num, _ := strconv.Atoi(string(r.b[m[2]:m[3]]))
			r.offsets[num] = m[2]
		}
	}
	return r.offsets
}

// objStream decodes an object stream and returns the numbers of its
// objects.
func (r *reader) objStream(num int) ([]int, error) {
	if nums, ok := r.objstm[num]; ok {
		return nums, nil
	}
	v, err := r.resolve(ref{num, 0}, 0)
	if err != nil {
		return nil, err
	}
	s, ok := v.(*stream)
	if !ok || s.dict["Type"] != name("ObjStm") {
		return nil, fmt.Errorf("object %d is no object stream", num)
	}
	data, err := r.decode(s)
	if err != nil {
		return nil, err
	}
	n, _ := s.dict["N"].(int64)
	first, _ := s.dict["First"].(int64)
	if n < 0 || n > int64(r.lim.MaxObjects) || first < 0 || first > int64(len(data)) {
		return nil, fmt.Errorf("bad object stream %d", num)
	}
	p := &parser{lexer: lexer{b: data[:first]}, maxDepth: r.lim.MaxDepth}
	var nums, offs []int
	for i := int64(0); i < n; i++ {
		a, err1 := p.token()
		b, err2 := p.token()
		ai, ok1 := a.(int64)
		bi, ok2 := b.(int64)
		if err1 != nil || err2 != nil || !ok1 || !ok2 || bi < 0 || first+bi > int64(len(data)) {
			break
		}
		nums = append(nums, int(ai))
		offs = append(offs, int(first+bi))
	}
	r.objstm[num] = nums
	r.stmData[num] = data
	// The offsets are kept with the data, in the same order as nums.
	r.objstm[-num-1] = offs
	return nums, nil
}

// inStream reads object idx of object stream stm.
func (r *reader) inStream(stm, idx, num int) (any, error) {
	if e, ok := r.xref[stm]; ok && e.kind == 2 {
		return nil, fmt.Errorf("object stream %d is itself in an object stream", stm)
	}
	nums, err := r.objStream(stm)
	if err != nil {
		return nil, err
	}
	offs := r.objstm[-stm-1]
	if idx < 0 || idx >= len(nums) || nums[idx] != num {
		// The index is wrong: look the object up by its number.
		idx = -1
		for i, n := range nums {
			if n == num {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("object %d not in object stream %d", num, stm)
		}
	}
	p := &parser{lexer: lexer{b: r.stmData[stm], pos: offs[idx]}, maxDepth: r.lim.MaxDepth}
	return p.value(0)
}

func (r *reader) dictOf(v any) (dict, error) {
	o, err := r.resolve(v, 0)
	if err != nil {
		return nil, err
	}
	switch t := o.(type) {
	case dict:
		return t, nil
	case *stream:
		return t.dict, nil
	}
	return nil, nil
}

// decode returns the decoded data of a stream.
func (r *reader) decode(s *stream) ([]byte, error) {
	f, err := r.resolve(s.dict["Filter"], 0)
	if err != nil {
		return nil, err
	}
	parms, err := r.resolve(s.dict["DecodeParms"], 0)
	if err != nil {
		return nil, err
	}
	var filters []any
	var params []any
	switch t := f.(type) {
	case nil:
	case name:
		filters, params = []any{t}, []any{parms}
	case array:
		filters = t
		if pa, ok := parms.(array); ok {
			params = pa
		}
	default:
		return nil, errors.New("bad /Filter")
	}
	data := s.raw
	for i, fv := range filters {
		fn, _ := r.resolve(fv, 0)
		var pd dict
		if i < len(params) {
			pd, _ = r.dictOf(params[i])
		}
		switch fn {
		case name("FlateDecode"), name("Fl"):
			if data, err = r.inflate(data); err != nil {
				return nil, err
			}
			if data, err = unpredict(data, pd, r.lim.MaxStream); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unsupported filter %v", fn)
		}
	}
	if len(filters) == 0 {
		if err := r.charge(int64(len(data))); err != nil {
			return nil, err
		}
	}
	return data, nil
}

// charge counts n decoded bytes against the limits.
func (r *reader) charge(n int64) error {
	if n > r.lim.MaxStream {
		return &LimitError{What: fmt.Sprintf("a stream of more than %d bytes", r.lim.MaxStream)}
	}
	r.decoded += n
	if r.decoded > r.lim.MaxTotal {
		return &LimitError{What: fmt.Sprintf("more than %d bytes decoded", r.lim.MaxTotal)}
	}
	return nil
}

// inflate decompresses FlateDecode within the limits.
func (r *reader) inflate(data []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("FlateDecode: %v", err)
	}
	room := min(r.lim.MaxStream, r.lim.MaxTotal-r.decoded)
	out, err := io.ReadAll(io.LimitReader(zr, room+1))
	if int64(len(out)) > room {
		return nil, &LimitError{What: fmt.Sprintf("a stream that inflates to more than %d bytes", room)}
	}
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("FlateDecode: %v", err)
	}
	// A truncated stream (no checksum) keeps what was inflated, as
	// readers of PDF do.
	if err := r.charge(int64(len(out))); err != nil {
		return nil, err
	}
	return out, nil
}

// unpredict undoes a PNG predictor of /DecodeParms.
func unpredict(data []byte, pd dict, maxOut int64) ([]byte, error) {
	if pd == nil {
		return data, nil
	}
	pred, _ := pd["Predictor"].(int64)
	if pred <= 1 {
		return data, nil
	}
	if pred < 10 {
		return nil, fmt.Errorf("unsupported predictor %d", pred)
	}
	geti := func(k name, def int64) int64 {
		if v, ok := pd[k].(int64); ok {
			return v
		}
		return def
	}
	colors, bpc, cols := geti("Colors", 1), geti("BitsPerComponent", 8), geti("Columns", 1)
	if colors < 1 || colors > 32 || bpc < 1 || bpc > 16 || cols < 1 || cols > 1<<20 {
		return nil, errors.New("bad predictor parameters")
	}
	bpp := int(max(1, colors*bpc/8))
	rowLen := int((colors*bpc*cols + 7) / 8)
	if rows := int64(len(data)/(rowLen+1) + 1); rows*int64(rowLen) > maxOut {
		return nil, &LimitError{What: fmt.Sprintf("a stream of more than %d bytes", maxOut)}
	}
	out := make([]byte, 0, len(data))
	prev := make([]byte, rowLen)
	for pos := 0; pos+1 <= len(data); pos += rowLen + 1 {
		ft := data[pos]
		row := make([]byte, rowLen)
		copy(row, data[pos+1:min(len(data), pos+1+rowLen)])
		for i := range row {
			var a, b, c int
			if i >= bpp {
				a = int(row[i-bpp])
				c = int(prev[i-bpp])
			}
			b = int(prev[i])
			switch ft {
			case 0:
			case 1:
				row[i] += byte(a)
			case 2:
				row[i] += byte(b)
			case 3:
				row[i] += byte((a + b) / 2)
			case 4:
				p := a + b - c
				pa, pb, pc := abs(p-a), abs(p-b), abs(p-c)
				switch {
				case pa <= pb && pa <= pc:
					row[i] += byte(a)
				case pb <= pc:
					row[i] += byte(b)
				default:
					row[i] += byte(c)
				}
			default:
				return nil, fmt.Errorf("bad PNG filter type %d", ft)
			}
		}
		out = append(out, row...)
		prev = row
	}
	return out, nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// textString decodes a PDF text string: UTF-16 with a byte order mark,
// UTF-8 with one (PDF 2.0), else PDFDocEncoding, read as Latin-1.
func textString(b []byte) string {
	switch {
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		}
		return string(utf16.Decode(u))
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
		return string(utf16.Decode(u))
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		return string(b[3:])
	}
	rs := make([]rune, len(b))
	for i, c := range b {
		rs[i] = rune(c)
	}
	return string(rs)
}

// files collects the embedded files of the name tree EmbeddedFiles and of
// the array AF of the catalog.
func (r *reader) files(root dict, doc *Document) error {
	type spec struct {
		key any // the reference, or the position, identifying it
		d   dict
	}
	var specs []spec
	index := map[any]int{}
	addSpec := func(v any, key any, inAF bool) error {
		d, err := r.dictOf(v)
		if err != nil {
			var le *LimitError
			if errors.As(err, &le) {
				return err
			}
			return nil
		}
		if d == nil {
			return nil
		}
		if rf, ok := v.(ref); ok {
			key = rf
		}
		i, ok := index[key]
		if !ok {
			if len(specs) >= r.lim.MaxObjects {
				return &LimitError{What: "too many embedded files"}
			}
			i = len(specs)
			index[key] = i
			specs = append(specs, spec{key: key, d: d})
			doc.Files = append(doc.Files, File{})
		}
		if inAF {
			doc.Files[i].InAF = true
		} else {
			doc.Files[i].InNames = true
		}
		return nil
	}
	// The name tree.
	if names, err := r.dictOf(root["Names"]); err == nil && names != nil {
		seen := map[ref]bool{}
		n := 0
		var walk func(v any, depth int) error
		walk = func(v any, depth int) error {
			if depth > r.lim.MaxDepth {
				return &LimitError{What: fmt.Sprintf("a name tree deeper than %d", r.lim.MaxDepth)}
			}
			if rf, ok := v.(ref); ok {
				if seen[rf] {
					return nil
				}
				seen[rf] = true
			}
			node, err := r.dictOf(v)
			if err != nil || node == nil {
				var le *LimitError
				if errors.As(err, &le) {
					return err
				}
				return nil
			}
			if kv, err := r.resolve(node["Names"], 0); err == nil {
				if a, ok := kv.(array); ok {
					for i := 1; i < len(a); i += 2 {
						n++
						if err := addSpec(a[i], fmt.Sprintf("names-%d", n), false); err != nil {
							return err
						}
					}
				}
			}
			if kv, err := r.resolve(node["Kids"], 0); err == nil {
				if a, ok := kv.(array); ok {
					for _, k := range a {
						if err := walk(k, depth+1); err != nil {
							return err
						}
					}
				}
			}
			return nil
		}
		if err := walk(names["EmbeddedFiles"], 0); err != nil {
			return err
		}
	} else if err != nil {
		var le *LimitError
		if errors.As(err, &le) {
			return err
		}
	}
	// The associated files of the document.
	if af, err := r.resolve(root["AF"], 0); err == nil {
		if a, ok := af.(array); ok {
			for i, v := range a {
				if err := addSpec(v, fmt.Sprintf("af-%d", i), true); err != nil {
					return err
				}
			}
		}
	}
	for i, s := range specs {
		f := &doc.Files[i]
		nm := s.d["UF"]
		if nm == nil {
			nm = s.d["F"]
		}
		if t, err := r.resolve(nm, 0); err == nil {
			if t, ok := t.(text); ok {
				f.Name = textString(t)
			}
		}
		if rel, err := r.resolve(s.d["AFRelationship"], 0); err == nil {
			if n, ok := rel.(name); ok {
				f.AFRelationship = string(n)
			}
		}
		ef, err := r.dictOf(s.d["EF"])
		if err != nil || ef == nil {
			f.Err = errors.New("the file specification embeds no file (no /EF)")
			continue
		}
		sv := ef["UF"]
		if sv == nil {
			sv = ef["F"]
		}
		o, err := r.resolve(sv, 0)
		if err != nil {
			var le *LimitError
			if errors.As(err, &le) {
				return err
			}
			f.Err = err
			continue
		}
		st, ok := o.(*stream)
		if !ok {
			f.Err = errors.New("the embedded file is no stream")
			continue
		}
		if n, ok := st.dict["Subtype"].(name); ok {
			f.Subtype = string(n)
		}
		f.Data, f.Err = r.decode(st)
		var le *LimitError
		if errors.As(f.Err, &le) {
			return f.Err
		}
	}
	return nil
}

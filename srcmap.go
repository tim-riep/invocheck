package invocheck

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// The mapping writes the path of the element of the syntax every element of
// the BillingDocument comes from as a processing instruction right before
// it: <?src /Invoice[1]/cac:InvoiceLine[2]?>. sourcePaths reads them, so
// that an error of the schema can be shown at its place in the original
// document.

const srcTarget = "src"

// sourcePaths maps the path of every element of a BillingDocument, by local
// names (/BillingDocument[1]/Line[2]), to the path in the original document
// given by the processing instruction before it.
func sourcePaths(doc []byte) map[string]string {
	out := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(doc))
	type frame struct {
		path   string
		counts map[string]int
	}
	stack := []frame{{counts: map[string]int{}}}
	pending := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		switch tok := tok.(type) {
		case xml.ProcInst:
			if tok.Target == srcTarget {
				pending = strings.TrimSpace(string(tok.Inst))
			}
		case xml.StartElement:
			top := &stack[len(stack)-1]
			top.counts[tok.Name.Local]++
			p := top.path + "/" + tok.Name.Local + "[" + strconv.Itoa(top.counts[tok.Name.Local]) + "]"
			if pending != "" {
				out[p] = pending
				pending = ""
			}
			stack = append(stack, frame{path: p, counts: map[string]int{}})
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			pending = ""
		case xml.CharData:
			if len(bytes.TrimSpace(tok)) > 0 {
				pending = ""
			}
		}
	}
}

// sourcePath returns the path in the original document of the element at
// loc in the BillingDocument, or of its nearest ancestor that has one.
func sourcePath(paths map[string]string, loc string) string {
	for p := normPath(loc); p != ""; p = p[:strings.LastIndex(p, "/")] {
		if s, ok := paths[p]; ok {
			return s
		}
	}
	return ""
}

var srcInstruction = regexp.MustCompile(`<\?` + srcTarget + `\s[^?]*\?>`)

// withoutSourcePaths removes the processing instructions of the source
// paths from a BillingDocument.
// It scans for the instructions rather than running srcInstruction, which
// took a twentieth of a check of a small invoice; the result is the same
// (FuzzWithoutSourcePaths).
func withoutSourcePaths(doc []byte) []byte {
	const open = "<?" + srcTarget
	i := bytes.Index(doc, []byte(open))
	if i < 0 {
		return doc
	}
	out := make([]byte, 0, len(doc))
	for i >= 0 {
		end := sourcePathEnd(doc, i+len(open))
		if end < 0 {
			// Not an instruction of ours: keep its first byte, look again
			// after it.
			out = append(out, doc[:i+1]...)
			doc = doc[i+1:]
		} else {
			out = append(out, doc[:i]...)
			doc = doc[end:]
		}
		i = bytes.Index(doc, []byte(open))
	}
	return append(out, doc...)
}

// sourcePathEnd returns the end of a source path instruction whose target
// ends before doc[at]: a white space, then anything but '?' up to "?>"; -1
// if there is none.
func sourcePathEnd(doc []byte, at int) int {
	if at >= len(doc) {
		return -1
	}
	switch doc[at] {
	case ' ', '\t', '\n', '\r', '\f':
	default:
		return -1
	}
	q := bytes.IndexByte(doc[at+1:], '?')
	if q < 0 {
		return -1
	}
	q += at + 1
	if q+1 < len(doc) && doc[q+1] == '>' {
		return q + 2
	}
	return -1
}

// position is a place in a file, 1-based.
type position struct{ line, col int }

// elementPositions maps the path of every element of a document, with the
// prefixes as written (/Invoice[1]/cac:InvoiceLine[2]), to the place of its
// start tag. The paths have the form of the source paths of the mapping and
// of the locations of the syntax checks.
func elementPositions(doc []byte) map[string]position {
	out := map[string]position{}
	dec := xml.NewDecoder(bytes.NewReader(doc))
	dec.CharsetReader = charsetReader
	type frame struct {
		path   string
		counts map[string]int
	}
	stack := []frame{{counts: map[string]int{}}}
	offset := int64(0)
	pos := positioner{doc: doc, line: 1}
	for {
		offset = dec.InputOffset()
		tok, err := dec.RawToken()
		if err == io.EOF || err != nil {
			return out
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			name := tok.Name.Local
			if tok.Name.Space != "" {
				name = tok.Name.Space + ":" + name
			}
			top := &stack[len(stack)-1]
			top.counts[name]++
			p := top.path + "/" + name + "[" + strconv.Itoa(top.counts[name]) + "]"
			out[p] = pos.at(offset)
			stack = append(stack, frame{path: p, counts: map[string]int{}})
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		}
	}
}

// prefixedPaths maps the paths of the elements of doc without prefixes,
// /CrossIndustryInvoice[1]/ExchangedDocument[1], as schema validation
// reports them, to the paths with prefixes of elementPositions.
func prefixedPaths(doc []byte) map[string]string {
	out := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(doc))
	dec.CharsetReader = charsetReader
	type frame struct {
		bare, path string
		bares      map[string]int
		counts     map[string]int
	}
	stack := []frame{{bares: map[string]int{}, counts: map[string]int{}}}
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return out
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			name := tok.Name.Local
			if tok.Name.Space != "" {
				name = tok.Name.Space + ":" + name
			}
			top := &stack[len(stack)-1]
			top.counts[name]++
			top.bares[tok.Name.Local]++
			p := top.path + "/" + name + "[" + strconv.Itoa(top.counts[name]) + "]"
			b := top.bare + "/" + tok.Name.Local + "[" + strconv.Itoa(top.bares[tok.Name.Local]) + "]"
			out[b] = p
			stack = append(stack, frame{bare: b, path: p, bares: map[string]int{}, counts: map[string]int{}})
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		}
	}
}

// positionAt returns line and column of a byte offset.
// positioner finds the positions of increasing offsets in doc, counting
// the lines only from the previous offset on, so that all elements of a
// large document are placed in linear time.
type positioner struct {
	doc       []byte
	offset    int // the offset of the previous call
	line      int // its line
	lineStart int // the offset of the first byte of that line
}

// at is positionAt(p.doc, offset) for an offset not before that of the
// previous call.
func (p *positioner) at(offset int64) position {
	o := int(min(offset, int64(len(p.doc))))
	if o < p.offset {
		return positionAt(p.doc, offset)
	}
	for {
		i := bytes.IndexByte(p.doc[p.offset:o], '\n')
		if i < 0 {
			break
		}
		p.line++
		p.offset += i + 1
		p.lineStart = p.offset
	}
	p.offset = o
	return position{p.line, o - p.lineStart + 1}
}

// positionAt is the line and column (in bytes, both from 1) of offset in
// doc.
func positionAt(doc []byte, offset int64) position {
	if offset > int64(len(doc)) {
		offset = int64(len(doc))
	}
	before := doc[:offset]
	line := bytes.Count(before, []byte("\n")) + 1
	col := int(offset) - bytes.LastIndexByte(before, '\n')
	return position{line, col}
}

// placeInSource moves the findings of the schema from the BillingDocument to
// the original document: Location becomes the path there, with its line and
// column, and BillingLocation keeps the path in the BillingDocument.
//
// A finding that has no value at its location, as the rules about the
// whole document, but is about a business term with exactly one value (see
// targetByTerms), is placed at that value. values are the values of the
// view of the invoice. If source is a BillingDocument itself, isBilling is
// true and only that placing happens.
func placeInSource(fs []Finding, billing, source []byte, values []valueTag, isBilling bool) {
	var paths map[string]string
	if !isBilling {
		paths = sourcePaths(billing)
	}
	var positions map[string]position
	for i := range fs {
		f := &fs[i]
		if !onBilling(f.Source) || f.Location == "" {
			continue
		}
		f.BillingLocation = f.Location
		at := f.BillingLocation
		if targetByPath(*f, values) == nil {
			if v := targetByTerms(*f, values); v != nil {
				at = v.path
			}
		}
		src := at
		if !isBilling {
			src = sourcePath(paths, at)
		}
		if src == "" || (isBilling && src == f.Location) {
			continue
		}
		if positions == nil {
			positions = elementPositions(source)
		}
		f.Location = src
		if p, ok := positions[src]; ok {
			f.Line, f.Col = p.line, p.col
		} else if !isBilling {
			f.Line, f.Col = 0, 0
		}
	}
}

// invertPaths turns the source paths of a BillingDocument around: it
// returns a function from a path of the source to the BillingDocument path
// of the element that comes from it, or from its nearest ancestor. Where
// several elements come from one, the shortest path wins, the enclosing
// element.
func invertPaths(paths map[string]string) func(string) string {
	inv := map[string]string{}
	for b, s := range paths {
		if old, ok := inv[s]; !ok || len(b) < len(old) || (len(b) == len(old) && b < old) {
			inv[s] = b
		}
	}
	return func(loc string) string {
		for p := loc; p != ""; p = p[:strings.LastIndex(p, "/")] {
			if b, ok := inv[p]; ok {
				return b
			}
		}
		return ""
	}
}

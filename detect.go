package invocheck

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"

	"golang.org/x/text/encoding/ianaindex"
)

// Namespaces of the root elements.
const (
	nsUBLInvoice    = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
	nsUBLCreditNote = "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"
	nsCII           = "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
	nsBilling       = "https://xsd.riep-tech.de/electronic-invoicing/europe"
)

var roots = map[xml.Name]Format{
	{Space: nsUBLInvoice, Local: "Invoice"}:       UBLInvoice,
	{Space: nsUBLCreditNote, Local: "CreditNote"}: UBLCreditNote,
	{Space: nsCII, Local: "CrossIndustryInvoice"}: CII,
	{Space: nsBilling, Local: "BillingDocument"}:  BillingDocument,
}

// charsetReader decodes documents in other encodings than UTF-8.
func charsetReader(label string, r io.Reader) (io.Reader, error) {
	enc, err := ianaindex.IANA.Encoding(label)
	if err != nil || enc == nil {
		return nil, fmt.Errorf("unsupported encoding %q", label)
	}
	return enc.NewDecoder().Reader(r), nil
}

// inputError is a problem of the input that stops the check before the
// mapping. It becomes a finding of SourceInput.
type inputError struct {
	key       string // message key
	args      []any
	line, col int
}

// maxNesting is the deepest nesting of elements read: the limit of the
// XSLT engine, which stops beyond it anyway. encoding/xml keeps a record
// of every open element, so without the limit a document of nothing but
// start tags would take many times its size in memory before the engine
// sees it.
const maxNesting = 10000

// detect reads the whole document, makes sure it is well-formed, not
// nested deeper than maxNesting and, if maxNodes is positive, of at most
// maxNodes nodes, and returns its format by the name of the root element.
func detect(data []byte, maxNodes int) (Format, *inputError) {
	if len(bytes.TrimSpace(data)) == 0 {
		return Unknown, &inputError{key: "empty"}
	}
	if line, ok := attrsWithin(data, maxAttrs); !ok {
		return Unknown, &inputError{key: "toomanyattrs", args: []any{line, maxAttrs}, line: line}
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = charsetReader
	format := Unknown
	var root xml.Name
	seenRoot := false
	depth, nodes := 0, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			line, _ := dec.InputPos()
			text := err.Error()
			var se *xml.SyntaxError
			if errors.As(err, &se) {
				line, text = se.Line, se.Msg
			}
			return Unknown, &inputError{key: "malformed", args: []any{line, text}, line: line}
		}
		if _, end := tok.(xml.EndElement); !end {
			nodes++
			if t, ok := tok.(xml.StartElement); ok {
				nodes += len(t.Attr)
			}
			if maxNodes > 0 && nodes > maxNodes {
				line, _ := dec.InputPos()
				return Unknown, &inputError{key: "toomany", args: []any{line, maxNodes}, line: line}
			}
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth++; depth > maxNesting {
				line, _ := dec.InputPos()
				return Unknown, &inputError{key: "toodeep", args: []any{line, maxNesting}, line: line}
			}
			if !seenRoot {
				seenRoot = true
				root = t.Name
				format = roots[t.Name]
			}
		case xml.EndElement:
			depth--
		}
	}
	if !seenRoot {
		return Unknown, &inputError{key: "noroot"}
	}
	if format == Unknown {
		name := root.Local
		if root.Space != "" {
			name = "{" + root.Space + "}" + root.Local
		}
		return Unknown, &inputError{key: "unknownroot", args: []any{name}}
	}
	return format, nil
}

// maxAttrs is the most attributes of one element. encoding/xml reads a
// start tag with all its attributes at once, about a hundred bytes of
// memory for each, so the count of nodes cannot stop a start tag of
// millions of attributes before it is in memory.
const maxAttrs = 10000

// attrsWithin reports whether no start tag of data has more than max
// attributes, and else the line of the first that has. It counts the
// equals signs outside quotes in the start tags of the raw bytes, skipping
// comments, CDATA sections, processing instructions and declarations, so
// it needs no memory. Input in UTF-16 or UTF-32 (a zero byte among the
// first four) is not scanned: its bytes are no characters.
func attrsWithin(data []byte, max int) (int, bool) {
	if bytes.IndexByte(data[:min(4, len(data))], 0) >= 0 {
		return 0, true
	}
	line := 1
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c == '\n' {
			line++
			continue
		}
		if c != '<' || i+1 == len(data) {
			continue
		}
		rest := data[i+1:]
		var end []byte // the end of a construct that is skipped
		switch {
		case bytes.HasPrefix(rest, []byte("!--")):
			end = []byte("-->")
		case bytes.HasPrefix(rest, []byte("![CDATA[")):
			end = []byte("]]>")
		case rest[0] == '?':
			end = []byte("?>")
		case rest[0] == '/':
			end = []byte(">")
		case rest[0] == '!':
			// A declaration (DOCTYPE) as encoding/xml reads it: up to the
			// > that closes it outside quotes, nested declarations and
			// comments of an internal subset included.
			j, ok := declEnd(rest)
			if !ok {
				return line, true // not well-formed: the decoder says so
			}
			line += bytes.Count(rest[:j], []byte("\n"))
			i += j
			continue
		}
		if end != nil {
			j := bytes.Index(rest, end)
			if j < 0 {
				return line, true // not well-formed: the decoder says so
			}
			line += bytes.Count(rest[:j], []byte("\n"))
			i += j + len(end)
			continue
		}
		// A start tag: up to the first > outside quotes.
		n, quote, start := 0, byte(0), line
		for i++; i < len(data); i++ {
			c := data[i]
			switch {
			case c == '\n':
				line++
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '=':
				if n++; n > max {
					return start, false
				}
			}
			if c == '>' && quote == 0 {
				break
			}
		}
	}
	return line, true
}

// declEnd returns the index of the > that ends the declaration at the
// start of rest ("!DOCTYPE ..." after its <), the way encoding/xml finds
// it: quotes are skipped, < and > nest, and comments are skipped whole.
func declEnd(rest []byte) (int, bool) {
	depth, quote := 1, byte(0)
	for j := 1; j < len(rest); j++ {
		c := rest[j]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '<' && bytes.HasPrefix(rest[j:], []byte("<!--")):
			k := bytes.Index(rest[j+4:], []byte("-->"))
			if k < 0 {
				return 0, false
			}
			j += 4 + k + 2
		case c == '<':
			depth++
		case c == '>':
			if depth--; depth == 0 {
				return j, true
			}
		}
	}
	return 0, false
}

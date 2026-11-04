package invocheck

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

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
	// The XSLT engine reads a DTD by the text: it looks for a DOCTYPE
	// anywhere in the raw input, in a comment or a CDATA section of the
	// body too, adds the defaults of its ATTLISTs to every element they
	// name and splices entities that hold markup into the text, in a
	// CDATA section too, where encoding/xml never sees the reference.
	// Either makes millions of nodes the count below never sees from a
	// few kilobytes, so any DOCTYPE is refused; no e-invoice has one.
	// Outside markup a < is always escaped, so no invoice text is hit.
	if i := bytes.Index(data, []byte("<!DOCTYPE")); i >= 0 {
		line := 1 + bytes.Count(data[:i], []byte("\n"))
		return Unknown, &inputError{key: "doctype", args: []any{line}, line: line}
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	// The raw scan reads the bytes as ASCII. A declared encoding that is
	// not ASCII compatible (EBCDIC: < is 0x4C) hides its start tags from
	// it, so the decoded characters are scanned too, as the decoder reads
	// them.
	dec.CharsetReader = func(label string, r io.Reader) (io.Reader, error) {
		cr, err := charsetReader(label, r)
		if err != nil {
			return nil, err
		}
		line, _ := dec.InputPos()
		return &attrScanner{r: cr, max: maxAttrs, line: line}, nil
	}
	format := Unknown
	var root xml.Name
	seenRoot := false
	depth, nodes := 0, 0
	// The namespace declarations in scope, those of each open element,
	// and the bindings the engine copies: it copies the bindings in
	// scope for every element that declares one.
	bound := map[string]int{} // prefix ("" the default) -> declarations open
	nsCopies := 0
	var declared [][]string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		var many *tooManyAttrs
		if errors.As(err, &many) {
			return Unknown, &inputError{key: "toomanyattrs", args: []any{many.line, maxAttrs}, line: many.line}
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
			var prefixes []string
			for _, a := range t.Attr {
				switch {
				case a.Name.Space == "xmlns":
					prefixes = append(prefixes, a.Name.Local)
				case a.Name.Space == "" && a.Name.Local == "xmlns":
					prefixes = append(prefixes, "")
				}
			}
			if len(prefixes) > 0 {
				for _, p := range prefixes {
					bound[p]++
				}
				if nsCopies += len(bound); nsCopies > maxNSCopies {
					line, _ := dec.InputPos()
					return Unknown, &inputError{key: "toomanyns", args: []any{line}, line: line}
				}
			}
			declared = append(declared, prefixes)
			if !seenRoot {
				seenRoot = true
				root = t.Name
				format = roots[t.Name]
			}
		case xml.EndElement:
			depth--
			if k := len(declared) - 1; k >= 0 {
				for _, p := range declared[k] {
					if bound[p]--; bound[p] == 0 {
						delete(bound, p)
					}
				}
				declared = declared[:k]
			}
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

// maxNSCopies is the most namespace bindings the XSLT engine may copy
// while it reads an input: it copies the bindings in scope (one per
// prefix) for every element that declares a namespace, so 9000 prefixes
// on the root and 20,000 children with one more each, 460 KB, were 180
// million copies, 48 GB of allocations in a minute. An invoice that
// declares its ten prefixes again on each of half a million elements
// copies 5 million.
const maxNSCopies = 8_000_000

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
	// encoding/xml takes the first byte after the ! as it is: a quote
	// there opens nothing.
	for j := 2; j < len(rest); j++ {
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

// tooManyAttrs is the error of an attrScanner: the start tag at line has
// more attributes than allowed.
type tooManyAttrs struct{ line int }

func (e *tooManyAttrs) Error() string {
	return fmt.Sprintf("a start tag at line %d has too many attributes", e.line)
}

// attrScanner passes the decoded characters of a document through and
// fails with a *tooManyAttrs once a start tag has more than max
// attributes. It counts like attrsWithin, but as a stream: the state of
// the scan is kept across reads.
type attrScanner struct {
	r    io.Reader
	max  int
	line int // the line of the next byte
	err  error

	state   int    // one of the scan* states
	pending []byte // after <!: the bytes read so far, to tell a comment or CDATA
	end     string // scanSkip: the end of the construct
	matched int    // scanSkip: how much of end is matched
	n       int    // scanTag: the attributes so far
	quote   byte   // scanTag: the open quote, or 0
	start   int    // scanTag: the line of the tag
	depth   int    // scanDecl: the open < inside the declaration
	cm      int    // scanDecl: how much of <!-- is read
}

const (
	scanText        = iota
	scanLT          // after <
	scanBang        // after <!
	scanSkip        // in a comment, CDATA section, processing instruction, declaration or end tag
	scanTag         // in a start tag
	scanDecl        // in a declaration (<!DOCTYPE ...>)
	scanDeclComment // in a comment inside a declaration
)

func (s *attrScanner) Read(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	n, err := s.r.Read(p)
	for _, c := range p[:n] {
		if !s.scan(c) {
			s.err = &tooManyAttrs{line: s.start}
			return 0, s.err
		}
	}
	return n, err
}

// scan takes one byte and reports false if the start tag it is in has
// too many attributes.
func (s *attrScanner) scan(c byte) bool {
	if c == '\n' {
		s.line++
	}
	switch s.state {
	case scanText:
		if c == '<' {
			s.state = scanLT
		}
	case scanLT:
		switch c {
		case '?':
			s.skip("?>")
		case '/':
			s.skip(">")
		case '!':
			s.state, s.pending = scanBang, append(s.pending[:0], c)
		default:
			s.state, s.n, s.quote, s.start = scanTag, 0, 0, s.line
		}
	case scanBang:
		s.pending = append(s.pending, c)
		switch p := string(s.pending); {
		case p == "!--":
			s.skip("-->")
		case p == "![CDATA[":
			s.skip("]]>")
		case strings.HasPrefix("!--", p) || strings.HasPrefix("![CDATA[", p):
		default:
			// A declaration (DOCTYPE), read like declEnd. encoding/xml
			// takes the first byte after the ! as it is, a quote too.
			s.state, s.depth, s.quote, s.cm = scanDecl, 0, 0, 0
		}
	case scanDecl:
		s.decl(c)
	case scanDeclComment:
		s.matched = advance("-->", s.matched, c)
		if s.matched == len("-->") {
			s.state = scanDecl
		}
	case scanSkip:
		s.matched = advance(s.end, s.matched, c)
		if s.matched == len(s.end) {
			s.state = scanText
		}
	case scanTag:
		switch {
		case s.quote != 0:
			if c == s.quote {
				s.quote = 0
			}
		case c == '"' || c == '\'':
			s.quote = c
		case c == '=':
			if s.n++; s.n > s.max {
				return false
			}
		case c == '>':
			s.state = scanText
		}
	}
	return true
}

// decl takes one byte of a declaration as encoding/xml reads it: quoted
// brackets do not count, < and > nest, and comments are skipped whole.
func (s *attrScanner) decl(c byte) {
	if s.cm > 0 {
		if c == "<!--"[s.cm] {
			if s.cm++; s.cm == len("<!--") {
				// No nesting <, a comment.
				s.cm, s.depth, s.state, s.matched = 0, s.depth-1, scanDeclComment, 0
			}
			return
		}
		s.cm = 0 // and c counts as itself
	}
	switch {
	case s.quote != 0:
		if c == s.quote {
			s.quote = 0
		}
	case c == '"' || c == '\'':
		s.quote = c
	case c == '>':
		if s.depth == 0 {
			s.state = scanText
		}
		s.depth--
	case c == '<':
		s.depth++
		s.cm = 1
	}
}

func (s *attrScanner) skip(end string) {
	s.state, s.end, s.matched = scanSkip, end, 0
}

// advance returns how much of end is matched after c, if matched bytes
// were matched before it: the longest prefix of end that ends the input.
func advance(end string, matched int, c byte) int {
	for k := matched + 1; k > 0; k-- {
		// end[:k] must be a suffix of end[:matched]+c.
		if end[k-1] == c && end[:k-1] == end[matched-k+1:matched] {
			return k
		}
	}
	return 0
}

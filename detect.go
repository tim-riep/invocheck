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

// detect reads the whole document, makes sure it is well-formed and not
// nested deeper than maxNesting, and returns its format by the name of the
// root element.
func detect(data []byte) (Format, *inputError) {
	if len(bytes.TrimSpace(data)) == 0 {
		return Unknown, &inputError{key: "empty"}
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = charsetReader
	format := Unknown
	var root xml.Name
	seenRoot := false
	depth := 0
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

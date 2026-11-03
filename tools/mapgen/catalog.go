package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/tim-riep/go-xslt/engine"
	"github.com/tim-riep/go-xslt/xsd"
)

// The generator does not read schema files itself. It gets a catalog with the
// facts it needs, taken from the schemas compiled by the go-xslt XSD API:
//
//	<syntax>
//	  <root name="Invoice" type="inv:InvoiceType"/>
//	  <type name="cac:PartyType">
//	    <child name="cbc:WebsiteURI" type="cbc:WebsiteURIType" min="0" max="1"/> ...   in schema order
//	  </type>
//	  <type name="cbc:AmountType" required="currencyID"/>   a value type with required attributes
//	</syntax>
//	<ours root="BillingDocumentType">
//	  <type name="SellerType">
//	    <child name="en:Name" type="TextType" min="1" max="1"/> ...
//	    <attribute name="schemeID"/> ...
//	  </type>
//	</ours>
//
// The syntax catalog is keyed by type, not by element name: in UN/CEFACT CII
// the same element name stands for different types in different places, for
// example ram:ID. max is "unbounded" or a number. A child inside a repeating
// group counts with the product of the bounds.

const nsEN = "https://xsd.riep-tech.de/electronic-invoicing/europe"

// header is the part of the mapping table that describes the syntax.
type header struct {
	XMLName    xml.Name    `xml:"mapping"`
	Syntax     string      `xml:"syntax,attr"`
	Namespaces []namespace `xml:"namespace"`
	Roots      []root      `xml:"root"`
}

type namespace struct {
	Prefix string `xml:"prefix,attr"`
	URI    string `xml:"uri,attr"`
}

// root is a root element of the syntax. Name is the lexical name in the
// output, with or without prefix. Schema is relative to the -syntax
// directory.
type root struct {
	Name   string `xml:"name,attr"`
	Prefix string `xml:"prefix,attr"`
	URI    string `xml:"uri,attr"`
	Schema string `xml:"schema,attr"`
}

func (r root) local() string {
	if i := strings.IndexByte(r.Name, ':'); i >= 0 {
		return r.Name[i+1:]
	}
	return r.Name
}

func readHeader(mapping string) (header, error) {
	var h header
	b, err := os.ReadFile(mapping)
	if err != nil {
		return h, err
	}
	if err := xml.Unmarshal(b, &h); err != nil {
		return h, fmt.Errorf("%s: %w", mapping, err)
	}
	if h.Syntax == "" || len(h.Roots) == 0 {
		return h, fmt.Errorf("%s: the mapping needs a syntax attribute and at least one root element", mapping)
	}
	return h, nil
}

// names turns expanded names into the prefixed names of the mapping.
type names map[string]string

func (p names) qname(n xml.Name) string {
	if pre, ok := p[n.Space]; ok {
		return pre + ":" + n.Local
	}
	return "{" + n.Space + "}" + n.Local
}

// child is an element particle of a content model, flattened.
type child struct {
	el       *xsd.Element
	min, max int // max is xsd.Unbounded for unbounded
}

func mul(a, b int) int {
	if a == xsd.Unbounded || b == xsd.Unbounded {
		if a == 0 || b == 0 {
			return 0
		}
		return xsd.Unbounded
	}
	return a * b
}

// children flattens a content model into its element particles in order.
func children(t xsd.TypeDefinition) []child {
	ct, ok := t.(*xsd.ComplexType)
	if !ok || ct.ContentModel() == nil {
		return nil
	}
	var out []child
	var walk func(p *xsd.Particle, min, max int)
	walk = func(p *xsd.Particle, min, max int) {
		min, max = min*p.MinOccurs, mul(max, p.MaxOccurs)
		switch term := p.Term.(type) {
		case *xsd.Element:
			out = append(out, child{term, min, max})
		case *xsd.ModelGroup:
			for _, c := range term.Particles {
				m := min
				if term.Compositor == xsd.CompositorChoice {
					m = 0
				}
				walk(c, m, max)
			}
		}
	}
	walk(ct.ContentModel(), 1, 1)
	return out
}

func maxString(n int) string {
	if n == xsd.Unbounded {
		return "unbounded"
	}
	return strconv.Itoa(n)
}

func attributes(t xsd.TypeDefinition) []string {
	ct, ok := t.(*xsd.ComplexType)
	if !ok {
		return nil
	}
	var out []string
	for _, a := range ct.Attributes() {
		if a.Use != xsd.UseProhibited {
			out = append(out, a.Name.Local)
		}
	}
	sort.Strings(out)
	return out
}

func requiredAttributes(t xsd.TypeDefinition) []string {
	ct, ok := t.(*xsd.ComplexType)
	if !ok {
		return nil
	}
	var out []string
	for _, a := range ct.Attributes() {
		if a.Use == xsd.UseRequired {
			out = append(out, a.Name.Local)
		}
	}
	sort.Strings(out)
	return out
}

// compile compiles the schema documents files. Their includes and imports
// are resolved against baseDir and may read files under root (go-xslt reads
// nothing outside the directories it is given).
func compile(files []string, baseDir, root string, v xsd.Version) (*xsd.Schema, error) {
	var docs []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		docs = append(docs, string(b))
	}
	schema, diags := xsd.Compile(xsd.Request{Schemas: docs, BaseDir: baseDir, Version: v, Security: xsd.Security{AllowedDirs: []string{root}}})
	var msgs []string
	for _, d := range diags {
		if d.Severity == engine.SeverityError {
			msgs = append(msgs, d.Message)
		}
	}
	if schema == nil || len(msgs) > 0 {
		return nil, fmt.Errorf("compile %s: %s", files[0], strings.Join(msgs, "; "))
	}
	// A type that is not defined, often of a schema that could not be
	// read, would make its elements empty in the catalog.
	if u := schema.Unresolved(); len(u) > 0 {
		return nil, fmt.Errorf("compile %s: undefined types %s", files[0], strings.Join(u, ", "))
	}
	return schema, nil
}

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// syntaxCatalog lists every type that can occur below the roots of the
// syntax, with its children, keyed by type name. An anonymous type is named
// after the element that declares it.
func syntaxCatalog(h header, syntaxDir string) (string, error) {
	p := names{nsEN: "en"}
	for _, n := range h.Namespaces {
		p[n.URI] = n.Prefix
	}
	for _, r := range h.Roots {
		p[r.URI] = r.Prefix
	}
	var b strings.Builder
	b.WriteString("<syntax>\n")
	keys := map[xsd.TypeDefinition]string{}
	var key func(t xsd.TypeDefinition, owner string) string
	key = func(t xsd.TypeDefinition, owner string) string {
		if k, ok := keys[t]; ok {
			return k
		}
		k := owner + "#type"
		if t.Name().Local != "" {
			k = p.qname(t.Name())
		}
		keys[t] = k
		return k
	}
	type entry struct {
		key  string
		text string
	}
	var entries []entry
	done := map[string]bool{}
	var visit func(t xsd.TypeDefinition, k string)
	visit = func(t xsd.TypeDefinition, k string) {
		if done[k] {
			return
		}
		done[k] = true
		cs := children(t)
		if len(cs) == 0 {
			// A value type: its required attributes, such as the
			// currencyID of a UBL amount.
			if req := requiredAttributes(t); len(req) > 0 {
				entries = append(entries, entry{k, fmt.Sprintf("<type name=%q required=%q/>\n", k, strings.Join(req, " "))})
			}
			return
		}
		var s strings.Builder
		fmt.Fprintf(&s, "<type name=%q>", k)
		var next []func()
		for _, c := range cs {
			el := c.el
			ck := key(el.Type(), k+"/"+p.qname(el.Name()))
			fmt.Fprintf(&s, "<child name=%q type=%q min=\"%d\" max=%q/>", p.qname(el.Name()), ck, c.min, maxString(c.max))
			next = append(next, func() { visit(el.Type(), ck) })
		}
		s.WriteString("</type>\n")
		entries = append(entries, entry{k, s.String()})
		for _, f := range next {
			f()
		}
	}
	for _, r := range h.Roots {
		file := filepath.Join(syntaxDir, filepath.FromSlash(r.Schema))
		s, err := compile([]string{file}, filepath.Dir(file), syntaxDir, xsd.V10)
		if err != nil {
			return "", err
		}
		el := s.Element(xml.Name{Space: r.URI, Local: r.local()})
		if el == nil {
			return "", fmt.Errorf("%s declares no element %s in %s", file, r.local(), r.URI)
		}
		k := key(el.Type(), r.Prefix+":"+r.local())
		fmt.Fprintf(&b, "<root name=%q type=%q/>\n", r.local(), k)
		visit(el.Type(), k)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
	for _, e := range entries {
		b.WriteString(e.text)
	}
	b.WriteString("</syntax>\n")
	return b.String(), nil
}

// oursCatalog lists every named type of the BillingDocument schema with its
// children and attributes.
func oursCatalog(schemaDir string) (string, error) {
	entry := filepath.Join(schemaDir, "en16931-billing-document.xsd")
	s, err := compile([]string{entry}, schemaDir, schemaDir, xsd.V11)
	if err != nil {
		return "", err
	}
	root := s.Element(xml.Name{Space: nsEN, Local: "BillingDocument"})
	if root == nil {
		return "", fmt.Errorf("%s declares no BillingDocument element", entry)
	}
	p := names{nsEN: "en"}
	var b strings.Builder
	fmt.Fprintf(&b, "<ours root=%q>\n", root.Type().Name().Local)
	types := s.GlobalTypes()
	sort.Slice(types, func(i, j int) bool { return types[i].Name().Local < types[j].Name().Local })
	for _, t := range types {
		if t.Name().Space != nsEN {
			continue
		}
		fmt.Fprintf(&b, "<type name=%q>", t.Name().Local)
		for _, c := range children(t) {
			fmt.Fprintf(&b, "<child name=%q type=%q min=\"%d\" max=%q/>",
				p.qname(c.el.Name()), c.el.Type().Name().Local, c.min, maxString(c.max))
		}
		for _, a := range attributes(t) {
			fmt.Fprintf(&b, "<attribute name=%q/>", esc(a))
		}
		b.WriteString("</type>\n")
	}
	b.WriteString("</ours>\n")
	return b.String(), nil
}

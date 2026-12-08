package invocheck

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// node is an element of a small XML tree with its mixed content in order.
type node struct {
	name  xml.Name
	attrs []xml.Attr
	kids  []any // *node or string
	lang  string
}

func (n *node) attr(local string) string {
	for _, a := range n.attrs {
		if a.Name.Space == "" && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func (n *node) elems() []*node {
	var out []*node
	for _, k := range n.kids {
		if e, ok := k.(*node); ok {
			out = append(out, e)
		}
	}
	return out
}

// parseTree reads an XML document into a tree; xml:lang is inherited.
func parseTree(src []byte) (*node, error) {
	dec := xml.NewDecoder(bytes.NewReader(src))
	var stack []*node
	var root *node
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: t.Name, attrs: t.Attr}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				n.lang = p.lang
				p.kids = append(p.kids, n)
			} else {
				root = n
			}
			for _, a := range t.Attr {
				if a.Name.Space == "http://www.w3.org/XML/1998/namespace" && a.Name.Local == "lang" {
					n.lang = a.Value
				}
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, string(t))
			}
		case xml.Directive:
			return nil, errors.New("a DTD is not allowed")
		}
	}
	if root == nil {
		return nil, errors.New("no root element")
	}
	return root, nil
}

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// locationExpr is the XPath of the context node as invocheck writes the
// locations in a BillingDocument: /BillingDocument[1]/Line[2]/@x.
const locationExpr = `string-join((for $e in ancestor-or-self::* return concat('/', local-name($e), '[', count($e/preceding-sibling::*[node-name(.) eq node-name($e)]) + 1, ']'), if (self::attribute()) then concat('/@', local-name()) else ()), '')`

// schematronToXSLT translates an ISO Schematron schema of the subset
// CompileRules describes into an XSLT 3.0 stylesheet that reports as SVRL.
// As in Schematron, a node is the context of the first rule of a pattern
// that matches it only.
func schematronToXSLT(src []byte) (string, error) {
	root, err := parseTree(src)
	if err != nil {
		return "", err
	}
	switch qb := strings.ToLower(root.attr("queryBinding")); qb {
	case "", "xslt2", "xslt3", "xpath2", "xpath3", "xpath31":
	default:
		return "", fmt.Errorf("the query binding %q is not supported, use xslt2 or xslt3", qb)
	}
	var b strings.Builder
	b.WriteString(`<xsl:stylesheet version="3.0" xmlns:xsl="` + nsXSLT + `" xmlns:svrl="http://purl.oclc.org/dsdl/svrl" xmlns:xs="http://www.w3.org/2001/XMLSchema"`)
	var body strings.Builder
	var patterns int
	seen := map[string]bool{}
	for _, e := range root.elems() {
		if e.name.Space != nsSchematron {
			continue // foreign elements, such as documentation
		}
		switch e.name.Local {
		case "ns":
			p, uri := e.attr("prefix"), e.attr("uri")
			if p == "" || p == "xsl" || p == "svrl" || p == "xs" || seen[p] {
				if p == "xs" && uri == "http://www.w3.org/2001/XMLSchema" {
					continue
				}
				return "", fmt.Errorf("the prefix %q cannot be declared", p)
			}
			seen[p] = true
			b.WriteString(` xmlns:` + p + `="` + esc(uri) + `"`)
		case "let":
			body.WriteString(letXSLT(e))
		case "pattern":
			if err := patternXSLT(&body, e, patterns); err != nil {
				return "", err
			}
			patterns++
		case "title", "p", "phase", "diagnostics", "properties":
		default:
			return "", fmt.Errorf("sch:%s is not supported", e.name.Local)
		}
	}
	if patterns == 0 {
		return "", errors.New("the schema has no pattern")
	}
	b.WriteString(">\n<xsl:output method=\"xml\"/>\n")
	b.WriteString(`<xsl:template match="/"><svrl:schematron-output>`)
	for i := 0; i < patterns; i++ {
		fmt.Fprintf(&b, `<xsl:apply-templates select="/" mode="p%d"/>`, i)
	}
	b.WriteString("</svrl:schematron-output></xsl:template>\n")
	b.WriteString(body.String())
	b.WriteString("</xsl:stylesheet>\n")
	return b.String(), nil
}

func letXSLT(e *node) string {
	return `<xsl:variable name="` + esc(e.attr("name")) + `" select="` + esc(e.attr("value")) + `"/>` + "\n"
}

func patternXSLT(b *strings.Builder, p *node, no int) error {
	if p.attr("abstract") == "true" || p.attr("is-a") != "" {
		return errors.New("abstract patterns are not supported")
	}
	rules := 0
	for _, r := range p.elems() {
		if r.name.Space != nsSchematron {
			continue
		}
		switch r.name.Local {
		case "rule":
		case "let":
			b.WriteString(letXSLT(r))
			continue
		case "title", "p":
			continue
		default:
			return fmt.Errorf("sch:%s in a pattern is not supported", r.name.Local)
		}
		if r.attr("abstract") == "true" {
			return errors.New("abstract rules are not supported")
		}
		ctx := r.attr("context")
		if ctx == "" {
			return errors.New("a rule has no context")
		}
		fmt.Fprintf(b, `<xsl:template match="%s" mode="p%d" priority="%d">`, esc(ctx), no, 1000-rules)
		rules++
		for _, k := range r.elems() {
			if k.name.Space != nsSchematron {
				continue
			}
			switch k.name.Local {
			case "let":
				b.WriteString(letXSLT(k))
			case "assert", "report":
				test := k.attr("test")
				if test == "" {
					return fmt.Errorf("sch:%s without a test", k.name.Local)
				}
				if k.name.Local == "assert" {
					test = "not(" + test + ")"
				}
				flag := k.attr("flag")
				if flag == "" {
					flag = k.attr("role")
				}
				if flag == "" {
					flag = r.attr("flag")
				}
				if flag == "" {
					flag = r.attr("role")
				}
				fmt.Fprintf(b, `<xsl:if test="%s"><svrl:failed-assert id="%s" flag="%s" location="{%s}"><svrl:text`, esc(test), esc(k.attr("id")), esc(flag), esc(locationExpr))
				if k.lang != "" {
					b.WriteString(` xml:lang="` + esc(k.lang) + `"`)
				}
				b.WriteString(`>`)
				if err := messageXSLT(b, k); err != nil {
					return err
				}
				b.WriteString(`</svrl:text></svrl:failed-assert></xsl:if>`)
			default:
				return fmt.Errorf("sch:%s in a rule is not supported", k.name.Local)
			}
		}
		fmt.Fprintf(b, `<xsl:apply-templates select="@*|node()" mode="p%d"/></xsl:template>`+"\n", no)
	}
	fmt.Fprintf(b, `<xsl:template match="@*|node()" mode="p%d" priority="-10"><xsl:apply-templates select="@*|node()" mode="p%d"/></xsl:template>`+"\n", no, no)
	return nil
}

// messageXSLT writes the text of an assertion.
func messageXSLT(b *strings.Builder, e *node) error {
	for _, k := range e.kids {
		switch k := k.(type) {
		case string:
			b.WriteString(`<xsl:text>` + esc(k) + `</xsl:text>`)
		case *node:
			if k.name.Space != nsSchematron {
				continue
			}
			switch k.name.Local {
			case "value-of":
				b.WriteString(`<xsl:value-of select="` + esc(k.attr("select")) + `"/>`)
			case "name":
				path := k.attr("path")
				if path == "" {
					path = "."
				}
				b.WriteString(`<xsl:value-of select="name(` + esc(path) + `)"/>`)
			case "emph", "dir", "span":
				if err := messageXSLT(b, k); err != nil {
					return err
				}
			default:
				return fmt.Errorf("sch:%s in a message is not supported", k.name.Local)
			}
		}
	}
	return nil
}

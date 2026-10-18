// Command mapgen generates the mapping stylesheets between the
// BillingDocument format and a syntax binding of EN 16931, such as UBL 2.1
// Invoice and CreditNote or UN/CEFACT CII D16B CrossIndustryInvoice.
//
// It reads the mapping table, compiles the BillingDocument schema and the
// schemas of the syntax with the XSD API of go-xslt, and hands the mapping
// together with a catalog of the schema facts it needs (order, cardinality,
// attributes) to an XSLT 3.0 stylesheet that runs on go-xslt. The
// stylesheet is run once per direction. For a mapping with syntax="ubl" it
// writes
//
//	billing-to-ubl.xsl   BillingDocument to the syntax
//	ubl-to-billing.xsl   the syntax to BillingDocument
//	ubl-checks.xsl       checks of a document before the mapping, as SVRL
//	billing-to-ubl-checks.xsl
//	                     checks of a BillingDocument before the mapping, as SVRL
//
// The syntax schemas are only needed at generation time, to put every
// element in schema order. The generated stylesheets are plain XSLT 2.0 and
// need nothing but the source document.
//
// Usage:
//
//	mapgen -mapping mapping.xml -schema dir -syntax dir [-out dir]
//
// -schema is the directory of the BillingDocument schema files, -syntax the
// directory against which the schema paths of the root elements in the
// mapping are resolved: for UBL the xsdrt directory of the official OASIS
// UBL-2.1.zip, for CII the directory of CrossIndustryInvoice_100pD16B.xsd.
package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tim-riep/go-xslt/engine"
)

//go:embed mapgen.xsl
var generator string

// outputs names the generated file of each direction for a syntax.
func outputs(syntax string) map[string]string {
	return map[string]string{
		"to-syntax":   "billing-to-" + syntax + ".xsl",
		"from-syntax": syntax + "-to-billing.xsl",
		"checks":      syntax + "-checks.xsl",
		"export":      "billing-to-" + syntax + "-checks.xsl",
	}
}

func main() {
	mapping := flag.String("mapping", "mapping.xml", "mapping table")
	schema := flag.String("schema", "", "directory of the BillingDocument schema files")
	syntax := flag.String("syntax", "", "directory of the schemas of the syntax")
	out := flag.String("out", ".", "output directory")
	dump := flag.Bool("dump", false, "print the input of the generator, mapping and catalogs, and stop")
	flag.Parse()
	if *schema == "" || *syntax == "" {
		fmt.Fprintln(os.Stderr, "usage: mapgen -mapping mapping.xml -schema dir -syntax dir [-out dir]")
		os.Exit(2)
	}
	h, err := readHeader(*mapping)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mapgen:", err)
		os.Exit(1)
	}
	input, err := buildInput(*mapping, *schema, *syntax)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mapgen:", err)
		os.Exit(1)
	}
	if *dump {
		fmt.Print(input)
		return
	}
	names := outputs(h.Syntax)
	for _, dir := range []string{"to-syntax", "from-syntax", "checks", "export"} {
		param := dir
		if dir == "export" {
			param = "export-checks"
		}
		text, err := generate(input, param)
		if err != nil {
			fmt.Fprintln(os.Stderr, "mapgen:", err)
			os.Exit(1)
		}
		name := filepath.Join(*out, names[dir])
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "mapgen:", err)
			os.Exit(1)
		}
		fmt.Println("wrote", name)
	}
}

var xmlDecl = regexp.MustCompile(`^\s*<\?xml[^>]*\?>`)

func readXML(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	return xmlDecl.ReplaceAllString(string(b), ""), nil
}

// buildInput wraps the mapping and the catalogs of both schemas into one
// document.
func buildInput(mapping, schemaDir, syntaxDir string) (string, error) {
	h, err := readHeader(mapping)
	if err != nil {
		return "", err
	}
	m, err := readXML(mapping)
	if err != nil {
		return "", err
	}
	syn, err := syntaxCatalog(h, syntaxDir)
	if err != nil {
		return "", err
	}
	ours, err := oursCatalog(schemaDir)
	if err != nil {
		return "", err
	}
	return "<input>\n" + m + syn + ours + "</input>\n", nil
}

// generate runs the generator for one direction.
func generate(input, direction string) (string, error) {
	sheet, diags := engine.Compile(engine.Request{Stylesheet: generator})
	if err := diagnosticsError("compile generator", diags); err != nil {
		return "", err
	}
	res := sheet.Transform(engine.TransformRequest{
		Source: input,
		Params: map[string]string{"direction": direction},
	})
	if err := diagnosticsError("generate "+direction, res.Diagnostics); err != nil {
		if len(res.Messages) > 0 {
			return "", fmt.Errorf("%w\n%s", err, strings.Join(res.Messages, "\n"))
		}
		return "", err
	}
	return res.Output, nil
}

func diagnosticsError(what string, diags []engine.Diagnostic) error {
	var msgs []string
	for _, d := range diags {
		if d.Severity == engine.SeverityError {
			msgs = append(msgs, d.Message)
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	return errors.New(what + ": " + strings.Join(msgs, "; "))
}

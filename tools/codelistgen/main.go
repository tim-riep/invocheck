// Command codelistgen builds the meanings of the codes for the HTML view
// (-labels) from every published release of the EN 16931 genericode code
// lists, and on request (-out) a schema of code list checks. invocheck checks
// code lists with the rules of CEN and uses only the meanings.
//
// It reads genericode files (*.gc) from directories and ZIP archives, nested
// archives included, groups them by release, and hands them together with the
// binding file to an XSLT 3.0 stylesheet that runs on go-xslt. The stylesheet
// writes one XSD 1.1 assertion per binding, which checks the bound element
// against the code list version that applies on the issue date.
//
// Usage:
//
//	codelistgen -labels codes.xsl [-out codelists.xsd] [-bindings bindings.xml] [-xslt codelists.xsl] input...
//
// With -labels it also writes the meaning of every code as an XSLT module for
// the HTML view of a billing document (visualization/billing-to-html.xsl).
//
// Each input is a directory, a ZIP archive or a single .gc file. Releases that
// appear more than once (for example the same archive downloaded twice) are
// merged, provided the content is identical.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tim-riep/go-xslt/engine"
)

//go:embed codelists.xsl
var defaultXSLT string

//go:embed bindings.xml
var defaultBindings []byte

// codeList is one genericode file of one release.
type codeList struct {
	ShortName string
	Version   string
	Origin    string
	Data      []byte
	sum       [32]byte
}

// collector gathers code lists and rejects conflicting duplicates.
type collector struct {
	lists map[string]*codeList // key: ShortName + "|" + Version
}

func newCollector() *collector {
	return &collector{lists: map[string]*codeList{}}
}

func main() {
	out := flag.String("out", "", "also write the code list checks as a schema file (invocheck checks code lists with the rules of CEN)")
	bindingsPath := flag.String("bindings", "", "binding file (default: built-in bindings.xml)")
	xsltPath := flag.String("xslt", "", "stylesheet (default: built-in codelists.xsl)")
	labelsPath := flag.String("labels", "", "also write the meanings of the codes as an XSLT module for the HTML view")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: codelistgen [flags] input...\n\ninput is a directory, a ZIP archive or a .gc file\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}

	bindings := defaultBindings
	if *bindingsPath != "" {
		b, err := os.ReadFile(*bindingsPath)
		if err != nil {
			fail(err)
		}
		bindings = b
	}
	stylesheet := defaultXSLT
	if *xsltPath != "" {
		b, err := os.ReadFile(*xsltPath)
		if err != nil {
			fail(err)
		}
		stylesheet = string(b)
	}

	c := newCollector()
	for _, in := range flag.Args() {
		if err := c.addPath(in); err != nil {
			fail(err)
		}
	}
	lists := c.sorted()
	if len(lists) == 0 {
		fail(errors.New("no genericode files found"))
	}

	if *out == "" && *labelsPath == "" {
		fail(errors.New("nothing to write: give -labels or -out"))
	}
	if *out != "" {
		schema, messages, err := generate(lists, bindings, stylesheet)
		for _, m := range messages {
			fmt.Fprintln(os.Stderr, "xsl:message:", m)
		}
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(*out, []byte(schema), 0o644); err != nil {
			fail(err)
		}
	}

	releases := map[string]bool{}
	var versions []string
	for _, l := range lists {
		if !releases[l.Version] {
			versions = append(versions, l.Version)
		}
		releases[l.Version] = true
	}
	if *out != "" {
		fmt.Fprintf(os.Stderr, "wrote %s from %d code lists in %d releases\n", *out, len(lists), len(releases))
	}

	if *labelsPath != "" {
		names, err := labels(lists)
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(*labelsPath, []byte(labelsModule(names, versions)), 0o644); err != nil {
			fail(err)
		}
		fmt.Fprintf(os.Stderr, "wrote %s with the codes of %d lists\n", *labelsPath, len(names))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "codelistgen:", err)
	os.Exit(1)
}

// addPath adds a directory, a ZIP archive or a single genericode file.
func (c *collector) addPath(p string) error {
	info, err := os.Stat(p)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return c.addFile(p, data)
	}
	return filepath.WalkDir(p, func(fp string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ext := strings.ToLower(filepath.Ext(fp))
		if ext != ".zip" && ext != ".gc" {
			return nil
		}
		data, err := os.ReadFile(fp)
		if err != nil {
			return err
		}
		return c.addFile(fp, data)
	})
}

// addFile adds a ZIP archive (searched recursively) or a genericode file.
// Other files are ignored.
func (c *collector) addFile(origin string, data []byte) error {
	switch strings.ToLower(path.Ext(origin)) {
	case ".zip":
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return fmt.Errorf("%s: %w", origin, err)
		}
		for _, f := range zr.File {
			if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return fmt.Errorf("%s!%s: %w", origin, f.Name, err)
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return fmt.Errorf("%s!%s: %w", origin, f.Name, err)
			}
			if err := c.addFile(origin+"!"+f.Name, b); err != nil {
				return err
			}
		}
		return nil
	case ".gc":
		return c.addCodeList(origin, data)
	default:
		return nil
	}
}

// addCodeList reads the identification of a genericode file and stores it.
func (c *collector) addCodeList(origin string, data []byte) error {
	var head struct {
		Identification struct {
			ShortName string `xml:"ShortName"`
			Version   string `xml:"Version"`
		} `xml:"Identification"`
	}
	if err := xml.Unmarshal(data, &head); err != nil {
		return fmt.Errorf("%s: %w", origin, err)
	}
	cl := &codeList{
		ShortName: strings.TrimSpace(head.Identification.ShortName),
		Version:   strings.TrimSpace(head.Identification.Version),
		Origin:    origin,
		Data:      stripProlog(data),
	}
	if cl.ShortName == "" || cl.Version == "" {
		return fmt.Errorf("%s: Identification/ShortName or Identification/Version missing", origin)
	}
	if _, err := time.Parse("2006-01-02", cl.Version); err != nil {
		return fmt.Errorf("%s: version %q is not a date of the form YYYY-MM-DD", origin, cl.Version)
	}
	cl.sum = sha256.Sum256(cl.Data)

	key := cl.ShortName + "|" + cl.Version
	if prev, ok := c.lists[key]; ok {
		if prev.sum != cl.sum {
			return fmt.Errorf("list %s version %s differs between %s and %s", cl.ShortName, cl.Version, prev.Origin, origin)
		}
		return nil
	}
	c.lists[key] = cl
	return nil
}

// sorted returns the collected lists ordered by version, then by name.
func (c *collector) sorted() []*codeList {
	out := make([]*codeList, 0, len(c.lists))
	for _, l := range c.lists {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Version != out[j].Version {
			return out[i].Version < out[j].Version
		}
		return out[i].ShortName < out[j].ShortName
	})
	return out
}

// stripProlog removes a byte order mark and the XML declaration so that the
// document can be embedded into the stylesheet input.
func stripProlog(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	if bytes.HasPrefix(trimmed, []byte("<?xml")) {
		if end := bytes.Index(trimmed, []byte("?>")); end >= 0 {
			return trimmed[end+2:]
		}
	}
	return trimmed
}

// buildInput assembles the stylesheet input from the bindings and the lists,
// which must be sorted by version.
func buildInput(lists []*codeList, bindings []byte) string {
	var sb strings.Builder
	sb.WriteString("<input>\n")
	sb.Write(stripProlog(bindings))
	sb.WriteString("\n")
	current := ""
	for _, l := range lists {
		if l.Version != current {
			if current != "" {
				sb.WriteString("</release>\n")
			}
			current = l.Version
			fmt.Fprintf(&sb, "<release version=%q>\n", current)
		}
		sb.Write(l.Data)
		sb.WriteString("\n")
	}
	if current != "" {
		sb.WriteString("</release>\n")
	}
	sb.WriteString("</input>\n")
	return sb.String()
}

// generate runs the stylesheet and returns the generated schema together
// with any xsl:message output.
func generate(lists []*codeList, bindings []byte, stylesheet string) (string, []string, error) {
	sheet, diags := engine.Compile(engine.Request{Stylesheet: stylesheet})
	if sheet == nil {
		return "", nil, diagnosticsError("compiling stylesheet", diags)
	}
	res := sheet.Transform(engine.TransformRequest{Source: buildInput(lists, bindings)})
	if res.HasErrors() {
		return "", res.Messages, diagnosticsError("running stylesheet", res.Diagnostics)
	}
	return res.Output, res.Messages, nil
}

func diagnosticsError(what string, diags []engine.Diagnostic) error {
	var sb strings.Builder
	sb.WriteString(what)
	for _, d := range diags {
		fmt.Fprintf(&sb, "\n  %s %s line %d col %d %s: %s", d.Phase, d.Severity, d.Line, d.Col, d.Code, d.Message)
	}
	return errors.New(sb.String())
}

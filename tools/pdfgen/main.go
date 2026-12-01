// Command pdfgen embeds invoice XML into a small PDF, as ZUGFeRD and
// Factur-X do, to try invocheck on a PDF made from any test case:
//
//	go run ./tools/pdfgen [-level "EN 16931"] [-rel Alternative] [-compact] [-replace other.xml] [-pages n] [-padding bytes] -out invoice.pdf invoice.xml [name]
//
// name is the name of the embedded file, factur-x.xml by default.
// -replace appends an incremental update that replaces the embedded XML
// by another; -pages and -padding (an image of that many bytes) make a
// large file. The PDF is no valid PDF/A-3: it has what invocheck reads,
// nothing more.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
)

func main() {
	level := flag.String("level", "EN 16931", "fx:ConformanceLevel of the XMP metadata; empty for no XMP")
	rel := flag.String("rel", "Alternative", "AFRelationship of the embedded file; empty for none")
	compact := flag.Bool("compact", false, "object stream and cross-reference stream")
	replace := flag.String("replace", "", "an XML that an incremental update puts in place of the embedded one")
	pages := flag.Int("pages", 1, "the number of pages")
	padding := flag.Int("padding", 0, "the size of an image of random bytes on the first page")
	out := flag.String("out", "", "the PDF to write")
	flag.Parse()
	if *out == "" || flag.NArg() < 1 || flag.NArg() > 2 {
		flag.Usage()
		os.Exit(2)
	}
	data, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	name := "factur-x.xml"
	if flag.NArg() == 2 {
		name = flag.Arg(1)
	}
	o := pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: name, Data: data, AFRelationship: *rel}},
		Compact:     *compact,
		Level:       *level,
		Pages:       *pages,
		Padding:     *padding,
	}
	if *replace != "" {
		r, err := os.ReadFile(*replace)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		o.Replace = [][]byte{r}
	}
	if *level != "" {
		o.FileName = name
	}
	if err := os.WriteFile(*out, pdfgen.Build(o), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

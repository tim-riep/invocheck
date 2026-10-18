package tests

import (
	"encoding/xml"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

// Every value in the page carries the path of its element in data-path, in
// the form of the paths of validation errors (/BillingDocument[1]/Line[2]/
// NetAmount[1]), so that a tool can relate an error to the value.

// valuePaths returns the paths of the elements of a document that hold a
// value, by local names and positions among the siblings of the same name.
func valuePaths(doc string) (map[string]bool, error) {
	dec := xml.NewDecoder(strings.NewReader(doc))
	type frame struct {
		path     string
		counts   map[string]int
		children int
	}
	stack := []frame{{counts: map[string]int{}}}
	out := map[string]bool{}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			top := &stack[len(stack)-1]
			top.children++
			top.counts[tok.Name.Local]++
			p := top.path + "/" + tok.Name.Local + "[" + strconv.Itoa(top.counts[tok.Name.Local]) + "]"
			stack = append(stack, frame{path: p, counts: map[string]int{}})
		case xml.EndElement:
			if top := stack[len(stack)-1]; top.children == 0 {
				out[top.path] = true
			}
			stack = stack[:len(stack)-1]
		}
	}
}

var dataPath = regexp.MustCompile(`data-path="([^"]*)"`)

func TestVisualizationPaths(t *testing.T) {
	sheet := visualizationSheet(t)
	for _, f := range validCases(t) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		want, err := valuePaths(string(src))
		if err != nil {
			t.Fatal(err)
		}
		res := sheet.Transform(engine.TransformRequest{Source: string(src), Params: map[string]string{"lang": "en"}})
		for _, d := range res.Diagnostics {
			if d.Severity == engine.SeverityError {
				t.Fatalf("%s: %s", f, d.Message)
			}
		}
		got := map[string]bool{}
		for _, m := range dataPath.FindAllStringSubmatch(res.Output, -1) {
			got[m[1]] = true
			if !want[m[1]] {
				t.Errorf("%s: data-path %s names no element with a value", f, m[1])
			}
		}
		for p := range want {
			if !got[p] {
				t.Errorf("%s: the value of %s has no data-path", f, p)
			}
		}
	}
}

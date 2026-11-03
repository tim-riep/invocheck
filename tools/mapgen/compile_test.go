package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"

	"github.com/tim-riep/go-xslt/xsd"
)

// TestCompileImportsBesideBaseDir compiles a schema that imports one from a
// sibling directory, as maindoc/UBL-Invoice-2.1.xsd imports ../common in
// the schemas of UBL 2.1. go-xslt reads only files under the base directory
// unless more directories are allowed.
func TestCompileImportsBesideBaseDir(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		f := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	write("common/types.xsd", `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:t" xmlns="urn:t">
  <xs:complexType name="T"><xs:sequence><xs:element name="A" type="xs:string"/></xs:sequence></xs:complexType>
</xs:schema>`)
	main := write("maindoc/doc.xsd", `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:d" xmlns:t="urn:t">
  <xs:import namespace="urn:t" schemaLocation="../common/types.xsd"/>
  <xs:element name="Doc" type="t:T"/>
</xs:schema>`)
	s, err := compile([]string{main}, filepath.Dir(main), root, xsd.V10)
	if err != nil {
		t.Fatal(err)
	}
	el := s.Element(xml.Name{Space: "urn:d", Local: "Doc"})
	if el == nil {
		t.Fatal("no element Doc")
	}
	if cs := children(el.Type()); len(cs) != 1 || cs[0].el.Name().Local != "A" {
		t.Fatalf("Doc has %d children, want A: types.xsd was not read", len(cs))
	}
	if u := s.Unresolved(); len(u) > 0 {
		t.Fatalf("unresolved types: %v", u)
	}
}

// Package tests checks the parts of invocheck that work on the BillingDocument,
// the format of its view: the mappings between it and UBL and CII, and the
// visualization, on the instance documents of cases/, one directory per
// business rule:
//
//	cases/<RULE>/valid-<name>.xml
//	cases/<RULE>/invalid-<name>.xml
//
// The schema of the BillingDocument describes its structure only; EN 16931
// is checked with the validation artefacts of CEN (see the package
// invocheck). The schema directory defaults to ../schema and can be changed
// with EN16931_SCHEMA_DIR.
package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

const entrySchema = "en16931-billing-document.xsd"

func schemaDir() string {
	if d := os.Getenv("EN16931_SCHEMA_DIR"); d != "" {
		return d
	}
	return filepath.Join("..", "schema")
}

// schemaSet holds the text of every schema file, keyed by file name.
type schemaSet map[string]string

func loadSchemas(t *testing.T, dir string) schemaSet {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.xsd"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no schema files in %s", dir)
	}
	set := schemaSet{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		set[filepath.Base(f)] = string(b)
	}
	if _, ok := set[entrySchema]; !ok {
		t.Fatalf("%s not found in %s", entrySchema, dir)
	}
	return set
}

// write writes the schema files into a temporary directory.
func (s schemaSet) write(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "en16931-schema-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for name, text := range s {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func validate(set schemaSet, dir, instance string) engine.ValidateResult {
	return engine.Validate(engine.ValidateRequest{
		Schemas:  []string{set[entrySchema]},
		Instance: instance,
		Version:  engine.XSD11,
		BaseDir:  dir,
	})
}

// beyondStructure lists the cases that break the structure on purpose: the
// rule they break is part of it.
var beyondStructure = map[string]bool{
	// The tax point date and its code are a choice (BR-CO-3).
	"cases/BR-CO-3/invalid-tax-point-date-and-code.xml": true,
}

// TestCasesHaveStructure checks that every case is a BillingDocument of the
// structure the schema describes, so that it can be mapped and shown.
func TestCasesHaveStructure(t *testing.T) {
	set := loadSchemas(t, schemaDir())
	dir := set.write(t)
	files, _ := filepath.Glob(filepath.Join("cases", "*", "*.xml"))
	if len(files) == 0 {
		t.Fatal("no cases")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if res := validate(set, dir, string(b)); (len(res.Diagnostics) > 0) != beyondStructure[filepath.ToSlash(f)] {
			t.Errorf("%s: %v", f, res.Diagnostics)
		}
	}
}

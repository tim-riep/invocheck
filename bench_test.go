package invocheck

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
	"github.com/tim-riep/go-xslt/xsd"
)

// benchInput is a small invoice in UBL with most header terms.
func benchInput(b *testing.B) []byte {
	src, err := os.ReadFile("tests/ubl/BASE/valid-header-invoice.xml")
	if err != nil {
		b.Fatal(err)
	}
	return src
}

// benchBilling is the same invoice as BillingDocument, the format the schema
// validates.
func benchBilling(b *testing.B) []byte {
	src, err := os.ReadFile(casesDir + "/BASE/valid-header-invoice.xml")
	if err != nil {
		b.Fatal(err)
	}
	return src
}

// BenchmarkSchemaCompile measures the compilation of the schema alone.
// go-xslt cannot validate against a compiled schema (package xsd is a
// read-only view), so every check pays it.
func BenchmarkSchemaCompile(b *testing.B) {
	c := shared(b)
	dir := filepath.Join(c.dir, filepath.FromSlash(schemaDir))
	for b.Loop() {
		if _, diags := xsd.Compile(xsd.Request{Schemas: []string{c.schema}, BaseDir: dir, Version: xsd.V11}); len(diags) > 0 && diags[0].Severity == engine.SeverityError {
			b.Fatal(diags)
		}
	}
}

// BenchmarkValidate measures one validation, with the compilation of the
// schema.
func BenchmarkValidate(b *testing.B) {
	c, doc := shared(b), string(benchBilling(b))
	for b.Loop() {
		c.validate(b.Context(), doc, "de")
	}
}

func BenchmarkCheck(b *testing.B) {
	for _, html := range []bool{false, true} {
		name := "without-html"
		if html {
			name = "with-html"
		}
		b.Run(name, func(b *testing.B) {
			c, err := New(Options{SkipHTML: !html})
			if err != nil {
				b.Fatal(err)
			}
			defer c.Close()
			data := benchInput(b)
			for b.Loop() {
				if _, err := c.Check(context.Background(), data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkCheckScenario measures the check of a few invoices of
// tests/scenarios: UBL without a CIUS, CII with the rules of ZUGFeRD, one of
// XRechnung (the publisher's Schematron on top) and the largest one in
// both syntaxes.
func BenchmarkCheckScenario(b *testing.B) {
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	for _, name := range []string{"advance-payment/valid-ubl.xml", "advance-payment/valid-cii.xml", "xrechnung-austrian-consultant/valid-ubl.xml", "solar-installer-many-lines/valid-ubl.xml", "solar-installer-many-lines/valid-cii.xml"} {
		b.Run(name, func(b *testing.B) {
			data, err := os.ReadFile(filepath.Join(scenariosDir, filepath.FromSlash(name)))
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if _, err := c.Check(context.Background(), data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkNew(b *testing.B) {
	for b.Loop() {
		c, err := New(Options{})
		if err != nil {
			b.Fatal(err)
		}
		c.Close()
	}
}

// BenchmarkCheckParallel measures the throughput of one Checker shared by
// GOMAXPROCS goroutines, as the server shares it between its jobs: ns/op
// is the wall time per check of all of them together.
func BenchmarkCheckParallel(b *testing.B) {
	c, err := New(Options{SkipHTML: true})
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	data := benchInput(b)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := c.Check(context.Background(), data); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

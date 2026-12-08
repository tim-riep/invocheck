package rulebox

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
)

// TestMain makes the test binary the child when it is started as one.
func TestMain(m *testing.M) {
	if IsChild() {
		os.Exit(Child())
	}
	os.Exit(m.Run())
}

func sheet(expr string) string {
	return `<xsl:stylesheet version="3.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" xmlns:svrl="http://purl.oclc.org/dsdl/svrl"
  xmlns:f="urn:f" xmlns:xs="http://www.w3.org/2001/XMLSchema">
<xsl:function name="f:d" as="xs:integer"><xsl:param name="s" as="xs:string"/><xsl:param name="n" as="xs:integer"/>
  <xsl:sequence select="if ($n = 0) then string-length($s) else f:d(concat($s, $s), $n - 1)"/></xsl:function>
<xsl:template match="/"><svrl:schematron-output><svrl:failed-assert id="X-1" flag="warning" location="/">
  <svrl:text>` + expr + `</svrl:text></svrl:failed-assert></svrl:schematron-output></xsl:template></xsl:stylesheet>`
}

func runner(t *testing.T) *Runner {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return New(exe, 512<<20, 2)
}

// TestRules: rules compile and run in the child, and report as in this
// process.
func TestRules(t *testing.T) {
	rs, err := invocheck.CompileRules("ok.xsl", []byte(sheet(`n = <xsl:value-of select="f:d('x', 3)"/>`)),
		invocheck.RuleLimits{Runner: runner(t)})
	if err != nil {
		t.Fatal(err)
	}
	if rs.Name() != "ok.xsl" {
		t.Fatal(rs.Name())
	}
	out, err := runner(t).RunRules(context.Background(), sheet(`n = <xsl:value-of select="f:d('x', 3)"/>`),
		`<BillingDocument xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe"/>`, invocheck.RuleLimits{Timeout: 5 * time.Second})
	if err != nil || !strings.Contains(out, "n = 8") {
		t.Fatalf("out %q, err %v", out, err)
	}
	// A compile error comes back as an error.
	_, err = invocheck.CompileRules("bad.xsl", []byte(strings.Replace(sheet("x"), "<xsl:template", "<xsl:nonsense/><xsl:template", 1)),
		invocheck.RuleLimits{Runner: runner(t)})
	if err == nil || !strings.Contains(err.Error(), "compiling") {
		t.Fatalf("a broken stylesheet: %v", err)
	}
}

// TestMemoryBomb: rules that take more memory than the child may end the
// child, not this process, and are refused (review BT2).
func TestMemoryBomb(t *testing.T) {
	start := time.Now()
	_, err := invocheck.CompileRules("bomb.xsl", []byte(sheet(`<xsl:value-of select="f:d('x', 40)"/>`)),
		invocheck.RuleLimits{Runner: runner(t), Timeout: 20 * time.Second})
	if err == nil || !strings.Contains(err.Error(), "memory") {
		t.Fatalf("a string of a TiB: %v", err)
	}
	t.Log(err)
	if d := time.Since(start); d > 15*time.Second {
		t.Errorf("took %v", d)
	}
}

// TestTimeout: a run past its time is ended.
func TestTimeout(t *testing.T) {
	_, err := runner(t).RunRules(context.Background(), sheet(`<xsl:value-of select="f:d('x', 3)"/>`),
		`<BillingDocument xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe"/>`, invocheck.RuleLimits{Timeout: time.Nanosecond})
	if err == nil {
		t.Fatal("no error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runner(t).RunRules(ctx, sheet("x"), "<a/>", invocheck.RuleLimits{Timeout: time.Second}); err != context.Canceled {
		t.Fatalf("canceled: %v", err)
	}
}

func TestCapped(t *testing.T) {
	c := &capped{max: 4}
	c.Write([]byte("abc"))
	c.Write([]byte("de"))
	if c.String() != "abcd" || !c.over {
		t.Fatalf("%q %v", c.String(), c.over)
	}
}

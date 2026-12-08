package invocheck

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func checkProfile(t *testing.T, file string, p *Profile) *Report {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	r, err := shared(t).CheckWith(context.Background(), data, Options{Language: "en", Profile: p})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const plainUBL = "tests/ubl/BASE/valid-header-invoice.xml"

func TestProfileNone(t *testing.T) {
	r := checkProfile(t, plainUBL, &Profile{Name: "empty"})
	if r.Profile != nil || r.Verdict != VerdictValid {
		t.Fatalf("an empty profile changed the report: %+v %v", r.Profile, r.Verdict)
	}
}

func TestProfileDefaultCIUS(t *testing.T) {
	r := checkProfile(t, plainUBL, &Profile{Name: "public sector", CIUS: xrechnung30})
	if r.Profile == nil || !strings.HasPrefix(r.Profile.CIUS, "XRechnung") || r.Profile.Forced {
		t.Fatalf("profile = %+v", r.Profile)
	}
	if !strings.HasPrefix(r.CIUS, "XRechnung") {
		t.Fatalf("CIUS = %q", r.CIUS)
	}
	// The invoice does not name XRechnung (BR-DE-21) and lacks its
	// content: it is to reject, but conforms to EN 16931.
	if r.Verdict != VerdictReject || !r.Valid {
		t.Fatalf("verdict = %v valid = %v", r.Verdict, r.Valid)
	}
	if !strings.Contains(r.Explanation(), "check profile") {
		t.Errorf("explanation = %q", r.Explanation())
	}
	html := string(r.HTML)
	if !strings.Contains(html, "Check profile „public sector“") || !strings.Contains(html, "CIUS from the profile") {
		t.Errorf("the HTML report does not show the profile")
	}
}

func TestProfileForcedCIUS(t *testing.T) {
	// An invoice that names XRechnung keeps it without force; ZUGFeRD
	// BASIC forced on it replaces it.
	file := "tests/cius/xrechnung-3.0.2-schematron-2.6.0/BR-DE-15/valid-buyer-reference-cii.xml"
	r := checkProfile(t, file, &Profile{CIUS: zugferdBasic})
	if r.Profile.CIUS != "" || !strings.HasPrefix(r.CIUS, "XRechnung") {
		t.Fatalf("without force: profile %+v, CIUS %q", r.Profile, r.CIUS)
	}
	r = checkProfile(t, file, &Profile{CIUS: zugferdBasic, ForceCIUS: true})
	if !r.Profile.Forced || r.CIUS != "ZUGFeRD 2.5.2 BASIC" {
		t.Fatalf("forced: profile %+v, CIUS %q", r.Profile, r.CIUS)
	}
	if !strings.Contains(string(r.HTML), "instead of the one named in BT-24") {
		t.Errorf("the HTML report does not say the CIUS was forced")
	}
}

func TestProfileSeverities(t *testing.T) {
	file := "tests/cius/xrechnung-3.0.2-schematron-2.6.0/BR-DE-15/invalid-buyer-reference-missing-ubl.xml"
	r := checkProfile(t, file, nil)
	if r.Verdict != VerdictReject {
		t.Fatalf("without a profile: %v", r.Verdict)
	}
	r = checkProfile(t, file, &Profile{Severities: map[string]Severity{"BR-DE-15": Warning, "BR-CO-25": Warning}})
	var de15 *Finding
	for i := range r.Findings {
		if r.Findings[i].Rule == "BR-DE-15" {
			de15 = &r.Findings[i]
		}
	}
	if de15 == nil || de15.Severity != Warning || de15.Original == nil || *de15.Original != Fatal {
		t.Fatalf("BR-DE-15 = %+v", de15)
	}
	if len(r.Profile.Overrides) != 1 || r.Profile.Overrides[0].Rule != "BR-DE-15" || r.Profile.Overrides[0].Changed == 0 {
		t.Fatalf("overrides = %+v", r.Profile.Overrides)
	}
	if r.Verdict != VerdictValid {
		t.Errorf("verdict with BR-DE-15 a warning = %v", r.Verdict)
	}
	if !strings.Contains(string(r.HTML), "severity changed by the profile, otherwise: Error") {
		t.Errorf("the HTML report does not mark the changed finding")
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"originalSeverity":"fatal"`) || !strings.Contains(string(b), `"overrides":[{"rule":"BR-DE-15","severity":"warning","changed":`) {
		t.Errorf("JSON: %s", b)
	}
}

func TestApplySeveritiesKeepsEN16931(t *testing.T) {
	fs := []Finding{
		{Rule: "BR-16", Severity: Fatal, Source: SourceEN16931},
		{Rule: "BR-16", Severity: Fatal, Source: SourceSchema},
		{Rule: "BR-DE-1", Severity: Fatal, Source: SourceCIUS},
		{Rule: "UBL-MAP-1", Severity: Warning, Source: SourceSyntax},
		{Rule: "X-1", Severity: Fatal, Source: SourceProfile},
	}
	got := applySeverities(&Profile{Severities: map[string]Severity{"BR-16": Warning, "BR-DE-1": Info, "UBL-MAP-1": Fatal, "X-1": Warning}}, fs)
	if fs[0].Severity != Fatal || fs[1].Severity != Fatal || fs[2].Severity != Info || fs[3].Severity != Fatal || fs[4].Severity != Warning {
		t.Fatalf("findings = %+v", fs)
	}
	if got[0].Rule != "BR-16" || got[0].Kept != 2 || got[0].Changed != 0 {
		t.Fatalf("overrides = %+v", got)
	}
}

const vatRuleXSLT = `<xsl:stylesheet version="3.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
  xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:svrl="http://purl.oclc.org/dsdl/svrl">
  <xsl:template match="/">
    <svrl:schematron-output>
      <xsl:if test="not(/en:BillingDocument/en:PurchaseOrderReference = 'PO-2')">
        <svrl:failed-assert id="ACME-1" flag="fatal" location="/BillingDocument[1]/PurchaseOrderReference[1]">
          <svrl:text xml:lang="en">The order reference must be PO-2.</svrl:text>
          <svrl:text xml:lang="de">Die Bestellnummer muss PO-2 sein.</svrl:text>
        </svrl:failed-assert>
      </xsl:if>
    </svrl:schematron-output>
  </xsl:template>
</xsl:stylesheet>`

func TestProfileRulesXSLT(t *testing.T) {
	rs, err := CompileRules("acme.xsl", []byte(vatRuleXSLT), RuleLimits{})
	if err != nil {
		t.Fatal(err)
	}
	r := checkProfile(t, plainUBL, &Profile{Rules: rs})
	var f *Finding
	for i := range r.Findings {
		if r.Findings[i].Rule == "ACME-1" {
			f = &r.Findings[i]
		}
	}
	if f == nil || f.Source != SourceProfile || f.Message != "The order reference must be PO-2." {
		t.Fatalf("finding = %+v", f)
	}
	if f.BillingLocation != "/BillingDocument[1]/PurchaseOrderReference[1]" || !strings.HasPrefix(f.Location, "/Invoice[1]/cac:OrderReference[1]") || f.Line == 0 {
		t.Errorf("not placed in the invoice: %+v", f)
	}
	if r.Verdict != VerdictReject || !r.Valid || r.Profile.Rules != "acme.xsl" {
		t.Fatalf("verdict %v valid %v profile %+v", r.Verdict, r.Valid, r.Profile)
	}
	if !strings.Contains(string(r.HTML), "Violations of the check profile") {
		t.Errorf("the HTML report has no group of the profile")
	}
	// Lowered to a warning, the invoice is valid again.
	r = checkProfile(t, plainUBL, &Profile{Rules: rs, Severities: map[string]Severity{"ACME-1": Warning}})
	if r.Verdict != VerdictValid {
		t.Errorf("verdict = %v", r.Verdict)
	}
}

const buyerRefSchematron = `<?xml version="1.0"?>
<schema xmlns="http://purl.oclc.org/dsdl/schematron" queryBinding="xslt2" xml:lang="en">
  <ns prefix="en" uri="https://xsd.riep-tech.de/electronic-invoicing/europe"/>
  <let name="max" value="10"/>
  <pattern>
    <rule context="en:BillingDocument">
      <let name="ref" value="string(en:BuyerReference)"/>
      <assert id="ACME-2" flag="warning" test="string-length($ref) le $max">The buyer reference <value-of select="$ref"/> is longer than <value-of select="$max"/> characters.</assert>
      <report id="ACME-3" test="en:ProjectReference">The <name path="en:ProjectReference"/> is not used by us.</report>
    </rule>
    <rule context="en:BillingDocument">
      <report id="NEVER" test="true()">Only the first rule of a pattern matches a node.</report>
    </rule>
  </pattern>
  <pattern>
    <rule context="en:Note/en:Content">
      <assert id="ACME-4" test="string-length(.) lt 20">A note is too long.</assert>
    </rule>
  </pattern>
</schema>`

func TestProfileRulesSchematron(t *testing.T) {
	rs, err := CompileRules("acme.sch", []byte(buyerRefSchematron), RuleLimits{})
	if err != nil {
		t.Fatal(err)
	}
	r := checkProfile(t, plainUBL, &Profile{Rules: rs})
	got := map[string]Finding{}
	for _, f := range r.Findings {
		if _, ok := got[f.Rule]; !ok && f.Source == SourceProfile {
			got[f.Rule] = f
		}
	}
	if len(got) != 2 {
		t.Fatalf("findings of the profile = %+v", got)
	}
	if f := got["ACME-3"]; f.Severity != Fatal || f.Message != "The ProjectReference is not used by us." {
		t.Errorf("ACME-3 = %+v", f)
	}
	if f := got["ACME-4"]; f.BillingLocation != "/BillingDocument[1]/Note[1]/Content[1]" {
		t.Errorf("ACME-4 = %+v", f)
	}
	// With a longer reference ACME-2 fires as a warning.
	data, _ := os.ReadFile(plainUBL)
	data = []byte(strings.Replace(string(data), "4711-BR", "4711-BR-VERY-LONG", 1))
	rep, err := shared(t).CheckWith(context.Background(), data, Options{Language: "en", Profile: &Profile{Rules: rs}})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range rep.Findings {
		if f.Rule == "ACME-2" {
			found = f.Severity == Warning && f.Message == "The buyer reference 4711-BR-VERY-LONG is longer than 10 characters."
		}
	}
	if !found {
		t.Errorf("ACME-2 missing or wrong: %+v", rep.Findings)
	}
}

func TestCompileRulesRefused(t *testing.T) {
	head := `<xsl:stylesheet version="3.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" xmlns:svrl="http://purl.oclc.org/dsdl/svrl">`
	cases := map[string]string{
		"document()":          head + `<xsl:template match="/"><xsl:copy-of select="document('/etc/passwd')"/></xsl:template></xsl:stylesheet>`,
		"doc()":               head + `<xsl:template match="/"><xsl:value-of select="fn:doc('file:///etc/passwd')" xmlns:fn="http://www.w3.org/2005/xpath-functions"/></xsl:template></xsl:stylesheet>`,
		"unparsed-text()":     head + `<xsl:template match="/"><x a="{unparsed-text('/etc/hostname')}"/></xsl:template></xsl:stylesheet>`,
		"xsl:include":         head + `<xsl:include href="other.xsl"/></xsl:stylesheet>`,
		"xsl:result-document": head + `<xsl:template match="/"><xsl:result-document href="x.xml"><a/></xsl:result-document></xsl:template></xsl:stylesheet>`,
		"environment":         head + `<xsl:template match="/"><xsl:value-of select="environment-variable('HOME')"/></xsl:template></xsl:stylesheet>`,
		"no XSLT":             `<a/>`,
		"broken":              head + `<xsl:template match="/">`,
		"DTD":                 `<!DOCTYPE x [<!ENTITY e "x">]>` + head + `</xsl:stylesheet>`,
		"compile":             head + `<xsl:template match="/"><xsl:value-of select="1 +"/></xsl:template></xsl:stylesheet>`,
		"endless":             head + `<xsl:template match="/"><xsl:call-template name="loop"/></xsl:template><xsl:template name="loop"><xsl:call-template name="loop"/></xsl:template></xsl:stylesheet>`,
		"no SVRL":             head + `<xsl:output method="text"/><xsl:template match="/">plain &lt;text</xsl:template></xsl:stylesheet>`,
		"schematron include":  `<schema xmlns="http://purl.oclc.org/dsdl/schematron"><include href="x.sch"/></schema>`,
		"schematron doc":      `<schema xmlns="http://purl.oclc.org/dsdl/schematron"><pattern><rule context="/"><assert test="doc-available('x')">x</assert></rule></pattern></schema>`,
		"schematron xslt1":    `<schema xmlns="http://purl.oclc.org/dsdl/schematron" queryBinding="exslt"><pattern><rule context="/"><assert test="true()">x</assert></rule></pattern></schema>`,
	}
	for name, src := range cases {
		if _, err := CompileRules(name, []byte(src), RuleLimits{}); err == nil {
			t.Errorf("%s: compiled", name)
		}
	}
	if _, err := CompileRules("big", make([]byte, MaxRuleSize+1), RuleLimits{}); err == nil {
		t.Error("a too large rule set compiled")
	}
}

func TestProfileRulesLimits(t *testing.T) {
	// The rules pass the trial run on an empty document but loop on an
	// invoice: the run stops at its limit and is a fatal finding.
	src := `<xsl:stylesheet version="3.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" xmlns:svrl="http://purl.oclc.org/dsdl/svrl"
	  xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe">
	  <xsl:template match="/"><svrl:schematron-output>
	    <xsl:if test="/en:BillingDocument/en:DocumentNumber"><xsl:call-template name="loop"/></xsl:if>
	  </svrl:schematron-output></xsl:template>
	  <xsl:template name="loop"><xsl:for-each select="1 to 1000"><xsl:call-template name="loop"/></xsl:for-each></xsl:template></xsl:stylesheet>`
	rs, err := CompileRules("loop.xsl", []byte(src), RuleLimits{Timeout: time.Second, MaxSteps: 100_000})
	if err != nil {
		t.Fatal(err)
	}
	r := checkProfile(t, plainUBL, &Profile{Rules: rs})
	var f *Finding
	for i := range r.Findings {
		if r.Findings[i].Source == SourceProfile {
			f = &r.Findings[i]
		}
	}
	if f == nil || f.Severity != Fatal || !strings.Contains(f.Message, "loop.xsl") || r.Verdict != VerdictReject {
		t.Fatalf("finding = %+v, verdict %v", f, r.Verdict)
	}
}

func TestValidCIUS(t *testing.T) {
	if !ValidCIUS(xrechnung30) || !ValidCIUS(zugferd2Basic) || ValidCIUS("urn:nothing") || ValidCIUS("") {
		t.Error("ValidCIUS")
	}
}

// countingRunner runs rules with RunRules and counts the runs.
type countingRunner struct{ runs atomic.Int32 }

func (c *countingRunner) RunRules(ctx context.Context, xslt, billing string, lim RuleLimits) (string, error) {
	c.runs.Add(1)
	if lim.Runner != nil {
		return "", errors.New("the runner got itself")
	}
	return RunRules(ctx, xslt, billing, lim)
}

// TestProfileRulesRunner: with a RuleRunner the rules are compiled and run
// by it only (the trial run too), with the same findings.
func TestProfileRulesRunner(t *testing.T) {
	run := &countingRunner{}
	rs, err := CompileRules("acme.xsl", []byte(vatRuleXSLT), RuleLimits{Runner: run})
	if err != nil {
		t.Fatal(err)
	}
	if rs.sheet != nil || run.runs.Load() != 1 {
		t.Fatalf("compiled here (%v) or %d trial runs", rs.sheet != nil, run.runs.Load())
	}
	r := checkProfile(t, plainUBL, &Profile{Rules: rs})
	if run.runs.Load() != 2 || r.Verdict != VerdictReject {
		t.Fatalf("%d runs, verdict %v", run.runs.Load(), r.Verdict)
	}
	found := false
	for _, f := range r.Findings {
		found = found || (f.Rule == "ACME-1" && f.Source == SourceProfile)
	}
	if !found {
		t.Fatalf("no finding ACME-1: %+v", r.Findings)
	}
	// Errors of compiling are the runner's; a forbidden call is refused
	// before it.
	if _, err := CompileRules("bad.xsl", []byte(strings.Replace(vatRuleXSLT, `<xsl:template`, `<xsl:nonsense/><xsl:template`, 1)), RuleLimits{Runner: run}); err == nil || !strings.Contains(err.Error(), "compiling") {
		t.Errorf("a broken stylesheet: %v", err)
	}
	if _, err := RunRules(context.Background(), `<xsl:stylesheet version="3.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform"><xsl:template match="/"><xsl:value-of select="doc('x')"/></xsl:template></xsl:stylesheet>`, "<a/>", RuleLimits{}); err == nil {
		t.Error("RunRules ran a forbidden call")
	}
}

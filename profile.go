package invocheck

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tim-riep/go-xslt/engine"
)

// Profile changes how a check judges an invoice, for example for one tenant
// of a server: the CIUS to check, the severity of selected rules and rules
// of its own. The zero value changes nothing. A Profile is read only during
// a check and may be shared by concurrent checks.
type Profile struct {
	// Name names the profile in the report; optional.
	Name string
	// CIUS is the specification identifier (BT-24) of a CIUS invocheck
	// checks (see KnownCIUS), for example that of XRechnung 3.0. It is
	// checked when the invoice names no CIUS, or with ForceCIUS whatever
	// the invoice names. The issue date selects the release, as for an
	// invoice that names it. Empty: the CIUS the invoice names, if any.
	CIUS string
	// ForceCIUS checks CIUS even if the invoice names another one.
	ForceCIUS bool
	// Severities sets the severity of the findings of a rule, by its
	// identifier, for example {"BR-DE-15": Warning}. Raising a severity
	// applies to every finding with that rule; lowering one applies only to
	// the findings of a CIUS, of the rules of invocheck and of the rules of
	// the profile: whether an invoice conforms to EN 16931 is no setting.
	Severities map[string]Severity
	// Rules are further rules, checked on the BillingDocument after the
	// rules of invocheck; nil for none. See CompileRules.
	Rules *RuleSet
}

// AppliedProfile says in a report what a Profile changed.
type AppliedProfile struct {
	Name string `json:"name,omitempty"`
	// CIUS is the CIUS the profile chose, empty if it chose none: the
	// invoice named its own, or the profile names none.
	CIUS string `json:"cius,omitempty"`
	// Forced is true if the profile's CIUS was checked instead of one the
	// invoice names.
	Forced bool `json:"forced,omitempty"`
	// Overrides are the severities the profile set that met findings.
	Overrides []AppliedOverride `json:"overrides,omitempty"`
	// Rules is the name of the profile's own rules, if it has any.
	Rules string `json:"rules,omitempty"`
}

// AppliedOverride is one severity the profile set, and the findings it met.
type AppliedOverride struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	// Changed is the number of findings whose severity it changed; Kept
	// those it may not lower (rules of EN 16931 and of the structure).
	Changed int `json:"changed"`
	Kept    int `json:"kept,omitempty"`
}

// active reports whether p changes anything.
func (p *Profile) active() bool {
	return p != nil && (p.CIUS != "" || len(p.Severities) > 0 || p.Rules != nil)
}

// ValidCIUS reports whether spec is the specification identifier (BT-24) of
// a CIUS invocheck checks, for Profile.CIUS.
func ValidCIUS(spec string) bool {
	for i := range cius {
		if cius[i].names(strings.TrimSpace(spec)) {
			return true
		}
	}
	return false
}

// lowerable reports whether a profile may lower the severity of a finding
// of the source.
func lowerable(s Source) bool {
	return s == SourceCIUS || s == SourceRules || s == SourceProfile
}

// applySeverities sets the severities of p on the findings and records what
// changed.
func applySeverities(p *Profile, fs []Finding) []AppliedOverride {
	if p == nil || len(p.Severities) == 0 {
		return nil
	}
	by := map[string]*AppliedOverride{}
	for i := range fs {
		f := &fs[i]
		to, ok := p.Severities[f.Rule]
		if f.Rule == "" || !ok || to == f.Severity {
			continue
		}
		o := by[f.Rule]
		if o == nil {
			o = &AppliedOverride{Rule: f.Rule, Severity: to}
			by[f.Rule] = o
		}
		// Fatal is 0: a higher number is a lower severity.
		if to > f.Severity && !lowerable(f.Source) {
			o.Kept++
			continue
		}
		from := f.Severity
		f.Original = &from
		f.Severity = to
		o.Changed++
	}
	out := make([]AppliedOverride, 0, len(by))
	for _, o := range by {
		out = append(out, *o)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Rule < out[b].Rule })
	return out
}

// RuleLimits bound a run of a RuleSet. A zero field takes the default.
type RuleLimits struct {
	// Timeout is the longest a run may take; default 5 s.
	Timeout time.Duration
	// MaxSteps is the number of instructions a run may execute; default
	// 5,000,000.
	MaxSteps int64
	// MaxOutputBytes bounds the SVRL report of a run; default 4 MiB.
	MaxOutputBytes int64
	// Runner, if set, compiles and runs the rules elsewhere, for example
	// in a child process bounded in memory: a run's steps are counted,
	// but not the memory they take, so rules of an untrusted author can
	// exhaust the memory of the process they run in with a handful of
	// steps (a string doubled forty times). nil: in this process.
	Runner RuleRunner
}

// RuleRunner compiles and runs the XSLT of a RuleSet (a Schematron schema
// already converted) on a BillingDocument within lim, as RunRules does,
// and returns the SVRL. It enforces lim.Timeout itself. A RuleRunner is
// safe for concurrent use.
type RuleRunner interface {
	RunRules(ctx context.Context, xslt, billing string, lim RuleLimits) (string, error)
}

func (l RuleLimits) withDefaults() RuleLimits {
	if l.Timeout <= 0 {
		l.Timeout = 5 * time.Second
	}
	if l.MaxSteps <= 0 {
		l.MaxSteps = 5_000_000
	}
	if l.MaxOutputBytes <= 0 {
		l.MaxOutputBytes = 4 << 20
	}
	return l
}

// MaxRuleSize is the largest source of a RuleSet in bytes.
const MaxRuleSize = 1 << 20

// RuleSet is a set of rules of a Profile: an XSLT stylesheet that reads a
// BillingDocument and reports as SVRL, like rules/invocheck-rules.xsl, or a
// Schematron schema of the subset CompileRules describes. It is compiled
// once and safe for concurrent use.
type RuleSet struct {
	name   string
	sheet  *engine.Stylesheet // nil with a Runner
	xslt   string             // the stylesheet, for a Runner
	limits RuleLimits
}

// Name returns the name the RuleSet was compiled with.
func (rs *RuleSet) Name() string { return rs.name }

// CompileRules compiles rules for a Profile from src: an XSLT stylesheet
// whose output is SVRL (each svrl:failed-assert a finding: @id the rule,
// @flag or @role the severity, svrl:text the message, one per xml:lang,
// @location an XPath in the BillingDocument), or an ISO Schematron schema
// with sch:ns, sch:pattern, sch:rule (@context), sch:let, sch:assert and
// sch:report (@id, @flag or @role, text with sch:value-of and sch:name),
// in the query binding xslt2 or xslt3.
//
// The rules run in a sandbox: they may read nothing but the
// BillingDocument. Stylesheets that load documents or modules
// (document(), doc(), unparsed-text(), collection(), fn:transform,
// xsl:import, xsl:include, xsl:result-document, xsl:source-document,
// xsl:evaluate, environment variables) are refused, files and the network
// are closed to them besides, and every run is bounded by lim. CompileRules
// also runs the rules once on an empty BillingDocument to see that they
// report readable SVRL.
func CompileRules(name string, src []byte, lim RuleLimits) (*RuleSet, error) {
	if len(src) == 0 {
		return nil, errors.New("invocheck: the rules are empty")
	}
	if len(src) > MaxRuleSize {
		return nil, fmt.Errorf("invocheck: the rules are larger than %d bytes", MaxRuleSize)
	}
	src = trimBOM(src)
	root, err := rootName(src)
	if err != nil {
		return nil, fmt.Errorf("invocheck: the rules are no well-formed XML: %w", err)
	}
	text := string(src)
	switch root {
	case xml.Name{Space: nsSchematron, Local: "schema"}:
		if text, err = schematronToXSLT(src); err != nil {
			return nil, fmt.Errorf("invocheck: the Schematron: %w", err)
		}
	case xml.Name{Space: nsXSLT, Local: "stylesheet"}, xml.Name{Space: nsXSLT, Local: "transform"}:
	default:
		return nil, fmt.Errorf("invocheck: the rules are neither XSLT nor ISO Schematron (root element {%s}%s)", root.Space, root.Local)
	}
	if err := sandboxed(text); err != nil {
		return nil, fmt.Errorf("invocheck: the rules: %w", err)
	}
	rs := &RuleSet{name: name, xslt: text, limits: lim.withDefaults()}
	if lim.Runner == nil {
		sheet, err := compileSheet(text)
		if err != nil {
			return nil, err
		}
		rs.sheet = sheet
	}
	out, err := rs.run(context.Background(), `<BillingDocument xmlns="`+nsBilling+`"/>`)
	if err != nil {
		return nil, fmt.Errorf("invocheck: a trial run of the rules: %w", err)
	}
	if _, err := parseSVRL(out, "en", SourceProfile); err != nil {
		return nil, fmt.Errorf("invocheck: the rules report no readable SVRL: %w", err)
	}
	return rs, nil
}

// compileSheet compiles the XSLT of rules.
func compileSheet(text string) (*engine.Stylesheet, error) {
	sheet, diags := engine.Compile(engine.Request{Stylesheet: text})
	if sheet == nil {
		var msgs []string
		for _, d := range diags {
			if d.Severity == engine.SeverityError {
				msgs = append(msgs, fmt.Sprintf("%d:%d: %s", d.Line, d.Col, d.Message))
			}
		}
		return nil, fmt.Errorf("invocheck: compiling the rules: %s", strings.Join(msgs, "; "))
	}
	return sheet, nil
}

// RunRules compiles the XSLT of rules (as a RuleRunner gets it) and runs
// it on a BillingDocument within lim, in this process: a RuleRunner's
// child process calls it.
func RunRules(ctx context.Context, xslt, billing string, lim RuleLimits) (string, error) {
	if err := sandboxed(xslt); err != nil {
		return "", fmt.Errorf("invocheck: the rules: %w", err)
	}
	sheet, err := compileSheet(xslt)
	if err != nil {
		return "", err
	}
	return runSheet(ctx, sheet, billing, lim.withDefaults())
}

// run runs the rules on a BillingDocument within their limits.
func (rs *RuleSet) run(ctx context.Context, billing string) (string, error) {
	if rs.sheet == nil {
		// The runner keeps the time limit, from when the run starts (it
		// may wait for room first).
		lim := rs.limits
		lim.Runner = nil
		return rs.limits.Runner.RunRules(ctx, rs.xslt, billing, lim)
	}
	return runSheet(ctx, rs.sheet, billing, rs.limits)
}

func runSheet(ctx context.Context, sheet *engine.Stylesheet, billing string, lim RuleLimits) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, lim.Timeout)
	defer cancel()
	res := sheet.TransformContext(ctx, engine.TransformRequest{
		Source: billing,
		Limits: engine.Limits{MaxSteps: lim.MaxSteps, MaxDepth: 2000, MaxOutputBytes: lim.MaxOutputBytes},
	})
	var msgs []string
	for _, d := range res.Diagnostics {
		if d.Severity == engine.SeverityError {
			msgs = append(msgs, d.Message)
		}
	}
	if len(msgs) > 0 {
		return "", errors.New(strings.Join(msgs, "; "))
	}
	return res.Output, nil
}

// findings runs the rules on a BillingDocument. A run that fails is one
// fatal finding: rules that could not be checked are not met.
func (rs *RuleSet) findings(ctx context.Context, billing []byte, lang string) ([]Finding, error) {
	out, err := rs.run(ctx, string(billing))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return []Finding{{Severity: Fatal, Source: SourceProfile, Message: msg(lang, "profilefailed", rs.name, err)}}, nil
	}
	fs, err := parseSVRL(out, lang, SourceProfile)
	if err != nil {
		return []Finding{{Severity: Fatal, Source: SourceProfile, Message: msg(lang, "profilefailed", rs.name, err)}}, nil
	}
	return fs, nil
}

const (
	nsXSLT       = "http://www.w3.org/1999/XSL/Transform"
	nsSchematron = "http://purl.oclc.org/dsdl/schematron"
)

// rootName returns the name of the root element of an XML document.
func rootName(src []byte) (xml.Name, error) {
	dec := xml.NewDecoder(bytes.NewReader(src))
	for {
		tok, err := dec.Token()
		if err != nil {
			return xml.Name{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			return t.Name, nil
		case xml.Directive:
			return xml.Name{}, errors.New("a DTD is not allowed")
		}
	}
}

// forbiddenCalls are the functions that read beyond the source document or
// the process.
var forbiddenCalls = regexp.MustCompile(`(?:^|[^\w.-])(?:fn:|Q\{[^}]*\})?(document|doc|doc-available|unparsed-text|unparsed-text-lines|unparsed-text-available|collection|uri-collection|transform|load-xquery-module|environment-variable|available-environment-variables|json-doc|function-lookup)\s*\(`)

// forbiddenElements are the XSLT instructions that read or write beyond
// the source document.
var forbiddenElements = map[string]bool{
	"import": true, "include": true, "import-schema": true, "result-document": true,
	"source-document": true, "evaluate": true, "use-package": true,
}

// sandboxed refuses a stylesheet that could read more than its source.
func sandboxed(text string) error {
	dec := xml.NewDecoder(strings.NewReader(text))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.Directive:
			return errors.New("a DTD is not allowed")
		case xml.StartElement:
			if t.Name.Space == nsXSLT && forbiddenElements[t.Name.Local] {
				return fmt.Errorf("xsl:%s is not allowed", t.Name.Local)
			}
			for _, a := range t.Attr {
				if m := forbiddenCalls.FindStringSubmatch(a.Value); m != nil {
					return fmt.Errorf("%s() is not allowed", m[1])
				}
			}
		case xml.CharData:
			if m := forbiddenCalls.FindStringSubmatch(string(t)); m != nil {
				return fmt.Errorf("%s() is not allowed", m[1])
			}
		}
	}
}

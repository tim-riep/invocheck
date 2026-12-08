// Package invocheck checks electronic invoices against EN 16931.
//
// It takes an invoice as XML in one of the syntaxes UBL 2.1 (Invoice,
// CreditNote), UN/CEFACT CII D16B or BillingDocument, recognises the
// syntax, checks what the mapping to the core model needs, maps the invoice
// to the BillingDocument format, validates it against the
// XSD 1.1 schema that holds all business rules of EN 16931, and renders the
// result as an HTML page with the findings next to the invoice.
//
// All business knowledge lives in the embedded schema and stylesheets
// (schema, mapping, visualization). The Go code only runs them, with
// github.com/tim-riep/go-xslt.
//
//	c, err := invocheck.New(invocheck.Options{Language: "en"})
//	if err != nil { ... }
//	defer c.Close()
//	report, err := c.Check(ctx, data)
package invocheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tim-riep/go-xslt/engine"
)

// Options configure a Checker.
type Options struct {
	// Language of the messages and the HTML report: "de" (default) or "en".
	Language string
	// SkipHTML leaves Report.HTML empty. The HTML report is built by
	// default.
	SkipHTML bool
	// MaxInputSize is the largest input in bytes. 0 means 64 MiB, a
	// negative value no limit.
	MaxInputSize int64
	// MaxNodes is the most nodes of an input: elements, attributes, text,
	// comments and processing instructions. 0 means 4,000,000, a
	// negative value no limit. The XSLT engine holds the whole input as a
	// tree of roughly 250 bytes per node, so this bounds the memory of
	// one check better than MaxInputSize alone: 64 MiB of empty elements
	// are 16 million nodes. An invoice line has some hundred nodes.
	MaxNodes int
	// Profile changes how invoices are judged: the CIUS to check, the
	// severity of rules and rules of its own; nil for none. See Profile.
	Profile *Profile
}

const (
	defaultMaxInputSize = 64 << 20
	defaultMaxNodes     = 4_000_000
)

// syntax holds the compiled stylesheets of one syntax.
type syntax struct {
	checks, toBilling *engine.Stylesheet
}

// Checker checks invoices. It compiles all stylesheets once in New and is
// safe for concurrent use. Close removes its temporary files.
type Checker struct {
	opts   Options
	dir    string // private copy of the artefacts on disk
	schema string // text of the entry schema
	ubl    syntax
	cii    syntax
	html   *engine.Stylesheet
	rules  *engine.Stylesheet
	toUBL  *engine.Stylesheet            // BillingDocument to UBL, for the CIUS
	toCII  *engine.Stylesheet            // BillingDocument to CII, for a CIUS of CII
	cius   map[string]*engine.Stylesheet // by the paths UBL and CII of a CIUS

	ciusSchemas map[string]string // text of the schema CIISchema of a CIUS

	cen         map[string]*engine.Stylesheet // by the paths UBL and CII of a release of CEN
	cenMessages ciusMessages                  // German texts of the rules of CEN

	ciusMessages map[string]ciusMessages // by the path Messages of a CIUS

	closeOnce sync.Once
	closeErr  error
}

// New compiles the artefacts.
func New(opts Options) (*Checker, error) {
	lang, err := normLanguage(opts.Language)
	if err != nil {
		return nil, err
	}
	opts.Language = lang
	if opts.MaxInputSize == 0 {
		opts.MaxInputSize = defaultMaxInputSize
	}
	if opts.MaxNodes == 0 {
		opts.MaxNodes = defaultMaxNodes
	}

	dir, err := os.MkdirTemp("", "invocheck-")
	if err != nil {
		return nil, fmt.Errorf("invocheck: temporary directory: %w", err)
	}
	c := &Checker{opts: opts, dir: dir, cius: map[string]*engine.Stylesheet{}, ciusSchemas: map[string]string{}, ciusMessages: map[string]ciusMessages{}, cen: map[string]*engine.Stylesheet{}}
	if err := extractAssets(dir); err != nil {
		c.Close()
		return nil, fmt.Errorf("invocheck: writing the artefacts: %w", err)
	}
	b, err := assets.ReadFile(entrySchema)
	if err != nil {
		c.Close()
		return nil, err
	}
	c.schema = string(b)

	// Compiling takes most of the time of New, so all stylesheets compile
	// at once.
	jobs := []struct {
		dst  **engine.Stylesheet
		path string // embedded asset
	}{
		{&c.ubl.checks, ublDir + "/ubl-checks.xsl"},
		{&c.ubl.toBilling, ublDir + "/ubl-to-billing.xsl"},
		{&c.cii.checks, ciiDir + "/cii-checks.xsl"},
		{&c.cii.toBilling, ciiDir + "/cii-to-billing.xsl"},
		{&c.html, visualDir + "/billing-to-html.xsl"},
		{&c.rules, rulesDir + "/invocheck-rules.xsl"},
	}
	jobs = append(jobs, struct {
		dst  **engine.Stylesheet
		path string
	}{&c.toUBL, ublDir + "/billing-to-ubl.xsl"}, struct {
		dst  **engine.Stylesheet
		path string
	}{&c.toCII, ciiDir + "/billing-to-cii.xsl"})
	cenSheets := make([]*engine.Stylesheet, 2*len(releases))
	for i := range releases {
		for k, path := range []string{releases[i].UBL, releases[i].CII} {
			jobs = append(jobs, struct {
				dst  **engine.Stylesheet
				path string
			}{&cenSheets[2*i+k], path})
		}
	}
	ciusSheets := make([]*engine.Stylesheet, 2*len(cius))
	for i := range cius {
		for k, path := range []string{cius[i].UBL, cius[i].CII} {
			if path == "" {
				continue
			}
			jobs = append(jobs, struct {
				dst  **engine.Stylesheet
				path string
			}{&ciusSheets[2*i+k], path})
		}
	}
	errs := make([]error, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			*j.dst, errs[i] = c.compile(j.path)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		c.Close()
		return nil, err
	}
	for i := range releases {
		c.cen[releases[i].UBL], c.cen[releases[i].CII] = cenSheets[2*i], cenSheets[2*i+1]
	}
	if c.cenMessages, err = readCIUSMessages(cenDir + "/messages.xml"); err != nil {
		c.Close()
		return nil, fmt.Errorf("invocheck: texts of CEN: %w", err)
	}
	for i := range cius {
		c.cius[cius[i].UBL], c.cius[cius[i].CII] = ciusSheets[2*i], ciusSheets[2*i+1]
		if p := cius[i].CIISchema; p != "" {
			b, err := assets.ReadFile(p)
			if err != nil {
				c.Close()
				return nil, err
			}
			c.ciusSchemas[p] = string(b)
		}
		m, err := readCIUSMessages(cius[i].Messages)
		if err != nil {
			c.Close()
			return nil, fmt.Errorf("invocheck: texts of %s: %w", cius[i].Name, err)
		}
		c.ciusMessages[cius[i].Messages] = m
	}
	return c, nil
}

// compile compiles an embedded stylesheet from the private copy, so that its
// includes resolve.
func (c *Checker) compile(path string) (*engine.Stylesheet, error) {
	file := filepath.Join(c.dir, filepath.FromSlash(path))
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("invocheck: %w", err)
	}
	sheet, diags := engine.Compile(engine.Request{Stylesheet: string(b), BaseDir: filepath.Dir(file)})
	if sheet == nil {
		var msgs []string
		for _, d := range diags {
			if d.Severity == engine.SeverityError {
				msgs = append(msgs, fmt.Sprintf("%d:%d: %s", d.Line, d.Col, d.Message))
			}
		}
		return nil, fmt.Errorf("invocheck: compiling %s: %s", filepath.Base(file), strings.Join(msgs, "; "))
	}
	return sheet, nil
}

// Close removes the temporary files of the Checker. It may be called more
// than once. The Checker must not be used afterwards.
func (c *Checker) Close() error {
	c.closeOnce.Do(func() {
		if c.dir != "" {
			c.closeErr = os.RemoveAll(c.dir)
		}
	})
	return c.closeErr
}

// Options returns the options of the Checker, with defaults filled in.
func (c *Checker) Options() Options { return c.opts }

func normLanguage(lang string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "", "de":
		return "de", nil
	case "en":
		return "en", nil
	}
	return "", fmt.Errorf("invocheck: unsupported language %q, use de or en", lang)
}

// Check checks one invoice in the language of the options. An error is only
// returned if the check itself could not be done (ctx was cancelled); every
// problem of the input, including a file that is no XML, is a finding.
func (c *Checker) Check(ctx context.Context, data []byte) (*Report, error) {
	return c.check(ctx, data, c.opts.Language, c.opts.SkipHTML, c.opts.Profile)
}

// CheckLanguage is Check in another language than that of the options. It
// uses the same compiled stylesheets, so switching the language is cheap.
func (c *Checker) CheckLanguage(ctx context.Context, data []byte, lang string) (*Report, error) {
	l, err := normLanguage(lang)
	if err != nil {
		return nil, err
	}
	return c.check(ctx, data, l, c.opts.SkipHTML, c.opts.Profile)
}

// CheckWith is Check with the Language, SkipHTML and Profile of o instead
// of those of the Checker's options; the other fields of o are ignored. It uses the
// same compiled stylesheets, so a server can build the HTML report for some
// requests only.
func (c *Checker) CheckWith(ctx context.Context, data []byte, o Options) (*Report, error) {
	l, err := normLanguage(o.Language)
	if err != nil {
		return nil, err
	}
	return c.check(ctx, data, l, o.SkipHTML, o.Profile)
}

// Check is a convenience that creates a Checker, checks one invoice and
// closes it again. Compiling takes far longer than a check, so use a
// Checker for more than one invoice.
func Check(ctx context.Context, data []byte, opts Options) (*Report, error) {
	c, err := New(opts)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return c.Check(ctx, data)
}

func (c *Checker) check(ctx context.Context, data []byte, lang string, skipHTML bool, p *Profile) (*Report, error) {
	start := time.Now()
	r := &Report{Language: lang}
	if !p.active() {
		p = nil
	}
	if p != nil {
		r.Profile = &AppliedProfile{Name: p.Name}
		if p.Rules != nil {
			r.Profile.Rules = p.Rules.name
		}
	}
	view := "" // the view of the invoice, once rendered
	finish := func() (*Report, error) {
		// A run stopped by ctx reports an error as a finding; the check
		// as a whole is not done then.
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if p != nil {
			r.Profile.Overrides = applySeverities(p, r.Findings)
		}
		r.Valid, r.Verdict = verdict(r)
		if r.BillingDocument != nil {
			r.Document = documentOf(r.BillingDocument)
		}
		if !skipHTML {
			r.HTML = c.renderHTML(r, lang, view)
		}
		r.Duration = time.Since(start)
		return r, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	data = trimBOM(data)
	if max := c.opts.MaxInputSize; max > 0 && int64(len(data)) > max {
		r.Findings = append(r.Findings, Finding{Severity: Fatal, Source: SourceInput, Message: msg(lang, "toolarge", len(data), max)})
		return finish()
	}
	// A PDF (ZUGFeRD, Factur-X) is checked by the invoice XML it embeds.
	if IsPDF(data) {
		xmlData, cont, fs := c.fromPDF(data, lang)
		r.Container = cont
		r.Findings = append(r.Findings, fs...)
		if xmlData == nil {
			return finish()
		}
		data = trimBOM(xmlData)
	}
	format, ierr := detect(data, c.opts.MaxNodes)
	r.Format = format
	if ierr == nil && r.Container != nil {
		lf := levelFinding(r.Container, data, format, lang)
		positions := elementPositions(data)
		for i := range lf {
			if p, ok := positions[lf[i].Location]; ok {
				lf[i].Line, lf[i].Col = p.line, p.col
			}
		}
		r.Findings = append(r.Findings, lf...)
	}
	if ierr == nil && format == BillingDocument {
		// EN 16931 is checked with the artefacts of CEN, which know UBL and
		// CII only.
		ierr = &inputError{key: "billing-not-accepted"}
	}
	if ierr != nil {
		r.Findings = append(r.Findings, Finding{Severity: Fatal, Source: SourceInput, Message: msg(lang, ierr.key, ierr.args...), Line: ierr.line, Col: ierr.col})
		return finish()
	}
	source := string(data)

	// The syntax checks and the mapping to the BillingDocument of the report.
	// Their findings are warnings: they say what the report cannot show.
	syn := &c.ubl
	if format == CII {
		syn = &c.cii
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if out, err := transformContext(ctx, syn.checks, source, nil); err != nil {
		r.Findings = append(r.Findings, Finding{Severity: Warning, Source: SourceSyntax, Message: msg(lang, "syntaxfailed", err)})
	} else {
		fs, err := parseSVRL(out, lang, SourceSyntax)
		if err != nil {
			return nil, fmt.Errorf("invocheck: reading the report of the syntax checks: %w", err)
		}
		for i := range fs {
			fs[i].Severity = Warning
		}
		r.Findings = append(r.Findings, fs...)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if out, err := transformContext(ctx, syn.toBilling, source, nil); err != nil {
		r.Findings = append(r.Findings, Finding{Severity: Warning, Source: SourceMapping, Message: msg(lang, "mappingfailed", err)})
	} else {
		r.BillingDocument = []byte(out)
	}

	// EN 16931, with the artefacts of CEN on the invoice itself.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	en, err := c.checkEN16931(ctx, r, data, format, lang)
	if err != nil {
		return nil, err
	}
	r.Findings = append(r.Findings, en...)

	// The structure of the BillingDocument, the rules of invocheck and the
	// CIUS.
	if r.BillingDocument != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		found := c.validate(ctx, string(r.BillingDocument), lang)
		for i := range found {
			found[i].Severity = Warning
		}
		// The rules of invocheck, on the same BillingDocument.
		if out, err := transformContext(ctx, c.rules, string(r.BillingDocument), nil); err != nil {
			found = append(found, Finding{Severity: Fatal, Source: SourceRules, Message: msg(lang, "rulesfailed", err)})
		} else {
			fs, err := parseSVRL(out, lang, SourceRules)
			if err != nil {
				return nil, fmt.Errorf("invocheck: reading the report of the rules: %w", err)
			}
			for _, f := range fs {
				// A profile of ZUGFeRD that is no invoice explains the
				// errors against EN 16931: it comes first.
				if f.Rule == "BR-INVOCHECK-4" {
					found = append([]Finding{f}, found...)
				} else {
					found = append(found, f)
				}
			}
		}
		// The rules of the profile, on the same BillingDocument.
		if p != nil && p.Rules != nil {
			fs, err := p.Rules.findings(ctx, r.BillingDocument, lang)
			if err != nil {
				return nil, err
			}
			found = append(found, fs...)
		}
		// The rules of the CIUS the invoice names, or the profile.
		late, err := c.checkCIUS(ctx, r, r.BillingDocument, data, format, lang, &found, p)
		if err != nil {
			return nil, err
		}
		// The view knows the business term of every value. It is needed
		// for the report, and to place findings about a business term.
		if !skipHTML || aboutTerms(found) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			view = c.renderView(ctx, r.BillingDocument, lang)
		}
		placeInSource(found, r.BillingDocument, data, valueTags(view), false)
		r.BillingDocument = withoutSourcePaths(r.BillingDocument)
		r.Findings = append(r.Findings, found...)
		r.Findings = append(r.Findings, late...)
	}

	return finish()
}

// checkCIUS checks the rules of the CIUS the BillingDocument of r names,
// with the stylesheets of the publisher on the original document; a
// BillingDocument is checked as the UBL the mapping writes from it. A CIUS
// that does not apply on the issue date gives a warning in found. The
// findings of the CIUS are returned: their locations are paths of the
// original document already, and BillingLocation is found through the
// source paths of the mapping.
func (c *Checker) checkCIUS(ctx context.Context, r *Report, billing, data []byte, format Format, lang string, found *[]Finding, p *Profile) ([]Finding, error) {
	spec, issued := billingFacts(billing)
	ci, applies := ciusForSpec(spec, issued)
	// A profile checks its CIUS if the invoice names none (or only EN
	// 16931), or always if forced.
	if p != nil && p.CIUS != "" && (p.ForceCIUS || ci == nil || ci.Shared) {
		if pc, pa := ciusForSpec(p.CIUS, issued); pc != nil && (ci == nil || pc.Name != ci.Name || !applies) {
			r.Profile.Forced = ci != nil && !ci.Shared && !pc.names(strings.TrimSpace(spec))
			ci, applies = pc, pa
			r.Profile.CIUS = pc.Name
		}
	}
	if ci == nil {
		if name, ok := notIncluded[strings.TrimSpace(spec)]; ok {
			*found = append(*found, Finding{
				Severity: Warning, Source: SourceCIUS,
				Message:  msg(lang, "cius-not-included", name),
				Location: "/BillingDocument[1]/ProcessControl[1]/SpecificationIdentifier[1]",
			})
		}
		return nil, nil
	}
	if !applies {
		if ci.Shared {
			return nil, nil
		}
		*found = append(*found, Finding{
			Rule: "BR-INVOCHECK-3", Severity: Warning, Source: SourceRules,
			Message:  msg(lang, "cius-out-of-time", ci.Name, ci.period(lang), formatDate(strings.TrimSpace(issued), lang)),
			Location: "/BillingDocument[1]/ProcessControl[1]/SpecificationIdentifier[1]",
		})
		return nil, nil
	}
	failed := func(err error) ([]Finding, error) {
		return []Finding{{Severity: Fatal, Source: SourceCIUS, Message: msg(lang, "ciusfailed", ci.Name, err)}}, nil
	}
	// The syntax the rules run on: that of the invoice, or for a
	// BillingDocument UBL, or CII if the CIUS has rules for CII only.
	asCII := format == CII || (format == BillingDocument && ci.UBL == "")
	sheet, schema := c.cius[ci.UBL], ""
	if asCII {
		sheet, schema = c.cius[ci.CII], c.ciusSchemas[ci.CIISchema]
	}
	// A CIUS with the identifier of EN 16931 applies only to an invoice in
	// its syntax.
	if ci.Shared && sheet == nil {
		return nil, nil
	}
	if sheet == nil {
		*found = append(*found, Finding{
			Severity: Warning, Source: SourceCIUS,
			Message:  msg(lang, "cius-syntax", ci.Name, format.String()),
			Location: "/BillingDocument[1]/ProcessControl[1]/SpecificationIdentifier[1]",
		})
		return nil, nil
	}
	r.CIUS = ci.Name
	doc := data
	// paths maps every element of a BillingDocument to the path of the
	// element of the checked document it comes from.
	paths := sourcePaths(billing)
	if format == BillingDocument {
		to, back := c.toUBL, c.ubl.toBilling
		if asCII {
			to, back = c.toCII, c.cii.toBilling
		}
		written, err := transformContext(ctx, to, string(data), nil)
		if err != nil {
			return failed(err)
		}
		doc = []byte(written)
		again, err := transformContext(ctx, back, written, nil)
		if err != nil {
			return failed(err)
		}
		paths = sourcePaths([]byte(again))
	}
	var fs []Finding
	if schema != "" {
		fs = c.validateCIUS(ctx, ci, schema, doc, lang)
	}
	out, err := transformContext(ctx, sheet, string(doc), nil)
	if err != nil {
		return failed(err)
	}
	// The rules of EN 16931 in the rules of a CIUS have the texts of CEN.
	rules, err := ci.findings(out, lang, c.ciusMessages[ci.Messages], c.cenMessages)
	if err != nil {
		return nil, fmt.Errorf("invocheck: reading the report of %s: %w", ci.Name, err)
	}
	fs = append(fs, rules...)
	billingOf := invertPaths(paths)
	positions := elementPositions(data)
	for i := range fs {
		f := &fs[i]
		f.BillingLocation = billingOf(f.Location)
		if format == BillingDocument {
			// The UBL exists only here: the place is that in the input.
			f.Location = f.BillingLocation
			if f.Location == "" {
				f.Location = "/BillingDocument[1]"
			}
		}
		if p, ok := positions[f.Location]; ok {
			f.Line, f.Col = p.line, p.col
		}
	}
	return fs, nil
}

// checkEN16931 checks EN 16931 with the release of CEN that applies on the
// issue date, on the invoice itself. An issue date before the first release
// gives a warning (BR-INVOCHECK-5). The locations are those of the invoice;
// BillingLocation is found through the source paths of the mapping.
func (c *Checker) checkEN16931(ctx context.Context, r *Report, data []byte, format Format, lang string) ([]Finding, error) {
	issued := issueDate(data, format)
	rel, applies := releaseFor(issued)
	var out []Finding
	if !applies {
		out = append(out, Finding{
			Rule: "BR-INVOCHECK-5", Severity: Warning, Source: SourceRules,
			Message: msg(lang, "en16931-before", formatDate(issued, lang), rel.Name(), rel.ValidFrom.Format(dateLayout(lang))),
		})
	}
	sheet := c.cen[rel.UBL]
	if format == CII {
		sheet = c.cen[rel.CII]
	}
	report, err := transformContext(ctx, sheet, string(data), nil)
	if err != nil {
		return append(out, Finding{Severity: Fatal, Source: SourceEN16931, Message: msg(lang, "en16931failed", rel.Name(), err)}), nil
	}
	r.EN16931 = rel.Name()
	fs, err := parseSVRL(report, lang, SourceEN16931)
	if err != nil {
		return nil, fmt.Errorf("invocheck: reading the report of %s: %w", rel.Name(), err)
	}
	var billingOf func(string) string
	if r.BillingDocument != nil {
		billingOf = invertPaths(sourcePaths(r.BillingDocument))
	}
	positions := elementPositions(data)
	for i := range fs {
		f := &fs[i]
		if t, ok := c.cenMessages[f.Rule][lang]; ok {
			f.Message = t
		} else {
			f.Message = idPrefix.ReplaceAllString(f.Message, "")
		}
		f.Location = kositLocation(f.Location)
		if billingOf != nil {
			f.BillingLocation = billingOf(f.Location)
		}
		if p, ok := positions[f.Location]; ok {
			f.Line, f.Col = p.line, p.col
		}
	}
	for i, f := range out {
		if f.Rule == "BR-INVOCHECK-5" {
			out[i].Location = issueLocation(format)
		}
	}
	return append(out, fs...), nil
}

// issueLocation is the place of the issue date in the syntax.
func issueLocation(format Format) string {
	switch format {
	case CII:
		return "/rsm:CrossIndustryInvoice[1]/rsm:ExchangedDocument[1]/ram:IssueDateTime[1]/udt:DateTimeString[1]"
	case UBLCreditNote:
		return "/CreditNote[1]/cbc:IssueDate[1]"
	}
	return "/Invoice[1]/cbc:IssueDate[1]"
}

// verdict judges a report: the fatal findings of a CIUS or of the rules of a
// profile do not make an invoice invalid, they make it one to reject.
func verdict(r *Report) (bool, Verdict) {
	en, cius := 0, 0
	for _, f := range r.Findings {
		if f.Severity != Fatal {
			continue
		}
		if f.Source == SourceCIUS || f.Source == SourceProfile {
			cius++
		} else {
			en++
		}
	}
	switch {
	case r.Format == Unknown || r.EN16931 == "":
		return false, VerdictUnchecked
	case en > 0:
		return false, VerdictInvalid
	case cius > 0:
		return true, VerdictReject
	}
	return true, VerdictValid
}

// aboutTerms reports whether a finding of the schema is about business terms.
func aboutTerms(fs []Finding) bool {
	for _, f := range fs {
		if f.Source == SourceSchema && len(termsOf(f.Rule)) > 0 {
			return true
		}
	}
	return false
}

// validate validates a BillingDocument against the schema. go-xslt cannot
// validate against a compiled schema (package xsd is a read-only view), so
// every call compiles it again, which is nearly all the time a validation
// takes: see BenchmarkSchemaCompile and BenchmarkValidate.
func (c *Checker) validate(ctx context.Context, doc, lang string) []Finding {
	res := engine.ValidateContext(ctx, engine.ValidateRequest{
		Schemas:  []string{c.schema},
		Instance: doc,
		Version:  engine.XSD11,
		BaseDir:  filepath.Join(c.dir, filepath.FromSlash(schemaDir)),
		Language: lang,
	})
	var out []Finding
	for _, d := range res.Diagnostics {
		sev := Fatal
		if d.Severity == engine.SeverityWarning {
			sev = Warning
		}
		out = append(out, Finding{
			Rule:     d.Rule,
			Severity: sev,
			Source:   SourceSchema,
			Message:  d.Message,
			Location: d.Path,
			Line:     d.Line,
			Col:      d.Col,
			Code:     d.Code,
		})
	}
	return out
}

// hasFatal reports whether fs has an error.
func hasFatal(fs []Finding) bool {
	for _, f := range fs {
		if f.Severity == Fatal {
			return true
		}
	}
	return false
}

// validateCIUS validates a document against the schema of a CIUS that
// restricts its syntax. The findings have no rule; their places are those of
// the document.
func (c *Checker) validateCIUS(ctx context.Context, ci *CIUS, schema string, doc []byte, lang string) []Finding {
	res := engine.ValidateContext(ctx, engine.ValidateRequest{
		Schemas:  []string{schema},
		Instance: string(doc),
		Version:  engine.XSD11,
		BaseDir:  filepath.Join(c.dir, filepath.FromSlash(path.Dir(ci.CIISchema))),
		Language: lang,
	})
	prefixed := prefixedPaths(doc)
	var out []Finding
	for _, d := range res.Diagnostics {
		sev := Fatal
		if d.Severity == engine.SeverityWarning {
			sev = Warning
		}
		loc := prefixed[d.Path]
		if loc == "" {
			loc = d.Path
		}
		out = append(out, Finding{Severity: sev, Source: SourceCIUS, Message: d.Message, Location: loc, Code: d.Code})
	}
	return out
}

// transform runs a stylesheet and returns its output, or the errors it
// reported.
func transform(sheet *engine.Stylesheet, source string, params map[string]string) (string, error) {
	return transformContext(context.Background(), sheet, source, params)
}

// transformContext is transform that stops when ctx is done; the error then
// names ctx.Err().
func transformContext(ctx context.Context, sheet *engine.Stylesheet, source string, params map[string]string) (string, error) {
	res := sheet.TransformContext(ctx, engine.TransformRequest{Source: source, Params: params})
	var msgs []string
	for _, d := range res.Diagnostics {
		if d.Severity == engine.SeverityError {
			m := d.Message
			if d.Line > 0 {
				m = fmt.Sprintf("%s (%d:%d)", m, d.Line, d.Col)
			}
			msgs = append(msgs, m)
		}
	}
	if len(msgs) > 0 {
		return "", errors.New(strings.Join(msgs, "; "))
	}
	return res.Output, nil
}

func trimBOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

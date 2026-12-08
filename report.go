package invocheck

import (
	"fmt"
	"time"
)

// Format is the syntax of an input document.
type Format int

const (
	// Unknown means the input is not well-formed XML or not an e-invoice in
	// one of the supported syntaxes.
	Unknown Format = iota
	// UBLInvoice is an OASIS UBL 2.1 Invoice.
	UBLInvoice
	// UBLCreditNote is an OASIS UBL 2.1 CreditNote.
	UBLCreditNote
	// CII is a UN/CEFACT Cross Industry Invoice D16B.
	CII
	// BillingDocument is the XML form of the EN 16931 core model, defined
	// by the schema in schema/.
	BillingDocument
)

var formatNames = [...]string{"unknown", "ubl-invoice", "ubl-credit-note", "cii", "billing-document"}

// String returns the identifier of the format, for example "ubl-invoice".
func (f Format) String() string {
	if f < 0 || int(f) >= len(formatNames) {
		return fmt.Sprintf("Format(%d)", int(f))
	}
	return formatNames[f]
}

// Title returns the name of the format for people.
func (f Format) Title() string {
	switch f {
	case UBLInvoice:
		return "UBL 2.1 Invoice"
	case UBLCreditNote:
		return "UBL 2.1 CreditNote"
	case CII:
		return "UN/CEFACT CII D16B"
	case BillingDocument:
		return "BillingDocument (EN 16931)"
	}
	return "?"
}

// MarshalText implements encoding.TextMarshaler.
func (f Format) MarshalText() ([]byte, error) { return []byte(f.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler: it reads the
// identifier String returns.
func (f *Format) UnmarshalText(b []byte) error {
	i, err := parseName(string(b), formatNames[:], "format")
	*f = Format(i)
	return err
}

// Severity is the weight of a finding.
type Severity int

const (
	// Fatal findings make a document invalid.
	Fatal Severity = iota
	// Warning findings should be looked at but do not make it invalid.
	Warning
	// Info findings are for information only.
	Info
)

var severityNames = [...]string{"fatal", "warning", "info"}

// String returns "fatal", "warning" or "info".
func (s Severity) String() string {
	if s < 0 || int(s) >= len(severityNames) {
		return fmt.Sprintf("Severity(%d)", int(s))
	}
	return severityNames[s]
}

// Title returns the name of the severity for people in lang ("de", "en").
func (s Severity) Title(lang string) string { return msg(lang, s.String()+"-one") }

// MarshalText implements encoding.TextMarshaler.
func (s Severity) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler: it reads the
// identifier String returns.
func (s *Severity) UnmarshalText(b []byte) error {
	i, err := parseName(string(b), severityNames[:], "severity")
	*s = Severity(i)
	return err
}

// Source is the step of the check a finding comes from.
type Source int

const (
	// SourceInput: the input could not be read as an e-invoice.
	SourceInput Source = iota
	// SourceSyntax: the checks of the syntax before the mapping to the
	// BillingDocument of the report (ubl-checks.xsl, cii-checks.xsl), rules
	// UBL-MAP-n and CII-MAP-n. Warnings: the report may not show everything.
	SourceSyntax
	// SourceMapping: the mapping to BillingDocument failed.
	SourceMapping
	// SourceSchema: the validation of the BillingDocument against the schema
	// of its structure. Warnings: the report may not show everything.
	SourceSchema
	// SourceRules: the rules of invocheck beyond EN 16931, BR-INVOCHECK-n,
	// checked on the BillingDocument (rules/invocheck-rules.xsl).
	SourceRules
	// SourceCIUS: the rules of the CIUS the invoice names in BT-24, such as
	// XRechnung, see Report.CIUS.
	SourceCIUS
	// SourceEN16931: the rules of EN 16931 and its binding to the syntax,
	// checked with the validation artefacts of CEN, see Report.EN16931.
	SourceEN16931
	// SourcePDF: the PDF the invoice XML is embedded in (ZUGFeRD,
	// Factur-X), see Report.Container.
	SourcePDF
	// SourceProfile: the rules of the Profile of the check (Profile.Rules),
	// checked on the BillingDocument. Like those of a CIUS, their errors
	// make an invoice one to reject, not one against EN 16931.
	SourceProfile
)

var sourceNames = [...]string{"input", "syntax", "mapping", "schema", "rules", "cius", "en16931", "pdf", "profile"}

// String returns the identifier of the source, for example "schema".
func (s Source) String() string {
	if s < 0 || int(s) >= len(sourceNames) {
		return fmt.Sprintf("Source(%d)", int(s))
	}
	return sourceNames[s]
}

// Title returns the name of the source for people in lang ("de", "en").
func (s Source) Title(lang string) string { return msg(lang, "src-"+s.String()) }

// onBilling reports whether the findings of a source are found on the
// BillingDocument: their locations are paths there at first.
func onBilling(s Source) bool { return s == SourceSchema || s == SourceRules || s == SourceProfile }

// linked reports whether the findings of a source are linked to the values
// of the report: through their place in the BillingDocument, or the business
// terms of their rule.
func linked(s Source) bool { return onBilling(s) || s == SourceCIUS || s == SourceEN16931 }

// MarshalText implements encoding.TextMarshaler.
func (s Source) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler: it reads the
// identifier String returns.
func (s *Source) UnmarshalText(b []byte) error {
	i, err := parseName(string(b), sourceNames[:], "source")
	*s = Source(i)
	return err
}

// Finding is one problem of a document.
//
// Location, Line and Col refer to the input, also for findings of the
// schema and the rules, which are checked on the BillingDocument: the
// mapping records where every element comes from.
type Finding struct {
	// Rule is the identifier of the rule, for example BR-2, BT-3 or
	// CII-MAP-0. It is empty for structural schema errors that no business
	// rule names (a wrong type, an element out of order).
	Rule     string   `json:"rule,omitempty"`
	Severity Severity `json:"severity"`
	Source   Source   `json:"source"`
	// Message is the text of the finding in the language of the check.
	Message string `json:"message"`
	// Location is the XPath of the node of the input the finding refers to,
	// for example /Invoice[1]/cac:InvoiceLine[2]/cbc:LineExtensionAmount[1].
	// Where the element has no counterpart of its own in the input, it is
	// the nearest enclosing one.
	Location string `json:"location,omitempty"`
	// BillingLocation is the path in Report.BillingDocument of a finding of
	// the schema or the rules, for example /BillingDocument[1]/Line[2]/NetAmount[1].
	BillingLocation string `json:"billingLocation,omitempty"`
	// Line and Col locate the finding where known (1-based, 0 = unknown).
	Line int `json:"line,omitempty"`
	Col  int `json:"col,omitempty"`
	// Code is the W3C error code of a schema error, where given.
	Code string `json:"code,omitempty"`
	// Original is the severity of the finding before Profile.Severities
	// changed it; nil if it did not.
	Original *Severity `json:"originalSeverity,omitempty"`
}

// Verdict is the overall result of a check, for the receiver of an invoice.
type Verdict int

const (
	// VerdictUnchecked: the input is no e-invoice invocheck can check.
	VerdictUnchecked Verdict = iota
	// VerdictValid: the invoice conforms to EN 16931, and to the CIUS it
	// names, if any.
	VerdictValid
	// VerdictInvalid: the invoice does not conform to EN 16931.
	VerdictInvalid
	// VerdictReject: the invoice conforms to EN 16931 and is acceptable
	// under § 14 UStG, but breaks the rules of the CIUS it declares itself
	// in BT-24. Rejecting it is recommended.
	VerdictReject
)

var verdictNames = [...]string{"unchecked", "valid", "invalid", "reject"}

// String returns "unchecked", "valid", "invalid" or "reject".
func (v Verdict) String() string {
	if v < 0 || int(v) >= len(verdictNames) {
		return fmt.Sprintf("Verdict(%d)", int(v))
	}
	return verdictNames[v]
}

// MarshalText implements encoding.TextMarshaler.
func (v Verdict) MarshalText() ([]byte, error) { return []byte(v.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler: it reads the
// identifier String returns.
func (v *Verdict) UnmarshalText(b []byte) error {
	i, err := parseName(string(b), verdictNames[:], "verdict")
	*v = Verdict(i)
	return err
}

// Report is the result of a check.
type Report struct {
	Format Format `json:"format"`
	// Language is the language of the messages and the HTML, "de" or "en".
	Language string `json:"language"`
	// CIUS is the name of the CIUS whose rules were checked, because the
	// invoice names it in BT-24 and it applies on the issue date, for example
	// "XRechnung 3.0.2". Empty if none.
	CIUS string `json:"cius,omitempty"`
	// EN16931 is the name of the release of the validation artefacts of CEN
	// that checked EN 16931, chosen by the issue date, for example
	// "CEN 1.3.16". Empty if the input was not checked.
	EN16931 string `json:"en16931,omitempty"`
	// Valid is true if the invoice conforms to EN 16931: no finding is
	// fatal apart from those of a CIUS. Such an invoice is acceptable as an
	// e-invoice under § 14 UStG.
	Valid bool `json:"valid"`
	// Verdict sums the check up, see Verdict.
	Verdict Verdict `json:"verdict"`
	// Container describes the PDF the checked XML was embedded in; nil
	// for an XML input.
	Container *Container `json:"container,omitempty"`
	// Document holds the main facts of the invoice (number, date,
	// seller, buyer, total); nil if it could not be mapped.
	Document *Document `json:"document,omitempty"`
	Findings []Finding `json:"findings"`
	// Profile says what the Profile of the check changed; nil without one.
	Profile *AppliedProfile `json:"profile,omitempty"`
	// BillingDocument is the result of the mapping, or the input itself if
	// it is a BillingDocument. It is empty if no mapping was possible.
	BillingDocument []byte `json:"-"`
	// HTML is the report as one self-contained HTML page, unless
	// Options.SkipHTML is set.
	HTML     []byte        `json:"-"`
	Duration time.Duration `json:"duration"`
}

// Explanation says in a sentence what the verdict means, in the language of
// the report.
func (r *Report) Explanation() string {
	switch r.Verdict {
	case VerdictInvalid:
		return msg(r.Language, "invalid-text")
	case VerdictReject:
		if r.CIUS == "" || !r.fatalOf(SourceCIUS) || (r.Profile != nil && r.Profile.CIUS != "") {
			return msg(r.Language, "reject-profile-text")
		}
		return msg(r.Language, "reject-text", r.CIUS)
	case VerdictValid:
		if r.CIUS != "" {
			return msg(r.Language, "valid-cius-text", r.CIUS)
		}
		return msg(r.Language, "valid-text")
	}
	return ""
}

// fatalOf reports whether a finding of the source is fatal.
func (r *Report) fatalOf(s Source) bool {
	for _, f := range r.Findings {
		if f.Severity == Fatal && f.Source == s {
			return true
		}
	}
	return false
}

// Count returns the number of findings of severity s.
func (r *Report) Count(s Severity) int {
	n := 0
	for _, f := range r.Findings {
		if f.Severity == s {
			n++
		}
	}
	return n
}

// parseName returns the index of name in names.
func parseName(name string, names []string, what string) (int, error) {
	for i, n := range names {
		if n == name {
			return i, nil
		}
	}
	return 0, fmt.Errorf("invocheck: unknown %s %q", what, name)
}

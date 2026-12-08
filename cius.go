package invocheck

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strings"
	"time"
)

// CIUS is a core invoice usage specification: a specialisation of EN 16931
// with rules of its own, named by the specification identifier (BT-24) of
// an invoice. invocheck knows a fixed list of them, cius. One identifier may
// stand for several releases of the rules, one after the other: the issue
// date (BT-2) of an invoice selects the release.
type CIUS struct {
	// Name is the name for people, with the version of the rules.
	Name string
	// Specification is the specification identifier (BT-24) of the CIUS.
	Specification string
	// Aliases are further identifiers that name the same CIUS.
	Aliases []string
	// ValidFrom is the first issue date (BT-2) the CIUS applies to.
	ValidFrom time.Time
	// ValidTo is the last one, zero if it still applies.
	ValidTo time.Time
	// UBL and CII are the stylesheets of its rules in assets, compiled from
	// the Schematron of the publisher and taken over unchanged. They report
	// as SVRL. A BillingDocument is checked as UBL, or as CII if the CIUS
	// has rules for CII only. Empty if the CIUS has none for a syntax.
	UBL, CII string
	// CIISchema is the schema of the publisher that restricts CII to the
	// CIUS, in assets, if it has one.
	CIISchema string
	// Messages are the texts of the rules in the language the publisher has
	// none for, in assets.
	Messages string
	// Shared marks a CIUS whose identifier is that of EN 16931 itself, as
	// the profile EN16931 of ZUGFeRD: an invoice in a syntax the CIUS has
	// no rules for or issued outside its validity is checked as EN 16931
	// without a word.
	Shared bool
	// Skip are prefixes of rules of the stylesheets that invocheck does not
	// report, for example the rules of an extension of the CIUS.
	Skip []string
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

const (
	xrechnung30   = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0"
	zugferdBasic  = "urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic"
	zugferd2Basic = "urn:cen.eu:en16931:2017#compliant#urn:zugferd.de:2p0:basic"
	en16931       = "urn:cen.eu:en16931:2017"
)

// cius is the list of the CIUS that invocheck checks.
var cius = []CIUS{
	{
		Name:          "XRechnung 3.0.2",
		Specification: xrechnung30,
		ValidFrom:     day(2024, time.July, 2),
		ValidTo:       day(2024, time.November, 19),
		UBL:           ciusDir + "/xrechnung-3.0.2-schematron-2.1.0/schematron/ubl/XRechnung-UBL-validation.xsl",
		CII:           ciusDir + "/xrechnung-3.0.2-schematron-2.1.0/schematron/cii/XRechnung-CII-validation.xsl",
		Messages:      ciusDir + "/xrechnung-3.0.2-schematron-2.1.0/messages.xml",
		// The rules of the extension of XRechnung come later.
		Skip: []string{"BR-DEX-"},
	},
	{
		// Same identifier, new Schematron (KoSIT release 2.2.0): the Peppol
		// rules are errors in CII too.
		Name:          "XRechnung 3.0.2 HF Fall 24",
		Specification: xrechnung30,
		ValidFrom:     day(2024, time.November, 20),
		ValidTo:       day(2025, time.March, 20),
		UBL:           ciusDir + "/xrechnung-3.0.2-schematron-2.2.0/schematron/ubl/XRechnung-UBL-validation.xsl",
		CII:           ciusDir + "/xrechnung-3.0.2-schematron-2.2.0/schematron/cii/XRechnung-CII-validation.xsl",
		Messages:      ciusDir + "/xrechnung-3.0.2-schematron-2.2.0/messages.xml",
		Skip:          []string{"BR-DEX-"},
	},
	{
		// KoSIT release 2.3.0: the new rule BR-TMP-2 (a warning for now),
		// robuster BR-DE-17, 18, 19, 20, 26, 28 and R046.
		Name:          "XRechnung 3.0.2 HF Spring 25",
		Specification: xrechnung30,
		ValidFrom:     day(2025, time.March, 21),
		ValidTo:       day(2025, time.July, 9),
		UBL:           ciusDir + "/xrechnung-3.0.2-schematron-2.3.0/schematron/ubl/XRechnung-UBL-validation.xsl",
		CII:           ciusDir + "/xrechnung-3.0.2-schematron-2.3.0/schematron/cii/XRechnung-CII-validation.xsl",
		Messages:      ciusDir + "/xrechnung-3.0.2-schematron-2.3.0/messages.xml",
		Skip:          []string{"BR-DEX-"},
	},
	{
		// KoSIT release 2.4.0, XRechnung Bundle 3.0.2 Winter 2025/26
		// Bugfix: BR-DE-TMP-32 (information on a missing date of delivery
		// or service), BR-TMP-3 (base quantities in CII). Its rules of
		// XRechnung CVD only apply to the identifier of CVD, another CIUS.
		Name:          "XRechnung 3.0.2 Winter 2025/26 Bugfix",
		Specification: xrechnung30,
		ValidFrom:     day(2025, time.July, 10),
		ValidTo:       day(2026, time.August, 30),
		UBL:           ciusDir + "/xrechnung-3.0.2-schematron-2.4.0/schematron/ubl/XRechnung-UBL-validation.xsl",
		CII:           ciusDir + "/xrechnung-3.0.2-schematron-2.4.0/schematron/cii/XRechnung-CII-validation.xsl",
		Messages:      ciusDir + "/xrechnung-3.0.2-schematron-2.4.0/messages.xml",
		Skip:          []string{"BR-DEX-"},
	},
	{
		// KoSIT release 2.6.0, XRechnung Bundle 3.0.2 Summer 2026 Bugfix,
		// compiled with SchXslt: BR-TMP-2 is an error, new are BR-TMP-4 and
		// 5 (supporting documents in CII), BR-TMP-6 and 7 (form of dates),
		// R120 in CII; R008 in UBL lets an empty BT-13 pass.
		Name:          "XRechnung 3.0.2 Summer 2026 Bugfix",
		Specification: xrechnung30,
		ValidFrom:     day(2026, time.August, 31),
		UBL:           ciusDir + "/xrechnung-3.0.2-schematron-2.6.0/schematron/ubl/XRechnung-UBL-validation.xsl",
		CII:           ciusDir + "/xrechnung-3.0.2-schematron-2.6.0/schematron/cii/XRechnung-CII-validation.xsl",
		Messages:      ciusDir + "/xrechnung-3.0.2-schematron-2.6.0/messages.xml",
		Skip:          []string{"BR-DEX-"},
	},
	{
		// The profile BASIC of ZUGFeRD 2.5.2 / Factur-X 1.09.2 of FeRD, for
		// CII only: the schema of the profile and its compiled Schematron,
		// with the code lists it reads. Its rules of EN 16931 (BR-n,
		// CII-SR-n) are reported too, in the version of FeRD, which follows
		// the rules of CEN only with a new release of the profile.
		Name:          "ZUGFeRD 2.5.2 BASIC",
		Specification: zugferdBasic,
		Aliases:       []string{zugferd2Basic},
		ValidFrom:     day(2026, time.September, 1),
		CII:           ciusDir + "/zugferd-2.5.2-basic/schematron/cii/FACTUR-X_BASIC.xslt",
		CIISchema:     ciusDir + "/zugferd-2.5.2-basic/schema/Factur-X_1.09.2_BASIC.xsd",
		Messages:      ciusDir + "/zugferd-2.5.2-basic/messages.xml",
	},
	{
		// The profile EN16931 of ZUGFeRD 2.5.2 / Factur-X 1.09.2, for CII,
		// with the identifier of EN 16931.
		Name:          "ZUGFeRD 2.5.2 EN16931",
		Specification: en16931,
		Shared:        true,
		ValidFrom:     day(2026, time.September, 1),
		CII:           ciusDir + "/zugferd-2.5.2-en16931/schematron/cii/FACTUR-X_EN16931.xslt",
		CIISchema:     ciusDir + "/zugferd-2.5.2-en16931/schema/Factur-X_1.09.2_EN16931.xsd",
		Messages:      ciusDir + "/zugferd-2.5.2-en16931/messages.xml",
	},
}

// peppolBilling is the specification identifier (BT-24) of Peppol BIS
// Billing 3.0.
const peppolBilling = "urn:cen.eu:en16931:2017#compliant#urn:fdc:peppol.eu:2017:poacc:billing:3.0"

// notIncluded are CIUS that invocheck knows by their identifier but whose
// rules it does not include, by their specification identifier (BT-24). An
// invoice that names one is checked as EN 16931, with a warning that the
// rules of the CIUS are not. Peppol BIS Billing 3.0: OpenPeppol publishes
// its Schematron without a licence, and the specification forbids
// redistributing it without the consent of OpenPeppol; see the README.
var notIncluded = map[string]string{
	peppolBilling: "Peppol BIS Billing 3.0",
}

// KnownCIUS returns the list of the CIUS that invocheck checks.
func KnownCIUS() []CIUS { return append([]CIUS(nil), cius...) }

// names reports whether spec identifies the CIUS.
func (c CIUS) names(spec string) bool {
	if spec == c.Specification {
		return true
	}
	for _, a := range c.Aliases {
		if spec == a {
			return true
		}
	}
	return false
}

// appliesOn reports whether the CIUS applies on an issue date.
func (c CIUS) appliesOn(t time.Time) bool {
	return !t.Before(c.ValidFrom) && (c.ValidTo.IsZero() || !t.After(c.ValidTo))
}

// dateLayout is the form of a date for people in lang.
func dateLayout(lang string) string {
	if lang == "en" {
		return "2006-01-02"
	}
	return "02.01.2006"
}

// formatDate writes an xs:date for people, or returns it as it is.
func formatDate(s, lang string) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return s
	}
	return t.Format(dateLayout(lang))
}

// period describes the validity of the CIUS for people.
func (c CIUS) period(lang string) string {
	layout := dateLayout(lang)
	if c.ValidTo.IsZero() {
		return msg(lang, "valid-from", c.ValidFrom.Format(layout))
	}
	return msg(lang, "valid-from-to", c.ValidFrom.Format(layout), c.ValidTo.Format(layout))
}

// billingFacts reads the specification identifier (BT-24) and the issue date
// (BT-2) of a BillingDocument.
func billingFacts(doc []byte) (spec, issued string) {
	dec := xml.NewDecoder(bytes.NewReader(doc))
	var stack []string
	for {
		tok, err := dec.Token()
		if err != nil {
			return spec, issued
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			stack = append(stack, tok.Name.Local)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			switch strings.Join(stack, "/") {
			case "BillingDocument/ProcessControl/SpecificationIdentifier":
				spec += string(tok)
			case "BillingDocument/IssueDate":
				issued += string(tok)
			}
		}
	}
}

// ciusFor returns the CIUS a BillingDocument names, the release that applies
// on its issue date, and whether one does. If none does, it returns the
// validity of all releases of the identifier, as one CIUS. It returns nil if
// the document names no CIUS.
func ciusFor(doc []byte) (*CIUS, bool) {
	return ciusForSpec(billingFacts(doc))
}

// ciusForSpec is ciusFor with the specification identifier and the issue
// date given.
func ciusForSpec(spec, issued string) (*CIUS, bool) {
	spec = strings.TrimSpace(spec)
	t, err := time.Parse("2006-01-02", strings.TrimSpace(issued))
	var all *CIUS
	for i := range cius {
		if !cius[i].names(spec) {
			continue
		}
		// Without a valid date the schema reports the date; the latest
		// release runs.
		if (err == nil && cius[i].appliesOn(t)) || (err != nil && cius[i].ValidTo.IsZero()) {
			return &cius[i], true
		}
		if all == nil {
			c := cius[i]
			all = &c
		} else {
			if cius[i].ValidFrom.Before(all.ValidFrom) {
				all.ValidFrom = cius[i].ValidFrom
			}
			if cius[i].ValidTo.IsZero() || (!all.ValidTo.IsZero() && cius[i].ValidTo.After(all.ValidTo)) {
				all.ValidTo = cius[i].ValidTo
			}
		}
	}
	return all, false
}

// ciusMessages are the texts of the rules of a CIUS: rule -> language -> text.
type ciusMessages map[string]map[string]string

func readCIUSMessages(path string) (ciusMessages, error) {
	b, err := assets.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		M []struct {
			ID string `xml:"id,attr"`
			DE string `xml:"de"`
			EN string `xml:"en"`
		} `xml:"m"`
	}
	if err := xml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	out := ciusMessages{}
	for _, m := range doc.M {
		out[m.ID] = map[string]string{}
		if t := strings.Join(strings.Fields(m.DE), " "); t != "" {
			out[m.ID]["de"] = t
		}
		if t := strings.Join(strings.Fields(m.EN), " "); t != "" {
			out[m.ID]["en"] = t
		}
	}
	return out, nil
}

var (
	idPrefix = regexp.MustCompile(`^\[[^\]]+\]\s*-?\s*`)
	bareStep = regexp.MustCompile(`(/[^/\[\]@][^/\[\]]*)(/|$)`)
	eqName   = regexp.MustCompile(`Q\{([^}]*)\}`)
	anyName  = regexp.MustCompile(`\*:([^\[/]+)\[namespace-uri\(\)='([^']*)'\]`)
)

// locationPrefixes are the prefixes of the namespaces in locations; the
// root of UBL has none.
var locationPrefixes = map[string]string{
	"urn:oasis:names:specification:ubl:schema:xsd:Invoice-2":                             "",
	"urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2":                          "",
	"urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2":           "cac:",
	"urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2":               "cbc:",
	"urn:oasis:names:specification:ubl:schema:xsd:CommonExtensionComponents-2":           "ext:",
	"urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100":                       "rsm:",
	"urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100": "ram:",
	"urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100":                        "udt:",
	"urn:un:unece:uncefact:data:standard:QualifiedDataType:100":                          "qdt:",
	"": "",
}

// kositLocation writes a location of the Schematron of KoSIT, /Invoice/cac:X[1],
// in the form of invocheck, with a position on every step: /Invoice[1]/cac:X[1].
// Since release 2.5.0 (SchXslt) the steps are EQNames,
// /Q{urn:...:Invoice-2}Invoice[1]/Q{urn:...:CommonAggregateComponents-2}X[1],
// which get the usual prefixes, as do the steps of the ISO skeleton of
// Schematron, /*:X[namespace-uri()='urn:...'][1].
func kositLocation(loc string) string {
	loc = eqName.ReplaceAllStringFunc(loc, func(q string) string {
		if p, ok := locationPrefixes[q[2:len(q)-1]]; ok {
			return p
		}
		return q
	})
	loc = anyName.ReplaceAllStringFunc(loc, func(s string) string {
		m := anyName.FindStringSubmatch(s)
		if p, ok := locationPrefixes[m[2]]; ok {
			return p + m[1]
		}
		return s
	})
	for {
		next := bareStep.ReplaceAllString(loc, "$1[1]$2")
		if next == loc {
			return loc
		}
		loc = next
	}
}

// ciusFindings turns the SVRL report of the rules of a CIUS into findings in
// lang: the text of the publisher, or of the first messages that have one in
// lang where it has none, without the rule in front.
func (ci *CIUS) findings(report, lang string, messages ...ciusMessages) ([]Finding, error) {
	fs, err := parseSVRL(report, lang, SourceCIUS)
	if err != nil {
		return nil, err
	}
	out := fs[:0]
	for _, f := range fs {
		skip := false
		for _, p := range ci.Skip {
			skip = skip || strings.HasPrefix(f.Rule, p)
		}
		if skip {
			continue
		}
		f.Message = idPrefix.ReplaceAllString(f.Message, "")
		for _, m := range messages {
			if t, ok := m[f.Rule][lang]; ok {
				f.Message = t
				break
			}
		}
		f.Location = kositLocation(f.Location)
		out = append(out, f)
	}
	return out, nil
}

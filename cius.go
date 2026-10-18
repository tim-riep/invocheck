package invocheck

import (
	"bytes"
	"encoding/xml"
	"strings"
	"time"
)

// CIUS is a core invoice usage specification: a specialisation of EN 16931
// with rules of its own, named by the specification identifier (BT-24) of
// an invoice. invocheck knows a fixed list of them, cius.
type CIUS struct {
	// Name is the name for people, with the version of the rules.
	Name string
	// Specification is the specification identifier (BT-24) of the CIUS.
	Specification string
	// ValidFrom is the first issue date (BT-2) the CIUS applies to.
	ValidFrom time.Time
	// ValidTo is the last one, zero if it still applies.
	ValidTo time.Time
	// Rules is the stylesheet of its rules in assets. It runs twice: with the
	// parameter pass="syntax" on the original document, with pass="semantic"
	// on the BillingDocument, and reports as SVRL.
	Rules string
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// cius is the list of the CIUS that invocheck checks.
var cius = []CIUS{
	{
		Name:          "XRechnung 3.0.2",
		Specification: "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0",
		ValidFrom:     day(2024, time.July, 2),
		Rules:         ciusDir + "/xrechnung-3.0.xsl",
	},
}

// KnownCIUS returns the list of the CIUS that invocheck checks.
func KnownCIUS() []CIUS { return append([]CIUS(nil), cius...) }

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

// ciusFor returns the CIUS a BillingDocument names, and whether it applies
// on its issue date. It returns nil if the document names none.
func ciusFor(doc []byte) (*CIUS, bool) {
	spec, issued := billingFacts(doc)
	spec = strings.TrimSpace(spec)
	for i := range cius {
		if cius[i].Specification != spec {
			continue
		}
		t, err := time.Parse("2006-01-02", strings.TrimSpace(issued))
		// Without a valid date the schema reports the date; the rules run.
		return &cius[i], err != nil || cius[i].appliesOn(t)
	}
	return nil, false
}

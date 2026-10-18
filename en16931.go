package invocheck

import (
	"bytes"
	"encoding/xml"
	"strings"
	"time"
)

// Release is a release of the validation artefacts of EN 16931 that CEN
// publishes (github.com/ConnectingEurope/eInvoicing-EN16931): the Schematron
// of the rules of EN 16931 and of its bindings to UBL and CII, compiled to
// XSLT. invocheck checks EN 16931 with them alone, taken over unchanged.
type Release struct {
	// Version is the version of CEN, for example "1.3.16".
	Version string
	// ValidFrom is the first issue date (BT-2) the release applies to: the
	// date from which the code lists it contains apply. CEN gives no date of
	// its own.
	ValidFrom time.Time
	// ValidTo is the last one, zero for the latest release.
	ValidTo time.Time
	// UBL and CII are its stylesheets in assets.
	UBL, CII string
}

// Name is the name of the release for people, for example "CEN 1.3.16".
func (rel Release) Name() string { return "CEN " + rel.Version }

func cenRelease(version string, from, to time.Time) Release {
	dir := cenDir + "/en16931-" + version
	return Release{
		Version:   version,
		ValidFrom: from,
		ValidTo:   to,
		UBL:       dir + "/ubl/xslt/EN16931-UBL-validation.xslt",
		CII:       dir + "/cii/xslt/EN16931-CII-validation.xslt",
	}
}

// releases are the releases of CEN that invocheck checks with, one after
// the other by the code lists they contain: 1.3.13, the last release before
// 2025, and every release since. Of 1.3.14, 1.3.14.1 and 1.3.14.2, which
// have the same code lists, only the last hotfix is taken.
var releases = []Release{
	cenRelease("1.3.13", day(2024, time.November, 15), day(2025, time.May, 14)),
	cenRelease("1.3.14.2", day(2025, time.May, 15), day(2025, time.November, 14)),
	cenRelease("1.3.15", day(2025, time.November, 15), day(2026, time.May, 14)),
	cenRelease("1.3.16", day(2026, time.May, 15), day(2026, time.November, 14)),
	cenRelease("1.3.17", day(2026, time.November, 15), time.Time{}),
}

// KnownReleases returns the releases of CEN that invocheck checks with.
func KnownReleases() []Release { return append([]Release(nil), releases...) }

// releaseFor returns the release that applies on an issue date, written as
// xs:date. Without a valid date it returns the latest one. Before the first
// release it returns the first, and false.
func releaseFor(issued string) (*Release, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(issued))
	if err != nil {
		return &releases[len(releases)-1], true
	}
	if t.Before(releases[0].ValidFrom) {
		return &releases[0], false
	}
	for i := range releases {
		if !t.Before(releases[i].ValidFrom) && (releases[i].ValidTo.IsZero() || !t.After(releases[i].ValidTo)) {
			return &releases[i], true
		}
	}
	return &releases[len(releases)-1], true
}

// issueDate reads the issue date (BT-2) of a UBL or CII invoice as xs:date,
// or returns "" if it has none in the expected form.
func issueDate(doc []byte, format Format) string {
	want := "Invoice/IssueDate"
	switch format {
	case UBLCreditNote:
		want = "CreditNote/IssueDate"
	case CII:
		want = "CrossIndustryInvoice/ExchangedDocument/IssueDateTime/DateTimeString"
	}
	dec := xml.NewDecoder(bytes.NewReader(doc))
	dec.CharsetReader = charsetReader
	var stack []string
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			stack = append(stack, tok.Name.Local)
		case xml.CharData:
			if strings.Join(stack, "/") == want {
				text.Write(tok)
			}
		case xml.EndElement:
			if strings.Join(stack, "/") == want {
				v := strings.TrimSpace(text.String())
				if format == CII && len(v) == 8 {
					v = v[:4] + "-" + v[4:6] + "-" + v[6:]
				}
				return v
			}
			stack = stack[:len(stack)-1]
		}
	}
}

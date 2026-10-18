package invocheck

import (
	"encoding/xml"
	"io"
	"regexp"
	"strings"
)

const nsSVRL = "http://purl.oclc.org/dsdl/svrl"

type svrlText struct {
	Lang string `xml:"http://www.w3.org/XML/1998/namespace lang,attr"`
	Text string `xml:",chardata"`
}

type svrlAssert struct {
	ID       string     `xml:"id,attr"`
	Role     string     `xml:"role,attr"`
	Flag     string     `xml:"flag,attr"`
	Location string     `xml:"location,attr"`
	Texts    []svrlText `xml:"http://purl.oclc.org/dsdl/svrl text"`
}

// rulePrefix matches the "[BR-01]-" the CEN artefacts put in front of their
// texts. The rule is reported on its own.
var rulePrefix = regexp.MustCompile(`^\[[^\]]+\]\s*-?\s*`)

// parseSVRL turns the failed asserts of an SVRL report into findings. The
// severity comes from flag or role; without either, an assert is fatal.
// keep decides which severities are taken over.
func parseSVRL(report, lang string, source Source, keep func(Severity) bool) ([]Finding, error) {
	dec := xml.NewDecoder(strings.NewReader(report))
	var out []Finding
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return out, nil
			}
			return out, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Space != nsSVRL || se.Name.Local != "failed-assert" {
			continue
		}
		var a svrlAssert
		if err := dec.DecodeElement(&a, &se); err != nil {
			return out, err
		}
		sev := svrlSeverity(a.Flag, a.Role)
		if !keep(sev) {
			continue
		}
		out = append(out, Finding{
			Rule:     a.ID,
			Severity: sev,
			Source:   source,
			Message:  rulePrefix.ReplaceAllString(pickText(a.Texts, lang), ""),
			Location: a.Location,
		})
	}
}

func svrlSeverity(flag, role string) Severity {
	v := strings.ToLower(strings.TrimSpace(flag))
	if v == "" {
		v = strings.ToLower(strings.TrimSpace(role))
	}
	switch v {
	case "warning", "warn":
		return Warning
	case "info", "information", "informational":
		return Info
	}
	return Fatal
}

// pickText returns the text in lang, else the one without a language, else
// the first, with whitespace normalized.
func pickText(texts []svrlText, lang string) string {
	pick := -1
	for i, t := range texts {
		if t.Lang == lang {
			pick = i
			break
		}
		if t.Lang == "" && pick < 0 {
			pick = i
		}
	}
	if pick < 0 && len(texts) > 0 {
		pick = 0
	}
	if pick < 0 {
		return ""
	}
	return strings.Join(strings.Fields(texts[pick].Text), " ")
}

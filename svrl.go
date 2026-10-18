package invocheck

import (
	"encoding/xml"
	"io"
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

// parseSVRL turns the failed asserts of an SVRL report into findings. The
// severity comes from flag or role; without either, an assert is fatal.
func parseSVRL(report, lang string, source Source) ([]Finding, error) {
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
		out = append(out, Finding{
			Rule:     a.ID,
			Severity: svrlSeverity(a.Flag, a.Role),
			Source:   source,
			Message:  pickText(a.Texts, lang),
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

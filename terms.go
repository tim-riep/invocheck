package invocheck

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"sync"
)

// nsMessages is the namespace of the messages of the schema.
const nsMessages = "https://github.com/tim-riep/go-xslt/xsd/messages"

var (
	ruleTermsOnce sync.Once
	ruleTerms     map[string][]string
)

// termsOf returns the business terms a rule is about, from the attribute
// terms of its msg:message in the schema. A rule that is a business term
// itself, as the code list rules BT-n, is about that term.
func termsOf(rule string) []string {
	ruleTermsOnce.Do(func() { ruleTerms = readRuleTerms() })
	if t, ok := ruleTerms[rule]; ok {
		return t
	}
	if termRule.MatchString(rule) {
		return []string{rule}
	}
	return nil
}

func readRuleTerms() map[string][]string {
	out := map[string][]string{}
	entries, err := assets.ReadDir(schemaDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		b, err := assets.ReadFile(schemaDir + "/" + e.Name())
		if err != nil {
			continue
		}
		dec := xml.NewDecoder(bytes.NewReader(b))
		for {
			tok, err := dec.Token()
			if err == io.EOF || err != nil {
				break
			}
			se, ok := tok.(xml.StartElement)
			if !ok || se.Name.Space != nsMessages || se.Name.Local != "message" {
				continue
			}
			var rule, terms string
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "rule":
					rule = a.Value
				case "terms":
					terms = a.Value
				}
			}
			if rule != "" && terms != "" {
				out[rule] = strings.Fields(terms)
			}
		}
	}
	return out
}

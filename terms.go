package invocheck

import (
	"io/fs"
	"regexp"
	"strings"
	"sync"
)

var (
	ruleTermsOnce sync.Once
	ruleTerms     map[string][]string

	cenAssert = regexp.MustCompile(`(?s)<svrl:failed-assert.*?</svrl:failed-assert>`)
	cenID     = regexp.MustCompile(`<xsl:attribute name="id">([^<]+)</xsl:attribute>`)
	cenText   = regexp.MustCompile(`(?s)<svrl:text>(.*?)</svrl:text>`)
	termRef   = regexp.MustCompile(`\bB[TG]-\d+\b`)
)

// termsOf returns the business terms a rule is about: for a rule of CEN
// those its text names, for example BT-106 for BR-CO-10. A rule that is a
// business term itself is about that term.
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

// readRuleTerms reads the business terms (BT-n) in the texts of the rules
// of the releases of CEN; a later release wins.
func readRuleTerms() map[string][]string {
	out := map[string][]string{}
	for _, rel := range releases {
		for _, path := range []string{rel.UBL, rel.CII} {
			b, err := fs.ReadFile(assets, path)
			if err != nil {
				continue
			}
			for _, block := range cenAssert.FindAllString(string(b), -1) {
				id, text := cenID.FindStringSubmatch(block), cenText.FindStringSubmatch(block)
				if id == nil || text == nil {
					continue
				}
				var terms []string
				seen := map[string]bool{}
				for _, t := range termRef.FindAllString(text[1], -1) {
					if strings.HasPrefix(t, "BT-") && !seen[t] {
						seen[t] = true
						terms = append(terms, t)
					}
				}
				if len(terms) > 0 {
					out[strings.TrimSpace(id[1])] = terms
				}
			}
		}
	}
	return out
}

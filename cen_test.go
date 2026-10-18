package invocheck

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var updateCENMessages = flag.Bool("update-cen-messages", false, "add the rules of new releases of CEN to cen/messages.xml")

// cenGerman are the forms of the texts of the rules of CEN in German. The
// texts of the business rules (BR-n) are kept by hand in cen/messages.xml;
// most rules of the bindings (UBL-CR-n, CII-SR-n, ...) say one of a few
// things about an element.
var cenGerman = []struct {
	re *regexp.Regexp
	de string
}{
	{regexp.MustCompile(`^A UBL invoice should not include (?:the )?(.+?)\.?$`), "Eine UBL-Rechnung sollte $1 nicht enthalten."},
	{regexp.MustCompile(`^(.+?) attribute should not be present\.?$`), "Das Attribut $1 sollte nicht vorhanden sein."},
	{regexp.MustCompile(`^(.+?) should not be present\.?$`), "$1 sollte nicht vorhanden sein."},
	{regexp.MustCompile(`^(.+?) shall occur at most once in (.+?)\.?$`), "$1 darf in $2 höchstens einmal vorkommen."},
	{regexp.MustCompile(`^(.+?) shall occur maximum once in (.+?)\.?$`), "$1 darf in $2 höchstens einmal vorkommen."},
	{regexp.MustCompile(`^(.+?) shall occur maximum once\.?$`), "$1 darf höchstens einmal vorkommen."},
	{regexp.MustCompile(`^(.+?) shall occur maximum twice in (.+?)\.?$`), "$1 darf in $2 höchstens zweimal vorkommen."},
	{regexp.MustCompile(`^(.+?) shall not be used\.?$`), "$1 darf nicht verwendet werden."},
	{regexp.MustCompile(`^The allowed maximum number of decimals for the (.+?) is 2\.?$`), "Für $1 sind höchstens zwei Nachkommastellen erlaubt."},
}

var cenMessage = regexp.MustCompile(`(?s)<m id="([^"]+)">\s*<de>(.*?)</de>\s*</m>`)

// cenRules returns the rules of all releases of CEN with their English
// text, the text of the latest release.
func cenRules(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, rel := range releases {
		for _, path := range []string{rel.UBL, rel.CII} {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, block := range cenAssert.FindAllString(string(b), -1) {
				id, text := cenID.FindStringSubmatch(block), cenText.FindStringSubmatch(block)
				if id != nil && text != nil {
					out[strings.TrimSpace(id[1])] = strings.Join(strings.Fields(idPrefix.ReplaceAllString(strings.TrimSpace(text[1]), "")), " ")
				}
			}
		}
	}
	return out
}

// ruleOrder sorts rules by their parts, numbers as numbers.
func ruleOrder(ids []string) {
	split := regexp.MustCompile(`\d+|\D+`)
	sort.Slice(ids, func(i, j int) bool {
		a, b := split.FindAllString(ids[i], -1), split.FindAllString(ids[j], -1)
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] == b[k] {
				continue
			}
			x, ex := strconv.Atoi(a[k])
			y, ey := strconv.Atoi(b[k])
			if ex == nil && ey == nil && x != y {
				return x < y
			}
			return a[k] < b[k]
		}
		return len(a) < len(b)
	})
}

// TestCENMessages keeps cen/messages.xml current: every rule of CEN whose
// text has one of the forms of cenGerman has a German text. It reports the
// rules that remain in English.
func TestCENMessages(t *testing.T) {
	const path = cenDir + "/messages.xml"
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	de := map[string]string{}
	for _, m := range cenMessage.FindAllStringSubmatch(string(b), -1) {
		de[m[1]] = m[2]
	}
	rules := cenRules(t)
	var english []string
	for id, text := range rules {
		if _, ok := de[id]; ok {
			continue
		}
		done := false
		for _, g := range cenGerman {
			if g.re.MatchString(text) {
				de[id] = strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(g.re.ReplaceAllString(text, g.de))
				done = true
				break
			}
		}
		if !done {
			english = append(english, id)
		}
	}
	var ids []string
	for id := range de {
		ids = append(ids, id)
	}
	ruleOrder(ids)
	var out bytes.Buffer
	head := string(b[:bytes.Index(b, []byte("<messages"))])
	out.WriteString(head + "<messages cius=\"EN 16931\">\n")
	for _, id := range ids {
		fmt.Fprintf(&out, "  <m id=\"%s\">\n    <de>%s</de>\n  </m>\n", id, de[id])
	}
	out.WriteString("</messages>\n")
	if *updateCENMessages {
		if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if !bytes.Equal(out.Bytes(), b) {
		t.Errorf("%s lacks rules of CEN, add them with -update-cen-messages", path)
	}
	ruleOrder(english)
	t.Logf("%d rules of CEN, %d in German, %d in English only: %s", len(rules), len(rules)-len(english), len(english), strings.Join(english, " "))
}

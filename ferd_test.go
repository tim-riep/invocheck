package invocheck

import (
	"bytes"
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"
)

var updateFeRDMessages = flag.Bool("update-ferd-messages", false, "rewrite messages.xml of the profiles of ZUGFeRD from their Schematron")

// The rules of FeRD of the profiles of ZUGFeRD (FX-SCH-A-n) are written in
// English only, in a few forms. ferdGerman are those forms in German.
var ferdGerman = []struct {
	re *regexp.Regexp
	de string
}{
	{regexp.MustCompile(`^Element '([^']+)' must occur exactly (\d+) times\.$`), "Das Element '$1' muss genau $2-mal vorkommen."},
	{regexp.MustCompile(`^Element '([^']+)' may occur at maximum (\d+) times\.$`), "Das Element '$1' darf höchstens $2-mal vorkommen."},
	{regexp.MustCompile(`^Element '([^']+)' must occur at least (\d+) times\.$`), "Das Element '$1' muss mindestens $2-mal vorkommen."},
	{regexp.MustCompile(`^Element variant '([^']+)' may occur at maximum (\d+) times\.$`), "Die Elementvariante '$1' darf höchstens $2-mal vorkommen."},
	{regexp.MustCompile(`^Value of '([^']+)' is not allowed\.$`), "Der Wert von '$1' ist in diesem Profil nicht zulässig."},
	{regexp.MustCompile(`^Attribute '([^']+)' is required in this context\.$`), "Das Attribut '$1' ist an dieser Stelle erforderlich."},
}

var ferdAssert = regexp.MustCompile(`(?s)<assert[^>]*\bid="(FX-SCH-[^"]+)"[^>]*>(.*?)</assert>`)

// ferdMessages writes messages.xml of a profile from its Schematron.
func ferdMessages(t *testing.T, ci CIUS, sch string) []byte {
	t.Helper()
	b, err := os.ReadFile(sch)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	out.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	out.WriteString("<!-- The texts in German of the rules of FeRD, which are written in English\n     only. Generated from the Schematron by TestFeRDMessages (-update-ferd-messages). -->\n")
	out.WriteString("<messages cius=\"" + ci.Name + "\">\n")
	seen := map[string]bool{}
	for _, m := range ferdAssert.FindAllStringSubmatch(string(b), -1) {
		id, text := m[1], strings.Join(strings.Fields(m[2]), " ")
		if seen[id] {
			continue
		}
		seen[id] = true
		de := ""
		for _, g := range ferdGerman {
			if g.re.MatchString(text) {
				de = g.re.ReplaceAllString(text, g.de)
				break
			}
		}
		if de == "" {
			t.Errorf("%s: no German for %q", id, text)
			continue
		}
		de = strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(de)
		out.WriteString("  <m id=\"" + id + "\">\n    <de>" + de + "</de>\n  </m>\n")
	}
	// The one rule of Peppol in the Schematron of FeRD.
	if strings.Contains(string(b), `id="PEPPOL-EN16931-R008"`) {
		out.WriteString("  <m id=\"PEPPOL-EN16931-R008\">\n    <de>Ein Dokument darf keine leeren Elemente enthalten (bei FeRD noch eine Warnung).</de>\n  </m>\n")
	}
	out.WriteString("</messages>\n")
	return out.Bytes()
}

// TestFeRDMessages keeps the German texts of the profiles of ZUGFeRD
// current: one for every rule of FeRD.
func TestFeRDMessages(t *testing.T) {
	for _, ci := range cius {
		if !strings.Contains(ci.CII, "/zugferd-") {
			continue
		}
		sch := strings.TrimSuffix(ci.CII, ".xslt") + ".sch"
		want := ferdMessages(t, ci, sch)
		if *updateFeRDMessages {
			if err := os.WriteFile(ci.Messages, want, 0o644); err != nil {
				t.Fatal(err)
			}
		} else if got, err := os.ReadFile(ci.Messages); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is not what TestFeRDMessages writes, rewrite it with -update-ferd-messages", ci.Messages)
		}
	}
}

package invocheck

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/tim-riep/invocheck/internal/pdfscenarios"
)

// The scenarios of PDF files give exactly the findings they list. The
// server runs the same scenarios through its API.
func TestPDFScenarios(t *testing.T) {
	c := shared(t)
	scs, err := pdfscenarios.All(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, sc := range scs {
		if sc.Name == "very-large" && len(sc.PDF) < pdfscenarios.LargePadding {
			t.Errorf("very-large has %d bytes", len(sc.PDF))
		}
		t.Run(sc.Name, func(t *testing.T) {
			r, err := c.CheckLanguage(context.Background(), sc.PDF, "en")
			if err != nil {
				t.Fatal(err)
			}
			checkPDFScenario(t, sc, r)
		})
	}
}

func checkPDFScenario(t *testing.T, sc pdfscenarios.Scenario, r *Report) {
	t.Helper()
	// The spelling of the JSON report.
	j, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Verdict   string
		CIUS      string `json:"cius"`
		Container *struct {
			Kind, PDFVersion, File, AFRelationship, ConformanceLevel string
			Attachments                                              []string
		}
		Findings []pdfscenarios.Finding
	}
	if err := json.Unmarshal(j, &got); err != nil {
		t.Fatal(err)
	}
	if got.Verdict != sc.Verdict {
		t.Errorf("verdict %q, want %q", got.Verdict, sc.Verdict)
	}
	if got.CIUS != sc.CIUS {
		t.Errorf("CIUS %q, want %q", got.CIUS, sc.CIUS)
	}
	if c := got.Container; c == nil || c.Kind != "pdf" || c.File != sc.File ||
		c.AFRelationship != sc.AFRelationship || c.ConformanceLevel != sc.Level || !slices.Equal(c.Attachments, sc.Attachments) {
		t.Errorf("container %+v, want file %q, AFRelationship %q, level %q, attachments %q", c, sc.File, sc.AFRelationship, sc.Level, sc.Attachments)
	}
	if !slices.Equal(got.Findings, sc.Findings) {
		t.Errorf("findings:\n%s\nwant:\n%s", findingList(got.Findings), findingList(sc.Findings))
	}
}

func findingList(fs []pdfscenarios.Finding) string {
	s := ""
	for _, f := range fs {
		s += fmt.Sprintf("  %s %s %s %q\n", f.Severity, f.Source, f.Rule, f.Message)
	}
	return s
}

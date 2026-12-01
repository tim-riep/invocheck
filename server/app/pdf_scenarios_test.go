package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/tim-riep/invocheck/internal/pdfscenarios"
)

// The scenarios of PDF files (ZUGFeRD, Factur-X) give through the API,
// as a synchronous check and as a job, exactly the findings that the
// library gives (TestPDFScenarios of the root module).
func TestPDFScenariosAPI(t *testing.T) {
	scs, err := pdfscenarios.All("../..")
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(t, testConfig(nil), nil)
	for _, sc := range scs {
		t.Run(sc.Name, func(t *testing.T) {
			resp, b := post(t, s.URL+"/acme/api/v1/check?lang=en", "application/pdf", sc.PDF, "Authorization", s.bearer("acme"))
			if resp.StatusCode != 200 {
				t.Fatalf("%s: %.500s", resp.Status, b)
			}
			t.Run("sync", func(t *testing.T) { checkPDFScenario(t, sc, b) })

			resp, b = post(t, s.URL+"/acme/api/v1/jobs?lang=en", "application/pdf", sc.PDF, "Authorization", s.bearer("acme"))
			if resp.StatusCode != http.StatusAccepted {
				t.Fatalf("POST /jobs: %s: %.500s", resp.Status, b)
			}
			var j struct{ ID string }
			if err := json.Unmarshal(b, &j); err != nil {
				t.Fatal(err)
			}
			if j := s.wait(t, "acme", j.ID); j.Status != "done" || j.Verdict != sc.Verdict {
				t.Fatalf("job %+v", j)
			}
			_, b = s.do(t, "GET", "acme", "/api/v1/jobs/"+j.ID)
			var job struct{ Report json.RawMessage }
			if err := json.Unmarshal(b, &job); err != nil || len(job.Report) == 0 {
				t.Fatalf("%v: %.500s", err, b)
			}
			t.Run("job", func(t *testing.T) { checkPDFScenario(t, sc, job.Report) })
		})
	}
}

func checkPDFScenario(t *testing.T, sc pdfscenarios.Scenario, b []byte) {
	t.Helper()
	var got struct {
		Verdict   string
		CIUS      string `json:"cius"`
		Container *struct {
			Kind, File, AFRelationship, ConformanceLevel string
			Attachments                                  []string
		}
		Findings []pdfscenarios.Finding
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("%v: %.500s", err, b)
	}
	if got.Verdict != sc.Verdict || got.CIUS != sc.CIUS {
		t.Errorf("verdict %q, CIUS %q; want %q, %q", got.Verdict, got.CIUS, sc.Verdict, sc.CIUS)
	}
	if c := got.Container; c == nil || c.Kind != "pdf" || c.File != sc.File || c.AFRelationship != sc.AFRelationship ||
		c.ConformanceLevel != sc.Level || !slices.Equal(c.Attachments, sc.Attachments) {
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

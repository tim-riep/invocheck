package app

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/store"
)

type jobJSON struct {
	ID         string            `json:"id"`
	Mode       string            `json:"mode"`
	Status     string            `json:"status"`
	URL        string            `json:"url"`
	Verdict    string            `json:"verdict"`
	Valid      *bool             `json:"valid"`
	InputName  string            `json:"input_name"`
	InputSize  int64             `json:"input_size"`
	ExpiresAt  time.Time         `json:"expires_at"`
	FinishedAt *time.Time        `json:"finished_at"`
	Error      string            `json:"error"`
	Links      map[string]string `json:"links"`
	Report     *result           `json:"report"`
}

// do sends a request with the tenant's key and returns status and body.
func (f *fixture) do(t *testing.T, method, slug, path string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, f.URL+"/"+slug+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", f.bearer(slug))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

// submit posts the invoice as a job of the tenant and returns its id.
func (f *fixture) submit(t *testing.T, slug string, invoice []byte, query string) string {
	t.Helper()
	resp, b := post(t, f.URL+"/"+slug+"/api/v1/jobs"+query, "application/xml", invoice, "Authorization", f.bearer(slug))
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /jobs: %s %s", resp.Status, b)
	}
	var j jobJSON
	if err := json.Unmarshal(b, &j); err != nil {
		t.Fatal(err)
	}
	if j.Status != "queued" || len(j.ID) != 26 || j.URL != "/"+slug+"/api/v1/jobs/"+j.ID || resp.Header.Get("Location") != j.URL {
		t.Fatalf("POST /jobs: %s (Location %q)", b, resp.Header.Get("Location"))
	}
	return j.ID
}

func (f *fixture) job(t *testing.T, slug, id string) (int, jobJSON) {
	t.Helper()
	resp, b := f.do(t, "GET", slug, "/api/v1/jobs/"+id)
	var j jobJSON
	if resp.StatusCode == 200 {
		if err := json.Unmarshal(b, &j); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, j
}

// wait polls the job until it is done or failed.
func (f *fixture) wait(t *testing.T, slug, id string) jobJSON {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		status, j := f.job(t, slug, id)
		if status != 200 {
			t.Fatalf("GET job: %d", status)
		}
		if j.Status == "done" || j.Status == "failed" {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the job did not finish")
	return jobJSON{}
}

func (f *fixture) jobDir(slug, id string) string {
	return filepath.Join(f.jobs.Dir(), slug, id)
}

// gate is a worker whose checks wait for release; started gets a value
// when a check begins.
type gate struct {
	w       checker.Worker
	started chan struct{}
	release chan struct{}
}

func newGate(t *testing.T) *gate {
	return &gate{w: local(t), started: make(chan struct{}, 10), release: make(chan struct{})}
}

func (g *gate) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	g.started <- struct{}{}
	select {
	case <-g.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return g.w.Check(ctx, req)
}

// A job goes queued, running, done with a real check, and serves its
// report, HTML report and input.
func TestJobLifecycle(t *testing.T) {
	g := newGate(t)
	s := newServer(t, testConfig(func(c *config.Config) { c.Jobs.Workers = 1 }), g)
	invoice := read(t, validCase)
	first := s.submit(t, "acme", invoice, "")
	<-g.started
	if _, j := s.job(t, "acme", first); j.Status != "running" || j.Report != nil {
		t.Errorf("first job: %+v", j)
	}
	second := s.submit(t, "acme", read(t, invalidCase), "?html=0&lang=en&name=C:%5Cin%5Cbad.xml")
	_, j := s.job(t, "acme", second)
	if j.Status != "queued" || j.Mode != "poll" || j.InputName != "bad.xml" {
		t.Errorf("second job: %+v", j)
	}
	if resp, b := s.do(t, "GET", "acme", "/api/v1/jobs/"+second+"/report.html"); resp.StatusCode != 409 || errorCode(t, b) != "not_done" {
		t.Errorf("report.html of a queued job: %s %s", resp.Status, b)
	}
	close(g.release)

	j = s.wait(t, "acme", first)
	if j.Status != "done" || j.Verdict != "valid" || j.Valid == nil || !*j.Valid || j.Report == nil ||
		j.Report.Verdict != "valid" || j.Report.ID != first || j.FinishedAt == nil || j.InputSize != int64(len(invoice)) {
		t.Fatalf("first job done: %+v", j)
	}
	if want := j.FinishedAt.Add(24 * time.Hour); j.ExpiresAt.Sub(want).Abs() > 2*time.Second {
		t.Errorf("expires_at %v, want about %v", j.ExpiresAt, want)
	}
	if j.Links["report_html"] == "" || j.Links["invoice_xml"] == "" {
		t.Errorf("links: %v", j.Links)
	}
	resp, b := s.do(t, "GET", "acme", "/api/v1/jobs/"+first+"/report.html")
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") ||
		resp.Header.Get("Content-Security-Policy") == "" || !bytes.Contains(b, []byte("<html")) {
		t.Errorf("report.html: %s %.100s", resp.Status, b)
	}
	resp, b = s.do(t, "GET", "acme", "/api/v1/jobs/"+first+"/invoice.xml")
	if resp.StatusCode != 200 || !bytes.Equal(b, invoice) || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("invoice.xml: %s", resp.Status)
	}

	j = s.wait(t, "acme", second)
	if j.Status != "done" || j.Verdict != "invalid" || j.Report == nil || j.Report.Language != "en" || len(j.Report.Findings) == 0 {
		t.Errorf("second job done: %+v", j)
	}
	if resp, b := s.do(t, "GET", "acme", "/api/v1/jobs/"+second+"/report.html"); resp.StatusCode != 404 || errorCode(t, b) != "no_html" {
		t.Errorf("report.html with html=0: %s %s", resp.Status, b)
	}
}

// A sync check is recorded as a job of mode sync with its files.
func TestSyncCheckIsAJob(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	resp, b := post(t, s.URL+"/acme/api/v1/check?html=1", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
	if resp.StatusCode != 200 {
		t.Fatalf("%s %s", resp.Status, b)
	}
	id := resp.Header.Get("X-Invocheck-Id")
	if decode(t, b).ID != id {
		t.Errorf("id %q in the body, %q in the header", decode(t, b).ID, id)
	}
	status, j := s.job(t, "acme", id)
	if status != 200 || j.Mode != "sync" || j.Status != "done" || j.Verdict != "valid" || j.Report == nil || j.Links["report_html"] == "" {
		t.Errorf("sync job: %d %+v", status, j)
	}
	for _, name := range []string{"invoice.xml", "report.json", "report.html"} {
		if _, err := os.Stat(filepath.Join(s.jobDir("acme", id), name)); err != nil {
			t.Error(err)
		}
	}
}

// An expired job is 410, the sweeper removes its files, and its row goes
// after buffer.keep_expired. A tenant's buffer TTL overrides the default.
func TestJobExpiry(t *testing.T) {
	ctx := context.Background()
	s := newServer(t, testConfig(nil), nil)
	beta, _ := s.db.TenantBySlug(ctx, "beta")
	if err := s.db.SetTenantBufferTTL(ctx, beta.ID, time.Hour); err != nil {
		t.Fatal(err)
	}
	a := s.wait(t, "acme", s.submit(t, "acme", read(t, validCase), ""))
	b := s.wait(t, "beta", s.submit(t, "beta", read(t, validCase), ""))
	if d := b.ExpiresAt.Sub(*b.FinishedAt); d < time.Hour-2*time.Second || d > time.Hour+2*time.Second {
		t.Errorf("beta's job expires %s after it finished, want 1h", d)
	}

	s.clock.Advance(2 * time.Hour)
	if status, _ := s.job(t, "beta", b.ID); status != 410 {
		t.Errorf("beta's job after 2h: %d, want 410", status)
	}
	if status, _ := s.job(t, "acme", a.ID); status != 200 {
		t.Errorf("acme's job after 2h: %d, want 200", status)
	}
	if err := s.jobs.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.jobDir("beta", b.ID)); !os.IsNotExist(err) {
		t.Errorf("beta's buffer after the sweep: %v", err)
	}
	if _, err := os.Stat(s.jobDir("acme", a.ID)); err != nil {
		t.Errorf("acme's buffer after the sweep: %v", err)
	}
	resp, body := s.do(t, "GET", "beta", "/api/v1/jobs/"+b.ID+"/invoice.xml")
	if resp.StatusCode != 410 || errorCode(t, body) != "expired" {
		t.Errorf("invoice.xml of an expired job: %s %s", resp.Status, body)
	}

	s.clock.Advance(23 * time.Hour)
	s.jobs.SweepNow(ctx)
	if status, _ := s.job(t, "acme", a.ID); status != 410 {
		t.Errorf("acme's job after 25h: %d, want 410", status)
	}
	s.clock.Advance(8 * 24 * time.Hour)
	s.jobs.SweepNow(ctx)
	for slug, id := range map[string]string{"acme": a.ID, "beta": b.ID} {
		if status, _ := s.job(t, slug, id); status != 404 {
			t.Errorf("%s's job after keep_expired: %d, want 404", slug, status)
		}
	}
}

// The list is the tenant's, newest first, paged; another tenant's job is
// 404 for reading and deleting.
func TestJobListAndIsolation(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	var ids []string
	for range 3 {
		resp, b := post(t, s.URL+"/acme/api/v1/check", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
		if resp.StatusCode != 200 {
			t.Fatalf("%s %s", resp.Status, b)
		}
		ids = append(ids, resp.Header.Get("X-Invocheck-Id"))
		s.clock.Advance(time.Second) // created_at has seconds
	}
	betaID := s.wait(t, "beta", s.submit(t, "beta", read(t, invalidCase), "")).ID

	type page struct {
		Jobs []jobJSON `json:"jobs"`
		Next string    `json:"next"`
	}
	list := func(slug, query string) page {
		t.Helper()
		resp, b := s.do(t, "GET", slug, "/api/v1/jobs"+query)
		if resp.StatusCode != 200 {
			t.Fatalf("list %s%s: %s %s", slug, query, resp.Status, b)
		}
		var p page
		json.Unmarshal(b, &p)
		return p
	}
	p := list("acme", "?limit=2")
	if len(p.Jobs) != 2 || p.Jobs[0].ID != ids[2] || p.Jobs[1].ID != ids[1] || !strings.HasPrefix(p.Next, ids[1]+".") || p.Jobs[0].Report != nil {
		t.Fatalf("first page: %+v", p)
	}
	next := p.Next
	p = list("acme", "?limit=2&before="+next)
	if len(p.Jobs) != 1 || p.Jobs[0].ID != ids[0] || p.Next != "" {
		t.Errorf("second page: %+v", p)
	}
	// The bare id of the page's last job does as well, as before.
	if p = list("acme", "?limit=2&before="+ids[1]); len(p.Jobs) != 1 || p.Jobs[0].ID != ids[0] {
		t.Errorf("second page after the id: %+v", p)
	}
	// Another tenant's cursor pages that tenant's own jobs only.
	if p = list("beta", "?before="+next); len(p.Jobs) != 0 {
		t.Errorf("beta's page after acme's cursor: %+v", p)
	}
	if p = list("acme", "?mode=poll"); len(p.Jobs) != 0 {
		t.Errorf("acme's poll jobs: %+v", p)
	}
	if p = list("acme", "?verdict=valid&mode=sync"); len(p.Jobs) != 3 {
		t.Errorf("acme's valid jobs: %+v", p)
	}
	if p = list("acme", "?verdict=invalid"); len(p.Jobs) != 0 {
		t.Errorf("acme's invalid jobs: %+v", p)
	}
	if p = list("beta", "?verdict=invalid"); len(p.Jobs) != 1 || p.Jobs[0].Verdict != "invalid" {
		t.Errorf("beta's invalid jobs: %+v", p)
	}
	if resp, b := s.do(t, "GET", "acme", "/api/v1/jobs?verdict=fine"); resp.StatusCode != 400 || !strings.Contains(string(b), "verdict") {
		t.Errorf("unknown verdict: %s %s", resp.Status, b)
	}
	if p = list("beta", ""); len(p.Jobs) != 1 || p.Jobs[0].ID != betaID {
		t.Errorf("beta's list: %+v", p)
	}
	if resp, _ := s.do(t, "GET", "beta", "/api/v1/jobs?before="+ids[0]); resp.StatusCode != 400 {
		t.Errorf("beta paging after acme's job: %s", resp.Status)
	}
	for _, path := range []string{"", "/report.html", "/invoice.xml"} {
		if resp, _ := s.do(t, "GET", "beta", "/api/v1/jobs/"+ids[0]+path); resp.StatusCode != 404 {
			t.Errorf("acme's job%s at beta: %s", path, resp.Status)
		}
	}
	if resp, _ := s.do(t, "DELETE", "beta", "/api/v1/jobs/"+ids[0]); resp.StatusCode != 404 {
		t.Errorf("DELETE of acme's job at beta: %s", resp.Status)
	}
	if status, _ := s.job(t, "acme", ids[0]); status != 200 {
		t.Errorf("acme's job after beta's DELETE: %d", status)
	}
	for _, bad := range []string{"../../etc", "AAAAAAAAAAAAAAAAAAAAAAAAAA", "x"} {
		if resp, _ := s.do(t, "GET", "acme", "/api/v1/jobs/"+bad); resp.StatusCode != 404 {
			t.Errorf("job %q: %s", bad, resp.Status)
		}
	}
	if resp, _ := s.do(t, "GET", "acme", "/api/v1/jobs?limit=500"); resp.StatusCode != 400 {
		t.Errorf("limit=500: %s", resp.Status)
	}
}

// DELETE removes the row and the files.
func TestJobDelete(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	id := s.wait(t, "acme", s.submit(t, "acme", read(t, validCase), "")).ID
	if _, err := os.Stat(s.jobDir("acme", id)); err != nil {
		t.Fatal(err)
	}
	if resp, b := s.do(t, "DELETE", "acme", "/api/v1/jobs/"+id); resp.StatusCode != 204 {
		t.Fatalf("DELETE: %s %s", resp.Status, b)
	}
	if _, err := os.Stat(s.jobDir("acme", id)); !os.IsNotExist(err) {
		t.Errorf("buffer after DELETE: %v", err)
	}
	if status, _ := s.job(t, "acme", id); status != 404 {
		t.Errorf("GET after DELETE: %d", status)
	}
	if resp, _ := s.do(t, "DELETE", "acme", "/api/v1/jobs/"+id); resp.StatusCode != 404 {
		t.Errorf("second DELETE: %s", resp.Status)
	}
}

// A full queue answers 429 and stores nothing.
func TestJobQueueFull(t *testing.T) {
	g := newGate(t)
	s := newServer(t, testConfig(func(c *config.Config) { c.Jobs.Workers = 1; c.Jobs.Queue = 1 }), g)
	defer close(g.release)
	s.submit(t, "acme", read(t, validCase), "")
	<-g.started // the first job runs, the queue is empty
	s.submit(t, "beta", read(t, validCase), "")
	resp, b := post(t, s.URL+"/acme/api/v1/jobs", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
	if resp.StatusCode != 429 || errorCode(t, b) != "queue_full" || resp.Header.Get("Retry-After") == "" {
		t.Errorf("third job: %s %s", resp.Status, b)
	}
	resp, b = s.do(t, "GET", "acme", "/api/v1/jobs")
	if n := strings.Count(string(b), `"id"`); resp.StatusCode != 200 || n != 1 {
		t.Errorf("acme has %d jobs: %s", n, b)
	}
}

// jobs.tenant_queue keeps one tenant from filling the queue for all: its
// jobs beyond the share answer 429 tenant_queue_full while another tenant
// still gets its job in, and its share is free again once its jobs ran.
func TestJobTenantQueueFull(t *testing.T) {
	g := newGate(t)
	s := newServer(t, testConfig(func(c *config.Config) { c.Jobs.Workers = 1; c.Jobs.Queue = 10; c.Jobs.TenantQueue = 2 }), g)
	released := false
	defer func() {
		if !released {
			close(g.release)
		}
	}()
	first := s.submit(t, "acme", read(t, validCase), "")
	<-g.started // running: no longer in the queue
	ids := []string{first, s.submit(t, "acme", read(t, validCase), ""), s.submit(t, "acme", read(t, validCase), "")}
	resp, b := post(t, s.URL+"/acme/api/v1/jobs", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
	if resp.StatusCode != 429 || errorCode(t, b) != "tenant_queue_full" || resp.Header.Get("Retry-After") == "" {
		t.Errorf("acme's fourth job: %s %s", resp.Status, b)
	}
	ids = append(ids, s.submit(t, "beta", read(t, validCase), ""))
	close(g.release)
	released = true
	for i, id := range ids {
		slug := "acme"
		if i == 3 {
			slug = "beta"
		}
		s.wait(t, slug, id)
	}
	s.wait(t, "acme", s.submit(t, "acme", read(t, validCase), ""))
}

// An administrator's cap shortens the buffer TTL, also the default one.
func TestJobTTLCap(t *testing.T) {
	ctx := context.Background()
	s := newServer(t, testConfig(nil), nil)
	acme, _ := s.db.TenantBySlug(ctx, "acme")
	if err := s.db.UpdateTenantAdmin(ctx, acme.ID, store.TenantAdmin{Name: "acme", Enabled: true, BufferTTLMax: 2 * time.Hour}); err != nil {
		t.Fatal(err)
	}
	j := s.wait(t, "acme", s.submit(t, "acme", read(t, validCase), ""))
	if d := j.ExpiresAt.Sub(*j.FinishedAt); d < 2*time.Hour-2*time.Second || d > 2*time.Hour+2*time.Second {
		t.Errorf("job expires %s after it finished, want the cap of 2h", d)
	}
}

// A client that fetches a page and deletes its jobs gets the next page
// with the page's cursor: it holds the time of the last job, which is
// gone. Its bare id is a 400 then.
func TestJobListCursorAfterDelete(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	var ids []string
	for range 3 {
		resp, b := post(t, s.URL+"/acme/api/v1/check", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
		if resp.StatusCode != 200 {
			t.Fatalf("%s %s", resp.Status, b)
		}
		ids = append(ids, resp.Header.Get("X-Invocheck-Id"))
		s.clock.Advance(time.Second)
	}
	var p struct {
		Jobs []jobJSON `json:"jobs"`
		Next string    `json:"next"`
	}
	resp, b := s.do(t, "GET", "acme", "/api/v1/jobs?limit=2")
	if json.Unmarshal(b, &p); resp.StatusCode != 200 || len(p.Jobs) != 2 || p.Next == "" {
		t.Fatalf("first page: %s %s", resp.Status, b)
	}
	for _, j := range p.Jobs {
		if resp, _ := s.do(t, "DELETE", "acme", "/api/v1/jobs/"+j.ID); resp.StatusCode != 204 {
			t.Fatalf("DELETE %s: %s", j.ID, resp.Status)
		}
	}
	next := p.Next
	p.Jobs, p.Next = nil, ""
	resp, b = s.do(t, "GET", "acme", "/api/v1/jobs?limit=2&before="+next)
	if json.Unmarshal(b, &p); resp.StatusCode != 200 || len(p.Jobs) != 1 || p.Jobs[0].ID != ids[0] || p.Next != "" {
		t.Errorf("page after the deleted jobs: %s %s", resp.Status, b)
	}
	if resp, _ := s.do(t, "GET", "acme", "/api/v1/jobs?before="+ids[1]); resp.StatusCode != 400 {
		t.Errorf("the id of a deleted job: %s", resp.Status)
	}
	for _, bad := range []string{".5", "x.y", "x.-1"} {
		if resp, _ := s.do(t, "GET", "acme", "/api/v1/jobs?before="+bad); resp.StatusCode != 400 {
			t.Errorf("before=%s: %s", bad, resp.Status)
		}
	}
}

// A PDF with an embedded invoice XML (Factur-X) is checked by its XML; the
// report names the container, and the input is served back as a PDF.
func TestSyncPDF(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	pdf := pdfgen.Build(pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: read(t, "../../tests/cius/zugferd-2.5.2-en16931/SCHEMA/valid-en16931-cii.xml"), AFRelationship: "Alternative"}},
		Level:       "EN 16931", FileName: "factur-x.xml",
	})
	resp, b := post(t, s.URL+"/acme/api/v1/check?lang=en", "application/pdf", pdf, "Authorization", s.bearer("acme"))
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %s", resp.Status, b)
	}
	if r := decode(t, b); r.Verdict != "valid" || r.Format != "cii" || !bytes.Contains(b, []byte(`"container":{"kind":"pdf","pdfVersion":"1.7","file":"factur-x.xml"`)) {
		t.Errorf("%s", b)
	}
	id := resp.Header.Get("X-Invocheck-Id")
	resp, got := s.do(t, "GET", "acme", "/api/v1/jobs/"+id+"/invoice.xml")
	if resp.StatusCode != 200 || !bytes.Equal(got, pdf) || resp.Header.Get("Content-Type") != "application/pdf" ||
		resp.Header.Get("Content-Disposition") != `attachment; filename="`+id+`.pdf"` {
		t.Errorf("input: %s %v", resp.Status, resp.Header)
	}
	// A PDF without invoice XML is answered, as unchecked.
	resp, b = post(t, s.URL+"/acme/api/v1/check?lang=en", "application/pdf", pdfgen.Build(pdfgen.Options{}), "Authorization", s.bearer("acme"))
	if r := decode(t, b); resp.StatusCode != 200 || r.Verdict != "unchecked" || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Message, "embeds no invoice XML") {
		t.Errorf("%s %s", resp.Status, b)
	}
}

// A job whose files are gone from the buffer while its row says it is
// not expired (main.db restored from a backup, the buffer not) is 410
// like an expired one, not a server error (AF4).
func TestJobWithoutFilesIsGone(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	id := s.submit(t, "acme", read(t, validCase), "?html=1")
	if j := s.wait(t, "acme", id); j.Status != "done" {
		t.Fatalf("job: %+v", j)
	}
	if err := os.RemoveAll(s.jobDir("acme", id)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "/report.html", "/invoice.xml"} {
		resp, body := s.do(t, "GET", "acme", "/api/v1/jobs/"+id+path)
		if resp.StatusCode != http.StatusGone || errorCode(t, body) != "expired" {
			t.Errorf("GET %q of a job without files: %s %s", path, resp.Status, body)
		}
	}
}

// An input that starts like a sealed object (the magic of package seal)
// is checked and served back as it was: in a buffer in the clear it read
// as sealed, so the job failed without a report, its input could not be
// downloaded, and with retention on it could not be archived and stayed
// in the buffer for good (review AY3).
func TestJobInputLikeASealedObject(t *testing.T) {
	s := newServer(t, testConfig(func(c *config.Config) { c.Jobs.Workers = 1 }), local(t))
	invoice := []byte("\x00ICS\x02 not an invoice of a client")
	id := s.submit(t, "acme", invoice, "")
	j := s.wait(t, "acme", id)
	if j.Status != "done" || j.Report == nil {
		t.Fatalf("job: %+v", j)
	}
	resp, b := s.do(t, "GET", "acme", "/api/v1/jobs/"+id+"/invoice.xml")
	if resp.StatusCode != 200 || !bytes.Equal(b, invoice) {
		t.Errorf("invoice.xml: %s %q", resp.Status, b)
	}
}

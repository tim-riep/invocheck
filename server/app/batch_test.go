package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/config"
)

// submittedJSON is the answer of POST /batches.
type submittedJSON struct {
	ID      string                          `json:"id"`
	URL     string                          `json:"url"`
	Files   int                             `json:"files"`
	Skipped []struct{ Name, Reason string } `json:"skipped"`
}

type batchJSON struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	URL    string `json:"url"`
	Counts struct {
		Files, Queued, Running, Done, Failed, Valid, Invalid, Countable, Duplicates int
		NotCountable                                                                int `json:"not_countable"`
	} `json:"counts"`
	Skipped []struct{ Name, Reason string } `json:"skipped"`
	Links   map[string]string               `json:"links"`
	Results []struct {
		Name, Status, Verdict string
		JobID                 string `json:"job_id"`
		Duplicate             bool
		URL                   string
	} `json:"files"`
}

func zipOf(t *testing.T, files ...any) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i+1 < len(files); i += 2 {
		w, err := zw.Create(files[i].(string))
		if err != nil {
			t.Fatal(err)
		}
		w.Write(files[i+1].([]byte))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (f *fixture) submitBatch(t *testing.T, slug, ctype string, body []byte, query string) (int, []byte) {
	t.Helper()
	resp, b := post(t, f.URL+"/"+slug+"/api/v1/batches"+query, ctype, body, "Authorization", f.bearer(slug))
	return resp.StatusCode, b
}

func (f *fixture) waitBatch(t *testing.T, slug, id string) batchJSON {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		resp, b := f.do(t, "GET", slug, "/api/v1/batches/"+id)
		if resp.StatusCode != 200 {
			t.Fatalf("GET batch: %s %s", resp.Status, b)
		}
		var bj batchJSON
		if err := json.Unmarshal(b, &bj); err != nil {
			t.Fatal(err)
		}
		if bj.Status == "done" {
			return bj
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the batch did not finish")
	return batchJSON{}
}

func TestBatchLifecycle(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	valid, invalid := read(t, validCase), read(t, invalidCase)
	z := zipOf(t, "in/valid.xml", valid, "in/invalid.xml", invalid, "in/copy.xml", valid, "notes.txt", []byte("x"),
		"__MACOSX/in/._valid.xml", []byte("x"))
	status, b := s.submitBatch(t, "acme", "application/zip", z, "?name=march.zip&lang=en")
	if status != http.StatusAccepted {
		t.Fatalf("POST /batches: %d %s", status, b)
	}
	var sub submittedJSON
	json.Unmarshal(b, &sub)
	if sub.Files != 3 || len(sub.Skipped) != 1 || sub.Skipped[0].Name != "notes.txt" || sub.URL != "/acme/api/v1/batches/"+sub.ID {
		t.Fatalf("POST /batches: %s", b)
	}
	bj := s.waitBatch(t, "acme", sub.ID)
	c := bj.Counts
	if c.Files != 3 || c.Done != 3 || c.Valid != 2 || c.Invalid != 1 || c.Duplicates != 1 || c.Countable+c.NotCountable != 2 {
		t.Errorf("counts %+v", c)
	}
	if len(bj.Results) != 3 || bj.Results[0].Name != "valid.xml" || bj.Results[1].Verdict != "invalid" || !bj.Results[2].Duplicate ||
		bj.Results[0].URL != "/acme/api/v1/jobs/"+bj.Results[0].JobID {
		t.Errorf("files %+v", bj.Results)
	}
	// Each file is a job of its own.
	if _, j := s.job(t, "acme", bj.Results[1].JobID); j.Status != "done" || j.Report == nil || j.Report.Language != "en" {
		t.Errorf("a batch's job: %+v", j)
	}

	resp, b := s.do(t, "GET", "acme", "/api/v1/batches/"+sub.ID+"/summary.json")
	var sum struct {
		Rules []struct {
			Rule            string
			Files, Findings int
		} `json:"findings_by_rule"`
		Files []struct {
			Errors *int `json:"errors"`
		} `json:"files"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(b, &sum) != nil || len(sum.Rules) == 0 || sum.Rules[0].Files != 1 ||
		len(sum.Files) != 3 || sum.Files[1].Errors == nil || *sum.Files[1].Errors == 0 {
		t.Errorf("summary.json: %s %s", resp.Status, b)
	}
	resp, b = s.do(t, "GET", "acme", "/api/v1/batches/"+sub.ID+"/results.csv")
	rows, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if resp.StatusCode != 200 || err != nil || len(rows) != 5 || rows[0][0] != "position" || rows[4][3] != "skipped" ||
		!strings.HasPrefix(resp.Header.Get("Content-Type"), "text/csv") {
		t.Errorf("results.csv: %s %v %q", resp.Status, err, rows)
	}
	resp, b = s.do(t, "GET", "acme", "/api/v1/batches/"+sub.ID+"/report.html")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") == "" ||
		!bytes.Contains(b, []byte(`href="/acme/api/v1/jobs/`+bj.Results[0].JobID+`/report.html"`)) || !bytes.Contains(b, []byte("march.zip")) {
		t.Errorf("report.html: %s %.300s", resp.Status, b)
	}

	// The list, and another tenant sees none of it.
	resp, b = s.do(t, "GET", "acme", "/api/v1/batches")
	if resp.StatusCode != 200 || !bytes.Contains(b, []byte(sub.ID)) {
		t.Errorf("list: %s %s", resp.Status, b)
	}
	for _, p := range []string{"", "/summary.json", "/results.csv", "/report.html"} {
		if resp, _ := s.do(t, "GET", "beta", "/api/v1/batches/"+sub.ID+p); resp.StatusCode != 404 {
			t.Errorf("beta's GET of acme's batch%s: %s", p, resp.Status)
		}
	}
	if resp, b := s.do(t, "GET", "beta", "/api/v1/batches"); bytes.Contains(b, []byte(sub.ID)) {
		t.Errorf("beta's list: %s %s", resp.Status, b)
	}
	if resp, _ := s.do(t, "DELETE", "beta", "/api/v1/batches/"+sub.ID); resp.StatusCode != 404 {
		t.Errorf("beta's DELETE: %s", resp.Status)
	}

	// The delete takes the jobs with it.
	if resp, _ := s.do(t, "DELETE", "acme", "/api/v1/batches/"+sub.ID); resp.StatusCode != 204 {
		t.Fatalf("DELETE: %s", resp.Status)
	}
	if resp, _ := s.do(t, "GET", "acme", "/api/v1/batches/"+sub.ID); resp.StatusCode != 404 {
		t.Errorf("GET after DELETE: %s", resp.Status)
	}
	if status, _ := s.job(t, "acme", bj.Results[0].JobID); status != 404 {
		t.Errorf("a job of a deleted batch: %d", status)
	}
}

func TestBatchMultipart(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("html", "0")
	w, _ := mw.CreateFormFile("files", "one.xml")
	w.Write(read(t, validCase))
	w, _ = mw.CreateFormFile("files", "more.zip")
	w.Write(zipOf(t, "two.xml", read(t, invalidCase)))
	mw.Close()
	status, b := s.submitBatch(t, "acme", mw.FormDataContentType(), buf.Bytes(), "")
	if status != http.StatusAccepted {
		t.Fatalf("POST /batches: %d %s", status, b)
	}
	var sub submittedJSON
	json.Unmarshal(b, &sub)
	bj := s.waitBatch(t, "acme", sub.ID)
	if bj.Counts.Files != 2 || bj.Counts.Valid != 1 || bj.Counts.Invalid != 1 || bj.Results[1].Name != "two.xml" {
		t.Errorf("batch %+v", bj)
	}
	// html=0: the summary links no report.
	if _, b := s.do(t, "GET", "acme", "/api/v1/batches/"+sub.ID+"/report.html"); bytes.Contains(b, []byte("report.html\"")) {
		t.Errorf("report.html links reports of html=0: %.300s", b)
	}
}

func TestBatchRefusals(t *testing.T) {
	s := newServer(t, testConfig(func(c *config.Config) {
		c.Jobs.BatchMaxFiles = 3
		c.Jobs.Queue = 4
	}), nil)
	x := []byte("<Invoice/>")
	for _, c := range []struct {
		name, ctype string
		body        []byte
		status      int
		code        string
	}{
		{"traversal", "application/zip", zipOf(t, "../a.xml", x), 400, "bad_batch"},
		{"too many", "application/zip", zipOf(t, "1.xml", x, "2.xml", x, "3.xml", x, "4.xml", x), 413, "batch_too_large"},
		{"bomb", "application/zip", zipOf(t, "bomb.xml", make([]byte, 8<<20)), 413, "batch_too_large"},
		{"empty", "application/zip", zipOf(t, "a.txt", x), 400, "bad_batch"},
		{"not a zip", "application/zip", x, 400, "bad_batch"},
		{"xml", "application/xml", x, 415, "unsupported_media_type"},
		{"callback", "application/zip", zipOf(t, "a.xml", x), 400, "no_callback_secret"},
	} {
		q := ""
		if c.name == "callback" {
			q = "?callback_url=https://example.com/cb"
		}
		status, b := s.submitBatch(t, "acme", c.ctype, c.body, q)
		if status != c.status || errorCode(t, b) != c.code {
			t.Errorf("%s: %d %s", c.name, status, b)
		}
	}
}

// A batch must fit into the queue whole; its jobs take their turns with
// another tenant's.
func TestBatchQueue(t *testing.T) {
	g := newGate(t)
	s := newServer(t, testConfig(func(c *config.Config) {
		c.Jobs.Workers = 1
		c.Jobs.Queue = 4
	}), g)
	x := read(t, validCase)
	status, b := s.submitBatch(t, "acme", "application/zip", zipOf(t, "1.xml", x, "2.xml", x, "3.xml", x), "")
	if status != http.StatusAccepted {
		t.Fatalf("a batch of 3: %d %s", status, b)
	}
	var sub submittedJSON
	json.Unmarshal(b, &sub)
	<-g.started
	// Two of acme's wait; three more do not fit.
	status, b = s.submitBatch(t, "acme", "application/zip", zipOf(t, "1.xml", x, "2.xml", x, "3.xml", x), "")
	if status != http.StatusTooManyRequests || errorCode(t, b) != "queue_full" {
		t.Errorf("a batch beyond the queue: %d %s", status, b)
	}
	// Five files never fit into a queue of four.
	status, b = s.submitBatch(t, "acme", "application/zip", zipOf(t, "1.xml", x, "2.xml", x, "3.xml", x, "4.xml", x, "5.xml", x), "")
	if status != http.StatusRequestEntityTooLarge || errorCode(t, b) != "batch_too_large" {
		t.Errorf("a batch beyond the queue's size: %d %s", status, b)
	}
	// beta's single job waits for at most one more of acme's files (the
	// round robin of the queue), not for the whole batch.
	beta := s.submit(t, "beta", x, "")
	for range 2 {
		g.release <- struct{}{}
		<-g.started
	}
	_, j := s.job(t, "beta", beta)
	if j.Status != "running" {
		t.Errorf("beta's job after acme's first file: %s", j.Status)
	}
	close(g.release)
	if bj := s.waitBatch(t, "acme", sub.ID); bj.Counts.Valid != 3 {
		t.Errorf("batch %+v", bj.Counts)
	}
}

// The panel uploads a batch, shows it with its files and serves its
// summary, whose links go to the panel's reports.
func TestPanelBatch(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	resp, body := b.get("/acme/panel/batches")
	wantStatus(t, "batches page", resp, body, 200)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("csrf", b.csrf)
	w, _ := mw.CreateFormFile("files", "march.zip")
	w.Write(zipOf(t, "a.xml", read(t, validCase), "b.xml", read(t, invalidCase), "c.txt", []byte("x")))
	mw.Close()
	req, _ := http.NewRequest("POST", f.URL+"/acme/panel/batches", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, rb := b.do(req)
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/acme/panel/batches/") {
		t.Fatalf("upload: %s %s %.400s", resp.Status, loc, rb)
	}
	id := strings.TrimPrefix(loc, "/acme/panel/batches/")
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, body = b.get(loc)
		wantStatus(t, "batch page", resp, body, 200)
		if strings.Contains(body, "march.zip") && !strings.Contains(body, "waiting") && strings.Contains(body, `class="verdict invalid"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("batch page: %.1500s", body)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(body, "c.txt") || !strings.Contains(body, "/acme/panel/jobs/") {
		t.Errorf("batch page: %.1500s", body)
	}
	resp, body = b.get(loc + "/report.html")
	wantStatus(t, "report", resp, body, 200)
	if !strings.Contains(body, `href="/acme/panel/jobs/`) || !strings.HasPrefix(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("report: %.600s", body)
	}
	resp, body = b.get(loc + "/results.csv")
	wantStatus(t, "csv", resp, body, 200)
	if strings.Count(body, "\n") != 4 {
		t.Errorf("csv: %s", body)
	}
	resp, body = b.get(loc + "/summary.json")
	wantStatus(t, "json", resp, body, 200)
	resp, body = b.get("/acme/panel/batches")
	if !strings.Contains(body, id) {
		t.Errorf("list: %.800s", body)
	}
	// Another tenant's member does not see it.
	other := f.browser(t)
	other.login("beta", "owner@beta.test")
	if resp, body := other.get("/beta/panel/batches/" + id); resp.StatusCode != 404 {
		t.Errorf("beta: %s %.200s", resp.Status, body)
	}
	b.get(loc)
	resp, body = b.post(loc+"/delete", nil)
	wantStatus(t, "delete", resp, body, 303)
	resp, body = b.get(loc)
	wantStatus(t, "deleted batch", resp, body, 404)
}

// A batch with a callback URL is delivered once, when its last file has
// ended: the batch with its counts and files, signed like a job's.
func TestBatchCallback(t *testing.T) {
	s := newServer(t, testConfig(localCallbacks), nil)
	h := newHook(t, 200)
	const secret = "a-callback-secret-of-acme-0123456789"
	s.setSecret(t, "acme", secret)
	z := zipOf(t, "a.xml", read(t, validCase), "b.xml", read(t, invalidCase))
	status, b := s.submitBatch(t, "acme", "application/zip", z, "?callback_url="+url.QueryEscape(h.URL+"/hook"))
	if status != http.StatusAccepted {
		t.Fatalf("POST /batches: %d %s", status, b)
	}
	var sub submittedJSON
	json.Unmarshal(b, &sub)
	s.waitBatch(t, "acme", sub.ID)
	ctx := context.Background()
	if err := s.cb.RunDue(ctx); err != nil {
		t.Fatal(err)
	}
	s.cb.RunDue(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.bodies) != 1 {
		t.Fatalf("%d deliveries", len(h.bodies))
	}
	hdr, body := h.hdrs[0], h.bodies[0]
	ts, _ := strconv.ParseInt(hdr.Get(callback.HeaderTimestamp), 10, 64)
	if !callback.Verify(secret, ts, body, hdr.Get(callback.HeaderSignature)) || hdr.Get(callback.HeaderBatch) != sub.ID {
		t.Errorf("headers %v", hdr)
	}
	var bj batchJSON
	if err := json.Unmarshal(body, &bj); err != nil || bj.ID != sub.ID || bj.Status != "done" || bj.Counts.Valid != 1 ||
		bj.Counts.Invalid != 1 || len(bj.Results) != 2 {
		t.Errorf("body %s", body)
	}
	resp, b := s.do(t, "GET", "acme", "/api/v1/batches/"+sub.ID)
	var st struct{ Callback *callbackJSON }
	if json.Unmarshal(b, &st) != nil || st.Callback == nil || st.Callback.State != "delivered" || st.Callback.URL != h.URL+"/hook" {
		t.Errorf("GET batch: %s %s", resp.Status, b)
	}
	h.mu.Unlock()
	// Delivered once more on request.
	resp, b = s.do(t, "POST", "acme", "/api/v1/batches/"+sub.ID+"/callback")
	var c callbackJSON
	if resp.StatusCode != http.StatusAccepted || json.Unmarshal(b, &c) != nil || c.State != "pending" || c.Attempts != 0 {
		t.Fatalf("redeliver: %s %s", resp.Status, b)
	}
	s.cb.RunDue(ctx)
	h.mu.Lock()
	if len(h.bodies) != 2 || h.hdrs[1].Get(callback.HeaderBatch) != sub.ID {
		t.Errorf("%d deliveries", len(h.bodies))
	}
	// Both deliveries are in the history, each counted as attempt 1.
	resp, b = s.do(t, "GET", "acme", "/api/v1/batches/"+sub.ID+"/callback")
	var hist struct {
		State   string
		History []struct {
			Attempt int
			Status  int
			State   string
		}
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &hist) != nil || hist.State != "delivered" || len(hist.History) != 2 ||
		hist.History[0].Attempt != 1 || hist.History[0].Status != 200 || hist.History[0].State != "delivered" {
		t.Errorf("history: %s %s", resp.Status, b)
	}
}

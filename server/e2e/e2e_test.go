//go:build e2e

// Package e2e tests the compose stack of deploy/docker-compose.yml from
// the outside: the gateway's API and admin panel, two workers, the
// measurement server, MinIO and SFTP. deploy/e2e/run.sh brings the stack
// up, runs this test with the environment below and tears it down:
//
//	E2E_BASE_URL       the gateway, e.g. http://localhost:8080
//	E2E_COMPOSE        the compose command line with project and files,
//	                   split at spaces (docker compose -p ... -f ...)
//	E2E_CALLBACK_HOST  the name under which the gateway reaches this
//	                   process (host.docker.internal)
//	E2E_S3_ENDPOINT    MinIO as published on the host (127.0.0.1:19000)
//	E2E_S3_ACCESS_KEY, E2E_S3_SECRET_KEY
//	E2E_METRICS_URL    the gateway's metrics (http://127.0.0.1:9100/metrics);
//	                   optional
//	E2E_ENCRYPTED      1 if the gateway encrypts the archive at rest
//	                   (blob.encryption): the objects in MinIO and on the
//	                   SFTP server must be sealed, else plain
//
// It expects a fresh stack (no admin, no tenants yet). Its last
// subtests restore main.db (stopping and starting the gateway) and
// delete the tenants acme and beta: run it once per stack.
package e2e

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/seal"
)

const (
	adminEmail     = "root@example.com"
	adminPassword  = "e2e-admin-password-0123456789"
	callbackSecret = "e2e-callback-secret-0123456789abcdefghijkl"
)

type env struct {
	base    string
	compose []string
	cbHost  string
	admin   *http.Client
	keys    map[string]string
}

func getenv(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Skipf("%s is not set; run deploy/e2e/run.sh", name)
	}
	return v
}

func scenario(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "tests", "scenarios", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// dc runs a compose command and returns its standard output.
func (e *env) dc(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	a := append(append([]string{}, e.compose[1:]...), args...)
	c := exec.Command(e.compose[0], a...)
	c.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		t.Fatalf("%s %s: %v\n%s%s", e.compose[0], strings.Join(a, " "), err, out.String(), errb.String())
	}
	return out.String()
}

// cli runs invocheck-server in the gateway's container.
func (e *env) cli(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	return e.dc(t, stdin, append([]string{"exec", "-T", "server", "/invocheck-server"}, args...)...)
}

func waitFor(t *testing.T, what string, d time.Duration, f func() (bool, string)) {
	t.Helper()
	end := time.Now().Add(d)
	last := ""
	for time.Now().Before(end) {
		ok, state := f()
		if ok {
			return
		}
		last = state
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("%s: not reached in %v; last: %s", what, d, last)
}

// encrypted reports whether the stack encrypts the archive (E2E_ENCRYPTED).
func encrypted() bool { return os.Getenv("E2E_ENCRYPTED") == "1" }

func TestStack(t *testing.T) {
	e := &env{
		base:    strings.TrimRight(getenv(t, "E2E_BASE_URL"), "/"),
		compose: strings.Fields(getenv(t, "E2E_COMPOSE")),
		cbHost:  getenv(t, "E2E_CALLBACK_HOST"),
		keys:    map[string]string{},
	}
	waitFor(t, "gateway healthy", 2*time.Minute, func() (bool, string) {
		r, err := http.Get(e.base + "/healthz")
		if err != nil {
			return false, err.Error()
		}
		r.Body.Close()
		return r.StatusCode == 200, r.Status
	})

	// Bootstrap with the CLI: an admin, three tenants, a key each.
	e.cli(t, adminPassword+"\n", "admin", "create-admin", "-password-stdin", adminEmail)
	for _, slug := range []string{"acme", "beta", "stats"} {
		e.cli(t, "", "tenant", "create", slug)
		key := strings.TrimSpace(e.cli(t, "", "apikey", "create", slug))
		if !strings.HasPrefix(key, "ick_") {
			t.Fatalf("apikey create %s: %q", slug, key)
		}
		e.keys[slug] = key
	}
	e.cli(t, callbackSecret+"\n", "tenant", "set-callback-secret", "-stdin", "beta")

	// Retention through the admin panel: acme archives in MinIO, beta on
	// the SFTP server.
	e.adminLogin(t)
	e.saveTenant(t, "acme", "1", "minio")
	e.saveTenant(t, "beta", "1", "sftp")

	t.Run("sync", func(t *testing.T) {
		var rep struct {
			ID, Verdict string
		}
		code := e.post(t, "acme", "/api/v1/check", scenario(t, "reverse-charge/valid-cii.xml"), "", &rep)
		if code != 200 || rep.Verdict != "valid" || rep.ID == "" {
			t.Fatalf("sync check: %d %+v", code, rep)
		}
		code = e.post(t, "acme", "/api/v1/check", scenario(t, "reverse-charge/invalid-line-rate-ubl.xml"), "", &rep)
		if code != 200 || rep.Verdict != "invalid" {
			t.Fatalf("sync check of an invalid invoice: %d %+v", code, rep)
		}
	})

	t.Run("async-poll", func(t *testing.T) {
		j := e.job(t, "acme", scenario(t, "credit-note/valid-ubl.xml"), "")
		if j.Verdict != "valid" {
			t.Fatalf("job: %+v", j)
		}
		r := e.get(t, "acme", j.URL+"/report.html")
		if !bytes.Contains(r, []byte("<html")) {
			t.Fatalf("report.html: %.200s", r)
		}
	})

	t.Run("async-callback", func(t *testing.T) {
		got := make(chan *http.Request, 4)
		bodies := make(chan []byte, 4)
		ln, err := net.Listen("tcp", "0.0.0.0:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			got <- r
			bodies <- b
		})}
		go srv.Serve(ln)
		defer srv.Close()
		port := ln.Addr().(*net.TCPAddr).Port
		cb := fmt.Sprintf("http://%s:%d/hook", e.cbHost, port)
		var acc struct{ ID, Status string }
		code := e.post(t, "beta", "/api/v1/jobs?callback_url="+url.QueryEscape(cb), scenario(t, "small-business/valid-cii.xml"), "", &acc)
		if code != http.StatusAccepted || acc.ID == "" {
			t.Fatalf("callback job: %d %+v", code, acc)
		}
		select {
		case r := <-got:
			b := <-bodies
			ts, _ := strconv.ParseInt(r.Header.Get(callback.HeaderTimestamp), 10, 64)
			if !callback.Verify(callbackSecret, ts, b, r.Header.Get(callback.HeaderSignature)) {
				t.Errorf("callback signature does not verify: %q", r.Header.Get(callback.HeaderSignature))
			}
			if r.Header.Get(callback.HeaderJob) != acc.ID || !bytes.Contains(b, []byte(acc.ID)) {
				t.Errorf("callback for job %q: %s %.300s", acc.ID, r.Header.Get(callback.HeaderJob), b)
			}
			var body struct{ Verdict string }
			json.Unmarshal(b, &body)
			if body.Verdict != "valid" {
				t.Errorf("callback verdict %q: %.300s", body.Verdict, b)
			}
		case <-time.After(90 * time.Second):
			t.Fatal("no callback within 90s")
		}
		waitFor(t, "callback delivered", 30*time.Second, func() (bool, string) {
			var j jobView
			e.getJSON(t, "beta", "/beta/api/v1/jobs/"+acc.ID, &j)
			return j.Status == "done" && j.Callback != nil && j.Callback.State == "delivered",
				fmt.Sprintf("%s %+v", j.Status, j.Callback)
		})
	})

	t.Run("retention", func(t *testing.T) { e.retention(t) })

	t.Run("statistics", func(t *testing.T) {
		// Two countable checks of one document (the CII and the UBL of a
		// scenario share the key) and one that is not countable.
		for _, f := range []string{"reverse-charge/valid-cii.xml", "reverse-charge/valid-ubl.xml", "not-countable/valid-cii.xml"} {
			var rep struct{ Verdict string }
			if code := e.post(t, "stats", "/api/v1/check", scenario(t, f), "", &rep); code != 200 || rep.Verdict != "valid" {
				t.Fatalf("%s: %d %+v", f, code, rep)
			}
		}
		want := map[string]string{"checks": "3", "countable": "2", "not_countable": "1", "documents": "1"}
		waitFor(t, "statistics of tenant stats", time.Minute, func() (bool, string) {
			row := e.statsRow(t, "stats")
			for k, v := range want {
				if row[k] != v {
					return false, fmt.Sprint(row)
				}
			}
			return true, ""
		})
	})

	// Checks while the measurement server is down wait in the workers'
	// outboxes and count once it is back; the document is counted once.
	t.Run("measurement-outage", func(t *testing.T) {
		e.dc(t, "", "kill", "measurement")
		for _, f := range []string{"reverse-charge/valid-ubl.xml", "reverse-charge/valid-cii.xml"} {
			var rep struct{ Verdict string }
			if code := e.post(t, "stats", "/api/v1/check", scenario(t, f), "", &rep); code != 200 || rep.Verdict != "valid" {
				t.Fatalf("%s with measurement down: %d %+v", f, code, rep)
			}
		}
		// Long enough for the batches to close (batch_interval 1s in
		// compose.e2e.yml) and their first send to fail.
		time.Sleep(4 * time.Second)
		e.dc(t, "", "start", "measurement")
		want := map[string]string{"checks": "5", "countable": "4", "not_countable": "1", "documents": "1"}
		waitFor(t, "statistics of tenant stats after the outage", 2*time.Minute, func() (bool, string) {
			row := e.statsRow(t, "stats")
			for k, v := range want {
				if row[k] != v {
					return false, fmt.Sprint(row)
				}
			}
			return true, ""
		})
	})

	t.Run("failover", func(t *testing.T) {
		waitFor(t, "both workers up", time.Minute, func() (bool, string) {
			w := e.workers(t)
			return w["worker1"].up && w["worker2"].up, fmt.Sprint(w)
		})
		before := e.workers(t)["worker2"].checks
		e.dc(t, "", "kill", "worker1")
		for i := 0; i < 6; i++ {
			var rep struct{ Verdict string }
			code := e.post(t, "acme", "/api/v1/check", scenario(t, "intra-community/valid-cii.xml"), "", &rep)
			if code != 200 || rep.Verdict != "valid" {
				t.Fatalf("check %d with worker1 down: %d %+v", i, code, rep)
			}
		}
		if j := e.job(t, "acme", scenario(t, "intra-community/valid-ubl.xml"), ""); j.Verdict != "valid" {
			t.Fatalf("job with worker1 down: %+v", j)
		}
		w := e.workers(t)
		if w["worker1"].up || w["worker2"].checks < before+7 {
			t.Errorf("after 7 checks with worker1 killed: %v (worker2 had %d)", w, before)
		}
		e.dc(t, "", "start", "worker1")
		waitFor(t, "worker1 up again", time.Minute, func() (bool, string) {
			w := e.workers(t)
			return w["worker1"].up, fmt.Sprint(w)
		})
	})

	// Every check reached the statistics, those of the killed worker too
	// (its outbox survives in its volume and is sent after the restart):
	// acme had two sync checks, a job, and six sync checks and a job in
	// the failover.
	t.Run("measurement-complete", func(t *testing.T) {
		waitFor(t, "statistics of tenant acme", 2*time.Minute, func() (bool, string) {
			row := e.statsRow(t, "acme")
			return row["checks"] == "10", fmt.Sprint(row)
		})
	})

	// The gateway's metrics count the checks of tenant acme and see both
	// workers up again.
	t.Run("metrics", func(t *testing.T) {
		u := os.Getenv("E2E_METRICS_URL")
		if u == "" {
			t.Skip("E2E_METRICS_URL is not set")
		}
		resp, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		out := string(b)
		for _, s := range []string{
			`invocheck_http_requests_total{route="POST /api/v1/check",tenant="acme",code="2xx"} `,
			`invocheck_worker_up{worker="http://worker1:8081"} 1`,
			`invocheck_worker_up{worker="http://worker2:8081"} 1`,
			"invocheck_jobs_queue_depth 0",
			`invocheck_archive_bytes{provider="`,
		} {
			if !strings.Contains(out, s) {
				t.Errorf("no %q in the gateway's metrics:\n%s", s, out)
			}
		}
	})

	t.Run("minio-stale-uploads", func(t *testing.T) { e.minioStaleUploads(t) })
	t.Run("pdf", func(t *testing.T) { e.pdf(t) })
	if os.Getenv("E2E_MAIL_IMAP") != "" {
		t.Run("mail", func(t *testing.T) { e.mail(t) })
	}
	t.Run("limits", func(t *testing.T) { e.limits(t) })
	// The archives made after the backup: recorded again by the reconcile.
	t.Run("backup-restore-reconcile", func(t *testing.T) { e.backupRestore(t) })
	t.Run("export", func(t *testing.T) {
		e.export(t, "acme")
		e.export(t, "beta")
	})
	t.Run("delete", func(t *testing.T) { e.deleteTenants(t) })
}

type workerState struct {
	up     bool
	checks int64
}

var workerRowRe = regexp.MustCompile(`<tr><td>[^<]*?(worker\d)[^<]*</td><td>(<strong>)?[^<]*(?:</strong>)?</td><td>\d+</td><td>(\d+)</td>`)

// workers reads the admin panel's worker page.
func (e *env) workers(t *testing.T) map[string]workerState {
	t.Helper()
	m := map[string]workerState{}
	for _, r := range workerRowRe.FindAllStringSubmatch(string(e.adminGet(t, "/admin/workers")), -1) {
		n, _ := strconv.ParseInt(r[3], 10, 64)
		m[r[1]] = workerState{up: r[2] == "", checks: n}
	}
	return m
}

type jobView struct {
	ID, Status, URL, Verdict, Error string
	Callback                        *struct{ State string }
}

func (e *env) req(t *testing.T, method, tenant, path string, body []byte, ctype string) *http.Response {
	t.Helper()
	u := path
	if !strings.HasPrefix(path, "/"+tenant+"/") {
		u = "/" + tenant + path
	}
	r, err := http.NewRequest(method, e.base+u, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+e.keys[tenant])
	if body != nil {
		if ctype == "" {
			ctype = "application/xml"
		}
		r.Header.Set("Content-Type", ctype)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func (e *env) post(t *testing.T, tenant, path string, body []byte, ctype string, v any) int {
	t.Helper()
	resp := e.req(t, http.MethodPost, tenant, path, body, ctype)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("POST %s: %s: %v: %.300s", path, resp.Status, err, b)
	}
	return resp.StatusCode
}

func (e *env) get(t *testing.T, tenant, path string) []byte {
	t.Helper()
	resp := e.req(t, http.MethodGet, tenant, path, nil, "")
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %s: %.300s", path, resp.Status, b)
	}
	return b
}

func (e *env) getJSON(t *testing.T, tenant, path string, v any) {
	t.Helper()
	if err := json.Unmarshal(e.get(t, tenant, path), v); err != nil {
		t.Fatal(err)
	}
}

// job submits a polling job and waits until it is done.
func (e *env) job(t *testing.T, tenant string, body []byte, query string) jobView {
	t.Helper()
	var acc jobView
	if code := e.post(t, tenant, "/api/v1/jobs"+query, body, "", &acc); code != http.StatusAccepted || acc.URL == "" {
		t.Fatalf("job: %d %+v", code, acc)
	}
	var j jobView
	waitFor(t, "job "+acc.ID+" done", 90*time.Second, func() (bool, string) {
		e.getJSON(t, tenant, acc.URL, &j)
		return j.Status == "done" || j.Status == "failed", j.Status
	})
	if j.Status != "done" {
		t.Fatalf("job %s: %+v", acc.ID, j)
	}
	return j
}

var (
	csrfRe  = regexp.MustCompile(`name="csrf" value="([^"]+)"`)
	inputRe = regexp.MustCompile(`<input[^>]*name="([a-z_]+)"[^>]*>`)
	valueRe = regexp.MustCompile(`value="([^"]*)"`)
)

func (e *env) adminLogin(t *testing.T) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	e.admin = &http.Client{Jar: jar}
	page := e.adminGet(t, "/admin/login")
	m := csrfRe.FindSubmatch(page)
	if m == nil {
		t.Fatalf("login page without a CSRF token: %.300s", page)
	}
	resp, err := e.admin.PostForm(e.base+"/admin/login", url.Values{
		"csrf": {string(m[1])}, "email": {adminEmail}, "password": {adminPassword}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || bytes.Contains(b, []byte(`name="password"`)) {
		t.Fatalf("admin login: %s %.300s", resp.Status, b)
	}
}

func (e *env) adminGet(t *testing.T, path string) []byte {
	t.Helper()
	resp, err := e.admin.Get(e.base + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %s %.300s", path, resp.Status, b)
	}
	return b
}

// adminPost posts the form with the session's CSRF token from page.
func (e *env) adminPost(t *testing.T, path string, page []byte, v url.Values) []byte {
	t.Helper()
	m := csrfRe.FindSubmatch(page)
	if m == nil {
		t.Fatalf("page without a CSRF token: %.300s", page)
	}
	v.Set("csrf", string(m[1]))
	resp, err := e.admin.PostForm(e.base+path, v)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("POST %s: %s %.500s", path, resp.Status, b)
	}
	return b
}

// saveTenant sets retention and provider in the admin panel and keeps
// the other fields of the form as they are.
func (e *env) saveTenant(t *testing.T, slug, days, provider string) {
	t.Helper()
	page := e.adminGet(t, "/admin/tenants/"+slug)
	v := url.Values{}
	for _, m := range inputRe.FindAllSubmatch(page, -1) {
		name, tag := string(m[1]), m[0]
		switch {
		case name == "csrf" || name == "email":
		case bytes.Contains(tag, []byte(`type="checkbox"`)):
			if bytes.Contains(tag, []byte(" checked")) {
				v.Set(name, "on")
			}
		default:
			if vm := valueRe.FindSubmatch(tag); vm != nil {
				v.Set(name, string(vm[1]))
			}
		}
	}
	v.Set("retention_days", days)
	v.Set("blob_provider", provider)
	e.adminPost(t, "/admin/tenants/"+slug, page, v)
	page = e.adminGet(t, "/admin/tenants/"+slug)
	if !regexp.MustCompile(`name="retention_days"[^>]*value="`+days+`"`).Match(page) ||
		!regexp.MustCompile(`value="`+provider+`"[^>]*selected`).Match(page) {
		t.Fatalf("tenant %s not saved with retention %s and provider %s", slug, days, provider)
	}
}

var usageRowRe = regexp.MustCompile(`(?s)<tr>\s*<td><a href="[^"]*/tenants/([a-z0-9-]+)">.*?</tr>`)
var tdRe = regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
var titleRe = regexp.MustCompile(`<td title="(\d+)">`)

type usage struct{ archives, objects, bytes int64 }

// usageOf reads the admin panel's usage page.
func (e *env) usageOf(t *testing.T, slug string) usage {
	t.Helper()
	page := e.adminGet(t, "/admin/usage")
	for _, m := range usageRowRe.FindAllSubmatch(page, -1) {
		if string(m[1]) != slug {
			continue
		}
		tds := tdRe.FindAllSubmatch(m[0], -1)
		var u usage
		if len(tds) >= 5 {
			u.archives, _ = strconv.ParseInt(strings.TrimSpace(string(tds[3][1])), 10, 64)
			u.objects, _ = strconv.ParseInt(strings.TrimSpace(string(tds[4][1])), 10, 64)
		}
		if b := titleRe.FindSubmatch(m[0]); b != nil {
			u.bytes, _ = strconv.ParseInt(string(b[1]), 10, 64)
		}
		return u
	}
	return usage{}
}

func (e *env) retention(t *testing.T) {
	// acme: two sync checks and a job, each archived with three files;
	// beta: the callback job.
	want := map[string]int64{"acme": 3, "beta": 1}
	for slug, n := range want {
		waitFor(t, "usage of "+slug, time.Minute, func() (bool, string) {
			u := e.usageOf(t, slug)
			return u.archives >= n && u.bytes > 0, fmt.Sprintf("%+v", u)
		})
	}
	// MinIO holds acme's archives with the bytes the panel shows.
	acme := e.usageOf(t, "acme")
	s3, err := blob.NewS3(blob.S3Options{Endpoint: os.Getenv("E2E_S3_ENDPOINT"), Bucket: "invocheck", PathStyle: true,
		AccessKey: os.Getenv("E2E_S3_ACCESS_KEY"), SecretKey: os.Getenv("E2E_S3_SECRET_KEY")})
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Close()
	var n, size int64
	for o, err := range s3.List(context.Background(), "acme/") {
		if err != nil {
			t.Fatal(err)
		}
		n++
		size += o.Size
	}
	if n != acme.objects || size != acme.bytes {
		t.Errorf("MinIO holds %d objects, %d bytes under acme/; the panel shows %+v", n, size, acme)
	}
	// Sealed or plain as configured, by the first bytes of each object.
	for o, err := range s3.List(context.Background(), "acme/") {
		if err != nil {
			t.Fatal(err)
		}
		rc, _, err := s3.Get(context.Background(), o.Key)
		if err != nil {
			t.Fatal(err)
		}
		head := make([]byte, seal.MagicLen)
		io.ReadFull(rc, head)
		rc.Close()
		if seal.IsSealed(head) != encrypted() {
			t.Errorf("MinIO object %s: sealed %t, encryption at rest %t", o.Key, seal.IsSealed(head), encrypted())
		}
	}
	// The SFTP server holds beta's.
	beta := e.usageOf(t, "beta")
	out := e.dc(t, "", "exec", "-T", "sftp", "find", "/home/invocheck/upload/beta", "-type", "f", "-printf", "%s\n")
	n, size = 0, 0
	for _, l := range strings.Fields(out) {
		s, _ := strconv.ParseInt(l, 10, 64)
		n++
		size += s
	}
	if n != beta.objects || size != beta.bytes {
		t.Errorf("SFTP holds %d files, %d bytes under beta/; the panel shows %+v", n, size, beta)
	}
	heads := e.dc(t, "", "exec", "-T", "sftp", "sh", "-c", `for f in $(find /home/invocheck/upload/beta -type f); do head -c 4 "$f" | od -An -tx1; done`)
	const sealedHead = "00 49 43 53" // "\0ICS", the magic of a sealed object
	for _, l := range strings.Split(strings.TrimSpace(heads), "\n") {
		if got := strings.Join(strings.Fields(l), " ") == sealedHead; got != encrypted() {
			t.Errorf("SFTP file starting %q: sealed %t, encryption at rest %t", l, got, encrypted())
		}
	}
}

// statsRow reads the statistics CSV of one tenant over all time.
func (e *env) statsRow(t *testing.T, slug string) map[string]string {
	t.Helper()
	day := time.Now().UTC().Format(time.DateOnly)
	// Not adminGet: while the measurement server starts, the page fails
	// and the caller asks again.
	resp, err := e.admin.Get(e.base + "/admin/stats?format=csv&period=all&by=tenant&from=" + day + "&to=" + day)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/csv") {
		return map[string]string{"error": resp.Status}
	}
	recs, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if err != nil || len(recs) == 0 {
		t.Fatalf("statistics CSV: %v %.300s", err, b)
	}
	for _, r := range recs[1:] {
		row := map[string]string{}
		for i, h := range recs[0] {
			if i < len(r) {
				row[h] = r[i]
			}
		}
		if row["tenant"] == slug || strings.Contains(row["tenant"], slug) {
			return row
		}
	}
	return nil
}

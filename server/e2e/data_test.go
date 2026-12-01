//go:build e2e

package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/seal"
)

// pdf checks a ZUGFeRD (Factur-X) PDF: the invoice XML embedded in it is
// checked, and the input is served back as the PDF.
func (e *env) pdf(t *testing.T) {
	xml, err := os.ReadFile(filepath.Join("..", "..", "tests", "cius", "zugferd-2.5.2-en16931", "SCHEMA", "valid-en16931-cii.xml"))
	if err != nil {
		t.Fatal(err)
	}
	pdf := pdfgen.Build(pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: "factur-x.xml", Data: xml, AFRelationship: "Alternative"}},
		Level:       "EN 16931", FileName: "factur-x.xml",
	})
	resp := e.req(t, http.MethodPost, "acme", "/api/v1/check?lang=en", pdf, "application/pdf")
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var rep struct {
		ID, Verdict, Format string
		Container           *struct{ Kind, File string }
	}
	if err := json.Unmarshal(b, &rep); err != nil || resp.StatusCode != 200 {
		t.Fatalf("PDF check: %s %v %.300s", resp.Status, err, b)
	}
	if rep.Verdict != "valid" || rep.Format != "cii" || rep.Container == nil || rep.Container.Kind != "pdf" || rep.Container.File != "factur-x.xml" {
		t.Fatalf("PDF check: %.500s", b)
	}
	id := resp.Header.Get("X-Invocheck-Id")
	resp = e.req(t, http.MethodGet, "acme", "/api/v1/jobs/"+id+"/invoice.xml", nil, "")
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.Equal(got, pdf) || resp.Header.Get("Content-Type") != "application/pdf" {
		t.Errorf("the input of the PDF check: %s %s, %d bytes", resp.Status, resp.Header.Get("Content-Type"), len(got))
	}
	// As a job, too.
	var acc jobView
	if code := e.post(t, "acme", "/api/v1/jobs", pdf, "application/pdf", &acc); code != http.StatusAccepted {
		t.Fatalf("PDF job: %d %+v", code, acc)
	}
	waitFor(t, "PDF job done", 90*time.Second, func() (bool, string) {
		var j jobView
		e.getJSON(t, "acme", acc.URL, &j)
		return j.Status == "done" && j.Verdict == "valid", fmt.Sprintf("%+v", j)
	})
}

// metric returns the value of a sample of the gateway's metrics, -1 if
// there is none.
func metric(t *testing.T, sample string) float64 {
	t.Helper()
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
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, sample+" "); ok {
			f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
			return f
		}
	}
	return -1
}

// limits sets limits of tenant stats with the CLI: requests beyond its
// rate are 429 with Retry-After, an upload beyond its size 413, and the
// gateway's metrics count both.
func (e *env) limits(t *testing.T) {
	rate0 := metric(t, `invocheck_tenant_limit_refusals_total{limit="rate"}`)
	upload0 := metric(t, `invocheck_tenant_limit_refusals_total{limit="upload"}`)
	if rate0 < 0 || upload0 < 0 {
		t.Fatalf("no refusal counters in the metrics: rate %v, upload %v", rate0, upload0)
	}
	inv := scenario(t, "reverse-charge/valid-cii.xml")
	e.cli(t, "", "tenant", "set-limits", "-per-minute", "2", "-max-upload", strconv.Itoa(len(inv)-1), "stats")
	// The gateway reads the limits again after limits.CacheFor (5s).
	time.Sleep(6 * time.Second)
	resp := e.req(t, http.MethodPost, "stats", "/api/v1/check", inv, "")
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("an upload beyond the tenant's limit: %s", resp.Status)
	}
	var codes []int
	retry := ""
	for i := 0; i < 3; i++ {
		resp := e.req(t, http.MethodGet, "stats", "/api/v1/jobs", nil, "")
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		codes = append(codes, resp.StatusCode)
		if resp.StatusCode == http.StatusTooManyRequests {
			retry = resp.Header.Get("Retry-After")
			if !bytes.Contains(b, []byte(`"tenant_rate_limited"`)) {
				t.Errorf("429 body: %.300s", b)
			}
		}
	}
	// The upload above took one of the two a minute.
	if codes[0] != 200 || codes[1] != 429 || codes[2] != 429 {
		t.Errorf("requests at 2 a minute: %v", codes)
	}
	if n, err := strconv.Atoi(retry); err != nil || n < 1 || n > 60 {
		t.Errorf("Retry-After %q", retry)
	}
	if r := metric(t, `invocheck_tenant_limit_refusals_total{limit="rate"}`); r != rate0+2 {
		t.Errorf("rate refusals counted: %v, before %v", r, rate0)
	}
	if u := metric(t, `invocheck_tenant_limit_refusals_total{limit="upload"}`); u != upload0+1 {
		t.Errorf("upload refusals counted: %v, before %v", u, upload0)
	}
	// Other tenants are not limited.
	if b := e.get(t, "acme", "/api/v1/jobs"); len(b) == 0 {
		t.Error("acme's job list is empty")
	}
	e.cli(t, "", "tenant", "set-limits", "stats")
}

// s3 opens MinIO as published on the host.
func s3(t *testing.T) *blob.S3 {
	t.Helper()
	s, err := blob.NewS3(blob.S3Options{Endpoint: os.Getenv("E2E_S3_ENDPOINT"), Bucket: "invocheck", PathStyle: true,
		AccessKey: os.Getenv("E2E_S3_ACCESS_KEY"), SecretKey: os.Getenv("E2E_S3_SECRET_KEY")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// s3Objects counts the objects and bytes below prefix in MinIO.
func s3Objects(t *testing.T, prefix string) (n, size int64) {
	t.Helper()
	for o, err := range s3(t).List(context.Background(), prefix) {
		if err != nil {
			t.Fatal(err)
		}
		n++
		size += o.Size
	}
	return n, size
}

// sftpFiles counts the files and bytes below dir on the SFTP server.
func (e *env) sftpFiles(t *testing.T, dir string) (n, size int64) {
	t.Helper()
	out := e.dc(t, "", "exec", "-T", "sftp", "sh", "-c", `find "$1" -type f -printf '%s\n' 2>/dev/null || true`, "-", "/home/invocheck/upload/"+dir)
	for _, l := range strings.Fields(out) {
		s, _ := strconv.ParseInt(l, 10, 64)
		n++
		size += s
	}
	return n, size
}

var restoredRe = regexp.MustCompile(`(\d+) archives without a record recorded`)

// backupRestore backs up the three kinds of databases while the stack
// runs, archives two more checks of acme, restores main.db with the
// gateway stopped and records the two archives the backup does not know
// with retention reconcile.
func (e *env) backupRestore(t *testing.T) {
	out := e.cli(t, "", "db", "backup", "/var/lib/invocheck/e2e-main.db")
	if !strings.Contains(out, "database written to /var/lib/invocheck/e2e-main.db") {
		t.Fatalf("db backup: %q", out)
	}
	if out := e.dc(t, "", "exec", "-T", "measurement", "/invocheck-server", "db", "backup", "-db", "measure", "/var/lib/invocheck/e2e-measure.db"); !strings.Contains(out, "measure.db written") {
		t.Errorf("backup of measure.db: %q", out)
	}
	if out := e.dc(t, "", "exec", "-T", "worker1", "/invocheck-server", "db", "backup", "-db", "outbox", "/var/lib/invocheck/e2e-outbox.db"); !strings.Contains(out, "outbox.db written") {
		t.Errorf("backup of outbox.db: %q", out)
	}
	// A backup of measure.db or outbox.db made no main.db there.
	for _, svc := range []string{"measurement", "worker1"} {
		if err := e.dcErr("", "cp", svc+":/var/lib/invocheck/main.db", t.TempDir()); err == nil {
			t.Errorf("%s has a main.db after the backup of its own database", svc)
		}
	}

	before := e.usageOf(t, "acme")
	for _, f := range []string{"intra-community/valid-cii.xml", "intra-community/valid-ubl.xml"} {
		var rep struct{ Verdict string }
		if code := e.post(t, "acme", "/api/v1/check", scenario(t, f), "", &rep); code != 200 || rep.Verdict != "valid" {
			t.Fatalf("%s: %d %+v", f, code, rep)
		}
	}
	waitFor(t, "two more archives of acme", time.Minute, func() (bool, string) {
		u := e.usageOf(t, "acme")
		return u.archives == before.archives+2, fmt.Sprintf("%+v, before %+v", u, before)
	})
	after := e.usageOf(t, "acme")

	e.dc(t, "", "stop", "server")
	out = e.dc(t, "", "run", "--rm", "--no-deps", "-T", "server", "db", "restore", "-yes", "/var/lib/invocheck/e2e-main.db")
	if !strings.Contains(out, "database restored from") || !strings.Contains(out, "run retention reconcile") {
		t.Fatalf("db restore: %q", out)
	}
	// The server is stopped: no archive is in the making, so no grace.
	out = e.dc(t, "", "run", "--rm", "--no-deps", "-T", "server", "retention", "reconcile", "-grace", "0s")
	if m := restoredRe.FindStringSubmatch(out); m == nil || m[1] != "2" {
		t.Errorf("retention reconcile after the restore: %q", out)
	}
	e.dc(t, "", "start", "server")
	waitFor(t, "gateway healthy after the restore", 2*time.Minute, func() (bool, string) {
		r, err := http.Get(e.base + "/healthz")
		if err != nil {
			return false, err.Error()
		}
		r.Body.Close()
		return r.StatusCode == 200, r.Status
	})
	// The restore ended the sessions.
	e.adminLogin(t)
	if u := e.usageOf(t, "acme"); u != after {
		t.Errorf("usage of acme after restore and reconcile: %+v, before the restore %+v", u, after)
	}
	if n, size := s3Objects(t, "acme/"); n != after.objects || size != after.bytes {
		t.Errorf("MinIO holds %d objects, %d bytes under acme/; the panel shows %+v", n, size, after)
	}
	// A second run finds nothing more.
	if out := e.cli(t, "", "retention", "reconcile"); !strings.Contains(out, "0 archives without a record recorded") {
		t.Errorf("second reconcile: %q", out)
	}
	// The keys of the backup work.
	var rep struct{ Verdict string }
	if code := e.post(t, "beta", "/api/v1/check", scenario(t, "credit-note/valid-ubl.xml"), "", &rep); code != 200 || rep.Verdict != "valid" {
		t.Errorf("check after the restore: %d %+v", code, rep)
	}
}

// export writes the tenant's ZIP file with the CLI and compares its
// archive with the storage provider's objects.
func (e *env) export(t *testing.T, slug string) {
	file := "/var/lib/invocheck/e2e-export-" + slug + ".zip"
	if out := e.cli(t, "", "tenant", "export", slug, file); !strings.Contains(out, "data of tenant "+slug+" written") {
		t.Fatalf("tenant export: %q", out)
	}
	// The image has no shell or cat: docker cp.
	local := filepath.Join(t.TempDir(), slug+".zip")
	e.dc(t, "", "cp", "server:"+file, local)
	b, err := os.ReadFile(local)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("export of %s: %v (%d bytes)", slug, err, len(b))
	}
	var archived, size int64
	names := map[string]bool{}
	for _, f := range z.File {
		names[f.Name] = true
		if strings.HasPrefix(f.Name, "archive/") {
			archived++
			// The export holds the plaintext, the panel counts what is
			// stored: sealed, if the archive is encrypted at rest.
			if encrypted() {
				size += seal.SealedSize(int64(f.UncompressedSize64))
			} else {
				size += int64(f.UncompressedSize64)
			}
		}
	}
	for _, n := range []string{"README.txt", "tenant.json", "users.json", "api_keys.json", "jobs.json", "archives.json"} {
		if !names[n] {
			t.Errorf("export of %s without %s", slug, n)
		}
	}
	u := e.usageOf(t, slug)
	if archived != u.objects || size != u.bytes || archived == 0 {
		t.Errorf("export of %s holds %d archive files, %d bytes; the panel shows %+v", slug, archived, size, u)
	}
	r, err := z.Open("tenant.json")
	if err != nil {
		t.Fatal(err)
	}
	var tj struct{ Slug, BlobProvider string }
	json.NewDecoder(r).Decode(&tj)
	r.Close()
	if tj.Slug != slug {
		t.Errorf("tenant.json of %s: %+v", slug, tj)
	}
	if bytes.Contains(b, []byte(e.keys[slug])) {
		t.Errorf("the export of %s holds its API key", slug)
	}
}

// deleteTenants deletes acme (archive in MinIO) and beta (on the SFTP
// server) with the CLI: their objects are gone, their keys do not work.
func (e *env) deleteTenants(t *testing.T) {
	if n, _ := s3Objects(t, "acme/"); n == 0 {
		t.Fatal("no objects of acme in MinIO before the deletion")
	}
	if n, _ := e.sftpFiles(t, "beta"); n == 0 {
		t.Fatal("no files of beta on the SFTP server before the deletion")
	}
	for _, slug := range []string{"acme", "beta"} {
		if out := e.cli(t, "", "tenant", "delete", "-confirm", slug, slug); !strings.Contains(out, "tenant "+slug+" and all its data deleted") {
			t.Fatalf("tenant delete %s: %q", slug, out)
		}
	}
	if n, _ := s3Objects(t, "acme/"); n != 0 {
		t.Errorf("%d objects of acme left in MinIO", n)
	}
	if n, _ := e.sftpFiles(t, "beta"); n != 0 {
		t.Errorf("%d files of beta left on the SFTP server", n)
	}
	for _, slug := range []string{"acme", "beta"} {
		resp := e.req(t, http.MethodGet, slug, "/api/v1/jobs", nil, "")
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusNotFound {
			t.Errorf("the key of deleted tenant %s: %s", slug, resp.Status)
		}
	}
	if out := e.cli(t, "", "tenant", "list"); strings.Contains(out, "acme") || strings.Contains(out, "beta") {
		t.Errorf("tenant list after the deletion:\n%s", out)
	}
	// The other tenant's data stays.
	if out := e.cli(t, "", "retention", "reconcile"); !strings.Contains(out, "0 archives without a record recorded") {
		t.Errorf("reconcile after the deletion: %q", out)
	}
}

// dcErr runs a compose command that may fail.
func (e *env) dcErr(stdin string, args ...string) error {
	a := append(append([]string{}, e.compose[1:]...), args...)
	c := exec.Command(e.compose[0], a...)
	c.Stdin = strings.NewReader(stdin)
	return c.Run()
}

// minioStaleUploads checks that MinIO runs with the expiry of incomplete
// multipart uploads of deploy/docker-compose.yml.
func (e *env) minioStaleUploads(t *testing.T) {
	script := `export PATH=/opt/bitnami/minio-client/bin:$PATH MC_CONFIG_DIR=/tmp/mc
command -v mc >/dev/null || { echo no-mc; exit 0; }
mc alias set l http://127.0.0.1:9000 "$(cat /run/secrets/s3_access_key)" "$(cat /run/secrets/s3_secret_key)" >/dev/null && mc admin config get l api`
	out := e.dc(t, "", "exec", "-T", "minio", "sh", "-c", script)
	if strings.TrimSpace(out) == "no-mc" {
		t.Skip("the MinIO image has no mc")
	}
	for _, want := range []string{"stale_uploads_expiry=24h", "stale_uploads_cleanup_interval=6h"} {
		if !strings.Contains(out, want) {
			t.Errorf("MinIO's api configuration without %s: %q", want, out)
		}
	}
}

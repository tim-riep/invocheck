package app

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/blob/sftptest"
)

// Retention end to end with the sftp provider: archive, download through
// the panel, recount, expiry deletes on the server.
func TestRetentionSFTP(t *testing.T) {
	srv := sftptest.New(t)
	root := filepath.Join(srv.Dir, "upload")
	store, err := blob.NewSFTP(blob.SFTPOptions{Addr: srv.Addr, User: srv.User, Key: srv.ClientKey,
		HostKey: srv.HostKey, Root: filepath.ToSlash(root), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	f, rm := newRetentionServerWith(t, store)
	ctx := context.Background()

	admin := f.english(t)
	admin.adminLogin()
	// The form names each provider with its type.
	_, body := admin.get("/admin/tenants/acme")
	if !strings.Contains(body, `>second (sftp)</option>`) || !strings.Contains(body, `>default (fs)</option>`) {
		t.Fatalf("providers offered:\n%.3000s", body)
	}
	resp, body := admin.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"},
		"retention_days": {"7"}, "blob_provider": {"second"}})
	wantStatus(t, "save tenant", resp, body, 200)

	m := f.english(t)
	m.login("acme", "member@acme.test")
	jobID := uploadInvoice(t, m, "acme")
	if _, err := rm.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	var files []string
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if len(files) < 2 {
		t.Fatalf("files on the sftp server: %v", files)
	}
	for _, p := range files {
		if !strings.HasPrefix(p, "acme/") || !strings.Contains(p, "/"+jobID+"/") {
			t.Errorf("file %s", p)
		}
	}

	_, body = m.get("/acme/panel/retention")
	match := archiveLink.FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("no download link:\n%.3000s", body)
	}
	resp, body = m.get(match[1])
	wantStatus(t, "download", resp, body, 200)
	if !strings.Contains(body, "Invoice") {
		t.Fatalf("download: %.200s", body)
	}
	// beta does not reach it.
	b := f.english(t)
	b.login("beta", "owner@beta.test")
	resp, body = b.get("/beta/panel/retention/" + match[2] + "/invoice.xml")
	wantStatus(t, "beta", resp, body, 404)

	us, _ := f.db.Usages(ctx)
	resp, body = admin.post("/admin/usage/recount", nil)
	wantStatus(t, "recount", resp, body, 200)
	after, _ := f.db.Usages(ctx)
	if len(after) == 0 || after[0].Objects != int64(len(files)) || after[0].Bytes != us[0].Bytes {
		t.Fatalf("recount: %+v, before %+v", after, us)
	}

	// Past the retention, the sweep deletes the files and their
	// directories on the server.
	f.clock.Advance(8 * 24 * time.Hour)
	if _, err := rm.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("left on the server: %v %v", entries, err)
	}
	after, _ = f.db.Usages(ctx)
	for _, u := range after {
		if u.Objects != 0 || u.Bytes != 0 {
			t.Fatalf("usage after expiry: %+v", after)
		}
	}
}

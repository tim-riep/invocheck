package buffer_test

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/seal"
)

// remote hides that the store is an fs provider, so the buffer takes the
// path of a provider without a directory (s3, sftp).
type remote struct{ blob.Store }

func TestBufferProviders(t *testing.T) {
	ctx := context.Background()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, err := db.CreateTenant(ctx, "acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	k := make([]byte, seal.KeyLen)
	rand.Read(k)
	master, err := seal.NewMaster(map[string][]byte{"k1": k}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		remote bool
		sealed bool
	}{{"fs", false, false}, {"remote", true, false}, {"sealed", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			f, err := blob.NewFS(dir)
			if err != nil {
				t.Fatal(err)
			}
			var s blob.Store = f
			if tc.remote {
				s = remote{f}
			}
			var keys *seal.Keys
			if tc.sealed {
				keys = seal.NewKeys(db, master)
			}
			b := buffer.New(s, keys)
			defer b.Close()
			if (b.Dir() != "") == tc.remote {
				t.Errorf("Dir = %q", b.Dir())
			}
			if err := b.Write(ctx, tn.ID, "acme", "job1", map[string][]byte{"invoice.xml": []byte("<x/>"), "report.json": []byte("{}")}); err != nil {
				t.Fatal(err)
			}
			if err := b.Write(ctx, tn.ID, "acme", "job2", map[string][]byte{"invoice.xml": []byte("<y/>")}); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(dir, "acme", "job1", "invoice.xml"))
			if err != nil {
				t.Fatal(err)
			}
			if seal.IsSealed(raw) != tc.sealed {
				t.Errorf("sealed on disk: %v, want %v", seal.IsSealed(raw), tc.sealed)
			}
			got, err := b.ReadFile(ctx, tn.ID, "acme", "job1", "invoice.xml")
			if err != nil || string(got) != "<x/>" {
				t.Errorf("ReadFile: %q, %v", got, err)
			}
			rc, size, err := b.Open(ctx, tn.ID, "acme", "job1", "report.json")
			if err != nil {
				t.Fatal(err)
			}
			got, _ = io.ReadAll(rc)
			rc.Close()
			if string(got) != "{}" || size != 2 {
				t.Errorf("Open: %q, size %d", got, size)
			}
			_, _, err = b.Open(ctx, tn.ID, "acme", "job2", "report.json")
			if !errors.Is(err, buffer.ErrNotFound) || !errors.Is(err, fs.ErrNotExist) || !errors.Is(err, blob.ErrNotFound) {
				t.Errorf("Open of a missing file: %v", err)
			}
			// Something that is not a job's file is not walked.
			os.WriteFile(filepath.Join(dir, "stray"), []byte("x"), 0o600)
			var walked []string
			if err := b.Jobs(ctx, func(j buffer.Job) error {
				if j.Modified.IsZero() {
					t.Errorf("%s: no time", j.ID)
				}
				walked = append(walked, j.Slug+"/"+j.ID)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if len(walked) != 2 || walked[0] != "acme/job1" || walked[1] != "acme/job2" {
				t.Errorf("Jobs: %v", walked)
			}
			if err := b.Remove(ctx, "acme", "job1"); err != nil {
				t.Fatal(err)
			}
			if err := b.Remove(ctx, "acme", "job1"); err != nil {
				t.Errorf("Remove of nothing: %v", err)
			}
			if _, err := b.ReadFile(ctx, tn.ID, "acme", "job1", "invoice.xml"); !errors.Is(err, buffer.ErrNotFound) {
				t.Errorf("after Remove: %v", err)
			}
			if _, err := b.ReadFile(ctx, tn.ID, "acme", "job2", "invoice.xml"); err != nil {
				t.Errorf("the other job after Remove: %v", err)
			}
			if err := b.RemoveTenant(ctx, "acme"); err != nil {
				t.Fatal(err)
			}
			if _, err := b.ReadFile(ctx, tn.ID, "acme", "job2", "invoice.xml"); !errors.Is(err, buffer.ErrNotFound) {
				t.Errorf("after RemoveTenant: %v", err)
			}
			if err := b.Remove(ctx, "..", "x"); err == nil {
				t.Error("Remove outside the buffer: no error")
			}
		})
	}
}

// A buffer written in the clear stays readable once the files are sealed
// (encryption turned on with jobs in the buffer).
func TestBufferPlainBeforeSealed(t *testing.T) {
	ctx := context.Background()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, _ := db.CreateTenant(ctx, "acme", "acme")
	f, err := blob.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := buffer.New(f, nil).Write(ctx, tn.ID, "acme", "job1", map[string][]byte{"invoice.xml": []byte("<x/>")}); err != nil {
		t.Fatal(err)
	}
	k := make([]byte, seal.KeyLen)
	rand.Read(k)
	master, _ := seal.NewMaster(map[string][]byte{"k1": k}, "k1")
	got, err := buffer.New(f, seal.NewKeys(db, master)).ReadFile(ctx, tn.ID, "acme", "job1", "invoice.xml")
	if err != nil || string(got) != "<x/>" {
		t.Errorf("ReadFile: %q, %v", got, err)
	}
}

// A client's input that starts like a sealed object ("\x00ICS") is read
// back as it was from a buffer in the clear: it read as sealed and
// failed, so its job could neither run nor be archived and was kept in
// the buffer for good (review AY3).
func TestPlainBufferKeepsSealLookingInput(t *testing.T) {
	ctx := context.Background()
	f, err := blob.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := buffer.New(f, nil)
	defer b.Close()
	for i, in := range []string{"\x00ICS\x02garbage of a client", "\x00ICS", "\x00ICP", "\x00ICPx", "\x00IC", "<x/>"} {
		id := "job" + string(rune('a'+i))
		if err := b.Write(ctx, 1, "acme", id, map[string][]byte{"invoice.xml": []byte(in)}); err != nil {
			t.Fatal(err)
		}
		rc, n, err := b.Open(ctx, 1, "acme", id, "invoice.xml")
		if err != nil {
			t.Fatalf("%q: open: %v", in, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || string(got) != in || n != int64(len(in)) {
			t.Errorf("%q: read %q (%d bytes), %v", in, got, n, err)
		}
	}
}

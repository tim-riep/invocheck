package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

func TestKeysCommands(t *testing.T) {
	dir := t.TempDir()
	mustOK := func(args ...string) string {
		t.Helper()
		code, out, errs := cli(t, dir, "", args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs)
		}
		return out
	}
	k1 := strings.TrimSpace(mustOK("keys", "generate"))
	if _, err := seal.ParseKey(k1); err != nil {
		t.Fatalf("generated %q: %v", k1, err)
	}
	k2 := strings.TrimSpace(mustOK("keys", "generate"))
	mustOK("tenant", "create", "acme")
	if out := mustOK("keys", "status"); !strings.Contains(out, "encryption: off") || !strings.Contains(out, "acme") {
		t.Fatalf("status off: %s", out)
	}
	if code, _, errs := cli(t, dir, "", "keys", "rotate"); code == 0 || !strings.Contains(errs, "encryption is off") {
		t.Fatalf("rotate without keys: %d %s", code, errs)
	}
	if code, _, errs := cli(t, dir, "", "retention", "encrypt"); code == 0 || !strings.Contains(errs, "encryption is off") {
		t.Fatalf("encrypt without keys: %d %s", code, errs)
	}

	conf := func(active string) {
		key2 := filepath.Join(dir, "k2")
		os.WriteFile(key2, []byte(k2+"\n"), 0o600)
		os.WriteFile(filepath.Join(dir, "server.yaml"), []byte("data_dir: "+filepath.Join(dir, "data")+`
blob:
  encryption:
    active: `+active+`
    master_keys:
      k1: {key: "`+k1+`"}
      k2: {key_file: "`+key2+`"}
`), 0o600)
	}
	conf("k1")
	// A data key of acme under k1, as the archiving makes it.
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(dir, "data", "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := seal.ParseKey(k1)
	b2, _ := seal.ParseKey(k2)
	m1, _ := seal.NewMaster(map[string][]byte{"k1": b1, "k2": b2}, "k1")
	acme, _ := db.TenantBySlug(ctx, "acme")
	id, dek, err := seal.NewKeys(db, m1).Current(ctx, acme.ID)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if out := mustOK("keys", "status"); !strings.Contains(out, "active master key k1") || !strings.Contains(out, "master key k1 wraps 1 data keys") {
		t.Fatalf("status: %s", out)
	}
	if out := mustOK("retention", "encrypt"); !strings.Contains(out, "0 archives encrypted") {
		t.Fatalf("encrypt: %s", out)
	}
	conf("k2")
	if out := mustOK("keys", "rotate"); !strings.Contains(out, "1 data keys rewrapped with master key k2") {
		t.Fatalf("rotate: %s", out)
	}
	if out := mustOK("keys", "rotate", "-data-keys"); !strings.Contains(out, "0 data keys rewrapped") || !strings.Contains(out, "1 new data keys") {
		t.Fatalf("rotate -data-keys: %s", out)
	}
	if out := mustOK("keys", "status"); !strings.Contains(out, "master key k2 wraps 2 data keys") || !strings.Contains(out, "master key k1 wraps 0") {
		t.Fatalf("status after rotation: %s", out)
	}
	// The old data key unwraps with k2 alone.
	db, _ = store.Open(ctx, filepath.Join(dir, "data", "main.db"))
	defer db.Close()
	m2, _ := seal.NewMaster(map[string][]byte{"k2": b2}, "k2")
	got, err := seal.NewKeys(db, m2).Key(ctx, acme.ID, id)
	if err != nil || string(got) != string(dek) {
		t.Fatalf("after rotation: %v", err)
	}
	if out := mustOK("audit", "list", "-tenant", "-"); !strings.Contains(out, "keys.rotate") {
		t.Fatalf("audit: %s", out)
	}
}

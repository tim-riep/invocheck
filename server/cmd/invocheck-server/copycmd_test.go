package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/measure"
)

// db copy (HA milestone H9) moves a single node's main.db and measure.db
// into PostgreSQL; the tenants and their keys work there. The PostgreSQL
// part runs with INVOCHECK_TEST_PG.
func TestDBCopy(t *testing.T) {
	dir := t.TempDir()
	run := func(want int, args ...string) string {
		t.Helper()
		code, out, errs := cli(t, dir, "", args...)
		if code != want {
			t.Fatalf("%v: exit %d, want %d: %s%s", args, code, want, out, errs)
		}
		return out + errs
	}
	run(0, "tenant", "create", "acme")
	run(0, "apikey", "create", "acme")
	if out := run(1, "db", "copy"); !strings.Contains(out, "database.driver is not postgres") {
		t.Errorf("db copy on SQLite: %s", out)
	}
	run(2, "db", "copy", "-db", "outbox")
	if !storetest.Postgres() {
		t.Skip("the copy needs " + storetest.Env)
	}
	ctx := context.Background()
	ms, err := measure.Open(ctx, filepath.Join(dir, "data", "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	e := measure.Event{TenantID: 1, Mode: measure.ModeSync, At: measure.Minute(time.Now()), Verdict: "valid", Format: "cii"}
	if err := ms.Record(ctx, e); err != nil {
		t.Fatal(err)
	}
	ms.Close()
	mainDSN, err := storetest.DSN(t, "main")
	if err != nil {
		t.Fatal(err)
	}
	measureDSN, err := storetest.DSN(t, "measure")
	if err != nil {
		t.Fatal(err)
	}
	conf := "data_dir: " + filepath.Join(dir, "data") + "\ndatabase: {driver: postgres, dsn: '" + mainDSN + "'}\n" +
		"measurement: {database: {driver: postgres, dsn: '" + measureDSN + "'}}\n"
	if err := os.WriteFile(filepath.Join(dir, "server.yaml"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := run(0, "db", "copy"); !strings.Contains(out, "rows of") || !strings.Contains(out, "tenants ") {
		t.Errorf("db copy: %s", out)
	}
	if out := run(1, "db", "copy"); !strings.Contains(out, "not empty") {
		t.Errorf("a second copy: %s", out)
	}
	if out := run(0, "db", "copy", "-db", "measure"); !strings.Contains(out, "events") {
		t.Errorf("db copy -db measure: %s", out)
	}
	if out := run(0, "tenant", "list"); !strings.Contains(out, "acme") {
		t.Errorf("tenant list on PostgreSQL: %s", out)
	}
	if out := run(0, "apikey", "list", "acme"); !strings.Contains(out, "1") {
		t.Errorf("apikey list on PostgreSQL: %s", out)
	}
	run(0, "tenant", "create", "beta") // the sequences go on
	if out := run(1, "db", "copy", "-from", filepath.Join(dir, "nope.db")); !strings.Contains(out, "the source") {
		t.Errorf("a missing source: %s", out)
	}
}

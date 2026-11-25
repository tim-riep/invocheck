package sqliteuri_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/tim-riep/invocheck/server/internal/sqliteuri"
	_ "modernc.org/sqlite"
)

// A path with the characters of a URI opens the file of that name (AE4).
func TestDSNOpensTheNamedFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	for _, name := range []string{"a?b.db", "c#d.db", "e%41.db", "f g.db", "plain.db"} {
		p := filepath.Join(dir, name)
		db, err := sql.Open("sqlite", sqliteuri.DSN(p, url.Values{"_pragma": {"busy_timeout(1000)"}}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `CREATE TABLE t (x)`); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		db.Close()
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: not created: %v", name, err)
		}
	}
	es, _ := os.ReadDir(dir)
	if len(es) != 5 {
		var names []string
		for _, e := range es {
			names = append(names, e.Name())
		}
		t.Errorf("files %v, want the 5 named", names)
	}
}

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/store"
)

// dbCopy copies a stopped single node's SQLite database into the empty
// PostgreSQL database of the configuration (HA milestone H9): main.db
// into database.dsn, or with -db measure measure.db into
// measurement.database.dsn. The source is migrated to this version
// first, as a start would; the copy is one transaction and is checked by
// the row counts of every table.
func dbCopy(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	c := &cmd{err: stderr}
	fs := c.flags("db copy")
	which := fs.String("db", "main", "the database: main (to database.dsn) or measure (to measurement.database.dsn)")
	from := fs.String("from", "", "the SQLite file (default data_dir/main.db or data_dir/measure.db)")
	if _, err := parse(fs, args, 0, "no arguments"); err != nil {
		return err
	}
	var counts map[string]int64
	switch *which {
	case "main":
		if cfg.Database.Driver != config.DatabasePostgres {
			return fmt.Errorf("db copy: database.driver is not postgres: set it and database.dsn to the empty PostgreSQL database first")
		}
		src, err := openSource(*from, filepath.Join(cfg.DataDir, "main.db"))
		if err != nil {
			return err
		}
		s, err := store.Open(ctx, src)
		if err != nil {
			return err
		}
		defer s.Close()
		d, err := openDB(ctx, cfg)
		if err != nil {
			return err
		}
		defer d.Close()
		if counts, err = s.CopyTo(ctx, d); err != nil {
			return err
		}
	case "measure":
		if cfg.Measurement.Database.Driver != config.DatabasePostgres {
			return fmt.Errorf("db copy: measurement.database.driver is not postgres: set it and measurement.database.dsn to the empty PostgreSQL database first")
		}
		src, err := openSource(*from, filepath.Join(cfg.DataDir, "measure.db"))
		if err != nil {
			return err
		}
		s, err := measure.Open(ctx, src)
		if err != nil {
			return err
		}
		defer s.Close()
		d, err := openMeasure(ctx, cfg)
		if err != nil {
			return err
		}
		defer d.Close()
		if counts, err = s.CopyTo(ctx, d); err != nil {
			return err
		}
	default:
		return usageError("db copy: -db is main or measure")
	}
	tables := make([]string, 0, len(counts))
	var total int64
	for t, n := range counts {
		tables = append(tables, t)
		total += n
	}
	sort.Strings(tables)
	for _, t := range tables {
		fmt.Fprintf(stdout, "%-24s %d\n", t, counts[t])
	}
	fmt.Fprintf(stdout, "%d rows of %d tables copied and counted on both sides\n", total, len(tables))
	return nil
}

// openSource is the SQLite file to copy, which must exist (opening it
// would create an empty one).
func openSource(from, def string) (string, error) {
	if from == "" {
		from = def
	}
	if _, err := os.Stat(from); err != nil {
		return "", fmt.Errorf("db copy: the source: %w", err)
	}
	return from, nil
}

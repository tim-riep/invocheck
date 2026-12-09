package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/tim-riep/invocheck/server/app"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/store"
)

// audit records an action of the command line in the audit log; a
// failure is printed, the action is done by then.
func (c *cmd) audit(ctx context.Context, tenantID int64, action, target, detail string) {
	if err := c.db.AddAudit(ctx, &store.AuditEvent{TenantID: tenantID, Actor: "cli", Action: action, Target: target, Detail: detail}); err != nil {
		fmt.Fprintln(c.err, "invocheck-server: audit log:", err)
	}
}

// dbBackup writes a consistent copy of main.db (or of measure.db or
// outbox.db in the data directory) while the server runs.
func (c *cmd) dbBackup(ctx context.Context, args []string) error {
	fs := c.flags("db backup")
	which := fs.String("db", "main", "the database: main, measure (measurement role) or outbox")
	a, err := parse(fs, args, 1, "FILE")
	if err != nil {
		return err
	}
	switch *which {
	case "main":
		if err := c.db.Backup(ctx, a[0]); err != nil {
			return err
		}
		v, err := store.CheckBackup(ctx, a[0])
		if err != nil {
			return err
		}
		c.audit(ctx, store.Platform, store.AuditBackup, filepath.Base(a[0]), "")
		fmt.Fprintf(c.out, "database written to %s (schema version %d)\n", a[0], v)
		return nil
	case "measure", "outbox":
		if *which == "measure" && c.cfg.Measurement.Database.Driver == config.DatabasePostgres {
			return errors.New("db backup: the measurement database is on PostgreSQL (measurement.database); use pg_dump or point-in-time recovery")
		}
		if err := store.BackupFile(ctx, filepath.Join(c.cfg.DataDir, *which+".db"), a[0]); err != nil {
			return err
		}
		fmt.Fprintf(c.out, "%s.db written to %s\n", *which, a[0])
		return nil
	}
	return usageError("db backup: -db is main, measure or outbox")
}

// dbRestore replaces main.db by a backup. It runs without the database
// open: the server must be stopped. The database it replaces is kept
// beside it as main.db.before-restore-{time}.
func dbRestore(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	c := &cmd{err: stderr}
	fs := c.flags("db restore")
	yes := fs.Bool("yes", false, "replace the database (the server must be stopped)")
	a, err := parse(fs, args, 1, "FILE")
	if err != nil {
		return err
	}
	if cfg.Database.Driver == config.DatabasePostgres {
		return fmt.Errorf("db restore: the main database is on PostgreSQL (database.driver): restore it with pg_restore or point-in-time recovery")
	}
	v, err := store.CheckBackup(ctx, a[0])
	if err != nil {
		return err
	}
	ms, err := store.Migrations()
	if err != nil {
		return err
	}
	if latest := ms[len(ms)-1].Version; v > latest {
		return fmt.Errorf("db restore: %s has schema version %d, this server knows up to %d: restore it with the server version that wrote it", a[0], v, latest)
	}
	if !*yes {
		return usageError("db restore: stop the server, then run it again with -yes to replace " + filepath.Join(cfg.DataDir, "main.db"))
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	dst := filepath.Join(cfg.DataDir, "main.db")
	tmp := dst + ".restore"
	// What an earlier restore that failed left.
	os.Remove(tmp)
	// A copy as the check read it, with the WAL beside the file.
	if err := store.RestoreCopy(ctx, a[0], tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	// The WAL and its index belong to the database they go with: they are
	// moved aside with it, and also without it. A -wal left behind when
	// main.db was moved away by hand is another database's; SQLite
	// replays its pages into whatever file it finds as main.db, so the
	// restored database became that other one, integrity check and all.
	kept, stray := "", false
	aside := dst + ".before-restore-" + time.Now().UTC().Format("20060102T150405Z")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		err := os.Rename(dst+suffix, aside+suffix)
		switch {
		case err == nil && suffix == "":
			kept = aside
		case err == nil:
			stray = stray || kept == ""
		case !errors.Is(err, os.ErrNotExist):
			os.Remove(tmp)
			return err
		}
	}
	if stray {
		fmt.Fprintf(stdout, "main.db-wal or main.db-shm without its database moved aside as %s-wal, -shm: they belong to another database\n", aside)
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	// Open applies the migrations a backup of an older version lacks.
	db, err := store.Open(ctx, dst)
	if err != nil {
		return err
	}
	defer db.Close()
	now, _ := db.SchemaVersion(ctx)
	// The backup's sessions include those ended after it was written (a
	// logout, a new password, a disabled user or tenant): every user logs
	// in again (AE1).
	if n, err := db.DeleteAllSessions(ctx); err != nil {
		return fmt.Errorf("db restore: the sessions of the backup could not be removed; the database is restored, remove them before the server starts: %w", err)
	} else if n > 0 {
		fmt.Fprintf(stdout, "%d sessions of the backup ended; the users log in again\n", n)
	}
	// The tenants created after the backup are gone; their ids stay
	// taken, as those of deleted tenants are.
	if kept != "" {
		known, err := store.KnownTenants(ctx, kept)
		if err == nil {
			var gone []string
			if gone, err = db.ForgetTenants(ctx, known); err == nil && len(gone) > 0 {
				fmt.Fprintf(stdout, "%d tenants of the replaced database are not in the backup (%s); their ids are not given to new tenants;\n"+
					"their files stay in data_dir/buffer/{slug} and below {slug}/ in the storage providers until removed by hand\n",
					len(gone), strings.Join(gone, ", "))
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, "invocheck-server: the tenants of the replaced database could not be read; a new tenant may take the id of one of them:", err)
		}
		// Keys revoked, users disabled or unlinked from single sign-on
		// and tenants disabled after the backup stay so: a key revoked
		// because it leaked does not work again (AF1, AK2).
		r, err := store.ReadRestrictions(ctx, kept)
		if err == nil {
			var keys, users, tenants int
			if keys, users, tenants, err = db.KeepRestrictions(ctx, r); err == nil && keys+users+tenants > 0 {
				fmt.Fprintf(stdout, "kept from the replaced database: %d API keys revoked, %d users disabled or unlinked from single sign-on and %d tenants disabled after the backup\n", keys, users, tenants)
			}
			// Data keys made after the backup: without them the objects
			// sealed with them are lost (AY4).
			if err == nil {
				var n int
				if n, err = db.KeepDataKeys(ctx, r); err == nil && n > 0 {
					fmt.Fprintf(stdout, "kept from the replaced database: %d data keys made after the backup, so the objects sealed with them stay readable\n", n)
				}
			}
			// Share and submission links deleted after the backup (one
			// leaked or given to the wrong person) stay deleted (BY1).
			if err == nil {
				var n int
				if n, err = db.KeepLinks(ctx, r); err == nil && n > 0 {
					fmt.Fprintf(stdout, "kept from the replaced database: %d share or submission links deleted after the backup\n", n)
				}
			}
			// A tenant deleted after the backup is back, disabled, with
			// its users and audit log but without its files: named, as
			// a deletion that erased a tenant's data must be done again.
			var back []string
			if err == nil {
				back, err = db.TenantsBack(ctx, r.DeletedTenants)
			}
			if len(back) > 0 {
				fmt.Fprintf(stdout, "%d tenants deleted after the backup are back, disabled, with their rows but without their files (%s);\n"+
					"enable one to undo its deletion, or delete it again with tenant delete -confirm SLUG SLUG\n", len(back), strings.Join(back, ", "))
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, "invocheck-server: the revoked keys, disabled users and tenants, the data keys and the deleted links of the replaced database could not all be kept; check the API keys, users, tenants, keys status and the share and submission links:", err)
		}
	}
	if err := db.AddAudit(ctx, &store.AuditEvent{Actor: "cli", Action: "db.restore", Target: filepath.Base(a[0]), Detail: fmt.Sprintf("schema version %d -> %d", v, now)}); err != nil {
		fmt.Fprintln(stderr, "invocheck-server: audit log:", err)
	}
	fmt.Fprintf(stdout, "database restored from %s (schema version %d, now %d)\n", a[0], v, now)
	// The archives made after the backup have lost their rows (AH1).
	fmt.Fprintln(stdout, "with retention on: run retention reconcile to record the archives made after the backup")
	if kept != "" {
		fmt.Fprintf(stdout, "the previous database is kept as %s\n", kept)
	}
	return nil
}

// retention opens the storage providers for an export or a deletion.
func (c *cmd) retention() (*retention.Manager, func(), error) {
	if c.cfg == nil {
		return nil, nil, errors.New("no configuration")
	}
	rm, cl, err := app.NewRetention(*c.cfg, c.db, slog.New(slog.NewTextHandler(c.err, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		return nil, nil, err
	}
	return rm, func() { cl.Close() }, nil
}

// tenantExport writes all data of a tenant as a ZIP file.
func (c *cmd) tenantExport(ctx context.Context, args []string) error {
	a, err := parse(c.flags("tenant export"), args, 2, "SLUG FILE")
	if err != nil {
		return err
	}
	t, err := c.tenant(ctx, a[0])
	if err != nil {
		return err
	}
	rm, done, err := c.retention()
	if err != nil {
		return err
	}
	defer done()
	f, err := os.OpenFile(a[1], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := rm.Export(ctx, t, f); err != nil {
		f.Close()
		os.Remove(a[1])
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	c.audit(ctx, t.ID, store.AuditTenantExport, t.Slug, filepath.Base(a[1]))
	fmt.Fprintf(c.out, "data of tenant %s written to %s\n", t.Slug, a[1])
	return nil
}

// tenantDelete removes a tenant and all its data.
func (c *cmd) tenantDelete(ctx context.Context, args []string) error {
	fs := c.flags("tenant delete")
	confirm := fs.String("confirm", "", "the tenant's slug again, to confirm")
	a, err := parse(fs, args, 1, "SLUG")
	if err != nil {
		return err
	}
	if *confirm != a[0] {
		return usageError("tenant delete: this removes the tenant with its users, keys, jobs and archive for good; confirm with -confirm " + a[0])
	}
	t, err := c.tenant(ctx, a[0])
	if err != nil {
		return err
	}
	rm, done, err := c.retention()
	if err != nil {
		return err
	}
	defer done()
	err = rm.DeleteTenant(ctx, t)
	if err != nil && !errors.Is(err, retention.ErrLeftovers) {
		return err
	}
	// Past its rows the tenant is gone, also with files left over.
	c.audit(ctx, store.Platform, store.AuditTenantDelete, t.Slug, "id "+strconv.FormatInt(t.ID, 10))
	if err != nil {
		return err
	}
	fmt.Fprintf(c.out, "tenant %s and all its data deleted\n", t.Slug)
	return nil
}

// retentionReconcile records the archives the providers hold without a
// row (retention.Manager.Reconcile): after a restore, those made since
// the backup (AH1).
func (c *cmd) retentionReconcile(ctx context.Context, args []string) error {
	fs := c.flags("retention reconcile")
	grace := fs.Duration("grace", retention.ReconcileGrace, "how old an archive without a record must be (its newest object); shorter only while the server is stopped")
	if _, err := parse(fs, args, 0, ""); err != nil {
		return err
	}
	if *grace < 0 {
		return usageError("retention reconcile: -grace is negative")
	}
	rm, done, err := c.retention()
	if err != nil {
		return err
	}
	defer done()
	res, err := rm.ReconcileAfter(ctx, *grace)
	if res != (retention.ReconcileResult{}) {
		c.audit(ctx, store.Platform, store.AuditReconcile, "", fmt.Sprintf("adopted %d, duplicates %d, left %d, unknown %d, recent %d, temporary files %d", res.Adopted, res.Duplicates, res.Left, res.Unknown, res.Recent, res.Temps))
	}
	fmt.Fprintf(c.out, "%d archives without a record recorded, %d second copies of archived jobs deleted\n", res.Adopted, res.Duplicates)
	if res.Left > 0 {
		fmt.Fprintf(c.out, "%d archives without a record left: their tenant's retention is off, another tenant had the slug, the archive's own copy is not found, or it looks like the archive itself under a second name of its place (see the log)\n", res.Left)
	}
	if res.Recent > 0 {
		fmt.Fprintf(c.out, "%d archives without a record left for now: their objects are younger than %v and may be in the making; run it again later\n", res.Recent, *grace)
	}
	if res.Unknown > 0 {
		fmt.Fprintf(c.out, "%d objects below the tenants' slugs are no archive's files; left alone\n", res.Unknown)
	}
	if res.Temps > 0 {
		fmt.Fprintf(c.out, "%d temporary files of interrupted archivings removed\n", res.Temps)
	}
	return err
}

// auditList prints the newest entries of the audit log.
func (c *cmd) auditList(ctx context.Context, args []string) error {
	fs := c.flags("audit list")
	slug := fs.String("tenant", "", "this tenant's entries only (- for the platform's)")
	action := fs.String("action", "", "this action only, or those starting with it and a dot")
	n := fs.Int("n", 50, "number of entries")
	if _, err := parse(fs, args, 0, ""); err != nil {
		return err
	}
	f := store.AuditFilter{AllTenants: true, Action: *action, Limit: *n}
	switch *slug {
	case "":
	case "-":
		f.AllTenants = false
	default:
		t, err := c.tenant(ctx, *slug)
		if err != nil {
			return err
		}
		f.AllTenants, f.Tenant = false, t.ID
	}
	es, err := c.db.AuditEvents(ctx, f)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(c.out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "TIME\tTENANT\tACTOR\tACTION\tTARGET\tDETAIL\tIP")
	for _, e := range es {
		tenant := e.TenantSlug
		if tenant == "" {
			tenant = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", e.At.Format(time.RFC3339), tenant, shown(e.Actor), shown(e.Action), shown(e.Target), shown(e.Detail), shown(e.IP))
	}
	return w.Flush()
}

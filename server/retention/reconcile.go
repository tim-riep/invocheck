package retention

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// ReconcileResult is what Reconcile did.
type ReconcileResult struct {
	// Adopted are the archives recorded for objects that had no row.
	Adopted int
	// Duplicates are the copies of a job archived under another key (or
	// in another provider) that were deleted.
	Duplicates int
	// Left are the archives without a row that were not adopted: of a
	// tenant with retention off, whose expiry is not known, or, without
	// the job's row, below a slug another tenant had before; and the
	// second copies of an archived job whose own objects were not found.
	Left int
	// Unknown are the objects below a tenant's slug that are no file of
	// an archive by their key; they are left alone.
	Unknown int
	// Recent are the archives without a row whose newest object is
	// younger than ReconcileGrace: they may be in the making by a
	// running server, which puts the objects first and records the row
	// after them; a later run takes them.
	Recent int
	// Temps are the temporary files older than ReconcileGrace that Puts
	// cut off by a crash or a lost connection left below a tenant's slug
	// (fs and sftp providers), removed: parts of invoices of jobs whose
	// archiving failed, which no archive's date or row names (AO2).
	Temps int
}

// ReconcileGrace is how old the newest object of an archive without a
// row must be before Reconcile records it or deletes it as a second copy.
// Reconcile runs in the CLI, also while the server runs, whose archiving
// takes no lock of the CLI's process: an archive caught between its
// objects and its row would be recorded with the files put so far, and
// the server's own row then refused, or its objects deleted by the
// server's undo after they were recorded (AI1).
var ReconcileGrace = 10 * time.Minute

// orphan is the objects of one archive that has no row.
type orphan struct {
	provider string
	bs       blob.Store
	prefix   string
	jobID    string
	day      time.Time
	files    map[string]int64
	// newest is the time the newest of the objects was written.
	newest time.Time
	// objects are the objects by file.
	objects map[string]blob.Object
}

// Reconcile records the archives whose objects the providers hold
// without a row in the database and deletes the copies of a job archived
// twice. After a restore of main.db (db restore), the archives made
// after the backup lost their rows while their objects stayed: they were
// neither served nor exported, nor deleted at their date (AH1). An
// archive without a row gets one from its key ({slug}/{yyyy}/{mm}/{dd}/{job
// id}/), with the day of its key as its creation and the tenant's
// retention days from it as its expiry, so the sweep deletes it when its
// time is past; mode, input name and verdict come from the job's row if
// the job still has one. A job that has an archive under another key
// (checked again after the restore) keeps that one; the other copy is
// deleted. The archives of a tenant with retention off are left (their
// expiry is not known) and counted, and so are those whose job has no row
// when another tenant had the slug before (deleted, or forgotten by a
// restore): they may be that tenant's. The temporary files of
// interrupted writes older than ReconcileGrace go (AO2).
func (m *Manager) Reconcile(ctx context.Context) (ReconcileResult, error) {
	return m.ReconcileAfter(ctx, ReconcileGrace)
}

// ReconcileAfter is Reconcile with another grace than ReconcileGrace: an
// archive without a row is recorded (or deleted as a second copy) and a
// temporary file removed once its newest object is older than grace.
// A grace shorter than ReconcileGrace is for a server that is stopped,
// whose archivings cannot be in the making.
func (m *Manager) ReconcileAfter(ctx context.Context, grace time.Duration) (ReconcileResult, error) {
	if grace < 0 {
		grace = 0
	}
	m.sweepMu.Lock()
	defer m.sweepMu.Unlock()
	var res ReconcileResult
	if m.o.Blobs == nil {
		return res, nil
	}
	tenants, err := m.o.DB.Tenants(ctx)
	if err != nil {
		return res, err
	}
	for _, t := range tenants {
		if err := m.reconcile(ctx, t, grace, &res); err != nil {
			return res, err
		}
	}
	if res != (ReconcileResult{}) {
		m.o.Log.Info("retention reconciled", "adopted", res.Adopted, "duplicates", res.Duplicates, "left", res.Left, "unknown", res.Unknown, "recent", res.Recent, "temps", res.Temps)
	}
	return res, nil
}

// reconcile is Reconcile for one tenant, with no archiving or deletion
// of it meanwhile (countMu).
func (m *Manager) reconcile(ctx context.Context, t *store.Tenant, grace time.Duration, res *ReconcileResult) error {
	m.countMu.Lock()
	defer m.countMu.Unlock()
	seen := map[blob.Store]bool{}
	for _, name := range m.o.Blobs.Names() {
		bs, _, err := m.o.Blobs.Get(name)
		if err != nil || seen[bs] {
			continue
		}
		seen[bs] = true
		// Every provider lists in the order of the keys, so the files of
		// an archive come one after the other: one archive without a row
		// is held at a time, recorded when the next prefix starts.
		var cur *orphan
		lastPrefix, lastCovered := "", false
		flush := func() error {
			x := cur
			cur = nil
			if x == nil {
				return nil
			}
			return m.adopt(ctx, t, x, grace, res)
		}
		for o, err := range bs.List(ctx, t.Slug+"/") {
			if err != nil {
				return fmt.Errorf("retention: reconcile %s in %s: %w", t.Slug, name, &ProviderError{Provider: name, Err: err})
			}
			prefix, jobID, day, file, ok := splitKey(t.Slug, o.Key)
			if !ok {
				res.Unknown++
				continue
			}
			if prefix != lastPrefix {
				if err := flush(); err != nil {
					return err
				}
				lastPrefix = prefix
				if lastCovered, err = m.covered(ctx, t.ID, jobID, prefix, bs); err != nil {
					return err
				}
				if !lastCovered {
					cur = &orphan{provider: name, bs: bs, prefix: prefix, jobID: jobID, day: day, files: map[string]int64{}, objects: map[string]blob.Object{}}
				}
			}
			if !lastCovered {
				cur.files[file] = o.Size
				cur.objects[file] = o
				if o.Modified.After(cur.newest) {
					cur.newest = o.Modified
				}
			}
		}
		if err := flush(); err != nil {
			return err
		}
		if tr, ok := bs.(blob.TempRemover); ok {
			n, err := tr.RemoveTemps(ctx, t.Slug+"/", time.Now().Add(-grace))
			res.Temps += n
			if err != nil {
				return fmt.Errorf("retention: reconcile %s in %s: %w", t.Slug, name, &ProviderError{Provider: name, Err: err})
			}
		}
	}
	return nil
}

// covered reports whether the archive row of the job has its objects at
// prefix in bs: then they are known.
func (m *Manager) covered(ctx context.Context, tenantID int64, jobID, prefix string, bs blob.Store) (bool, error) {
	a, err := m.o.DB.ArchiveOfJob(ctx, tenantID, jobID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	abs, _, err := m.o.Blobs.Get(a.Provider)
	return err == nil && abs == bs && a.KeyPrefix == prefix, nil
}

// adopt records the archive x has no row for, or deletes it if its job
// has an archive elsewhere.
func (m *Manager) adopt(ctx context.Context, t *store.Tenant, x *orphan, grace time.Duration, res *ReconcileResult) error {
	// The objects' times are the providers' clocks, not the database's.
	if time.Since(x.newest) < grace {
		m.o.Log.Warn("retention: an archive without a record left for now, its objects are recent and may be in the making", "tenant", t.Slug,
			"provider", x.provider, "prefix", x.prefix, "written", x.newest)
		res.Recent++
		return nil
	}
	if a, err := m.o.DB.ArchiveOfJob(ctx, t.ID, x.jobID); err == nil {
		// The other copy only goes if the archive's own is there: a
		// provider renamed in the configuration names the same objects
		// as one the archive's row does not resolve.
		abs, _, err := m.o.Blobs.Get(a.Provider)
		var own map[string]blob.Object
		if err == nil {
			if own, err = listObjects(ctx, abs, a.KeyPrefix); err != nil {
				return fmt.Errorf("retention: reconcile %s: %w", t.Slug, &ProviderError{Provider: a.Provider, Err: err})
			}
			if len(own) == 0 {
				err = errors.New("none")
			}
		}
		if err == nil && x.prefix == a.KeyPrefix && sameObjects(x.objects, own) {
			// Under the same key, of the same sizes and times: most
			// likely the archive's own objects, listed again through a
			// second name of its place that Open could not tell (one
			// server by two host names), not a copy (AN3).
			m.o.Log.Warn("retention: a copy of an archived job left, its objects look like the archive's own: is one place configured as two providers?", "tenant", t.Slug,
				"provider", x.provider, "archive_provider", a.Provider, "prefix", x.prefix)
			res.Left++
			return nil
		}
		if err != nil {
			m.o.Log.Warn("retention: a second copy of an archived job left, the archive's own objects are not found", "tenant", t.Slug,
				"provider", x.provider, "prefix", x.prefix, "archive_provider", a.Provider, "archive_prefix", a.KeyPrefix)
			res.Left++
			return nil
		}
		for f := range x.files {
			if err := x.bs.Delete(ctx, x.prefix+f); err != nil {
				return fmt.Errorf("retention: reconcile %s: %w", t.Slug, &ProviderError{Provider: x.provider, Err: err})
			}
		}
		m.o.Log.Warn("retention: a second copy of an archived job deleted", "tenant", t.Slug, "provider", x.provider, "prefix", x.prefix)
		res.Duplicates++
		return nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if t.RetentionDays <= 0 {
		m.o.Log.Warn("retention: an archive without a record left, the tenant's retention is off", "tenant", t.Slug, "provider", x.provider, "prefix", x.prefix)
		res.Left++
		return nil
	}
	j, err := m.o.DB.Job(ctx, t.ID, x.jobID)
	if errors.Is(err, store.ErrNotFound) {
		j = nil
	} else if err != nil {
		return err
	}
	if j == nil {
		// Without the job's row, the archive is the tenant's only if no
		// other tenant had the slug: a tenant created after the backup
		// with the slug of one deleted before it, or the late objects of
		// a deleted tenant, are not the present tenant's.
		other, err := m.o.DB.SlugTakenBefore(ctx, t.Slug, t.ID)
		if err != nil {
			return err
		}
		if other {
			m.o.Log.Warn("retention: an archive without a record left, another tenant had the slug", "tenant", t.Slug, "provider", x.provider, "prefix", x.prefix)
			res.Left++
			return nil
		}
	}
	a := &store.Archive{TenantID: t.ID, JobID: x.jobID, Provider: x.provider, KeyPrefix: x.prefix, CreatedAt: x.day}
	for _, f := range Files {
		if n, ok := x.files[f]; ok {
			a.Files = append(a.Files, f)
			a.Size += n
		}
	}
	a.Objects = len(a.Files)
	a.ExpiresAt = a.CreatedAt.Add(time.Duration(t.RetentionDays) * 24 * time.Hour)
	if j != nil {
		a.Mode, a.InputName, a.Verdict = j.Mode, j.InputName, j.Summary.Verdict
	}
	// Sealed objects make an encrypted archive, whose objects must stay
	// sealed; the archiving seals all of an archive's objects or none.
	if len(a.Files) > 0 {
		sealed, err := sealedObject(ctx, x.bs, x.prefix+a.Files[0])
		if err != nil {
			return fmt.Errorf("retention: reconcile %s: %w", t.Slug, &ProviderError{Provider: x.provider, Err: err})
		}
		a.Encrypted = sealed
	}
	if err := m.o.DB.CreateArchive(ctx, a); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return nil // archived meanwhile by another process
		}
		return err
	}
	m.o.Log.Info("retention: an archive without a record recorded", "tenant", t.Slug, "provider", x.provider, "prefix", x.prefix, "expires_at", a.ExpiresAt)
	res.Adopted++
	return nil
}

// sealedObject reports whether the object at key is sealed.
func sealedObject(ctx context.Context, bs blob.Store, key string) (bool, error) {
	rc, _, err := bs.Get(ctx, key)
	if err != nil {
		return false, err
	}
	defer rc.Close()
	b := make([]byte, seal.MagicLen)
	n, err := io.ReadFull(rc, b)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	return seal.IsSealed(b[:n]), nil
}

// splitKey splits the key of an archived file, {slug}/{yyyy}/{mm}/{dd}/{job
// id}/{file}, into its prefix (up to the job id's slash), the job id, the
// day and the file; ok is false for any other key, also one whose job id
// is not of the form of the server's ids: a job id from a provider's key
// goes into the archive's row, the panels' file names and the export, so
// a stranger's object below a slug (spaces, quotes) is no archive (AJ1).
func splitKey(slug, key string) (prefix, jobID string, day time.Time, file string, ok bool) {
	parts := strings.Split(key, "/")
	if len(parts) != 6 || parts[0] != slug || !httpx.ValidID(parts[4]) || !slices.Contains(Files, parts[5]) {
		return "", "", time.Time{}, "", false
	}
	day, err := time.Parse("2006/01/02", parts[1]+"/"+parts[2]+"/"+parts[3])
	if err != nil || len(parts[1]) != 4 || len(parts[2]) != 2 || len(parts[3]) != 2 {
		return "", "", time.Time{}, "", false
	}
	return strings.Join(parts[:5], "/") + "/", parts[4], day, parts[5], true
}

// listObjects lists the files of an archive below prefix (Files), by
// name.
func listObjects(ctx context.Context, bs blob.Store, prefix string) (map[string]blob.Object, error) {
	out := map[string]blob.Object{}
	for o, err := range bs.List(ctx, prefix) {
		if err != nil {
			return nil, err
		}
		if f := strings.TrimPrefix(o.Key, prefix); slices.Contains(Files, f) {
			out[f] = o
		}
		if len(out) >= len(Files) {
			break
		}
	}
	return out, nil
}

// sameObjects reports whether a and b have the same files, each of the
// same size and time. Times within a second are the same: providers
// report them in different precision (fs to the nanosecond, S3 to the
// millisecond, SFTP to the second), and an fs and an SFTP provider of
// one directory are two names of one place too.
func sameObjects(a, b map[string]blob.Object) bool {
	if len(a) != len(b) {
		return false
	}
	for f, o := range a {
		p, ok := b[f]
		if !ok || o.Size != p.Size || o.Modified.Sub(p.Modified).Abs() > time.Second {
			return false
		}
	}
	return true
}

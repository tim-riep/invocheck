package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Archive is a row of archives: a job whose input and reports a storage
// provider keeps until ExpiresAt.
type Archive struct {
	ID         int64
	TenantID   int64
	TenantSlug string
	JobID      string
	// Provider is the configured name of the storage provider.
	Provider string
	// KeyPrefix ends with a slash; the objects are KeyPrefix + a file.
	KeyPrefix string
	Files     []string
	Objects   int
	Size      int64
	Mode      string
	InputName string
	Verdict   string
	CreatedAt time.Time
	ExpiresAt time.Time
	// Encrypted: the objects are sealed (package seal); a plain object
	// in its place is refused as tampered with.
	Encrypted bool
}

// Usage is the storage a tenant's archive uses.
type Usage struct {
	TenantID   int64
	TenantSlug string
	TenantName string
	Bytes      int64
	Objects    int64
	// Archives is the number of archive rows.
	Archives  int64
	UpdatedAt *time.Time
}

const archiveCols = `a.id, a.tenant_id, t.slug, a.job_id, a.provider, a.key_prefix, a.files, a.objects, a.size_bytes,
	a.mode, a.input_name, a.verdict, a.created_at, a.expires_at, a.encrypted`

const archiveFrom = ` FROM archives a JOIN tenants t ON t.id = a.tenant_id `

func scanArchive(row interface{ Scan(...any) error }) (*Archive, error) {
	var a Archive
	var files string
	var created, expires int64
	err := row.Scan(&a.ID, &a.TenantID, &a.TenantSlug, &a.JobID, &a.Provider, &a.KeyPrefix, &files, &a.Objects, &a.Size,
		&a.Mode, &a.InputName, &a.Verdict, &created, &expires, &a.Encrypted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if files != "" {
		a.Files = strings.Split(files, ",")
	}
	a.CreatedAt, a.ExpiresAt = time.Unix(created, 0).UTC(), time.Unix(expires, 0).UTC()
	return &a, nil
}

func scanArchives(rows *sql.Rows, err error) ([]*Archive, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var as []*Archive
	for rows.Next() {
		a, err := scanArchive(rows)
		if err != nil {
			return nil, err
		}
		as = append(as, a)
	}
	return as, rows.Err()
}

// addUsage changes a tenant's usage by the deltas.
func (d *DB) addUsage(ctx context.Context, tx *dbTx, tenantID, bytes, objects int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO usage (tenant_id, bytes, objects, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (tenant_id) DO UPDATE SET bytes = CASE WHEN usage.bytes + excluded.bytes > 0 THEN usage.bytes + excluded.bytes ELSE 0 END,
		objects = CASE WHEN usage.objects + excluded.objects > 0 THEN usage.objects + excluded.objects ELSE 0 END, updated_at = excluded.updated_at`,
		tenantID, bytes, objects, d.now())
	return err
}

// CreateArchive records an archive (CreatedAt is set to now if zero) and
// adds its size to the tenant's usage. ErrConflict if the job is archived
// already.
func (d *DB) CreateArchive(ctx context.Context, a *Archive) error {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = d.Now().UTC().Truncate(time.Second)
	}
	return d.tx(ctx, func(tx *dbTx) error {
		err := tx.QueryRowContext(ctx, `INSERT INTO archives (tenant_id, job_id, provider, key_prefix, files, objects,
			size_bytes, mode, input_name, verdict, created_at, expires_at, encrypted) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			RETURNING id`,
			a.TenantID, a.JobID, a.Provider, a.KeyPrefix, strings.Join(a.Files, ","), a.Objects, a.Size, a.Mode,
			a.InputName, a.Verdict, a.CreatedAt.Unix(), a.ExpiresAt.Unix(), a.Encrypted).Scan(&a.ID)
		if isUnique(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		return d.addUsage(ctx, tx, a.TenantID, a.Size, int64(a.Objects))
	})
}

// Archive returns the tenant's archive by id.
func (d *DB) Archive(ctx context.Context, tenantID, id int64) (*Archive, error) {
	return scanArchive(d.sql.QueryRowContext(ctx, `SELECT `+archiveCols+archiveFrom+`WHERE a.tenant_id = ? AND a.id = ?`, tenantID, id))
}

// ArchiveOfJob returns the tenant's archive of a job.
func (d *DB) ArchiveOfJob(ctx context.Context, tenantID int64, jobID string) (*Archive, error) {
	return scanArchive(d.sql.QueryRowContext(ctx, `SELECT `+archiveCols+archiveFrom+`WHERE a.tenant_id = ? AND a.job_id = ?`, tenantID, jobID))
}

// Archives lists the tenant's archives that are not past their expiry,
// newest first, at most limit of them, after the archive with id before
// (0: from the newest). An archive past its expiry is not served
// (retention.Manager.Open), so it is not listed either, though the sweep
// has not deleted it yet; leaving it out here rather than after the
// query keeps every page full.
func (d *DB) Archives(ctx context.Context, tenantID int64, limit int, before int64) ([]*Archive, error) {
	q := `SELECT ` + archiveCols + archiveFrom + `WHERE a.tenant_id = ? AND a.expires_at > ?`
	args := []any{tenantID, d.now()}
	if before > 0 {
		q += ` AND a.id < ?`
		args = append(args, before)
	}
	q += ` ORDER BY a.id DESC LIMIT ?`
	args = append(args, limit)
	return scanArchives(d.sql.QueryContext(ctx, q, args...))
}

// ShortenArchives moves the expiry of the tenant's archives to at most
// days after their creation, and returns how many changed.
func (d *DB) ShortenArchives(ctx context.Context, tenantID int64, days int) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `UPDATE archives SET expires_at = created_at + ? WHERE tenant_id = ? AND expires_at > created_at + ?`,
		int64(days)*86400, tenantID, int64(days)*86400)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DueArchives returns at most limit archives that are past their expiry,
// of every tenant, oldest expiry first.
func (d *DB) DueArchives(ctx context.Context, limit int) ([]*Archive, error) {
	return scanArchives(d.sql.QueryContext(ctx, `SELECT `+archiveCols+archiveFrom+`WHERE a.expires_at <= ? ORDER BY a.expires_at, a.id LIMIT ?`, d.now(), limit))
}

// DueArchivesAfter is DueArchives from after the archive after (in the
// order of DueArchives), so a caller can page past archives it could not
// delete.
func (d *DB) DueArchivesAfter(ctx context.Context, after *Archive, limit int) ([]*Archive, error) {
	exp := after.ExpiresAt.Unix()
	return scanArchives(d.sql.QueryContext(ctx, `SELECT `+archiveCols+archiveFrom+`WHERE a.expires_at <= ?
		AND (a.expires_at > ? OR (a.expires_at = ? AND a.id > ?)) ORDER BY a.expires_at, a.id LIMIT ?`, d.now(), exp, exp, after.ID, limit))
}

// DeleteArchive deletes the tenant's archive row and takes its size off
// the tenant's usage.
func (d *DB) DeleteArchive(ctx context.Context, tenantID, id int64) error {
	return d.tx(ctx, func(tx *dbTx) error {
		var size, objects int64
		err := tx.QueryRowContext(ctx, `DELETE FROM archives WHERE tenant_id = ? AND id = ? RETURNING size_bytes, objects`, tenantID, id).Scan(&size, &objects)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return d.addUsage(ctx, tx, tenantID, -size, -objects)
	})
}

// Usages returns the usage of every tenant, in slug order; a tenant
// without an archive has zeros.
func (d *DB) Usages(ctx context.Context) ([]Usage, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT t.id, t.slug, t.name, coalesce(u.bytes, 0), coalesce(u.objects, 0),
		(SELECT count(*) FROM archives a WHERE a.tenant_id = t.id), u.updated_at
		FROM tenants t LEFT JOIN usage u ON u.tenant_id = t.id ORDER BY t.slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var us []Usage
	for rows.Next() {
		var u Usage
		var updated sql.NullInt64
		if err := rows.Scan(&u.TenantID, &u.TenantSlug, &u.TenantName, &u.Bytes, &u.Objects, &u.Archives, &updated); err != nil {
			return nil, err
		}
		u.UpdatedAt = nullTime(updated)
		us = append(us, u)
	}
	return us, rows.Err()
}

// SetUsage sets a tenant's usage, after a recount.
func (d *DB) SetUsage(ctx context.Context, tenantID, bytes, objects int64) error {
	_, err := d.sql.ExecContext(ctx, `INSERT INTO usage (tenant_id, bytes, objects, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (tenant_id) DO UPDATE SET bytes = excluded.bytes, objects = excluded.objects, updated_at = excluded.updated_at`,
		tenantID, bytes, objects, d.now())
	return err
}

// UnarchivedJobs returns at most limit done jobs of tenants with retention
// on that have no archive and finished less than the tenant's retention
// days ago, oldest first: the jobs whose archiving was missed (a stop, a
// failed provider) or that were in the buffer when retention was switched
// on.
func (d *DB) UnarchivedJobs(ctx context.Context, limit int) ([]*Job, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.state = 'done' AND t.retention_days > 0
		AND j.finished_at > ? - t.retention_days * 86400
		AND NOT EXISTS (SELECT 1 FROM archives a WHERE a.tenant_id = j.tenant_id AND a.job_id = j.id)
		ORDER BY j.finished_at, j.id LIMIT ?`, d.now(), limit)
	if err != nil {
		return nil, err
	}
	return collectJobs(rows)
}

// UnarchivedJobsAfter is UnarchivedJobs from after the job after (in the
// order of UnarchivedJobs), so a caller can page past jobs it could not
// archive.
func (d *DB) UnarchivedJobsAfter(ctx context.Context, after *Job, limit int) ([]*Job, error) {
	var fin int64
	if after.FinishedAt != nil {
		fin = after.FinishedAt.Unix()
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.state = 'done' AND t.retention_days > 0
		AND j.finished_at > ? - t.retention_days * 86400
		AND NOT EXISTS (SELECT 1 FROM archives a WHERE a.tenant_id = j.tenant_id AND a.job_id = j.id)
		AND (j.finished_at > ? OR (j.finished_at = ? AND j.id > ?))
		ORDER BY j.finished_at, j.id LIMIT ?`, d.now(), fin, fin, after.ID, limit)
	if err != nil {
		return nil, err
	}
	return collectJobs(rows)
}

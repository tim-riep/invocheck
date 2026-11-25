package store

import "context"

// JobsAfter returns at most limit job rows of the tenant, oldest first,
// from after the job after (nil: from the oldest), for the export of a
// tenant's data, which pages through them so that its memory does not
// grow with the tenant's jobs.
func (d *DB) JobsAfter(ctx context.Context, tenantID int64, after *Job, limit int) ([]*Job, error) {
	q := `SELECT ` + jobCols + jobFrom + `WHERE j.tenant_id = ?`
	args := []any{tenantID}
	if after != nil {
		c := after.CreatedAt.Unix()
		q += ` AND (j.created_at > ? OR (j.created_at = ? AND j.id > ?))`
		args = append(args, c, c, after.ID)
	}
	q += ` ORDER BY j.created_at, j.id LIMIT ?`
	args = append(args, limit)
	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return collectJobs(rows)
}

// ArchivesAfter returns at most limit archive rows of the tenant, past
// their expiry too, oldest first, with an id above after (0: from the
// oldest), for the export of a tenant's data.
func (d *DB) ArchivesAfter(ctx context.Context, tenantID, after int64, limit int) ([]*Archive, error) {
	return scanArchives(d.sql.QueryContext(ctx, `SELECT `+archiveCols+archiveFrom+`WHERE a.tenant_id = ? AND a.id > ? ORDER BY a.id LIMIT ?`,
		tenantID, after, limit))
}

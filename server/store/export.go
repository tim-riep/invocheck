package store

import "context"

// AllJobs returns every job row of the tenant, oldest first, for the
// export of a tenant's data.
func (d *DB) AllJobs(ctx context.Context, tenantID int64) ([]*Job, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.tenant_id = ? ORDER BY j.created_at, j.id`, tenantID)
	if err != nil {
		return nil, err
	}
	return collectJobs(rows)
}

// AllArchives returns every archive row of the tenant, past its expiry
// too, oldest first, for the export of a tenant's data.
func (d *DB) AllArchives(ctx context.Context, tenantID int64) ([]*Archive, error) {
	return scanArchives(d.sql.QueryContext(ctx, `SELECT `+archiveCols+archiveFrom+`WHERE a.tenant_id = ? ORDER BY a.id`, tenantID))
}

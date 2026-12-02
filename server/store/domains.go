package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// TenantDomain is a row of tenant_domains: in shared mode, users with an
// e-mail address in Domain belong to the tenant.
type TenantDomain struct {
	Domain    string
	TenantID  int64
	Slug      string // the tenant's slug, for display
	CreatedAt time.Time
}

// AddTenantDomain maps the domain (lower case, checked by the caller) to
// the tenant. A domain mapped already is ErrConflict.
func (d *DB) AddTenantDomain(ctx context.Context, domain string, tenantID int64) error {
	_, err := d.sql.ExecContext(ctx, `INSERT INTO tenant_domains (domain, tenant_id, created_at) VALUES (?, ?, ?)`, domain, tenantID, d.now())
	if isUnique(err) {
		return fmt.Errorf("domain %q: %w", domain, ErrConflict)
	}
	return err
}

// DeleteTenantDomain removes the mapping of the domain and returns the
// tenant it was mapped to.
func (d *DB) DeleteTenantDomain(ctx context.Context, domain string) (int64, error) {
	// The admin panel takes the domain from the path: one PostgreSQL
	// cannot hold maps to no tenant (it would refuse the query).
	if !Storable(domain) {
		return 0, ErrNotFound
	}
	var id int64
	err := d.sql.QueryRowContext(ctx, `DELETE FROM tenant_domains WHERE domain = ? RETURNING tenant_id`, domain).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// TenantDomains lists the mappings by domain.
func (d *DB) TenantDomains(ctx context.Context) ([]TenantDomain, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT m.domain, m.tenant_id, t.slug, m.created_at
		FROM tenant_domains m JOIN tenants t ON t.id = m.tenant_id ORDER BY m.domain`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TenantDomain
	for rows.Next() {
		var m TenantDomain
		var created int64
		if err := rows.Scan(&m.Domain, &m.TenantID, &m.Slug, &created); err != nil {
			return nil, err
		}
		m.CreatedAt = time.Unix(created, 0).UTC()
		out = append(out, m)
	}
	return out, rows.Err()
}

// TenantByDomain returns the tenant the e-mail domain is mapped to,
// enabled or not.
func (d *DB) TenantByDomain(ctx context.Context, domain string) (*Tenant, error) {
	return scanTenant(d.sql.QueryRowContext(ctx, `SELECT `+tenantColsT+` FROM tenants t JOIN tenant_domains m ON m.tenant_id = t.id WHERE m.domain = ?`, domain))
}

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Profile is a row of tenant_profiles: how a tenant's invoices are judged.
type Profile struct {
	TenantID int64
	// CIUS is the specification identifier (BT-24) of the CIUS to check
	// when the invoice names none, or always with ForceCIUS; "" for none.
	CIUS      string
	ForceCIUS bool
	// Severities maps a rule to "fatal", "warning" or "info".
	Severities map[string]string
	// RulesName and Rules are the tenant's own rules ("" for none).
	RulesName string
	Rules     string
	UpdatedAt time.Time
	UpdatedBy string
}

// Empty reports whether the profile changes nothing.
func (p *Profile) Empty() bool {
	return p == nil || (p.CIUS == "" && len(p.Severities) == 0 && p.Rules == "")
}

// Profile returns the tenant's profile; ErrNotFound if it has none.
func (d *DB) Profile(ctx context.Context, tenantID int64) (*Profile, error) {
	var p Profile
	var sev string
	var updated int64
	err := d.sql.QueryRowContext(ctx, `SELECT tenant_id, cius, force_cius, severities, rules_name, rules, updated_at, updated_by
		FROM tenant_profiles WHERE tenant_id = ?`, tenantID).Scan(&p.TenantID, &p.CIUS, &p.ForceCIUS, &sev, &p.RulesName, &p.Rules, &updated, &p.UpdatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(sev), &p.Severities); err != nil {
		return nil, err
	}
	p.UpdatedAt = time.Unix(updated, 0).UTC()
	return &p, nil
}

// SetProfile creates or replaces the tenant's profile; UpdatedAt is now.
func (d *DB) SetProfile(ctx context.Context, p *Profile) error {
	sev := p.Severities
	if sev == nil {
		sev = map[string]string{}
	}
	b, err := json.Marshal(sev)
	if err != nil {
		return err
	}
	now := d.now()
	_, err = d.sql.ExecContext(ctx, `INSERT INTO tenant_profiles (tenant_id, cius, force_cius, severities, rules_name, rules, updated_at, updated_by)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (tenant_id) DO UPDATE SET cius = excluded.cius, force_cius = excluded.force_cius, severities = excluded.severities,
	rules_name = excluded.rules_name, rules = excluded.rules, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
		p.TenantID, p.CIUS, p.ForceCIUS, string(b), p.RulesName, p.Rules, now, field(p.UpdatedBy, 200))
	if err == nil {
		p.UpdatedAt = time.Unix(now, 0).UTC()
	}
	return err
}

// DeleteProfile removes the tenant's profile; no error if it has none.
func (d *DB) DeleteProfile(ctx context.Context, tenantID int64) error {
	_, err := d.sql.ExecContext(ctx, `DELETE FROM tenant_profiles WHERE tenant_id = ?`, tenantID)
	return err
}

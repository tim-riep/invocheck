package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Tenant is a row of tenants.
type Tenant struct {
	ID      int64
	Slug    string
	Name    string
	Enabled bool
	// Language is the default report language, de or en.
	Language string
	// KeyPrefix is the tenant's part of its API keys
	// (ick_<KeyPrefix>_...): 8 random characters [a-z0-9], unique.
	KeyPrefix string
	CreatedAt time.Time
	// RetentionDays is how long invoices and reports are archived (0:
	// off); BlobProvider the storage provider of the archive ("": the
	// configured default). Set by a platform administrator.
	RetentionDays int
	BlobProvider  string
	Settings      Settings
}

// Settings are the tenant's settings kept in settings_json.
type Settings struct {
	// BufferTTL overrides buffer.ttl for the tenant's jobs; 0 is the
	// configured one.
	BufferTTL time.Duration `json:"-"`
	// BufferTTLText is BufferTTL as stored.
	BufferTTLText string `json:"buffer_ttl,omitempty"`
	// CallbackHosts, if not empty, are the only hosts the tenant's
	// callback URLs may name.
	CallbackHosts []string `json:"callback_hosts,omitempty"`
	// BufferTTLMaxText caps the buffer TTL the tenant may choose (set by
	// a platform administrator; "" is the configured buffer.max_ttl).
	BufferTTLMaxText string `json:"buffer_ttl_max,omitempty"`
	// BufferTTLMax is BufferTTLMaxText parsed (0: none set).
	BufferTTLMax time.Duration `json:"-"`
	// PasswordLoginOff turns the password login of the tenant's panel
	// off (set by a platform administrator; API keys are not affected).
	PasswordLoginOff bool `json:"password_login_off,omitempty"`
	// RequireTwoFactor (set by the tenant's owners) makes each user who
	// has a password set up a second factor before using the panel.
	RequireTwoFactor bool `json:"require_2fa,omitempty"`
	// Notify is who gets the tenant's e-mail notifications (NotifyOwners,
	// NotifyAddresses, NotifyOff), NotifyTo the addresses of
	// NotifyAddresses (set by the tenant's owners).
	Notify   string   `json:"notify,omitempty"`
	NotifyTo []string `json:"notify_to,omitempty"`
	// Digest sends the recipients of the notifications a summary of the
	// past week's checks every Monday (set by the tenant's owners).
	Digest bool `json:"digest,omitempty"`
	// NoAutoHandle keeps invalid checks open when a later valid check of
	// the same invoice comes (set by the tenant's owners; by default it
	// marks them as handled).
	NoAutoHandle bool `json:"no_auto_handle,omitempty"`
	// AutoMail, if set, mails the report of each invalid check sent by
	// the API or the panel to the invoice's seller (set by the tenant's
	// owners).
	AutoMail *AutoMail `json:"auto_mail,omitempty"`
	// OIDCAllowed lets the tenant's owners configure an OIDC login.
	OIDCAllowed bool `json:"oidc_allowed,omitempty"`
	// Limits are the tenant's limits, set by a platform administrator.
	Limits Limits `json:"limits,omitzero"`
}

// Limits bound what one tenant may use of the server; 0 is no limit
// (the server's own limits still apply).
type Limits struct {
	// Concurrent is the most checks of the tenant at once: synchronous
	// checks in flight and asynchronous jobs being checked together.
	Concurrent int `json:"concurrent,omitempty"`
	// PerMinute is the most API requests of the tenant a minute (all of
	// its keys together), with a burst of as many at once.
	PerMinute int `json:"per_minute,omitempty"`
	// MaxUpload is the largest invoice in bytes the tenant may send.
	MaxUpload int64 `json:"max_upload,omitempty"`
	// DailyQuota is the most checks of the tenant a day (UTC).
	DailyQuota int `json:"daily_quota,omitempty"`
}

// SetTenantLimits stores the tenant's limits; zero values remove a limit.
func (d *DB) SetTenantLimits(ctx context.Context, tenantID int64, l Limits) error {
	var res sql.Result
	var err error
	if l == (Limits{}) {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonRemove("settings_json", "limits"))+` WHERE id = ?`, tenantID)
	} else {
		b, _ := json.Marshal(l)
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonSetJSON("settings_json", "limits"))+` WHERE id = ?`, string(b), tenantID)
	}
	return affected(res, err)
}

const tenantCols = `id, slug, name, enabled, language, key_prefix, created_at, retention_days, blob_provider, settings_json`

// tenantColsT are tenantCols of the table alias t.
const tenantColsT = `t.id, t.slug, t.name, t.enabled, t.language, t.key_prefix, t.created_at, t.retention_days, t.blob_provider, t.settings_json`

func scanTenant(row interface{ Scan(...any) error }) (*Tenant, error) {
	var t Tenant
	var created int64
	var settings string
	err := row.Scan(&t.ID, &t.Slug, &t.Name, &t.Enabled, &t.Language, &t.KeyPrefix, &created, &t.RetentionDays, &t.BlobProvider, &settings)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.CreatedAt = time.Unix(created, 0).UTC()
	// A broken settings value must not lock the tenant out: it is ignored.
	if json.Unmarshal([]byte(settings), &t.Settings) == nil && t.Settings.BufferTTLText != "" {
		if d, err := time.ParseDuration(t.Settings.BufferTTLText); err == nil && d > 0 {
			t.Settings.BufferTTL = d
		}
	}
	if d, err := time.ParseDuration(t.Settings.BufferTTLMaxText); err == nil && d > 0 {
		t.Settings.BufferTTLMax = d
	}
	return &t, nil
}

// SetTenantBufferTTL sets the tenant's buffer TTL; 0 removes the override.
func (d *DB) SetTenantBufferTTL(ctx context.Context, tenantID int64, ttl time.Duration) error {
	var res sql.Result
	var err error
	if ttl <= 0 {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonRemove("settings_json", "buffer_ttl"))+` WHERE id = ?`, tenantID)
	} else {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonSetText("settings_json", "buffer_ttl"))+` WHERE id = ?`, ttl.String(), tenantID)
	}
	return affected(res, err)
}

// SetTenantRequireTwoFactor sets whether the tenant's users with a
// password must have a second factor to use the panel.
func (d *DB) SetTenantRequireTwoFactor(ctx context.Context, tenantID int64, on bool) error {
	var res sql.Result
	var err error
	if !on {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonRemove("settings_json", "require_2fa"))+` WHERE id = ?`, tenantID)
	} else {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonSetJSON("settings_json", "require_2fa"))+` WHERE id = ?`, "true", tenantID)
	}
	return affected(res, err)
}

// SetTenantDigest turns the tenant's weekly summary mail on or off.
func (d *DB) SetTenantDigest(ctx context.Context, tenantID int64, on bool) error {
	var res sql.Result
	var err error
	if !on {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonRemove("settings_json", "digest"))+` WHERE id = ?`, tenantID)
	} else {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonSetJSON("settings_json", "digest"))+` WHERE id = ?`, "true", tenantID)
	}
	return affected(res, err)
}

// SetTenantAutoHandle turns the marking of invalid checks as handled by
// a later valid check of the same invoice on (the default) or off.
func (d *DB) SetTenantAutoHandle(ctx context.Context, tenantID int64, on bool) error {
	var res sql.Result
	var err error
	if on {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonRemove("settings_json", "no_auto_handle"))+` WHERE id = ?`, tenantID)
	} else {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonSetJSON("settings_json", "no_auto_handle"))+` WHERE id = ?`, "true", tenantID)
	}
	return affected(res, err)
}

// SetTenantCallbackHosts sets the hosts the tenant's callback URLs may
// name; an empty list allows any (public) host.
func (d *DB) SetTenantCallbackHosts(ctx context.Context, tenantID int64, hosts []string) error {
	var res sql.Result
	var err error
	if len(hosts) == 0 {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonRemove("settings_json", "callback_hosts"))+` WHERE id = ?`, tenantID)
	} else {
		b, _ := json.Marshal(hosts)
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonSetJSON("settings_json", "callback_hosts"))+` WHERE id = ?`, string(b), tenantID)
	}
	return affected(res, err)
}

// CreateTenant adds an enabled tenant. The slug must be valid (the caller
// checks it); a taken slug is ErrConflict. Name defaults to the slug.
func (d *DB) CreateTenant(ctx context.Context, slug, name string) (*Tenant, error) {
	if name == "" {
		name = slug
	}
	for range 5 { // a new key prefix if the random one is taken
		prefix := randomString(8, lowerAlnum)
		// The id follows every id given before, a deleted tenant's too
		// (deleted_tenants).
		row := d.sql.QueryRowContext(ctx, `INSERT INTO tenants (id, slug, name, key_prefix, created_at)
			VALUES ((SELECT coalesce(max(id), 0) FROM (SELECT id FROM tenants UNION ALL SELECT id FROM deleted_tenants) AS ids) + 1, ?, ?, ?, ?)
			RETURNING `+tenantCols, slug, name, prefix, d.now())
		t, err := scanTenant(row)
		if isUnique(err) {
			if _, err2 := d.TenantBySlug(ctx, slug); err2 == nil {
				return nil, fmt.Errorf("tenant %q: %w", slug, ErrConflict)
			}
			continue
		}
		return t, err
	}
	return nil, errors.New("store: no free API key prefix")
}

// TenantBySlug returns the tenant with the slug, enabled or not.
func (d *DB) TenantBySlug(ctx context.Context, slug string) (*Tenant, error) {
	if !Storable(slug) { // from a path; PostgreSQL would refuse it
		return nil, ErrNotFound
	}
	return scanTenant(d.sql.QueryRowContext(ctx, `SELECT `+tenantCols+` FROM tenants WHERE slug = ?`, slug))
}

// TenantByKeyPrefix returns the tenant whose API keys start with
// ick_<prefix>_, enabled or not.
func (d *DB) TenantByKeyPrefix(ctx context.Context, prefix string) (*Tenant, error) {
	if !Storable(prefix) { // from a client's header; PostgreSQL would refuse it
		return nil, ErrNotFound
	}
	return scanTenant(d.sql.QueryRowContext(ctx, `SELECT `+tenantCols+` FROM tenants WHERE key_prefix = ?`, prefix))
}

// Tenant returns the tenant with the id, enabled or not.
func (d *DB) Tenant(ctx context.Context, id int64) (*Tenant, error) {
	return scanTenant(d.sql.QueryRowContext(ctx, `SELECT `+tenantCols+` FROM tenants WHERE id = ?`, id))
}

// Tenants lists all tenants by slug.
func (d *DB) Tenants(ctx context.Context) ([]*Tenant, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+tenantCols+` FROM tenants ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ts []*Tenant
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return nil, err
		}
		ts = append(ts, t)
	}
	return ts, rows.Err()
}

// SetTenantEnabled enables or disables the tenant; disabling ends the
// sessions of its users (endSessionsIfDisabled).
func (d *DB) SetTenantEnabled(ctx context.Context, tenantID int64, enabled bool) error {
	return d.tx(ctx, func(tx *dbTx) error {
		res, err := tx.ExecContext(ctx, `UPDATE tenants SET enabled = ? WHERE id = ?`, enabled, tenantID)
		if err := affected(res, err); err != nil {
			return err
		}
		return endSessionsIfDisabled(ctx, tx, tenantID, enabled)
	})
}

// endSessionsIfDisabled removes the sessions of the tenant's users if
// the tenant is disabled, in the transaction that disables it: whoever
// disables it (the admin panel or the CLI), a session does not come back
// to life when the tenant is enabled again.
func endSessionsIfDisabled(ctx context.Context, tx *dbTx, tenantID int64, enabled bool) error {
	if enabled {
		return nil
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE tenant_id = ?`, tenantID)
	return err
}

// TenantAdmin are the settings of a tenant that a platform administrator
// changes.
type TenantAdmin struct {
	Name             string
	Enabled          bool
	PasswordLoginOff bool
	OIDCAllowed      bool
	// BufferTTLMax caps the buffer TTL (0: the configured cap).
	BufferTTLMax  time.Duration
	RetentionDays int
	BlobProvider  string
}

// UpdateTenantAdmin stores the administrator's settings of the tenant.
// The other keys of settings_json are kept; a disabled tenant's users
// lose their sessions.
func (d *DB) UpdateTenantAdmin(ctx context.Context, tenantID int64, a TenantAdmin) error {
	c := d.sql
	settings := c.jsonSetJSON(c.jsonSetJSON(c.jsonRemove("settings_json", "buffer_ttl_max"), "password_login_off"), "oidc_allowed")
	args := []any{a.Name, a.Enabled, a.RetentionDays, a.BlobProvider, jsonBool(a.PasswordLoginOff), jsonBool(a.OIDCAllowed)}
	if a.BufferTTLMax > 0 {
		settings = c.jsonSetText(settings, "buffer_ttl_max")
		args = append(args, a.BufferTTLMax.String())
	}
	args = append(args, tenantID)
	return d.tx(ctx, func(tx *dbTx) error {
		res, err := tx.ExecContext(ctx, `UPDATE tenants SET name = ?, enabled = ?, retention_days = ?, blob_provider = ?, settings_json = `+c.jsonText(settings)+` WHERE id = ?`, args...)
		if err := affected(res, err); err != nil {
			return err
		}
		return endSessionsIfDisabled(ctx, tx, tenantID, a.Enabled)
	})
}

func jsonBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// SetTenantLanguage sets the tenant's default report language (de or en).
func (d *DB) SetTenantLanguage(ctx context.Context, tenantID int64, lang string) error {
	if lang != "de" && lang != "en" {
		return fmt.Errorf("store: language %q: use de or en", lang)
	}
	res, err := d.sql.ExecContext(ctx, `UPDATE tenants SET language = ? WHERE id = ?`, lang, tenantID)
	return affected(res, err)
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

const (
	lowerAlnum = "abcdefghijklmnopqrstuvwxyz0123456789"
	// Base62 is the alphabet of the secret part of API keys.
	Base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

// randomString returns n characters of alphabet from crypto/rand, without
// modulo bias.
func randomString(n int, alphabet string) string {
	out := make([]byte, 0, n)
	limit := 256 - 256%len(alphabet)
	buf := make([]byte, 2*n)
	for len(out) < n {
		rand.Read(buf)
		for _, b := range buf {
			if int(b) < limit && len(out) < n {
				out = append(out, alphabet[int(b)%len(alphabet)])
			}
		}
	}
	return string(out)
}

// RandomString is randomString for the auth package.
func RandomString(n int, alphabet string) string { return randomString(n, alphabet) }

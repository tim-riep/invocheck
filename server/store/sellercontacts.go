package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Seller contacts: a tenant keeps its own address of a seller (named as
// in its invoices, BT-27) for the reports mailed to it, because many
// invoices give no address of the seller or that of its sales office,
// and can leave a seller out of the automatic report mails. The name
// is compared by SellerKey, so "ACME GmbH" and " acme  gmbh" are one
// seller.

// MaxSellerContacts bounds the seller contacts of one tenant.
const MaxSellerContacts = 2000

// MaxSellerName is the most bytes of a seller's name in a contact.
const MaxSellerName = 200

// Errors of PutSellerContact.
var (
	ErrTooManySellerContacts = errors.New("too many seller contacts")
	ErrBadSellerContact      = errors.New("the seller's name cannot be stored")
)

// SellerContact is the tenant's own contact of a seller.
type SellerContact struct {
	ID       string
	TenantID int64
	// Name is the seller's name as last given.
	Name string
	// Email is where the seller's report mails go ("" the address in the
	// invoice).
	Email string
	// NoAutoMail leaves the seller out of the automatic report mails.
	NoAutoMail bool
	// AssigneeID is the user of the tenant responsible for the seller (0
	// nobody): the seller's invalid and rejected checks are assigned to
	// the user when they end (assignBySeller). Assignee is the user's
	// address ("" nobody, or the user is gone).
	AssigneeID int64
	Assignee   string
	UpdatedBy  string
	UpdatedAt  time.Time
}

// SellerKey is the form in which seller names are compared: trimmed,
// runs of white space one space, lower case.
func SellerKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

const sellerContactCols = `id, tenant_id, name, email, no_auto_mail, assignee_id,
	COALESCE((SELECT u.email FROM users u WHERE u.id = seller_contacts.assignee_id AND u.tenant_id = seller_contacts.tenant_id), ''), updated_by, updated_at`

func scanSellerContact(sc interface{ Scan(...any) error }) (*SellerContact, error) {
	var c SellerContact
	var noAuto, at int64
	if err := sc.Scan(&c.ID, &c.TenantID, &c.Name, &c.Email, &noAuto, &c.AssigneeID, &c.Assignee, &c.UpdatedBy, &at); err != nil {
		return nil, err
	}
	c.NoAutoMail = noAuto != 0
	c.UpdatedAt = time.Unix(at, 0).UTC()
	return &c, nil
}

// PutSellerContact sets the tenant's contact of the seller named
// row.Name: it replaces the one of the same SellerKey, else adds one with
// id. It returns the contact and whether it was added.
// ErrBadSellerContact: an empty name, longer than MaxSellerName or not
// storable; ErrTooManySellerContacts: the tenant has MaxSellerContacts;
// an error wrapping ErrBadAssignee: no enabled user of the tenant has
// the address row.Assignee.
func (d *DB) PutSellerContact(ctx context.Context, tenantID int64, id string, row SellerContactRow, by string) (*SellerContact, bool, error) {
	name := strings.Join(strings.Fields(row.Name), " ")
	key := SellerKey(name)
	if key == "" || len(name) > MaxSellerName || !Storable(name) || !Storable(row.Email) || !Storable(by) {
		return nil, false, ErrBadSellerContact
	}
	now := d.now()
	c := &SellerContact{ID: id, TenantID: tenantID, Name: name, Email: row.Email, NoAutoMail: row.NoAutoMail,
		UpdatedBy: by, UpdatedAt: time.Unix(now, 0).UTC()}
	added := false
	err := d.tx(ctx, func(tx *dbTx) error {
		if d.sql.pg {
			// Contacts at once wait for each other, so the bound and the
			// key hold under READ COMMITTED as well.
			var id int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM tenants WHERE id = ? FOR UPDATE`, tenantID).Scan(&id)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		old, err := scanSellerContact(tx.QueryRowContext(ctx, `SELECT `+sellerContactCols+` FROM seller_contacts
			WHERE tenant_id = ? AND name_key = ?`, tenantID, key))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// The user responsible already stays even if disabled meanwhile, so
		// an exported file imports again.
		if old != nil && (row.KeepAssignee || (old.Assignee != "" && old.Assignee == NormalizeEmail(row.Assignee))) {
			c.AssigneeID, c.Assignee = old.AssigneeID, old.Assignee
		} else if c.AssigneeID, c.Assignee, err = assigneeOf(ctx, tx, tenantID, row.Assignee); err != nil {
			return err
		}
		if old != nil {
			c.ID = old.ID
			_, err = tx.ExecContext(ctx, `UPDATE seller_contacts SET name = ?, email = ?, no_auto_mail = ?, assignee_id = ?,
				updated_by = ?, updated_at = ? WHERE id = ?`, name, row.Email, boolInt(row.NoAutoMail), c.AssigneeID, by, now, old.ID)
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM seller_contacts WHERE tenant_id = ?`, tenantID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxSellerContacts {
			return ErrTooManySellerContacts
		}
		added = true
		_, err = tx.ExecContext(ctx, `INSERT INTO seller_contacts (id, tenant_id, name, name_key, email, no_auto_mail,
			assignee_id, updated_by, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, tenantID, name, key, row.Email, boolInt(row.NoAutoMail), c.AssigneeID, by, now)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return c, added, nil
}

// AssigneeError names the address of a seller contact's responsible user
// that no enabled user of the tenant has; it wraps ErrBadAssignee.
type AssigneeError struct{ Email string }

func (e *AssigneeError) Error() string {
	return "assignee " + e.Email + ": " + ErrBadAssignee.Error()
}

func (e *AssigneeError) Unwrap() error { return ErrBadAssignee }

// assigneeOf returns the id and the address of the tenant's enabled user
// with the address email (0 and "" for an empty one); an *AssigneeError
// if there is no such user.
func assigneeOf(ctx context.Context, tx *dbTx, tenantID int64, email string) (int64, string, error) {
	email = NormalizeEmail(strings.TrimSpace(email))
	if email == "" {
		return 0, "", nil
	}
	if !Storable(email) {
		return 0, "", &AssigneeError{email}
	}
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE tenant_id = ? AND email = ? AND enabled = ?`,
		tenantID, email, true).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", &AssigneeError{email}
	}
	return id, email, err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SellerContacts returns the tenant's seller contacts by name.
func (d *DB) SellerContacts(ctx context.Context, tenantID int64) ([]*SellerContact, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+sellerContactCols+` FROM seller_contacts
		WHERE tenant_id = ? ORDER BY name_key, id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SellerContact
	for rows.Next() {
		c, err := scanSellerContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SellerContactsByKey returns the tenant's seller contacts by their
// SellerKey.
func (d *DB) SellerContactsByKey(ctx context.Context, tenantID int64) (map[string]*SellerContact, error) {
	cs, err := d.SellerContacts(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	m := make(map[string]*SellerContact, len(cs))
	for _, c := range cs {
		m[SellerKey(c.Name)] = c
	}
	return m, nil
}

// SellerContactOf returns the tenant's contact of the seller named name
// (by SellerKey); ErrNotFound if there is none.
func (d *DB) SellerContactOf(ctx context.Context, tenantID int64, name string) (*SellerContact, error) {
	key := SellerKey(name)
	if key == "" || !Storable(key) {
		return nil, ErrNotFound
	}
	c, err := scanSellerContact(d.sql.QueryRowContext(ctx, `SELECT `+sellerContactCols+` FROM seller_contacts
		WHERE tenant_id = ? AND name_key = ?`, tenantID, key))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// SellerContact returns the tenant's seller contact with the id;
// ErrNotFound if there is none.
func (d *DB) SellerContact(ctx context.Context, tenantID int64, id string) (*SellerContact, error) {
	if !Storable(id) {
		return nil, ErrNotFound
	}
	c, err := scanSellerContact(d.sql.QueryRowContext(ctx, `SELECT `+sellerContactCols+` FROM seller_contacts
		WHERE tenant_id = ? AND id = ?`, tenantID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// DeleteSellerContact deletes the tenant's seller contact and returns
// the seller's name, for the audit log (ErrNotFound: no such contact).
func (d *DB) DeleteSellerContact(ctx context.Context, tenantID int64, id string) (string, error) {
	if !Storable(id) {
		return "", ErrNotFound
	}
	var name string
	err := d.sql.QueryRowContext(ctx, `DELETE FROM seller_contacts WHERE tenant_id = ? AND id = ? RETURNING name`, tenantID, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

// SellerContactAddress returns where the report of a check of the
// seller named seller goes, given the seller's address in the invoice:
// the contact's address if the tenant set one, else invoice. c is nil
// when the tenant has no contact of the seller.
func SellerContactAddress(c *SellerContact, invoice string) string {
	if c != nil && c.Email != "" {
		return c.Email
	}
	return invoice
}

// SellerContactDetail is the audit log's detail of a contact set.
func SellerContactDetail(c *SellerContact) string {
	d := "contact=" + c.ID + " email=" + c.Email
	if c.NoAutoMail {
		d += " auto_mail=off"
	}
	if c.Assignee != "" {
		d += " assignee=" + c.Assignee
	}
	return d
}

// SellerContactRow is one contact of ImportSellerContacts.
type SellerContactRow struct {
	Name       string
	Email      string
	NoAutoMail bool
	// Assignee is the address of the user responsible for the seller (""
	// nobody); KeepAssignee keeps that of an existing contact instead.
	Assignee     string
	KeepAssignee bool
}

// SellerContactImport counts what ImportSellerContacts did.
type SellerContactImport struct {
	Added     int `json:"added"`
	Changed   int `json:"changed"`
	Unchanged int `json:"unchanged"`
}

// ImportSellerContacts sets the tenant's contacts of the rows at once,
// as PutSellerContact each (a later row of the same seller wins), in one
// transaction: either all of them or none. newID gives the id of each
// contact added. ErrBadSellerContact: a row as PutSellerContact refuses
// it; an *AssigneeError: no enabled user has a row's assignee;
// ErrTooManySellerContacts: the tenant would have more than
// MaxSellerContacts.
func (d *DB) ImportSellerContacts(ctx context.Context, tenantID int64, rows []SellerContactRow, newID func() string, by string) (SellerContactImport, error) {
	var res SellerContactImport
	type want struct {
		name, email string
		noAuto      bool
		assignee    string
		keep        bool
	}
	keys := make([]string, 0, len(rows))
	byKey := make(map[string]want, len(rows))
	for _, r := range rows {
		name := strings.Join(strings.Fields(r.Name), " ")
		key := SellerKey(name)
		if key == "" || len(name) > MaxSellerName || !Storable(name) || !Storable(r.Email) {
			return res, ErrBadSellerContact
		}
		if _, ok := byKey[key]; !ok {
			keys = append(keys, key)
		}
		byKey[key] = want{name, r.Email, r.NoAutoMail, r.Assignee, r.KeepAssignee}
	}
	if !Storable(by) {
		return res, ErrBadSellerContact
	}
	now := d.now()
	err := d.tx(ctx, func(tx *dbTx) error {
		res = SellerContactImport{}
		if d.sql.pg {
			var id int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM tenants WHERE id = ? FOR UPDATE`, tenantID).Scan(&id)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		rs, err := tx.QueryContext(ctx, `SELECT `+sellerContactCols+` FROM seller_contacts WHERE tenant_id = ?`, tenantID)
		if err != nil {
			return err
		}
		have := map[string]*SellerContact{}
		for rs.Next() {
			c, err := scanSellerContact(rs)
			if err != nil {
				rs.Close()
				return err
			}
			have[SellerKey(c.Name)] = c
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return err
		}
		n := len(have)
		users := map[string]int64{}
		for _, key := range keys {
			w := byKey[key]
			old, ok := have[key]
			var assignee int64
			switch {
			case ok && (w.keep || (old.Assignee != "" && old.Assignee == NormalizeEmail(w.assignee))):
				assignee = old.AssigneeID
			case w.keep:
			default:
				id, seen := users[w.assignee]
				if !seen {
					var err error
					if id, _, err = assigneeOf(ctx, tx, tenantID, w.assignee); err != nil {
						return err
					}
					users[w.assignee] = id
				}
				assignee = id
			}
			switch {
			case ok && old.Name == w.name && old.Email == w.email && old.NoAutoMail == w.noAuto && old.AssigneeID == assignee:
				res.Unchanged++
			case ok:
				res.Changed++
				if _, err := tx.ExecContext(ctx, `UPDATE seller_contacts SET name = ?, email = ?, no_auto_mail = ?, assignee_id = ?,
					updated_by = ?, updated_at = ? WHERE id = ?`, w.name, w.email, boolInt(w.noAuto), assignee, by, now, old.ID); err != nil {
					return err
				}
			default:
				if n >= MaxSellerContacts {
					return ErrTooManySellerContacts
				}
				n++
				res.Added++
				if _, err := tx.ExecContext(ctx, `INSERT INTO seller_contacts (id, tenant_id, name, name_key, email, no_auto_mail,
					assignee_id, updated_by, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					newID(), tenantID, w.name, key, w.email, boolInt(w.noAuto), assignee, by, now); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return SellerContactImport{}, err
	}
	return res, nil
}

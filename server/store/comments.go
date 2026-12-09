package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Comment is a remark of a user of the tenant (or an API key) on a
// check, such as "asked the supplier for a corrected invoice". Comments
// are kept with the check and deleted with it.
type Comment struct {
	ID       string
	TenantID int64
	JobID    string
	// Author is the user's e-mail address or "api key <name> (id <id>)".
	Author string
	At     time.Time
	Body   string
}

// The bounds of comments: MaxCommentBody bytes each, MaxJobComments on
// a check.
const (
	MaxCommentBody = 2000
	MaxJobComments = 100
)

// HistoryComment is the Kind of a comment in a check's history (Actor
// the author, Detail the text).
const HistoryComment = "comment"

// ErrBadComment: a comment is empty, too long or not text.
var ErrBadComment = errors.New("the comment is empty, too long or not text")

// ErrTooManyComments: the check has MaxJobComments comments.
var ErrTooManyComments = errors.New("too many comments on the check")

// ValidComment reports whether AddComment takes the text: 1 to
// MaxCommentBody bytes of text after trimming spaces.
func ValidComment(body string) bool {
	body = strings.TrimSpace(body)
	return body != "" && len(body) <= MaxCommentBody && utf8.ValidString(body) && Storable(body)
}

// AddComment adds the comment body (trimmed) of author to the tenant's
// check jobID, with the id. ErrBadComment: empty, too long or not text;
// ErrNotFound: no such check of the tenant; ErrTooManyComments: the
// check has MaxJobComments.
func (d *DB) AddComment(ctx context.Context, tenantID int64, jobID, id, author, body string) (*Comment, error) {
	body = strings.TrimSpace(body)
	if !ValidComment(body) || !Storable(author) {
		return nil, ErrBadComment
	}
	if !Storable(jobID) {
		return nil, ErrNotFound
	}
	c := &Comment{ID: id, TenantID: tenantID, JobID: jobID, Author: author, At: time.Unix(d.now(), 0).UTC(), Body: body}
	err := d.tx(ctx, func(tx *dbTx) error {
		lock := ""
		if d.sql.pg {
			// Comments at once wait for each other, so the bound holds
			// under READ COMMITTED as well (SQLite writes one at a time).
			lock = " FOR UPDATE"
		}
		var id string
		err := tx.QueryRowContext(ctx, `SELECT id FROM jobs WHERE tenant_id = ? AND id = ?`+lock, tenantID, jobID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var n, last int
		if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(max(n), 0) FROM job_comments WHERE tenant_id = ? AND job_id = ?`,
			tenantID, jobID).Scan(&n, &last); err != nil {
			return err
		}
		if n >= MaxJobComments {
			return ErrTooManyComments
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO job_comments (id, tenant_id, job_id, n, author, at, body) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c.ID, tenantID, jobID, last+1, author, c.At.Unix(), body)
		return err
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// DeleteComment deletes the comment id on the tenant's check jobID and
// returns it (its author, so the caller can check who may delete it,
// goes with it). ErrNotFound: no such comment on the tenant's check.
// The numbers of the other comments stay.
func (d *DB) DeleteComment(ctx context.Context, tenantID int64, jobID, id string) (*Comment, error) {
	c, err := d.Comment(ctx, tenantID, jobID, id)
	if err != nil {
		return nil, err
	}
	res, err := d.sql.ExecContext(ctx, `DELETE FROM job_comments WHERE tenant_id = ? AND job_id = ? AND id = ?`, tenantID, jobID, id)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, ErrNotFound
	}
	return c, nil
}

// Comment returns the comment id on the tenant's check jobID;
// ErrNotFound: none.
func (d *DB) Comment(ctx context.Context, tenantID int64, jobID, id string) (*Comment, error) {
	cs, err := d.comments(ctx, `WHERE tenant_id = ? AND job_id = ? AND id = ?`, tenantID, jobID, id)
	if err != nil {
		return nil, err
	}
	if len(cs) == 0 {
		return nil, ErrNotFound
	}
	return cs[0], nil
}

// Comments returns the comments on the tenant's check, oldest first (in
// the order they were added).
func (d *DB) Comments(ctx context.Context, tenantID int64, jobID string) ([]*Comment, error) {
	return d.comments(ctx, `WHERE tenant_id = ? AND job_id = ? ORDER BY n`, tenantID, jobID)
}

// CommentsAfter returns up to limit comments of the tenant, oldest
// first, after the comment after (nil: from the first), for the export
// of the tenant's data a page at a time.
func (d *DB) CommentsAfter(ctx context.Context, tenantID int64, after *Comment, limit int) ([]*Comment, error) {
	q := `WHERE tenant_id = ?`
	args := []any{tenantID}
	if after != nil {
		at := after.At.Unix()
		q += ` AND (at > ? OR (at = ? AND id > ?))`
		args = append(args, at, at, after.ID)
	}
	q += ` ORDER BY at, id LIMIT ?`
	args = append(args, limit)
	return d.comments(ctx, q, args...)
}

func (d *DB) comments(ctx context.Context, where string, args ...any) ([]*Comment, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT id, tenant_id, job_id, author, at, body FROM job_comments `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Comment
	for rows.Next() {
		var c Comment
		var at int64
		if err := rows.Scan(&c.ID, &c.TenantID, &c.JobID, &c.Author, &at, &c.Body); err != nil {
			return nil, err
		}
		c.At = time.Unix(at, 0).UTC()
		out = append(out, &c)
	}
	return out, rows.Err()
}

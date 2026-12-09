package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Modes of a job.
const (
	ModeSync     = "sync"
	ModePoll     = "poll"
	ModeCallback = "callback"
)

// States of a job.
const (
	StateQueued  = "queued"
	StateRunning = "running"
	StateDone    = "done"
	StateFailed  = "failed"
	StateExpired = "expired"
)

// Job is a row of jobs, with the slug of its tenant.
type Job struct {
	ID         string
	TenantID   int64
	TenantSlug string
	Mode       string
	State      string
	Language   string
	// HTML says the HTML report is (to be) built.
	HTML        bool
	InputSize   int64
	InputName   string
	Attempts    int
	CreatedAt   time.Time
	StartedAt   *time.Time
	FinishedAt  *time.Time
	ExpiresAt   time.Time
	Summary     Summary
	Error       string
	CallbackURL string
	// BatchID is the batch the job is a file of (empty for a single
	// job), BatchPos its place there.
	BatchID  string
	BatchPos int
	// Origin is where the job came from: OriginMail for an attachment
	// of a mail, else empty.
	Origin string
	// RepeatOf is the id of the tenant's first check of the same invoice
	// (the same counting key: seller identifier and invoice number) if
	// that check came before this one, else empty: this check is a
	// repeat. It is read, not stored, so it names a check still in the
	// jobs table (also an expired one).
	RepeatOf string
	// Handled, if not nil, says a user marked the check as dealt with.
	Handled *Handled
	// Assignee, if not nil, is the user the check is assigned to.
	Assignee *Assignee
}

// MeasureMode is the mode the job's check is counted in: "mail" for a
// job of a mail, else its mode.
func (j *Job) MeasureMode() string {
	if j.Origin == OriginMail {
		return OriginMail
	}
	return j.Mode
}

// Summary is what the jobs table keeps of a report.
type Summary struct {
	Verdict  string
	Valid    *bool
	Format   string
	EN16931  string
	CIUS     string
	Duration *time.Duration
	// Key is the hash of the document's counting key (measure.Key.Hash),
	// empty if the document is not countable.
	Key string
	// Invoice is what the BillingDocument says about the invoice (empty
	// if the input could not be mapped).
	Invoice Invoice
	// Rules are the rules of the fatal findings, each once (a finding
	// without a rule by its source, such as "schema"); kept cleaned by
	// cleanRules, for the sellers page, and not read back with the job.
	Rules []string
}

// The most rules a job keeps, and the longest rule.
const (
	maxRules    = 10
	maxRuleSize = 64
)

// cleanRules returns rules each once, sorted, without empty ones, spaces
// and control characters, each cut to maxRuleSize bytes, at most
// maxRules, joined by spaces.
func cleanRules(rules []string) string {
	var out []string
	for _, r := range rules {
		r = strings.Map(func(c rune) rune {
			if c <= ' ' || c == 0x7f {
				return '_'
			}
			return c
		}, strings.ToValidUTF8(r, ""))
		if len(r) > maxRuleSize {
			r = strings.ToValidUTF8(r[:maxRuleSize], "")
		}
		if r != "" {
			out = append(out, r)
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) > maxRules {
		out = out[:maxRules]
	}
	return strings.Join(out, " ")
}

// Invoice holds facts of an invoice as written in its BillingDocument,
// each trimmed and at most maxFact bytes.
type Invoice struct {
	// Number is the invoice number (BT-1), Date its issue date (BT-2),
	// Type its type code (BT-3), Currency its currency (BT-5).
	Number, Date, Type, Currency string
	// Seller and Buyer are the names of seller (BT-27) and buyer (BT-44).
	Seller, Buyer string
	// Amount is the amount due for payment (BT-115) as written.
	Amount string
}

// maxFact is the length a fact of an invoice is cut to.
const maxFact = 200

// IsZero says no fact is known.
func (v Invoice) IsZero() bool { return v == Invoice{} }

// clean trims each fact, keeps valid UTF-8 without control characters
// and cuts it to maxFact bytes.
func (v Invoice) clean() Invoice {
	f := func(s string) string {
		s = strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return ' '
			}
			return r
		}, strings.ToValidUTF8(s, ""))
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > maxFact {
			s = strings.ToValidUTF8(s[:maxFact], "")
		}
		return s
	}
	return Invoice{Number: f(v.Number), Date: f(v.Date), Type: f(v.Type), Currency: f(v.Currency),
		Seller: f(v.Seller), Buyer: f(v.Buyer), Amount: f(v.Amount)}
}

// search is the text Jobs searches in: number, seller and buyer, lower
// case.
func (v Invoice) search() string {
	if v.IsZero() {
		return ""
	}
	return strings.ToLower(v.Number + "\n" + v.Seller + "\n" + v.Buyer)
}

const jobCols = `j.id, j.tenant_id, t.slug, j.mode, j.state, j.language, j.html, j.input_size, j.input_name,
	j.attempts, j.created_at, j.started_at, j.finished_at, j.expires_at, j.verdict, j.valid, j.format,
	j.en16931, j.cius, j.duration_ms, j.error, j.callback_url, j.batch_id, j.batch_pos, j.count_key, j.origin,
	j.inv_number, j.inv_date, j.inv_type, j.inv_currency, j.inv_seller, j.inv_buyer, j.inv_amount, j.handled_at, j.handled_by, j.handled_note,
	j.assignee_id, j.assigned_at, j.assigned_by, COALESCE((SELECT u.email FROM users u WHERE u.id = j.assignee_id AND u.tenant_id = j.tenant_id), ''), ` + repeatOf

// earlierSameKey is the condition of a job e of j's tenant with j's
// counting key that came before j (by creation time, then id).
const earlierSameKey = `e.tenant_id = j.tenant_id AND e.count_key <> '' AND e.count_key = j.count_key
	AND (e.created_at < j.created_at OR (e.created_at = j.created_at AND e.id < j.id))`

// repeatOf is the column of Job.RepeatOf.
const repeatOf = `CASE WHEN j.count_key = '' THEN '' ELSE COALESCE((SELECT e.id FROM jobs e WHERE ` + earlierSameKey + `
	ORDER BY e.created_at, e.id LIMIT 1), '') END`

const jobFrom = ` FROM jobs j JOIN tenants t ON t.id = j.tenant_id `

func scanJob(row interface{ Scan(...any) error }) (*Job, error) {
	var j Job
	var created, expires int64
	var started, finished, durMS sql.NullInt64
	var valid sql.NullBool
	var handledAt int64
	var handled Handled
	var assignedAt int64
	var assignee Assignee
	err := row.Scan(&j.ID, &j.TenantID, &j.TenantSlug, &j.Mode, &j.State, &j.Language, &j.HTML, &j.InputSize,
		&j.InputName, &j.Attempts, &created, &started, &finished, &expires, &j.Summary.Verdict, &valid,
		&j.Summary.Format, &j.Summary.EN16931, &j.Summary.CIUS, &durMS, &j.Error, &j.CallbackURL, &j.BatchID, &j.BatchPos, &j.Summary.Key, &j.Origin,
		&j.Summary.Invoice.Number, &j.Summary.Invoice.Date, &j.Summary.Invoice.Type, &j.Summary.Invoice.Currency,
		&j.Summary.Invoice.Seller, &j.Summary.Invoice.Buyer, &j.Summary.Invoice.Amount,
		&handledAt, &handled.By, &handled.Note,
		&assignee.UserID, &assignedAt, &assignee.By, &assignee.Email, &j.RepeatOf)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	j.CreatedAt = time.Unix(created, 0).UTC()
	j.ExpiresAt = time.Unix(expires, 0).UTC()
	j.StartedAt, j.FinishedAt = nullTime(started), nullTime(finished)
	if handledAt != 0 {
		handled.At = time.Unix(handledAt, 0).UTC()
		j.Handled = &handled
	}
	if assignee.UserID != 0 {
		assignee.At = time.Unix(assignedAt, 0).UTC()
		j.Assignee = &assignee
	}
	if valid.Valid {
		j.Summary.Valid = &valid.Bool
	}
	if durMS.Valid {
		d := time.Duration(durMS.Int64) * time.Millisecond
		j.Summary.Duration = &d
	}
	return &j, nil
}

// CreateJob inserts j as given (id, tenant, mode, state, language, html,
// input size and name, expiry, callback URL). CreatedAt is set to now,
// unless it is set (the time the check was accepted, which the daily
// quota counted it on). A job in state done also takes FinishedAt and the
// summary (a sync check).
func (d *DB) CreateJob(ctx context.Context, j *Job) error {
	now := d.now()
	if !j.CreatedAt.IsZero() {
		now = j.CreatedAt.Unix()
	}
	j.CreatedAt = time.Unix(now, 0).UTC()
	var finished any
	if j.State == StateDone || j.State == StateFailed {
		finished, j.StartedAt, j.FinishedAt = now, &j.CreatedAt, &j.CreatedAt
	}
	valid, dur := summaryArgs(j.Summary)
	j.Summary.Invoice = j.Summary.Invoice.clean()
	v := j.Summary.Invoice
	err := d.tx(ctx, func(tx *dbTx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO jobs (id, tenant_id, mode, state, language, html, input_size,
		input_name, attempts, created_at, started_at, finished_at, expires_at, verdict, valid, format, en16931, cius,
		duration_ms, error, callback_url, turn, batch_id, batch_pos, count_key, origin, inv_number, inv_date, inv_type,
		inv_currency, inv_seller, inv_buyer, inv_amount, inv_search, fatal_rules)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			j.ID, j.TenantID, j.Mode, j.State, j.Language, j.HTML, j.InputSize, j.InputName, j.Attempts, now, finished,
			finished, j.ExpiresAt.Unix(), j.Summary.Verdict, valid, j.Summary.Format, j.Summary.EN16931, j.Summary.CIUS,
			dur, j.Error, j.CallbackURL, d.turnNow(), j.BatchID, j.BatchPos, j.Summary.Key, j.Origin,
			v.Number, v.Date, v.Type, v.Currency, v.Seller, v.Buyer, v.Amount, v.search(), cleanRules(j.Summary.Rules))
		if err != nil || finished == nil {
			return err
		}
		// A check done at once (a synchronous one) is counted now.
		if err := d.tallyJob(ctx, tx, j.TenantID, j.ID, j.Summary, j.State == StateFailed); err != nil {
			return err
		}
		if err := d.correct(ctx, tx, j.TenantID, j.ID, j.State, j.Summary); err != nil {
			return err
		}
		return d.assignBySeller(ctx, tx, j.TenantID, j.ID, j.State, j.Summary)
	})
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

func summaryArgs(s Summary) (valid, dur any) {
	if s.Valid != nil {
		valid = *s.Valid
	}
	if s.Duration != nil {
		dur = s.Duration.Milliseconds()
	}
	return valid, dur
}

// Job returns the job with the id of the tenant.
func (d *DB) Job(ctx context.Context, tenantID int64, id string) (*Job, error) {
	// An id from a client's path that PostgreSQL cannot hold names no
	// job (it would refuse the query with an error).
	if !Storable(id) {
		return nil, ErrNotFound
	}
	return scanJob(d.sql.QueryRowContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.tenant_id = ? AND j.id = ?`, tenantID, id))
}

// JobFilter narrows Jobs.
// VerdictProblem is the JobFilter.Verdict of the checks that need
// someone: invalid or rejected (the verdicts that assign a check by its
// seller and that the reminder of checks assigned to nobody lists).
const VerdictProblem = "problem"

type JobFilter struct {
	// Mode, State and Verdict, if not empty, must match; the Verdict
	// VerdictProblem matches both invalid and reject.
	Mode, State, Verdict string
	// Query, if not empty, must be found (ignoring case) in the invoice
	// number, the seller's or buyer's name or the input's file name.
	Query string
	// Seller, if not empty, is the seller's name (BT-27) exactly as kept
	// (Seller.Name); a job past its expiry has none.
	Seller string
	// Repeat, if RepeatOnly, keeps the repeats (Job.RepeatOf), if
	// RepeatNone the others.
	Repeat string
	// Origin, if not empty, is where the jobs came from: OriginMail,
	// OriginLink, or OriginDirect for the others (API, panel, batches).
	Origin string
	// SameAs, if not empty, is the id of a job: only the checks of its
	// invoice (the same counting key, the job itself included) are
	// listed; none if it has no key or is not the tenant's.
	SameAs string
	// Handled, if HandledOnly, keeps the checks marked as handled, if
	// HandledNone the others.
	Handled string
	// Assignee, if not empty, keeps the checks assigned to the user with
	// this e-mail address, to nobody (AssigneeNone) or to somebody
	// (AssigneeAny).
	Assignee string
	// Before is the cursor of the previous page's last job (JobCursor),
	// or that job's id: the page starts after it. The cursor holds the
	// job's creation time, so it stays good when that job is deleted or
	// leaves the buffer; a bare id of a job that is gone is ErrNotFound.
	Before string
	// Limit is the size of the page.
	Limit int
}

// OriginDirect is the value of JobFilter.Origin for the jobs with no
// origin: sent by the API or uploaded in the panel.
const OriginDirect = "direct"

// Values of JobFilter.Repeat.
const (
	RepeatOnly = "yes"
	RepeatNone = "no"
)

// JobCursor is the cursor of a page that ends with j (JobFilter.Before):
// its id and its creation time in Unix seconds, "<id>.<seconds>". It
// names no tenant: below another tenant it only pages that tenant's own
// jobs.
func JobCursor(j *Job) string { return j.ID + "." + strconv.FormatInt(j.CreatedAt.Unix(), 10) }

// parseJobCursor splits a cursor of JobCursor; ok is false for anything
// else (a bare job id).
func parseJobCursor(s string) (id string, created int64, ok bool) {
	id, secs, found := strings.Cut(s, ".")
	if !found || id == "" {
		return s, 0, false
	}
	created, err := strconv.ParseInt(secs, 10, 64)
	if err != nil || created < 0 {
		return s, 0, false
	}
	return id, created, true
}

// likeEscaper escapes the wildcards of LIKE (with the escape character
// backslash).
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// pastExpiry is the condition of a finished job past its expiry that the
// sweep has not expired yet, or keeps in the buffer for its callback or
// its archive (ExpireJobs): it is not served any more (jobs.Manager.Get),
// so it is listed and counted as expired.
const pastExpiry = `(j.state IN ('done', 'failed') AND j.expires_at <= ?)`

// Jobs lists the jobs of the tenant, newest first. A finished job past
// its expiry is listed as expired (and found by the state filter
// expired, not by done or failed), without its invoice facts.
func (d *DB) Jobs(ctx context.Context, tenantID int64, f JobFilter) ([]*Job, error) {
	now := d.now()
	if !Storable(f.Before) {
		return nil, ErrNotFound
	}
	if !Storable(f.Mode) || !Storable(f.State) || !Storable(f.Verdict) || !Storable(f.Origin) || !Storable(f.Query) || !Storable(f.Seller) || !Storable(f.SameAs) || !Storable(f.Assignee) {
		return nil, nil
	}
	where := []string{"j.tenant_id = ?"}
	args := []any{tenantID}
	if f.Mode != "" {
		where, args = append(where, "j.mode = ?"), append(args, f.Mode)
	}
	switch f.Verdict {
	case "":
	case VerdictProblem:
		where = append(where, "j.verdict IN ('invalid', 'reject')")
	default:
		where, args = append(where, "j.verdict = ?"), append(args, f.Verdict)
	}
	switch f.Origin {
	case "":
	case OriginDirect:
		where = append(where, "j.origin = ''")
	default:
		where, args = append(where, "j.origin = ?"), append(args, f.Origin)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		pat := "%" + likeEscaper.Replace(strings.ToLower(q)) + "%"
		// A job past its expiry is listed without its facts, so it is
		// not found by them either.
		where = append(where, `((j.inv_search LIKE ? ESCAPE '\' AND NOT `+pastExpiry+`) OR LOWER(j.input_name) LIKE ? ESCAPE '\')`)
		args = append(args, pat, now, pat)
	}
	if f.Seller != "" {
		where, args = append(where, "j.inv_seller = ? AND NOT "+pastExpiry), append(args, f.Seller, now)
	}
	switch f.Repeat {
	case RepeatOnly:
		where = append(where, "j.count_key <> '' AND EXISTS (SELECT 1 FROM jobs e WHERE "+earlierSameKey+")")
	case RepeatNone:
		where = append(where, "NOT (j.count_key <> '' AND EXISTS (SELECT 1 FROM jobs e WHERE "+earlierSameKey+"))")
	}
	switch f.Handled {
	case HandledOnly:
		where = append(where, "j.handled_at <> 0")
	case HandledNone:
		where = append(where, "j.handled_at = 0")
	}
	if w, a := assigneeWhere(tenantID, f.Assignee); w != "" {
		where, args = append(where, w), append(args, a...)
	}
	if f.SameAs != "" {
		where = append(where, "j.count_key <> '' AND j.count_key = (SELECT s.count_key FROM jobs s WHERE s.tenant_id = ? AND s.id = ?)")
		args = append(args, tenantID, f.SameAs)
	}
	switch f.State {
	case "":
	case StateExpired:
		where, args = append(where, "(j.state = ? OR "+pastExpiry+")"), append(args, f.State, now)
	default:
		where, args = append(where, "j.state = ? AND NOT "+pastExpiry), append(args, f.State, now)
	}
	if f.Before != "" {
		id, created, ok := parseJobCursor(f.Before)
		if !ok {
			err := d.sql.QueryRowContext(ctx, `SELECT created_at FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, f.Before).Scan(&created)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrNotFound
			}
			if err != nil {
				return nil, err
			}
		}
		where = append(where, "(j.created_at < ? OR (j.created_at = ? AND j.id < ?))")
		args = append(args, created, created, id)
	}
	args = append(args, f.Limit)
	rows, err := d.sql.QueryContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE `+strings.Join(where, " AND ")+
		` ORDER BY j.created_at DESC, j.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	js, err := collectJobs(rows)
	for _, j := range js {
		if (j.State == StateDone || j.State == StateFailed) && j.ExpiresAt.Unix() <= now {
			j.State, j.Summary.Invoice = StateExpired, Invoice{}
		}
	}
	return js, err
}

func collectJobs(rows *sql.Rows) ([]*Job, error) {
	defer rows.Close()
	var js []*Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		js = append(js, j)
	}
	return js, rows.Err()
}

// StartJob moves a queued or running job (a restart) to running and counts
// the attempt. It returns ErrNotFound if the job is gone or in another
// state.
func (d *DB) StartJob(ctx context.Context, tenantID int64, id string) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE jobs SET state = 'running', started_at = ?, attempts = attempts + 1
		WHERE tenant_id = ? AND id = ? AND state IN ('queued', 'running')`, d.now(), tenantID, id)
	return affected(res, err)
}

// RequeueJob moves a running job back to queued, to wait for a healthy
// worker; no process claims it before notBefore (rounded up to the
// second; zero: at once). Its start counts as an attempt only if counted
// (the check may have begun on a worker that failed); otherwise the check
// did not begin. owner, if not empty, must still hold the job's lease
// (ClaimJob): ErrLeaseLost if the job is another's or finished meanwhile.
// ErrNotFound: the job was deleted or expired meanwhile.
func (d *DB) RequeueJob(ctx context.Context, tenantID int64, id, owner string, counted bool, notBefore time.Time) error {
	undo := 1
	if counted {
		undo = 0
	}
	var nb int64
	if !notBefore.IsZero() {
		nb = (notBefore.UnixNano() + int64(time.Second) - 1) / int64(time.Second)
	}
	return d.tx(ctx, func(tx *dbTx) error {
		q := `UPDATE jobs SET state = 'queued', started_at = NULL, attempts = CASE WHEN attempts > ? THEN attempts - ? ELSE 0 END,
		lease_owner = '', lease_until = ? WHERE tenant_id = ? AND id = ? AND state = 'running'`
		args := []any{undo, undo, nb, tenantID, id}
		if owner != "" {
			q += ` AND lease_owner = ?`
			args = append(args, owner)
		}
		res, err := tx.ExecContext(ctx, q, args...)
		return fenced(ctx, tx, tenantID, id, owner, res, err)
	})
}

// ErrLeaseLost is returned when a job's lease holder records its end or
// queues it again, but the job is no longer running under its lease: the
// lease ran out and another process took the job (or finished it). The
// job and its files are the other process's; the caller drops its result.
var ErrLeaseLost = errors.New("job lease lost")

// fenced turns the result of an update of a running job by owner into
// nil, ErrNotFound (the job is gone or expired) or, with an owner,
// ErrLeaseLost (the job is still there, but not running under owner).
func fenced(ctx context.Context, tx *dbTx, tenantID int64, id, owner string, res sql.Result, err error) error {
	err = affected(res, err)
	if !errors.Is(err, ErrNotFound) || owner == "" {
		return err
	}
	var state string
	switch err := tx.QueryRowContext(ctx, `SELECT state FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, id).Scan(&state); {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return err
	case state == StateExpired:
		return ErrNotFound
	}
	return ErrLeaseLost
}

// FinishJob moves a running job to done (err empty, with the summary) or
// failed (with err), and sets its expiry; a callback job gets its pending
// delivery. owner, if not empty, must still hold the job's lease
// (ClaimJob): ErrLeaseLost if the job is another's or finished meanwhile,
// so a gateway whose lease ran out does not record a second end (and a
// second callback) of a job another gateway took. ErrNotFound: the job
// was deleted or expired meanwhile.
func (d *DB) FinishJob(ctx context.Context, tenantID int64, id, owner string, s Summary, errText string, expires time.Time) error {
	state := StateDone
	if errText != "" {
		state = StateFailed
	}
	valid, dur := summaryArgs(s)
	return d.tx(ctx, func(tx *dbTx) error {
		if err := d.lockBatchOf(ctx, tx, tenantID, id); err != nil {
			return err
		}
		q := `UPDATE jobs SET state = ?, finished_at = ?, expires_at = ?, verdict = ?,
			valid = ?, format = ?, en16931 = ?, cius = ?, duration_ms = ?, error = ?, count_key = ?,
			inv_number = ?, inv_date = ?, inv_type = ?, inv_currency = ?, inv_seller = ?, inv_buyer = ?,
			inv_amount = ?, inv_search = ?, fatal_rules = ?
			WHERE tenant_id = ? AND id = ? AND state = 'running'`
		v := s.Invoice.clean()
		args := []any{state, d.now(), expires.Unix(), s.Verdict, valid, s.Format, s.EN16931, s.CIUS, dur, errText, s.Key,
			v.Number, v.Date, v.Type, v.Currency, v.Seller, v.Buyer, v.Amount, v.search(), cleanRules(s.Rules), tenantID, id}
		if owner != "" {
			q += ` AND lease_owner = ?`
			args = append(args, owner)
		}
		res, err := tx.ExecContext(ctx, q, args...)
		if err := fenced(ctx, tx, tenantID, id, owner, res, err); err != nil {
			return err
		}
		if err := d.tallyJob(ctx, tx, tenantID, id, s, state == StateFailed); err != nil {
			return err
		}
		if err := d.correct(ctx, tx, tenantID, id, state, s); err != nil {
			return err
		}
		if err := d.assignBySeller(ctx, tx, tenantID, id, state, s); err != nil {
			return err
		}
		// A callback job gets its delivery in the same transaction, so a
		// crash cannot lose it; so does a batch whose last file this is.
		if err := d.insertDelivery(ctx, tx, tenantID, id); err != nil {
			return err
		}
		return d.endBatchOf(ctx, tx, tenantID, id)
	})
}

// DeleteJob removes the job's row.
func (d *DB) DeleteJob(ctx context.Context, tenantID int64, id string) error {
	if !Storable(id) {
		return ErrNotFound
	}
	// A batch whose last open file is deleted ends with it.
	return d.tx(ctx, func(tx *dbTx) error {
		if err := d.lockBatchOf(ctx, tx, tenantID, id); err != nil {
			return err
		}
		var batchID string
		if err := tx.QueryRowContext(ctx, `SELECT batch_id FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, id).Scan(&batchID); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, id)
		if err := affected(res, err); err != nil || batchID == "" {
			return err
		}
		return d.insertBatchDelivery(ctx, tx, tenantID, batchID)
	})
}

// OverdueQueuedJobs returns at most limit queued jobs whose expiry has
// passed before they were checked (they waited for a worker, or behind
// a long queue).
func (d *DB) OverdueQueuedJobs(ctx context.Context, limit int) ([]*Job, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.state = 'queued' AND j.expires_at <= ?
		ORDER BY j.expires_at, j.id LIMIT ?`, d.now(), limit)
	if err != nil {
		return nil, err
	}
	return collectJobs(rows)
}

// FailQueuedJob moves a queued job to failed with errText and the new
// expiry; a callback job gets its pending delivery, so its client hears
// of the end. ErrNotFound: the job is no longer queued (a runner took
// it, or it was deleted).
func (d *DB) FailQueuedJob(ctx context.Context, tenantID int64, id, errText string, expires time.Time) error {
	return d.tx(ctx, func(tx *dbTx) error {
		if err := d.lockBatchOf(ctx, tx, tenantID, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE jobs SET state = 'failed', finished_at = ?, expires_at = ?, error = ?
			WHERE tenant_id = ? AND id = ? AND state = 'queued'`, d.now(), expires.Unix(), errText, tenantID, id)
		if err := affected(res, err); err != nil {
			return err
		}
		if err := d.tallyJob(ctx, tx, tenantID, id, Summary{}, true); err != nil {
			return err
		}
		if err := d.insertDelivery(ctx, tx, tenantID, id); err != nil {
			return err
		}
		return d.endBatchOf(ctx, tx, tenantID, id)
	})
}

// expiryDue is the condition of a finished job (done or failed) whose
// expiry has passed and whose files may go. A job waits for its
// callback, and a done job of a tenant with retention on for its archive
// (UnarchivedJobs) while it is younger than the retention: its files are
// what the sweep of the retention copies, and a provider that is down
// must not lose them. Its arguments are the time twice.
const expiryDue = `state IN ('done', 'failed') AND expires_at <= ? AND NOT EXISTS (SELECT 1 FROM callback_deliveries c
		WHERE c.job_id = jobs.id AND c.state = 'pending')
		AND NOT (state = 'done' AND EXISTS (SELECT 1 FROM tenants t WHERE t.id = jobs.tenant_id AND t.retention_days > 0
			AND jobs.finished_at > ? - t.retention_days * 86400)
			AND NOT EXISTS (SELECT 1 FROM archives a WHERE a.tenant_id = jobs.tenant_id AND a.job_id = jobs.id))`

// ExpireJobs moves at most limit finished jobs (done or failed) whose
// expiry has passed to expired, those that expired first, and returns
// them (their files are to be removed); the caller repeats it while it
// returns limit jobs. A batch is one transaction: all jobs at once, as
// after days of downtime, held every job in memory and the write lock
// (and every check) for as long as they took (AG3).
// Queued and running jobs are not expired: a queued one past its expiry
// is failed first (FailQueuedJob), so its client gets an answer, and a
// running one gets a new expiry when it finishes. A job with a pending
// callback delivery is kept until the delivery ends, since the delivery
// sends its report. The jobs manager's sweep uses ExpiringJobs and
// MarkExpired instead, so a job is expired only once its files are gone.
func (d *DB) ExpireJobs(ctx context.Context, limit int) ([]*Job, error) {
	var js []*Job
	err := d.tx(ctx, func(tx *dbTx) error {
		now := d.now()
		rows, err := tx.QueryContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.id IN (SELECT id FROM jobs WHERE `+expiryDue+`
			ORDER BY expires_at, id LIMIT ?)`, now, now, limit)
		if err != nil {
			return err
		}
		if js, err = collectJobs(rows); err != nil {
			return err
		}
		for _, j := range js {
			if _, err := tx.ExecContext(ctx, `UPDATE jobs SET state = 'expired', `+clearFacts+` WHERE id = ?`, j.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return js, err
}

// ExpiringJobs returns at most limit of the jobs ExpireJobs would expire,
// those that expired first (by expiry, then id), after the job after
// (nil: from the first), without changing them: the caller removes their
// files and then marks them expired (MarkExpired). A job whose files
// could not be removed stays as it is (served as expired already, as any
// job past its expiry), so the next sweep tries its files again; the
// caller pages past it with after.
func (d *DB) ExpiringJobs(ctx context.Context, after *Job, limit int) ([]*Job, error) {
	now := d.now()
	q := `SELECT ` + jobCols + jobFrom + `WHERE j.id IN (SELECT id FROM jobs WHERE ` + expiryDue
	args := []any{now, now}
	if after != nil {
		exp := after.ExpiresAt.Unix()
		q += ` AND (expires_at > ? OR (expires_at = ? AND id > ?))`
		args = append(args, exp, exp, after.ID)
	}
	q += ` ORDER BY expires_at, id LIMIT ?) ORDER BY j.expires_at, j.id`
	rows, err := d.sql.QueryContext(ctx, q, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	return collectJobs(rows)
}

// clearFacts empties the invoice facts of an expired job: its invoice
// has left the buffer, and the row is kept only for a while to say so.
const clearFacts = `inv_number = '', inv_date = '', inv_type = '', inv_currency = '', inv_seller = '',
	inv_buyer = '', inv_amount = '', inv_search = '', fatal_rules = ''`

// MarkExpired moves the jobs of ids, finished (done or failed), to
// expired, in one transaction; a job deleted or changed meanwhile is
// left as it is.
func (d *DB) MarkExpired(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return d.tx(ctx, func(tx *dbTx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE jobs SET state = 'expired', `+clearFacts+` WHERE id = ? AND state IN ('done', 'failed')`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// PurgeExpiredJobs deletes the rows of jobs that expired before cutoff,
// limit rows at a time, each batch its own transaction, so a large
// backlog does not hold the write lock for all of it.
func (d *DB) PurgeExpiredJobs(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	var total int64
	for {
		res, err := d.sql.ExecContext(ctx, `DELETE FROM jobs WHERE id IN (SELECT id FROM jobs WHERE state = 'expired' AND expires_at <= ? LIMIT ?)`,
			cutoff.Unix(), limit)
		if err != nil {
			return total, err
		}
		n, err := res.RowsAffected()
		total += n
		if err != nil || n < int64(limit) || ctx.Err() != nil {
			return total, err
		}
	}
}

// JobCounts counts the tenant's buffered jobs (not expired, nor past
// their expiry) by state and, for the done ones, by verdict: keys are
// states, and "verdict:" plus the verdict.
func (d *DB) JobCounts(ctx context.Context, tenantID int64) (map[string]int, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT j.state, j.verdict, count(*) FROM jobs j WHERE j.tenant_id = ? AND j.state <> ?
		AND NOT `+pastExpiry+` GROUP BY j.state, j.verdict`, tenantID, StateExpired, d.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var state, verdict string
		var n int
		if err := rows.Scan(&state, &verdict, &n); err != nil {
			return nil, err
		}
		counts[state] += n
		if state == StateDone && verdict != "" {
			counts["verdict:"+verdict] += n
		}
	}
	return counts, rows.Err()
}

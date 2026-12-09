package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Kinds of the rows of weekly_tally.
const (
	TallyVerdict = "verdict" // name: the verdict, or "failed" for a job that failed
	TallyChannel = "channel" // name: mail, link, batch, or the job's mode
	TallySeller  = "seller"  // name: the seller (BT-27) as written
	TallyRule    = "rule"    // name: a rule of the fatal findings
)

// TallyFailed is the verdict name of a job that failed.
const TallyFailed = "failed"

// WeeklyKeep is how many weeks the tallies are kept.
const WeeklyKeep = 8

// Week is the ISO week of t (UTC), such as "2026-W49".
func Week(t time.Time) string {
	y, w := t.UTC().ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

// WeekStart is the Monday 00:00 UTC that begins the ISO week of t.
func WeekStart(t time.Time) time.Time {
	t = t.UTC()
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	off := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -off)
}

// tallyJob counts the job id, just finished in tx with summary s (failed
// if failed), in the weekly tallies of its tenant.
func (d *DB) tallyJob(ctx context.Context, tx *dbTx, tenantID int64, id string, s Summary, failed bool) error {
	var mode, origin, batch string
	if err := tx.QueryRowContext(ctx, `SELECT mode, origin, batch_id FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, id).
		Scan(&mode, &origin, &batch); err != nil {
		return err
	}
	channel := mode
	switch {
	case origin == OriginMail || origin == OriginLink:
		channel = origin
	case batch != "":
		channel = "batch"
	}
	verdict, problem := s.Verdict, 0
	if failed {
		verdict = TallyFailed
	}
	if verdict == "invalid" || verdict == "reject" {
		problem = 1
	}
	if verdict == "" {
		verdict = "unknown"
	}
	rows := [][2]string{{TallyVerdict, verdict}, {TallyChannel, channel}}
	if !failed {
		if seller := s.Invoice.clean().Seller; seller != "" {
			rows = append(rows, [2]string{TallySeller, seller})
		}
		for _, r := range strings.Fields(cleanRules(s.Rules)) {
			rows = append(rows, [2]string{TallyRule, r})
		}
	}
	week := Week(d.Now())
	for _, r := range rows {
		if _, err := tx.ExecContext(ctx, `INSERT INTO weekly_tally (tenant_id, week, kind, name, checks, problems) VALUES (?, ?, ?, ?, 1, ?)
			ON CONFLICT (tenant_id, week, kind, name) DO UPDATE SET checks = weekly_tally.checks + 1, problems = weekly_tally.problems + ?`,
			tenantID, week, r[0], r[1], problem, problem); err != nil {
			return err
		}
	}
	return nil
}

// TallyRow is a name of a kind in a week's tally: the jobs that finished
// with it, and of those the invalid or rejected ones.
type TallyRow struct {
	Name             string
	Checks, Problems int
}

// Tally is what a tenant's jobs that finished in a week came to.
type Tally struct {
	Week string
	// Verdicts and Channels hold every name, the most checks first;
	// Sellers the most problems first (then checks); Rules the most
	// checks first. Ties go by name.
	Verdicts, Channels, Sellers, Rules []TallyRow
	// Jobs is the number of jobs counted (the sum of Verdicts).
	Jobs int
	// SellerCount is the number of sellers, of which Sellers may hold
	// fewer.
	SellerCount int
}

// WeeklyTally returns the tally of the tenant's week, with at most top
// sellers and rules (0: all).
func (d *DB) WeeklyTally(ctx context.Context, tenantID int64, week string, top int) (*Tally, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT kind, name, checks, problems FROM weekly_tally WHERE tenant_id = ? AND week = ?`, tenantID, week)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	t := &Tally{Week: week}
	for rows.Next() {
		var kind string
		var r TallyRow
		if err := rows.Scan(&kind, &r.Name, &r.Checks, &r.Problems); err != nil {
			return nil, err
		}
		switch kind {
		case TallyVerdict:
			t.Verdicts = append(t.Verdicts, r)
			t.Jobs += r.Checks
		case TallyChannel:
			t.Channels = append(t.Channels, r)
		case TallySeller:
			t.Sellers = append(t.Sellers, r)
		case TallyRule:
			t.Rules = append(t.Rules, r)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	byChecks := func(a, b TallyRow) int {
		return cmp.Or(cmp.Compare(b.Checks, a.Checks), strings.Compare(a.Name, b.Name))
	}
	slices.SortFunc(t.Verdicts, byChecks)
	slices.SortFunc(t.Channels, byChecks)
	slices.SortFunc(t.Rules, byChecks)
	slices.SortFunc(t.Sellers, func(a, b TallyRow) int {
		return cmp.Or(cmp.Compare(b.Problems, a.Problems), byChecks(a, b))
	})
	t.SellerCount = len(t.Sellers)
	if top > 0 {
		t.Sellers = t.Sellers[:min(top, len(t.Sellers))]
		t.Rules = t.Rules[:min(top, len(t.Rules))]
	}
	return t, nil
}

// PurgeWeeklyBefore deletes the tallies of weeks before the week of t.
func (d *DB) PurgeWeeklyBefore(ctx context.Context, t time.Time) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM weekly_tally WHERE week < ?`, Week(t))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

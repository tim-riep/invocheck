package measure

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Dimensions a statistics query may group by. At most one of day, week
// and month is allowed.
const (
	ByTenant  = "tenant"
	ByMode    = "mode"
	ByVerdict = "verdict"
	ByDay     = "day"
	ByWeek    = "week"
	ByMonth   = "month"
)

// Query selects and groups the daily rollups.
type Query struct {
	// From and To are the first and the last day (UTC), inclusive; a zero
	// time leaves that end open.
	From, To time.Time
	// TenantID restricts the rows to one tenant; 0 is every tenant.
	TenantID int64
	// Group lists the dimensions; none sums everything up in one row.
	Group []string
}

// ParseGroup reads a comma-separated list of dimensions and checks it.
func ParseGroup(s string) ([]string, error) {
	var g []string
	periods := 0
	seen := map[string]bool{}
	for _, d := range strings.Split(s, ",") {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		switch d {
		case ByTenant, ByMode, ByVerdict:
		case ByDay, ByWeek, ByMonth:
			periods++
		default:
			return nil, fmt.Errorf("group %q: use tenant, mode, verdict, day, week or month", d)
		}
		if seen[d] {
			continue
		}
		seen[d] = true
		g = append(g, d)
	}
	if periods > 1 {
		return nil, fmt.Errorf("group: at most one of day, week and month")
	}
	return g, nil
}

// Row is one group of a statistics query. The fields of the dimensions
// not grouped by are empty.
type Row struct {
	TenantID int64  `json:"tenant,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Verdict  string `json:"verdict,omitempty"`
	// Period is the day (2026-11-04), the ISO week (2026-W45) or the
	// month (2026-11).
	Period string `json:"period,omitempty"`
	// Checks are all checks, Countable those with a key, Uncountable those
	// without; Checks = Countable + Uncountable.
	Checks      int64 `json:"checks"`
	Countable   int64 `json:"countable"`
	Uncountable int64 `json:"uncountable"`
	// Documents are the distinct keys first seen in the group: a document
	// is counted once per tenant, ever, in the group of its first check.
	Documents int64 `json:"documents"`
}

// Source answers statistics queries: the Store in process, or a Client of
// a measurement server.
type Source interface {
	Stats(ctx context.Context, q Query) ([]Row, error)
}

// Stats sums the daily rollups up by q.Group. Rows are ordered by period,
// tenant, mode and verdict.
func (s *Store) Stats(ctx context.Context, q Query) ([]Row, error) {
	where, args := []string{"1=1"}, []any{}
	if !q.From.IsZero() {
		where = append(where, "day >= ?")
		args = append(args, q.From.UTC().Format(time.DateOnly))
	}
	if !q.To.IsZero() {
		where = append(where, "day <= ?")
		args = append(args, q.To.UTC().Format(time.DateOnly))
	}
	if q.TenantID != 0 {
		where = append(where, "tenant_id = ?")
		args = append(args, q.TenantID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT tenant_id, day, mode, verdict, checks, documents, uncountable FROM daily WHERE `+
		strings.Join(where, " AND "), args...)
	if err != nil {
		return nil, fmt.Errorf("measure: %w", err)
	}
	defer rows.Close()
	has := map[string]bool{}
	for _, g := range q.Group {
		has[g] = true
	}
	groups := map[Row]*Row{}
	for rows.Next() {
		var (
			r   Row
			day string
		)
		if err := rows.Scan(&r.TenantID, &day, &r.Mode, &r.Verdict, &r.Checks, &r.Documents, &r.Uncountable); err != nil {
			return nil, fmt.Errorf("measure: %w", err)
		}
		k := Row{}
		if has[ByTenant] {
			k.TenantID = r.TenantID
		}
		if has[ByMode] {
			k.Mode = r.Mode
		}
		if has[ByVerdict] {
			k.Verdict = r.Verdict
		}
		switch {
		case has[ByDay]:
			k.Period = day
		case has[ByMonth]:
			k.Period = day[:7]
		case has[ByWeek]:
			t, err := time.Parse(time.DateOnly, day)
			if err != nil {
				return nil, fmt.Errorf("measure: day %q: %w", day, err)
			}
			y, w := t.ISOWeek()
			k.Period = fmt.Sprintf("%04d-W%02d", y, w)
		}
		g := groups[k]
		if g == nil {
			c := k
			g = &c
			groups[k] = g
		}
		g.Checks += r.Checks
		g.Documents += r.Documents
		g.Uncountable += r.Uncountable
		g.Countable += r.Checks - r.Uncountable
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("measure: %w", err)
	}
	out := make([]Row, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Period != b.Period {
			return a.Period < b.Period
		}
		if a.TenantID != b.TenantID {
			return a.TenantID < b.TenantID
		}
		if a.Mode != b.Mode {
			return a.Mode < b.Mode
		}
		return a.Verdict < b.Verdict
	})
	return out, nil
}

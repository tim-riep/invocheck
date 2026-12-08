package store

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
)

// Seller is what the buffer holds of the checks of one seller's
// invoices (by its name, BT-27, as written).
type Seller struct {
	Name string
	// Checks is the number of done checks; Valid, Invalid, Reject and
	// Unchecked count them by verdict.
	Checks, Valid, Invalid, Reject, Unchecked int
	// Last is the creation time of its newest check.
	Last time.Time
}

// Problems is the number of its checks that found the invoice invalid
// or rejected it.
func (s Seller) Problems() int { return s.Invalid + s.Reject }

// ProblemShare is Problems in percent of Checks, rounded down.
func (s Seller) ProblemShare() int {
	if s.Checks == 0 {
		return 0
	}
	return s.Problems() * 100 / s.Checks
}

// Orders of Sellers.
const (
	SellerByProblems = "problems"
	SellerByChecks   = "checks"
	SellerByName     = "name"
	SellerByLast     = "last"
)

// SellerOrders are the orders Sellers takes.
var SellerOrders = []string{SellerByProblems, SellerByChecks, SellerByLast, SellerByName}

// SellerFilter narrows Sellers.
type SellerFilter struct {
	// Query, if not empty, must be found in the seller's name, ignoring
	// case.
	Query string
	// Order is one of SellerOrders; empty is SellerByProblems.
	Order string
	// Limit is the most sellers returned; 0 is all.
	Limit int
}

// Sellers groups the tenant's done checks in the buffer by the seller
// named in the invoice (jobs past their expiry and checks without a
// seller left out) and returns the groups that match f, in its order,
// with the number of all groups that match. SellerByProblems puts the
// most invalid or rejected invoices first, then the most checks;
// SellerByChecks the most checks first; SellerByLast the newest check
// first; SellerByName sorts by name. Ties go by name.
func (d *DB) Sellers(ctx context.Context, tenantID int64, f SellerFilter) ([]Seller, int, error) {
	if !Storable(f.Query) {
		return nil, 0, nil
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT inv_seller, COUNT(*),
		SUM(CASE WHEN verdict = 'valid' THEN 1 ELSE 0 END),
		SUM(CASE WHEN verdict = 'invalid' THEN 1 ELSE 0 END),
		SUM(CASE WHEN verdict = 'reject' THEN 1 ELSE 0 END),
		SUM(CASE WHEN verdict = 'unchecked' THEN 1 ELSE 0 END),
		MAX(created_at)
		FROM jobs WHERE tenant_id = ? AND inv_seller <> '' AND state = 'done' AND expires_at > ?
		GROUP BY inv_seller`, tenantID, d.now())
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	q := strings.ToLower(strings.TrimSpace(f.Query))
	var ss []Seller
	for rows.Next() {
		var s Seller
		var last int64
		if err := rows.Scan(&s.Name, &s.Checks, &s.Valid, &s.Invalid, &s.Reject, &s.Unchecked, &last); err != nil {
			return nil, 0, err
		}
		if q != "" && !strings.Contains(strings.ToLower(s.Name), q) {
			continue
		}
		s.Last = time.Unix(last, 0).UTC()
		ss = append(ss, s)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	slices.SortFunc(ss, func(a, b Seller) int {
		var c int
		switch f.Order {
		case SellerByChecks:
			c = cmp.Compare(b.Checks, a.Checks)
		case SellerByLast:
			c = b.Last.Compare(a.Last)
		case SellerByName:
		default:
			c = cmp.Or(cmp.Compare(b.Problems(), a.Problems()), cmp.Compare(b.Checks, a.Checks))
		}
		return cmp.Or(c, strings.Compare(a.Name, b.Name))
	})
	total := len(ss)
	if f.Limit > 0 && len(ss) > f.Limit {
		ss = ss[:f.Limit]
	}
	return ss, total, nil
}

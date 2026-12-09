package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Sellers groups a tenant's done checks in the buffer by seller, counts
// them by verdict, leaves out other tenants, jobs that are not done, past
// their expiry or without a seller, searches ignoring case beyond ASCII,
// sorts in each order and cuts to the limit; Jobs finds a seller's
// checks by its exact name.
func TestSellers(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	other, _ := d.CreateTenant(ctx, "other", "Other")
	n := 0
	add := func(tenant int64, state, seller, verdict string, age, ttl time.Duration, rules ...string) {
		t.Helper()
		n++
		d.Now = func() time.Time { return now.Add(-age) }
		j := &Job{ID: fmt.Sprintf("%026d", n), TenantID: tenant, Mode: ModeSync, State: state,
			ExpiresAt: now.Add(ttl), Summary: Summary{Verdict: verdict, Invoice: Invoice{Seller: seller, Number: "x"}, Rules: rules}}
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		d.Now = func() time.Time { return now }
	}
	h := time.Hour
	add(tn.ID, StateDone, "Müller GmbH", "invalid", 5*h, h, "BR-DE-15", "BR-CO-10", "BR-DE-15", "", "BR 1")
	add(tn.ID, StateDone, "Müller GmbH", "reject", 4*h, h, "schema", "BR-DE-15")
	add(tn.ID, StateDone, "Müller GmbH", "valid", 3*h, h)
	add(tn.ID, StateDone, "Alpha AG", "valid", 1*h, h)
	add(tn.ID, StateDone, "Alpha AG", "valid", 2*h, h)
	add(tn.ID, StateDone, "Alpha AG", "unchecked", 2*h, h)
	add(tn.ID, StateDone, "Beta SA", "invalid", 6*h, h)
	add(tn.ID, StateDone, "Beta SA", "invalid", 7*h, -h, "BR-1") // past its expiry
	add(tn.ID, StateDone, "Gone Ltd", "invalid", 7*h, -h)
	add(tn.ID, StateQueued, "Queued Ltd", "", 0, h)
	add(tn.ID, StateDone, "", "invalid", 0, h)
	add(other.ID, StateDone, "Müller GmbH", "invalid", 0, h, "BR-DE-15")

	names := func(f SellerFilter) ([]string, int) {
		t.Helper()
		ss, total, err := d.Sellers(ctx, tn.ID, f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range ss {
			out = append(out, s.Name)
		}
		return out, total
	}
	for _, c := range []struct {
		f     SellerFilter
		want  string
		total int
	}{
		{SellerFilter{}, "[Müller GmbH Beta SA Alpha AG]", 3},
		{SellerFilter{Order: SellerByChecks}, "[Alpha AG Müller GmbH Beta SA]", 3},
		{SellerFilter{Order: SellerByLast}, "[Alpha AG Müller GmbH Beta SA]", 3},
		{SellerFilter{Order: SellerByName}, "[Alpha AG Beta SA Müller GmbH]", 3},
		{SellerFilter{Order: SellerByName, Limit: 2}, "[Alpha AG Beta SA]", 3},
		{SellerFilter{Query: " MÜLLER "}, "[Müller GmbH]", 1},
		{SellerFilter{Query: "a"}, "[Beta SA Alpha AG]", 2},
		{SellerFilter{Query: "nobody"}, "[]", 0},
	} {
		got, total := names(c.f)
		if fmt.Sprint(got) != c.want || total != c.total {
			t.Errorf("%+v: %v (%d), want %s (%d)", c.f, got, total, c.want, c.total)
		}
	}
	ss, _, err := d.Sellers(ctx, tn.ID, SellerFilter{Query: "müller"})
	if err != nil {
		t.Fatal(err)
	}
	m := ss[0]
	if m.Checks != 3 || m.Valid != 1 || m.Invalid != 1 || m.Reject != 1 || m.Unchecked != 0 || m.Problems() != 2 ||
		m.ProblemShare() != 66 || !m.Last.Equal(now.Add(-3*h)) {
		t.Errorf("Müller %+v", m)
	}
	// Each rule once a job, the most checks first, cut to TopRules.
	if fmt.Sprint(m.Rules) != "[{BR-DE-15 2} {BR-CO-10 1} {BR_1 1}]" {
		t.Errorf("Müller's rules %v", m.Rules)
	}
	if ss, _, _ := d.Sellers(ctx, tn.ID, SellerFilter{Query: "beta"}); len(ss) != 1 || ss[0].Rules != nil {
		t.Errorf("Beta's rules (past expiry): %+v", ss)
	}
	ss, _, _ = d.Sellers(ctx, tn.ID, SellerFilter{Query: "alpha"})
	if a := ss[0]; a.Checks != 3 || a.Valid != 2 || a.Unchecked != 1 || a.ProblemShare() != 0 {
		t.Errorf("Alpha %+v", a)
	}

	jobsOf := func(seller string) int {
		t.Helper()
		js, err := d.Jobs(ctx, tn.ID, JobFilter{Seller: seller, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		return len(js)
	}
	if n := jobsOf("Müller GmbH"); n != 3 {
		t.Errorf("jobs of Müller GmbH: %d, want 3", n)
	}
	if n := jobsOf("müller gmbh"); n != 0 {
		t.Errorf("jobs of müller gmbh: %d, want 0 (exact)", n)
	}
	if n := jobsOf("Beta SA"); n != 1 {
		t.Errorf("jobs of Beta SA: %d, want 1 (one past its expiry)", n)
	}
	if n := jobsOf("Gone Ltd"); n != 0 {
		t.Errorf("jobs of Gone Ltd: %d", n)
	}

	// More sellers than are read by name: the rules of all are read in
	// one pass.
	many, _ := d.CreateTenant(ctx, "many", "")
	for i := range maxSellerNames + 1 {
		add(many.ID, StateDone, fmt.Sprintf("Seller %03d", i), "invalid", h, h, fmt.Sprintf("BR-%d", i))
	}
	for _, limit := range []int{3, 0} {
		ss, total, err := d.Sellers(ctx, many.ID, SellerFilter{Order: SellerByName, Limit: limit})
		if err != nil || total != maxSellerNames+1 {
			t.Fatalf("many sellers: %d %v", total, err)
		}
		for i, s := range ss {
			if want := fmt.Sprintf("[{BR-%d 1}]", i); fmt.Sprint(s.Rules) != want {
				t.Errorf("limit %d: rules of %s: %v, want %s", limit, s.Name, s.Rules, want)
			}
		}
	}
}

func TestCleanRules(t *testing.T) {
	long := strings.Repeat("R", 70)
	for _, c := range []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"", "b", "a", "b"}, "a b"},
		{[]string{"BR 1\t2", long}, "BR_1_2 " + long[:64]},
		{[]string{"k", "j", "i", "h", "g", "f", "e", "d", "c", "b", "a"}, "a b c d e f g h i j"},
	} {
		if got := cleanRules(c.in); got != c.want {
			t.Errorf("cleanRules(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

package store

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// A check of an invoice the tenant checked before is a repeat of the
// first check (by creation time, then id), also when that one expired;
// other tenants, other keys and checks without a key are not; the list
// filters the repeats, the others and the checks of one invoice;
// EarlierValid finds the first earlier valid check; deleting the first
// makes the second the first.
func TestRepeats(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	other, _ := d.CreateTenant(ctx, "other", "Other")
	add := func(tenant int64, id, key, verdict string, age time.Duration, state string) {
		t.Helper()
		d.Now = func() time.Time { return now.Add(-age) }
		j := &Job{ID: id, TenantID: tenant, Mode: ModePoll, State: state, ExpiresAt: now.Add(time.Hour),
			Summary: Summary{Verdict: verdict, Key: key, Invoice: Invoice{Number: "R-1"}}}
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	h := time.Hour
	add(tn.ID, "a1", "k1", "invalid", 5*h, StateDone)
	add(tn.ID, "a2", "k1", "valid", 4*h, StateDone)
	add(tn.ID, "a4", "k1", "valid", 3*h, StateDone)
	add(tn.ID, "a3", "k1", "valid", 3*h, StateDone) // same second as a4, smaller id
	add(tn.ID, "b1", "k2", "valid", 2*h, StateDone)
	add(tn.ID, "n1", "", "unchecked", 2*h, StateDone)
	add(tn.ID, "n2", "", "unchecked", 1*h, StateDone)
	add(other.ID, "o1", "k2", "valid", 9*h, StateDone)
	d.Now = func() time.Time { return now }

	repeatOf := func(id string) string {
		t.Helper()
		j, err := d.Job(ctx, tn.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		return j.RepeatOf
	}
	for id, want := range map[string]string{"a1": "", "a2": "a1", "a3": "a1", "a4": "a1", "b1": "", "n1": "", "n2": ""} {
		if got := repeatOf(id); got != want {
			t.Errorf("%s: repeat of %q, want %q", id, got, want)
		}
	}
	list := func(f JobFilter) string {
		t.Helper()
		f.Limit = 50
		js, err := d.Jobs(ctx, tn.ID, f)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, j := range js {
			ids = append(ids, j.ID+":"+j.RepeatOf)
		}
		return fmt.Sprint(ids)
	}
	for _, c := range []struct {
		f    JobFilter
		want string
	}{
		{JobFilter{Repeat: RepeatOnly}, "[a4:a1 a3:a1 a2:a1]"},
		{JobFilter{Repeat: RepeatNone}, "[n2: n1: b1: a1:]"},
		{JobFilter{SameAs: "a3"}, "[a4:a1 a3:a1 a2:a1 a1:]"},
		{JobFilter{SameAs: "a3", Repeat: RepeatNone}, "[a1:]"},
		{JobFilter{SameAs: "b1"}, "[b1:]"},
		{JobFilter{SameAs: "n1"}, "[]"},
		{JobFilter{SameAs: "o1"}, "[]"}, // another tenant's
		{JobFilter{SameAs: "nope"}, "[]"},
	} {
		if got := list(c.f); got != c.want {
			t.Errorf("%+v: %s, want %s", c.f, got, c.want)
		}
	}

	earlier := func(id string) string {
		t.Helper()
		j, err := d.Job(ctx, tn.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		v, err := d.EarlierValid(ctx, j, "")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for id, want := range map[string]string{"a1": "", "a2": "", "a3": "a2", "a4": "a2", "b1": "", "n1": ""} {
		if got := earlier(id); got != want {
			t.Errorf("earlier valid of %s: %q, want %q", id, got, want)
		}
	}

	// Of an origin: a2 is no mail check, a4 is.
	if _, err := d.sql.ExecContext(ctx, `UPDATE jobs SET origin = 'mail' WHERE id IN ('a3', 'a4')`); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"a3": "", "a4": "a3"} {
		j, _ := d.Job(ctx, tn.ID, id)
		if got, err := d.EarlierValid(ctx, j, OriginMail); err != nil || got != want {
			t.Errorf("earlier valid mail check of %s: %q %v, want %q", id, got, err, want)
		}
	}

	// An expired first check still counts; a deleted one does not.
	if _, err := d.sql.ExecContext(ctx, `UPDATE jobs SET state = 'expired' WHERE id IN ('a1', 'a2')`); err != nil {
		t.Fatal(err)
	}
	if got := repeatOf("a3"); got != "a1" {
		t.Errorf("after expiry: repeat of %q, want a1", got)
	}
	if got := earlier("a3"); got != "a2" {
		t.Errorf("after expiry: earlier valid %q, want a2", got)
	}
	if err := d.DeleteJob(ctx, tn.ID, "a1"); err != nil {
		t.Fatal(err)
	}
	if got := repeatOf("a3"); got != "a2" {
		t.Errorf("after delete: repeat of %q, want a2", got)
	}
	if got := repeatOf("a2"); got != "" {
		t.Errorf("after delete: a2 repeat of %q, want none", got)
	}
}

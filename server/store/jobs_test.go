package store

import (
	"context"
	"testing"
	"time"
)

// A finished job past its expiry, which the sweep has not expired yet or
// keeps for its archive or callback, is not served (jobs.Manager.Get
// answers expired): the list shows it as expired, the state filters
// done and failed leave it out, expired finds it, and the counts of the
// buffer leave it out.
func TestJobsPastExpiryAreListedAsExpired(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	mk := func(id, state string, exp time.Duration) {
		j := &Job{ID: id, TenantID: tn.ID, Mode: ModePoll, State: state, ExpiresAt: now.Add(exp)}
		if state == StateDone {
			j.Summary.Verdict = "valid"
		}
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	mk("aaaaaaaaaaaaaaaaaaaaaaaaaa", StateDone, -time.Minute) // past expiry
	mk("bbbbbbbbbbbbbbbbbbbbbbbbbb", StateDone, time.Hour)
	mk("cccccccccccccccccccccccccc", StateQueued, -time.Minute) // not finished: not expired by its date
	states := func(f JobFilter) map[string]string {
		t.Helper()
		f.Limit = 10
		js, err := d.Jobs(ctx, tn.ID, f)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, j := range js {
			m[j.ID[:1]] = j.State
		}
		return m
	}
	if got := states(JobFilter{}); got["a"] != StateExpired || got["b"] != StateDone || got["c"] != StateQueued {
		t.Errorf("all: %v", got)
	}
	if got := states(JobFilter{State: StateDone}); len(got) != 1 || got["b"] != StateDone {
		t.Errorf("done: %v", got)
	}
	if got := states(JobFilter{State: StateExpired}); len(got) != 1 || got["a"] != StateExpired {
		t.Errorf("expired: %v", got)
	}
	if got := states(JobFilter{Verdict: "valid"}); len(got) != 2 || got["a"] != StateExpired || got["b"] != StateDone {
		t.Errorf("verdict valid: %v", got)
	}
	if got := states(JobFilter{Verdict: "valid", State: StateDone, Mode: ModePoll}); len(got) != 1 || got["b"] != StateDone {
		t.Errorf("verdict valid, done, poll: %v", got)
	}
	if got := states(JobFilter{Verdict: "invalid"}); len(got) != 0 {
		t.Errorf("verdict invalid: %v", got)
	}
	counts, err := d.JobCounts(ctx, tn.ID)
	if err != nil || counts[StateDone] != 1 || counts["verdict:valid"] != 1 || counts[StateQueued] != 1 {
		t.Errorf("counts %v %v", counts, err)
	}
}

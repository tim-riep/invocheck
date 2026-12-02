package store

import (
	"context"
	"slices"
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

// ExpiringJobs pages through the jobs ExpireJobs would expire, in the
// order of their expiry, without changing them; MarkExpired expires the
// finished ones of a list and leaves a job changed meanwhile.
func TestExpiringJobsAndMarkExpired(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	ids := []string{"eeeeeeeeeeeeeeeeeeeeeeeeee", "dddddddddddddddddddddddddd", "cccccccccccccccccccccccccc", "bbbbbbbbbbbbbbbbbbbbbbbbbb", "aaaaaaaaaaaaaaaaaaaaaaaaaa"}
	for i, id := range ids { // e expired first, a last; d and c at once
		exp := now.Add(time.Duration(i-10) * time.Minute)
		if i == 2 {
			exp = now.Add(-9 * time.Minute)
		}
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: tn.ID, Mode: ModePoll, State: StateDone, ExpiresAt: exp}); err != nil {
			t.Fatal(err)
		}
	}
	// One not yet due, one queued: neither is listed.
	for _, j := range []*Job{
		{ID: "ffffffffffffffffffffffffff", TenantID: tn.ID, Mode: ModePoll, State: StateDone, ExpiresAt: now.Add(time.Minute)},
		{ID: "gggggggggggggggggggggggggg", TenantID: tn.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(-time.Hour)},
	} {
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	var after *Job
	for {
		js, err := d.ExpiringJobs(ctx, after, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range js {
			got = append(got, j.ID)
		}
		if len(js) < 2 {
			break
		}
		after = js[len(js)-1]
	}
	// By expiry, then id: e, then c and d (the same expiry), b, a.
	want := []string{ids[0], ids[2], ids[1], ids[3], ids[4]}
	if !slices.Equal(got, want) {
		t.Fatalf("pages %v, want %v", got, want)
	}
	// Nothing was changed.
	if js, _ := d.ExpiringJobs(ctx, nil, 10); len(js) != 5 {
		t.Fatalf("%d jobs due after the listing, want 5", len(js))
	}
	// A job deleted meanwhile, and one of an unknown id, are no error.
	if err := d.DeleteJob(ctx, tn.ID, ids[3]); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkExpired(ctx, []string{ids[0], ids[3], "hhhhhhhhhhhhhhhhhhhhhhhhhh"}); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkExpired(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if j, err := d.Job(ctx, tn.ID, ids[0]); err != nil || j.State != StateExpired {
		t.Errorf("marked job: %+v %v, want expired", j, err)
	}
	if js, _ := d.ExpiringJobs(ctx, nil, 10); len(js) != 3 {
		t.Errorf("%d jobs due after the mark, want 3", len(js))
	}
	// A queued job is not marked.
	if err := d.MarkExpired(ctx, []string{"gggggggggggggggggggggggggg"}); err != nil {
		t.Fatal(err)
	}
	if j, _ := d.Job(ctx, tn.ID, "gggggggggggggggggggggggggg"); j.State != StateQueued {
		t.Errorf("queued job after a mark: %s", j.State)
	}
}

// ExpireJobs takes at most its limit, those that expired first, and
// PurgeExpiredJobs deletes batch by batch until none is left (AG3).
func TestExpireAndPurgeInBatches(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	ids := []string{"eeeeeeeeeeeeeeeeeeeeeeeeee", "dddddddddddddddddddddddddd", "cccccccccccccccccccccccccc", "bbbbbbbbbbbbbbbbbbbbbbbbbb", "aaaaaaaaaaaaaaaaaaaaaaaaaa"}
	for i, id := range ids { // e expired first, a last
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: tn.ID, Mode: ModePoll, State: StateDone, ExpiresAt: now.Add(time.Duration(i-10) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	// The batches by expiry: {e, d}, {c, b}, {a}.
	for _, want := range [][]string{{ids[1], ids[0]}, {ids[3], ids[2]}, {ids[4]}} {
		js, err := d.ExpireJobs(ctx, 2)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, j := range js {
			got = append(got, j.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("batch %v, want %v", got, want)
		}
	}
	if js, err := d.ExpireJobs(ctx, 2); err != nil || len(js) != 0 {
		t.Errorf("a fourth batch: %v %v", js, err)
	}
	n, err := d.PurgeExpiredJobs(ctx, now, 2)
	if err != nil || n != 5 {
		t.Errorf("purged %d %v, want 5", n, err)
	}
}

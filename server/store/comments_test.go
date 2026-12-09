package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Comments are added to a tenant's check, listed oldest first, bounded,
// shown in its history, kept from other tenants and deleted with the
// check.
func TestComments(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	for _, id := range []string{"a1", "a2"} {
		j := &Job{ID: id, TenantID: acme.ID, Mode: ModePoll, State: StateDone, CreatedAt: now.Add(-time.Minute),
			FinishedAt: &now, ExpiresAt: now.Add(time.Hour), Summary: Summary{Verdict: "invalid"}}
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	c, err := d.AddComment(ctx, acme.ID, "a1", "c1", "ann@acme.test", "  asked the supplier\nfor a credit note  ")
	if err != nil {
		t.Fatal(err)
	}
	if c.Body != "asked the supplier\nfor a credit note" || c.Author != "ann@acme.test" || !c.At.Equal(now) {
		t.Errorf("comment %+v", c)
	}
	now = now.Add(time.Second)
	if _, err := d.AddComment(ctx, acme.ID, "a1", "c2", "api key erp (id 1)", "credit note received"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("x", MaxCommentBody+1), "a\x00b", "\xff"} {
		if _, err := d.AddComment(ctx, acme.ID, "a1", "cx", "ann@acme.test", bad); !errors.Is(err, ErrBadComment) {
			t.Errorf("comment %q: %v, want ErrBadComment", bad, err)
		}
	}
	if _, err := d.AddComment(ctx, beta.ID, "a1", "cb", "eve@beta.test", "beta's"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another tenant's check: %v", err)
	}
	if _, err := d.AddComment(ctx, acme.ID, "zz", "cz", "ann@acme.test", "no check"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no check: %v", err)
	}
	cs, err := d.Comments(ctx, acme.ID, "a1")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range cs {
		got = append(got, c.ID+" "+c.Author)
	}
	if want := "[c1 ann@acme.test c2 api key erp (id 1)]"; fmt.Sprint(got) != want {
		t.Errorf("comments %v, want %s", got, want)
	}
	if cs, _ := d.Comments(ctx, beta.ID, "a1"); len(cs) != 0 {
		t.Errorf("beta reads acme's comments: %v", cs)
	}

	// In the history, after the check's own steps.
	j, err := d.Job(ctx, acme.ID, "a1")
	if err != nil {
		t.Fatal(err)
	}
	hs, err := d.JobHistory(ctx, acme.ID, j)
	if err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, h := range hs {
		got = append(got, fmt.Sprintf("%d %s %s %q", h.At.Unix()-1_800_000_000, h.Kind, h.Actor, h.Detail))
	}
	want := []string{`-60 received  "poll"`, `-60 started  ""`, `-60 finished  "invalid"`,
		`0 comment ann@acme.test "asked the supplier\nfor a credit note"`, `1 comment api key erp (id 1) "credit note received"`}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("history\n%q\nwant\n%q", got, want)
	}

	// The export pages through all of the tenant's comments (by time,
	// then id).
	if _, err := d.AddComment(ctx, acme.ID, "a2", "c0", "ann@acme.test", "same second"); err != nil {
		t.Fatal(err)
	}
	var all []string
	var after *Comment
	for {
		page, err := d.CommentsAfter(ctx, acme.ID, after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for _, c := range page {
			all = append(all, c.JobID+"/"+c.ID)
		}
		after = page[len(page)-1]
	}
	if want := "[a1/c1 a2/c0 a1/c2]"; fmt.Sprint(all) != want {
		t.Errorf("export %v, want %s", all, want)
	}

	// The bound per check.
	for i := 3; i <= MaxJobComments; i++ {
		if _, err := d.AddComment(ctx, acme.ID, "a1", fmt.Sprintf("n%d", i), "ann@acme.test", "more"); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := d.AddComment(ctx, acme.ID, "a1", "over", "ann@acme.test", "one too many"); !errors.Is(err, ErrTooManyComments) {
		t.Errorf("over the bound: %v", err)
	}

	// Deleted with the check.
	if err := d.DeleteJob(ctx, acme.ID, "a1"); err != nil {
		t.Fatal(err)
	}
	if cs, _ := d.Comments(ctx, acme.ID, "a1"); len(cs) != 0 {
		t.Errorf("%d comments outlive their check", len(cs))
	}
}

func TestDeleteComment(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	j := &Job{ID: "a1", TenantID: acme.ID, Mode: ModePoll, State: StateDone, CreatedAt: now.Add(-time.Minute),
		FinishedAt: &now, ExpiresAt: now.Add(time.Hour), Summary: Summary{Verdict: "invalid"}}
	if err := d.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"c1", "c2"} {
		if _, err := d.AddComment(ctx, acme.ID, "a1", id, "ann@acme.test", "note "+id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.DeleteComment(ctx, beta.ID, "a1", "c1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant: %v, want ErrNotFound", err)
	}
	if _, err := d.DeleteComment(ctx, acme.ID, "a2", "c1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("other check: %v, want ErrNotFound", err)
	}
	c, err := d.DeleteComment(ctx, acme.ID, "a1", "c1")
	if err != nil || c.Author != "ann@acme.test" || c.Body != "note c1" {
		t.Fatalf("delete: %+v, %v", c, err)
	}
	if _, err := d.DeleteComment(ctx, acme.ID, "a1", "c1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("again: %v, want ErrNotFound", err)
	}
	if _, err := d.Comment(ctx, acme.ID, "a1", "c1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("read deleted: %v", err)
	}
	cs, err := d.Comments(ctx, acme.ID, "a1")
	if err != nil || len(cs) != 1 || cs[0].ID != "c2" {
		t.Fatalf("left: %v, %v", cs, err)
	}
	// A new comment still numbers after the deleted ones.
	if _, err := d.AddComment(ctx, acme.ID, "a1", "c3", "ann@acme.test", "note c3"); err != nil {
		t.Fatal(err)
	}
	hs, err := d.JobHistory(ctx, acme.ID, j)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, h := range hs {
		if h.Kind == HistoryComment {
			ids = append(ids, h.CommentID)
		}
	}
	if strings.Join(ids, ",") != "c2,c3" {
		t.Errorf("history comments %v", ids)
	}
}

package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Text from a client that PostgreSQL cannot hold (a NUL byte, bytes that
// are not UTF-8) is counted, found or refused the same way on both
// databases instead of failing the query: the login limit per user, whose
// key has a NUL, counted nothing across gateways on PostgreSQL (every
// attempt passed), and a login with such an address, a session of a
// browser whose agent was cut in a character, or a job id with %00 in the
// path were internal errors there.
func TestTextPostgreSQLCannotHold(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Unix(1_800_000_000, 0)
	d.Now = func() time.Time { return now }

	for _, key := range []string{"login.user:acme\x00ann@acme.test", "login.user:acme\x00\xffann", "sha256:x"} {
		for i := range 3 {
			ok, _, err := d.TakeRate(ctx, key, time.Minute, 3)
			if err != nil || !ok {
				t.Fatalf("%q, request %d: %v %v", key, i, ok, err)
			}
		}
		if ok, _, err := d.TakeRate(ctx, key, time.Minute, 3); err != nil || ok {
			t.Fatalf("%q, fourth request: %v %v", key, ok, err)
		}
	}
	// Another key with a NUL is counted apart.
	if ok, _, err := d.TakeRate(ctx, "login.user:acme\x00bob@acme.test", time.Minute, 3); err != nil || !ok {
		t.Fatalf("another user: %v %v", ok, err)
	}

	a, _ := d.CreateTenant(ctx, "acme", "")
	if _, err := d.TenantBySlug(ctx, "acme\x00"); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant by a slug with a NUL: %v", err)
	}
	if es, err := d.AuditEvents(ctx, AuditFilter{AllTenants: true, Action: "login\x00"}); err != nil || len(es) != 0 {
		t.Errorf("audit of an action with a NUL: %v %v", es, err)
	}
	// The admin panel's removal of a domain takes it from the path.
	for _, dom := range []string{"acme.test\x00", "acme\xff.test"} {
		if _, err := d.DeleteTenantDomain(ctx, dom); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete the domain %q: %v", dom, err)
		}
	}
	if _, err := d.TenantByKeyPrefix(ctx, "ab\xffcdef"); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant by a key prefix that is not UTF-8: %v", err)
	}
	u, err := d.CreateUser(ctx, a.ID, "ann@acme.test", "x", RoleOwner)
	if err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"ann@acme.test\x00", "ann\xff@acme.test"} {
		if _, err := d.UserByEmail(ctx, a.ID, email); !errors.Is(err, ErrNotFound) {
			t.Errorf("user by %q: %v", email, err)
		}
		if ValidEmail(email) {
			t.Errorf("%q is a valid address", email)
		}
	}

	ua := strings.Repeat("a", 199) + "é" + "\xff"
	s := &Session{ID: "s1", TenantID: a.ID, CSRFToken: "c", ExpiresAt: now.Add(time.Hour), User: *u}
	if err := d.CreateSession(ctx, s, "127.0.0.1", ua); err != nil {
		t.Fatalf("a session of an agent cut in a character: %v", err)
	}

	if err := d.CreateJob(ctx, &Job{ID: "job1", TenantID: a.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"job1\x00", "job1\xff"} {
		if _, err := d.Job(ctx, a.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("job %q: %v", id, err)
		}
		if err := d.DeleteJob(ctx, a.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete %q: %v", id, err)
		}
		if _, err := d.Jobs(ctx, a.ID, JobFilter{Before: id, Limit: 10}); !errors.Is(err, ErrNotFound) {
			t.Errorf("jobs before %q: %v", id, err)
		}
		if js, err := d.Jobs(ctx, a.ID, JobFilter{Mode: id, Limit: 10}); err != nil || len(js) != 0 {
			t.Errorf("jobs of mode %q: %v %v", id, js, err)
		}
	}
	if _, err := d.Job(ctx, a.ID, "job1"); err != nil {
		t.Fatalf("the job: %v", err)
	}
}

// An id from a request's path that PostgreSQL cannot hold (%00, %FF) is
// no such seller contact, submission link or share link, not an
// internal error.
func TestIDsPostgreSQLCannotHold(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	for _, id := range []string{"x\x00y", "\xff"} {
		if _, err := d.SellerContact(ctx, a.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("SellerContact(%q): %v", id, err)
		}
		if _, err := d.DeleteSellerContact(ctx, a.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("DeleteSellerContact(%q): %v", id, err)
		}
		if _, err := d.SubmitLink(ctx, a.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("SubmitLink(%q): %v", id, err)
		}
		if _, err := d.DeleteSubmitLink(ctx, a.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("DeleteSubmitLink(%q): %v", id, err)
		}
		if err := d.SetSubmitLinkForward(ctx, a.ID, id, "a@b.test"); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetSubmitLinkForward(%q): %v", id, err)
		}
		if err := d.DeleteShare(ctx, a.ID, "job1", id); !errors.Is(err, ErrNotFound) {
			t.Errorf("DeleteShare(%q): %v", id, err)
		}
	}
}

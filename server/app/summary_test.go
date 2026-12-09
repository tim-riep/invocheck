package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// GET /summary gives a tenant's week as the weekly summary mail tells it:
// the checks that finished, by verdict, channel,
// seller and rule; the last complete week by default; no other tenant's;
// a bad week is refused.
func TestAPISummary(t *testing.T) {
	f := newServer(t, testConfig(nil), nil)
	f.wait(t, "acme", f.submit(t, "acme", read(t, validCase), ""))
	f.wait(t, "acme", f.submit(t, "acme", read(t, invalidCase), ""))
	f.wait(t, "beta", f.submit(t, "beta", read(t, invalidCase), ""))
	type row struct {
		Name             string
		Checks, Problems int
	}
	type summary struct {
		Week, From, To string
		Checks         int
		Prior          int `json:"checks_week_before"`
		SellerCount    int `json:"seller_count"`
		Verdicts       []row
		Channels       []row
		Sellers, Rules []row
	}
	get := func(slug, query string) summary {
		t.Helper()
		resp, b := f.do(t, "GET", slug, "/api/v1/summary"+query)
		if resp.StatusCode != 200 {
			t.Fatalf("summary %s %s: %s %s", slug, query, resp.Status, b)
		}
		var s summary
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	now := time.Now()
	week := store.Week(now)
	s := get("acme", "?week="+week)
	if s.Week != week || s.From != store.WeekStart(now).Format(time.DateOnly) || s.Checks != 2 || s.Prior != 0 {
		t.Fatalf("acme: %+v", s)
	}
	if len(s.Verdicts) != 2 || len(s.Channels) != 1 || s.Channels[0] != (row{"poll", 2, 1}) {
		t.Errorf("verdicts and channels: %+v", s)
	}
	if s.SellerCount < 1 || len(s.Sellers) != s.SellerCount || len(s.Rules) == 0 || s.Rules[0].Problems != 1 {
		t.Errorf("sellers and rules: %+v", s)
	}
	if b := get("beta", "?week="+week); b.Checks != 1 || b.Verdicts[0] != (row{"invalid", 1, 1}) {
		t.Errorf("beta: %+v", b)
	}
	if l := get("acme", ""); l.Week != store.Week(now.AddDate(0, 0, -7)) || l.Checks != 0 || l.Verdicts == nil {
		t.Errorf("last week: %+v", l)
	}
	for _, q := range []string{"?week=x", "?week=2026-W00", "?week=2026-W54", "?week=2027-W53", "?week=2026-w50", "?week=1999-W10"} {
		if resp, b := f.do(t, "GET", "acme", "/api/v1/summary"+q); resp.StatusCode != 400 {
			t.Errorf("%s: %s %s", q, resp.Status, b)
		}
	}
	if s := get("acme", "?week=2026-W53"); s.From != "2026-12-28" || s.To != "2027-01-03" {
		t.Errorf("2026-W53: %+v", s)
	}
}

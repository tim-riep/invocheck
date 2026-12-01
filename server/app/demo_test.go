package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/measure"
)

// TestPanelDemoServer serves the panels with sample data for screenshots
// (tools/panelshots): set INVOCHECK_PANEL_DEMO to a file; the test writes
// the server's URL into it and serves until the file is removed (at most
// ten minutes). Without the variable it is skipped. The users are
// owner@acme.test and admin@platform.test with the password of the tests.
func TestPanelDemoServer(t *testing.T) {
	file := os.Getenv("INVOCHECK_PANEL_DEMO")
	if file == "" {
		t.Skip("INVOCHECK_PANEL_DEMO not set")
	}
	f, pf, ms, ob := measuredServer(t)
	ctx := context.Background()
	valid, invalid := read(t, validCase), read(t, invalidCase)
	for _, body := range [][]byte{valid, invalid, valid} {
		if resp, b := post(t, f.URL+"/acme/api/v1/check", "application/xml", body, "Authorization", f.bearer("acme")); resp.StatusCode != 200 {
			t.Fatalf("check: %s %s", resp.Status, b)
		}
	}
	f.wait(t, "acme", f.submit(t, "acme", invalid, ""))
	f.wait(t, "acme", f.submit(t, "acme", valid, ""))
	if err := ob.Step(ctx, true); err != nil {
		t.Fatal(err)
	}
	gamma, err := f.db.CreateTenant(ctx, "gamma", "Gamma Logistik")
	if err != nil {
		t.Fatal(err)
	}
	// Four weeks of checks: a weekly rhythm, quiet weekends, some
	// duplicates and not countable inputs.
	rng := rand.New(rand.NewPCG(1, 2))
	tenants := []struct {
		id    int64
		scale int
	}{{mustTenant(t, f.db, "acme").ID, 40}, {mustTenant(t, f.db, "beta").ID, 18}, {gamma.ID, 9}}
	modes := []struct {
		mode  string
		share int
	}{{measure.ModeSync, 6}, {measure.ModePoll, 3}, {measure.ModeCallback, 2}}
	verdicts := []string{"valid", "valid", "valid", "invalid", "reject"}
	var events []measure.Event
	today := time.Now().UTC().Truncate(24 * time.Hour)
	doc := 0
	for d := 27; d >= 0; d-- {
		day := today.AddDate(0, 0, -d)
		weekend := day.Weekday() == time.Saturday || day.Weekday() == time.Sunday
		for _, tn := range tenants {
			for _, m := range modes {
				n := tn.scale * m.share / 6
				if weekend {
					n /= 5
				}
				n += rng.IntN(n/3 + 1)
				for i := 0; i < n; i++ {
					e := measure.Event{TenantID: tn.id, Mode: m.mode, At: measure.Minute(day.Add(time.Duration(8*60+rng.IntN(600)) * time.Minute)),
						Verdict: verdicts[rng.IntN(len(verdicts))], Format: "ubl-invoice", Worker: "demo"}
					if rng.IntN(12) > 0 {
						e.Countable = true
						if rng.IntN(8) > 0 || doc == 0 {
							doc++
						}
						h := sha256.Sum256(fmt.Appendf(nil, "doc %d", doc))
						e.KeyHash = hex.EncodeToString(h[:])
					} else {
						e.Format, e.Verdict = "unknown", "unchecked"
					}
					events = append(events, e)
				}
			}
		}
	}
	for i := 0; i < len(events); i += measure.MaxBatchEvents {
		end := min(i+measure.MaxBatchEvents, len(events))
		if err := ms.Ingest(ctx, measure.Batch{ID: fmt.Sprintf("demo-batch-%d", i), Source: "demo", Events: events[i:end]}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(file, []byte(pf.URL), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("serving %s with %d sample checks", pf.URL, len(events))
	for end := time.Now().Add(10 * time.Minute); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if _, err := os.Stat(file); err != nil {
			return
		}
	}
}

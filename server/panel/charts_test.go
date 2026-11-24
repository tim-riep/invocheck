package panel

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/measure"
)

func TestNiceMax(t *testing.T) {
	for _, c := range []struct{ n, top, step int64 }{
		{0, 4, 1}, {3, 4, 1}, {5, 6, 2}, {7, 8, 2}, {11, 15, 5}, {31, 40, 10}, {41, 60, 20}, {50, 60, 20}, {99, 100, 25},
		{210, 300, 100}, {1001, 1500, 500}, {1272, 1500, 500}, {4000, 4000, 1000}, {4001, 6000, 2000},
	} {
		top, step := niceMax(c.n)
		if top != c.top || step != c.step || top < c.n || top/step > 4 {
			t.Errorf("niceMax(%d) = %d, %d; want %d, %d", c.n, top, step, c.top, c.step)
		}
	}
}

func TestPeriods(t *testing.T) {
	d := func(s string) time.Time { tm, _ := time.Parse(time.DateOnly, s); return tm }
	if got := periods(measure.ByDay, d("2026-02-27"), d("2026-03-02")); !slices.Equal(got, []string{"2026-02-27", "2026-02-28", "2026-03-01", "2026-03-02"}) {
		t.Errorf("days %v", got)
	}
	// The ISO week of 2026-12-31 (a Thursday) is 2026-W53; 2027-01-04 starts 2027-W01.
	if got := periods(measure.ByWeek, d("2026-12-28"), d("2027-01-04")); !slices.Equal(got, []string{"2026-W53", "2027-W01"}) {
		t.Errorf("weeks %v", got)
	}
	if got := periods(measure.ByMonth, d("2026-11-30"), d("2027-01-01")); !slices.Equal(got, []string{"2026-11", "2026-12", "2027-01"}) {
		t.Errorf("months %v", got)
	}
	if got := periods(measure.ByDay, d("2020-01-01"), d("2026-01-01")); len(got) != chartMaxBars+1 {
		t.Errorf("a long range lists %d days, want it cut at %d", len(got), chartMaxBars+1)
	}
}

// TestBuildChart: the segments stack bottom up inside the plot, with a
// gap between them, and the tallest bar reaches no higher than the scale.
func TestBuildChart(t *testing.T) {
	rows := map[string]measure.Row{
		"a": {Checks: 10, Countable: 8, Uncountable: 2, Documents: 5},
		"c": {Checks: 1, Countable: 1, Documents: 1},
	}
	c := buildChart("t", []string{"a", "b", "c"}, rows, 10)
	if c.Empty || len(c.Bars) != 3 || c.Total.Checks != 11 || c.Total.Documents != 6 {
		t.Fatalf("chart %+v", c)
	}
	a := c.Bars[0]
	if len(a.Segs) != 3 || len(c.Bars[1].Segs) != 0 || len(c.Bars[2].Segs) != 1 {
		t.Fatalf("segments %+v", c.Bars)
	}
	plot := c.Bottom - chartTop
	for i, s := range a.Segs {
		if s.Class != chartClasses[i] || s.Y < chartTop-0.001 || s.Y+s.H > c.Bottom+0.001 || s.X < c.Left || s.X+s.W > c.Right {
			t.Errorf("segment %d out of the plot: %+v", i, s)
		}
		if i > 0 && s.Y+s.H > a.Segs[i-1].Y-chartGap+0.001 {
			t.Errorf("segment %d overlaps the one below: %+v %+v", i, s, a.Segs[i-1])
		}
	}
	// 10 checks on a scale of 10: the stack fills the plot.
	if top := a.Segs[2].Y; top-chartTop > 0.001 {
		t.Errorf("the full bar tops at %.1f, want %d (plot %.1f)", top, chartTop, plot)
	}
	if empty := buildChart("t", []string{"a"}, nil, 0); !empty.Empty || len(empty.Ticks) != 5 {
		t.Errorf("empty chart %+v", empty)
	}
}

func TestTenantShares(t *testing.T) {
	rows := []measure.Row{
		{TenantID: 1, Checks: 2, Countable: 2, Documents: 2},
		{TenantID: 2, Checks: 8, Countable: 6, Uncountable: 2, Documents: 4},
		{TenantID: 3},
	}
	who := func(id int64) (string, string) {
		if id == 3 {
			return "", "gone"
		}
		return "t" + strconv.FormatInt(id, 10), "T"
	}
	got := tenantShares(rows, who, statsForm{From: "2026-11-01", To: "2026-11-30", Period: "week"})
	if len(got) != 3 || got[0].TenantID != 2 || got[1].TenantID != 1 || got[2].Link != "" || len(got[2].Bar) != 0 {
		t.Fatalf("order %+v", got)
	}
	if got[0].Link != "from=2026-11-01&period=week&tenant=t2&to=2026-11-30" {
		t.Errorf("link %q", got[0].Link)
	}
	end := func(b []chartSeg) float64 { l := b[len(b)-1]; return l.X + l.W }
	if b := got[0].Bar; len(b) != 3 || end(b) < shareW-0.001 || end(b) > shareW+0.001 {
		t.Errorf("the busiest bar %+v", b)
	}
	if b := got[1].Bar; len(b) != 1 || b[0].W != shareW/4 {
		t.Errorf("a quarter bar %+v", b)
	}
}

// hangingStats answers only when its context ends, as a measurement
// server that does not answer.
type hangingStats struct{}

func (hangingStats) Stats(ctx context.Context, _ measure.Query) ([]measure.Row, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// TestRecentChartTimeout: the overview's chart gives up on a measurement
// that does not answer after recentTimeout, not after the client's own.
func TestRecentChartTimeout(t *testing.T) {
	defer func(d time.Duration) { recentTimeout = d }(recentTimeout)
	recentTimeout = 50 * time.Millisecond
	start := time.Now()
	_, err := recentChart(context.Background(), hangingStats{}, &view{Lang: "en"}, 1, start)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Errorf("recentChart = %v after %s", err, time.Since(start))
	}
}

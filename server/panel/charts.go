package panel

import (
	"cmp"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/tim-riep/invocheck/server/measure"
)

// The statistics charts are inline SVG computed on the server: stacked
// bars of new documents, duplicates and not countable checks, one chart
// per processing mode on a shared scale. No script draws them; a bar's
// <title> is its tooltip and the tables below hold the same numbers.

const (
	chartW, chartH           = 720, 200
	chartLeft, chartBottom   = 48, 24
	chartTop, chartRight     = 8, 8
	chartMaxBars             = 400 // more periods: the page asks for a coarser period
	chartGap                 = 2   // surface gap between stacked segments
	chartMaxLabels           = 12
	chartMinBar, chartMaxBar = 1.0, 36.0
)

// chartClasses are the CSS classes of the stacked segments, bottom up:
// new documents, duplicates, not countable (the legend of _stats.html).
var chartClasses = []string{"s1", "s2", "s3"}

type chartSeg struct {
	Class      string
	X, Y, W, H float64
}

type chartBar struct {
	Label    string // the period or mode, shown under the bar if Labelled
	Labelled bool
	X        float64 // centre
	Hit      chartSeg
	Segs     []chartSeg
	Row      measure.Row
}

type chartTick struct {
	Y     float64
	Label string
}

// barChart is one chart of the page.
type barChart struct {
	Title         string
	W, H          int
	Left, Bottom  float64
	Right         float64
	Bars          []chartBar
	Ticks         []chartTick
	Total         measure.Row
	Empty         bool
	LabelY, TickX float64
}

// niceMax returns the top of the scale for a largest value n and the
// step of its ticks: a step of 1, 2, 2.5 or 5 times a power of ten that
// gives at most four steps above zero, and the first multiple of it at
// or above n.
func niceMax(n int64) (top, step int64) {
	if n <= 4 {
		return 4, 1
	}
	rough := float64(n) / 4
	mag := int64(math.Pow(10, math.Floor(math.Log10(rough))))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		s := int64(m * float64(mag))
		if float64(s) != m*float64(mag) {
			continue // 2.5 of 1: no integer step
		}
		if float64(s) >= rough {
			step = s
			break
		}
	}
	return (n + step - 1) / step * step, step
}

// periods lists the periods of [from, to] in the format of measure.Stats.
func periods(period string, from, to time.Time) []string {
	var out []string
	seen := map[string]bool{}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		var p string
		switch period {
		case measure.ByDay:
			p = d.Format(time.DateOnly)
		case measure.ByMonth:
			p = d.Format("2006-01")
		case measure.ByWeek:
			y, w := d.ISOWeek()
			p = fmt.Sprintf("%04d-W%02d", y, w)
		default:
			return nil
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
		if len(out) > chartMaxBars {
			return out
		}
	}
	return out
}

// buildChart lays out bars for the labelled rows on a scale up to max.
func buildChart(title string, labels []string, rows map[string]measure.Row, most int64) barChart {
	c := barChart{Title: title, W: chartW, H: chartH, Left: chartLeft, Bottom: chartH - chartBottom, Right: chartW - chartRight, LabelY: chartH - 6, TickX: chartLeft - 6}
	top, step := niceMax(most)
	plotH := c.Bottom - chartTop
	scale := plotH / float64(top)
	for v := int64(0); v <= top; v += step {
		c.Ticks = append(c.Ticks, chartTick{Y: c.Bottom - float64(v)*scale, Label: strconv.FormatInt(v, 10)})
	}
	n := len(labels)
	if n == 0 {
		c.Empty = true
		return c
	}
	slot := (c.Right - c.Left) / float64(n)
	bw := math.Max(chartMinBar, math.Min(chartMaxBar, slot*0.7))
	every := (n + chartMaxLabels - 1) / chartMaxLabels
	c.Empty = true
	for i, l := range labels {
		r := rows[l]
		c.Total.Checks += r.Checks
		c.Total.Countable += r.Countable
		c.Total.Uncountable += r.Uncountable
		c.Total.Documents += r.Documents
		if r.Checks > 0 {
			c.Empty = false
		}
		x := c.Left + slot*(float64(i)+0.5)
		b := chartBar{Label: l, Labelled: i%every == 0, X: x, Row: r,
			Hit: chartSeg{X: c.Left + slot*float64(i), Y: chartTop, W: slot, H: plotH}}
		y := c.Bottom
		for j, v := range []int64{r.Documents, duplicates(r), r.Uncountable} {
			if v <= 0 {
				continue
			}
			h := float64(v) * scale
			gap := 0.0
			if y < c.Bottom && h > chartGap {
				gap = chartGap // a surface gap from the segment below
			}
			b.Segs = append(b.Segs, chartSeg{Class: chartClasses[j], X: x - bw/2, Y: y - h, W: bw, H: h - gap})
			y -= h
		}
		c.Bars = append(c.Bars, b)
	}
	return c
}

// duplicates are the countable checks of a group that were not the first
// check of their document: Documents count the first checks only, in the
// group of the first check.
func duplicates(r measure.Row) int64 {
	if d := r.Countable - r.Documents; d > 0 {
		return d
	}
	return 0
}

// statsCharts builds the charts of the page from rows grouped by mode and,
// unless period is "all", by period: one chart per mode over time on a
// shared scale, or a single chart with a bar per mode.
func statsCharts(v *view, period string, from, to time.Time, rows []measure.Row) (charts []barChart, tooMany bool) {
	modes := []string{measure.ModeSync, measure.ModePoll, measure.ModeCallback, measure.ModeMail}
	var most int64
	for _, r := range rows {
		most = max(most, r.Checks)
	}
	if period == "all" {
		byMode := map[string]measure.Row{}
		labels := make([]string, 0, len(modes))
		for _, r := range rows {
			byMode[v.T("mode."+r.Mode)] = r
		}
		for _, m := range modes {
			labels = append(labels, v.T("mode."+m))
		}
		c := buildChart(v.T("stats.by_mode"), labels, byMode, most)
		for i := range c.Bars {
			c.Bars[i].Labelled = true
		}
		return []barChart{c}, false
	}
	ps := periods(period, from, to)
	if len(ps) > chartMaxBars {
		return nil, true
	}
	for _, m := range modes {
		byPeriod := map[string]measure.Row{}
		for _, r := range rows {
			if r.Mode == m {
				byPeriod[r.Period] = r
			}
		}
		charts = append(charts, buildChart(v.T("mode."+m), ps, byPeriod, most))
	}
	return charts, false
}

// tenantShare is a row of the admin's table of the tenants side by side,
// with a small stacked bar scaled to the busiest tenant.
type tenantShare struct {
	statsRow
	Link template.URL // the page filtered to the tenant ("" if unknown)
	Bar  []chartSeg
}

const shareW, shareH = 160, 12

// tenantShares orders the rows by checks, busiest first, and lays out
// their bars. who gives a tenant's slug and name.
func tenantShares(rows []measure.Row, who func(int64) (slug, name string), f statsForm) []tenantShare {
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b measure.Row) int { return cmp.Compare(b.Checks, a.Checks) })
	var most int64
	for _, r := range rows {
		most = max(most, r.Checks)
	}
	out := make([]tenantShare, 0, len(rows))
	for _, r := range rows {
		slug, name := who(r.TenantID)
		t := tenantShare{statsRow: statsRow{Row: r, Tenant: name}}
		if slug != "" {
			q := url.Values{"tenant": {slug}, "from": {f.From}, "to": {f.To}, "period": {f.Period}}
			t.Link = template.URL(q.Encode())
		}
		x := 0.0
		for j, n := range []int64{r.Documents, duplicates(r), r.Uncountable} {
			if n <= 0 || most == 0 {
				continue
			}
			w := float64(n) / float64(most) * shareW
			gap := 0.0
			if x > 0 && w > chartGap {
				gap = chartGap
			}
			t.Bar = append(t.Bar, chartSeg{Class: chartClasses[j], X: x + gap, Y: 0, W: w - gap, H: shareH})
			x += w
		}
		out = append(out, t)
	}
	return out
}

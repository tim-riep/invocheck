package panel

import (
	"context"
	"html/template"
	"net/http"
	"slices"
	"time"

	"github.com/tim-riep/invocheck/server/measure"
)

var tenantStatsTexts = map[string]map[string]string{
	"en": {
		"nav.stats":         "Statistics",
		"stats.recent":      "Checks of the last 14 days",
		"stats.more":        "More statistics",
		"stats.tenant_note": "The checks of this tenant through the API and this panel, as the server counts them.",
	},
	"de": {
		"nav.stats":         "Statistik",
		"stats.recent":      "Prüfungen der letzten 14 Tage",
		"stats.more":        "Mehr Statistik",
		"stats.tenant_note": "Die Prüfungen dieses Mandanten über die API und dieses Panel, wie der Server sie zählt.",
	},
}

func init() {
	for lang, m := range tenantStatsTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}

// statsPage shows the tenant's own statistics: the admin's page with the
// tenant fixed and no grouping by tenant. Every member may see it; it
// holds counts only.
func (p *Panel) statsPage(w http.ResponseWriter, r *http.Request, rq *request) {
	v := p.view(rq, "stats")
	if p.o.Stats == nil {
		v.Error = v.T("stats.none")
		v.Data = map[string]any{"Available": false}
		p.render(w, http.StatusOK, "stats", v)
		return
	}
	query := r.URL.Query()
	query.Del("tenant")
	f, q, ok := parseStatsForm(query, time.Now())
	if !ok {
		v.Error = v.T("stats.bad_query")
	}
	delete(f.By, measure.ByTenant)
	q.Group = slices.DeleteFunc(q.Group, func(g string) bool { return g == measure.ByTenant })
	q.TenantID = rq.tenant.ID
	ctx := r.Context()
	rows, err := p.o.Stats.Stats(ctx, q)
	if err != nil {
		if p.clientGone(w, r, err) {
			return
		}
		p.o.Log.Error("tenant statistics", "error", err.Error())
		p.fail(w, rq, http.StatusBadGateway, "stats.unavailable")
		return
	}
	out := make([]statsRow, len(rows))
	for i, row := range rows {
		out[i] = statsRow{Row: row}
	}
	if query.Get("format") == "csv" {
		statsCSV(w, q, out)
		return
	}
	sum, err := statsSummary(ctx, p.o.Stats, v, f, q)
	if err != nil {
		if p.clientGone(w, r, err) {
			return
		}
		p.o.Log.Error("tenant statistics", "error", err.Error())
		p.fail(w, rq, http.StatusBadGateway, "stats.unavailable")
		return
	}
	query.Set("format", "csv")
	v.Data = map[string]any{
		"Available": true, "Form": f, "Rows": out, "Modes": sum.Modes, "Total": sum.Total,
		"HasPeriod": f.Period != "all", "CSV": template.URL(query.Encode()), // encoded here, not escaped again
		"Charts": sum.Charts, "ChartTooMany": sum.TooMany,
		"Dims":    []string{measure.ByMode, measure.ByVerdict},
		"Periods": []string{"all", measure.ByDay, measure.ByWeek, measure.ByMonth},
	}
	p.render(w, http.StatusOK, "stats", v)
}

// recentDays is the range of the overview's chart.
const recentDays = 14

// recentTimeout bounds the overview's wait for its chart.
var recentTimeout = 3 * time.Second

// recentChart is the overview's chart: the tenant's checks by day over
// the last recentDays days, all modes together.
func recentChart(ctx context.Context, src measure.Source, v *view, tenantID int64, now time.Time) (barChart, error) {
	to := now.UTC().Truncate(24 * time.Hour)
	from := to.AddDate(0, 0, -(recentDays - 1))
	// The overview does not wait on a slow measurement server for long
	// (its client's own timeout is 30 seconds): it is shown without the
	// chart instead.
	ctx, cancel := context.WithTimeout(ctx, recentTimeout)
	defer cancel()
	rows, err := src.Stats(ctx, measure.Query{From: from, To: to, TenantID: tenantID, Group: []string{measure.ByDay}})
	if err != nil {
		return barChart{}, err
	}
	byDay := map[string]measure.Row{}
	var most int64
	for _, r := range rows {
		byDay[r.Period] = r
		most = max(most, r.Checks)
	}
	return buildChart(v.T("stats.recent"), periods(measure.ByDay, from, to), byDay, most), nil
}

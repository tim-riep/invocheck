package panel

import (
	"context"
	"encoding/csv"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/store"
)

// SetStats gives the admin panel its statistics: the measurement store in
// process or a client of the measurement server. Without, the statistics
// page says that none are available.
//
// The tenant panel gets the same source for its page of the tenant's
// own statistics.
func (a *Admin) SetStats(src measure.Source) { a.o.Stats, a.p.o.Stats = src, src }

// statsTexts are merged into texts; kept apart from i18n.go.
var statsTexts = map[string]map[string]string{
	"en": {
		"admin.nav.stats":       "Statistics",
		"stats.none":            "No statistics: the measurement is not configured.",
		"stats.unavailable":     "The statistics could not be read. Please try again later.",
		"stats.from":            "From",
		"stats.to":              "To",
		"stats.period":          "Period",
		"stats.period.all":      "whole range",
		"stats.period.day":      "day",
		"stats.period.week":     "week",
		"stats.period.month":    "month",
		"stats.by":              "Group by",
		"stats.all_tenants":     "all tenants",
		"stats.show":            "Show",
		"stats.csv":             "Download as CSV",
		"stats.checks":          "Checks",
		"stats.countable":       "Countable",
		"stats.uncountable":     "Not countable",
		"stats.documents":       "Documents",
		"stats.total":           "Total",
		"stats.by_mode":         "By processing mode",
		"stats.table":           "Details",
		"stats.empty":           "No checks in this range.",
		"stats.bad_query":       "The filter is not valid; the default range is shown.",
		"stats.note":            "A document is counted once per tenant by the seller's VAT identifier (BT-31), or else its tax number (BT-32), and the invoice number (BT-1), on the day it is first checked. Checks without these fields are not countable. Days are UTC.",
		"mode.sync":             "synchronous",
		"mode.poll":             "asynchronous (polling)",
		"mode.callback":         "asynchronous (callback)",
		"mode.mail":             "e-mail",
		"admin.tenant_unknown":  "unknown tenant #%d",
		"admin.tenant_filtered": "Tenant",
		"col.tenant":            "Tenant",
		"stats.duplicates":      "Duplicates",
		"stats.by_tenant":       "By tenant",
		"admin.tenant_stats":    "checks and documents of this tenant",
		"stats.new_documents":   "New documents",
		"stats.charts":          "Over time",
		"stats.chart_total":     "checks: %d",
		"stats.chart_table":     "Numbers of the chart",
		"stats.chart_bar":       "Bar",
		"stats.tooltip":         "checks: %d, new documents: %d, duplicates: %d, not countable: %d",
		"stats.chart_too_many":  "The range has too many periods for a chart; choose a longer period (week or month).",
		"stats.note_dup":        "Duplicates are countable checks of a document already counted before, in this or an earlier group: countable = new documents + duplicates.",
	},
	"de": {
		"admin.nav.stats":       "Statistik",
		"stats.none":            "Keine Statistik: die Messung ist nicht eingerichtet.",
		"stats.unavailable":     "Die Statistik konnte nicht gelesen werden. Bitte später erneut versuchen.",
		"stats.from":            "Von",
		"stats.to":              "Bis",
		"stats.period":          "Zeitraum",
		"stats.period.all":      "gesamter Bereich",
		"stats.period.day":      "Tag",
		"stats.period.week":     "Woche",
		"stats.period.month":    "Monat",
		"stats.by":              "Gruppieren nach",
		"stats.all_tenants":     "alle Mandanten",
		"stats.show":            "Anzeigen",
		"stats.csv":             "Als CSV herunterladen",
		"stats.checks":          "Prüfungen",
		"stats.countable":       "Zählbar",
		"stats.uncountable":     "Nicht zählbar",
		"stats.documents":       "Dokumente",
		"stats.total":           "Summe",
		"stats.by_mode":         "Nach Verarbeitungsart",
		"stats.table":           "Einzelheiten",
		"stats.empty":           "Keine Prüfungen in diesem Bereich.",
		"stats.bad_query":       "Der Filter ist ungültig; der Standardbereich wird gezeigt.",
		"stats.note":            "Ein Dokument zählt je Mandant einmal, nach der USt-IdNr. des Verkäufers (BT-31), sonst seiner Steuernummer (BT-32), und der Rechnungsnummer (BT-1), am Tag seiner ersten Prüfung. Prüfungen ohne diese Angaben sind nicht zählbar. Tage in UTC.",
		"mode.sync":             "synchron",
		"mode.poll":             "asynchron (Abruf)",
		"mode.callback":         "asynchron (Callback)",
		"mode.mail":             "E-Mail",
		"admin.tenant_unknown":  "unbekannter Mandant #%d",
		"admin.tenant_filtered": "Mandant",
		"col.tenant":            "Mandant",
		"stats.duplicates":      "Duplikate",
		"stats.by_tenant":       "Nach Mandant",
		"admin.tenant_stats":    "Prüfungen und Dokumente dieses Mandanten",
		"stats.new_documents":   "Neue Dokumente",
		"stats.charts":          "Im Zeitverlauf",
		"stats.chart_total":     "Prüfungen: %d",
		"stats.chart_table":     "Zahlen des Diagramms",
		"stats.chart_bar":       "Balken",
		"stats.tooltip":         "Prüfungen: %d, neue Dokumente: %d, Duplikate: %d, nicht zählbar: %d",
		"stats.chart_too_many":  "Der Bereich hat zu viele Zeiträume für ein Diagramm; bitte einen längeren Zeitraum wählen (Woche oder Monat).",
		"stats.note_dup":        "Duplikate sind zählbare Prüfungen eines Dokuments, das schon vorher gezählt wurde, in dieser oder einer früheren Gruppe: zählbar = neue Dokumente + Duplikate.",
	},
}

func init() {
	funcs["dups"] = duplicates
	for lang, m := range statsTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}

// statsForm is the filter of the statistics page.
type statsForm struct {
	From, To string
	Period   string // all, day, week, month
	By       map[string]bool
	Tenant   string // slug, "" for all
}

// statsRow is a row of the statistics page with the tenant's name.
type statsRow struct {
	measure.Row
	Tenant string
}

const statsDefaultDays = 30

// parseStatsForm reads the filter; a bad one falls back to the default
// and reports false.
func parseStatsForm(v url.Values, now time.Time) (statsForm, measure.Query, bool) {
	ok := true
	to := now.UTC().Truncate(24 * time.Hour)
	f := statsForm{
		From:   to.AddDate(0, 0, -(statsDefaultDays - 1)).Format(time.DateOnly),
		To:     to.Format(time.DateOnly),
		Period: measure.ByDay, By: map[string]bool{},
	}
	if s := v.Get("from"); s != "" {
		f.From = s
	}
	if s := v.Get("to"); s != "" {
		f.To = s
	}
	switch p := v.Get("period"); p {
	case "":
	case "all", measure.ByDay, measure.ByWeek, measure.ByMonth:
		f.Period = p
	default:
		ok = false
	}
	if _, set := v["by"]; !set && v.Get("period") == "" {
		f.By[measure.ByMode] = true
	}
	for _, b := range v["by"] {
		switch b {
		case measure.ByTenant, measure.ByMode, measure.ByVerdict:
			f.By[b] = true
		default:
			ok = false
		}
	}
	f.Tenant = v.Get("tenant")
	var q measure.Query
	var err1, err2 error
	q.From, err1 = time.Parse(time.DateOnly, f.From)
	q.To, err2 = time.Parse(time.DateOnly, f.To)
	if err1 != nil || err2 != nil || q.To.Before(q.From) {
		ok = false
		f.From, f.To = to.AddDate(0, 0, -(statsDefaultDays-1)).Format(time.DateOnly), to.Format(time.DateOnly)
		q.From, _ = time.Parse(time.DateOnly, f.From)
		q.To, _ = time.Parse(time.DateOnly, f.To)
	}
	if f.Period != "all" {
		q.Group = append(q.Group, f.Period)
	}
	for _, d := range []string{measure.ByTenant, measure.ByMode, measure.ByVerdict} {
		if f.By[d] {
			q.Group = append(q.Group, d)
		}
	}
	return f, q, ok
}

func (a *Admin) statsPage(w http.ResponseWriter, r *http.Request, rq *request) {
	v := a.view(rq, "stats")
	if a.o.Stats == nil {
		v.Error = v.T("stats.none")
		v.Data = map[string]any{"Available": false}
		a.render(w, http.StatusOK, "stats", v)
		return
	}
	ctx := r.Context()
	ts, err := a.p.o.DB.Tenants(ctx)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	byID := map[int64]*store.Tenant{}
	bySlug := map[string]*store.Tenant{}
	for _, t := range ts {
		byID[t.ID], bySlug[t.Slug] = t, t
	}
	f, q, ok := parseStatsForm(r.URL.Query(), time.Now())
	if !ok {
		v.Error = v.T("stats.bad_query")
	}
	if f.Tenant != "" {
		t := bySlug[f.Tenant]
		if t == nil {
			a.fail(w, rq, http.StatusNotFound, "error.not_found")
			return
		}
		q.TenantID = t.ID
	}
	name := func(id int64) string {
		if t := byID[id]; t != nil {
			if t.Name != "" && t.Name != t.Slug {
				return t.Slug + " – " + t.Name
			}
			return t.Slug
		}
		return v.T("admin.tenant_unknown", id)
	}
	rows, err := a.o.Stats.Stats(ctx, q)
	if err != nil {
		if a.p.clientGone(w, r, err) {
			return
		}
		a.p.o.Log.Error("admin statistics", "error", err.Error())
		a.fail(w, rq, http.StatusBadGateway, "stats.unavailable")
		return
	}
	out := make([]statsRow, len(rows))
	for i, row := range rows {
		out[i] = statsRow{Row: row}
		if row.TenantID != 0 {
			out[i].Tenant = name(row.TenantID)
		}
	}
	if r.URL.Query().Get("format") == "csv" {
		statsCSV(w, q, out)
		return
	}
	sum, err := statsSummary(ctx, a.o.Stats, v, f, q)
	if err != nil {
		if a.p.clientGone(w, r, err) {
			return
		}
		a.p.o.Log.Error("admin statistics", "error", err.Error())
		a.fail(w, rq, http.StatusBadGateway, "stats.unavailable")
		return
	}
	// The tenants side by side, unless one is chosen.
	var byTenant []tenantShare
	if f.Tenant == "" {
		trows, err := a.o.Stats.Stats(ctx, measure.Query{From: q.From, To: q.To, Group: []string{measure.ByTenant}})
		if err != nil {
			if a.p.clientGone(w, r, err) {
				return
			}
			a.p.o.Log.Error("admin statistics", "error", err.Error())
			a.fail(w, rq, http.StatusBadGateway, "stats.unavailable")
			return
		}
		byTenant = tenantShares(trows, func(id int64) (string, string) {
			if t := byID[id]; t != nil {
				return t.Slug, name(id)
			}
			return "", name(id)
		}, f)
	}
	csvQuery := r.URL.Query()
	csvQuery.Set("format", "csv")
	v.Data = map[string]any{
		"ByTenant":  byTenant,
		"Available": true, "Form": f, "Tenants": ts, "Rows": out, "Modes": sum.Modes, "Total": sum.Total,
		"HasPeriod": f.Period != "all", "CSV": template.URL(csvQuery.Encode()), // encoded here, not escaped again
		"Charts": sum.Charts, "ChartTooMany": sum.TooMany,
		"Dims":    []string{measure.ByTenant, measure.ByMode, measure.ByVerdict},
		"Periods": []string{"all", measure.ByDay, measure.ByWeek, measure.ByMonth},
	}
	a.render(w, http.StatusOK, "stats", v)
}

// statsSum is the overview of a statistics page: the whole range by
// mode, its total, and the charts.
type statsSum struct {
	Modes   []measure.Row
	Total   measure.Row
	Charts  []barChart
	TooMany bool
}

// statsSummary queries the overview of the range and tenant of q.
func statsSummary(ctx context.Context, src measure.Source, v *view, f statsForm, q measure.Query) (statsSum, error) {
	var s statsSum
	var err error
	s.Modes, err = src.Stats(ctx, measure.Query{From: q.From, To: q.To, TenantID: q.TenantID, Group: []string{measure.ByMode}})
	if err != nil {
		return s, err
	}
	for _, m := range s.Modes {
		s.Total.Checks += m.Checks
		s.Total.Countable += m.Countable
		s.Total.Uncountable += m.Uncountable
		s.Total.Documents += m.Documents
	}
	// The charts: by mode and period over the range.
	cq := measure.Query{From: q.From, To: q.To, TenantID: q.TenantID, Group: []string{measure.ByMode}}
	if f.Period != "all" {
		if len(periods(f.Period, q.From, q.To)) > chartMaxBars {
			s.TooMany = true
			return s, nil
		}
		cq.Group = append([]string{f.Period}, cq.Group...)
	}
	rows, err := src.Stats(ctx, cq)
	if err != nil {
		return s, err
	}
	s.Charts, s.TooMany = statsCharts(v, f.Period, q.From, q.To, rows)
	return s, nil
}

// statsCSV writes the rows as CSV with the grouped columns.
func statsCSV(w http.ResponseWriter, q measure.Query, rows []statsRow) {
	has := map[string]bool{}
	period := ""
	for _, g := range q.Group {
		has[g] = true
		if g == measure.ByDay || g == measure.ByWeek || g == measure.ByMonth {
			period = g
		}
	}
	var head []string
	if period != "" {
		head = append(head, period)
	}
	if has[measure.ByTenant] {
		head = append(head, "tenant_id", "tenant")
	}
	if has[measure.ByMode] {
		head = append(head, "mode")
	}
	if has[measure.ByVerdict] {
		head = append(head, "verdict")
	}
	head = append(head, "checks", "countable", "not_countable", "documents", "duplicates")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="invocheck-statistics-`+
		q.From.Format("20060102")+"-"+q.To.Format("20060102")+`.csv"`)
	cw := csv.NewWriter(w)
	cw.Write(head)
	for _, r := range rows {
		var rec []string
		if period != "" {
			rec = append(rec, r.Period)
		}
		if has[measure.ByTenant] {
			rec = append(rec, strconv.FormatInt(r.TenantID, 10), csvSafe(r.Tenant))
		}
		// Mode and verdict come from the reporting workers (the
		// measurement server checks only their length), so they are
		// guarded like the tenant's name.
		if has[measure.ByMode] {
			rec = append(rec, csvSafe(r.Mode))
		}
		if has[measure.ByVerdict] {
			rec = append(rec, csvSafe(r.Verdict))
		}
		for _, n := range []int64{r.Checks, r.Countable, r.Uncountable, r.Documents, duplicates(r.Row)} {
			rec = append(rec, strconv.FormatInt(n, 10))
		}
		cw.Write(rec)
	}
	cw.Flush()
}

// csvSafe keeps a spreadsheet from reading a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

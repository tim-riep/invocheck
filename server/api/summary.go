package api

import (
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// TallyResponse is a name in a week's summary: the jobs that finished
// with it, and of those the invalid or rejected ones.
type TallyResponse struct {
	Name     string `json:"name"`
	Checks   int    `json:"checks"`
	Problems int    `json:"problems"`
}

// SummaryResponse is the body of GET /summary: the tenant's week, as the
// weekly summary mail tells it.
type SummaryResponse struct {
	Week        string          `json:"week"`
	From        string          `json:"from"`
	To          string          `json:"to"`
	Checks      int             `json:"checks"`
	ChecksPrior int             `json:"checks_week_before"`
	Verdicts    []TallyResponse `json:"verdicts"`
	Channels    []TallyResponse `json:"channels"`
	Sellers     []TallyResponse `json:"sellers"`
	SellerCount int             `json:"seller_count"`
	Rules       []TallyResponse `json:"rules"`
}

// summaryTop is the most sellers and rules GET /summary lists.
const summaryTop = 50

var weekPattern = regexp.MustCompile(`^([0-9]{4})-W([0-9]{2})$`)

// parseWeek returns the Monday (UTC) that starts the ISO week s, such as
// 2026-W49.
func parseWeek(s string) (time.Time, bool) {
	m := weekPattern.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	y, _ := strconv.Atoi(m[1])
	w, _ := strconv.Atoi(m[2])
	if y < 2000 || w < 1 || w > 53 {
		return time.Time{}, false
	}
	from := store.WeekStart(time.Date(y, 1, 4, 0, 0, 0, 0, time.UTC)).AddDate(0, 0, 7*(w-1))
	return from, store.Week(from) == s
}

func tallyRows(rs []store.TallyRow) []TallyResponse {
	out := make([]TallyResponse, 0, len(rs))
	for _, r := range rs {
		out = append(out, TallyResponse{Name: r.Name, Checks: r.Checks, Problems: r.Problems})
	}
	return out
}

// summary is GET /summary?week=: the tenant's checks of an ISO week, the
// last complete one by default.
func (o Options) summary(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	from := store.WeekStart(time.Now()).AddDate(0, 0, -7)
	if s := r.URL.Query().Get("week"); s != "" {
		var ok bool
		if from, ok = parseWeek(s); !ok {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "week: an ISO week such as 2026-W49")
			return
		}
	}
	to := from.AddDate(0, 0, 7)
	ctx := r.Context()
	resp := SummaryResponse{Week: store.Week(from), From: from.Format(time.DateOnly), To: to.AddDate(0, 0, -1).Format(time.DateOnly)}
	tl, err := o.Jobs.WeeklyTally(ctx, t.ID, resp.Week, summaryTop)
	var before *store.Tally
	if err == nil {
		before, err = o.Jobs.WeeklyTally(ctx, t.ID, store.Week(from.AddDate(0, 0, -7)), 1)
	}
	if err != nil {
		o.internal(w, r, err, "reading a week's summary", "the summary could not be read", "tenant", t.Slug)
		return
	}
	resp.Checks, resp.ChecksPrior, resp.SellerCount = tl.Jobs, before.Jobs, tl.SellerCount
	resp.Verdicts, resp.Channels = tallyRows(tl.Verdicts), tallyRows(tl.Channels)
	resp.Sellers, resp.Rules = tallyRows(tl.Sellers), tallyRows(tl.Rules)
	httpx.JSON(w, http.StatusOK, resp)
}

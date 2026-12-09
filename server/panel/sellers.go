package panel

import (
	"encoding/csv"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// SellersPage is the most sellers the sellers page shows.
const SellersPage = 200

// sellerFilter reads the search and the order of the sellers page.
func sellerFilter(q url.Values) store.SellerFilter {
	f := store.SellerFilter{Query: strings.TrimSpace(q.Get("q")), Order: q.Get("order")}
	if len(f.Query) > maxQuery {
		f.Query = strings.ToValidUTF8(f.Query[:maxQuery], "")
	}
	if !slices.Contains(store.SellerOrders, f.Order) {
		f.Order = store.SellerByProblems
	}
	return f
}

// sellersPage lists the sellers of the tenant's checked invoices in the
// buffer with their checks by verdict, those with the most invalid or
// rejected invoices first; each links to its checks.
func (p *Panel) sellersPage(w http.ResponseWriter, r *http.Request, rq *request) {
	f := sellerFilter(r.URL.Query())
	f.Limit = SellersPage
	ss, total, err := p.o.DB.Sellers(r.Context(), rq.tenant.ID, f)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	ttl, err := p.o.Jobs.TTL(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	csvq := url.Values{}
	if f.Query != "" {
		csvq.Set("q", f.Query)
	}
	csvq.Set("order", f.Order)
	v := p.view(rq, "sellers")
	data := map[string]any{"Sellers": ss, "Total": total, "Filter": f, "Orders": store.SellerOrders,
		"TTL": formatTTL(ttl), "CSV": template.URL(csvq.Encode())} // encoded here, not escaped again
	if p.contactsOn() {
		cs, err := p.o.DB.SellerContacts(r.Context(), rq.tenant.ID)
		if err != nil {
			p.internal(w, rq, err)
			return
		}
		byKey := make(map[string]*store.SellerContact, len(cs))
		for _, c := range cs {
			byKey[store.SellerKey(c.Name)] = c
		}
		// The contact of each seller shown, by its name as written.
		of := make(map[string]*store.SellerContact, len(ss))
		for _, s := range ss {
			if c := byKey[store.SellerKey(s.Name)]; c != nil {
				of[s.Name] = c
			}
		}
		if cs == nil {
			cs = []*store.SellerContact{}
		}
		data["ContactsOn"], data["Contacts"], data["ContactOf"] = true, cs, of
	}
	v.Data = data
	p.render(w, http.StatusOK, "sellers", v)
}

// sellersCSV is the sellers page as a CSV file, with every seller that
// matches.
func (p *Panel) sellersCSV(w http.ResponseWriter, r *http.Request, rq *request) {
	f := sellerFilter(r.URL.Query())
	ss, _, err := p.o.DB.Sellers(r.Context(), rq.tenant.ID, f)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Security-Policy", downloadCSP)
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Disposition", `attachment; filename="invocheck-sellers-`+rq.tenant.Slug+`.csv"`)
	cw := csv.NewWriter(w)
	cw.Write([]string{"seller", "checks", "valid", "invalid", "rejected", "unchecked", "problem_percent", "last_check", "top_rules"})
	itoa := strconv.Itoa
	for _, s := range ss {
		cw.Write([]string{csvSafe(s.Name), itoa(s.Checks), itoa(s.Valid), itoa(s.Invalid), itoa(s.Reject),
			itoa(s.Unchecked), itoa(s.ProblemShare()), s.Last.Format(time.RFC3339), csvSafe(rulesText(s.Rules))})
	}
	cw.Flush()
}

// rulesText is the rules of a seller in the CSV file: "BR-DE-15:3 BR-CO-10:1".
func rulesText(rs []store.RuleCount) string {
	var b strings.Builder
	for i, r := range rs {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(r.Rule + ":" + strconv.Itoa(r.Checks))
	}
	return b.String()
}

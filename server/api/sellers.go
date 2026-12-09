package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// SellerResponse is a seller of GET /sellers: the tenant's done checks in
// the buffer of the invoices that name it, by verdict.
type SellerResponse struct {
	Name           string    `json:"name"`
	Checks         int       `json:"checks"`
	Valid          int       `json:"valid"`
	Invalid        int       `json:"invalid"`
	Reject         int       `json:"reject"`
	Unchecked      int       `json:"unchecked"`
	ProblemPercent int       `json:"problem_percent"`
	LastCheck      time.Time `json:"last_check"`
	// TopRules are the rules its invoices broke most.
	TopRules []RuleCountResponse `json:"top_rules"`
	// Contact is the tenant's contact of the seller, where report mails
	// are on (absent: none).
	Contact *SellerContactResponse `json:"contact,omitempty"`
}

// RuleCountResponse is a rule and the number of checks that found it
// broken.
type RuleCountResponse struct {
	Rule   string `json:"rule"`
	Checks int    `json:"checks"`
}

// SellersResponse is the body of GET /sellers; Total counts all sellers
// that match, beyond the limit.
type SellersResponse struct {
	Sellers []SellerResponse `json:"sellers"`
	Total   int              `json:"total"`
}

// The default and the largest limit of GET /sellers.
const (
	defaultSellers = 100
	maxSellers     = 1000
)

// sellers is GET /sellers?q=&order=&limit=.
func (o Options) sellers(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	q := r.URL.Query()
	f := store.SellerFilter{Query: strings.TrimSpace(q.Get("q")), Order: q.Get("order"), Limit: defaultSellers}
	if len(f.Query) > maxQuery {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "q: at most "+strconv.Itoa(maxQuery)+" bytes")
		return
	}
	if f.Order == "" {
		f.Order = store.SellerByProblems
	}
	if !slices.Contains(store.SellerOrders, f.Order) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "order: use "+strings.Join(store.SellerOrders, ", "))
		return
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxSellers {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "limit: use 1 to "+strconv.Itoa(maxSellers))
			return
		}
		f.Limit = n
	}
	ss, total, err := o.Jobs.Sellers(r.Context(), t.ID, f)
	if err != nil {
		o.internal(w, r, err, "listing sellers", "the sellers could not be listed", "tenant", t.Slug)
		return
	}
	var contacts map[string]*store.SellerContact
	if o.contactsOn() {
		cs, err := o.SellerContacts.SellerContacts(r.Context(), t.ID)
		if err != nil {
			o.internal(w, r, err, "listing seller contacts", "the sellers could not be listed", "tenant", t.Slug)
			return
		}
		contacts = make(map[string]*store.SellerContact, len(cs))
		for _, c := range cs {
			contacts[store.SellerKey(c.Name)] = c
		}
	}
	resp := SellersResponse{Sellers: []SellerResponse{}, Total: total}
	for _, s := range ss {
		sr := SellerResponse{Name: s.Name, Checks: s.Checks, Valid: s.Valid, Invalid: s.Invalid, Reject: s.Reject,
			Unchecked: s.Unchecked, ProblemPercent: s.ProblemShare(), LastCheck: s.Last, TopRules: []RuleCountResponse{}}
		for _, r := range s.Rules {
			sr.TopRules = append(sr.TopRules, RuleCountResponse{Rule: r.Rule, Checks: r.Checks})
		}
		if c := contacts[store.SellerKey(s.Name)]; c != nil {
			cr := sellerContactResponse(c)
			sr.Contact = &cr
		}
		resp.Sellers = append(resp.Sellers, sr)
	}
	httpx.JSON(w, http.StatusOK, resp)
}

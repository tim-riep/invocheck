package panel

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/tim-riep/invocheck/server/store"
)

// CallbacksPage is the number of deliveries on a page of the callbacks
// list.
const CallbacksPage = 50

// deliveryView is the callback of a job or batch on its page.
type deliveryView struct {
	// URL is where it goes.
	URL string
	// Delivery is nil while the job or batch has not ended.
	Delivery *store.Delivery
	// Action is the path that delivers it again ("" if it cannot be).
	Action string
}

// delivery returns the view of the callback of a job or batch: url is
// its callback URL, x and err what reading its delivery gave, action the
// path of the redelivery (used once the delivery has ended).
func (p *Panel) delivery(rq *request, url string, x *store.Delivery, err error, action string) *deliveryView {
	if err != nil && !errors.Is(err, store.ErrNotFound) && rq.r.Context().Err() == nil {
		p.o.Log.Error("reading a callback delivery", "tenant", rq.tenant.Slug, "error", err.Error())
	}
	v := &deliveryView{URL: url}
	if err == nil {
		v.Delivery = x
		if x.State != store.DeliveryPending {
			v.Action = action
		}
	}
	return v
}

// callbacksView is the data of the callbacks page.
type callbacksView struct {
	Deliveries []*store.DeliveryItem
	State      string
	Next       string
}

// callbacksPage lists the tenant's callback deliveries, newest first,
// filtered by state.
func (p *Panel) callbacksPage(w http.ResponseWriter, r *http.Request, rq *request) {
	q := r.URL.Query()
	state := q.Get("state")
	switch state {
	case store.DeliveryPending, store.DeliveryDelivered, store.DeliveryFailed:
	default:
		state = ""
	}
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	ds, err := p.o.DB.Deliveries(r.Context(), rq.tenant.ID, state, before, CallbacksPage)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	cv := callbacksView{Deliveries: ds, State: state}
	if len(ds) == CallbacksPage {
		cv.Next = strconv.FormatInt(ds[len(ds)-1].ID, 10)
	}
	v := p.view(rq, "callbacks")
	v.Data = cv
	p.render(w, http.StatusOK, "callbacks", v)
}

// redeliverJob delivers the callback of a job again (store.DB.RedeliverJob).
func (p *Panel) redeliverJob(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	p.redeliver(w, rq, p.o.DB.RedeliverJob(r.Context(), rq.tenant.ID, j.ID), j.ID, rq.base+"/jobs/"+j.ID)
}

// redeliverBatch delivers the callback of a batch again.
func (p *Panel) redeliverBatch(w http.ResponseWriter, r *http.Request, rq *request) {
	b, _, ok := p.batch(w, r, rq)
	if !ok {
		return
	}
	p.redeliver(w, rq, p.o.DB.RedeliverBatch(r.Context(), rq.tenant.ID, b.ID), "batch "+b.ID, rq.base+"/batches/"+b.ID)
}

// redeliver answers a redelivery: on success it is recorded in the audit
// log and the browser goes back to the callbacks list (the form's
// from=list) or to the page of the job or batch.
func (p *Panel) redeliver(w http.ResponseWriter, rq *request, err error, target, page string) {
	switch {
	case err == nil:
	case errors.Is(err, store.ErrNotFound):
		p.fail(w, rq, http.StatusConflict, "error.no_delivery")
		return
	case errors.Is(err, store.ErrDeliveryPending):
		p.fail(w, rq, http.StatusConflict, "error.delivery_pending")
		return
	case errors.Is(err, store.ErrDeliveryGone):
		p.fail(w, rq, http.StatusGone, "error.expired")
		return
	default:
		p.internal(w, rq, err)
		return
	}
	p.audit(rq, store.AuditCallbackRedeliver, target, "")
	if rq.r.PostFormValue("from") == "list" {
		page = rq.base + "/callbacks?state=pending"
	}
	http.Redirect(w, rq.r, page, http.StatusSeeOther)
}

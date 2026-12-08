package panel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/tim-riep/invocheck/server/batches"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/store"
)

// batchRow is a batch of the list with its counts.
type batchRow struct {
	*store.Batch
	Status string
	Counts batches.Counts
}

// batchesView renders the batches page with an error.
func (p *Panel) batchesView(w http.ResponseWriter, rq *request, status int, errKey string) {
	bs, err := p.o.Jobs.Batches(rq.r.Context(), rq.tenant.ID, "", 100)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	rows := make([]batchRow, 0, len(bs))
	for _, b := range bs {
		js, err := p.o.Jobs.BatchJobs(rq.r.Context(), rq.tenant.ID, b.ID)
		if err != nil {
			p.internal(w, rq, err)
			return
		}
		c, _ := batches.State(js)
		rows = append(rows, batchRow{Batch: b, Status: jobs.BatchState(js), Counts: c})
	}
	v := p.view(rq, "batches")
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	v.Data = map[string]any{"Batches": rows, "MaxFiles": p.o.Batch.MaxFiles}
	p.render(w, status, "batches", v)
}

func (p *Panel) batchesPage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.batchesView(w, rq, http.StatusOK, "")
}

// uploadBatch queues the files of the form (invoices or ZIPs) as a batch
// and shows it.
func (p *Panel) uploadBatch(w http.ResponseWriter, r *http.Request, rq *request) {
	again := func(status int, key string) { p.batchesView(w, rq, status, key) }
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			again(http.StatusRequestEntityTooLarge, "batches.too_large")
			return
		}
		again(http.StatusBadRequest, "batches.no_file")
		return
	}
	defer r.MultipartForm.RemoveAll()
	u := &batches.Upload{}
	name := ""
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			p.internal(w, rq, err)
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, max(p.o.Batch.MaxFile, p.o.Batch.MaxBytes)+1))
		f.Close()
		if err != nil {
			p.internal(w, rq, err)
			return
		}
		if batches.IsZIP(data) && name == "" {
			name = fh.Filename
		}
		if err := u.AddFile(fh.Filename, data, p.o.Batch); err != nil {
			batchError(again, err)
			return
		}
	}
	if err := u.Done(); err != nil {
		again(http.StatusBadRequest, "batches.no_file")
		return
	}
	lang := r.FormValue("lang")
	if lang != "de" && lang != "en" {
		lang = rq.tenant.Language
	}
	n := len(u.Files)
	if err := p.o.Jobs.RoomFor(rq.tenant.ID, n); errors.Is(err, jobs.ErrBatchTooLarge) {
		again(http.StatusRequestEntityTooLarge, "batches.too_large")
		return
	} else if err != nil {
		w.Header().Set("Retry-After", "30")
		again(http.StatusTooManyRequests, "batches.queue_full")
		return
	}
	accepted := p.o.Limits.Now()
	var dones []func(bool)
	refund := func(yes bool) {
		for _, d := range dones {
			d(yes)
		}
	}
	for range n {
		done, no, err := p.o.Limits.AdmitAt(r.Context(), rq.tenant.ID, false, accepted)
		if err != nil || no != nil {
			refund(true)
			if err != nil {
				p.internal(w, rq, err)
				return
			}
			w.Header().Set("Retry-After", limits.RetryAfter(no.Retry))
			again(http.StatusTooManyRequests, "upload."+no.Code)
			return
		}
		dones = append(dones, done)
	}
	i := 0
	b, err := p.o.Jobs.SubmitBatch(context.WithoutCancel(r.Context()), jobs.BatchSubmission{
		TenantID: rq.tenant.ID, TenantSlug: rq.tenant.Slug, Name: name, Language: lang, HTML: true,
		Accepted: accepted, Files: n, Skipped: u.Skipped,
		Next: func() (string, []byte, error) {
			f := u.Files[i]
			i++
			data, err := f.Read()
			return f.Name, data, err
		},
	})
	refund(err != nil)
	switch {
	case errors.Is(err, jobs.ErrQueueFull) || errors.Is(err, jobs.ErrTenantQueueFull):
		w.Header().Set("Retry-After", "30")
		again(http.StatusTooManyRequests, "batches.queue_full")
		return
	case err != nil:
		var be *batches.Error
		if errors.As(err, &be) {
			batchError(again, err)
			return
		}
		p.internal(w, rq, err)
		return
	}
	http.Redirect(w, r, rq.base+"/batches/"+b.ID, http.StatusSeeOther)
}

// batchError shows an error of an upload.
func batchError(again func(int, string), err error) {
	switch {
	case errors.Is(err, batches.ErrTooLarge):
		again(http.StatusRequestEntityTooLarge, "batches.too_large")
	case errors.Is(err, batches.ErrEmpty):
		again(http.StatusBadRequest, "batches.no_file")
	default:
		again(http.StatusBadRequest, "batches.bad")
	}
}

// batch finds the batch of the path or answers 404 or 410.
func (p *Panel) batch(w http.ResponseWriter, r *http.Request, rq *request) (*store.Batch, []*store.Job, bool) {
	b, js, err := p.o.Jobs.Batch(r.Context(), rq.tenant.ID, r.PathValue("id"))
	if errors.Is(err, jobs.ErrExpired) {
		p.fail(w, rq, http.StatusGone, "error.expired")
		return nil, nil, false
	}
	if err != nil {
		p.notFoundOr(w, rq, err)
		return nil, nil, false
	}
	return b, js, true
}

func (p *Panel) batchPage(w http.ResponseWriter, r *http.Request, rq *request) {
	b, js, ok := p.batch(w, r, rq)
	if !ok {
		return
	}
	c, files := batches.State(js)
	v := p.view(rq, "batches")
	v.Title = v.T("batch.title")
	v.Data = map[string]any{"Batch": b, "Status": jobs.BatchState(js), "Counts": c, "Files": files}
	if b.CallbackURL != "" {
		x, err := p.o.DB.BatchDelivery(r.Context(), rq.tenant.ID, b.ID)
		v.Callback = p.delivery(rq, b.CallbackURL, x, err, rq.base+"/batches/"+b.ID+"/callback")
	}
	p.render(w, http.StatusOK, "batch", v)
}

// batchFile serves the summary of a batch: summary.json, results.csv or
// report.html, whose links go to the panel's reports of the jobs.
func (p *Panel) batchFile(w http.ResponseWriter, r *http.Request, rq *request) {
	file := r.PathValue("file")
	if file != "summary.json" && file != "results.csv" && file != "report.html" {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	b, js, ok := p.batch(w, r, rq)
	if !ok {
		return
	}
	s, err := batches.Summarise(r.Context(), p.o.Jobs, b, js)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	switch file {
	case "summary.json":
		h.Set("Content-Type", "application/json")
		h.Set("Content-Security-Policy", downloadCSP)
		h.Set("Content-Disposition", `attachment; filename="batch-`+b.ID+`.json"`)
		json.NewEncoder(w).Encode(s)
	case "results.csv":
		h.Set("Content-Type", "text/csv; charset=utf-8")
		h.Set("Content-Security-Policy", downloadCSP)
		h.Set("Content-Disposition", `attachment; filename="batch-`+b.ID+`.csv"`)
		batches.WriteCSV(w, s)
	default:
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", reportCSP)
		h.Set("X-Frame-Options", "SAMEORIGIN")
		batches.WriteHTML(w, s, func(id string) string {
			if !b.HTML {
				return ""
			}
			return rq.base + "/jobs/" + id + "/report.html"
		})
	}
}

func (p *Panel) deleteBatch(w http.ResponseWriter, r *http.Request, rq *request) {
	if err := p.o.Jobs.DeleteBatch(r.Context(), rq.tenant.ID, r.PathValue("id")); err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditJobDelete, "batch "+r.PathValue("id"), "")
	http.Redirect(w, r, rq.base+"/batches", http.StatusSeeOther)
}

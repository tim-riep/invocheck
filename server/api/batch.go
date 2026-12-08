package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/batches"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// BatchResponse is the JSON of a batch. Files is in GET /batches/{id}
// only.
type BatchResponse struct {
	ID        string               `json:"id"`
	Status    string               `json:"status"`
	URL       string               `json:"url"`
	InputName string               `json:"input_name,omitempty"`
	Language  string               `json:"language,omitempty"`
	HTML      bool                 `json:"html"`
	CreatedAt time.Time            `json:"created_at"`
	Counts    batches.Counts       `json:"counts"`
	Skipped   []store.Skipped      `json:"skipped,omitempty"`
	Links     map[string]string    `json:"links,omitempty"`
	Callback  *CallbackState       `json:"callback,omitempty"`
	Files     []batches.FileResult `json:"files,omitempty"`
}

// BatchListResponse is a page of batches; Next, if set, is the before=
// of the next page.
type BatchListResponse struct {
	Batches []BatchResponse `json:"batches"`
	Next    string          `json:"next,omitempty"`
}

func batchResponse(base string, b *store.Batch, js []*store.Job) BatchResponse {
	self := base + "/api/v1/batches/" + b.ID
	c, fs := batches.State(js)
	if b.Files > c.Files {
		// The batch is being written, or files were deleted.
		c.Files = b.Files
	}
	r := BatchResponse{ID: b.ID, Status: jobs.BatchState(js), URL: self, InputName: b.InputName, Language: b.Language,
		HTML: b.HTML, CreatedAt: b.CreatedAt, Counts: c, Skipped: b.Skipped, Files: fs}
	if r.Status != store.StateExpired {
		r.Links = map[string]string{"summary_json": self + "/summary.json", "results_csv": self + "/results.csv",
			"report_html": self + "/report.html"}
	}
	for i := range r.Files {
		r.Files[i].URL = base + "/api/v1/jobs/" + r.Files[i].JobID
	}
	return r
}

// batchLimits are the limits of an upload: the options', with a file at
// most the body.
func (o Options) batchLimits() batches.Limits {
	return o.Batch
}

// submitBatch is POST /batches: the files of a ZIP or a multipart form
// are queued as jobs of one batch, and the answer is 202.
func (o Options) submitBatch(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	u, params, name, err := o.readBatch(r)
	if err != nil {
		var be *batches.Error
		var mbe *http.MaxBytesError
		switch {
		case errors.As(err, &mbe):
			httpx.Error(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("the request is larger than %d bytes", mbe.Limit))
		case errors.As(err, &be) && errors.Is(err, batches.ErrTooLarge):
			httpx.Error(w, http.StatusRequestEntityTooLarge, "batch_too_large", be.Message)
		case errors.As(err, &be):
			httpx.Error(w, http.StatusBadRequest, "bad_batch", be.Message)
		case errors.Is(err, errMediaType):
			httpx.Error(w, http.StatusUnsupportedMediaType, "unsupported_media_type", err.Error())
		default:
			httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		}
		return
	}
	cb := params("callback_url")
	if cb == "" {
		cb = r.Header.Get("X-Callback-Url")
	}
	if cb != "" && !o.checkCallback(w, r, t.ID, t.Slug, cb) {
		return
	}
	lang := params("lang")
	switch lang {
	case "":
		lang = t.Language
	case "de", "en":
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "lang: use de or en")
		return
	}
	withHTML := true
	if h := params("html"); h != "" {
		if withHTML, err = strconv.ParseBool(h); err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "html: use 1 or 0")
			return
		}
	}
	n := len(u.Files)
	if err := o.Jobs.RoomFor(t.ID, n); errors.Is(err, jobs.ErrBatchTooLarge) {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "batch_too_large",
			fmt.Sprintf("the batch has %d files; the queue holds at most %d of this tenant", n, o.Jobs.Capacity()))
		return
	} else if queueFull(w, err) {
		return
	}
	// Each file counts against the daily quota, as a job does; a batch
	// beyond what is left of it is refused whole.
	accepted := o.Limits.Now()
	dones := make([]func(bool), 0, n)
	refund := func(yes bool) {
		for _, d := range dones {
			d(yes)
		}
	}
	for range n {
		done := o.admit(w, r, t.ID, false, accepted)
		if done == nil {
			refund(true)
			return
		}
		dones = append(dones, done)
	}
	i := 0
	b, err := o.Jobs.SubmitBatch(r.Context(), jobs.BatchSubmission{
		TenantID: t.ID, TenantSlug: t.Slug, Name: name, Language: lang, HTML: withHTML, Accepted: accepted,
		Files: n, Skipped: u.Skipped, CallbackURL: cb,
		Next: func() (string, []byte, error) {
			f := u.Files[i]
			i++
			data, err := f.Read()
			return f.Name, data, err
		},
	})
	refund(err != nil)
	if queueFull(w, err) {
		return
	}
	var be *batches.Error
	if errors.As(err, &be) {
		httpx.Error(w, http.StatusBadRequest, "bad_batch", be.Message)
		return
	}
	if err != nil {
		o.internal(w, r, err, "submitting a batch", "the batch could not be stored", "tenant", t.Slug)
		return
	}
	httpx.AddLogAttrs(r.Context(), slog.String("tenant", t.Slug), slog.String("batch_id", b.ID), slog.Int("files", n))
	self := tenancy.Base(r.Context()) + "/api/v1/batches/" + b.ID
	w.Header().Set("Location", self)
	httpx.JSON(w, http.StatusAccepted, struct {
		ID      string          `json:"id"`
		Status  string          `json:"status"`
		URL     string          `json:"url"`
		Files   int             `json:"files"`
		Skipped []store.Skipped `json:"skipped,omitempty"`
	}{b.ID, store.StateRunning, self, n, b.Skipped})
}

var errMediaType = errors.New("send the batch as application/zip or multipart/form-data with the files")

// readBatch reads the upload of a batch: a ZIP body, or a multipart form
// whose file parts are invoices or ZIPs. params returns a parameter of
// the query, else of the form; name is the name of the upload.
func (o Options) readBatch(r *http.Request) (*batches.Upload, func(string) string, string, error) {
	q := r.URL.Query()
	form := map[string]string{}
	params := func(k string) string {
		if v := q.Get(k); v != "" {
			return v
		}
		return form[k]
	}
	l := o.batchLimits()
	mt, mp, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return nil, params, "", errMediaType
	}
	switch mt {
	case "application/zip", "application/x-zip-compressed", "application/octet-stream":
		data, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, params, "", err
		}
		if !batches.IsZIP(data) {
			return nil, params, "", &batches.Error{Kind: batches.ErrBad, Message: "the body is not a ZIP archive"}
		}
		u, err := batches.ReadZIP(data, l)
		return u, params, q.Get("name"), err
	case "multipart/form-data":
		if mp["boundary"] == "" {
			return nil, params, "", errors.New("multipart/form-data without boundary")
		}
		mr, err := r.MultipartReader()
		if err != nil {
			return nil, params, "", err
		}
		u := &batches.Upload{}
		var name string
		parts := 0
		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, params, "", err
			}
			if parts++; parts > batches.MaxEntries*l.MaxFiles {
				return nil, params, "", &batches.Error{Kind: batches.ErrTooLarge, Message: fmt.Sprintf("the form has more than %d parts", batches.MaxEntries*l.MaxFiles)}
			}
			switch field := p.FormName(); {
			case field == "lang" || field == "html" || field == "callback_url" || field == "name":
				limit := int64(256)
				if field == "callback_url" {
					limit = callback.MaxURL + 1
				}
				b, err := io.ReadAll(io.LimitReader(p, limit))
				if err != nil {
					return nil, params, "", err
				}
				form[field] = strings.TrimSpace(string(b))
			case p.FileName() != "" || field == "files" || field == "file" || field == "invoice":
				// One byte more than a file may have tells it is too
				// large without reading it all.
				data, err := io.ReadAll(io.LimitReader(p, max(l.MaxFile, l.MaxBytes)+1))
				if err != nil {
					return nil, params, "", err
				}
				if batches.IsZIP(data) && name == "" {
					name = p.FileName()
				}
				if err := u.AddFile(p.FileName(), data, l); err != nil {
					return nil, params, "", err
				}
			default:
				if _, err := io.Copy(io.Discard, p); err != nil {
					return nil, params, "", err
				}
			}
		}
		if form["name"] != "" {
			name = form["name"]
		}
		return u, params, name, u.Done()
	default:
		return nil, params, "", errMediaType
	}
}

// getBatch finds the batch of the path with its jobs and answers 404 or
// 410 if it cannot be served.
func (o Options) getBatch(w http.ResponseWriter, r *http.Request) (*store.Batch, []*store.Job) {
	t := tenancy.FromContext(r.Context())
	b, js, err := o.Jobs.Batch(r.Context(), t.ID, r.PathValue("id"))
	switch {
	case err == nil:
		httpx.AddLogAttrs(r.Context(), slog.String("tenant", t.Slug), slog.String("batch_id", b.ID))
		return b, js
	case errors.Is(err, jobs.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such batch")
	case errors.Is(err, jobs.ErrExpired):
		httpx.Error(w, http.StatusGone, "expired", "the batch has expired and its files are deleted")
	default:
		o.internal(w, r, err, "reading a batch", "the batch could not be read", "tenant", t.Slug)
	}
	return nil, nil
}

// batch is GET /batches/{id}.
func (o Options) batch(w http.ResponseWriter, r *http.Request) {
	b, js := o.getBatch(w, r)
	if b == nil {
		return
	}
	resp := batchResponse(tenancy.Base(r.Context()), b, js)
	if b.CallbackURL != "" && o.Callbacks != nil {
		resp.Callback = &CallbackState{URL: b.CallbackURL, State: "waiting", MaxAttempts: o.Callbacks.Attempts()}
		x, err := o.Callbacks.BatchDelivery(r.Context(), b.TenantID, b.ID)
		switch {
		case err == nil:
			c := resp.Callback
			c.State, c.Attempts, c.LastAt, c.LastStatus, c.LastError, c.DoneAt = x.State, x.Attempts, x.LastAt, x.LastStatus, x.LastError, x.DoneAt
			if x.State == store.DeliveryPending {
				c.NextAt = &x.NextAt
			}
		case !errors.Is(err, store.ErrNotFound) && r.Context().Err() == nil:
			o.Log.Error("reading a callback delivery", "batch_id", b.ID, "error", err.Error())
		}
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// BatchCallbackBody returns the body of a batch's delivery: the JSON of
// GET /batches/{id} without the callback state. base gives the prefix of
// a tenant's API.
func BatchCallbackBody(base func(slug string) string) callback.BatchBodyFunc {
	return func(ctx context.Context, b *store.Batch, js []*store.Job) ([]byte, error) {
		return json.Marshal(batchResponse(base(b.TenantSlug), b, js))
	}
}

// batchSummary serves the summary of a batch as JSON, CSV or HTML.
func (o Options) batchSummary(format string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, js := o.getBatch(w, r)
		if b == nil {
			return
		}
		s, err := batches.Summarise(r.Context(), o.Jobs, b, js)
		if err != nil {
			o.internal(w, r, err, "summarising a batch", "the batch could not be summarised", "batch_id", b.ID)
			return
		}
		base := tenancy.Base(r.Context())
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "private, no-store")
		switch format {
		case "json":
			for i := range s.Files {
				s.Files[i].URL = base + "/api/v1/jobs/" + s.Files[i].JobID
			}
			httpx.JSON(w, http.StatusOK, s)
		case "csv":
			h.Set("Content-Type", "text/csv; charset=utf-8")
			h.Set("Content-Disposition", `attachment; filename="batch-`+b.ID+`.csv"`)
			batches.WriteCSV(w, s)
		default:
			h.Set("Content-Type", "text/html; charset=utf-8")
			h.Set("Content-Security-Policy", htmlCSP)
			h.Set("Referrer-Policy", "no-referrer")
			batches.WriteHTML(w, s, func(id string) string {
				if !b.HTML {
					return ""
				}
				return base + "/api/v1/jobs/" + id + "/report.html"
			})
		}
	}
}

// listBatches is GET /batches?limit=&before=.
func (o Options) listBatches(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	q := r.URL.Query()
	limit := defaultPage
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxPage {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "limit: use 1 to "+strconv.Itoa(maxPage))
			return
		}
		limit = n
	}
	bs, err := o.Jobs.Batches(r.Context(), t.ID, q.Get("before"), limit+1)
	if errors.Is(err, jobs.ErrNotFound) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "before: no such batch")
		return
	}
	if err != nil {
		o.internal(w, r, err, "listing batches", "the batches could not be listed", "tenant", t.Slug)
		return
	}
	resp := BatchListResponse{Batches: []BatchResponse{}}
	base := tenancy.Base(r.Context())
	for i, b := range bs {
		if i == limit {
			resp.Next = bs[i-1].ID
			break
		}
		js, err := o.Jobs.BatchJobs(r.Context(), t.ID, b.ID)
		if err != nil {
			o.internal(w, r, err, "listing batches", "the batches could not be listed", "tenant", t.Slug)
			return
		}
		br := batchResponse(base, b, js)
		br.Files = nil
		resp.Batches = append(resp.Batches, br)
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// deleteBatch is DELETE /batches/{id}: the batch and its jobs, 204.
func (o Options) deleteBatch(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	err := o.Jobs.DeleteBatch(r.Context(), t.ID, r.PathValue("id"))
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, jobs.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such batch")
	default:
		o.internal(w, r, err, "deleting a batch", "the batch could not be deleted", "tenant", t.Slug)
	}
}

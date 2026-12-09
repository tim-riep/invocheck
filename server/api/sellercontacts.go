package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Seller contacts: the tenant's own address of a seller for the report
// mails (POST /jobs/{id}/mail without to, the automatic report mails)
// and whether the automatic report mails leave it out.

// SellerContactStore keeps the seller contacts (store.DB).
type SellerContactStore interface {
	PutSellerContact(ctx context.Context, tenantID int64, id string, row store.SellerContactRow, by string) (*store.SellerContact, bool, error)
	SellerContacts(ctx context.Context, tenantID int64) ([]*store.SellerContact, error)
	SellerContactOf(ctx context.Context, tenantID int64, name string) (*store.SellerContact, error)
	DeleteSellerContact(ctx context.Context, tenantID int64, id string) (string, error)
	ImportSellerContacts(ctx context.Context, tenantID int64, rows []store.SellerContactRow, newID func() string, by string) (store.SellerContactImport, error)
	AddAudit(ctx context.Context, e *store.AuditEvent) error
}

// SellerContactRequest is the body of PUT /seller-contacts.
type SellerContactRequest struct {
	// Seller is the seller's name as in its invoices (BT-27); case and
	// spaces do not matter.
	Seller string `json:"seller"`
	// Email is where its report mails go ("" the address in the invoice).
	Email string `json:"email"`
	// AutoMail false leaves the seller out of the automatic report mails
	// (absent: true).
	AutoMail *bool `json:"auto_mail,omitempty"`
	// Assignee is the address of the enabled user responsible for the
	// seller, to whom its invalid and rejected checks are assigned when
	// they end ("" nobody; absent: as it was).
	Assignee *string `json:"assignee,omitempty"`
}

// SellerContactResponse is a seller contact.
type SellerContactResponse struct {
	ID        string    `json:"id"`
	Seller    string    `json:"seller"`
	Email     string    `json:"email"`
	AutoMail  bool      `json:"auto_mail"`
	Assignee  string    `json:"assignee"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SellerContactListResponse is the body of GET /seller-contacts.
type SellerContactListResponse struct {
	Contacts []SellerContactResponse `json:"contacts"`
}

func sellerContactResponse(c *store.SellerContact) SellerContactResponse {
	return SellerContactResponse{ID: c.ID, Seller: c.Name, Email: c.Email, AutoMail: !c.NoAutoMail, Assignee: c.Assignee, UpdatedBy: c.UpdatedBy, UpdatedAt: c.UpdatedAt}
}

// listSellerContacts is GET /seller-contacts: JSON, or with format=csv
// (or Accept: text/csv) a CSV file that POST /seller-contacts/import
// takes back.
func (o Options) listSellerContacts(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	cs, err := o.SellerContacts.SellerContacts(r.Context(), t.ID)
	if err != nil {
		o.internal(w, r, err, "listing seller contacts", "the seller contacts could not be listed", "tenant", t.Slug)
		return
	}
	if f := r.URL.Query().Get("format"); f == "csv" || (f == "" && strings.HasPrefix(r.Header.Get("Accept"), "text/csv")) {
		h := w.Header()
		h.Set("Content-Type", "text/csv; charset=utf-8")
		h.Set("Content-Disposition", `attachment; filename="invocheck-seller-contacts-`+t.Slug+`.csv"`)
		h.Set("X-Content-Type-Options", "nosniff")
		WriteSellerContactsCSV(w, cs)
		return
	}
	resp := SellerContactListResponse{Contacts: []SellerContactResponse{}}
	for _, c := range cs {
		resp.Contacts = append(resp.Contacts, sellerContactResponse(c))
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// putSellerContact is PUT /seller-contacts: it sets the contact of the
// seller, replacing the one of the same name (200) or adding one (201).
func (o Options) putSellerContact(w http.ResponseWriter, r *http.Request) {
	var req SellerContactRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with seller, and optionally email, auto_mail and assignee")
		return
	}
	name := strings.TrimSpace(req.Seller)
	if store.SellerKey(name) == "" || len(name) > store.MaxSellerName || !store.Storable(name) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "seller: the seller's name, at most "+strconv.Itoa(store.MaxSellerName)+" bytes")
		return
	}
	email := store.NormalizeEmail(strings.TrimSpace(req.Email))
	if email != "" && !ValidMailAddress(email) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "email: one e-mail address, or empty for the address in the invoice")
		return
	}
	noAuto := req.AutoMail != nil && !*req.AutoMail
	t := tenancy.FromContext(r.Context())
	by := shareActor(r)
	row := store.SellerContactRow{Name: name, Email: email, NoAutoMail: noAuto, KeepAssignee: req.Assignee == nil}
	if req.Assignee != nil {
		row.Assignee = *req.Assignee
	}
	c, added, err := o.SellerContacts.PutSellerContact(r.Context(), t.ID, httpx.NewID(), row, by)
	switch {
	case errors.Is(err, store.ErrBadAssignee):
		httpx.Error(w, http.StatusBadRequest, "no_such_user", "assignee: no enabled user of the tenant has this address")
		return
	case errors.Is(err, store.ErrTooManySellerContacts):
		httpx.Error(w, http.StatusConflict, "too_many_contacts", "at most "+strconv.Itoa(store.MaxSellerContacts)+" seller contacts a tenant")
		return
	case errors.Is(err, store.ErrBadSellerContact):
		httpx.Error(w, http.StatusBadRequest, "bad_request", "seller: the name cannot be stored")
		return
	case err != nil:
		o.internal(w, r, err, "storing a seller contact", "the seller contact could not be stored", "tenant", t.Slug)
		return
	}
	o.auditContact(r, t.ID, by, store.AuditSellerContact, c.Name, store.SellerContactDetail(c))
	status := http.StatusOK
	if added {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, sellerContactResponse(c))
}

// ContactsImportResponse is the body of POST /seller-contacts/import.
type ContactsImportResponse = store.SellerContactImport

// ContactsImportError is the body of a CSV file with lines that cannot
// be imported: the error and the lines.
type ContactsImportError struct {
	httpx.ErrorBody
	Lines []CSVError `json:"lines"`
}

// importSellerContacts is POST /seller-contacts/import: a CSV file of
// contacts (the body, or the field file of a form) sets them all, or
// none when a line cannot be imported.
func (o Options) importSellerContacts(w http.ResponseWriter, r *http.Request) {
	var body io.Reader = r.Body
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, MaxContactsCSV+64<<10)
		f, _, err := r.FormFile("file")
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "the form needs the CSV file in the field file")
			return
		}
		defer f.Close()
		body = f
	}
	t := tenancy.FromContext(r.Context())
	rows, lines, err := ParseSellerContactsCSV(body)
	switch {
	case errors.Is(err, ErrContactsCSV):
		httpx.Error(w, http.StatusBadRequest, "bad_csv", err.Error())
		return
	case err != nil:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the CSV file could not be read")
		return
	case len(lines) > 0:
		var b ContactsImportError
		b.Error.Code, b.Error.Message, b.Lines = "bad_csv", "lines of the CSV file cannot be imported; nothing was imported", lines
		httpx.JSON(w, http.StatusBadRequest, b)
		return
	}
	by := shareActor(r)
	res, err := o.SellerContacts.ImportSellerContacts(r.Context(), t.ID, rows, httpx.NewID, by)
	var bad *store.AssigneeError
	switch {
	case errors.As(err, &bad):
		httpx.Error(w, http.StatusBadRequest, "no_such_user", "assignee "+bad.Email+": no enabled user of the tenant has this address; nothing was imported")
		return
	case errors.Is(err, store.ErrTooManySellerContacts):
		httpx.Error(w, http.StatusConflict, "too_many_contacts", "at most "+strconv.Itoa(store.MaxSellerContacts)+" seller contacts a tenant; nothing was imported")
		return
	case errors.Is(err, store.ErrBadSellerContact):
		httpx.Error(w, http.StatusBadRequest, "bad_csv", "a seller's name cannot be stored; nothing was imported")
		return
	case err != nil:
		o.internal(w, r, err, "importing seller contacts", "the seller contacts could not be imported", "tenant", t.Slug)
		return
	}
	o.auditContact(r, t.ID, by, store.AuditSellerContactImp, "", ContactsImportDetail(res))
	httpx.JSON(w, http.StatusOK, res)
}

// ContactsImportDetail is the audit log's detail of an import.
func ContactsImportDetail(res store.SellerContactImport) string {
	return "added=" + strconv.Itoa(res.Added) + " changed=" + strconv.Itoa(res.Changed) + " unchanged=" + strconv.Itoa(res.Unchanged)
}

// deleteSellerContact is DELETE /seller-contacts/{id}.
func (o Options) deleteSellerContact(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	id := r.PathValue("id")
	name, err := o.SellerContacts.DeleteSellerContact(r.Context(), t.ID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such seller contact")
		return
	case err != nil:
		o.internal(w, r, err, "deleting a seller contact", "the seller contact could not be deleted", "tenant", t.Slug)
		return
	}
	o.auditContact(r, t.ID, shareActor(r), store.AuditSellerContactDel, name, "contact="+id)
	w.WriteHeader(http.StatusNoContent)
}

func (o Options) auditContact(r *http.Request, tenantID int64, actor, action, target, detail string) {
	e := &store.AuditEvent{TenantID: tenantID, Actor: actor, Action: action, Target: target, Detail: detail, IP: httpx.ClientAddr(r)}
	if err := o.SellerContacts.AddAudit(context.WithoutCancel(r.Context()), e); err != nil {
		o.Log.Error("audit log", "action", action, "error", err.Error())
	}
}

// contactsOn reports whether the report mails use the seller contacts.
func (o Options) contactsOn() bool {
	return o.Notify != nil && o.ReportMails != nil && o.SellerContacts != nil
}

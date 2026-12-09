package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// The user responsible for a seller: chosen on the contact's form among
// the tenant's enabled users, shown on the Sellers page, set and kept by
// the API, refused for an unknown user, read and written by the CSV
// import and export; the seller's invalid checks are then assigned to
// the user (by "seller contact <name>"), its valid ones not.
func TestSellerAssigneeApp(t *testing.T) {
	var nt *notify.Notifier
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		nt = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: 1, Security: "plain", From: "x@platform.test"}})
		d.Notify, d.ReportMails = nt, db
	})
	f.pn.SetNotify(nt)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	const (
		invalid = "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml"
		valid   = "../../tests/scenarios/architect-final-fee-attachments/valid-ubl.xml"
	)
	first := f.checkHTML(t, "acme", invalid, false)
	j0, err := f.db.Job(ctx, acme.ID, first)
	if err != nil || j0.Summary.Invoice.Seller == "" || j0.Assignee != nil {
		t.Fatalf("first check %+v %v", j0, err)
	}
	seller := j0.Summary.Invoice.Seller

	// The panel's form offers the enabled users.
	b := f.english(t)
	b.login("acme", "member@acme.test")
	_, body := b.get("/acme/panel/sellers/contact?name=" + url.QueryEscape(seller))
	if !strings.Contains(body, `name="assignee"`) || !strings.Contains(body, `<option value="owner@acme.test">`) || strings.Contains(body, "owner@beta.test") {
		t.Fatalf("contact form:\n%.3000s", body)
	}
	resp, body := b.post("/acme/panel/sellers/contacts", url.Values{"name": {seller}, "assignee": {"nobody@acme.test"}})
	wantStatus(t, "unknown user", resp, body, 400)
	if !strings.Contains(body, "No enabled user of the tenant has this address.") {
		t.Fatalf("unknown user:\n%.3000s", body)
	}
	resp, body = b.post("/acme/panel/sellers/contacts", url.Values{"name": {seller}, "assignee": {"Owner@acme.test"}})
	wantStatus(t, "contact", resp, body, 303)
	if _, body = b.get("/acme/panel/sellers"); !strings.Contains(body, "responsible: owner@acme.test") {
		t.Fatalf("sellers page:\n%.5000s", body)
	}
	if _, body = b.get("/acme/panel/sellers/contact?name=" + url.QueryEscape(seller)); !strings.Contains(body, `<option value="owner@acme.test" selected>`) {
		t.Fatalf("stored contact's form:\n%.3000s", body)
	}

	// The seller's next invalid check is the owner's, the valid one nobody's.
	id := f.checkHTML(t, "acme", invalid, false)
	var j api.JobResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+id, "", &j); resp.StatusCode != 200 || j.Assignee == nil ||
		j.Assignee.Email != "owner@acme.test" || j.Assignee.By != store.SellerAssignedPrefix+seller {
		t.Fatalf("invalid check: %d %+v", resp.StatusCode, j.Assignee)
	}
	if _, body = b.get("/acme/panel/jobs/" + id); !strings.Contains(body, "assigned by seller contact ") {
		t.Fatalf("job page:\n%.5000s", body)
	}
	ok := f.checkHTML(t, "acme", valid, false)
	if jv, _ := f.db.Job(ctx, acme.ID, ok); jv.Assignee != nil {
		t.Fatalf("valid check assigned: %+v", jv.Assignee)
	}

	// The API: absent keeps the user, an unknown one is refused, "" is nobody.
	var c api.SellerContactResponse
	if resp := f.apiJSON(t, "PUT", "acme", "/seller-contacts", `{"seller":"`+seller+`","email":"ar@seller.test"}`, &c); resp.StatusCode != 200 || c.Assignee != "owner@acme.test" {
		t.Fatalf("kept: %d %+v", resp.StatusCode, c)
	}
	req, _ := http.NewRequest("PUT", f.URL+"/acme/api/v1/seller-contacts", strings.NewReader(`{"seller":"`+seller+`","assignee":"owner@beta.test"}`))
	req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
	r, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var e httpx.ErrorBody
	json.NewDecoder(r.Body).Decode(&e)
	r.Body.Close()
	if r.StatusCode != 400 || e.Error.Code != "no_such_user" {
		t.Fatalf("other tenant's user: %d %+v", r.StatusCode, e)
	}
	if resp := f.apiJSON(t, "PUT", "acme", "/seller-contacts", `{"seller":"`+seller+`","assignee":"member@acme.test"}`, &c); resp.StatusCode != 200 || c.Assignee != "member@acme.test" {
		t.Fatalf("member: %d %+v", resp.StatusCode, c)
	}

	// The CSV export has the user; an import of an unknown one changes nothing.
	resp, body = b.get("/acme/panel/sellers/contacts.csv")
	if resp.StatusCode != 200 || !strings.Contains(body, ",assignee,") || !strings.Contains(body, ",member@acme.test,") {
		t.Fatalf("export: %s\n%s", resp.Status, body)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("csrf", b.csrf)
	fw, _ := mw.CreateFormFile("file", "c.csv")
	io.WriteString(fw, "seller;zuständig\nNew Seller;owner@acme.test\n"+seller+";ghost@acme.test\n")
	mw.Close()
	req, _ = http.NewRequest("POST", f.URL+"/acme/panel/sellers/contacts/import", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, body = b.do(req)
	if resp.StatusCode != 400 || !strings.Contains(body, "ghost@acme.test") || !strings.Contains(body, "nothing was imported") {
		t.Fatalf("import of an unknown user: %s\n%.3000s", resp.Status, body)
	}
	if cs, _ := f.db.SellerContacts(ctx, acme.ID); len(cs) != 1 {
		t.Fatalf("imported %v", cs)
	}
	req, _ = http.NewRequest("POST", f.URL+"/acme/api/v1/seller-contacts/import", strings.NewReader("seller,assignee\n"+seller+",\n"))
	req.Header.Set("Content-Type", "text/csv")
	req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
	if r, err := f.Client().Do(req); err != nil || r.StatusCode != 200 {
		t.Fatalf("import of nobody: %v %v", r, err)
	}
	if c, _ := f.db.SellerContactOf(ctx, acme.ID, seller); c.Assignee != "" {
		t.Fatalf("nobody: %+v", c)
	}
	id = f.checkHTML(t, "acme", invalid, false)
	if jn, _ := f.db.Job(ctx, acme.ID, id); jn.Assignee != nil {
		t.Fatalf("assigned with nobody responsible: %+v", jn.Assignee)
	}
}

// Without the platform's SMTP server the API keeps the seller contacts
// too, for the responsible users, and the seller's invalid checks are
// assigned.
func TestSellerAssigneeNoMail(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	first := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml", false)
	j, _ := f.db.Job(ctx, acme.ID, first)
	var c api.SellerContactResponse
	body, _ := json.Marshal(map[string]string{"seller": j.Summary.Invoice.Seller, "assignee": "member@acme.test"})
	if resp := f.apiJSON(t, "PUT", "acme", "/seller-contacts", string(body), &c); resp.StatusCode != 201 || c.Assignee != "member@acme.test" {
		t.Fatalf("put: %d %+v", resp.StatusCode, c)
	}
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/"+first+"/mail", `{}`, nil); resp.StatusCode != 404 {
		t.Fatalf("report mails without an SMTP server: %d", resp.StatusCode)
	}
	id := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml", false)
	if j, _ := f.db.Job(ctx, acme.ID, id); j.Assignee == nil || j.Assignee.Email != "member@acme.test" {
		t.Fatalf("not assigned: %+v", j.Assignee)
	}
}

// The contact's form keeps a responsible user disabled since: it is
// offered, selected, and saving the contact keeps it (review CE2).
func TestSellerAssigneeDisabledForm(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	const seller = "Disabled Seller GmbH"
	if _, _, err := f.db.PutSellerContact(ctx, acme.ID, "c1", store.SellerContactRow{Name: seller, Assignee: "member@acme.test"}, "test"); err != nil {
		t.Fatal(err)
	}
	m, err := f.db.UserByEmail(ctx, acme.ID, "member@acme.test")
	if err != nil {
		t.Fatal(err)
	}
	b := f.english(t)
	b.login("acme", "owner@acme.test")
	if err := f.db.SetUserEnabled(ctx, acme.ID, m.ID, false); err != nil {
		t.Fatal(err)
	}
	_, body := b.get("/acme/panel/sellers/contact?name=" + url.QueryEscape(seller))
	if !strings.Contains(body, `<option value="member@acme.test" selected>member@acme.test (disabled`) {
		t.Fatalf("contact form:\n%.3000s", body)
	}
	// A browser posts the selected option.
	resp, body := b.post("/acme/panel/sellers/contacts", url.Values{"name": {seller}, "email": {"ar@seller.test"}, "assignee": {"member@acme.test"}})
	wantStatus(t, "save", resp, body, 303)
	if c, err := f.db.SellerContactOf(ctx, acme.ID, seller); err != nil || c.Assignee != "member@acme.test" || c.Email != "ar@seller.test" {
		t.Fatalf("contact %+v %v", c, err)
	}
	// An address of no user of the tenant is not offered as disabled.
	resp, body = b.post("/acme/panel/sellers/contacts", url.Values{"name": {seller}, "assignee": {"ghost@acme.test"}})
	wantStatus(t, "ghost", resp, body, 400)
	if strings.Contains(body, "ghost@acme.test (disabled") {
		t.Fatalf("ghost offered:\n%.3000s", body)
	}
}

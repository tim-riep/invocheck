package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// Seller contacts: set on the Sellers page (refused without a name or
// with a bad address), shown there; the mail form of a check proposes
// the contact's address; the automatic report mails go to it instead of
// the invoice's (also where the invoice gives none) and leave out a
// seller whose contact says so; deleted, audited; another tenant's
// contact is not touched.
func TestSellerContacts(t *testing.T) {
	mb := &flakyMailbox{}
	srv := smtp.NewServer(mb)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	var nt *notify.Notifier
	f := newPanelServerDeps(t, func(c *config.Config) { c.HTTP.PublicURL = "https://invocheck.test" }, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		nt = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
			Security: "plain", From: "invocheck@platform.test"}})
		d.Notify, d.ReportMails = nt, db
	})
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	beta, _ := f.db.TenantBySlug(ctx, "beta")
	const (
		withAddress = "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml"
		noAddress   = "../../tests/scenarios/advance-payment/invalid-line-category-ubl.xml"
		leftOut     = "../../tests/scenarios/azores-hotel-supplier-16-9-4/invalid-discount-at-16-ubl.xml"
	)
	b := f.english(t)
	b.login("acme", "member@acme.test")

	// Without the platform's SMTP server the contacts name only the
	// responsible user; an address set before is kept.
	if _, body := b.get("/acme/panel/sellers"); !strings.Contains(body, `id="contacts"`) {
		t.Fatal("no contacts without an SMTP server")
	}
	if resp, body := b.get("/acme/panel/sellers/contact"); resp.StatusCode != 200 || strings.Contains(body, `type="email" name="email"`) || !strings.Contains(body, `name="assignee"`) {
		t.Fatalf("contact page without an SMTP server: %s\n%.3000s", resp.Status, body)
	}
	if _, _, err := f.db.PutSellerContact(ctx, acme.ID, "kept", store.SellerContactRow{Name: "Kept Ltd", Email: "ar@kept.test", NoAutoMail: true}, "x"); err != nil {
		t.Fatal(err)
	}
	if _, body := b.get("/acme/panel/sellers/contact?name=Kept+Ltd"); !strings.Contains(body, `<input type="hidden" name="email" value="ar@kept.test">`) {
		t.Fatalf("contact page without an SMTP server drops the address:\n%.3000s", body)
	}
	resp, body := b.post("/acme/panel/sellers/contacts", url.Values{"name": {"Kept Ltd"}, "email": {"ar@kept.test"}, "no_auto_mail": {"1"}, "assignee": {"member@acme.test"}})
	wantStatus(t, "contact without an SMTP server", resp, body, 303)
	if c, _ := f.db.SellerContactOf(ctx, acme.ID, "kept ltd"); c.Email != "ar@kept.test" || !c.NoAutoMail || c.Assignee != "member@acme.test" {
		t.Fatalf("contact without an SMTP server %+v", c)
	}
	if _, body := b.get("/acme/panel/sellers"); !strings.Contains(body, "responsible: member@acme.test") || strings.Contains(body, "ar@kept.test") {
		t.Fatalf("sellers page without an SMTP server:\n%.5000s", body)
	}
	f.db.DeleteSellerContact(ctx, acme.ID, "kept")
	f.pn.SetNotify(nt)

	seller := func(id string) string {
		t.Helper()
		j, err := f.db.Job(ctx, acme.ID, id)
		if err != nil || j.Summary.Invoice.Seller == "" {
			t.Fatalf("job %s: %+v %v", id, j, err)
		}
		return j.Summary.Invoice.Seller
	}
	first := f.checkHTML(t, "acme", noAddress, true)
	noAddrSeller := seller(first)
	f.clock.Advance(time.Second)
	firstLeft := f.checkHTML(t, "acme", leftOut, true)
	leftSeller := seller(firstLeft)

	// The Sellers page offers a contact for each seller.
	_, body = b.get("/acme/panel/sellers")
	if !strings.Contains(body, `id="contacts"`) || strings.Count(body, ">set contact</a>") != 2 {
		t.Fatalf("sellers page without contacts:\n%.4000s", body)
	}
	_, body = b.get("/acme/panel/sellers/contact?name=" + url.QueryEscape(noAddrSeller))
	if !strings.Contains(body, `name="email"`) || !strings.Contains(body, `value="`+noAddrSeller+`"`) {
		t.Fatalf("contact form:\n%.3000s", body)
	}
	for _, bad := range []url.Values{
		{"name": {"  "}, "email": {"ap@seller.test"}},
		{"name": {noAddrSeller}, "email": {"not an address"}},
		{"name": {strings.Repeat("x", store.MaxSellerName+1)}},
	} {
		resp, body := b.post("/acme/panel/sellers/contacts", bad)
		wantStatus(t, "bad contact", resp, body, 400)
	}
	// Other letters and spaces name the same seller.
	resp, body = b.post("/acme/panel/sellers/contacts", url.Values{"name": {"  " + strings.ToUpper(noAddrSeller) + " "}, "email": {" AR@Seller.test "}})
	wantStatus(t, "contact", resp, body, 303)
	resp, body = b.post("/acme/panel/sellers/contacts", url.Values{"name": {leftSeller}, "no_auto_mail": {"1"}})
	wantStatus(t, "left out", resp, body, 303)
	_, body = b.get("/acme/panel/sellers")
	if !strings.Contains(body, "ar@seller.test") || !strings.Contains(body, "no automatic mails") {
		t.Fatalf("sellers page without the contacts:\n%.5000s", body)
	}
	c, err := f.db.SellerContactOf(ctx, acme.ID, noAddrSeller)
	if err != nil || c.Email != "ar@seller.test" || c.NoAutoMail || c.UpdatedBy != "member@acme.test" {
		t.Fatalf("contact %+v %v", c, err)
	}
	if _, err := f.db.SellerContactOf(ctx, beta.ID, noAddrSeller); err == nil {
		t.Fatal("beta has acme's contact")
	}
	// The form shows the contact as stored.
	_, body = b.get("/acme/panel/sellers/contact?name=" + url.QueryEscape(leftSeller))
	if !strings.Contains(body, `name="no_auto_mail" value="1" checked`) || !strings.Contains(body, "/sellers/contacts/") {
		t.Fatalf("contact form of a stored contact:\n%.3000s", body)
	}

	// The mail form of a check proposes the contact's address, though
	// the invoice gives none.
	if _, body = b.get("/acme/panel/jobs/" + first); !strings.Contains(body, `value="ar@seller.test"`) {
		t.Errorf("mail form without the contact's address:\n%.6000s", body)
	}
	// The API mails it without to.
	var m api.ReportMailResponse
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/"+first+"/mail", `{}`, &m); resp.StatusCode != 201 || m.To != "ar@seller.test" {
		t.Fatalf("API mail without to: %d %+v", resp.StatusCode, m)
	}

	// The automatic report mails use the contact and leave out the seller
	// left out.
	if err := f.db.SetTenantAutoMail(ctx, acme.ID, &store.AutoMail{Since: f.clock.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	// The checks before go, so the new ones are not repeats.
	for _, id := range []string{first, firstLeft} {
		if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+id, "", nil); resp.StatusCode != 204 {
			t.Fatalf("delete job: %d", resp.StatusCode)
		}
	}
	f.clock.Advance(time.Second)
	toContact := f.checkHTML(t, "acme", noAddress, true)
	notMailed := f.checkHTML(t, "acme", leftOut, true)
	toInvoice := f.checkHTML(t, "acme", withAddress, true)
	before := len(mb.all())
	f.pn.AutoMails(ctx)
	ms := mb.all()[before:]
	var to []string
	for _, m := range ms {
		to = append(to, strings.Join(m.to, ","))
	}
	slices.Sort(to)
	if strings.Join(to, " ") != "ar@seller.test buero@hollmann-ilic.example" {
		t.Fatalf("automatic mails to %v", to)
	}
	for id, want := range map[string]string{toContact: store.AutoMailSent, notMailed: store.AutoMailLeftOut, toInvoice: store.AutoMailSent} {
		if got, err := f.db.AutoMailOf(ctx, acme.ID, id); got != want || err != nil {
			t.Errorf("outcome of %s: %q %v, want %q", id, got, err, want)
		}
	}
	if _, body = b.get("/acme/panel/jobs/" + notMailed); !strings.Contains(body, "contact leaves it out of the automatic mails") {
		t.Errorf("job page without the reason")
	}

	// Deleted: beta cannot, acme can; audited.
	resp, _ = b.post("/acme/panel/sellers/contacts/"+c.ID+"/delete", nil)
	if resp.StatusCode != 303 {
		t.Fatalf("delete: %s", resp.Status)
	}
	if _, err := f.db.SellerContactOf(ctx, acme.ID, noAddrSeller); err == nil {
		t.Fatal("not deleted")
	}
	if resp, _ := b.post("/acme/panel/sellers/contacts/"+c.ID+"/delete", nil); resp.StatusCode != 404 {
		t.Fatalf("deleted twice: %s", resp.Status)
	}
	sets, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSellerContact, Limit: 10})
	dels, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSellerContactDel, Limit: 10})
	if len(sets) != 3 || sets[1].Actor != "member@acme.test" || !strings.Contains(sets[1].Detail, "email=ar@seller.test") || len(dels) != 1 {
		t.Errorf("audit %+v %+v", sets, dels)
	}
	// Without a contact and an address in the invoice, the API asks for to.
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/"+toContact+"/mail", `{}`, nil); resp.StatusCode != 400 {
		t.Fatalf("API mail without to and address: %d", resp.StatusCode)
	}
}

// The API lists, sets and deletes seller contacts: refused without a
// name, with a bad address or an unknown field, replaced by the same
// name (200) else added (201), shown with the sellers, audited with the
// key, per tenant.
func TestSellerContactsAPI(t *testing.T) {
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		d.Notify, d.ReportMails = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: 1, Security: "plain", From: "x@platform.test"}}), db
	})
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	var list api.SellerContactListResponse
	if resp := f.apiJSON(t, "GET", "acme", "/seller-contacts", "", &list); resp.StatusCode != 200 || list.Contacts == nil || len(list.Contacts) != 0 {
		t.Fatalf("empty: %d %+v", resp.StatusCode, list)
	}
	for _, bad := range []string{`{"seller":" "}`, `{"seller":"X","email":"nope"}`, `{"seller":"X","to":"a@b.test"}`, `[]`} {
		if resp := f.apiJSON(t, "PUT", "acme", "/seller-contacts", bad, nil); resp.StatusCode != 400 {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
	var c api.SellerContactResponse
	if resp := f.apiJSON(t, "PUT", "acme", "/seller-contacts", `{"seller":"Hollmann  Ilic","email":"AR@hollmann.test"}`, &c); resp.StatusCode != 201 ||
		c.Seller != "Hollmann Ilic" || c.Email != "ar@hollmann.test" || !c.AutoMail || !strings.HasPrefix(c.UpdatedBy, "api key ") {
		t.Fatalf("added: %d %+v", resp.StatusCode, c)
	}
	id := c.ID
	if resp := f.apiJSON(t, "PUT", "acme", "/seller-contacts", `{"seller":"hollmann ilic","auto_mail":false}`, &c); resp.StatusCode != 200 || c.ID != id || c.Email != "" || c.AutoMail {
		t.Fatalf("replaced: %d %+v", resp.StatusCode, c)
	}
	if resp := f.apiJSON(t, "GET", "beta", "/seller-contacts", "", &list); resp.StatusCode != 200 || len(list.Contacts) != 0 {
		t.Fatalf("beta: %+v", list)
	}
	if resp := f.apiJSON(t, "DELETE", "beta", "/seller-contacts/"+id, "", nil); resp.StatusCode != 404 {
		t.Fatalf("beta deletes: %d", resp.StatusCode)
	}

	// GET /sellers shows the contact of a seller with checks.
	f.checkHTML(t, "acme", "../../tests/scenarios/advance-payment/invalid-line-category-ubl.xml", true)
	var ss api.SellersResponse
	if resp := f.apiJSON(t, "GET", "acme", "/sellers", "", &ss); resp.StatusCode != 200 || len(ss.Sellers) != 1 {
		t.Fatalf("sellers: %d %+v", resp.StatusCode, ss)
	}
	if ss.Sellers[0].Contact != nil {
		t.Fatalf("a contact of another seller: %+v", ss.Sellers[0].Contact)
	}
	name := ss.Sellers[0].Name
	if resp := f.apiJSON(t, "PUT", "acme", "/seller-contacts", `{"seller":"`+strings.ToLower(name)+`","email":"x@seller.test"}`, nil); resp.StatusCode != 201 {
		t.Fatalf("contact of the seller: %d", resp.StatusCode)
	}
	if f.apiJSON(t, "GET", "acme", "/sellers", "", &ss); ss.Sellers[0].Contact == nil || ss.Sellers[0].Contact.Email != "x@seller.test" {
		t.Fatalf("sellers without the contact: %+v", ss.Sellers[0])
	}

	if resp := f.apiJSON(t, "GET", "acme", "/seller-contacts", "", &list); resp.StatusCode != 200 || len(list.Contacts) != 2 {
		t.Fatalf("list: %+v", list)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/seller-contacts/"+id, "", nil); resp.StatusCode != 204 {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/seller-contacts/"+id, "", nil); resp.StatusCode != 404 {
		t.Fatalf("deleted twice: %d", resp.StatusCode)
	}
	sets, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSellerContact, Limit: 10})
	dels, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSellerContactDel, Limit: 10})
	if len(sets) != 3 || len(dels) != 1 || dels[0].Target != "hollmann ilic" || !strings.HasPrefix(dels[0].Actor, "api key ") {
		t.Errorf("audit %+v %+v", sets, dels)
	}
}

// The API imports a CSV file of seller contacts (as the body or a form's
// file), all or none, and exports them as CSV; another tenant's
// contacts stay as they were, and the audit log counts the import.
func TestSellerContactsImportAPI(t *testing.T) {
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		d.Notify, d.ReportMails = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: 1, Security: "plain", From: "x@platform.test"}}), db
	})
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	send := func(slug, ctype, body string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest("POST", f.URL+"/"+slug+"/api/v1/seller-contacts/import", strings.NewReader(body))
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("Authorization", "Bearer "+f.keys[slug])
		resp, err := f.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	if resp := f.apiJSON(t, "PUT", "acme", "/seller-contacts", `{"seller":"Alpha AG","email":"old@alpha.test"}`, nil); resp.StatusCode != 201 {
		t.Fatalf("put: %d", resp.StatusCode)
	}
	resp, body := send("acme", "text/csv", "Verkäufer;E-Mail;Automatisch\nalpha ag;new@alpha.test;\nZeta;;nein\n")
	if resp.StatusCode != 200 || strings.TrimSpace(body) != `{"added":1,"changed":1,"unchanged":0}` {
		t.Fatalf("import: %d %s", resp.StatusCode, body)
	}
	// A bad line: 400 with the line, nothing changed.
	resp, body = send("acme", "text/csv", "seller,email\nAlpha AG,third@alpha.test\nBeta,not-an-address\n")
	var bad api.ContactsImportError
	json.Unmarshal([]byte(body), &bad)
	if resp.StatusCode != 400 || bad.Error.Code != "bad_csv" || len(bad.Lines) != 1 || bad.Lines[0].Line != 3 {
		t.Fatalf("bad line: %d %s", resp.StatusCode, body)
	}
	if c, _ := f.db.SellerContactOf(ctx, acme.ID, "alpha ag"); c.Email != "new@alpha.test" {
		t.Fatalf("bad line changed %+v", c)
	}
	if resp, body := send("acme", "text/csv", "name\n"); resp.StatusCode != 200 || !strings.Contains(body, `"added":0`) {
		t.Fatalf("empty: %d %s", resp.StatusCode, body)
	}
	if resp, body := send("acme", "text/csv", "email\nx@y.test\n"); resp.StatusCode != 400 || !strings.Contains(body, "bad_csv") {
		t.Fatalf("no seller column: %d %s", resp.StatusCode, body)
	}
	// As a form's file.
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, _ := mw.CreateFormFile("file", "contacts.csv")
	fw.Write([]byte("seller,email,auto_mail\nForm GmbH,f@form.test,yes\n"))
	mw.Close()
	if resp, body := send("acme", mw.FormDataContentType(), mp.String()); resp.StatusCode != 200 || !strings.Contains(body, `"added":1`) {
		t.Fatalf("form: %d %s", resp.StatusCode, body)
	}
	if resp, _ := send("acme", "multipart/form-data; boundary=x", "--x--\r\n"); resp.StatusCode != 400 {
		t.Fatalf("form without file: %d", resp.StatusCode)
	}

	// The export, by format and by Accept, reads back.
	req, _ := http.NewRequest("GET", f.URL+"/acme/api/v1/seller-contacts?format=csv", nil)
	req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
	r2, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	csvBody, _ := io.ReadAll(r2.Body)
	r2.Body.Close()
	if r2.StatusCode != 200 || !strings.HasPrefix(r2.Header.Get("Content-Type"), "text/csv") ||
		!strings.Contains(string(csvBody), "Zeta,,no,") || !strings.Contains(string(csvBody), "alpha ag,new@alpha.test,yes,") {
		t.Fatalf("export: %d %s", r2.StatusCode, csvBody)
	}
	req.URL.RawQuery = ""
	req.Header.Set("Accept", "text/csv")
	if r3, err := f.Client().Do(req); err != nil || !strings.HasPrefix(r3.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("accept: %v", err)
	} else {
		r3.Body.Close()
	}
	if resp, body := send("acme", "text/csv", string(csvBody)); resp.StatusCode != 200 || strings.TrimSpace(body) != `{"added":0,"changed":0,"unchanged":3}` {
		t.Fatalf("read back: %d %s", resp.StatusCode, body)
	}

	// Another tenant's import leaves acme's contacts.
	if resp, _ := send("beta", "text/csv", "seller,email\nAlpha AG,beta@alpha.test\n"); resp.StatusCode != 200 {
		t.Fatalf("beta: %d", resp.StatusCode)
	}
	if c, _ := f.db.SellerContactOf(ctx, acme.ID, "alpha ag"); c.Email != "new@alpha.test" {
		t.Fatalf("beta changed acme's %+v", c)
	}
	evs, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSellerContactImp, Limit: 10})
	if len(evs) != 4 || evs[len(evs)-1].Detail != "added=1 changed=1 unchanged=0" || !strings.HasPrefix(evs[0].Actor, "api key ") {
		t.Errorf("audit %+v", evs)
	}
}

// The Sellers page imports a CSV file of contacts (all or none, the bad
// lines listed), exports them as CSV, offers neither without the
// platform's SMTP server, and audits the import.
func TestSellerContactsImportPanel(t *testing.T) {
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		d.ReportMails = db
	})
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	b := f.english(t)
	b.login("acme", "member@acme.test")
	// Offered without an SMTP server too, for the responsible users.
	if resp, _ := b.get("/acme/panel/sellers/contacts/import"); resp.StatusCode != 200 {
		t.Fatalf("import without an SMTP server: %s", resp.Status)
	}
	if resp, _ := b.get("/acme/panel/sellers/contacts.csv"); resp.StatusCode != 200 {
		t.Fatalf("export without an SMTP server: %s", resp.Status)
	}
	f.pn.SetNotify(notify.New(notify.Options{DB: f.db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: 1, Security: "plain", From: "x@platform.test"}}))
	if _, body := b.get("/acme/panel/sellers"); !strings.Contains(body, "/acme/panel/sellers/contacts/import") || !strings.Contains(body, "/acme/panel/sellers/contacts.csv") {
		t.Fatal("the Sellers page does not link the import and export")
	}
	upload := func(csrf, name, content string) (*http.Response, string) {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mw.WriteField("csrf", csrf)
		if name != "" {
			fw, _ := mw.CreateFormFile("file", name)
			fw.Write([]byte(content))
		}
		mw.Close()
		req, _ := http.NewRequest("POST", f.URL+"/acme/panel/sellers/contacts/import", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		return b.do(req)
	}
	resp, body := b.get("/acme/panel/sellers/contacts/import")
	if resp.StatusCode != 200 || !strings.Contains(body, `enctype="multipart/form-data"`) {
		t.Fatalf("import page: %s", resp.Status)
	}
	if resp, _ := upload("wrong", "c.csv", "seller\nX\n"); resp.StatusCode != 403 {
		t.Fatalf("without the token: %s", resp.Status)
	}
	b.get("/acme/panel/sellers/contacts/import")
	resp, body = upload(b.csrf, "c.csv", "seller;email;auto_mail\nZeta Supplies;ar@zeta.test;\nBroken;not mail;\nAlpha;;maybe\n")
	if resp.StatusCode != 400 || !strings.Contains(body, "nothing was imported") || !strings.Contains(body, "<td>3</td>") || !strings.Contains(body, "<td>4</td>") {
		t.Fatalf("bad lines: %s\n%s", resp.Status, body)
	}
	if cs, _ := f.db.SellerContacts(ctx, acme.ID); len(cs) != 0 {
		t.Fatalf("bad lines imported %v", cs)
	}
	if resp, body := upload(b.csrf, "", ""); resp.StatusCode != 400 || !strings.Contains(body, "Choose a CSV file") {
		t.Fatalf("no file: %s", resp.Status)
	}
	if resp, body := upload(b.csrf, "c.csv", "name only\n"); resp.StatusCode != 400 || !strings.Contains(body, "not a CSV file of seller contacts") {
		t.Fatalf("no seller column: %s", resp.Status)
	}
	resp, body = upload(b.csrf, "c.csv", "seller;email;auto_mail\nZeta Supplies;ar@zeta.test;\nAlpha;;no\n")
	if resp.StatusCode != 200 || !strings.Contains(body, "Imported: 2 added, 0 changed, 0 unchanged.") {
		t.Fatalf("import: %s\n%s", resp.Status, body)
	}
	if c, err := f.db.SellerContactOf(ctx, acme.ID, "alpha"); err != nil || !c.NoAutoMail || c.UpdatedBy != "member@acme.test" {
		t.Fatalf("alpha %+v %v", c, err)
	}
	resp, body = b.get("/acme/panel/sellers/contacts.csv")
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/csv") ||
		!strings.Contains(body, "Zeta Supplies,ar@zeta.test,yes,,member@acme.test,") || !strings.Contains(body, "Alpha,,no,") {
		t.Fatalf("export: %s\n%s", resp.Status, body)
	}
	if _, body := b.get("/acme/panel/sellers"); !strings.Contains(body, "ar@zeta.test") {
		t.Fatal("the imported contact is not on the Sellers page")
	}
	evs, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSellerContactImp, Limit: 10})
	if len(evs) != 1 || evs[0].Detail != "added=2 changed=0 unchanged=0" || evs[0].Actor != "member@acme.test" {
		t.Errorf("audit %+v", evs)
	}
}

package app

import (
	"context"
	"net"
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

	// Without the platform's SMTP server: no contacts.
	if _, body := b.get("/acme/panel/sellers"); strings.Contains(body, `id="contacts"`) {
		t.Fatal("contacts offered without an SMTP server")
	}
	if resp, body := b.get("/acme/panel/sellers/contact"); resp.StatusCode != 404 {
		t.Fatalf("contact page without an SMTP server: %s\n%.300s", resp.Status, body)
	}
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
	_, body := b.get("/acme/panel/sellers")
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
	resp, body := b.post("/acme/panel/sellers/contacts", url.Values{"name": {"  " + strings.ToUpper(noAddrSeller) + " "}, "email": {" AR@Seller.test "}})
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
	if len(sets) != 2 || sets[1].Actor != "member@acme.test" || !strings.Contains(sets[1].Detail, "email=ar@seller.test") || len(dels) != 1 {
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

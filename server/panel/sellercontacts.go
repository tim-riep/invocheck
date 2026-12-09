package panel

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// Seller contacts: on the Sellers page users keep the tenant's own
// address of a seller for the report mails (the mail form of a check
// proposes it, the automatic report mails use it before the invoice's
// address) and can leave a seller out of the automatic report mails.
// Only where report mails can be sent (notify.*).

// contactsOn reports whether seller contacts are offered.
func (p *Panel) contactsOn() bool { return p.notify != nil }

// withContacts answers 404 where seller contacts are not offered.
func (p *Panel) withContacts(fn func(http.ResponseWriter, *http.Request, *request)) func(http.ResponseWriter, *http.Request, *request) {
	return func(w http.ResponseWriter, r *http.Request, rq *request) {
		if !p.contactsOn() {
			p.fail(w, rq, http.StatusNotFound, "error.not_found")
			return
		}
		fn(w, r, rq)
	}
}

// contactAddress is the address the report of the tenant's check j goes
// to: the seller contact's, else invoice ("" none).
func (p *Panel) contactAddress(rq *request, j *store.Job, invoice string) string {
	c, err := p.o.DB.SellerContactOf(rq.r.Context(), rq.tenant.ID, j.Summary.Invoice.Seller)
	if err != nil {
		c = nil
	}
	return store.SellerContactAddress(c, invoice)
}

// sellerContactPage is the form of the contact of the seller named by
// the query's name (a new one without).
func (p *Panel) sellerContactPage(w http.ResponseWriter, r *http.Request, rq *request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if len(name) > store.MaxSellerName {
		name = ""
	}
	c := &store.SellerContact{Name: name}
	if name != "" {
		switch got, err := p.o.DB.SellerContactOf(r.Context(), rq.tenant.ID, name); {
		case err == nil:
			c = got
		case !errors.Is(err, store.ErrNotFound):
			p.internal(w, rq, err)
			return
		}
	}
	p.sellerContactView(w, rq, http.StatusOK, c, "")
}

func (p *Panel) sellerContactView(w http.ResponseWriter, rq *request, status int, c *store.SellerContact, errKey string) {
	v := p.view(rq, "sellers")
	v.Title = v.T("contact.title")
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	v.Data = map[string]any{"Contact": c, "Max": store.MaxSellerName}
	p.render(w, status, "sellercontact", v)
}

// saveSellerContact sets the contact of the form's seller.
func (p *Panel) saveSellerContact(w http.ResponseWriter, r *http.Request, rq *request) {
	c := &store.SellerContact{Name: strings.TrimSpace(r.PostFormValue("name")),
		Email:      store.NormalizeEmail(strings.TrimSpace(r.PostFormValue("email"))),
		NoAutoMail: r.PostFormValue("no_auto_mail") != ""}
	if store.SellerKey(c.Name) == "" || len(c.Name) > store.MaxSellerName || !store.Storable(c.Name) {
		p.sellerContactView(w, rq, http.StatusBadRequest, c, "contact.bad_name")
		return
	}
	if c.Email != "" && !api.ValidMailAddress(c.Email) {
		p.sellerContactView(w, rq, http.StatusBadRequest, c, "contact.bad_email")
		return
	}
	got, _, err := p.o.DB.PutSellerContact(r.Context(), rq.tenant.ID, httpx.NewID(), c.Name, c.Email, c.NoAutoMail, rq.session.User.Email)
	switch {
	case errors.Is(err, store.ErrTooManySellerContacts):
		p.sellerContactView(w, rq, http.StatusConflict, c, "contact.too_many")
		return
	case errors.Is(err, store.ErrBadSellerContact):
		p.sellerContactView(w, rq, http.StatusBadRequest, c, "contact.bad_name")
		return
	case err != nil:
		p.actionFailed(w, rq, err)
		return
	}
	p.audit(rq, store.AuditSellerContact, got.Name, store.SellerContactDetail(got))
	http.Redirect(w, r, rq.base+"/sellers?contact="+url.QueryEscape(got.ID)+"#contacts", http.StatusSeeOther)
}

// deleteSellerContact deletes a seller contact.
func (p *Panel) deleteSellerContact(w http.ResponseWriter, r *http.Request, rq *request) {
	id := r.PathValue("id")
	name, err := p.o.DB.DeleteSellerContact(r.Context(), rq.tenant.ID, id)
	if err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditSellerContactDel, name, "contact="+id)
	http.Redirect(w, r, rq.base+"/sellers#contacts", http.StatusSeeOther)
}

var contactTexts = map[string]map[string]string{
	"en": {
		"contact.title":        "Seller contact",
		"contact.intro":        "The address to which reports of this seller's invoices are mailed: the mail form of a check proposes it, and the automatic report mails use it instead of the address in the invoice (which is often missing, or that of the seller's sales office). The seller is the name in its invoices (BT-27); case and spaces do not matter.",
		"contact.name":         "Seller (as named in its invoices)",
		"contact.email":        "Address for report mails (empty: the address in the invoice)",
		"contact.no_auto_mail": "Leave this seller out of the automatic report mails",
		"contact.save":         "Save contact",
		"contact.delete":       "Delete contact",
		"contact.bad_name":     "Give the seller's name (at most 200 characters).",
		"contact.bad_email":    "The address is not a valid e-mail address.",
		"contact.too_many":     "The tenant has as many seller contacts as it may; delete some first.",
		"contacts.title":       "Seller contacts",
		"contacts.intro":       "The tenant's own addresses of sellers for the report mails, and the sellers left out of the automatic report mails.",
		"contacts.none":        "No seller contacts yet.",
		"contacts.add":         "Add a seller contact",
		"contacts.edit":        "edit",
		"contacts.col":         "Contact",
		"contacts.set":         "set contact",
		"contacts.left_out":    "no automatic mails",
		"contacts.invoice":     "address in the invoice",
		"contacts.by":          "Changed by",
	},
	"de": {
		"contact.title":        "Kontakt des Verkäufers",
		"contact.intro":        "Die Adresse, an die Berichte zu Rechnungen dieses Verkäufers gehen: Das Mail-Formular einer Prüfung schlägt sie vor, und die automatischen Berichte nutzen sie statt der Adresse aus der Rechnung (die oft fehlt oder die des Vertriebs ist). Der Verkäufer ist der Name aus seinen Rechnungen (BT-27); Groß- und Kleinschreibung und Leerzeichen zählen nicht.",
		"contact.name":         "Verkäufer (wie in seinen Rechnungen genannt)",
		"contact.email":        "Adresse für Berichte (leer: die Adresse aus der Rechnung)",
		"contact.no_auto_mail": "Diesen Verkäufer von den automatischen Berichten ausnehmen",
		"contact.save":         "Kontakt speichern",
		"contact.delete":       "Kontakt löschen",
		"contact.bad_name":     "Bitte den Namen des Verkäufers angeben (höchstens 200 Zeichen).",
		"contact.bad_email":    "Die Adresse ist keine gültige E-Mail-Adresse.",
		"contact.too_many":     "Der Mandant hat so viele Kontakte wie erlaubt; bitte zuerst welche löschen.",
		"contacts.title":       "Kontakte der Verkäufer",
		"contacts.intro":       "Die eigenen Adressen der Verkäufer für die Berichte und die Verkäufer, die von den automatischen Berichten ausgenommen sind.",
		"contacts.none":        "Noch keine Kontakte.",
		"contacts.add":         "Kontakt hinzufügen",
		"contacts.edit":        "bearbeiten",
		"contacts.col":         "Kontakt",
		"contacts.set":         "Kontakt hinterlegen",
		"contacts.left_out":    "keine automatischen E-Mails",
		"contacts.invoice":     "Adresse aus der Rechnung",
		"contacts.by":          "Geändert von",
	},
}

func init() {
	for lang, m := range contactTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}

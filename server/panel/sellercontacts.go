package panel

import (
	"errors"
	"fmt"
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
// address), can leave a seller out of the automatic report mails and
// name the user responsible for the seller. The mail fields only where
// report mails can be sent (notify.*).

// mailOn reports whether report mails can be sent.
func (p *Panel) mailOn() bool { return p.notify != nil }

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
	var err error
	if v.Assignable, err = p.assignable(rq); err != nil {
		p.internal(w, rq, err)
		return
	}
	// A user of the tenant named but disabled since stays on the form
	// (the store keeps the same user named again), so saving the
	// contact's other fields does not drop it silently.
	var gone string
	if c.Assignee != "" {
		if u, err := p.o.DB.UserByEmail(rq.r.Context(), rq.tenant.ID, c.Assignee); err == nil && !u.Enabled {
			gone = u.Email
		}
	}
	v.Data = map[string]any{"Contact": c, "Max": store.MaxSellerName, "MailOn": p.mailOn(), "AssigneeGone": gone}
	p.render(w, status, "sellercontact", v)
}

// saveSellerContact sets the contact of the form's seller.
func (p *Panel) saveSellerContact(w http.ResponseWriter, r *http.Request, rq *request) {
	c := &store.SellerContact{Name: strings.TrimSpace(r.PostFormValue("name")),
		Email:      store.NormalizeEmail(strings.TrimSpace(r.PostFormValue("email"))),
		NoAutoMail: r.PostFormValue("no_auto_mail") != "",
		Assignee:   store.NormalizeEmail(strings.TrimSpace(r.PostFormValue("assignee")))}
	if store.SellerKey(c.Name) == "" || len(c.Name) > store.MaxSellerName || !store.Storable(c.Name) {
		p.sellerContactView(w, rq, http.StatusBadRequest, c, "contact.bad_name")
		return
	}
	if c.Email != "" && !api.ValidMailAddress(c.Email) {
		p.sellerContactView(w, rq, http.StatusBadRequest, c, "contact.bad_email")
		return
	}
	got, _, err := p.o.DB.PutSellerContact(r.Context(), rq.tenant.ID, httpx.NewID(),
		store.SellerContactRow{Name: c.Name, Email: c.Email, NoAutoMail: c.NoAutoMail, Assignee: c.Assignee}, rq.session.User.Email)
	switch {
	case errors.Is(err, store.ErrBadAssignee):
		p.sellerContactView(w, rq, http.StatusBadRequest, c, "contact.bad_assignee")
		return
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

// sellerContactsCSV is the tenant's seller contacts as a CSV file, which
// the import takes back.
func (p *Panel) sellerContactsCSV(w http.ResponseWriter, r *http.Request, rq *request) {
	cs, err := p.o.DB.SellerContacts(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Security-Policy", downloadCSP)
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Disposition", `attachment; filename="invocheck-seller-contacts-`+rq.tenant.Slug+`.csv"`)
	api.WriteSellerContactsCSV(w, cs)
}

// contactImportPage is the form to import seller contacts from a CSV file.
func (p *Panel) contactImportPage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.contactImportView(w, rq, http.StatusOK, "", nil)
}

func (p *Panel) contactImportView(w http.ResponseWriter, rq *request, status int, errMsg string, lines []api.CSVError) {
	v := p.view(rq, "sellers")
	v.Title = v.T("import.title")
	v.Error = errMsg
	v.Data = map[string]any{"Lines": lines}
	p.render(w, status, "contactimport", v)
}

// importSellerContacts sets the contacts of an uploaded CSV file, all
// or none.
func (p *Panel) importSellerContacts(w http.ResponseWriter, r *http.Request, rq *request) {
	file, _, err := r.FormFile("file")
	if err != nil {
		p.contactImportView(w, rq, http.StatusBadRequest, text(rq.lang, "import.no_file"), nil)
		return
	}
	defer file.Close()
	rows, lines, err := api.ParseSellerContactsCSV(file)
	switch {
	case errors.Is(err, api.ErrContactsCSV):
		p.contactImportView(w, rq, http.StatusBadRequest, text(rq.lang, "import.not_csv")+" ("+err.Error()+")", nil)
		return
	case err != nil:
		p.contactImportView(w, rq, http.StatusBadRequest, text(rq.lang, "import.no_file"), nil)
		return
	case len(lines) > 0:
		p.contactImportView(w, rq, http.StatusBadRequest, text(rq.lang, "import.bad_lines"), lines)
		return
	}
	res, err := p.o.DB.ImportSellerContacts(r.Context(), rq.tenant.ID, rows, httpx.NewID, rq.session.User.Email)
	var bad *store.AssigneeError
	switch {
	case errors.Is(err, store.ErrTooManySellerContacts):
		p.contactImportView(w, rq, http.StatusConflict, text(rq.lang, "import.too_many"), nil)
		return
	case errors.Is(err, store.ErrBadSellerContact):
		p.contactImportView(w, rq, http.StatusBadRequest, text(rq.lang, "import.not_csv"), nil)
		return
	case errors.As(err, &bad):
		p.contactImportView(w, rq, http.StatusBadRequest, fmt.Sprintf(text(rq.lang, "import.bad_assignee"), bad.Email), nil)
		return
	case err != nil:
		p.actionFailed(w, rq, err)
		return
	}
	p.audit(rq, store.AuditSellerContactImp, "", api.ContactsImportDetail(res))
	v := p.view(rq, "sellers")
	v.Title = v.T("import.title")
	v.Flash = fmt.Sprintf(v.T("import.done"), res.Added, res.Changed, res.Unchanged)
	v.Data = map[string]any{}
	p.render(w, http.StatusOK, "contactimport", v)
}

var contactTexts = map[string]map[string]string{
	"en": {
		"contact.title":         "Seller contact",
		"contact.intro":         "The address to which reports of this seller's invoices are mailed: the mail form of a check proposes it, and the automatic report mails use it instead of the address in the invoice (which is often missing, or that of the seller's sales office). The seller is the name in its invoices (BT-27); case and spaces do not matter.",
		"contact.name":          "Seller (as named in its invoices)",
		"contact.email":         "Address for report mails (empty: the address in the invoice)",
		"contact.no_auto_mail":  "Leave this seller out of the automatic report mails",
		"contact.save":          "Save contact",
		"contact.delete":        "Delete contact",
		"contact.bad_name":      "Give the seller's name (at most 200 characters).",
		"contact.bad_email":     "The address is not a valid e-mail address.",
		"contact.too_many":      "The tenant has as many seller contacts as it may; delete some first.",
		"contact.assignee":      "Responsible user: the seller's invalid and rejected checks are assigned to this user when they end",
		"contact.nobody":        "nobody",
		"contact.disabled":      "%s (disabled: gets no checks)",
		"contact.bad_assignee":  "No enabled user of the tenant has this address.",
		"contacts.assignee":     "responsible: %s",
		"contacts.no_assignee":  "nobody responsible",
		"contacts.intro_nomail": "The users responsible for sellers: a seller's invalid and rejected checks are assigned to its user when they end.",
		"contact.intro_nomail":  "The user responsible for this seller: the seller's invalid and rejected checks are assigned to this user when they end, and show in the user's \"My open checks\". The seller is the name in its invoices (BT-27); case and spaces do not matter.",
		"contacts.title":        "Seller contacts",
		"contacts.intro":        "The tenant's own addresses of sellers for the report mails, the sellers left out of the automatic report mails, and the users responsible for sellers, to whom their invalid checks are assigned.",
		"contacts.none":         "No seller contacts yet.",
		"contacts.add":          "Add a seller contact",
		"contacts.edit":         "edit",
		"contacts.col":          "Contact",
		"contacts.set":          "set contact",
		"contacts.left_out":     "no automatic mails",
		"contacts.invoice":      "address in the invoice",
		"contacts.by":           "Changed by",
		"contacts.import":       "Import from a CSV file",
		"contacts.export":       "Contacts as a CSV file",
		"import.title":          "Import seller contacts",
		"import.intro":          "Import the addresses of many sellers at once, for example the suppliers from your ERP's vendor master. The file is CSV with a header row naming the columns seller (or name, Verkäufer), email (or e-mail, address, Adresse) and auto_mail (or automatic, automatisch) and assignee (or responsible, zuständig), in any order; other columns are ignored, and the separator may be a comma, semicolon or tab. For example:",
		"import.rules":          "auto_mail is yes or no (empty: yes); an empty email means the address in the invoice; assignee is the address of an enabled user responsible for the seller (empty: nobody; without the column, contacts keep theirs). A seller who already has a contact gets the file's; contacts not in the file stay. If a line cannot be imported, nothing is: the lines are listed. At most 2,000 contacts and 1 MiB. The CSV file of the contacts can be imported again after editing.",
		"import.file":           "CSV file",
		"import.submit":         "Import",
		"import.export":         "Download the contacts as a CSV file",
		"import.line":           "Line",
		"import.problem":        "Problem",
		"import.no_file":        "Choose a CSV file.",
		"import.not_csv":        "The file is not a CSV file of seller contacts",
		"import.bad_lines":      "These lines cannot be imported; nothing was imported.",
		"import.too_many":       "The tenant would have more than 2,000 seller contacts; nothing was imported.",
		"import.done":           "Imported: %d added, %d changed, %d unchanged.",
		"import.bad_assignee":   "No enabled user of the tenant has the address %s of the column assignee; nothing was imported.",
	},
	"de": {
		"contact.title":         "Kontakt des Verkäufers",
		"contact.intro":         "Die Adresse, an die Berichte zu Rechnungen dieses Verkäufers gehen: Das Mail-Formular einer Prüfung schlägt sie vor, und die automatischen Berichte nutzen sie statt der Adresse aus der Rechnung (die oft fehlt oder die des Vertriebs ist). Der Verkäufer ist der Name aus seinen Rechnungen (BT-27); Groß- und Kleinschreibung und Leerzeichen zählen nicht.",
		"contact.name":          "Verkäufer (wie in seinen Rechnungen genannt)",
		"contact.email":         "Adresse für Berichte (leer: die Adresse aus der Rechnung)",
		"contact.no_auto_mail":  "Diesen Verkäufer von den automatischen Berichten ausnehmen",
		"contact.save":          "Kontakt speichern",
		"contact.delete":        "Kontakt löschen",
		"contact.bad_name":      "Bitte den Namen des Verkäufers angeben (höchstens 200 Zeichen).",
		"contact.bad_email":     "Die Adresse ist keine gültige E-Mail-Adresse.",
		"contact.too_many":      "Der Mandant hat so viele Kontakte wie erlaubt; bitte zuerst welche löschen.",
		"contact.assignee":      "Zuständig: ungültige und abgewiesene Prüfungen dieses Verkäufers werden bei ihrem Ende diesem Benutzer zugewiesen",
		"contact.nobody":        "niemand",
		"contact.disabled":      "%s (gesperrt: erhält keine Prüfungen)",
		"contact.bad_assignee":  "Kein aktiver Benutzer des Mandanten hat diese Adresse.",
		"contacts.assignee":     "zuständig: %s",
		"contacts.no_assignee":  "niemand zuständig",
		"contacts.intro_nomail": "Die für Verkäufer zuständigen Benutzer: Ungültige und abgewiesene Prüfungen eines Verkäufers werden bei ihrem Ende seinem Benutzer zugewiesen.",
		"contact.intro_nomail":  "Der für diesen Verkäufer zuständige Benutzer: Ungültige und abgewiesene Prüfungen des Verkäufers werden ihm bei ihrem Ende zugewiesen und stehen unter „Meine offenen Prüfungen“. Der Verkäufer ist der Name aus seinen Rechnungen (BT-27); Groß- und Kleinschreibung und Leerzeichen zählen nicht.",
		"contacts.title":        "Kontakte der Verkäufer",
		"contacts.intro":        "Die eigenen Adressen der Verkäufer für die Berichte, die Verkäufer, die von den automatischen Berichten ausgenommen sind, und die für Verkäufer zuständigen Benutzer, denen ihre ungültigen Prüfungen zugewiesen werden.",
		"contacts.none":         "Noch keine Kontakte.",
		"contacts.add":          "Kontakt hinzufügen",
		"contacts.edit":         "bearbeiten",
		"contacts.col":          "Kontakt",
		"contacts.set":          "Kontakt hinterlegen",
		"contacts.left_out":     "keine automatischen E-Mails",
		"contacts.invoice":      "Adresse aus der Rechnung",
		"contacts.by":           "Geändert von",
		"contacts.import":       "Aus CSV-Datei importieren",
		"contacts.export":       "Kontakte als CSV-Datei",
		"import.title":          "Kontakte importieren",
		"import.intro":          "Die Adressen vieler Verkäufer auf einmal importieren, etwa die Lieferanten aus den Kreditorenstammdaten des ERP. Die Datei ist CSV mit einer Kopfzeile, die die Spalten seller (oder name, Verkäufer), email (oder e-mail, address, Adresse) und auto_mail (oder automatic, automatisch) und assignee (oder responsible, zuständig) in beliebiger Reihenfolge nennt; andere Spalten zählen nicht, getrennt durch Komma, Semikolon oder Tabulator. Zum Beispiel:",
		"import.rules":          "auto_mail ist ja oder nein (leer: ja); eine leere E-Mail heißt: die Adresse aus der Rechnung; assignee ist die Adresse eines aktiven Benutzers, der für den Verkäufer zuständig ist (leer: niemand; ohne die Spalte behalten Kontakte ihren). Ein Verkäufer mit Kontakt bekommt den aus der Datei; Kontakte, die nicht in der Datei stehen, bleiben. Lässt sich eine Zeile nicht importieren, wird nichts importiert, und die Zeilen werden genannt. Höchstens 2.000 Kontakte und 1 MiB. Die CSV-Datei der Kontakte lässt sich bearbeitet wieder importieren.",
		"import.file":           "CSV-Datei",
		"import.submit":         "Importieren",
		"import.export":         "Kontakte als CSV-Datei herunterladen",
		"import.line":           "Zeile",
		"import.problem":        "Problem",
		"import.no_file":        "Bitte eine CSV-Datei wählen.",
		"import.not_csv":        "Die Datei ist keine CSV-Datei mit Kontakten",
		"import.bad_lines":      "Diese Zeilen lassen sich nicht importieren; es wurde nichts importiert.",
		"import.too_many":       "Der Mandant hätte mehr als 2.000 Kontakte; es wurde nichts importiert.",
		"import.done":           "Importiert: %d neu, %d geändert, %d unverändert.",
		"import.bad_assignee":   "Kein aktiver Benutzer des Mandanten hat die Adresse %s der Spalte assignee; es wurde nichts importiert.",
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

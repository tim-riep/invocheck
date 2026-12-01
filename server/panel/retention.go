package panel

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/store"
)

var retentionTexts = map[string]map[string]string{
	"en": {
		"nav.retention":            "Archive",
		"retention.off":            "Retention is off: finished checks are not archived. An administrator can switch it on. Archives made before stay until their date.",
		"retention.on":             "Retention is on: the invoice and the reports of every finished check are archived for %d days.",
		"retention.none":           "Nothing archived.",
		"retention.next":           "Older archives",
		"retention.unavailable":    "Retention is not available on this server.",
		"col.size":                 "Size",
		"col.files":                "Files",
		"col.archived":             "Archived",
		"admin.nav.usage":          "Storage",
		"usage.note":               "Storage used by the archive (retention) of each tenant, as recorded when archives are written and deleted. Recount lists the storage providers and corrects the numbers.",
		"usage.recount":            "Recount",
		"usage.recounted":          "Recounted.",
		"usage.total":              "Total",
		"usage.by_provider":        "By storage provider",
		"usage.provider_note":      "From the archive records: what each provider holds now, also archives of a tenant that has since moved to another provider.",
		"usage.archives":           "Archives",
		"usage.objects":            "Objects",
		"usage.bytes":              "Bytes",
		"usage.updated":            "Updated",
		"usage.days":               "Retention days",
		"usage.provider":           "Provider",
		"retention.enc_all":        "Encryption at rest is on: the archives are encrypted with a key of this tenant (AES-256-GCM).",
		"retention.enc_partly":     "Encryption at rest is on: new archives are encrypted with a key of this tenant (AES-256-GCM); %d of %d archives written before are not encrypted yet.",
		"retention.enc_off":        "The archive is not encrypted by invocheck, only as far as the storage provider encrypts it.",
		"retention.enc_off_some":   "Encryption at rest is off on this server; %d archives are encrypted and cannot be read without the master key.",
		"usage.encrypted":          "Encrypted",
		"usage.enc_on":             "Encryption at rest is on: new archives are encrypted. Archives written before are encrypted by the command retention encrypt.",
		"usage.enc_off":            "Encryption at rest is off (blob.encryption): archives are stored as they are.",
		"admin.retention_note_m12": "Invoices and reports of finished checks are archived for this many days (0 or empty: off). Switching off keeps the archives until their date; fewer days shorten them at the next hourly sweep.",
	},
	"de": {
		"nav.retention":            "Archiv",
		"retention.off":            "Die Aufbewahrung ist aus: abgeschlossene Prüfungen werden nicht archiviert. Ein Administrator kann sie einschalten. Frühere Archive bleiben bis zu ihrem Datum.",
		"retention.on":             "Die Aufbewahrung ist an: Rechnung und Berichte jeder abgeschlossenen Prüfung werden %d Tage archiviert.",
		"retention.none":           "Nichts archiviert.",
		"retention.next":           "Ältere Archive",
		"retention.unavailable":    "Die Aufbewahrung ist auf diesem Server nicht verfügbar.",
		"col.size":                 "Größe",
		"col.files":                "Dateien",
		"col.archived":             "Archiviert",
		"admin.nav.usage":          "Speicher",
		"usage.note":               "Speicher, den das Archiv (Aufbewahrung) jedes Mandanten belegt, wie beim Schreiben und Löschen der Archive gezählt. Neu zählen listet die Speicheranbieter auf und berichtigt die Zahlen.",
		"usage.recount":            "Neu zählen",
		"usage.recounted":          "Neu gezählt.",
		"usage.total":              "Summe",
		"usage.by_provider":        "Nach Speicheranbieter",
		"usage.provider_note":      "Aus den Archiv-Einträgen: was jeder Anbieter jetzt hält, auch Archive eines Mandanten, der inzwischen zu einem anderen Anbieter gewechselt ist.",
		"usage.archives":           "Archive",
		"usage.objects":            "Objekte",
		"usage.bytes":              "Bytes",
		"usage.updated":            "Aktualisiert",
		"usage.days":               "Aufbewahrung (Tage)",
		"usage.provider":           "Anbieter",
		"retention.enc_all":        "Die Verschlüsselung im Speicher ist an: die Archive sind mit einem Schlüssel dieses Mandanten verschlüsselt (AES-256-GCM).",
		"retention.enc_partly":     "Die Verschlüsselung im Speicher ist an: neue Archive werden mit einem Schlüssel dieses Mandanten verschlüsselt (AES-256-GCM); %d von %d früher geschriebenen Archiven sind noch nicht verschlüsselt.",
		"retention.enc_off":        "Das Archiv wird von invocheck nicht verschlüsselt, nur soweit der Speicheranbieter es verschlüsselt.",
		"retention.enc_off_some":   "Die Verschlüsselung im Speicher ist auf diesem Server aus; %d Archive sind verschlüsselt und ohne den Hauptschlüssel nicht lesbar.",
		"usage.encrypted":          "Verschlüsselt",
		"usage.enc_on":             "Die Verschlüsselung im Speicher ist an: neue Archive werden verschlüsselt. Früher geschriebene verschlüsselt der Befehl retention encrypt.",
		"usage.enc_off":            "Die Verschlüsselung im Speicher ist aus (blob.encryption): Archive werden gespeichert, wie sie sind.",
		"admin.retention_note_m12": "Rechnungen und Berichte abgeschlossener Prüfungen werden so viele Tage archiviert (0 oder leer: aus). Ausschalten behält die Archive bis zu ihrem Datum; weniger Tage verkürzen sie beim nächsten stündlichen Durchlauf.",
	},
}

func init() {
	for lang, m := range retentionTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
	// The admin form's note now describes what is built.
	for lang := range retentionTexts {
		texts[lang]["admin.retention_note"] = retentionTexts[lang]["admin.retention_note_m12"]
	}
	funcs["size"] = humanSize
}

// humanSize writes a byte count with a binary unit.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func (p *Panel) retentionPage(w http.ResponseWriter, r *http.Request, rq *request) {
	v := p.view(rq, "retention")
	if p.o.Retention == nil {
		v.Error = v.T("retention.unavailable")
		v.Data = map[string]any{}
		p.render(w, http.StatusOK, "retention", v)
		return
	}
	const page = 50
	var before int64
	if s := r.URL.Query().Get("before"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 1 {
			p.fail(w, rq, http.StatusNotFound, "error.not_found")
			return
		}
		before = n
	}
	ctx := r.Context()
	as, err := p.o.DB.Archives(ctx, rq.tenant.ID, page+1, before)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	var next int64
	if len(as) > page {
		as = as[:page]
		next = as[page-1].ID
	}
	t, err := p.o.DB.Tenant(ctx, rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	n, enc, err := p.o.DB.EncryptionStatus(ctx, rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	var encText string
	switch on := p.o.Retention.Encrypting(); {
	case on && enc == n:
		encText = v.T("retention.enc_all")
	case on:
		encText = v.T("retention.enc_partly", n-enc, n)
	case enc > 0:
		encText = v.T("retention.enc_off_some", enc)
	default:
		encText = v.T("retention.enc_off")
	}
	v.Data = map[string]any{"Archives": as, "Next": next, "Days": t.RetentionDays, "Encryption": encText}
	p.render(w, http.StatusOK, "retention", v)
}

// retentionFile serves a file of the tenant's archive through the panel.
func (p *Panel) retentionFile(w http.ResponseWriter, r *http.Request, rq *request) {
	name := r.PathValue("file")
	ctype := map[string]string{
		"invoice.xml": "application/xml", "report.json": "application/json", "report.html": "text/html; charset=utf-8",
	}[name]
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if ctype == "" || err != nil || p.o.Retention == nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	rc, size, a, err := p.o.Retention.Open(r.Context(), rq.tenant.ID, id, name)
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, retention.ErrNoFile) {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	defer rc.Close()
	var body io.Reader = rc
	file := name
	if name == "invoice.xml" {
		body, ctype, file = sniffInput(rc)
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	if name == "report.html" {
		h.Set("Content-Security-Policy", reportCSP)
		h.Set("X-Frame-Options", "SAMEORIGIN")
	} else {
		h.Set("Content-Disposition", `attachment; filename="`+a.JobID+"-"+file+`"`)
		h.Set("Content-Security-Policy", downloadCSP)
	}
	io.Copy(w, body)
}

// usageRow is a line of the admin's storage page.
type usageRow struct {
	store.Usage
	Days     int
	Provider string
	// Encrypted is how many of the archives are encrypted.
	Encrypted int64
}

func (a *Admin) usageView(w http.ResponseWriter, rq *request, us []store.Usage, flash string) {
	v := a.view(rq, "usage")
	v.Flash = flash
	if a.p.o.Retention == nil {
		v.Error = v.T("retention.unavailable")
		v.Data = map[string]any{}
		a.render(w, http.StatusOK, "usage", v)
		return
	}
	ctx := rq.r.Context()
	var err error
	if us == nil {
		if us, err = a.p.o.Retention.Usages(ctx); err != nil {
			a.internal(w, rq, err)
			return
		}
	}
	ts, err := a.p.o.DB.Tenants(ctx)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	byID := map[int64]*store.Tenant{}
	for _, t := range ts {
		byID[t.ID] = t
	}
	var rows []usageRow
	var total usageRow
	for _, u := range us {
		row := usageRow{Usage: u}
		if t := byID[u.TenantID]; t != nil {
			row.Days, row.Provider = t.RetentionDays, t.BlobProvider
		}
		if _, row.Encrypted, err = a.p.o.DB.EncryptionStatus(ctx, u.TenantID); err != nil {
			a.internal(w, rq, err)
			return
		}
		total.Encrypted += row.Encrypted
		total.Bytes += u.Bytes
		total.Objects += u.Objects
		total.Archives += u.Archives
		rows = append(rows, row)
	}
	pus, err := a.p.o.DB.ProviderUsages(ctx)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	v.Data = map[string]any{"Rows": rows, "Total": total, "Providers": pus, "Encrypting": a.p.o.Retention.Encrypting()}
	a.render(w, http.StatusOK, "usage", v)
}

func (a *Admin) usagePage(w http.ResponseWriter, r *http.Request, rq *request) {
	a.usageView(w, rq, nil, "")
}

func (a *Admin) recount(w http.ResponseWriter, r *http.Request, rq *request) {
	if a.p.o.Retention == nil {
		a.usageView(w, rq, nil, "")
		return
	}
	us, err := a.p.o.Retention.Recount(r.Context())
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	a.p.o.Log.Info("admin usage recounted", "user_id", rq.session.User.ID)
	a.usageView(w, rq, us, text(rq.lang, "usage.recounted"))
}

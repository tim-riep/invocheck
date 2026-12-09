package panel

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	imail "github.com/tim-riep/invocheck/server/mail"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// SetMail turns on the mail page with the poller of the e-mail
// ingestion; call it before the panel serves. redirect is the redirect
// URI of the mailbox sign-ins at the providers (nil: the request's host
// and /shared/mail/oauth).
func (p *Panel) SetMail(m *imail.Poller, redirect func(*http.Request) string) {
	p.mail, p.mailRedirectURI = m, redirect
}

// mailForm is the mail page's form and state.
type mailForm struct {
	Enabled                                   bool
	Host, Security, Username, Auth            string
	Port                                      int
	TokenURL, ClientID                        string
	Folder, DoneFolder                        string
	Interval                                  int // minutes
	Reply, ReplyAddress                       string
	Forward, ForwardAddress                   string
	SMTPHost, SMTPSecurity, SMTPUser, From    string
	SMTPPort                                  int
	SecretSet, ClientSecretSet, SMTPSecretSet bool
	Sealed                                    bool
	MinInterval                               int
	AllowInsecure                             bool
	LastPoll                                  *time.Time
	LastError                                 string
	Mails                                     []*store.MailMessage
	// Providers are the providers a mailbox can be connected with;
	// Connected the label of the one the mailbox is connected with.
	Providers []*imail.Provider
	Connected string
}

func (p *Panel) mailPage(w http.ResponseWriter, r *http.Request, rq *request) {
	flash := ""
	if p.mail != nil {
		if pr := p.mail.Provider(r.URL.Query().Get("connected")); pr != nil {
			flash = text(rq.lang, "mail.oauth.connected", pr.Label)
		}
	}
	p.mailView(w, rq, http.StatusOK, flash, "", nil)
}

func (p *Panel) mailView(w http.ResponseWriter, rq *request, status int, flash, errText string, f *mailForm) {
	if p.mail == nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	ctx := rq.r.Context()
	a, err := p.o.DB.MailAccount(ctx, rq.tenant.ID)
	if errors.Is(err, store.ErrNotFound) {
		a, err = nil, nil
	}
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if f == nil {
		f = &mailForm{Port: 993, Security: store.MailTLS, Auth: store.MailAuthPassword, Folder: "INBOX",
			DoneFolder: imail.DefaultDoneFolder, Interval: 5, Reply: store.MailReplyNone, Forward: store.MailForwardNone, SMTPPort: 465, SMTPSecurity: store.MailTLS}
		if a != nil {
			f = &mailForm{Enabled: a.Enabled, Host: a.Host, Port: a.Port, Security: a.Security, Username: a.Username,
				Auth: a.Auth, TokenURL: a.TokenURL, ClientID: a.ClientID, Folder: a.Folder, DoneFolder: a.DoneFolder,
				Interval: int(a.Interval / time.Minute), Reply: a.Reply, ReplyAddress: a.ReplyAddress, SMTPHost: a.SMTPHost,
				SMTPPort: a.SMTPPort, SMTPSecurity: a.SMTPSecurity, SMTPUser: a.SMTPUsername, From: a.SMTPFrom,
				Forward: a.Forward, ForwardAddress: a.ForwardAddress, SecretSet: a.Secret != "", ClientSecretSet: a.ClientSecret != "", SMTPSecretSet: a.SMTPSecret != ""}
		}
	}
	if a != nil {
		f.LastPoll, f.LastError = a.LastPollAt, a.LastError
		if pr := p.mail.Provider(a.OAuthProvider); pr != nil {
			f.Connected = pr.Label
		} else if a.OAuthProvider != "" {
			f.Connected = a.OAuthProvider
		}
	}
	f.Providers = p.mail.OAuthProviders()
	f.Sealed = p.mail.Keys() != nil
	f.MinInterval = int(max(p.mail.MinInterval()/time.Minute, 1))
	f.AllowInsecure = p.mail.AllowInsecure()
	if f.Mails, err = p.o.DB.MailMessages(ctx, rq.tenant.ID, 50); err != nil {
		p.internal(w, rq, err)
		return
	}
	v := p.view(rq, "mail")
	v.Data, v.Flash, v.Error = f, flash, errText
	p.render(w, status, "mail", v)
}

// secretInput is a secret of the mail form: the new one, else the stored
// one, unless it is cleared or the place it goes to changed (then it must
// be given again: a stored password is only sent where it was given for).
func secretInput(r *http.Request, field, clear string, stored string, moved bool) (secret string, keep, again bool) {
	if v := r.FormValue(field); v != "" {
		return v, false, false
	}
	if r.FormValue(clear) != "" || stored == "" {
		return "", false, false
	}
	if moved {
		return "", false, true
	}
	return "", true, false
}

func (p *Panel) saveMail(w http.ResponseWriter, r *http.Request, rq *request) {
	if p.mail == nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	ctx := r.Context()
	old, err := p.o.DB.MailAccount(ctx, rq.tenant.ID)
	if errors.Is(err, store.ErrNotFound) {
		old, err = &store.MailAccount{}, nil
	}
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	trim := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	num := func(k string) int { n, _ := strconv.Atoi(trim(k)); return n }
	f := &mailForm{Enabled: r.FormValue("enabled") != "", Host: strings.ToLower(trim("host")), Port: num("port"),
		Security: trim("security"), Username: trim("username"), Auth: trim("auth"), TokenURL: trim("token_url"),
		ClientID: trim("client_id"), Folder: trim("folder"), DoneFolder: trim("done_folder"), Interval: num("interval"),
		Reply: trim("reply"), ReplyAddress: trim("reply_address"), Forward: trim("forward"),
		ForwardAddress: trim("forward_address"), SMTPHost: strings.ToLower(trim("smtp_host")),
		SMTPPort: num("smtp_port"), SMTPSecurity: trim("smtp_security"), SMTPUser: trim("smtp_username"), From: trim("from")}
	smtpHost := func(h string, a *store.MailAccount) string {
		if h != "" {
			return h
		}
		return a.Host
	}
	newSMTP := &store.MailAccount{Host: f.Host}
	secret, keepSecret, again1 := secretInput(r, "secret", "clear_secret", old.Secret,
		old.Host != f.Host || old.TokenURL != f.TokenURL || (old.SMTPUsername == "" && smtpHost(old.SMTPHost, old) != smtpHost(f.SMTPHost, newSMTP)))
	clientSecret, keepClient, again2 := secretInput(r, "client_secret", "clear_client_secret", old.ClientSecret, old.TokenURL != f.TokenURL)
	smtpSecret, keepSMTP, again3 := secretInput(r, "smtp_secret", "clear_smtp_secret", old.SMTPSecret,
		smtpHost(old.SMTPHost, old) != smtpHost(f.SMTPHost, newSMTP))
	f.SecretSet = keepSecret || secret != ""
	f.ClientSecretSet = keepClient || clientSecret != ""
	f.SMTPSecretSet = keepSMTP || smtpSecret != ""
	bad := func(key string, args ...any) {
		p.mailView(w, rq, http.StatusBadRequest, "", text(rq.lang, key, args...), f)
	}
	security := func(s string) bool {
		return s == store.MailTLS || s == store.MailStartTLS || (s == store.MailPlain && p.mail.AllowInsecure())
	}
	minInterval := int(max(p.mail.MinInterval()/time.Minute, 1))
	if f.DoneFolder == "" {
		f.DoneFolder = imail.DefaultDoneFolder
	}
	if f.Folder == "" {
		f.Folder = "INBOX"
	}
	if f.Forward == "" {
		f.Forward = store.MailForwardNone
	}
	switch {
	case again1 || again2 || again3:
		bad("mail.secret_again")
		return
	case !storable(f.Host, f.Username, f.TokenURL, f.ClientID, f.Folder, f.DoneFolder, f.ReplyAddress, f.ForwardAddress, f.SMTPHost,
		f.SMTPUser, f.From, secret, clientSecret, smtpSecret):
		bad("mail.bad_text")
		return
	case len(f.Host) > 253 || len(f.SMTPHost) > 253 || len(f.Username) > 256 || len(f.SMTPUser) > 256 ||
		len(f.TokenURL) > 1024 || len(f.ClientID) > 256 || len(f.Folder) > 256 || len(f.DoneFolder) > 256 ||
		len(secret) > 8192 || len(clientSecret) > 1024 || len(smtpSecret) > 1024:
		bad("mail.too_long")
		return
	case !validHost(f.Host) || (f.SMTPHost != "" && !validHost(f.SMTPHost)):
		bad("mail.bad_host")
		return
	case f.Enabled && (f.Host == "" || f.Username == "" || !f.SecretSet):
		bad("mail.incomplete")
		return
	case f.Port < 1 || f.Port > 65535 || f.SMTPPort < 1 || f.SMTPPort > 65535:
		bad("mail.bad_port")
		return
	case !security(f.Security) || !security(f.SMTPSecurity):
		bad("mail.bad_security")
		return
	case f.Auth != store.MailAuthPassword && f.Auth != store.MailAuthOAuth2:
		bad("mail.bad_auth")
		return
	case f.TokenURL != "" && !strings.HasPrefix(f.TokenURL, "https://"):
		bad("mail.bad_token_url")
		return
	case f.Folder == f.DoneFolder:
		bad("mail.same_folder")
		return
	case f.Interval < minInterval || f.Interval > 24*60:
		bad("mail.bad_interval", minInterval)
		return
	case f.Reply != store.MailReplyNone && f.Reply != store.MailReplySender && f.Reply != store.MailReplyAddress:
		bad("mail.bad_reply")
		return
	case f.Reply == store.MailReplyAddress && !validAddress(f.ReplyAddress):
		bad("mail.bad_address")
		return
	case f.From != "" && !validAddress(f.From):
		bad("mail.bad_address")
		return
	case f.Forward != store.MailForwardNone && f.Forward != store.MailForwardValid && f.Forward != store.MailForwardAll:
		bad("mail.bad_forward")
		return
	case f.Forward != store.MailForwardNone && !validAddress(f.ForwardAddress),
		f.ForwardAddress != "" && !validAddress(f.ForwardAddress):
		bad("mail.bad_address")
		return
	case f.ForwardAddress != "" && (strings.EqualFold(f.ForwardAddress, f.Username) || strings.EqualFold(f.ForwardAddress, f.From)):
		// The forwards would come back to the mailbox and be checked again.
		bad("mail.forward_loop")
		return
	}
	keys := p.mail.Keys()
	seal1 := func(name, v, stored string, keep bool) (string, error) {
		if keep {
			return stored, nil
		}
		return seal.SealSecret(ctx, keys, rq.tenant.ID, name, v)
	}
	a := &store.MailAccount{TenantID: rq.tenant.ID, Enabled: f.Enabled, Host: f.Host, Port: f.Port, Security: f.Security,
		Username: f.Username, Auth: f.Auth, TokenURL: f.TokenURL, ClientID: f.ClientID, Folder: f.Folder,
		DoneFolder: f.DoneFolder, Interval: time.Duration(f.Interval) * time.Minute, Reply: f.Reply,
		ReplyAddress: f.ReplyAddress, SMTPHost: f.SMTPHost, SMTPPort: f.SMTPPort, SMTPSecurity: f.SMTPSecurity,
		SMTPUsername: f.SMTPUser, SMTPFrom: f.From, Forward: f.Forward, ForwardAddress: f.ForwardAddress}
	// A mailbox connected with a provider stays connected while its
	// token is kept for the same server and token endpoint.
	if old.OAuthProvider != "" && keepSecret && a.Auth == store.MailAuthOAuth2 && a.Host == old.Host &&
		a.TokenURL == old.TokenURL && a.ClientID == old.ClientID {
		a.OAuthProvider = old.OAuthProvider
	}
	if a.Secret, err = seal1(imail.SecretName, secret, old.Secret, keepSecret); err == nil {
		if a.ClientSecret, err = seal1(imail.ClientSecretName, clientSecret, old.ClientSecret, keepClient); err == nil {
			a.SMTPSecret, err = seal1(imail.SMTPSecretName, smtpSecret, old.SMTPSecret, keepSMTP)
		}
	}
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if err := p.o.DB.SetMailAccount(ctx, a); err != nil {
		p.actionFailed(w, rq, err)
		return
	}
	p.o.Log.Info("panel mail account saved", "tenant", rq.tenant.Slug, "user_id", rq.session.User.ID, "enabled", a.Enabled)
	p.audit(rq, store.AuditMailChange, a.Host, fmt.Sprintf("enabled=%t user=%s folder=%s reply=%s forward=%s %s", a.Enabled, a.Username, a.Folder, a.Reply,
		a.Forward, a.ForwardAddress))
	if a.Enabled {
		p.mail.Wake()
	}
	p.mailView(w, rq, http.StatusOK, text(rq.lang, "mail.saved"), "", nil)
}

// validHost reports whether h is a host name or an IP address ("" too).
func validHost(h string) bool {
	if h == "" {
		return true
	}
	for _, c := range h {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == ':') {
			return false
		}
	}
	return true
}

// validAddress reports whether s is one plain e-mail address.
func validAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && len(s) <= 254
}

var mailTexts = map[string]map[string]string{
	"en": {
		"nav.mail":                "E-mail",
		"mail.intro":              "Invoices sent to a mailbox of yours are checked: the server polls the folder by IMAP, checks every XML and PDF attachment, moves the mail to the folder of done mails and, if you wish, answers with the results and the HTML reports by SMTP.",
		"mail.enabled":            "E-mail ingestion on",
		"mail.imap":               "Mailbox (IMAP)",
		"mail.host":               "Server",
		"mail.port":               "Port",
		"mail.security":           "Security",
		"mail.sec.tls":            "TLS",
		"mail.sec.starttls":       "STARTTLS",
		"mail.sec.plain":          "none (development only)",
		"mail.username":           "User name",
		"mail.auth":               "Login",
		"mail.auth.password":      "Password",
		"mail.auth.oauth2":        "OAuth2 (XOAUTH2)",
		"mail.secret":             "Password or OAuth2 token (refresh token with a token URL; empty keeps the stored one)",
		"mail.token_url":          "OAuth2 token URL (empty: the token is an access token)",
		"mail.client_id":          "OAuth2 client ID",
		"mail.client_secret":      "OAuth2 client secret (empty keeps the stored one)",
		"mail.secret_set":         "stored",
		"mail.clear":              "Remove the stored secret",
		"mail.folder":             "Folder",
		"mail.done_folder":        "Folder of done mails",
		"mail.interval":           "Poll every (minutes)",
		"mail.reply":              "Answer",
		"mail.reply.none":         "nobody",
		"mail.reply.sender":       "the sender",
		"mail.reply.address":      "a fixed address",
		"mail.reply_address":      "Fixed address",
		"mail.smtp":               "Answers (SMTP)",
		"mail.smtp_host":          "Server (empty: the IMAP server)",
		"mail.smtp_username":      "User name (empty: the mailbox's login)",
		"mail.smtp_secret":        "Password (empty keeps the stored one)",
		"mail.from":               "Sender address (empty: the user name)",
		"mail.sealed":             "The secrets are stored encrypted.",
		"mail.not_sealed":         "The secrets are stored in the database without encryption at rest (blob.encryption is off).",
		"mail.status":             "Status",
		"mail.last_poll":          "Last poll",
		"mail.never":              "never",
		"mail.last_error":         "Last error",
		"mail.recent":             "Recent mails",
		"mail.none":               "No mails yet.",
		"mail.col.received":       "Received",
		"mail.col.sender":         "Sender",
		"mail.col.subject":        "Subject",
		"mail.col.checks":         "Checks",
		"mail.col.reply":          "Answer",
		"mail.state.none":         "—",
		"mail.state.pending":      "pending",
		"mail.state.sent":         "sent",
		"mail.state.failed":       "failed",
		"mail.saved":              "The e-mail settings are saved; the mailbox is polled now.",
		"mail.secret_again":       "The server changed: enter its password or token again, or remove the stored one. A stored secret is only sent to the server it was given for.",
		"mail.bad_text":           "A field holds characters that cannot be stored.",
		"mail.too_long":           "A field is too long.",
		"mail.bad_host":           "The server is not a valid host name.",
		"mail.incomplete":         "To turn the e-mail ingestion on, give the server, the user name and the password or token.",
		"mail.bad_port":           "A port is not between 1 and 65535.",
		"mail.bad_security":       "Choose TLS or STARTTLS.",
		"mail.bad_auth":           "Choose a login.",
		"mail.bad_token_url":      "The token URL must be an https URL.",
		"mail.same_folder":        "The folder of done mails must be another folder.",
		"mail.bad_interval":       "The interval must be between %d minutes and a day.",
		"mail.bad_reply":          "Choose whom to answer.",
		"mail.bad_address":        "An address is not a valid e-mail address.",
		"mail.forward":            "Forward",
		"mail.forward.intro":      "Forward the invoices of each mail, as they came, to another address once they are checked, such as the inbox of your accounts payable system. Answers to a forward go to the invoice's sender.",
		"mail.forward.none":       "nothing",
		"mail.forward.valid":      "the valid invoices",
		"mail.forward.all":        "every checked invoice, with its report",
		"mail.forward_address":    "Forward to",
		"mail.col.forward":        "Forward",
		"mail.state.skipped":      "nothing to forward",
		"mail.forwarded":          "%d invoice(s)",
		"mail.bad_forward":        "Choose what to forward.",
		"mail.forward_loop":       "Forward to another address than the mailbox's own: the forwards would come back and be checked again.",
		"mail.oauth.title":        "Sign in at the provider",
		"mail.oauth.intro":        "Connect the mailbox by signing in at its provider: the server keeps a refresh token, needs no password, and sets the servers itself. Folders, interval and answers below stay as they are.",
		"mail.oauth.connect":      "Connect with %s",
		"mail.oauth.connected_as": "Connected with %s as %s.",
		"mail.oauth.connected":    "The mailbox is connected with %s. Check the folders, then turn the e-mail ingestion on and save.",
		"mail.oauth.flow":         "The sign-in at the provider could not be matched to this browser, or took too long. Start it again.",
		"mail.oauth.refused":      "%s did not grant the access (%s).",
		"mail.oauth.no_refresh":   "%s gave no refresh token; remove the app's access in the account's settings and connect again.",
		"mail.oauth.no_email":     "%s did not name the mailbox's address; enter it as the user name below.",
		"mail.oauth.failed":       "The sign-in at %s failed; try again later.",
	},
	"de": {
		"nav.mail":                "E-Mail",
		"mail.intro":              "Rechnungen an ein Postfach von Ihnen werden geprüft: Der Server fragt den Ordner per IMAP ab, prüft jeden XML- und PDF-Anhang, verschiebt die Mail in den Ordner der erledigten Mails und antwortet auf Wunsch per SMTP mit den Ergebnissen und den HTML-Berichten.",
		"mail.enabled":            "E-Mail-Eingang an",
		"mail.imap":               "Postfach (IMAP)",
		"mail.host":               "Server",
		"mail.port":               "Port",
		"mail.security":           "Sicherheit",
		"mail.sec.tls":            "TLS",
		"mail.sec.starttls":       "STARTTLS",
		"mail.sec.plain":          "keine (nur Entwicklung)",
		"mail.username":           "Benutzername",
		"mail.auth":               "Anmeldung",
		"mail.auth.password":      "Passwort",
		"mail.auth.oauth2":        "OAuth2 (XOAUTH2)",
		"mail.secret":             "Passwort oder OAuth2-Token (Refresh-Token mit Token-URL; leer behält das gespeicherte)",
		"mail.token_url":          "OAuth2-Token-URL (leer: das Token ist ein Access-Token)",
		"mail.client_id":          "OAuth2-Client-ID",
		"mail.client_secret":      "OAuth2-Client-Secret (leer behält das gespeicherte)",
		"mail.secret_set":         "gespeichert",
		"mail.clear":              "Gespeichertes Geheimnis entfernen",
		"mail.folder":             "Ordner",
		"mail.done_folder":        "Ordner der erledigten Mails",
		"mail.interval":           "Abfrage alle (Minuten)",
		"mail.reply":              "Antwort an",
		"mail.reply.none":         "niemanden",
		"mail.reply.sender":       "den Absender",
		"mail.reply.address":      "eine feste Adresse",
		"mail.reply_address":      "Feste Adresse",
		"mail.smtp":               "Antworten (SMTP)",
		"mail.smtp_host":          "Server (leer: der IMAP-Server)",
		"mail.smtp_username":      "Benutzername (leer: die Anmeldung des Postfachs)",
		"mail.smtp_secret":        "Passwort (leer behält das gespeicherte)",
		"mail.from":               "Absenderadresse (leer: der Benutzername)",
		"mail.sealed":             "Die Geheimnisse werden verschlüsselt gespeichert.",
		"mail.not_sealed":         "Die Geheimnisse liegen ohne Verschlüsselung im Ruhezustand in der Datenbank (blob.encryption ist aus).",
		"mail.status":             "Status",
		"mail.last_poll":          "Letzte Abfrage",
		"mail.never":              "nie",
		"mail.last_error":         "Letzter Fehler",
		"mail.recent":             "Letzte Mails",
		"mail.none":               "Noch keine Mails.",
		"mail.col.received":       "Empfangen",
		"mail.col.sender":         "Absender",
		"mail.col.subject":        "Betreff",
		"mail.col.checks":         "Prüfungen",
		"mail.col.reply":          "Antwort",
		"mail.state.none":         "—",
		"mail.state.pending":      "ausstehend",
		"mail.state.sent":         "gesendet",
		"mail.state.failed":       "fehlgeschlagen",
		"mail.saved":              "Die E-Mail-Einstellungen sind gespeichert; das Postfach wird jetzt abgefragt.",
		"mail.secret_again":       "Der Server hat sich geändert: Geben Sie Passwort oder Token erneut ein oder entfernen Sie das gespeicherte. Ein gespeichertes Geheimnis geht nur an den Server, für den es angegeben wurde.",
		"mail.bad_text":           "Ein Feld enthält Zeichen, die nicht gespeichert werden können.",
		"mail.too_long":           "Ein Feld ist zu lang.",
		"mail.bad_host":           "Der Server ist kein gültiger Hostname.",
		"mail.incomplete":         "Um den E-Mail-Eingang einzuschalten, geben Sie Server, Benutzername und Passwort oder Token an.",
		"mail.bad_port":           "Ein Port liegt nicht zwischen 1 und 65535.",
		"mail.bad_security":       "Wählen Sie TLS oder STARTTLS.",
		"mail.bad_auth":           "Wählen Sie eine Anmeldung.",
		"mail.bad_token_url":      "Die Token-URL muss eine https-URL sein.",
		"mail.same_folder":        "Der Ordner der erledigten Mails muss ein anderer Ordner sein.",
		"mail.bad_interval":       "Das Intervall muss zwischen %d Minuten und einem Tag liegen.",
		"mail.bad_reply":          "Wählen Sie, wem geantwortet wird.",
		"mail.bad_address":        "Eine Adresse ist keine gültige E-Mail-Adresse.",
		"mail.forward":            "Weiterleiten",
		"mail.forward.intro":      "Leiten Sie die Rechnungen jeder Mail nach der Prüfung unverändert an eine andere Adresse weiter, etwa an den Eingang Ihrer Kreditorenbuchhaltung. Antworten auf eine Weiterleitung gehen an den Absender der Rechnung.",
		"mail.forward.none":       "nichts",
		"mail.forward.valid":      "die gültigen Rechnungen",
		"mail.forward.all":        "jede geprüfte Rechnung, mit ihrem Bericht",
		"mail.forward_address":    "Weiterleiten an",
		"mail.col.forward":        "Weiterleitung",
		"mail.state.skipped":      "nichts weiterzuleiten",
		"mail.forwarded":          "%d Rechnung(en)",
		"mail.bad_forward":        "Wählen Sie, was weitergeleitet wird.",
		"mail.forward_loop":       "Leiten Sie an eine andere Adresse als die des Postfachs weiter: Die Weiterleitungen kämen zurück und würden erneut geprüft.",
		"mail.oauth.title":        "Beim Anbieter anmelden",
		"mail.oauth.intro":        "Verbinden Sie das Postfach durch eine Anmeldung bei seinem Anbieter: Der Server behält ein Refresh-Token, braucht kein Passwort und setzt die Server selbst. Ordner, Intervall und Antworten unten bleiben, wie sie sind.",
		"mail.oauth.connect":      "Mit %s verbinden",
		"mail.oauth.connected_as": "Verbunden mit %s als %s.",
		"mail.oauth.connected":    "Das Postfach ist mit %s verbunden. Prüfen Sie die Ordner, schalten Sie dann den E-Mail-Eingang ein und speichern Sie.",
		"mail.oauth.flow":         "Die Anmeldung beim Anbieter passt nicht zu diesem Browser oder hat zu lange gedauert. Starten Sie sie erneut.",
		"mail.oauth.refused":      "%s hat den Zugriff nicht gewährt (%s).",
		"mail.oauth.no_refresh":   "%s hat kein Refresh-Token geliefert; entfernen Sie den Zugriff der App in den Kontoeinstellungen und verbinden Sie erneut.",
		"mail.oauth.no_email":     "%s hat die Adresse des Postfachs nicht genannt; tragen Sie sie unten als Benutzernamen ein.",
		"mail.oauth.failed":       "Die Anmeldung bei %s ist fehlgeschlagen; versuchen Sie es später erneut.",
	},
}

func init() {
	for lang, m := range mailTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}

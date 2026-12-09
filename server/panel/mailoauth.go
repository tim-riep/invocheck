package panel

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"

	imail "github.com/tim-riep/invocheck/server/mail"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// MailOAuthCookie holds the flow of a mailbox sign-in at a provider
// (mail.oauth) between the redirect to it and the return.
const MailOAuthCookie = "__Host-invocheck_mailoauth"

// mailFlowTTL is how long a sign-in at a provider may take.
const mailFlowTTL = 10 * time.Minute

// mailFlow is a sign-in in progress. The state sent to the provider is
// the tenant's slug, a dot and Nonce: the redirect URI is the shared
// entry point's, which sends the browser on to the tenant by the slug.
type mailFlow struct {
	TenantID, UserID int64
	Created          time.Time
	Nonce, Verifier  string
	Provider         string
}

func (f mailFlow) encode() string {
	return strings.Join([]string{"v1", strconv.FormatInt(f.TenantID, 10), strconv.FormatInt(f.UserID, 10),
		strconv.FormatInt(f.Created.Unix(), 10), f.Nonce, f.Verifier, f.Provider}, ".")
}

func decodeMailFlow(s string) (mailFlow, bool) {
	parts := strings.Split(s, ".")
	if len(s) > 512 || len(parts) != 7 || parts[0] != "v1" {
		return mailFlow{}, false
	}
	tid, err1 := strconv.ParseInt(parts[1], 10, 64)
	uid, err2 := strconv.ParseInt(parts[2], 10, 64)
	created, err3 := strconv.ParseInt(parts[3], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || parts[4] == "" || parts[5] == "" || parts[6] == "" {
		return mailFlow{}, false
	}
	return mailFlow{TenantID: tid, UserID: uid, Created: time.Unix(created, 0), Nonce: parts[4], Verifier: parts[5],
		Provider: parts[6]}, true
}

func (p *Panel) setMailFlowCookie(w http.ResponseWriter, value string) {
	c := &http.Cookie{Name: p.cookieName(MailOAuthCookie), Value: value, Path: "/",
		Secure: !p.o.InsecureCookies, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(mailFlowTTL / time.Second)}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

// mailOAuthStart sends the owner's browser to the provider's sign-in.
func (p *Panel) mailOAuthStart(w http.ResponseWriter, r *http.Request, rq *request) {
	if p.mail == nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	pr := p.mail.Provider(r.URL.Query().Get("provider"))
	if pr == nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	b := make([]byte, 32)
	rand.Read(b)
	f := mailFlow{TenantID: rq.tenant.ID, UserID: rq.session.User.ID, Created: time.Now(),
		Nonce: base64.RawURLEncoding.EncodeToString(b), Verifier: oauth2.GenerateVerifier(), Provider: pr.Name}
	p.setMailFlowCookie(w, f.encode())
	http.Redirect(w, r, pr.AuthCodeURL(p.mailRedirect(r), rq.tenant.Slug+"."+f.Nonce, f.Verifier), http.StatusSeeOther)
}

// mailOAuthReturn finishes a sign-in: the shared entry point sent the
// browser here with the provider's answer. The flow must be this
// browser's, of this tenant and this owner; the code is exchanged for the
// refresh token, and the mailbox is set up with the provider's servers
// (the folders, the interval and the answers stay as they were).
func (p *Panel) mailOAuthReturn(w http.ResponseWriter, r *http.Request, rq *request) {
	if p.mail == nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	c, err := r.Cookie(p.cookieName(MailOAuthCookie))
	// The flow is used once, whatever happens.
	p.setMailFlowCookie(w, "")
	bad := func(key string, args ...any) {
		p.mailView(w, rq, http.StatusBadRequest, "", text(rq.lang, key, args...), nil)
	}
	if err != nil {
		bad("mail.oauth.flow")
		return
	}
	f, ok := decodeMailFlow(c.Value)
	q := r.URL.Query()
	age := time.Since(f.Created)
	if !ok || f.TenantID != rq.tenant.ID || f.UserID != rq.session.User.ID || age > mailFlowTTL || age < -time.Minute ||
		!sameToken(q.Get("state"), rq.tenant.Slug+"."+f.Nonce) {
		bad("mail.oauth.flow")
		return
	}
	pr := p.mail.Provider(f.Provider)
	if pr == nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	if e := q.Get("error"); e != "" {
		// The provider's code is short and safe; its description may
		// echo input and is not shown.
		if len(e) > 64 || !storable(e) {
			e = "error"
		}
		p.mailView(w, rq, http.StatusBadGateway, "", text(rq.lang, "mail.oauth.refused", pr.Label, e), nil)
		return
	}
	code := q.Get("code")
	if code == "" || len(code) > 4096 {
		bad("mail.oauth.flow")
		return
	}
	ctx := r.Context()
	g, err := p.mail.Exchange(ctx, pr, p.mailRedirect(r), code, f.Verifier)
	switch {
	case errors.Is(err, imail.ErrNoRefreshToken):
		p.mailView(w, rq, http.StatusBadGateway, "", text(rq.lang, "mail.oauth.no_refresh", pr.Label), nil)
		return
	case errors.Is(err, imail.ErrNoEmail):
		p.mailView(w, rq, http.StatusBadGateway, "", text(rq.lang, "mail.oauth.no_email", pr.Label), nil)
		return
	case err != nil:
		p.o.Log.Warn("panel mail oauth exchange failed", "tenant", rq.tenant.Slug, "provider", pr.Name, "error", err.Error())
		p.mailView(w, rq, http.StatusBadGateway, "", text(rq.lang, "mail.oauth.failed", pr.Label), nil)
		return
	}
	if len(g.RefreshToken) > 8192 || !storable(g.RefreshToken, g.Email) {
		p.mailView(w, rq, http.StatusBadGateway, "", text(rq.lang, "mail.oauth.failed", pr.Label), nil)
		return
	}
	a, err := p.o.DB.MailAccount(ctx, rq.tenant.ID)
	if errors.Is(err, store.ErrNotFound) {
		a, err = &store.MailAccount{TenantID: rq.tenant.ID, Folder: "INBOX", DoneFolder: imail.DefaultDoneFolder,
			Interval: max(5*time.Minute, p.mail.MinInterval()), Reply: store.MailReplyNone}, nil
	}
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	secret, err := seal.SealSecret(ctx, p.mail.Keys(), rq.tenant.ID, imail.SecretName, g.RefreshToken)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	note := ""
	if !strings.EqualFold(a.Username, g.Email) {
		// Another mailbox: the sender address of the one before would be
		// refused by the provider's SMTP server (review BX2).
		a.SMTPFrom = ""
	}
	if a.Forward != store.MailForwardNone && strings.EqualFold(a.ForwardAddress, g.Email) {
		// The forwards would come back to the mailbox and be checked
		// again, as the form refuses (review BX2).
		a.Forward, note = store.MailForwardNone, " forward=none (its address is the mailbox's)"
	}
	a.Host, a.Port, a.Security = pr.IMAPHost, pr.IMAPPort, store.MailTLS
	a.Username, a.Auth, a.Secret = g.Email, store.MailAuthOAuth2, secret
	a.TokenURL, a.ClientID, a.ClientSecret, a.OAuthProvider = pr.TokenURL, pr.ClientID, "", pr.Name
	// The answers go through the provider's SMTP server with the same
	// token.
	a.SMTPHost, a.SMTPPort, a.SMTPSecurity, a.SMTPUsername, a.SMTPSecret = pr.SMTPHost, pr.SMTPPort, pr.SMTPSecurity, "", ""
	if err := p.o.DB.SetMailAccount(ctx, a); err != nil {
		p.actionFailed(w, rq, err)
		return
	}
	p.o.Log.Info("panel mailbox connected", "tenant", rq.tenant.Slug, "user_id", rq.session.User.ID, "provider", pr.Name)
	p.audit(rq, store.AuditMailChange, a.Host, fmt.Sprintf("connected with %s: user=%s enabled=%t%s", pr.Name, a.Username, a.Enabled, note))
	if a.Enabled {
		p.mail.Wake()
	}
	// The address bar is cleared of the code.
	http.Redirect(w, r, rq.base+"/mail?connected="+pr.Name, http.StatusSeeOther)
}

// mailRedirect is the redirect URI registered at the providers.
func (p *Panel) mailRedirect(r *http.Request) string {
	if p.mailRedirectURI != nil {
		return p.mailRedirectURI(r)
	}
	scheme := "https"
	if p.o.InsecureCookies {
		scheme = "http"
	}
	return scheme + "://" + r.Host + "/shared/mail/oauth"
}

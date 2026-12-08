package mail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// Provider is an OAuth2 provider the operator configured (mail.oauth): a
// tenant owner connects a mailbox of it in the panel by signing in there,
// and the server keeps the refresh token. Its client is the operator's
// application, registered once with the redirect URI of the shared entry
// point.
type Provider struct {
	// Name is the key in the configuration (microsoft, google); Label
	// the name shown on the button.
	Name, Label string
	// AuthURL and TokenURL are the provider's endpoints; Scopes the
	// access asked for (IMAP and SMTP, offline access, the e-mail
	// address); AuthParams further parameters of the authorization
	// request.
	AuthURL, TokenURL string
	Scopes            []string
	AuthParams        map[string]string
	ClientID          string
	ClientSecret      string
	// The mailbox's servers.
	IMAPHost     string
	IMAPPort     int
	SMTPHost     string
	SMTPPort     int
	SMTPSecurity string
}

// Providers are the known OAuth2 providers of mailboxes by name.
var Providers = []string{"microsoft", "google"}

// NewProvider returns the provider name with the operator's client; tenant
// is Microsoft's directory ("" or "common": any work, school or personal
// account), authURL and tokenURL replace the endpoints if set (another
// cloud, tests). ok is false for an unknown name.
func NewProvider(name, clientID, clientSecret, tenant, authURL, tokenURL string) (pr *Provider, ok bool) {
	switch name {
	case "microsoft":
		if tenant == "" {
			tenant = "common"
		}
		base := "https://login.microsoftonline.com/" + tenant + "/oauth2/v2.0/"
		pr = &Provider{Label: "Microsoft 365", AuthURL: base + "authorize", TokenURL: base + "token",
			Scopes: []string{"https://outlook.office.com/IMAP.AccessAsUser.All", "https://outlook.office.com/SMTP.Send",
				"offline_access", "openid", "email"},
			AuthParams: map[string]string{"prompt": "select_account"},
			IMAPHost:   "outlook.office365.com", IMAPPort: 993,
			SMTPHost: "smtp.office365.com", SMTPPort: 587, SMTPSecurity: store.MailStartTLS}
	case "google":
		pr = &Provider{Label: "Google", AuthURL: "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL: "https://oauth2.googleapis.com/token", Scopes: []string{"https://mail.google.com/", "openid", "email"},
			// Google gives a refresh token only for offline access, and
			// again only with a new consent.
			AuthParams: map[string]string{"access_type": "offline", "prompt": "consent"},
			IMAPHost:   "imap.gmail.com", IMAPPort: 993,
			SMTPHost: "smtp.gmail.com", SMTPPort: 465, SMTPSecurity: store.MailTLS}
	default:
		return nil, false
	}
	pr.Name, pr.ClientID, pr.ClientSecret = name, clientID, clientSecret
	if authURL != "" {
		pr.AuthURL = authURL
	}
	if tokenURL != "" {
		pr.TokenURL = tokenURL
	}
	return pr, true
}

func (pr *Provider) config(redirect string) *oauth2.Config {
	return &oauth2.Config{ClientID: pr.ClientID, ClientSecret: pr.ClientSecret, RedirectURL: redirect, Scopes: pr.Scopes,
		Endpoint: oauth2.Endpoint{AuthURL: pr.AuthURL, TokenURL: pr.TokenURL}}
}

// AuthCodeURL is where the browser signs in: state is the flow's, the
// PKCE challenge is made from verifier.
func (pr *Provider) AuthCodeURL(redirect, state, verifier string) string {
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier)}
	for k, v := range pr.AuthParams {
		opts = append(opts, oauth2.SetAuthURLParam(k, v))
	}
	return pr.config(redirect).AuthCodeURL(state, opts...)
}

// Grant is what a sign-in at a provider gives: the refresh token and the
// signed-in mailbox's address.
type Grant struct {
	RefreshToken string
	Email        string
}

// Errors of Exchange that the panel names.
var (
	ErrNoRefreshToken = errors.New("the provider gave no refresh token")
	ErrNoEmail        = errors.New("the provider did not name the mailbox's address")
)

// Exchange trades the code of a sign-in for the tokens. The address is
// read from the ID token without checking its signature: it comes
// straight from the token endpoint over TLS (OpenID Connect Core 3.1.3.7),
// and it is only the user name the owner can change.
func (p *Poller) Exchange(ctx context.Context, pr *Provider, redirect, code, verifier string) (*Grant, error) {
	ctx, cancel := context.WithTimeout(ctx, p.o.Timeout)
	defer cancel()
	ctx = context.WithValue(ctx, oauth2.HTTPClient, p.o.OAuthClient)
	t, err := pr.config(redirect).Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("exchanging the code at %s: %w", pr.Label, err)
	}
	if t.RefreshToken == "" {
		return nil, ErrNoRefreshToken
	}
	g := &Grant{RefreshToken: t.RefreshToken}
	if id, _ := t.Extra("id_token").(string); id != "" {
		g.Email = idTokenEmail(id)
	}
	if g.Email == "" {
		return nil, ErrNoEmail
	}
	return g, nil
}

// idTokenEmail is the e-mail address an ID token names ("" if none):
// email, else preferred_username if it is an address (Microsoft).
func idTokenEmail(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(parts[1]) > 16<<10 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	var c struct {
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
	}
	if json.Unmarshal(b, &c) != nil {
		return ""
	}
	for _, s := range []string{c.Email, c.PreferredUsername} {
		s = strings.TrimSpace(s)
		if strings.Count(s, "@") == 1 && len(s) <= 254 && !strings.ContainsAny(s, " \t\r\n\"<>") {
			return strings.ToLower(s)
		}
	}
	return ""
}

// Provider returns the configured provider of name (nil if none).
func (p *Poller) Provider(name string) *Provider {
	for _, pr := range p.o.OAuth {
		if pr.Name == name {
			return pr
		}
	}
	return nil
}

// OAuthProviders are the configured providers in the order of
// Providers.
func (p *Poller) OAuthProviders() []*Provider { return p.o.OAuth }

// accessToken fetches an access token of the account with its refresh
// token. A refresh token the provider rotated is stored in place of the
// old one (Microsoft's expire after 90 days without use, so a mailbox
// polled for longer needs the new ones).
func (p *Poller) accessToken(ctx context.Context, a *store.MailAccount, c creds) (string, error) {
	cfg := oauth2.Config{ClientID: a.ClientID, ClientSecret: c.clientSecret, Endpoint: oauth2.Endpoint{TokenURL: a.TokenURL}}
	client := p.o.HTTPClient
	if a.OAuthProvider != "" {
		pr := p.Provider(a.OAuthProvider)
		if pr == nil {
			return "", fmt.Errorf("the mailbox was connected with %s, which is no longer configured (mail.oauth)", a.OAuthProvider)
		}
		// The operator's endpoint, reached like any outside service.
		cfg = *pr.config("")
		client = p.o.OAuthClient
	}
	tctx := context.WithValue(ctx, oauth2.HTTPClient, client)
	t, err := cfg.TokenSource(tctx, &oauth2.Token{RefreshToken: c.secret}).Token()
	if err != nil {
		return "", fmt.Errorf("fetching an OAuth2 access token: %w", err)
	}
	if t.RefreshToken != "" && t.RefreshToken != c.secret && len(t.RefreshToken) <= 8192 {
		p.keepRefreshToken(context.WithoutCancel(ctx), a, t.RefreshToken)
	}
	return t.AccessToken, nil
}

// keepRefreshToken stores a rotated refresh token of the account; a
// failure is logged (the old token may still be valid).
func (p *Poller) keepRefreshToken(ctx context.Context, a *store.MailAccount, token string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sealed, err := seal.SealSecret(ctx, p.o.Keys, a.TenantID, SecretName, token)
	if err == nil {
		var ok bool
		if ok, err = p.o.DB.ReplaceMailSecret(ctx, a.TenantID, a.Secret, sealed); err == nil && ok {
			a.Secret = sealed
		}
	}
	if err != nil {
		p.o.Log.Warn("mail: storing a rotated refresh token", "tenant", a.TenantSlug, "error", err.Error())
	}
}

// defaultOAuthClient reaches the operator's providers: through the
// environment's proxy, without the policy of the tenants' servers.
func defaultOAuthClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

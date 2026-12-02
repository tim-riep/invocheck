// Package oidctest is a fake OIDC provider for tests: discovery, a JWKS
// with a generated RSA key, an authorize endpoint that redirects back with
// a code at once, and a token endpoint that checks the client secret and
// the PKCE verifier and issues a signed ID token.
package oidctest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"time"
)

// Provider is a fake OIDC provider. Set its fields before a login.
type Provider struct {
	*httptest.Server
	ClientID, ClientSecret string
	key                    *rsa.PrivateKey

	mu sync.Mutex
	// Subject and Claims go into the next ID tokens (besides iss, sub,
	// aud, exp, iat and nonce).
	Subject string
	Claims  map[string]any
	// Nonce, if set, replaces the nonce of the authorization request in
	// the ID token.
	Nonce string
	// Down makes discovery answer 503.
	Down bool
	// OnToken, if set, runs before the token endpoint answers a code
	// it issues a token for: what happens while a login waits for its
	// token.
	OnToken func()
	// Requests counts the requests by path.
	Requests map[string]int
	// TokenErrors records why token requests were refused.
	TokenErrors []string
	codes       map[string]grant
}

type grant struct {
	challenge, nonce, redirect string
}

// New starts a fake provider; Close it when done.
func New(clientID, clientSecret string) *Provider {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	p := &Provider{ClientID: clientID, ClientSecret: clientSecret, key: key, Subject: "sub-1",
		Claims: map[string]any{}, Requests: map[string]int{}, codes: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /jwks", p.jwks)
	mux.HandleFunc("GET /authorize", p.authorize)
	mux.HandleFunc("POST /token", p.token)
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.Requests[r.URL.Path]++
		p.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	return p
}

// Issuer is the provider's issuer URL.
func (p *Provider) Issuer() string { return p.URL }

// Set changes the provider under its lock.
func (p *Provider) Set(fn func(p *Provider)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fn(p)
}

// Count returns how often path was requested.
func (p *Provider) Count(path string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Requests[path]
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (p *Provider) discovery(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	down := p.Down
	p.mu.Unlock()
	if down {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, 200, map[string]any{
		"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
		"jwks_uri": p.URL + "/jwks", "response_types_supported": []string{"code"},
		"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported": []string{"S256"},
	})
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (p *Provider) jwks(w http.ResponseWriter, r *http.Request) {
	pub := p.key.PublicKey
	writeJSON(w, 200, map[string]any{"keys": []any{map[string]any{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
		"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

func random() string {
	b := make([]byte, 16)
	rand.Read(b)
	return b64(b)
}

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != p.ClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("redirect_uri") == "" {
		http.Error(w, "bad authorization request", http.StatusBadRequest)
		return
	}
	code := random()
	p.mu.Lock()
	p.codes[code] = grant{challenge: q.Get("code_challenge"), nonce: q.Get("nonce"), redirect: q.Get("redirect_uri")}
	p.mu.Unlock()
	u, _ := url.Parse(q.Get("redirect_uri"))
	v := u.Query()
	v.Set("code", code)
	v.Set("state", q.Get("state"))
	u.RawQuery = v.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (p *Provider) refuse(w http.ResponseWriter, why string) {
	p.mu.Lock()
	p.TokenErrors = append(p.TokenErrors, why)
	p.mu.Unlock()
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	} else {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	}
	if id != p.ClientID || subtle.ConstantTimeCompare([]byte(secret), []byte(p.ClientSecret)) != 1 {
		p.refuse(w, "client")
		return
	}
	code := r.PostForm.Get("code")
	p.mu.Lock()
	g, found := p.codes[code]
	delete(p.codes, code)
	claims := map[string]any{}
	for k, v := range p.Claims {
		claims[k] = v
	}
	sub, nonce, onToken := p.Subject, p.Nonce, p.OnToken
	p.mu.Unlock()
	if r.PostForm.Get("grant_type") != "authorization_code" || !found {
		p.refuse(w, "code")
		return
	}
	if r.PostForm.Get("redirect_uri") != g.redirect {
		p.refuse(w, "redirect_uri")
		return
	}
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if b64(sum[:]) != g.challenge {
		p.refuse(w, "pkce")
		return
	}
	if nonce == "" {
		nonce = g.nonce
	}
	if onToken != nil {
		onToken()
	}
	now := time.Now()
	claims["iss"], claims["sub"], claims["aud"] = p.URL, sub, p.ClientID
	claims["iat"], claims["exp"], claims["nonce"] = now.Unix(), now.Add(5*time.Minute).Unix(), nonce
	writeJSON(w, 200, map[string]any{"access_token": random(), "token_type": "Bearer", "expires_in": 300, "id_token": p.Sign(claims)})
}

// Sign returns a JWT of claims signed with the provider's key (RS256).
func (p *Provider) Sign(claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "k1"})
	c, _ := json.Marshal(claims)
	in := b64(h) + "." + b64(c)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return in + "." + b64(sig)
}

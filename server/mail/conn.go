package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
	"golang.org/x/oauth2"

	"github.com/tim-riep/invocheck/server/store"
)

// dial connects to host:port at an address the policy allows; the
// connection is in the clear (TLS is the caller's).
func (p *Poller) dial(ctx context.Context, host string, port int) (net.Conn, error) {
	ips, err := p.o.Policy.Resolve(ctx, p.o.Resolver, host)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: p.o.Timeout}
	var errs []error
	for _, ip := range ips {
		c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
		if err == nil {
			c.SetDeadline(time.Now().Add(p.o.Timeout))
			return c, nil
		}
		errs = append(errs, err)
	}
	return nil, fmt.Errorf("connecting to %s:%d: %w", host, port, errors.Join(errs...))
}

// tlsConfig is the TLS configuration for host.
func (p *Poller) tlsConfig(host string) *tls.Config {
	c := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if p.o.RootCAs != nil {
		c.RootCAs = p.o.RootCAs
	}
	return c
}

// checkSecurity refuses a connection in the clear unless allowed.
func (p *Poller) checkSecurity(sec string) error {
	switch sec {
	case store.MailTLS, store.MailStartTLS:
		return nil
	case store.MailPlain:
		if p.o.AllowInsecure {
			return nil
		}
		return errors.New("connections without TLS are not allowed (mail.allow_insecure)")
	}
	return fmt.Errorf("unknown security %q", sec)
}

// creds are the opened secrets of an account.
type creds struct {
	secret, clientSecret, smtpSecret string
}

// saslClient returns the SASL client of an account's mailbox: PLAIN with
// the password, or XOAUTH2 with an access token (the secret itself, or,
// with a token URL, one fetched with the secret as refresh token).
func (p *Poller) saslClient(ctx context.Context, a *store.MailAccount, c creds) (sasl.Client, error) {
	if a.Auth != store.MailAuthOAuth2 {
		return sasl.NewPlainClient("", a.Username, c.secret), nil
	}
	token := c.secret
	if a.TokenURL != "" {
		cfg := oauth2.Config{ClientID: a.ClientID, ClientSecret: c.clientSecret, Endpoint: oauth2.Endpoint{TokenURL: a.TokenURL}}
		tctx := context.WithValue(ctx, oauth2.HTTPClient, p.o.HTTPClient)
		t, err := cfg.TokenSource(tctx, &oauth2.Token{RefreshToken: c.secret}).Token()
		if err != nil {
			return nil, fmt.Errorf("fetching an OAuth2 access token: %w", err)
		}
		token = t.AccessToken
	}
	return xoauth2{a.Username, token}, nil
}

// xoauth2 is the SASL mechanism XOAUTH2 (Google, Microsoft).
type xoauth2 struct{ user, token string }

func (x xoauth2) Start() (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + x.user + "\x01auth=Bearer " + x.token + "\x01\x01"), nil
}

func (x xoauth2) Next(challenge []byte) ([]byte, error) {
	// An error is sent as a challenge; the empty answer ends the exchange.
	return []byte{}, nil
}

// openIMAP connects and logs in to the account's mailbox.
func (p *Poller) openIMAP(ctx context.Context, a *store.MailAccount, c creds) (*imapclient.Client, error) {
	if err := p.checkSecurity(a.Security); err != nil {
		return nil, err
	}
	conn, err := p.dial(ctx, a.Host, a.Port)
	if err != nil {
		return nil, err
	}
	opts := &imapclient.Options{TLSConfig: p.tlsConfig(a.Host)}
	var cl *imapclient.Client
	switch a.Security {
	case store.MailTLS:
		cl = imapclient.New(tls.Client(conn, opts.TLSConfig), opts)
	case store.MailStartTLS:
		if cl, err = imapclient.NewStartTLS(conn, opts); err != nil {
			conn.Close()
			return nil, fmt.Errorf("STARTTLS: %w", err)
		}
	default:
		cl = imapclient.New(conn, opts)
	}
	if err := cl.WaitGreeting(); err != nil {
		cl.Close()
		return nil, fmt.Errorf("IMAP greeting: %w", err)
	}
	if a.Auth == store.MailAuthOAuth2 {
		sc, err := p.saslClient(ctx, a, c)
		if err == nil {
			err = cl.Authenticate(sc)
		}
		if err != nil {
			cl.Close()
			return nil, fmt.Errorf("IMAP login: %w", err)
		}
		return cl, nil
	}
	if err := cl.Login(a.Username, c.secret).Wait(); err != nil {
		cl.Close()
		return nil, fmt.Errorf("IMAP login: %w", err)
	}
	return cl, nil
}

// smtpTarget is where an account's replies are sent and how.
func smtpTarget(a *store.MailAccount, c creds) (host string, port int, sec, user, secret string, oauth bool) {
	host, port, sec = a.SMTPHost, a.SMTPPort, a.SMTPSecurity
	if host == "" {
		host = a.Host
	}
	if a.SMTPUsername != "" {
		return host, port, sec, a.SMTPUsername, c.smtpSecret, false
	}
	return host, port, sec, a.Username, c.secret, a.Auth == store.MailAuthOAuth2
}

// send sends msg from from to the recipient by the account's SMTP server.
func (p *Poller) send(ctx context.Context, a *store.MailAccount, c creds, from, to string, msg []byte) error {
	host, port, sec, user, secret, oauth := smtpTarget(a, c)
	if err := p.checkSecurity(sec); err != nil {
		return err
	}
	conn, err := p.dial(ctx, host, port)
	if err != nil {
		return err
	}
	var cl *smtp.Client
	switch sec {
	case store.MailTLS:
		cl = smtp.NewClient(tls.Client(conn, p.tlsConfig(host)))
	case store.MailStartTLS:
		if cl, err = smtp.NewClientStartTLS(conn, p.tlsConfig(host)); err != nil {
			conn.Close()
			return fmt.Errorf("SMTP STARTTLS: %w", err)
		}
	default:
		cl = smtp.NewClient(conn)
	}
	defer cl.Close()
	// A server that offers no AUTH (a relay that trusts its network)
	// gets no credentials.
	if ok, _ := cl.Extension("AUTH"); user != "" && ok {
		var sc sasl.Client
		if oauth {
			if sc, err = p.saslClient(ctx, a, c); err != nil {
				return err
			}
		} else {
			sc = sasl.NewPlainClient("", user, secret)
		}
		if err := cl.Auth(sc); err != nil {
			return fmt.Errorf("SMTP login: %w", err)
		}
	}
	if err := cl.SendMail(from, []string{to}, bytesReader(msg)); err != nil {
		return fmt.Errorf("SMTP: %w", err)
	}
	return cl.Quit()
}

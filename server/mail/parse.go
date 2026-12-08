package mail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"path"
	"strings"

	"github.com/emersion/go-message"
	_ "github.com/emersion/go-message/charset" // the usual charsets of headers and names
	gomail "github.com/emersion/go-message/mail"
)

// parsed is what the poller takes from a mail.
type parsed struct {
	messageID string
	from      string // the From address
	replyAddr string // Reply-To, else From
	subject   string
	automatic bool // Auto-Submitted, a list or bulk mail
	answer    bool // an automatic answer (auto-replied) or a bounce
	files     []file
	skipped   []string
}

type file struct {
	name string
	data []byte
}

// maxParts bounds the parts of a mail that are looked at.
const maxParts = 200

// parse reads a mail. An invoice is a part named *.xml or *.pdf, or of
// the type application/xml, text/xml or application/pdf, that is not the
// mail's text; at most maxFiles are taken, the others are skipped with a
// reason.
func parse(raw []byte, maxFiles int) *parsed {
	m := &parsed{}
	r, err := gomail.CreateReader(bytes.NewReader(raw))
	if err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
		m.skipped = append(m.skipped, "the mail could not be read: "+err.Error())
		return m
	}
	h := r.Header
	m.messageID, _ = h.MessageID()
	m.subject, _ = h.Subject()
	if from, err := h.AddressList("From"); err == nil && len(from) > 0 {
		m.from = from[0].Address
	}
	m.replyAddr = m.from
	if rt, err := h.AddressList("Reply-To"); err == nil && len(rt) > 0 {
		m.replyAddr = rt[0].Address
	}
	auto := strings.ToLower(strings.TrimSpace(h.Get("Auto-Submitted")))
	prec := strings.ToLower(strings.TrimSpace(h.Get("Precedence")))
	m.answer = auto == "auto-replied" || bounce(h.Header, m.from)
	// X-Auto-Response-Suppress asks for no automatic answer to the
	// sender; the mail itself is no answer.
	m.automatic = (auto != "" && auto != "no") || h.Get("List-Id") != "" || prec == "bulk" || prec == "list" || prec == "junk" ||
		h.Get("X-Auto-Response-Suppress") != "" || m.answer
	for n := 0; n < maxParts; n++ {
		p, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
			m.skipped = append(m.skipped, "a part of the mail could not be read: "+err.Error())
			break
		}
		if p == nil {
			break
		}
		var name, ctype string
		inline := false
		switch ph := p.Header.(type) {
		case *gomail.AttachmentHeader:
			name, _ = ph.Filename()
			ctype, _, _ = ph.ContentType()
		case *gomail.InlineHeader:
			ctype, params, _ := ph.ContentType()
			name = params["name"]
			_, dp, _ := ph.ContentDisposition()
			if name == "" {
				name = dp["filename"]
			}
			inline = true
			if strings.HasPrefix(ctype, "text/plain") || strings.HasPrefix(ctype, "text/html") {
				continue
			}
		}
		name = path.Base(strings.ReplaceAll(name, `\`, "/"))
		if name == "." || name == "/" {
			name = ""
		}
		if !invoice(name, ctype) {
			if !inline && name != "" {
				m.skipped = append(m.skipped, name+": not an XML or PDF file")
			}
			continue
		}
		if name == "" {
			name = fmt.Sprintf("attachment-%d", len(m.files)+1)
		}
		if len(m.files) >= maxFiles {
			m.skipped = append(m.skipped, fmt.Sprintf("%s: more than %d invoices in the mail", name, maxFiles))
			continue
		}
		data, err := io.ReadAll(p.Body)
		if err != nil {
			m.skipped = append(m.skipped, name+": could not be read: "+err.Error())
			continue
		}
		m.files = append(m.files, file{name: name, data: data})
	}
	return m
}

// invoice reports whether a part of name and type is an invoice.
func invoice(name, ctype string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".xml", ".pdf":
		return true
	}
	switch strings.ToLower(ctype) {
	case "application/xml", "text/xml", "application/pdf":
		return true
	}
	return false
}

// netResolver is net.DefaultResolver.
type netResolver struct{}

func (netResolver) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, network, host)
}

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

// bounce reports whether a mail is a delivery report or another
// automatic answer that carries no Auto-Submitted: a report
// (multipart/report, RFC 6522), a mail with the null return path, one
// from a mailer daemon or postmaster, or one marked as an automatic
// answer by the headers of other mail systems (X-Autoreply). Answering one would
// answer the bounce of the own answer, again and again (review BV1).
func bounce(h message.Header, from string) bool {
	if ct, _, err := h.ContentType(); err == nil && ct == "multipart/report" {
		return true
	}
	if rp := strings.TrimSpace(h.Get("Return-Path")); rp == "<>" {
		return true
	}
	if h.Get("X-Autoreply") != "" || h.Get("X-Autorespond") != "" {
		return true
	}
	local, _, _ := strings.Cut(strings.ToLower(from), "@")
	return local == "mailer-daemon" || local == "postmaster"
}

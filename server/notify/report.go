package notify

import (
	"bytes"
	"context"
	"errors"

	gomail "github.com/emersion/go-message/mail"
)

// Report is a check's report mailed from the tenant's panel to someone
// outside the tenant, usually the invoice's supplier: a text and the
// HTML report attached.
type Report struct {
	// To is the recipient, one plain address.
	To string
	// ReplyTo is the address of the user who sends it, so that answers
	// reach the tenant and not the platform ("" none).
	ReplyTo string
	// Sender names the tenant in the From header ("NAME via invocheck").
	Sender  string
	Subject string
	Text    string
	// HTML is the report, attached as FileName.
	HTML     []byte
	FileName string
	// Files are attached after the report, such as a forwarded invoice.
	Files []File
	// Automatic marks a mail no person sent (an automatic report mail, a
	// forward): Auto-Submitted keeps the receiver's robots, such as an
	// absence notice, from answering it (RFC 3834).
	Automatic bool
}

// File is an attachment of a mail.
type File struct {
	Name, ContentType string
	Data              []byte
}

// SendReport mails the report by the platform's SMTP server.
func (n *Notifier) SendReport(ctx context.Context, r Report) error {
	msg, err := n.composeReport(r)
	if err != nil {
		return err
	}
	return n.send(ctx, []string{r.To}, msg)
}

// composeReport builds the mail of a report.
func (n *Notifier) composeReport(r Report) ([]byte, error) {
	if r.To == "" {
		return nil, errors.New("no recipient")
	}
	var h gomail.Header
	h.SetDate(n.o.DB.Now())
	name := "invocheck"
	if r.Sender != "" {
		name = r.Sender + " via invocheck"
	}
	h.SetAddressList("From", []*gomail.Address{{Name: name, Address: n.o.SMTP.From}})
	h.SetAddressList("To", []*gomail.Address{{Address: r.To}})
	if r.ReplyTo != "" {
		h.SetAddressList("Reply-To", []*gomail.Address{{Address: r.ReplyTo}})
	}
	h.SetSubject(r.Subject)
	if r.Automatic {
		h.Set("Auto-Submitted", "auto-generated")
	}
	if err := h.GenerateMessageID(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	w, err := gomail.CreateWriter(&b, h)
	if err != nil {
		return nil, err
	}
	var th gomail.InlineHeader
	th.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	tw, err := w.CreateSingleInline(th)
	if err != nil {
		return nil, err
	}
	tw.Write([]byte(r.Text))
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if len(r.HTML) > 0 {
		var ah gomail.AttachmentHeader
		ah.SetContentType("text/html", map[string]string{"charset": "utf-8"})
		ah.SetFilename(r.FileName)
		aw, err := w.CreateAttachment(ah)
		if err != nil {
			return nil, err
		}
		aw.Write(r.HTML)
		if err := aw.Close(); err != nil {
			return nil, err
		}
	}
	for _, f := range r.Files {
		var ah gomail.AttachmentHeader
		ah.SetContentType(f.ContentType, nil)
		ah.SetFilename(f.Name)
		aw, err := w.CreateAttachment(ah)
		if err != nil {
			return nil, err
		}
		aw.Write(f.Data)
		if err := aw.Close(); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Package measure counts the checks of the server: the event of one check,
// the document key it is counted by, the measurement database (measure.db)
// with its daily rollups, the ingest and statistics HTTP API of the
// measurement role, and the statistics queries of the admin panel.
//
// A document is identified by the seller's VAT identifier (BT-31), or else
// its tax registration identifier (BT-32), and the invoice number (BT-1),
// read from the BillingDocument of the report. Only a hash of them, keyed
// by the tenant, is stored, so the database holds no identifier or number
// and the documents of two tenants cannot be correlated.
package measure

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/tim-riep/invocheck"
)

// Key is the counting key of a document as read from its BillingDocument,
// normalised.
type Key struct {
	// Scheme is "VAT" for BT-31 or "TAX" for BT-32.
	Scheme string
	// Identifier is the seller identifier: trimmed, upper case, without
	// spaces, dots and hyphens.
	Identifier string
	// Number is the invoice number (BT-1), trimmed and upper case.
	Number string
}

// Hash is the hex SHA-256 of the key for a tenant:
// sha256(tenant id, NUL, scheme ":" identifier, NUL, number).
func (k Key) Hash(tenantID int64) string {
	h := sha256.New()
	io.WriteString(h, strconv.FormatInt(tenantID, 10))
	h.Write([]byte{0})
	io.WriteString(h, k.Scheme+":"+k.Identifier)
	h.Write([]byte{0})
	io.WriteString(h, k.Number)
	return hex.EncodeToString(h.Sum(nil))
}

// NormaliseIdentifier trims s, upper-cases it and removes spaces, dots and
// hyphens, so "de 314.159-262" and "DE314159262" are the same seller.
func NormaliseIdentifier(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r', ' ', '.', '-':
			return -1
		}
		return r
	}, strings.ToUpper(strings.TrimSpace(s)))
}

// NormaliseNumber trims and upper-cases an invoice number; its inner
// characters are kept, since "2026-041" and "2026041" may be two invoices.
func NormaliseNumber(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// ErrNoKey is returned when a BillingDocument has no seller identifier
// (neither BT-31 nor BT-32) or no invoice number.
var ErrNoKey = errors.New("measure: the document has no seller identifier or no invoice number")

// ExtractKey reads the key of a BillingDocument: /BillingDocument/Seller/
// VATIdentifier, or else /BillingDocument/Seller/TaxRegistrationIdentifier,
// and /BillingDocument/DocumentNumber. Elements are matched by local name
// in the BillingDocument namespace at exactly these paths, so the buyer's
// or a tax representative's identifiers are never taken. It returns
// ErrNoKey if a part is missing or empty, and the parse error if bd is not
// a BillingDocument.
func ExtractKey(bd []byte) (Key, error) {
	dec := xml.NewDecoder(bytes.NewReader(bd))
	// The BillingDocument is written by the library from a checked input;
	// no entities are expected, and none are expanded.
	dec.Strict = true
	var (
		path            []string
		vat, tax, num   string
		text            strings.Builder
		root            bool
		inVAT, inTAX, n bool
	)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Key{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(path) == 0 {
				if t.Name.Local != "BillingDocument" {
					return Key{}, errors.New("measure: not a BillingDocument")
				}
				root = true
			}
			path = append(path, t.Name.Local)
			text.Reset()
			p := strings.Join(path, "/")
			inVAT = p == "BillingDocument/Seller/VATIdentifier"
			inTAX = p == "BillingDocument/Seller/TaxRegistrationIdentifier"
			n = p == "BillingDocument/DocumentNumber"
		case xml.CharData:
			if inVAT || inTAX || n {
				text.Write(t)
			}
		case xml.EndElement:
			switch {
			case inVAT && vat == "":
				vat = text.String()
			case inTAX && tax == "":
				tax = text.String()
			case n && num == "":
				num = text.String()
			}
			inVAT, inTAX, n = false, false, false
			if len(path) > 0 {
				path = path[:len(path)-1]
			}
		}
	}
	if !root {
		return Key{}, errors.New("measure: not a BillingDocument")
	}
	k := Key{Number: NormaliseNumber(num)}
	if id := NormaliseIdentifier(vat); id != "" {
		k.Scheme, k.Identifier = "VAT", id
	} else if id := NormaliseIdentifier(tax); id != "" {
		k.Scheme, k.Identifier = "TAX", id
	}
	if k.Identifier == "" || k.Number == "" {
		return Key{}, ErrNoKey
	}
	return k, nil
}

// FromReport returns the event of a check of rep for a tenant and mode,
// with the minute and worker left to the caller (see NewEvent). A report
// without a BillingDocument (the input could not be mapped) or without a
// key is not countable.
func FromReport(tenantID int64, mode string, rep *invocheck.Report) Event {
	ev := Event{TenantID: tenantID, Mode: mode, Verdict: rep.Verdict.String(), Format: rep.Format.String()}
	if len(rep.BillingDocument) == 0 || rep.Format == invocheck.Unknown {
		return ev
	}
	k, err := ExtractKey(rep.BillingDocument)
	if err != nil {
		return ev
	}
	ev.Countable, ev.KeyHash = true, k.Hash(tenantID)
	return ev
}

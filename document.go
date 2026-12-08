package invocheck

import (
	"bytes"
	"encoding/xml"
	"strings"
	"unicode"
)

// Document holds the main facts of the checked invoice, as read from its
// BillingDocument: who billed whom, which invoice and how much. They let a
// client tell its reports apart without reading the invoice. A fact the
// invoice does not give is empty. Values are as in the invoice (trimmed,
// control characters removed, at most 200 characters); amounts are the
// decimals as written.
type Document struct {
	// Number is the invoice number (BT-1).
	Number string `json:"number,omitempty"`
	// IssueDate is the issue date (BT-2), YYYY-MM-DD.
	IssueDate string `json:"issue_date,omitempty"`
	// TypeCode is the invoice type code (BT-3), for example 380.
	TypeCode string `json:"type_code,omitempty"`
	// Currency is the invoice currency (BT-5).
	Currency string `json:"currency,omitempty"`
	// Seller is the seller's name (BT-27), Buyer the buyer's (BT-44).
	Seller string `json:"seller,omitempty"`
	Buyer  string `json:"buyer,omitempty"`
	// SellerVATID is the seller's VAT identifier (BT-31).
	SellerVATID string `json:"seller_vat_id,omitempty"`
	// BuyerReference is the buyer reference (BT-10), for example the
	// Leitweg-ID of XRechnung.
	BuyerReference string `json:"buyer_reference,omitempty"`
	// Total is the invoice total with VAT (BT-112), AmountDue the amount
	// due for payment (BT-115).
	Total     string `json:"total,omitempty"`
	AmountDue string `json:"amount_due,omitempty"`
}

// documentFacts maps the paths of a BillingDocument to the facts.
var documentFacts = map[string]func(*Document) *string{
	"BillingDocument/DocumentNumber":              func(d *Document) *string { return &d.Number },
	"BillingDocument/IssueDate":                   func(d *Document) *string { return &d.IssueDate },
	"BillingDocument/DocumentTypeCode":            func(d *Document) *string { return &d.TypeCode },
	"BillingDocument/DocumentCurrencyCode":        func(d *Document) *string { return &d.Currency },
	"BillingDocument/BuyerReference":              func(d *Document) *string { return &d.BuyerReference },
	"BillingDocument/Seller/Name":                 func(d *Document) *string { return &d.Seller },
	"BillingDocument/Seller/VATIdentifier":        func(d *Document) *string { return &d.SellerVATID },
	"BillingDocument/Buyer/Name":                  func(d *Document) *string { return &d.Buyer },
	"BillingDocument/DocumentTotals/TotalWithVAT": func(d *Document) *string { return &d.Total },
	"BillingDocument/DocumentTotals/AmountDue":    func(d *Document) *string { return &d.AmountDue },
}

// maxFact is the most characters of a fact that are kept.
const maxFact = 200

// documentOf reads the facts of a BillingDocument; nil if it cannot be
// read or gives none. Elements are matched by local name at exactly these
// paths, so the payee's or a line's name is never taken; the first of a
// repeated element counts.
func documentOf(bd []byte) *Document {
	dec := xml.NewDecoder(bytes.NewReader(bd))
	var (
		d     Document
		path  []string
		text  strings.Builder
		found bool
	)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			text.Reset()
		case xml.CharData:
			if text.Len() <= 4*maxFact {
				text.Write(t)
			}
		case xml.EndElement:
			if f, ok := documentFacts[strings.Join(path, "/")]; ok {
				if p := f(&d); *p == "" {
					*p = cleanFact(text.String())
					found = found || *p != ""
				}
			}
			text.Reset()
			if len(path) > 0 {
				path = path[:len(path)-1]
			}
		}
	}
	if !found {
		return nil
	}
	return &d
}

// cleanFact trims s, turns runs of white space into one space, drops
// control characters and keeps at most maxFact characters.
func cleanFact(s string) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > maxFact {
		s = string(r[:maxFact])
	}
	return s
}

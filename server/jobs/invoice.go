package jobs

import (
	"bytes"
	"encoding/xml"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/store"
)

// billingDocument is the part of a BillingDocument the invoice facts are
// read from; elements match by local name.
type billingDocument struct {
	XMLName  xml.Name `xml:"BillingDocument"`
	Number   string   `xml:"DocumentNumber"`
	Date     string   `xml:"IssueDate"`
	Type     string   `xml:"DocumentTypeCode"`
	Currency string   `xml:"DocumentCurrencyCode"`
	Seller   struct {
		Name string `xml:"Name"`
	} `xml:"Seller"`
	Buyer struct {
		Name string `xml:"Name"`
	} `xml:"Buyer"`
	Totals struct {
		AmountDue string `xml:"AmountDue"`
	} `xml:"DocumentTotals"`
}

// invoiceFacts returns the facts of the invoice: Report.Document, else
// (a report of a worker older than it) read from the report's
// BillingDocument; none if the input could not be mapped.
func invoiceFacts(rep *invocheck.Report) store.Invoice {
	// The library's facts: a remote worker sends them in the report,
	// without the BillingDocument.
	if d := rep.Document; d != nil {
		return store.Invoice{Number: d.Number, Date: d.IssueDate, Type: d.TypeCode, Currency: d.Currency,
			Seller: d.Seller, Buyer: d.Buyer, Amount: d.AmountDue}
	}
	if len(rep.BillingDocument) == 0 || rep.Format == invocheck.Unknown {
		return store.Invoice{}
	}
	var bd billingDocument
	dec := xml.NewDecoder(bytes.NewReader(rep.BillingDocument))
	// The BillingDocument is written by the library; no entities are
	// expected, and none are expanded.
	dec.Strict = true
	if err := dec.Decode(&bd); err != nil {
		return store.Invoice{}
	}
	return store.Invoice{Number: bd.Number, Date: bd.Date, Type: bd.Type, Currency: bd.Currency,
		Seller: bd.Seller.Name, Buyer: bd.Buyer.Name, Amount: bd.Totals.AmountDue}
}

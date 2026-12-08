package jobs

import (
	"testing"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/store"
)

// The facts come from the BillingDocument by local name; an input that
// could not be mapped, or a document that does not parse, has none.
func TestInvoiceFacts(t *testing.T) {
	bd := `<BillingDocument xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe"><DocumentNumber>A-1</DocumentNumber>
<IssueDate>2026-12-01</IssueDate><DocumentTypeCode>381</DocumentTypeCode><DocumentCurrencyCode>CHF</DocumentCurrencyCode>
<Seller><Name>S AG</Name><PostalAddress><Line1>x</Line1></PostalAddress></Seller><Buyer><Name>B GmbH</Name></Buyer>
<Payee><Name>Not the seller</Name></Payee><DocumentTotals><TotalWithVAT>10</TotalWithVAT><AmountDue>7.50</AmountDue></DocumentTotals></BillingDocument>`
	got := invoiceFacts(&invocheck.Report{Format: invocheck.UBLInvoice, BillingDocument: []byte(bd)})
	want := store.Invoice{Number: "A-1", Date: "2026-12-01", Type: "381", Currency: "CHF", Seller: "S AG", Buyer: "B GmbH", Amount: "7.50"}
	if got != want {
		t.Errorf("facts %+v, want %+v", got, want)
	}
	for name, rep := range map[string]*invocheck.Report{
		"no document": {Format: invocheck.UBLInvoice},
		"unknown":     {Format: invocheck.Unknown, BillingDocument: []byte(bd)},
		"broken":      {Format: invocheck.UBLInvoice, BillingDocument: []byte("<BillingDocument><DocumentNumber>")},
		"other root":  {Format: invocheck.UBLInvoice, BillingDocument: []byte("<Invoice><DocumentNumber>1</DocumentNumber></Invoice>")},
	} {
		if got := invoiceFacts(rep); !got.IsZero() {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A remote worker's report has the library's facts and no
// BillingDocument: they are taken.
func TestInvoiceFactsOfTheReport(t *testing.T) {
	rep := &invocheck.Report{Format: invocheck.CII, Document: &invocheck.Document{Number: "R-7", IssueDate: "2026-12-02",
		TypeCode: "380", Currency: "EUR", Seller: "S", Buyer: "B", Total: "12.00", AmountDue: "10.00"}}
	want := store.Invoice{Number: "R-7", Date: "2026-12-02", Type: "380", Currency: "EUR", Seller: "S", Buyer: "B", Amount: "10.00"}
	if got := invoiceFacts(rep); got != want {
		t.Errorf("facts %+v, want %+v", got, want)
	}
}

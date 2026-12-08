package batches

import (
	"encoding/csv"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/store"
)

// The files of a batch carry their invoice's number, seller and amount
// until their job expired, and the CSV ends with them; an amount that is
// a number stays as it is, anything else is made safe.
func TestStateAndCSVInvoiceFacts(t *testing.T) {
	inv := store.Invoice{Number: "=1+1", Seller: "Seller GmbH", Amount: "-5.00", Currency: "EUR"}
	js := []*store.Job{
		{ID: "a", State: store.StateDone, InputName: "a.xml", Summary: store.Summary{Verdict: "valid", Invoice: inv}},
		{ID: "b", State: store.StateExpired, BatchPos: 1, Summary: store.Summary{Verdict: "valid", Invoice: inv}},
		{ID: "c", State: store.StateDone, BatchPos: 2, Summary: store.Summary{Verdict: "valid",
			Invoice: store.Invoice{Number: "7", Amount: "+3"}}},
	}
	_, fs := State(js)
	if f := fs[0]; f.InvoiceNumber != "=1+1" || f.Seller != "Seller GmbH" || f.AmountDue != "-5.00" || f.Currency != "EUR" {
		t.Errorf("done file: %+v", f)
	}
	if f := fs[1]; f.InvoiceNumber != "" || f.Seller != "" || f.AmountDue != "" {
		t.Errorf("expired file: %+v", f)
	}
	var b strings.Builder
	if err := WriteCSV(&b, &Summary{Files: fs, Skipped: []store.Skipped{{Name: "x.txt", Reason: "not XML"}}}); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(b.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.Join(rows[0][len(rows[0])-4:], ",")
	if head != "invoice_number,seller,amount_due,currency" {
		t.Errorf("header ends %q", head)
	}
	for i, r := range rows {
		if len(r) != len(rows[0]) {
			t.Errorf("row %d has %d fields, want %d", i, len(r), len(rows[0]))
		}
	}
	if got := strings.Join(rows[1][len(rows[1])-4:], "|"); got != "'=1+1|Seller GmbH|-5.00|EUR" {
		t.Errorf("first file: %q", got)
	}
	if got := rows[3][len(rows[3])-2]; got != "'+3" {
		t.Errorf("amount +3: %q", got)
	}
}

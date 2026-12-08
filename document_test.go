package invocheck

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestReportDocument(t *testing.T) {
	want := Document{
		Number: "WT-2026-0612", IssueDate: "2026-11-20", TypeCode: "393", Currency: "EUR",
		Seller: "Wachauer Trachtenwerkstatt GmbH", Buyer: "Modehaus Salzach KG", SellerVATID: "ATU58392171",
		Total: "10488.04", AmountDue: "10488.04",
	}
	for _, f := range []string{"valid-cii.xml", "valid-ubl.xml"} {
		data, err := os.ReadFile("tests/scenarios/austrian-costume-maker-factored-393/" + f)
		if err != nil {
			t.Fatal(err)
		}
		r := check(t, shared(t), data)
		if r.Document == nil || *r.Document != want {
			t.Errorf("%s: document %+v, want %+v", f, r.Document, want)
		}
		b, _ := json.Marshal(r)
		if !strings.Contains(string(b), `"document":{"number":"WT-2026-0612","issue_date":"2026-11-20"`) {
			t.Errorf("%s: JSON without the document: %.300s", f, b)
		}
	}
	// No invoice, no document.
	r := check(t, shared(t), []byte("<x/>"))
	if r.Document != nil {
		t.Errorf("not an invoice: document %+v", r.Document)
	}
}

func TestDocumentOf(t *testing.T) {
	bd := `<BillingDocument xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe">
  <DocumentNumber>  R 1
	2 </DocumentNumber>
  <BuyerReference>04011000-12345-34</BuyerReference>
  <Seller><Name>A&#9;B</Name></Seller>
  <Payee><Name>Payee</Name></Payee>
  <Buyer><Name>` + strings.Repeat("é", 300) + `</Name></Buyer>
  <Line><ItemInformation><Name>Item</Name></ItemInformation></Line>
</BillingDocument>`
	d := documentOf([]byte(bd))
	if d == nil {
		t.Fatal("no document")
	}
	if d.Number != "R 1 2" || d.BuyerReference != "04011000-12345-34" || d.Seller != "A B" {
		t.Errorf("document %+v", d)
	}
	if n := len([]rune(d.Buyer)); n != maxFact {
		t.Errorf("buyer of %d characters, want %d", n, maxFact)
	}
	if documentOf([]byte(`<BillingDocument/>`)) != nil || documentOf([]byte(`not xml`)) != nil {
		t.Error("a document of nothing")
	}
}

package measure

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck"
)

func readCase(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "tests", path))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestExtractKeyCases(t *testing.T) {
	for _, tc := range []struct {
		file string
		want Key
		err  error
	}{
		// BT-31 and BT-32: BT-31 wins.
		{"cases/BASE/valid-header-invoice.xml", Key{"VAT", "DE123456788", "RE-2026-0001"}, nil},
		// BT-32 only.
		{"cases/BR-IC-2/invalid-seller-tax-number-only.xml", Key{"TAX", "1", "RE-2026-0001"}, nil},
		{"scenarios/small-business/billing.xml", Key{"TAX", "201/123/45678", "2026-041"}, nil},
		// Neither BT-31 nor BT-32.
		{"cases/BR-CO-26/invalid-seller-without-identifier.xml", Key{}, ErrNoKey},
		// The buyer and the tax representative have VAT identifiers, the
		// seller has none: they must not be taken.
		{"scenarios/tax-representative/billing.xml", Key{}, ErrNoKey},
		// BT-1 missing.
		{"cases/BR-2/invalid-number-missing.xml", Key{}, ErrNoKey},
	} {
		t.Run(tc.file, func(t *testing.T) {
			k, err := ExtractKey(readCase(t, tc.file))
			if !errors.Is(err, tc.err) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
			if k != tc.want {
				t.Errorf("key = %+v, want %+v", k, tc.want)
			}
		})
	}
}

func TestExtractKeyNotBillingDocument(t *testing.T) {
	for _, in := range []string{
		``, `not xml`, `<Invoice><DocumentNumber>1</DocumentNumber></Invoice>`,
		`<!DOCTYPE x [<!ENTITY a "b">]><BillingDocument><DocumentNumber>&a;</DocumentNumber></BillingDocument>`,
	} {
		if _, err := ExtractKey([]byte(in)); err == nil || errors.Is(err, ErrNoKey) {
			t.Errorf("%q: err = %v, want a parse error", in, err)
		}
	}
}

func TestNormalise(t *testing.T) {
	for in, want := range map[string]string{
		" de 314 159 262 ": "DE314159262",
		"DE-314.159.262":   "DE314159262",
		"201/123/45678":    "201/123/45678",
		" atu12345678":     "ATU12345678",
	} {
		if got := NormaliseIdentifier(in); got != want {
			t.Errorf("NormaliseIdentifier(%q) = %q, want %q", in, got, want)
		}
	}
	if got := NormaliseNumber(" re-2026/1 "); got != "RE-2026/1" {
		t.Errorf("NormaliseNumber = %q", got)
	}
}

func TestHashKeyedByTenant(t *testing.T) {
	k := Key{"VAT", "DE123456788", "1"}
	if k.Hash(1) == k.Hash(2) {
		t.Error("two tenants have the same hash")
	}
	if k.Hash(1) == (Key{"TAX", "DE123456788", "1"}).Hash(1) {
		t.Error("VAT and TAX have the same hash")
	}
	if !hexHash.MatchString(k.Hash(1)) {
		t.Error("hash is not 64 lower case hex digits")
	}
	// The NUL separators keep the parts apart.
	if (Key{"VAT", "DE1", "23"}).Hash(1) == (Key{"VAT", "DE12", "3"}).Hash(1) {
		t.Error("parts run into each other")
	}
}

func TestFromReportUnmapped(t *testing.T) {
	ev := FromReport(7, ModeSync, &invocheck.Report{Format: invocheck.Unknown, Verdict: invocheck.VerdictInvalid})
	if ev.Countable || ev.KeyHash != "" || ev.Format != "unknown" || ev.Verdict != "invalid" || ev.TenantID != 7 || ev.Mode != ModeSync {
		t.Errorf("event = %+v", ev)
	}
	// A format but no BillingDocument: not countable either.
	ev = FromReport(7, ModePoll, &invocheck.Report{Format: invocheck.CII})
	if ev.Countable {
		t.Errorf("event = %+v", ev)
	}
}

// TestKeysOfScenarios checks the documents of tests/scenarios/keys.txt
// with the library and compares the key of the report with the list; the
// UBL and the CII of a scenario must share a key. It then records every
// check in a store: the documents counted are the distinct keys once
// normalised (resend-duplicate is foreign-currency-vat written
// differently, resend-tax-number is xrechnung-collective-credit-note with
// the tax number written differently, resend-lab-supplies is
// xrechnung-university-lab-supplies as a plain EN 16931 invoice with the VAT
// identifier written with a hyphen and dots, wholesale-references has the number
// of domestic-mixed-rates from another seller), the documents without key
// are counted apart.
func TestKeysOfScenarios(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles a checker")
	}
	c, err := invocheck.New(invocheck.Options{SkipHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	f, err := os.Open("../../tests/scenarios/keys.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	byScenario := map[string]string{}
	sc := bufio.NewScanner(f)
	n := 0
	store := openStore(t)
	var events []Event
	distinct := map[Key]bool{}
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		doc := fields[0]
		rep, err := c.Check(context.Background(), readCase(t, "scenarios/"+doc))
		if err != nil {
			t.Fatal(doc, err)
		}
		ev := FromReport(1, ModeSync, rep)
		ev.At = Minute(day1)
		events = append(events, ev)
		if fields[1] == "-" {
			if ev.Countable {
				t.Errorf("%s: countable, want not", doc)
			}
			continue
		}
		want := Key{fields[1], NormaliseIdentifier(fields[2]), NormaliseNumber(fields[3])}
		distinct[want] = true
		if !ev.Countable || ev.KeyHash != want.Hash(1) {
			t.Errorf("%s: event %+v, want key %+v", doc, ev, want)
		}
		scen := filepath.Dir(doc)
		if h, ok := byScenario[scen]; ok && h != ev.KeyHash {
			t.Errorf("%s: UBL and CII have different keys", scen)
		}
		byScenario[scen] = ev.KeyHash
		n++
	}
	if n < 10 {
		t.Errorf("only %d countable documents in keys.txt", n)
	}
	if byScenario["resend-duplicate"] == "" || byScenario["resend-duplicate"] != byScenario["foreign-currency-vat"] {
		t.Errorf("resend-duplicate and foreign-currency-vat have different keys")
	}
	if byScenario["resend-tax-number"] == "" || byScenario["resend-tax-number"] != byScenario["xrechnung-collective-credit-note"] {
		t.Errorf("resend-tax-number and xrechnung-collective-credit-note have different keys")
	}
	if byScenario["resend-lab-supplies"] == "" || byScenario["resend-lab-supplies"] != byScenario["xrechnung-university-lab-supplies"] {
		t.Errorf("resend-lab-supplies and xrechnung-university-lab-supplies have different keys")
	}
	// Sent again with the identifiers written differently: the same
	// document (the domestic tax number added beside the VAT identifier; a
	// number in Greek letters, lower case, and a VAT identifier with
	// spaces; a number in lower case between spaces and a VAT identifier
	// with a space and hyphens; a Norwegian VAT identifier with spaces and
	// dots and a number in lower case; a self-billed invoice's number in
	// lower case and its tax number with spaces around the slashes; a
	// Belgian VAT identifier with a space and dots).
	for resend, first := range map[string]string{
		"resend-car-repair":                  "car-repair-fleet-deposit",
		"resend-hungarian-printer":           "hungary-eur-vat-in-huf",
		"resend-greek-wholesaler":            "greek-wholesaler-el-prefix",
		"resend-lithuanian-medical":          "lithuanian-medical-wholesale-base-quantity",
		"resend-norwegian-seafood":           "norwegian-seafood-nok-three-rates",
		"resend-forestry-self-billed-spaced": "xrechnung-2026-forestry-self-billed-389",
		"resend-belgian-caterer-dotted":      "belgian-caterer-event-12-21-6-direct-debit",
	} {
		if byScenario[resend] == "" || byScenario[resend] != byScenario[first] {
			t.Errorf("%s and %s have different keys", resend, first)
		}
	}
	// The same document number (BT-1) from another seller is another
	// document.
	if byScenario["wholesale-references"] == "" || byScenario["wholesale-references"] == byScenario["domestic-mixed-rates"] {
		t.Errorf("wholesale-references and domestic-mixed-rates share a key")
	}
	// The number with its inner spaces taken out is another number, so
	// another document: the server keeps the inner characters of BT-1.
	if byScenario["lithuanian-medical-number-compacted"] == "" || byScenario["lithuanian-medical-number-compacted"] == byScenario["lithuanian-medical-wholesale-base-quantity"] {
		t.Errorf("lithuanian-medical-number-compacted and lithuanian-medical-wholesale-base-quantity share a key")
	}
	// Nor is a hyphen of the number taken out, unlike in an identifier:
	// UE2026-031 is another invoice than UE-2026-031 of the same seller,
	// who has only a tax number (BT-32) while the buyer has a VAT
	// identifier.
	if byScenario["translator-number-without-hyphen"] == "" || byScenario["translator-number-without-hyphen"] == byScenario["translator-tax-number-copyright-licence"] {
		t.Errorf("translator-number-without-hyphen and translator-tax-number-copyright-licence share a key")
	}
	// A credit note under the number of the invoice it cancels has the
	// invoice's key: the key does not hold the type code (BT-3), so the
	// two count as one document.
	if byScenario["pharmacy-wholesale-cancellation-same-number"] == "" || byScenario["pharmacy-wholesale-cancellation-same-number"] != byScenario["pharmacy-wholesale-payment-date-vat"] {
		t.Errorf("pharmacy-wholesale-cancellation-same-number and pharmacy-wholesale-payment-date-vat have different keys")
	}
	// A tax number written in the 13-digit federal format of ELSTER
	// (2243011204718) instead of the format of its state (43/112/04718) is
	// the same tax number, but the key does not convert between the
	// formats: the invoice sent again counts as a second document.
	if byScenario["resend-caterer-tax-number-federal-format"] == "" || byScenario["resend-caterer-tax-number-federal-format"] == byScenario["caterer-food-7-drinks-19-tax-number-card"] {
		t.Errorf("resend-caterer-tax-number-federal-format and caterer-food-7-drinks-19-tax-number-card share a key")
	}
	// A VAT identifier added beside the tax number moves the key from
	// BT-32 to BT-31: the same credit note counts as another document.
	if byScenario["resend-pottery-vat-id"] == "" || byScenario["resend-pottery-vat-id"] == byScenario["small-business-pottery-credit-note"] {
		t.Errorf("resend-pottery-vat-id and small-business-pottery-credit-note share a key")
	}
	// The VAT identifier left out beside the tax number moves the key
	// from BT-31 to BT-32: the same hire invoice counts as another
	// document.
	if byScenario["resend-scaffolding-tax-number-only"] == "" || byScenario["resend-scaffolding-tax-number-only"] == byScenario["scaffolding-hire-387-direct-debit"] {
		t.Errorf("resend-scaffolding-tax-number-only and scaffolding-hire-387-direct-debit share a key")
	}
	// The VAT identifier of a tax representative (BT-63) is not the
	// seller's: the Swiss workshop's invoice is not counted. Sent again
	// with the workshop's own VAT identifier (BT-31) it is.
	if _, ok := byScenario["swiss-watchmaker-tax-representative-card"]; ok {
		t.Errorf("swiss-watchmaker-tax-representative-card is countable")
	}
	if byScenario["resend-swiss-watchmaker-own-vat-id"] == "" {
		t.Errorf("resend-swiss-watchmaker-own-vat-id is not countable")
	}
	// A credit note of the same seller has a number of its own: another
	// document.
	if byScenario["solar-credit-note"] == "" || byScenario["solar-credit-note"] == byScenario["solar-installer-many-lines"] {
		t.Errorf("solar-credit-note and solar-installer-many-lines share a key")
	}
	if err := store.Ingest(context.Background(), Batch{ID: "scenarios-0001", Source: "test", Events: events}); err != nil {
		t.Fatal(err)
	}
	want := Row{Checks: int64(len(events)), Countable: int64(n), Uncountable: int64(len(events) - n), Documents: int64(len(distinct))}
	if got := total(t, store, Query{}); got != want {
		t.Errorf("total = %+v, want %+v", got, want)
	}
	if len(distinct) >= n/2 {
		t.Errorf("%d distinct keys of %d countable documents: no duplicates", len(distinct), n)
	}
}

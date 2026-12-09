package api

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// A CSV file of seller contacts: header names in any order and either
// language, commas, semicolons or tabs, a byte order mark, empty rows,
// yes and no; bad lines named with their numbers and no rows; a file
// without a seller column or too large refused; an export reads back.
func TestParseSellerContactsCSV(t *testing.T) {
	rows, lines, err := ParseSellerContactsCSV(strings.NewReader("\xef\xbb\xbfE-Mail;Verkäufer;Kundennummer;Automatisch\r\n" +
		"AR@Zeta.test; Zeta  Supplies ;4711;nein\r\n;;;\r\n;Alpha AG;;\r\n\"x@b.test\";\"Beta; Co\";1;ja\r\n"))
	if err != nil || lines != nil || len(rows) != 3 {
		t.Fatalf("%v %v %v", rows, lines, err)
	}
	// Without the column assignee each contact keeps its own.
	want := []store.SellerContactRow{{Name: "Zeta Supplies", Email: "ar@zeta.test", NoAutoMail: true, KeepAssignee: true},
		{Name: "Alpha AG", KeepAssignee: true}, {Name: "Beta; Co", Email: "x@b.test", KeepAssignee: true}}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d: %+v, want %+v", i, rows[i], want[i])
		}
	}
	if rows, _, err := ParseSellerContactsCSV(strings.NewReader("seller\tauto_mail\nTab GmbH\tno\n")); err != nil || len(rows) != 1 || rows[0].Name != "Tab GmbH" || !rows[0].NoAutoMail {
		t.Fatalf("tabs %v %v", rows, err)
	}

	// With it, an empty one is nobody.
	if rows, _, err := ParseSellerContactsCSV(strings.NewReader("Verkäufer;Zuständig\nA;Ann@Acme.test\nB;\n")); err != nil || len(rows) != 2 ||
		rows[0] != (store.SellerContactRow{Name: "A", Assignee: "ann@acme.test"}) || rows[1] != (store.SellerContactRow{Name: "B"}) {
		t.Fatalf("assignee %+v %v", rows, err)
	}

	rows, lines, err = ParseSellerContactsCSV(strings.NewReader("seller,email,auto_mail,assignee\nGood,g@g.test,yes,\n,a@b.test,,\nBad Mail,nope,,\nMaybe,,perhaps,\n" + strings.Repeat("x", 201) + ",,,\nWho,,,not-a-user\n"))
	if err != nil || rows != nil || len(lines) != 5 {
		t.Fatalf("bad lines %v %v %v", rows, lines, err)
	}
	if !strings.HasPrefix(lines[4].Message, "assignee") {
		t.Errorf("assignee message %v", lines[4])
	}
	for i, l := range []int{3, 4, 5, 6, 7} {
		if lines[i].Line != l {
			t.Errorf("error %d at line %d, want %d (%s)", i, lines[i].Line, l, lines[i].Message)
		}
	}
	if !strings.HasPrefix(lines[1].Message, "email") || !strings.HasPrefix(lines[2].Message, "auto_mail") {
		t.Errorf("messages %v", lines)
	}
	var many strings.Builder
	many.WriteString("seller,email\n")
	for i := 0; i < 50; i++ {
		many.WriteString("x,bad\n")
	}
	if _, lines, _ := ParseSellerContactsCSV(strings.NewReader(many.String())); len(lines) != maxCSVErrors {
		t.Errorf("%d errors", len(lines))
	}
	many.Reset()
	many.WriteString("seller\n")
	for i := 0; i <= store.MaxSellerContacts; i++ {
		many.WriteString("s\n")
	}
	if _, lines, _ := ParseSellerContactsCSV(strings.NewReader(many.String())); len(lines) != 1 {
		t.Errorf("too many rows: %v", lines)
	}
	if _, lines, _ := ParseSellerContactsCSV(strings.NewReader("seller,email\n\"open,x\nnext,y\n")); len(lines) != 1 || !strings.Contains(lines[0].Message, "CSV") {
		t.Errorf("broken quote: %v", lines)
	}

	for _, in := range []string{"", "email,auto_mail\na@b.test,yes\n", strings.Repeat("x", MaxContactsCSV+1)} {
		if _, _, err := ParseSellerContactsCSV(strings.NewReader(in)); !errors.Is(err, ErrContactsCSV) {
			t.Errorf("%.30q: %v", in, err)
		}
	}

	// An export reads back, formulas guarded and unguarded.
	at := time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC)
	cs := []*store.SellerContact{{Name: "=Evil Corp", Email: "", NoAutoMail: true, Assignee: "bob@acme.test", UpdatedBy: "ann@acme.test", UpdatedAt: at},
		{Name: "Plain, Inc.", Email: "p@plain.test", UpdatedBy: "api key ab", UpdatedAt: at}}
	var b bytes.Buffer
	if err := WriteSellerContactsCSV(&b, cs); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "'=Evil Corp,,no,bob@acme.test,ann@acme.test,2026-12-09T05:00:00Z") {
		t.Errorf("export %s", b.String())
	}
	rows, lines, err = ParseSellerContactsCSV(&b)
	if err != nil || lines != nil || len(rows) != 2 || rows[0] != (store.SellerContactRow{Name: "=Evil Corp", NoAutoMail: true, Assignee: "bob@acme.test"}) ||
		rows[1] != (store.SellerContactRow{Name: "Plain, Inc.", Email: "p@plain.test"}) {
		t.Fatalf("read back %+v %v %v", rows, lines, err)
	}
}

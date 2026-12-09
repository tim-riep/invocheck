package api

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// Seller contacts as a CSV file: the panel and the API export them and
// import a file of them, for example the suppliers' addresses from an
// ERP's vendor master, all at once.

// MaxContactsCSV is the most bytes of a CSV file of seller contacts.
const MaxContactsCSV = 1 << 20

// maxCSVErrors bounds the errors an import names.
const maxCSVErrors = 20

// CSVError is a line of a CSV file that cannot be imported.
type CSVError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

func (e CSVError) Error() string { return "line " + strconv.Itoa(e.Line) + ": " + e.Message }

// ErrContactsCSV is a CSV file that cannot be read as seller contacts at
// all (too large, no seller column, not CSV).
var ErrContactsCSV = errors.New("not a CSV file of seller contacts")

// csvColumns are the header names of each column, lower case.
var csvColumns = map[string]string{
	"seller": "seller", "name": "seller", "verkäufer": "seller", "verkaeufer": "seller",
	"email": "email", "e-mail": "email", "address": "email", "adresse": "email",
	"auto_mail": "auto_mail", "automatic": "auto_mail", "automatisch": "auto_mail",
	"assignee": "assignee", "responsible": "assignee", "zuständig": "assignee", "zustaendig": "assignee",
}

// ParseSellerContactsCSV reads a CSV file of seller contacts: a header
// row naming the columns seller (also name, Verkäufer), email (also
// e-mail, address, Adresse), auto_mail (also automatic, automatisch) and
// assignee (also responsible, zuständig: the address of the user
// responsible for the seller, empty nobody; without the column each
// contact keeps its own), in any order, others ignored; the separator a comma, semicolon or tab,
// as the header has most; UTF-8, a byte order mark ignored. auto_mail is
// yes/no, true/false, 1/0, ja/nein, empty yes. Empty rows are skipped.
// A file with a line that cannot be imported gives its errors (at most
// maxCSVErrors) and no rows; one that is not such a file at all gives an
// error wrapping ErrContactsCSV.
func ParseSellerContactsCSV(r io.Reader) ([]store.SellerContactRow, []CSVError, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxContactsCSV+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > MaxContactsCSV {
		return nil, nil, fmt.Errorf("%w: larger than %d bytes", ErrContactsCSV, MaxContactsCSV)
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = csvSeparator(data)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	head, err := cr.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: no header row", ErrContactsCSV)
	}
	col := map[string]int{}
	for i, h := range head {
		if c, ok := csvColumns[strings.ToLower(strings.TrimSpace(h))]; ok {
			if _, dup := col[c]; !dup {
				col[c] = i
			}
		}
	}
	if _, ok := col["seller"]; !ok {
		return nil, nil, fmt.Errorf("%w: the header row has no column seller", ErrContactsCSV)
	}
	_, hasAssignee := col["assignee"]
	cell := func(rec []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(unCSVSafe(rec[i]))
	}
	var rows []store.SellerContactRow
	var errs []CSVError
	bad := func(line int, msg string) {
		if len(errs) < maxCSVErrors {
			errs = append(errs, CSVError{Line: line, Message: msg})
		}
	}
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				bad(pe.Line, "not valid CSV: "+pe.Err.Error())
				// A broken quote can swallow the rest of the file.
				break
			}
			return nil, nil, err
		}
		line, _ := cr.FieldPos(0)
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		name := strings.Join(strings.Fields(cell(rec, "seller")), " ")
		row := store.SellerContactRow{Name: name, Email: store.NormalizeEmail(cell(rec, "email")),
			Assignee: store.NormalizeEmail(cell(rec, "assignee")), KeepAssignee: !hasAssignee}
		auto, ok := parseYes(cell(rec, "auto_mail"))
		switch {
		case store.SellerKey(name) == "" || len(name) > store.MaxSellerName || !store.Storable(name):
			bad(line, "seller: the seller's name, at most "+strconv.Itoa(store.MaxSellerName)+" bytes")
			continue
		case row.Email != "" && !ValidMailAddress(row.Email):
			bad(line, "email: one e-mail address, or empty for the address in the invoice")
			continue
		case !ok:
			bad(line, "auto_mail: yes or no")
			continue
		case row.Assignee != "" && !ValidMailAddress(row.Assignee):
			bad(line, "assignee: the e-mail address of a user, or empty for nobody")
			continue
		}
		row.NoAutoMail = !auto
		rows = append(rows, row)
	}
	if len(errs) == 0 && len(rows) > store.MaxSellerContacts {
		bad(1, "more than "+strconv.Itoa(store.MaxSellerContacts)+" seller contacts")
	}
	if len(errs) > 0 {
		return nil, errs, nil
	}
	return rows, nil, nil
}

// csvSeparator is the separator of the header row: a comma, semicolon or
// tab, whichever it has most (a comma on a tie).
func csvSeparator(data []byte) rune {
	head := data
	if i := bytes.IndexByte(head, '\n'); i >= 0 {
		head = head[:i]
	}
	sep, most := ',', bytes.Count(head, []byte{','})
	for _, c := range []rune{';', '\t'} {
		if n := bytes.Count(head, []byte(string(c))); n > most {
			sep, most = c, n
		}
	}
	return sep
}

// parseYes reads a yes or no; empty is yes.
func parseYes(s string) (bool, bool) {
	switch strings.ToLower(s) {
	case "", "yes", "y", "true", "1", "ja", "j", "on", "x":
		return true, true
	case "no", "n", "false", "0", "nein", "off":
		return false, true
	}
	return false, false
}

// csvSafe keeps a spreadsheet from reading a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// unCSVSafe undoes csvSafe, so an exported file imports as it was.
func unCSVSafe(s string) string {
	if len(s) > 1 && s[0] == '\'' && strings.ContainsRune("=+-@\t\r", rune(s[1])) {
		return s[1:]
	}
	return s
}

// WriteSellerContactsCSV writes the contacts as a CSV file that
// ParseSellerContactsCSV reads back: seller, email, auto_mail (yes or
// no), assignee, updated_by, updated_at.
func WriteSellerContactsCSV(w io.Writer, cs []*store.SellerContact) error {
	cw := csv.NewWriter(w)
	cw.Write([]string{"seller", "email", "auto_mail", "assignee", "updated_by", "updated_at"})
	for _, c := range cs {
		auto := "yes"
		if c.NoAutoMail {
			auto = "no"
		}
		cw.Write([]string{csvSafe(c.Name), csvSafe(c.Email), auto, csvSafe(c.Assignee), csvSafe(c.UpdatedBy), c.UpdatedAt.Format(time.RFC3339)})
	}
	cw.Flush()
	return cw.Error()
}

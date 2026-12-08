package batches

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"html/template"
	"io"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/store"
)

// Counts are the numbers of a batch's files.
type Counts struct {
	Files   int `json:"files"`
	Queued  int `json:"queued"`
	Running int `json:"running"`
	Done    int `json:"done"`
	Failed  int `json:"failed"`
	Expired int `json:"expired"`
	// Valid and Invalid count the files done by their validity.
	Valid   int `json:"valid"`
	Invalid int `json:"invalid"`
	// Verdicts counts the files done by verdict.
	Verdicts map[string]int `json:"verdicts"`
	// Countable is the number of distinct documents (seller identifier
	// and invoice number), Duplicates the files whose document came
	// earlier in the batch, NotCountable the files done without a key.
	Countable    int `json:"countable"`
	Duplicates   int `json:"duplicates"`
	NotCountable int `json:"not_countable"`
}

// FileResult is a file of a batch.
type FileResult struct {
	Position int    `json:"position"`
	Name     string `json:"name"`
	JobID    string `json:"job_id"`
	// URL is the job's URL in the API (set by the API).
	URL       string `json:"url,omitempty"`
	Status    string `json:"status"`
	Verdict   string `json:"verdict,omitempty"`
	Valid     *bool  `json:"valid,omitempty"`
	Format    string `json:"format,omitempty"`
	Countable *bool  `json:"countable,omitempty"`
	Duplicate bool   `json:"duplicate,omitempty"`
	// DuplicateOf is the job id of the first file of the same document.
	DuplicateOf string `json:"duplicate_of,omitempty"`
	Error       string `json:"error,omitempty"`
	// InvoiceNumber (BT-1), Seller (BT-27), AmountDue (BT-115) and
	// Currency (BT-5) are what the checked invoice says, until its job
	// expired.
	InvoiceNumber string `json:"invoice_number,omitempty"`
	Seller        string `json:"seller,omitempty"`
	AmountDue     string `json:"amount_due,omitempty"`
	Currency      string `json:"currency,omitempty"`
	// Errors and Warnings are the findings of the report by severity
	// (in the summary with findings only).
	Errors   *int `json:"errors,omitempty"`
	Warnings *int `json:"warnings,omitempty"`
}

// RuleCount is how often a rule was broken in a batch.
type RuleCount struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	// Findings is the number of findings, Files the number of files
	// with one.
	Findings int `json:"findings"`
	Files    int `json:"files"`
}

// State returns the counts and the files of a batch from its jobs.
func State(js []*store.Job) (Counts, []FileResult) {
	c := Counts{Files: len(js), Verdicts: map[string]int{}}
	first := map[string]string{}
	fs := make([]FileResult, 0, len(js))
	for _, j := range js {
		f := FileResult{Position: j.BatchPos + 1, Name: j.InputName, JobID: j.ID, Status: j.State, Error: j.Error}
		switch j.State {
		case store.StateQueued:
			c.Queued++
		case store.StateRunning:
			c.Running++
		case store.StateFailed:
			c.Failed++
		case store.StateExpired:
			c.Expired++
		}
		if j.Summary.Verdict != "" {
			f.Verdict, f.Valid, f.Format = j.Summary.Verdict, j.Summary.Valid, j.Summary.Format
		}
		if v := j.Summary.Invoice; j.State != store.StateExpired {
			f.InvoiceNumber, f.Seller, f.AmountDue, f.Currency = v.Number, v.Seller, v.Amount, v.Currency
		}
		if j.State == store.StateDone || (j.State == store.StateExpired && j.Summary.Verdict != "") {
			if j.State == store.StateDone {
				c.Done++
			}
			c.Verdicts[j.Summary.Verdict]++
			if j.Summary.Valid != nil && *j.Summary.Valid {
				c.Valid++
			} else {
				c.Invalid++
			}
			countable := j.Summary.Key != ""
			f.Countable = &countable
			switch {
			case !countable:
				c.NotCountable++
			case first[j.Summary.Key] != "":
				c.Duplicates++
				f.Duplicate, f.DuplicateOf = true, first[j.Summary.Key]
			default:
				first[j.Summary.Key] = j.ID
				c.Countable++
			}
		}
		fs = append(fs, f)
	}
	return c, fs
}

// Summary is the full summary of a batch, with the findings by rule read
// from the reports.
type Summary struct {
	ID        string          `json:"id"`
	Status    string          `json:"status"`
	InputName string          `json:"input_name,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	Counts    Counts          `json:"counts"`
	Rules     []RuleCount     `json:"findings_by_rule"`
	Files     []FileResult    `json:"files"`
	Skipped   []store.Skipped `json:"skipped"`
}

// Summarise builds the summary of a batch, reading the report of every
// file that is done.
func Summarise(ctx context.Context, jm *jobs.Manager, b *store.Batch, js []*store.Job) (*Summary, error) {
	c, fs := State(js)
	s := &Summary{ID: b.ID, Status: jobs.BatchState(js), InputName: b.InputName, CreatedAt: b.CreatedAt, Counts: c,
		Files: fs, Skipped: b.Skipped, Rules: []RuleCount{}}
	if s.Skipped == nil {
		s.Skipped = []store.Skipped{}
	}
	rules := map[string]*RuleCount{}
	for i, j := range js {
		if j.State != store.StateDone {
			continue
		}
		fds, err := findings(ctx, jm, j)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue // gone meanwhile: counted without its findings
		}
		var errs, warns int
		seen := map[string]bool{}
		for _, f := range fds {
			switch f.Severity {
			case invocheck.Fatal:
				errs++
			case invocheck.Warning:
				warns++
			}
			rule := f.Rule
			if rule == "" {
				rule = f.Code
			}
			if rule == "" {
				rule = "(" + f.Source.String() + ")"
			}
			key := rule + "\x00" + f.Severity.String()
			r := rules[key]
			if r == nil {
				r = &RuleCount{Rule: rule, Severity: f.Severity.String(), Message: f.Message}
				rules[key] = r
			}
			r.Findings++
			if !seen[key] {
				seen[key] = true
				r.Files++
			}
		}
		s.Files[i].Errors, s.Files[i].Warnings = &errs, &warns
	}
	for _, r := range rules {
		s.Rules = append(s.Rules, *r)
	}
	sort.Slice(s.Rules, func(a, b int) bool {
		x, y := s.Rules[a], s.Rules[b]
		if x.Files != y.Files {
			return x.Files > y.Files
		}
		if x.Findings != y.Findings {
			return x.Findings > y.Findings
		}
		return x.Rule+x.Severity < y.Rule+y.Severity
	})
	return s, nil
}

func findings(ctx context.Context, jm *jobs.Manager, j *store.Job) ([]invocheck.Finding, error) {
	f, _, err := jm.Open(ctx, j, jobs.ReportFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r struct {
		Findings []invocheck.Finding `json:"findings"`
	}
	if err := json.NewDecoder(f).Decode(&r); err != nil {
		return nil, err
	}
	return r.Findings, nil
}

// WriteCSV writes a line per file of the summary.
func WriteCSV(w io.Writer, s *Summary) error {
	cw := csv.NewWriter(w)
	cw.Write([]string{"position", "name", "job_id", "status", "verdict", "valid", "format", "errors", "warnings",
		"countable", "duplicate_of", "error", "invoice_number", "seller", "amount_due", "currency"})
	for _, f := range s.Files {
		cw.Write([]string{strconv.Itoa(f.Position), csvSafe(f.Name), f.JobID, f.Status, f.Verdict, boolText(f.Valid), f.Format,
			intText(f.Errors), intText(f.Warnings), boolText(f.Countable), f.DuplicateOf, csvSafe(f.Error),
			csvSafe(f.InvoiceNumber), csvSafe(f.Seller), amountCSV(f.AmountDue), csvSafe(f.Currency)})
	}
	for _, k := range s.Skipped {
		cw.Write([]string{"", csvSafe(k.Name), "", "skipped", "", "", "", "", "", "", "", csvSafe(k.Reason), "", "", "", ""})
	}
	cw.Flush()
	return cw.Error()
}

// csvSafe keeps a spreadsheet from taking a client's file name for a
// formula.
func csvSafe(s string) string {
	if s != "" && (s[0] == '=' || s[0] == '+' || s[0] == '-' || s[0] == '@' || s[0] == '\t' || s[0] == '\r') {
		return "'" + s
	}
	return s
}

var plainAmount = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// amountCSV keeps an amount that is a number as it is (a negative one
// too) and makes anything else safe as csvSafe does.
func amountCSV(s string) string {
	if plainAmount.MatchString(s) {
		return s
	}
	return csvSafe(s)
}

func boolText(b *bool) string {
	if b == nil {
		return ""
	}
	return strconv.FormatBool(*b)
}

func intText(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

// WriteHTML writes the summary as a self-contained HTML page (inline
// styles, no scripts); link returns the URL of a job's HTML report, ""
// for none.
func WriteHTML(w io.Writer, s *Summary, link func(jobID string) string) error {
	type row struct {
		FileResult
		Link string
	}
	rows := make([]row, len(s.Files))
	for i, f := range s.Files {
		rows[i] = row{FileResult: f}
		if f.Status == store.StateDone {
			rows[i].Link = link(f.JobID)
		}
	}
	return reportTmpl.Execute(w, map[string]any{"S": s, "Rows": rows})
}

var reportTmpl = template.Must(template.New("batch").Funcs(template.FuncMap{
	"yes": func(b *bool) bool { return b != nil && *b },
	"num": func(n *int) string { return intText(n) },
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Batch {{.S.ID}}</title>
<style>
body{font:14px/1.45 system-ui,sans-serif;margin:24px;color:#1b1f24;background:#fff}
h1{font-size:20px;margin:0 0 4px}h2{font-size:16px;margin:24px 0 8px}
.muted{color:#57606a}table{border-collapse:collapse;width:100%;margin-top:8px}
th,td{border-bottom:1px solid #d0d7de;padding:4px 8px;text-align:left;vertical-align:top}
th{background:#f6f8fa}.n{text-align:right;font-variant-numeric:tabular-nums}
.tiles{display:flex;flex-wrap:wrap;gap:8px}.tile{border:1px solid #d0d7de;border-radius:6px;padding:8px 12px;min-width:110px}
.tile b{display:block;font-size:20px}.ok{color:#1a7f37}.bad{color:#cf222e}
</style></head><body>
<h1>Batch {{.S.ID}}</h1>
<p class="muted">{{if .S.InputName}}{{.S.InputName}} · {{end}}{{.S.CreatedAt.Format "2006-01-02 15:04 UTC"}} · status {{.S.Status}}</p>
<div class="tiles">
<div class="tile"><b>{{.S.Counts.Files}}</b>files</div>
<div class="tile ok"><b>{{.S.Counts.Valid}}</b>valid</div>
<div class="tile bad"><b>{{.S.Counts.Invalid}}</b>invalid</div>
<div class="tile"><b>{{.S.Counts.Failed}}</b>failed</div>
<div class="tile"><b>{{.S.Counts.Countable}}</b>documents (countable)</div>
<div class="tile"><b>{{.S.Counts.Duplicates}}</b>duplicates</div>
<div class="tile"><b>{{.S.Counts.NotCountable}}</b>not countable</div>
{{if or .S.Counts.Queued .S.Counts.Running}}<div class="tile"><b>{{.S.Counts.Queued}} / {{.S.Counts.Running}}</b>queued / running</div>{{end}}
</div>
<h2>Findings by rule</h2>
{{if .S.Rules}}<table><thead><tr><th>Rule</th><th>Severity</th><th class="n">Files</th><th class="n">Findings</th><th>Message (example)</th></tr></thead><tbody>
{{range .S.Rules}}<tr><td>{{.Rule}}</td><td>{{.Severity}}</td><td class="n">{{.Files}}</td><td class="n">{{.Findings}}</td><td>{{.Message}}</td></tr>
{{end}}</tbody></table>{{else}}<p class="muted">No findings.</p>{{end}}
<h2>Files</h2>
<table><thead><tr><th class="n">#</th><th>File</th><th>Invoice</th><th>Status</th><th>Verdict</th><th class="n">Errors</th><th class="n">Warnings</th><th>Document</th><th>Report</th></tr></thead><tbody>
{{range .Rows}}<tr><td class="n">{{.Position}}</td><td>{{.Name}}</td><td>{{.InvoiceNumber}}{{if .Seller}}<br>{{.Seller}}{{end}}{{if .AmountDue}}<br>{{.AmountDue}} {{.Currency}}{{end}}</td><td>{{.Status}}{{if .Error}}: {{.Error}}{{end}}</td>
<td>{{if .Verdict}}<span class="{{if yes .Valid}}ok{{else}}bad{{end}}">{{.Verdict}}</span>{{end}}</td>
<td class="n">{{num .Errors}}</td><td class="n">{{num .Warnings}}</td>
<td>{{if .Duplicate}}duplicate{{else if .Countable}}{{if yes .Countable}}countable{{else}}not countable{{end}}{{end}}</td>
<td>{{if .Link}}<a href="{{.Link}}">report</a>{{end}}</td></tr>
{{end}}</tbody></table>
{{if .S.Skipped}}<h2>Skipped</h2><table><thead><tr><th>Entry</th><th>Reason</th></tr></thead><tbody>
{{range .S.Skipped}}<tr><td>{{.Name}}</td><td>{{.Reason}}</td></tr>{{end}}</tbody></table>{{end}}
</body></html>
`))

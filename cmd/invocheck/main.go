// Command invocheck checks electronic invoices against EN 16931.
//
//	invocheck [-lang de|en] [-html out.html] [-json] [-timeout 30s] file...
//
// A file is an invoice XML, or a PDF with the invoice XML embedded
// (ZUGFeRD, Factur-X). It prints the findings of every file. -html writes the HTML report, with
// several files one per file, named after the input (out-<name>.html).
// -json prints the reports as a JSON array instead, without HTML. -timeout
// stops the check of a file that takes longer; it counts as not checked. A
// file named "-" is read from standard input.
//
// Exit codes, for the worst of the files:
//
//	2  a file could not be checked (not readable, not XML, not an e-invoice,
//	   a PDF without invoice XML, timed out) or the arguments are wrong
//	1  an invoice does not conform to EN 16931
//	3  an invoice conforms to EN 16931, but breaks the CIUS it declares
//	   itself (BT-24), such as XRechnung: rejecting it is recommended
//	0  every invoice is valid
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/tim-riep/invocheck"
)

const (
	exitValid   = 0
	exitInvalid = 1
	exitError   = 2
	exitReject  = 3
)

// rank orders the exit codes from good to bad.
var rank = map[int]int{exitValid: 0, exitReject: 1, exitInvalid: 2, exitError: 3}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// texts of the command line output.
var texts = map[string][2]string{
	"valid":    {"gültig", "valid"},
	"invalid":  {"ungültig", "invalid"},
	"reject":   {"Ablehnung empfohlen", "rejection recommended"},
	"unknown":  {"nicht geprüft", "not checked"},
	"fatal":    {"Fehler", "errors"},
	"warning":  {"Warnungen", "warnings"},
	"info":     {"Hinweise", "notes"},
	"fatal1":   {"Fehler", "error"},
	"warning1": {"Warnung", "warning"},
	"info1":    {"Hinweis", "note"},
	"html":     {"Bericht", "report"},
	"readfail": {"%s: kann nicht gelesen werden: %v", "%s: cannot be read: %v"},
	"timeout":  {"%s: Prüfung nach %v abgebrochen", "%s: check stopped after %v"},
}

func text(lang, key string) string {
	if lang == "en" {
		return texts[key][1]
	}
	return texts[key][0]
}

// severityFlag collects -severity RULE=severity.
type severityFlag struct{ m map[string]invocheck.Severity }

func (f *severityFlag) String() string { return "" }

func (f *severityFlag) Set(v string) error {
	rule, sev, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(rule) == "" {
		return errors.New("use RULE=fatal|warning|info")
	}
	var s invocheck.Severity
	if err := s.UnmarshalText([]byte(strings.TrimSpace(sev))); err != nil {
		return err
	}
	if f.m == nil {
		f.m = map[string]invocheck.Severity{}
	}
	f.m[strings.TrimSpace(rule)] = s
	return nil
}

type fileReport struct {
	File string `json:"file"`
	*invocheck.Report
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("invocheck", flag.ContinueOnError)
	fl.SetOutput(stderr)
	lang := fl.String("lang", "de", "language of the messages: de or en")
	htmlOut := fl.String("html", "", "write the HTML report to this file")
	asJSON := fl.Bool("json", false, "print the reports as JSON, without HTML")
	timeout := fl.Duration("timeout", 0, "stop the check of a file after this time, such as 30s (0: no limit)")
	cius := fl.String("cius", "", "check this CIUS (its specification identifier, BT-24) when the invoice names none")
	forceCIUS := fl.Bool("force-cius", false, "check the CIUS of -cius even if the invoice names another")
	var severities severityFlag
	fl.Var(&severities, "severity", "set the severity of a rule, such as BR-DE-15=warning (repeatable)")
	rulesFile := fl.String("rules", "", "check these rules of your own too: XSLT reporting SVRL, or ISO Schematron")
	fl.Usage = func() {
		fmt.Fprintln(stderr, "usage: invocheck [-lang de|en] [-html out.html] [-json] [-timeout 30s] [-cius id [-force-cius]] [-severity RULE=sev] [-rules file] file...")
		fmt.Fprintln(stderr, "\nChecks e-invoices (UBL 2.1, UN/CEFACT CII D16B) against EN 16931, with the rules of CEN.")
		fmt.Fprintln(stderr, "Exit code 0: valid, 1: findings, 2: error.")
		fmt.Fprintln(stderr)
		fl.PrintDefaults()
	}
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitValid
		}
		return exitError
	}
	files := fl.Args()
	if len(files) == 0 {
		fl.Usage()
		return exitError
	}

	prof := &invocheck.Profile{CIUS: *cius, ForceCIUS: *forceCIUS, Severities: severities.m}
	if *cius != "" && !invocheck.ValidCIUS(*cius) {
		fmt.Fprintf(stderr, "-cius: unknown CIUS %q\n", *cius)
		return exitError
	}
	if *rulesFile != "" {
		src, err := os.ReadFile(*rulesFile)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
		if prof.Rules, err = invocheck.CompileRules(filepath.Base(*rulesFile), src, invocheck.RuleLimits{}); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
	}
	c, err := invocheck.New(invocheck.Options{
		Language: *lang,
		SkipHTML: *htmlOut == "",
		Profile:  prof,
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	defer c.Close()
	l := c.Options().Language

	code := exitValid
	worse := func(c int) {
		if rank[c] > rank[code] {
			code = c
		}
	}
	var reports []fileReport
	for _, file := range files {
		data, err := readInput(file, stdin)
		if err != nil {
			fmt.Fprintf(stderr, text(l, "readfail")+"\n", file, err)
			worse(exitError)
			continue
		}
		r, err := checkFile(ctx, c, data, *timeout)
		if err != nil {
			if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				// This file took too long; the others are still checked.
				fmt.Fprintf(stderr, text(l, "timeout")+"\n", file, *timeout)
				worse(exitError)
				continue
			}
			fmt.Fprintf(stderr, "%s: %v\n", file, err)
			return exitError
		}
		switch r.Verdict {
		case invocheck.VerdictUnchecked:
			worse(exitError)
		case invocheck.VerdictInvalid:
			worse(exitInvalid)
		case invocheck.VerdictReject:
			worse(exitReject)
		}
		if *asJSON {
			reports = append(reports, fileReport{file, r})
		} else {
			printReport(stdout, l, file, r)
		}
		if *htmlOut != "" {
			out := htmlName(*htmlOut, file, len(files) > 1)
			if err := os.WriteFile(out, r.HTML, 0o644); err != nil {
				fmt.Fprintln(stderr, err)
				worse(exitError)
			} else if !*asJSON {
				fmt.Fprintf(stdout, "  %s: %s\n", text(l, "html"), out)
			}
		}
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if reports == nil {
			reports = []fileReport{}
		}
		if err := enc.Encode(reports); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
	}
	return code
}

// checkFile checks data, for at most timeout if it is not 0.
func checkFile(ctx context.Context, c *invocheck.Checker, data []byte, timeout time.Duration) (*invocheck.Report, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	return c.Check(ctx, data)
}

func readInput(file string, stdin io.Reader) ([]byte, error) {
	if file == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(file)
}

// htmlName returns the name of the HTML report of file: out itself, or with
// several files out-<name of the input>.html.
func htmlName(out, file string, several bool) string {
	if !several {
		return out
	}
	ext := filepath.Ext(out)
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if file == "-" {
		name = "stdin"
	}
	return strings.TrimSuffix(out, ext) + "-" + name + ext
}

func printReport(w io.Writer, lang, file string, r *invocheck.Report) {
	verdict := text(lang, "valid")
	switch r.Verdict {
	case invocheck.VerdictUnchecked:
		verdict = text(lang, "unknown")
	case invocheck.VerdictInvalid:
		verdict = text(lang, "invalid")
	case invocheck.VerdictReject:
		verdict = text(lang, "reject")
	}
	var counts []string
	for _, s := range []invocheck.Severity{invocheck.Fatal, invocheck.Warning, invocheck.Info} {
		if n := r.Count(s); n > 0 {
			key := s.String()
			if n == 1 {
				key += "1"
			}
			counts = append(counts, fmt.Sprintf("%d %s", n, text(lang, key)))
		}
	}
	head := file + ": " + strings.ToUpper(verdict)
	if r.Format != invocheck.Unknown {
		head := []string{r.Format.Title()}
		if c := r.Container; c != nil && c.File != "" {
			head[0] += " (PDF: " + c.File + ")"
		}
		if r.EN16931 != "" {
			head = append(head, r.EN16931)
		}
		if r.CIUS != "" {
			head = append(head, r.CIUS)
		}
		counts = append(head, counts...)
	}
	if len(counts) > 0 {
		head += " (" + strings.Join(counts, ", ") + ")"
	}
	fmt.Fprintln(w, head)
	if r.Verdict == invocheck.VerdictReject {
		fmt.Fprintln(w, "  "+r.Explanation())
	}
	for _, f := range r.Findings {
		line := fmt.Sprintf("  %s, %s", f.Severity.Title(lang), f.Source.Title(lang))
		if f.Rule != "" {
			line += " " + f.Rule
		}
		line += ": " + f.Message
		if f.Location != "" {
			line += " [" + f.Location + "]"
		}
		fmt.Fprintln(w, line)
	}
}

# invocheck

invocheck checks electronic invoices against EN 16931. Give it an invoice as
XML and it

1. recognises the syntax: UBL 2.1 Invoice or CreditNote, UN/CEFACT CII D16B,
   or BillingDocument,
2. checks what the mapping to the core model needs (`UBL-MAP-n`, `CII-MAP-n`),
3. maps the invoice to the BillingDocument format,
4. validates it against the XSD 1.1 schema that holds every business rule of
   EN 16931 as an assertion,
5. optionally runs the CEN validation artefacts on the original document,

and returns the result as data and as one self-contained HTML page: the
findings on top, the invoice below them, with each finding linked to the value
it is about.

![The desktop app with the report of an invalid invoice](docs/app.png)

There is a Go library, a command line tool and a small desktop app. All
business knowledge lives in [en16931-xsd](en16931-xsd/README.md), which is
embedded. invocheck only runs it, with the pure Go XSLT and XSD engine
[go-xslt](https://github.com/tim-riep/go-xslt). There is no cgo, no Java and
no network access, and no files are needed at run time.

Licensed under the Apache License, Version 2.0.

## Installation

Requires Go 1.25 or newer.

```bash
go get github.com/tim-riep/invocheck
```

Command line tool:

```bash
go install github.com/tim-riep/invocheck/cmd/invocheck@latest
```

The desktop app is built with the [Wails v2](https://wails.io) CLI. On macOS
it needs the Xcode command line tools, on Linux GTK 3 and WebKit2GTK, on
Windows WebView2 (part of Windows 11):

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.0
cd cmd/invocheck-app
wails build -skipbindings
```

The app lands in `cmd/invocheck-app/build/bin`. The frontend is plain HTML,
CSS and JavaScript without a build step, so Node is not needed.

## Library

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/tim-riep/invocheck"
)

func main() {
	c, err := invocheck.New(invocheck.Options{Language: "en"})
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	data, err := os.ReadFile("invoice.xml")
	if err != nil {
		log.Fatal(err)
	}
	report, err := c.Check(context.Background(), data)
	if err != nil {
		log.Fatal(err) // only if ctx was cancelled
	}
	fmt.Println(report.Format, report.Valid)
	for _, f := range report.Findings {
		fmt.Printf("%s %s %s: %s (%s)\n", f.Severity, f.Source, f.Rule, f.Message, f.Location)
	}
	os.WriteFile("report.html", report.HTML, 0o644)
}
```

- `New` compiles all stylesheets once, in about 20 ms. A `Checker` is safe
  for concurrent use. A check takes about 10 ms, 25 ms with the HTML report
  (a small invoice on an Apple M4).
- `CheckLanguage` checks in the other language with the same compiled
  stylesheets.
- `invocheck.Check(ctx, data, opts)` is a shortcut for a single invoice.
- Every problem of the input is a finding, also a file that is no XML or no
  e-invoice: `Report.Format` is then `Unknown` and the HTML shows only the
  findings. `Check` returns an error only if the context is cancelled.
- `Valid` is true if no finding is fatal. Fatal are all schema errors, the
  checks before the mapping (`*-MAP-*`) and the CEN asserts with
  `flag="fatal"`. Warnings stay warnings.
- `Location`, `Line` and `Col` of findings from the schema refer to
  `Report.BillingDocument`, all others to the input.
- `Options.CENArtefacts` is a directory with `EN16931-UBL-validation.xslt`
  and `EN16931-CII-validation.xslt`, or the root of the CEN repository
  [eInvoicing-EN16931](https://github.com/ConnectingEurope/eInvoicing-EN16931).
  They are licensed under the EUPL and not part of invocheck. A folder without
  them gives `ErrCENNotFound`.
- `Options.SkipHTML` leaves out the HTML; `Options.MaxInputSize` limits the
  input (64 MiB by default).

### How a finding is linked to a value

The invoice view marks every value with the path of its element in
`data-path`, in the same form as the paths of schema errors. A finding is
linked to the value at its location, or to the first value of the element at
its location. A rule about the whole document, such as a total or a code list
rule, which needs the issue date, is linked to the value of the first
business term it is about that occurs exactly once. The terms come from the
attribute `terms` of its messages in the schema; a code list rule (`BT-55`)
is about its own term. Of the errors of the invalid test cases, 223 of 324
are linked. See [UPSTREAM.md](UPSTREAM.md).

## Command line

```
invocheck [-lang de|en] [-cen dir] [-html out.html] [-json] file...
```

```bash
invocheck -lang en -html report.html invoice.xml
invocheck -json *.xml > reports.json
```

- It prints the findings of every file. A file named `-` is read from
  standard input.
- `-html` writes the HTML report. With several files it writes one report per
  file, `out-<name>.html`.
- `-json` prints the reports as a JSON array, without HTML.
- Exit code 0 means every invoice is valid, 1 that at least one has fatal
  findings, 2 that a file could not be checked (not readable, not XML, not an
  e-invoice) or the arguments are wrong.

## Desktop app

- Open invoices with the dialog (⌘O) or drag them into the window, also
  several, one after the other. Each gets a tab with its verdict.
- Switch between German and English (DE/EN, ⌘1/⌘2); the report is checked
  again.
- Save the report as HTML (⌘S) or print it (⌘P), which also saves as PDF.
- In the settings (⌘,) you can set the folder of the CEN validation
  artefacts. It is kept in `invocheck/config.json` in the configuration
  directory of the user (`~/Library/Application Support` on macOS).

Wails v2 was chosen because the report is HTML anyway: the app shows the same
page the library writes, in the web view of the system, and stays a small Go
program. The app is its own Go module, so that the library does not depend on
Wails.

## Tests

```bash
go test ./...                       # library, command line tool, codelistgen
go test -race ./...                 # with the race detector
cd cmd/invocheck-app && go test ./  # the app without its window
cd en16931-xsd/tests && go test ./... # the artefacts themselves
```

- All 361 test cases of en16931-xsd: valid cases must be valid, invalid cases
  must report exactly the rules of their directory and their `rules` comment.
- A round trip: every valid case is mapped to UBL and CII with the mappings
  of en16931-xsd, checked by invocheck, and must be valid and come back with
  the same values.
- Broken input (empty, not well-formed, foreign namespace, too large), a
  large invoice with 4000 lines, concurrent checks.
- The HTML report keeps every value of every test case and links findings
  and values both ways. Golden files in `testdata/golden` are rewritten with
  `go test -run TestGoldenHTML -update-golden`.
- `EN16931_CEN_EXAMPLES` set to the root of eInvoicing-EN16931 also checks
  its examples and runs its validation artefacts.

## Code lists

The code list checks of the schema (`en16931-xsd/schema/en16931-codelists.xsd`)
and the meanings of the codes in the HTML view
(`en16931-xsd/visualization/billing-to-html-codes.xsl`) are generated by
`tools/codelistgen` from every published release of the EN 16931 genericode
code lists. Which business term is checked against which list is set in
`tools/codelistgen/bindings.xml`. The releases are published as
"Genericode files" in the
[Registry of supporting artefacts to implement EN16931](https://ec.europa.eu/digital-building-blocks/sites/spaces/DIGITAL/pages/467108974/Registry+of+supporting+artefacts+to+implement+EN16931);
the files in this repository are generated from the 9 releases from
2021-05-17 to 2026-05-15. When a new release comes out, download all
releases and generate both files again (directories or ZIP archives, nested
archives included):

```bash
go run ./tools/codelistgen -out en16931-xsd/schema/en16931-codelists.xsd \
  -labels en16931-xsd/visualization/billing-to-html-codes.xsl <releases>...
CODELISTGEN_INPUT=<releases> go test ./tools/codelistgen
go test -run TestAssets -update-assets
```

`TestRealData` validates sample documents against the generated schema, and
`TestGeneratedUpToDate` makes sure the generated files are not edited by
hand. Both need `CODELISTGEN_INPUT`. The generated files go to en16931-xsd
from here (see [UPSTREAM.md](UPSTREAM.md)).

## A new version of en16931-xsd

`en16931-xsd/` is a copy of the project en16931-xsd. Only `schema/*.xsd`,
`mapping/*/*.xsl` and `visualization/*.xsl` are embedded; its `tests` and
`tools` are modules of their own and not part of `go test ./...` here. The
code list files in it are generated here, see above.

1. Look at [UPSTREAM.md](UPSTREAM.md): changes listed there must have arrived
   in the new version, or be made again.
2. Replace the folder as a whole:
   ```bash
   rm -rf en16931-xsd && unzip en16931-xsd.zip
   ```
3. If the new version still contains `tools/codelistgen`, delete it: it
   lives in `tools/codelistgen` of invocheck. If its code list files differ
   from what codelistgen writes here, find out why before going on
   (`CODELISTGEN_INPUT=<releases> go test ./tools/codelistgen`).
4. Run the tests of en16931-xsd and of invocheck:
   ```bash
   (cd en16931-xsd/tests && go test ./...)
   go test ./...
   ```
   `TestAssets` fails, because the embedded files changed. That is intended:
   every new version shows up in the review.
5. Once everything else passes, write the new checksums and look at the diff
   of the golden files:
   ```bash
   go test -run TestAssets -update-assets
   go test -run TestGoldenHTML -update-golden
   git diff ASSETS.sum testdata/golden
   ```
6. Rebuild the app.

## Known limits

- go-xslt cannot validate against a compiled schema, so every check compiles
  the schema again (about 8.5 ms).
- go-xslt explains content model errors in detail for up to about 5000
  children of one element. Beyond that, for example an invoice with 5000
  lines and a missing invoice number, it reports one generic error without a
  rule, listing every child.
- The HTML view takes about 0.2 ms per invoice line.

# invocheck

invocheck checks electronic invoices against EN 16931. Give it an invoice as
XML, or as a PDF with the XML embedded (ZUGFeRD, Factur-X), and it

1. recognises the syntax: UBL 2.1 Invoice or CreditNote, or UN/CEFACT CII
   D16B,
2. checks EN 16931 with the official validation artefacts of CEN, the release
   that applies on the issue date of the invoice, unchanged,
3. checks the rules of invocheck (BR-INVOCHECK-n) and of the CIUS or profile
   the invoice names, such as XRechnung or ZUGFeRD,
4. maps the invoice to the BillingDocument, the format of its view,

and returns the result as data and as one self-contained HTML page: the
findings on top, the invoice below them, with each finding linked to the value
it is about.

![The desktop app with the report of an invalid invoice](docs/app.png)

There is a Go library, a command line tool, a small desktop app and an HTTP
server for several tenants (being built, see [Server](#server)). The rules
are the stylesheets of their publishers in `cen` and `cius`, and those of
invocheck in `rules`; mapping and view are the stylesheets in `mapping` and
`visualization` (see [Layout](#layout)). All are embedded. The Go code only
runs them, with the pure Go XSLT and XSD engine
[go-xslt](https://github.com/tim-riep/go-xslt). There is no cgo, no Java and
no network access, and no files are needed at run time.

Licensed under the Apache License, Version 2.0. invocheck embeds rules
and code lists of others and links Go modules of others, each under its own
licence: see [Licences](#licences) and
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## Installation

Requires Go 1.25 or newer (the library; the server and the desktop app
need Go 1.26).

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

## Examples

To try invocheck, the test cases are examples too:

- `tests/invocheck/BR-INVOCHECK-2/invalid-mixed-ubl.xml` and `…-cii.xml` are
  invalid invoices with findings of all three stages: an element EN 16931
  does not know, a line amount that does not add up, an unknown country code
  and a mistyped VAT identifier.
- `tests/ubl` and `tests/cii` hold every case of EN 16931 in both syntaxes,
  for example `tests/ubl/BASE/valid-header-invoice.xml`.

```bash
invocheck tests/invocheck/BR-INVOCHECK-2/invalid-mixed-ubl.xml
```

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

- `New` compiles all stylesheets once, in about 110 ms. A `Checker` is safe
  for concurrent use. A check takes about 17 ms, 30 ms with the HTML report
  (a small invoice on an Apple M4); an invoice with 4000 lines about 5 s.
- `CheckLanguage` checks in the other language with the same compiled
  stylesheets; `CheckWith` also chooses per check whether the HTML is
  built.
- `invocheck.Check(ctx, data, opts)` is a shortcut for a single invoice.
- Every problem of the input is a finding, also a file that is no XML or no
  e-invoice: `Report.Format` is then `Unknown` and the HTML shows only the
  findings. `Check` returns an error only if the context is cancelled or
  its deadline passes; that also stops a stylesheet or validation in the
  middle of its run, so a deadline bounds the time of a large invoice.
- invocheck is made for the receiver of B2B invoices. `Valid` is true if the
  invoice conforms to EN 16931 and is thus acceptable as an e-invoice under
  § 14 UStG: no fatal finding of the rules of CEN (source `en16931`) or of
  invocheck (`rules`). The errors of a CIUS do not count for it. `Verdict`
  sums the check up:

  | Verdict | Meaning |
  |---|---|
  | `valid` | conforms to EN 16931, and to the CIUS it names, if any |
  | `invalid` | does not conform to EN 16931 |
  | `reject` | conforms to EN 16931 and would be acceptable under § 14 UStG, but breaks the CIUS it declares itself in BT-24, such as XRechnung: rejecting it is recommended |
  | `unchecked` | no e-invoice invocheck can check: no XML, no UBL or CII (a BillingDocument is not accepted), or the rules of CEN could not run |

  `Report.Explanation()` says it in a sentence, the report shows it, with
  the errors of the CIUS in a group of their own.
- `Report.EN16931` names the release of CEN that checked the invoice, for
  example `CEN 1.3.16`; the report and the command line tool show it.
- `Report.Document` (`document` in the JSON) holds the main facts of the
  invoice, read from its BillingDocument: number (BT-1), issue date
  (BT-2), type code (BT-3), currency (BT-5), buyer reference (BT-10),
  seller (BT-27), its VAT identifier (BT-31) and e-mail address (the
  contact's, BT-43, else the electronic address BT-34 of scheme `EM`),
  buyer (BT-44), total
  with VAT (BT-112) and amount due (BT-115), as written, at most 200
  characters each; `nil` if the invoice could not be mapped. The server
  keeps them with each check (see the Checks page and `q=` of the job
  list); they reach the gateway from a remote worker in the report, so
  workers must be updated for the checks they do to have them.
- `Location`, `Line` and `Col` always refer to the input: the findings of
  CEN and of a CIUS have the place their publisher reports, with the
  prefixes of the syntax (`/Invoice[1]/cac:LegalMonetaryTotal[1]`). The
  mapping writes the path of the UBL or CII element before every element it
  creates (`<?src /Invoice[1]/cac:InvoiceLine[2]?>`); with it invocheck finds
  the place in the BillingDocument, `BillingLocation`, and translates the
  places of its own rules, which run on the BillingDocument.
- The checks before the mapping (`UBL-MAP-n`, `CII-MAP-n`) and the schema of
  the BillingDocument, which describes its structure only, give warnings:
  they say what the report cannot show, not whether the invoice conforms.
- `Options.SkipHTML` leaves out the HTML; `Options.MaxInputSize` limits the
  input (64 MiB by default), `Options.MaxNodes` its nodes (elements,
  attributes, texts; 4,000,000 by default). A check holds the whole input
  as a tree, some hundred bytes per node, so the count of nodes bounds its
  memory better than the bytes: 64 MiB of empty elements are 16 million
  nodes, an invoice line with all its details about 200.
- Invoices may come from anyone: an input with a DTD (`<!DOCTYPE`
  anywhere in it, in a comment or CDATA too, since the engine finds it
  there) is refused, so no DTD can make invocheck read files, expand
  entities or add attribute defaults; a reference to any but the five
  predefined entities is refused as not well-formed; elements nested more than
  10,000 levels deep, more than `MaxNodes` nodes and elements of more than
  10,000 attributes (in any declared encoding, EBCDIC too), and namespace
  declarations that would make the engine copy more than 8 million
  bindings (it copies the prefixes in scope for each element that
  declares one: thousands on the root and one more on each of many
  elements) are refused before they take memory, the stylesheets
  and schemas read no files outside the
  embedded artefacts and nothing from the network, and a deadline on the
  context bounds the time of a check.

### EN 16931

invocheck checks EN 16931 with nothing but the validation artefacts of CEN
([eInvoicing-EN16931](https://github.com/ConnectingEurope/eInvoicing-EN16931)),
the compiled Schematron of the rules of EN 16931 and of the syntax bindings
(BR-n, BR-CO-n, BR-CL-n, UBL-CR-n, CII-SR-n, ...), taken over unchanged in
`cen/` under the EUPL 1.2. The release that applies on the issue date (BT-2)
checks the invoice:

| Release | Issue date |
|---|---|
| CEN 1.3.13 | up to 14 May 2025 (before 15 November 2024 with a warning, BR-INVOCHECK-5) |
| CEN 1.3.14.2 | 15 May 2025 to 14 November 2025 |
| CEN 1.3.15 | 15 November 2025 to 14 May 2026 |
| CEN 1.3.16 | 15 May 2026 to 14 November 2026 |
| CEN 1.3.17 | from 15 November 2026 |

CEN gives no dates; a release applies from the date of the code lists of
EN 16931 it contains, see [cen/README.md](cen/README.md). Rule, severity and
place of every finding are those of CEN; its rules write the numbers with two
digits (`BR-06`). Its texts are English only; `cen/messages.xml` holds the
German for every rule, kept complete by `TestCENMessages`. Where the
stylesheet of CEN fails on an invoice, for example on a charge indicator
`no`, invocheck reports that EN 16931 could not be checked.

`TestCENOneToOne` runs the stylesheet of CEN directly on every case of
`tests/ubl` and `tests/cii` (and on the examples of the releases of CEN,
with `EN16931_CEN_EXAMPLES`) and compares rule, severity and place with
invocheck: they agree on all of them.

`TestCENUnitTests` runs the unit tests of CEN of a release (1140 tests of
1.3.17, `EN16931_CEN_TESTS`) on the engine of invocheck: they all give what
CEN expects, for every release; only two expectations of CEN 1.3.13 and
1.3.15 are wrong in CEN itself (codes in BR-CL-10 that the release already
knows).

A new release gets a directory `cen/en16931-<version>` with the two XSLT of
its ZIPs and the `LICENSE.txt` of the repository at its tag, an entry in
`en16931.go` (ending the validity of the one before), German texts with
`go test -run TestCENMessages -update-cen-messages` (and by hand for texts
of no known form), new licences with `go run ./tools/licenses`, and its
checksums with `go test -run TestArtefactsUnchanged -update-artefact-sums`. Run
`TestCENUnitTests` with the folder `test` of its tag.

Tests guard what a release brings along. `TestCENValidity` and
`TestCIUSValidity` check that the releases follow each other without gap or
overlap and that each applies on its first and last day.
`TestArtefactInventory` checks that every directory under `cen/` and
`cius/` is used by a release, embedded, has the licence of its publisher
and its entry in `THIRD_PARTY_NOTICES.md`, and that the tables of this
README and of `cen/README.md` name every release. `TestArtefactsUnchanged`
checks every embedded file of the publishers and their licences against
`testdata/artefacts.sha256` (also `sha256sum -c testdata/artefacts.sha256`);
a new release is added with `-update-artefact-sums`, and `.gitattributes`
keeps git from changing their line endings. `TestCENCodesHaveNames`
reads the codes of the rules BR-CL-n of every release and checks that the
HTML view has a name for each (see [Code lists](#code-lists)); codes that
CEN accepts beyond the genericode lists (currencies MRO and STD, VAT
category B, ICD `SEPA` in UBL, country `AN` in CII, EAS 0219 and 0220) are
listed in the test. `TestCENCodesUBLAndCII` compares the code lists of the
UBL and the CII stylesheet of each release: BR-CL-06 differs by design
(UNTDID 2005 against 2475) and `SEPA` is in UBL only; up to CEN 1.3.16 the
CII stylesheet also accepts the country `AN` but not `SS`, and the old text
subject codes BAT to CCO (BR-CL-08). invocheck inherits these differences.

### Rules of invocheck

Besides EN 16931, invocheck has rules of its own, BR-INVOCHECK-n, in
`rules/invocheck-rules.xsl`. The stylesheet runs on the BillingDocument and
reports as SVRL. Its findings have the source `rules`; the errors make an
invoice invalid.

| Rule | Checks |
|---|---|
| BR-INVOCHECK-1 | A VAT identifier (BT-31, BT-48, BT-63) with the prefix of an EU state, EL or XI has the structure of that state |
| BR-INVOCHECK-2 | Its check digit is right |
| BR-INVOCHECK-4 | The specification identifier (BT-24) names no profile of ZUGFeRD / Factur-X that is no invoice: MINIMUM and BASIC WL |

BR-INVOCHECK-3, a CIUS named with an issue date outside its validity (see
CIUS), and BR-INVOCHECK-5, an issue date before the rules of CEN, are
warnings of the library.

ZUGFeRD and Factur-X are CII in a PDF; invocheck reads the XML out of the
PDF, see [ZUGFeRD and Factur-X in a PDF](#zugferd-and-factur-x-in-a-pdf),
or checks the XML alone. The profiles MINIMUM (`urn:factur-x.eu:1p0:minimum`) and BASIC WL
(`urn:factur-x.eu:1p0:basicwl`, and both as `urn:zugferd.de:2p0:...` of
ZUGFeRD 2.0) lack required content of an invoice, BASIC WL its lines: the
letter of the German Federal Ministry of Finance (BMF) on the e-invoice
says they are no e-invoice under § 14 UStG. BR-INVOCHECK-4 makes them
invalid and comes first in the report, as it explains the errors against
EN 16931 that follow. BASIC and EN16931 are checked as CIUS (see below),
XRECHNUNG by its CIUS; EXTENDED goes beyond EN 16931 and comes later.

Every EU state has its own structure and algorithm, from the ISO 7064 MOD
11,10 of Germany and Croatia to the check letters of Spain, Ireland and
Cyprus. Spaces, dots, hyphens and lower case are accepted. Only the
structure is checked where no check digit is known: Czech numbers with 9
digits, French keys with letters, Latvian personal codes, and government
departments and health authorities of Northern Ireland. The algorithms are
tested with numbers of every state and against the 641 valid numbers that
python-stdnum collected (`INVOCHECK_STDNUM_VAT` set to its
`tests/test_eu_vat.doctest`).

### ZUGFeRD and Factur-X in a PDF

An input that starts with `%PDF-` (in its first KiB, after bytes that are
no XML) is read as a PDF/A-3 with the invoice embedded. invocheck takes the
embedded files of the name tree `EmbeddedFiles` and of the array `AF` of
the catalog and checks the XML of the first name it knows, in this order:
`factur-x.xml` (Factur-X, ZUGFeRD 2.1 and later), `zugferd-invoice.xml`
(ZUGFeRD 2.0), `ZUGFeRD-invoice.xml` (ZUGFeRD 1), `xrechnung.xml`
(XRechnung in ZUGFeRD). The XML is then checked as any other: an embedded
UBL is checked as UBL. Findings about the PDF have the source `pdf`
("PDF container"); `Report.Container` describes it (version, the file
checked, its AFRelationship, the conformance level of the XMP metadata, the
names of all embedded files), the report says next to the format that the
XML came from a PDF, the command line tool prints `(PDF: factur-x.xml)`.

| Finding | Severity |
|---|---|
| The PDF cannot be read, is encrypted (PDF/A allows no encryption) or exceeds a limit | fatal, verdict `unchecked` |
| No embedded XML of those names, and not exactly one other `.xml` (a PDF without XML is no e-invoice) | fatal, verdict `unchecked` |
| The embedded file cannot be decoded | fatal, verdict `unchecked` |
| Exactly one embedded `.xml` of another name: it is checked | warning |
| Several of the known names: the first in the order above is checked | warning |
| The file is not in the array `AF` of the catalog, as PDF/A-3 requires | warning |
| No `AFRelationship`, or one other than `Data`, `Source`, `Alternative` | warning |
| XMP metadata that do not declare PDF/A-3 (`pdfaid:part`) | warning |
| No XMP metadata of Factur-X / ZUGFeRD (`ConformanceLevel`, `DocumentFileName`, in any of their namespaces, as elements or attributes) | warning |
| `fx:DocumentFileName` names another file than the one embedded | warning |
| `fx:ConformanceLevel` disagrees with the profile of BT-24 of the CII (MINIMUM, BASIC WL, BASIC, EN 16931, EXTENDED, XRECHNUNG; spaces and case do not matter, COMFORT of ZUGFeRD 1 is EN 16931) | warning, at BT-24 |

The PDF is read by `internal/pdfattach`, a reader of its own (some 1,300
lines, no dependency) rather than a PDF library: the libraries in pure Go
are either large (pdfcpu with its dependencies) for the few objects
invocheck needs, or unmaintained, and a small reader can be made strict
against hostile files. It reads classic cross-reference tables,
cross-reference streams, object streams, incremental updates (`/Prev`,
hybrid `/XRefStm`) and the filter `FlateDecode` with PNG predictors, the
filter every writer of ZUGFeRD uses; a damaged cross-reference is rebuilt
by scanning the file for objects. Its limits: at most 500,000 objects, 64
levels of nesting of arrays and dictionaries, of chains of references and
of the name tree (loops are detected), each decoded stream at most
`MaxInputSize` and all together at most four times that (a decompression
bomb stops at the limit, it is not inflated first), and the input itself
at most `MaxInputSize`. Other filters (LZW, ASCII85, ...) are reported as
an embedded file that cannot be decoded. invocheck does not validate
PDF/A itself. The tests write their PDFs with `internal/pdfattach/pdfgen`;
`go run ./tools/pdfgen -out invoice.pdf invoice.xml` makes one from any
test case (`-replace other.xml` adds an incremental update that replaces
the XML, `-pages` and `-padding` make a large file).

The scenarios of `internal/pdfscenarios` fix the exact findings (all of
them, in order, in English), the verdict, the CIUS and the container of
some 50 PDFs: each profile (MINIMUM, BASIC WL, BASIC, EN 16931, EXTENDED,
XRECHNUNG) with the conformance level of the XMP matching, matching in
another spelling and not matching; a missing, an invalid and each valid
AFRelationship; each name of the standards, an XRechnung in UBL, one XML
of another name; a file missing from AF; missing XMP, PDF/A-2 in the XMP,
another file name in the XMP; an embedded stream that does not inflate;
two embedded XMLs (of the known names, of the same name, of other
names); a PDF without XML and without any attachment; a broken
cross-reference; incremental updates that replace the XML (the newest
version is checked); encrypted PDFs (refused, verdict `unchecked`); a very
large PDF (an image of 40 MiB, 2,000 pages, still checked); an XML that
inflates beyond the limit. Classic and compact (object and
cross-reference streams) files where it matters. `TestPDFScenarios` runs
them through the library, `TestPDFScenariosAPI` of the server through
`POST /api/v1/check` and as a job.

### CIUS

On top of EN 16931 and its own rules, invocheck checks the rules of a CIUS,
a national or sector specialisation, when an invoice names it in its
specification identifier (BT-24). One identifier may stand for several
releases of the rules one after the other; the issue date (BT-2) selects
the release. The list is fixed in `cius.go`:

| CIUS | Specification identifier (BT-24) | Valid (issue date) | Rules |
|---|---|---|---|
| XRechnung 3.0.2 | `urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0` | 2 July 2024 to 19 November 2024 | Schematron of KoSIT, release 2.1.0, in `cius/xrechnung-3.0.2-schematron-2.1.0` |
| XRechnung 3.0.2 HF Fall 24 | the same | 20 November 2024 to 20 March 2025 | Schematron of KoSIT, release 2.2.0, in `cius/xrechnung-3.0.2-schematron-2.2.0` |
| XRechnung 3.0.2 HF Spring 25 | the same | 21 March 2025 to 9 July 2025 | Schematron of KoSIT, release 2.3.0, in `cius/xrechnung-3.0.2-schematron-2.3.0` |
| XRechnung 3.0.2 Winter 2025/26 Bugfix | the same | 10 July 2025 to 30 August 2026 | Schematron of KoSIT, release 2.4.0, in `cius/xrechnung-3.0.2-schematron-2.4.0` |
| XRechnung 3.0.2 Summer 2026 Bugfix | the same | from 31 August 2026 | Schematron of KoSIT, release 2.6.0, in `cius/xrechnung-3.0.2-schematron-2.6.0` |
| ZUGFeRD 2.5.2 EN16931 | `urn:cen.eu:en16931:2017`, the identifier of EN 16931 | from 1 September 2026 | Schema and Schematron of FeRD for EN16931 (Factur-X 1.09.2), CII only, in `cius/zugferd-2.5.2-en16931` |
| ZUGFeRD 2.5.2 BASIC | `urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic`, also `...#compliant#urn:zugferd.de:2p0:basic` | from 1 September 2026 | Schema and Schematron of FeRD for BASIC (Factur-X 1.09.2), CII only, in `cius/zugferd-2.5.2-basic` |

- The rules of a CIUS are the stylesheets of its publisher, taken over
  unchanged with their licence: for XRechnung the compiled Schematron of
  KoSIT for UBL and for CII, with all Peppol rules and the German rules
  BR-DE-n. Rule, severity and place of every finding are those of KoSIT.
  Only the rules of the extension of XRechnung (BR-DEX-n) are left out; the
  extension is another CIUS, which comes later. The rules BR-TMP-n are
  reported like the others.
- Release 2.2.0 makes the Peppol rules errors in CII as well, where 2.1.0
  had warnings: the same CII invoice without electronic address of the
  seller is valid with a warning on 19 November 2024 and invalid from 20
  November 2024. Release 2.3.0 adds BR-TMP-2 (an absolute URL in BT-124, a
  warning for now) and makes several rules more robust. Release 2.4.0 adds
  BR-DE-TMP-32 (a note when an invoice has neither a date of delivery, an
  invoicing period nor a period on every line) and BR-TMP-3 (equal base
  quantities at gross and net price in CII). Its rules of XRechnung CVD
  (BR-DE-CVD-n, BR-TMP-CVD-n) only apply to the identifier of CVD, another
  CIUS, which comes later. Release 2.6.0 makes BR-TMP-2 an error and adds
  the warnings BR-TMP-4 and 5 (one description and one attachment per
  supporting document in CII), BR-TMP-6 and 7 (the form of dates in UBL and
  CII) and R120 in CII. Its stylesheets are compiled with SchXslt, which
  writes locations as EQNames (`/Q{urn:...}Invoice[1]`); invocheck writes
  them with the usual prefixes. Invoices that break BR-TMP-4, 5 or 6 are
  already invalid for EN 16931 in invocheck: its schema allows one
  description, one attachment and dates without time zone. KoSIT release
  2.5.0 is left out: it was published, but no XRechnung bundle on
  xeinkauf.de names it, so release 2.4.0 applies up to 30 August 2026.
- The profile BASIC of ZUGFeRD / Factur-X is a CIUS of EN 16931 for CII.
  FeRD publishes it as a schema that leaves out terms of EN 16931 (BT-114
  rounding amount, BT-155 item seller identifier, BG-24 supporting
  documents, ...) and as a Schematron with its rules FX-SCH-A-n, which
  reads the code lists of `FACTUR-X_BASIC_codedb.xml`. invocheck validates
  the CII against the schema (findings without rule) and runs the compiled
  Schematron unchanged, with all its rules: also those of EN 16931 (BR-n,
  CII-SR-n) and R008 of Peppol. They appear twice then, from CEN and from
  FeRD, as FeRD takes over the rules of CEN only with a new release of the
  profile. Its reports (`Attribute ... marked as not used`) have no rule and
  are not reported. The code lists of BASIC are those of EN 16931, so its
  rules FX-SCH-A-n only break together with EN 16931; what BASIC adds is the
  schema. The texts are English only; `messages.xml` holds the German of the
  FX rules, written by `TestFeRDMessages` (`-update-ferd-messages`) from the
  forms of the texts, and the rules of EN 16931 get the German of CEN.
  The validity starts with the effective date of the release, 1 September
  2026. An invoice in BASIC in UBL gets a warning that only EN 16931 is
  checked.
- The profile EN16931 of ZUGFeRD has the identifier of EN 16931 itself and
  is built the same way. So every CII invoice with that identifier issued
  from 1 September 2026 is checked against it as well, with the rules of
  EN 16931 of FeRD next to those of CEN. Every CII invoice without delivery
  gets the warning R008 of FeRD, as CII requires an empty
  `ram:ApplicableHeaderTradeDelivery` then. A UBL invoice or one issued
  before 1 September 2026 is checked as EN 16931 alone, without a warning.
- The code lists of the profiles of FeRD are those of the release of CEN
  they were made for. Codes that a later release of CEN adds are unknown to
  them until FeRD publishes a new release: from 15 November 2026 (CEN
  1.3.17, code lists 18.0) a CII invoice of ZUGFeRD 2.5.2 with ICD 0249 to
  0251, EAS 9960 or an exemption reason `VATEX-ES-*` conforms to EN 16931
  but breaks the rules FX-SCH-A-n of FeRD, so its verdict is reject.
  invocheck reports what FeRD reports; `TestFeRDCodesBehindCEN` lists these
  codes and fails when a release changes them, see
  [docs/deviations.md](docs/deviations.md).
- Peppol BIS Billing 3.0
  (`urn:cen.eu:en16931:2017#compliant#urn:fdc:peppol.eu:2017:poacc:billing:3.0`)
  is not included. OpenPeppol publishes its Schematron in
  [peppol-bis-invoice-3](https://github.com/OpenPEPPOL/peppol-bis-invoice-3)
  (newest tag 3.0.22, 4 November 2026) without any licence: the repository
  has no licence file, the Schematron only says that it uses the terms of
  EN 16931 with the permission of CEN, and the specification says that
  OpenPeppol AISBL holds the copyright and that it "may not be modified,
  re-distribute, sold or repackaged in any other way without the prior
  consent of OpenPeppol AISBL". invocheck embeds its rules in every binary,
  so it leaves them out until OpenPeppol grants a licence or consents (see
  [docs/deviations.md](docs/deviations.md)). OpenPeppol also publishes no
  compiled stylesheets there, only the Schematron. An invoice that names
  Peppol BIS Billing 3.0 is checked as EN 16931, with a warning that the
  rules of Peppol are not checked; `TestPeppolNotIncluded` checks this on
  invoices in UBL and CII, also on ones that break PEPPOL-EN16931-R001 or
  R010. The Peppol rules that XRechnung takes over are checked for an
  XRechnung, in the version of KoSIT.
- Findings have the source `cius`; `Report.CIUS` names the release checked,
  and the report and the command line tool show it.
- The publisher writes some texts in one language only: KoSIT the Peppol
  rules in English, the German rules in German. `messages.xml` of a release
  holds the other language, invocheck shows the text in the language of the
  check.
- An invoice that names a CIUS with an issue date before or after all its
  releases gets a warning (BR-INVOCHECK-3) that only EN 16931 is checked,
  and why.
- `tests/cius/<release>/<RULE>` holds a valid and an invalid case per rule in
  UBL and CII for every release, with an issue date in its validity, plus
  the first and last day of a release (`BR-INVOCHECK-3`). They are generated
  by `TestCIUSCases` (`-update-cius-cases`). Where a case cannot break the
  rule alone, its comment `<!-- rules: ... -->` names the others, for
  example BR-48 for a missing VAT rate (BR-DE-14). BR-DE-21 has no case:
  invocheck applies XRechnung only to its exact identifier.
- `TestXRechnungKoSIT` compares invocheck for every release with its
  Schematron run directly, on the 1376 test documents that KoSIT generated
  up to release 2.1.0 (`XRECHNUNG_GENERATED` set to `generated/` of
  `xrechnung-3.0.2-schematron-2.1.0`; release 2.2.0 no longer ships them)
  and on the cases of the release: rule, severity and place agree on all
  documents of XRechnung 3.0. 21 documents of KoSIT are not well-formed
  XML (`--` in a comment) and are not compared.
- `TestXRechnungKoSITUnitTests` runs the unit tests of KoSIT (written for
  XML-Mutate) with the Schematron of each release on the engine of
  invocheck (`XRECHNUNG_KOSIT_TESTS`): 1376 to 1754 mutated documents per
  release from 2.1.0 to 2.6.0, all as KoSIT expects except one HUF case of
  PEPPOL-EN16931-R120 in 2.6.0, where the engine compares decimals as
  doubles (see [docs/go-xslt-notes.md](docs/go-xslt-notes.md)).
- `TestZUGFeRDFeRD` does the same for BASIC and EN16931 with the
  Schematron of FeRD, on the examples of ZUGFeRD in CII (`ZUGFERD_EXAMPLES`),
  each declared in the profile, and on the cases in
  `tests/cius/zugferd-2.5.2-*` (`SCHEMA` holds those of the schema).

A new release with the same identifier gets its own directory under
`cius/` with the files of KoSIT and a `messages.xml`, an entry in `cius.go`
with its validity (ending the validity of the one before), and a suite in
`ciuscases_test.go`; then rewrite the cases and run the tests with
`XRECHNUNG_GENERATED` and with `XRECHNUNG_KOSIT_TESTS` set to the unit tests
of its tag. Its checksums go into `testdata/artefacts.sha256` with
`-update-artefact-sums`.

### Profiles

A `Profile` in `Options` (for every check of a Checker) or in the options
of `CheckWith` (for one check) changes how invoices are judged, without
changing the defaults; a server gives each tenant its own:

```go
rules, err := invocheck.CompileRules("acme.sch", src, invocheck.RuleLimits{})
report, err := c.CheckWith(ctx, data, invocheck.Options{Profile: &invocheck.Profile{
	Name:       "acme",
	CIUS:       "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0",
	ForceCIUS:  false, // true: even if the invoice names another CIUS
	Severities: map[string]invocheck.Severity{"BR-DE-15": invocheck.Warning},
	Rules:      rules,
}})
```

- **CIUS**: the specification identifier of a CIUS of the table below
  (`ValidCIUS`), checked when the invoice names none (or only EN 16931),
  or always with `ForceCIUS`. The issue date selects the release; an
  invoice that does not name it then breaks its rule on BT-24 (for
  XRechnung BR-DE-21).
- **Severities** by rule: raising applies to every finding, lowering only
  to findings of a CIUS, of the rules of invocheck and of the profile's
  own rules. Whether an invoice conforms to EN 16931 is no setting: a
  lowered rule of EN 16931 or of the structure keeps its severity
  (`AppliedOverride.Kept`). A changed finding keeps its old severity in
  `Finding.Original` (`originalSeverity`).
- **Own rules**: `CompileRules` takes an XSLT stylesheet that reads the
  BillingDocument and reports as SVRL, like `rules/invocheck-rules.xsl`
  (`svrl:failed-assert` with `@id`, `@flag` or `@role`, `svrl:text` per
  `xml:lang`, `@location` a path in the BillingDocument), or an ISO
  Schematron schema of a subset (`ns`, `let`, `pattern`, `rule`,
  `assert`, `report`, `value-of`, `name`; query binding xslt2/xslt3),
  which it translates to such a stylesheet. The rules run sandboxed:
  stylesheets that load anything (`document()`, `doc()`,
  `unparsed-text()`, `collection()`, `fn:transform`, `xsl:import`,
  `xsl:include`, `xsl:result-document`, `xsl:source-document`,
  `xsl:evaluate`, environment variables) or have a DTD are refused, the
  engine gets no file or network access, and a run is bounded in time
  (5 s), steps (5,000,000), depth and output (4 MiB; `RuleLimits`).
  The engine does not count memory: rules of an untrusted author can
  take all of it in a few steps. `RuleLimits.Runner` compiles and runs
  them elsewhere instead (`RunRules` there); the server runs each in a
  child process of its binary with at most 1 GiB of heap.
  `CompileRules` runs them once on an empty BillingDocument. Their
  findings have the source `profile`, are placed in the invoice like
  those of the rules of invocheck, and their errors make an invoice one
  to reject (verdict `reject`), like those of a CIUS; a run that fails
  is one such error.

`Report.Profile` says what applied: the CIUS it chose (and whether it
replaced the invoice's), the overrides that met findings, the name of
the rules. The HTML report shows it under the verdict and marks each
changed finding.

### Newer artefacts

Where to look for new releases, and the last check:

| Publisher | Where | Newest release | Embedded |
|---|---|---|---|
| CEN | tags `validation-*` of [eInvoicing-EN16931](https://github.com/ConnectingEurope/eInvoicing-EN16931) | 1.3.17 (12 October 2026) | yes |
| KoSIT, Schematron | tags of [xrechnung-schematron](https://github.com/itplr-kosit/xrechnung-schematron) | 2.6.0 | yes |
| KoSIT, validator configuration (the bundle that names the Schematron) | tags of [validator-configuration-xrechnung](https://github.com/itplr-kosit/validator-configuration-xrechnung) | v2026-08-31 (Schematron 2.6.0) | yes, through 2.6.0 |
| FeRD | [ferd-net.de](https://www.ferd-net.de/) | ZUGFeRD 2.5.2 / Factur-X 1.09.2 (4 August 2026) | yes |
| OpenPeppol, Peppol BIS Billing 3.0 | tags of [peppol-bis-invoice-3](https://github.com/OpenPEPPOL/peppol-bis-invoice-3) | 3.0.22 (4 November 2026) | no, no licence (see CIUS) |
| European Commission, code lists | "Genericode files" in the Registry of supporting artefacts (see [Code lists](#code-lists)) | 18.0, effective 15 November 2026 | no, see Code lists |

Last checked on 1 December 2026: CEN, KoSIT and FeRD have published nothing
newer than what is embedded. The stylesheets of the ZIPs of CEN 1.3.17
are those of the master branch of eInvoicing-EN16931 (with UBL-SR-59, added
after the tag), so its unit tests are those of master; FeRD announces a release for the new revision of EN 16931 without a date. The
code lists 18.0 are newer than those of the HTML view (see Code lists).
The master branch of xrechnung-schematron has an unreleased section only.
KoSIT builds the bundle v2026-08-31 with its Schematron 2.6.0 and the rules
of CEN 1.3.16, and downloads the Schematron from its package registry at
projekte.kosit.org; invocheck checks an XRechnung issued from 15 November
2026 with CEN 1.3.17 next to 2.6.0, as it takes the release of CEN by the
issue date for every invoice. The validator of KoSIT may differ there until
KoSIT names 1.3.17 in a bundle.

### How a finding is linked to a value

The invoice view marks every value with the path of its element in
`data-path`, in the same form as the paths of schema errors. A finding is
linked to the value at its location, or to the first value of the element at
its location. A rule about the whole document, such as a total or a code list
rule, which needs the issue date, is linked to the value of the first
business term it is about that occurs exactly once. The terms come from the
attribute `terms` of its messages in the schema; a code list rule (`BT-55`)
is about its own term. Of the errors of the invalid test cases, 223 of 324
are linked.

## Command line

```
invocheck [-lang de|en] [-html out.html] [-json] [-timeout 30s]
          [-cius ID [-force-cius]] [-severity RULE=sev]... [-rules file] file...
```

```bash
invocheck -lang en -html report.html invoice.xml
invocheck -json *.xml > reports.json
```

- It prints the findings of every file. A file is an invoice XML or a PDF
  with the XML embedded (ZUGFeRD, Factur-X). A file named `-` is read from
  standard input.
- `-html` writes the HTML report. With several files it writes one report per
  file, `out-<name>.html`.
- `-json` prints the reports as a JSON array, without HTML.
- `-timeout` stops the check of a file that takes longer, such as a huge
  invoice; that file counts as not checked (exit code 2), the others are
  checked.
- `-cius`, `-force-cius`, `-severity` and `-rules` check with a
  [profile](#profiles): a CIUS by its specification identifier, the
  severity of a rule (`BR-DE-15=warning`, repeatable), rules of your own
  (XSLT or Schematron). Errors of the profile's CIUS or rules give exit
  code 3.
- The exit code is that of the worst file: 2 if a file could not be checked
  (not readable, not XML, not an e-invoice, a PDF without invoice XML,
  timed out) or the arguments are
  wrong, 1 if an invoice does not conform to EN 16931, 3 if it conforms but
  breaks the CIUS it declares (rejection recommended), 0 if every invoice is
  valid.

## Desktop app

- Open invoices (XML, or PDF of ZUGFeRD / Factur-X) with the dialog (⌘O)
  or drag them into the window, also several, one after the other. Each gets a tab with its verdict.
- Switch between German and English (DE/EN, ⌘1/⌘2); the report is checked
  again.
- Save the report as HTML (⌘S) or print it (⌘P), which also saves as PDF.
- The language is kept in `invocheck/config.json` in the configuration
  directory of the user (`~/Library/Application Support` on macOS).
- "Licences" (button, link on the start page, menu Help) lists the licences
  of invocheck, of the rules it embeds and of the Go modules in the app, with
  their texts.

Wails v2 was chosen because the report is HTML anyway: the app shows the same
page the library writes, in the web view of the system, and stays a small Go
program. The app is its own Go module, so that the library does not depend on
Wails.

## Server

`invocheck-server` checks invoices over HTTP for several tenants. It is
built in milestones after [docs/server-design.md](docs/server-design.md);
with all milestones (M1 to M14) done, it does synchronous checks and asynchronous jobs
with polling or with a signed callback, and batches of many invoices
(a ZIP or a form, each file a job, with a summary as JSON, CSV and HTML),
and invoices sent by e-mail to a tenant's mailbox ([E-mail ingestion](#e-mail-ingestion)),
for the tenants of its database,
in one process or on worker processes behind a gateway ([Roles](#roles)),
authenticated by API keys, and keeps every check with its input and
reports in a buffer for a while. Each tenant has a web panel, and the
platform administrators have an admin panel to manage the tenants (both
below); the first administrator and the first owner of a tenant are
created with subcommands. Per tenant, an administrator can switch on
retention: the invoices and reports are archived for a number of days in
a storage provider ([Retention](#retention)). Every check is counted for the statistics of
the admin panel ([Measurements](#measurements)), in this process or at a
separate measurement server. A shared entry point finds the tenant from
the user's e-mail domain or from the API key ([Shared mode](#shared-mode)).

The server is a Go module of its own, `server/`, so that the library does
not depend on what the server needs. A user handbook in German for
operators and tenants, with installation, first steps, the processing
modes, the panels with screenshots, statistics, retention, limits,
metrics and troubleshooting, is [docs/handbuch.md](docs/handbuch.md).

```bash
cd server
go run ./cmd/invocheck-server -config ../deploy/server.example.yaml
go test ./...

# static binary, as in the image
CGO_ENABLED=0 go build -trimpath -o invocheck-server ./cmd/invocheck-server

# Docker, from the root of the repository
docker build -f deploy/Dockerfile -t invocheck-server .
docker volume create invocheck
docker run --rm -v invocheck:/var/lib/invocheck invocheck-server tenant create acme
docker run --rm -v invocheck:/var/lib/invocheck invocheck-server apikey create acme
docker run --rm -p 8080:8080 --read-only --tmpfs /tmp \
  -v invocheck:/var/lib/invocheck invocheck-server
```

`deploy/docker-compose.yml` runs a gateway, two workers and a separate
measurement server (`MEASUREMENT_SECRET` and `WORKERS_SECRET` must be
set, 16 characters or more): the gateway forwards the checks to the
workers, the workers' checks go through their outboxes to the measurement
server; only the gateway is published. All invocheck containers have a
read-only root filesystem, no capabilities and `no-new-privileges`, and
a memory limit with `http.max_uploads` lowered to fit it (3 uploads on the
gateway, 4 on each worker; the default 8 times `max_body` is 512 MiB
before the checks themselves). The
file also runs MinIO (with `minio-init`, which makes the bucket
`invocheck`) and an SFTP server (`atmoz/sftp`), and the gateway reads
`deploy/compose-server.yaml`, which names the storage providers
`default` (fs), `minio` (s3) and `sftp` for [Retention](#retention). Their
credentials are the public example files in `deploy/example-secrets/`;
replace them before the setup holds anything that matters (the README
there says how, including the pinned host key). The SFTP server runs as
root (sshd needs it for its chroot) and is not published.

On Linux without containers, install the `.deb` or `.rpm` of a release
(or the tarball); [docs/install-linux.md](docs/install-linux.md) is the
guide. The packages bring a hardened systemd unit
(`deploy/linux/invocheck-server.service`: system user `invocheck`, state
in `/var/lib/invocheck`, configuration in `/etc/invocheck/server.yaml`,
secrets in `/etc/invocheck/server.env`, logs in the journal), and an
optional socket unit for socket activation. `deploy/linux/package.sh
VERSION ARCH` builds all three locally.
The image is `scratch` with the binary, running as user 65532; its health
check is `invocheck-server -healthcheck http://127.0.0.1:8080/healthz`.

### Configuration

A YAML file (`-config`, or `INVOCHECK_CONFIG`), every key overridable by
an environment variable `INVOCHECK_` plus the key path in upper case
(`http.max_body` is `INVOCHECK_HTTP_MAX_BODY`; lists are comma separated:
`INVOCHECK_HTTP_TRUST_PROXY=10.0.0.0/8,192.168.0.0/16`). The environment wins over the file, the
file over the defaults. String values in the file may refer to the
environment as `${NAME}`. `-print-config` prints the effective
configuration, with secrets masked. Unknown keys in the file are errors;
a variable starting with `INVOCHECK_` that is no key (a typo such as
`INVOCHECK_DATABASE_DNS`) is ignored, and the server warns of it at its
start (log) or on stderr for a command, unless the file refers to it as
`${NAME}` or it is one of the variables the programs, the examples of
[docs/api.md](docs/api.md) and the tests use (`INVOCHECK_CONFIG`,
`INVOCHECK_LOADTEST_KEY`, `INVOCHECK_KEY`, `INVOCHECK_STDNUM_VAT`,
`INVOCHECK_TEST_*`).
[deploy/server.example.yaml](deploy/server.example.yaml) lists all keys
with their defaults; the main ones:

| Key | Default | Meaning |
|---|---|---|
| `http.listen` | `:8080` | Address of the listener |
| `http.max_body` | `64MiB` | Largest request; larger is 413. Also the largest invoice |
| `http.max_nodes` | `1000000` | Most nodes (elements, attributes, texts) of an invoice; more is a fatal finding of the input. A check holds the invoice as a tree, about 250 bytes per node of an empty element and up to about 1 KB per node of a real invoice while its rules run, so this bounds the memory of one check, which `max_body` does not (64 MiB of empty elements are 16 million nodes); an invoice line with all its details has about 200 nodes. 0 is the library's 4,000,000, negative no limit |
| `http.sync_timeout` | `60s` | A synchronous check that takes longer, waiting included, is 503 |
| `http.read_header_timeout`, `read_timeout`, `write_timeout`, `idle_timeout` | 10s, 60s, 180s, 120s | Timeouts of the HTTP server; `write_timeout` must be longer than `sync_timeout` (on a worker, than `workers.check_timeout`), since the answer of a check is written after it |
| `http.shutdown_timeout` | `70s` | On SIGTERM or SIGINT, how long checks in flight may finish |
| `http.trust_proxy` | none | CIDRs of reverse proxies whose `X-Forwarded-Host` (the tenant in subdomain mode; of several values the last) and `X-Forwarded-For` (the client address of the login limits, sessions and the log) are believed (a client in such a network that reaches the server directly may set them at will: list the proxies, not more); an IPv4-mapped network (`::ffff:10.0.0.0/104`) is its IPv4 network and needs at least 96 bits; a CIDR the server would not parse (`10.0.0.0/08`) is refused at the start |
| `http.max_uploads` | `8` | Most requests with a large body (over 64 KiB or of unknown length: invoices) served at once; beyond, 503 `busy` with `Retry-After` at once. Shared by the API and the panel's upload, and taken only after the API key or the session is checked (on a worker, after the workers' secret); on a gateway or all-in-one, one tenant holds at most all but a quarter of them (at least one left to the others; 6 of 8, 1 of 2), so its slow uploads cannot leave the other tenants with 503 `busy`; the login forms read at most 64 KiB. Bounds the memory of the bodies to about `max_uploads` × `max_body`; 0 is off |
| `http.rate_per_key` | `0` (off) | Most API requests per minute and API key, with a burst of as many; beyond, 429 `rate_limited` with `Retry-After`. Counted in each process; on PostgreSQL also across the gateways (a counter a minute in the database) |
| `http.insecure_cookies` | `false` | Panel cookies without `Secure` and without the `__Host-` prefix, for development over plain HTTP only (the log warns on start) |
| `http.public_url` | | `https://invocheck.example.com`: the origin browsers use; the OIDC redirect URI is built from it (subdomain mode: its scheme and port). Empty: https (http with insecure cookies) and the request's host. Set it behind a reverse proxy. A default port (`:443`) is left out; plain `http://` needs `http.insecure_cookies` unless browsers reach localhost |
| `tenancy.addressing` | `path` | `path`: `/{tenant}/api/...`; `subdomain`: `{tenant}.{base_domain}/api/...` |
| `tenancy.base_domain` | | Required with `subdomain`: a host name only (`invocheck.example.com`), without scheme, port or path; a port of the links goes into `http.public_url` |
| `jobs.workers` | `0` | Checks at once; more wait for a free slot. `0`: the CPUs the process may use (`GOMAXPROCS`, which follows a container's CPU limit), at least 2 and at most 4: a check is bound by the CPU, so fewer slots leave CPUs idle under load (see [Load test](#load-test)); raise it on a larger machine together with the memory limit |
| `jobs.queue` | `1000` | Asynchronous jobs waiting; beyond it `POST /jobs` is 429 |
| `jobs.tenant_queue` | `0` (= `jobs.queue`) | Of those, the most of one tenant, so one tenant cannot fill the queue for all; beyond it `POST /jobs` is 429 `tenant_queue_full` |
| `tenant_limits.concurrent`, `.per_minute`, `.max_upload`, `.daily_quota` | `0` (none) | Defaults of the [tenant limits](#tenant-limits-and-fair-scheduling) for each limit a tenant has not set itself; the bounds of the admin form apply (at most 10000 checks at once, 1000000 requests a minute and 1000000000 checks a day, uploads at least 1KiB) |
| `jobs.batch_max_files` | `500` | Files of one batch (`POST /batches`, a ZIP or a form); `0` turns batches off. A batch must fit into the queue whole |
| `jobs.batch_max_bytes` | `512MiB` | All files of a batch together, uncompressed; each file and the upload itself are bounded by `http.max_body` |
| `jobs.check_timeout` | `120s` | An asynchronous check that takes longer fails |
| `jobs.no_worker_wait` | `10m` | How long after its submission an asynchronous job waits for a healthy worker (gateway) before it fails; tried again every 5 s meanwhile. 0 fails at once |
| `jobs.max_attempts` | `3` | Starts of a job (a restart re-queues the jobs that were running; a check whose workers broke the connection counts too, as does a start whose input could not be read from, or report not stored in, a buffer provider out of reach) before it fails |
| `buffer.ttl` | `24h` | How long a finished job, its input and its reports are kept; per tenant with `tenant set-buffer-ttl`; at most `buffer.max_ttl` |
| `buffer.sweep` | `5m` | Interval of the sweeper that removes expired jobs (and, every six hours, files without their job) |
| `buffer.keep_expired` | `168h` | How long an expired job still answers 410 (then 404) |
| `buffer.max_ttl` | `720h` | The longest buffer TTL a tenant's owner may set in the panel; lowered later, it also shortens the TTLs owners chose before; the admin panel can set a lower cap per tenant |
| `buffer.provider` | none | Where the jobs' inputs and reports are kept: without a `type`, in `data_dir/buffer`; otherwise a provider with the fields of a `blob.providers` entry (`type: s3`, `endpoint`, `bucket`, `prefix`, ...; `sftp`; `fs` with `root`), which several gateways share. It must be a place of its own, apart from every provider of `blob.providers` (the start refuses an overlap). With `blob.encryption` on, its files are sealed with the tenant's data key like archives (those in `data_dir/buffer` stay in the clear). Environment: `INVOCHECK_BUFFER_PROVIDER_TYPE`, `..._ENDPOINT`, `..._BUCKET`, ... |
| `callback.schedule` | `30s,2m,10m,30m,2h,6h,12h,24h` | Waits before the retries of a callback: one attempt at once, one after each wait (9 in all), then `failed` |
| `callback.timeout` | `10s` | One callback attempt, connecting included |
| `callback.concurrency` | `4` | Callback attempts at once; while other tenants' callbacks wait, one tenant gets half of them (at least one) |
| `callback.allow_private` | `false` | Allow callback hosts with loopback, private, link-local or other non-public addresses |
| `callback.allow_networks` | none | CIDRs a callback may reach although they are not public (a receiver in the internal network), without `callback.allow_private` opening every private address |
| `callback.deny_networks` | none | CIDRs a callback never reaches, also with `callback.allow_private` or `callback.allow_networks` (for example the server's own public addresses) |
| `callback.allow_insecure` | `false` | Allow `http://` callback URLs |
| `database.driver` | `sqlite` | The main database (tenants, users, sessions, keys, jobs, archives, audit): `sqlite` is `data_dir/main.db`; `postgres` is a PostgreSQL server (13 or later) at `database.dsn`, its schema created and migrated at the start like SQLite's. The measurement database has a setting of its own (`measurement.database`); the outbox stays an SQLite file. On PostgreSQL `db backup` and `db restore` of the main database refuse: use `pg_dump` or point-in-time recovery. The job queue and the rate limits are shared on PostgreSQL; several gateways on one PostgreSQL share a job buffer in `buffer.provider`; the limit of checks at once per tenant is counted across them too |
| `database.dsn`, `database.dsn_file` | | With `postgres`: the connection string, `postgres://user:password@host:5432/invocheck?sslmode=verify-full` or `key=value` pairs (masked by `-print-config`) |
| `role` | `all-in-one` | `all-in-one`, `gateway`, `worker` or `measurement`, see [Roles](#roles) |
| `workers.remote` | none | Gateway: base URLs of the workers (`http://worker1:8081`; comma separated in the environment) |
| `workers.local` | `false` | Gateway: also check in this process (with `jobs.workers` slots), next to the remote workers |
| `workers.shared_secret` | | Bearer secret between gateway and workers, at least 16 characters; required by the worker role and a gateway with remote workers |
| `workers.listen` | `:8081` | Address of the worker role |
| `workers.slots` | `0` | Worker role: checks at once; more wait for a free slot. `0`: as `jobs.workers` |
| `workers.health_interval` | `5s` | Gateway: how often each worker's health is polled; three failures in a row mark it down, one success up |
| `workers.attempts` | `3` | Gateway: workers a check is tried on when a worker cannot be reached or answers 502/503 |
| `workers.check_timeout` | `120s` | Gateway: one check on a remote worker; a check that runs out of it fails and is not retried |
| `measurement.url` | | Empty: checks are counted in `data_dir/measure.db` of this process; else the base URL of the measurement server they are sent to (a path prefix is allowed; a query, a fragment or user information is refused, as the API paths are appended to it) |
| `measurement.shared_secret` | | Bearer secret of the measurement API, at least 16 characters; required by the measurement role and with `measurement.url` |
| `measurement.listen` | `:8082` | Address of the measurement role |
| `measurement.batch_size` | `500` | The outbox closes a batch at this many events (1 to 10000) |
| `measurement.batch_interval` | `10s` | ... or this long after its first event |
| `measurement.max_age` | `168h` | An undelivered batch older than this is dropped with a warning |
| `measurement.max_events` | `1000000` | Cap of the outbox; beyond, the oldest batches are dropped |
| `measurement.keep_events` | `2160h` | How long `measure.db` keeps the event of each check and each batch id (hourly pruning); the statistics and the distinct documents stay for good, so a key seen again later still counts once. 0 keeps the events for good; else at least `max_age` plus 24h, so a resent batch is still known (set it so on the measurement server too, above the workers' `max_age`) |
| `measurement.database.driver` | `sqlite` | The measurement database (of the measurement role, and of a process without `measurement.url`): `sqlite` is `data_dir/measure.db`; `postgres` is a PostgreSQL database at `measurement.database.dsn` (or `dsn_file`), its tables created at the start. Several measurement servers may share it behind a balancer: a batch counts once whichever server gets it. Give it a database or a `search_path` of its own, apart from the main database. `db backup -db measure` refuses on PostgreSQL: use `pg_dump` |
| `mail.enabled` | `true` | Offer the [e-mail ingestion](#e-mail-ingestion) (the E-mail page of the tenant panel) and poll the configured mailboxes |
| `mail.tick` | `15s` | How often due mailboxes are looked for |
| `mail.min_interval` | `1m` | The shortest poll interval a tenant may set |
| `mail.timeout` | `60s` | One connection to an IMAP or SMTP server |
| `mail.max_message` | `25MiB` | The largest mail taken; a larger one is moved and answered as not checked (a server that sends more than it announced ends the poll) |
| `mail.max_files` | `20` | Invoices taken from one mail; the others are listed as not checked |
| `mail.max_mails` | `50` | Mails taken from a mailbox in one poll; the rest at the next |
| `mail.allow_private` | `false` | Allow mail servers on loopback, private, link-local or other non-public addresses (checked after DNS); `mail.allow_networks` / `mail.deny_networks` allow or deny networks one by one, as for callbacks |
| `mail.allow_insecure` | `false` | Allow connections without TLS (development only) |
| `mail.oauth.microsoft`, `mail.oauth.google` | | The operator's OAuth2 application at Microsoft 365 or Google: `client_id`, `client_secret` (or `client_secret_file`), for Microsoft `tenant` (`common` by default; `organizations` or a directory), and `auth_url` / `token_url` to replace the endpoints (another cloud). Owners then [connect a mailbox by signing in](#connecting-a-mailbox-by-signing-in) |
| `notify.smtp_host`, `.smtp_port`, `.security` | none, `587`, `starttls` | The platform's SMTP server for the [e-mail notifications](#e-mail-notifications); empty host: no notifications. `security`: `starttls`, `tls` (port 465) or `plain` (no TLS: a relay on the same host) |
| `notify.username`, `.password`, `.password_file` | | SMTP login (PLAIN), used if the server offers AUTH |
| `notify.from` | | Sender address of the notifications (required with a host) |
| `notify.interval` | `15m` | How often the events are looked for (at least `1m`) |
| `notify.key_warning` | `168h` | How long before its expiry an API key is notified |
| `notify.panel_url` | | Address of a tenant's panel with `{tenant}` for its slug (`https://invocheck.example.com/{tenant}/panel/`), for a link in each mail; empty: no link |
| `notify.timeout` | `30s` | One connection to the SMTP server |
| `oidc.allow_private` | `false` | Allow OIDC providers on loopback, private, link-local or other non-public addresses (an IdP in the internal network) |
| `oidc.allow_insecure` | `false` | Allow `http://` issuers (development only) |
| `oidc.timeout` | `10s` | One request to an OIDC provider |
| `blob.default`, `blob.providers` | `default`, one `fs` provider in `data_dir/archive` | Storage providers of the archive, by name; see [Retention](#retention) |
| `log.level`, `log.format` | `info`, `json` | Structured log, one line per request |
| `metrics.listen` | | Address of the metrics listener (`:9100`), `GET /metrics` in the Prometheus text format; empty is off. See [Metrics](#metrics) |
| `metrics.token`, `metrics.token_file` | | Bearer token a scrape must send, at least 16 characters; without one, anyone who reaches the listener may scrape (the start logs a warning) |
| `metrics.max_tenants` | `100` | Tenants with a label value of their own in the request metrics; the others share `_other` |
| `data_dir` | `/var/lib/invocheck` | The database `main.db` (tenants, users, API keys, jobs), the measurement database `measure.db`, the measurement outbox `outbox.db`, the buffer `buffer/{tenant}/{job}/` and the default archive `archive/`; created with mode 0700 |

A tenant slug is a DNS label (lower case letters, digits, hyphens); the
names `admin`, `shared`, `healthz`, `readyz`, `internal`, `measure` and
`static` are reserved. The log has one line per request with request id, method, path,
status, bytes, duration, tenant, job id, mode and verdict; never bodies,
queries or headers.

### Roles

One binary, the role chosen by `role` (`INVOCHECK_ROLE`):

| Role | Listens on | Serves | Keeps |
|---|---|---|---|
| `all-in-one` | `http.listen` (`:8080`) | API, panels, `/healthz`, `/readyz`; checks in this process | `main.db`, the buffer, the archive, `measure.db` (or an outbox with `measurement.url`) |
| `gateway` | `http.listen` (`:8080`) | the same; checks on the workers of `workers.remote` (and in this process with `workers.local`) | `main.db`, the buffer, the archive, an outbox |
| `worker` | `workers.listen` (`:8081`) | `/healthz` and the internal API below; nothing else | an outbox (`outbox.db`), nothing of the tenants |
| `measurement` | `measurement.listen` (`:8082`) | `/healthz` and the measurement API ([Measurements](#measurements)) | `measure.db` |

The gateway polls `GET /internal/v1/healthz` of every worker each
`workers.health_interval`; three failures in a row mark a worker down,
one success up (the local worker is always up). A check goes to the
healthy worker with the fewest checks in flight, ties in turn. If the
worker cannot be reached, the connection breaks (also in the middle of
its answer), or it answers 502 or 503, the check is tried on the next one, up to `workers.attempts` workers (such
a failure counts towards marking the worker down, except 503 `busy` of a
worker at its `http.max_uploads`); a
check that runs out of `workers.check_timeout` fails and is not retried,
so one bad invoice cannot occupy every worker. `/healthz` of the gateway
answers 200 while its database does; `/readyz` needs a healthy worker as
well (503 otherwise), for the readiness probe of an orchestrator or the
health check of a TLS proxy in front.
With no healthy worker a synchronous check answers 503 `no_worker`; an
asynchronous job stays `queued` and is tried again every 5 s until a
worker is back, for at most `jobs.no_worker_wait` (10 min) after its
submission; then it fails. If the workers it was sent to broke the
connection after taking it (the invoice may be what made them fail),
that start counts towards `jobs.max_attempts`, so such an invoice is
given up after three tries instead of being sent to the workers every
5 s.

Internal API of a worker, every request with `Authorization: Bearer
<workers.shared_secret>` (401 otherwise):

| Request | What |
|---|---|
| `POST /internal/v1/check` | The invoice as body; headers `X-Invocheck-Tenant` (tenant id), `X-Invocheck-Mode` (`sync`, `poll`, `callback`), `X-Invocheck-Lang` (`de`, `en`), `X-Invocheck-HTML` (`1`, `0`), `X-Invocheck-Check` (the id of the check, so its measurement counts once). Answer: `{"report": {...}, "html": "<base64>", "key": {"countable", "hash"}}` |
| `GET /internal/v1/healthz` | 200 `{"status", "in_flight", "slots"}` |
| `GET /internal/v1/stats` | `{"in_flight", "slots", "checks", "errors", "started"}` |

The worker counts every check with the tenant and mode of the headers
in its outbox and sends the batches to `measurement.url`, which the
worker role requires; a gateway with remote workers requires it too and
takes the admin panel's statistics from there. Network layout: publish
only the gateway (behind TLS); put workers and the measurement server on
an internal network that only the gateway (and the workers, for the
measurement server) can reach. The worker secret and the measurement
secret are different secrets; give them as `${ENV}` references or
environment variables, never in the image.

### Tenants, users and API keys

Tenants, users and API keys live in the SQLite database `main.db` in
`data_dir` (pure Go, WAL mode; the schema is migrated on start). Besides the
panels, the subcommands manage them; they take the same `-config`
and environment as the server and can run while it runs:

```bash
S="invocheck-server -config /etc/invocheck/server.yaml"
$S tenant create -name "Acme GmbH" acme   # slug acme: /acme/api/... or acme.{base_domain}
$S tenant list
$S tenant disable acme                    # every request of acme is 404 until enable; its panel sessions end
$S tenant enable acme
$S tenant set-buffer-ttl acme 72h          # keep acme's jobs 3 days (0: buffer.ttl; at least 1m; longer than buffer.max_ttl or the tenant's cap is refused)
$S tenant set-callback-secret acme        # prints a new callback secret once (-stdin, -clear)
$S tenant set-callback-hosts acme hooks.acme.example,.erp.acme.example   # callbacks only there
$S tenant set-limits -concurrent 4 -per-minute 600 -max-upload 10MiB -daily-quota 5000 acme   # replaces all limits; one left out: the default of tenant_limits, else none
$S admin create-admin root@example.com    # platform administrator (for the admin panel)
$S user create -role owner acme ann@example.com
$S user reset-2fa acme ann@example.com    # two-factor login off, sessions ended (device and recovery codes lost; -: an administrator)
printf '%s\n' "$PASSWORD" | $S user create -password-stdin -role member acme bob@example.com
$S apikey create -name ci -expires 8760h acme   # prints the key once
$S apikey list acme
$S apikey revoke acme 3
$S audit list -tenant acme -action login   # the audit log (-tenant -: the platform's entries)
$S tenant export acme /srv/acme.zip       # all data of acme as a ZIP file (GDPR)
$S tenant delete -confirm acme acme       # acme and all its data, for good
$S db backup /srv/backup/main-$(date +%F).db   # online, while the server runs
$S db restore -yes /srv/backup/main-2026-11-24.db   # server stopped
$S db copy               # main.db into the empty PostgreSQL of database.dsn
                         # (-db measure: measure.db; see Moving from SQLite to PostgreSQL)
$S retention reconcile   # records the archives made after the backup
                         # (-grace 0s while the server is still stopped)
$S keys generate         # a new master key for blob.encryption (printed once)
$S keys status           # master keys, data keys, encrypted archives per tenant
$S keys rotate           # rewraps the data keys with the active master key (-data-keys: new ones too)
$S notify test ops@example.com   # a test mail by the SMTP server of notify
$S notify pending        # each tenant's events of the e-mail notifications, sent or not yet
$S retention encrypt     # encrypts the archives written before encryption was on
```

With the systemd unit, run them as the service's user so that the
database keeps its owner (`sudo -u invocheck invocheck-server -config
/etc/invocheck/server.yaml tenant list`; docs/install-linux.md); with
Docker, run them in a container on the same volume. Without `-password-stdin` a random password is
generated and printed once. E-mail addresses are stored in lower case
without surrounding spaces, as the logins look them up; one without `@` or
longer than 254 bytes is refused, as in the panels. Passwords are stored as argon2id hashes (64 MiB, 3 passes,
parallelism 2) in the PHC format; a hash with older parameters is replaced
on the next successful login. At most four hashes are computed at once,
so a burst of logins waits instead of taking 64 MiB each.

An API key looks like `ick_k3x9q0ab_` plus 32 random letters and digits;
the middle part is the tenant's key prefix (shown by `tenant list`). The
key is printed once on creation and only its SHA-256 is stored, so a lost
key cannot be shown again: revoke it and create a new one. Keys can expire
(`-expires`) and be revoked; the time of last use is kept (to the minute).

### Tenant panel

Every tenant has a web panel at `/{tenant}/panel/` (subdomain mode:
`{tenant}.{base_domain}/panel/`). Users log in with their e-mail address
and password, or with single sign-on at the tenant's OIDC provider (see
below); create the first owner with `user create -role owner`.
Pages:

| Page | Who | What |
|---|---|---|
| Overview | everyone | buffered checks by state and verdict (each count links to the checks filtered to it); with a configured measurement a chart of the tenant's checks of the last 14 days (new documents, duplicates, not countable); the last ten checks; the tenant's [limits](#tenant-limits-and-fair-scheduling) and its usage (checks running and waiting, checks today, requests left this minute, largest upload); a note with the number of callbacks that failed for good, linked to the Callbacks page; the three [sellers](#sellers) with the most invalid or rejected invoices |
| Check an invoice | everyone | upload an XML invoice; it is checked at once (as a sync job) and its page shows the HTML report |
| Checks | everyone | the buffer with paging, a search by invoice number, seller, buyer or file name, and filters by mode, state, verdict, [repeats](#repeated-invoices) and origin (API or panel, e-mail, submission link; the next page keeps them); each row shows the invoice's number, seller and amount due, a repeat a link to the first check of its invoice; the filtered list as a CSV file (at most 10,000 checks, newest first, with the invoice's facts): each check's facts with those of the invoice (number, date, type, seller, buyer, amount due), download of the invoice and the JSON report, the HTML report shown in the page, [share links](#share-links) of the report, [mailing the report](#report-mails) to the supplier, delete |
| Sellers | everyone | the [sellers](#sellers) of the checked invoices in the buffer with their checks by verdict, the share of invalid or rejected ones and the rules they broke most, the worst first (or by checks, newest check, name); a search by name; each seller links to its checks (all, invalid, rejected); the list as a CSV file; each seller's [contact](#seller-contacts) and the list of contacts (set, edit, delete, import from and export to a CSV file; the report-mail fields only with `notify.*`) |
| Archive | everyone | whether retention is on and for how many days; the archived checks with paging (archived, file, mode, verdict, size, expiry) and the download of each archived file through the panel (see [Retention](#retention)) |
| Statistics | everyone | the tenant's own statistics, as on the admin's page with the tenant fixed: checks, countable, not countable, new documents and duplicates by processing mode, charts over time, details and CSV export (see [Measurements](#measurements)); only with a configured measurement |
| Account | everyone | the user's own [two-factor login](#two-factor-login) (set up, new recovery codes, turn off), a daily reminder of its open checks (users of a tenant, with notifications configured; see "Reminder of open checks") (of its own, or also of the open invalid or rejected checks assigned to nobody) and password (the current one, then the new one twice; the user's other sessions end); for a user who logs in with single sign-on only, a note that its provider manages both. The e-mail address in the header links to it; the admin panel has the same page for administrators |
| API | everyone | the reference of the API, rendered on the server from the OpenAPI description: the tenant's base URL, the link to `/openapi.yaml`, authentication, every operation with its parameters, body and responses, and the callback with its signature and retries |
| Users | owners | add users (owner or member; a password is generated and shown once if none is given), disable (the user's sessions end; not oneself) and enable, set a new random password (shown once; the user's sessions end); how each logs in (password, single sign-on, two-factor), reset a user's two-factor login (the user's sessions end; it logs in with the password and sets it up again), hand over a user's work (each row counts its open checks, linked to their list, and the sellers it is responsible for; "Hand over" gives the open, not handled checks and the sellers to another enabled user, assigned now and mailed to that user in one mail, or to nobody; handled checks keep their assignee; each check's history shows the change; "and disable the user" does both in one step for someone who leaves; disabling a user with work says so, its work stays until handed over), and unlink a single sign-on account (the user's sessions end; the next single sign-on login with the address links it anew, so to keep out an account taken over, disable the user). A disable, a new password, an unlink, a new user (and on the other pages a new API key, callback secret or single sign-on settings) is refused as logged out when the owner's own session ended meanwhile, so two owners changing each other at once leave one who can log in, and an owner disabled while its request ran keeps no way in |
| Submission links | owners | [submission links](#submission-links) for suppliers: create (for whom, valid for 1 to 730 days, 90 by default; the link is shown once; with the platform's SMTP server an address to forward the valid invoices to), the list with uploads, the last upload and the forward address (changed in place), delete; only where share links are on |
| API keys | owners | create a key (with an optional validity in days; shown once), revoke |
| Callbacks | everyone | the tenant's callback deliveries of jobs and batches, newest first, filtered by state (failed, being delivered, delivered), with attempts and the last attempt's time, HTTP status and error; a delivery that has ended is delivered again with its button (a full schedule of retries; while the check is in the buffer; audit log `callback.redeliver`). The page of a callback job or batch shows its callback the same way, with the same button. A form sends a signed test delivery to a URL and shows the receiver's answer and what was sent (audit log `callback.test`) |
| Callback secret | owners | whether one is set; generate a new one (shown once; it replaces the old one at once) |
| E-mail | owners | the [e-mail ingestion](#e-mail-ingestion): the IMAP mailbox (server, port, TLS or STARTTLS, user, password or OAuth2 token, folder, folder of done mails, poll interval) and the answers (nobody, the sender or a fixed address; SMTP server, user, password, sender address); with `mail.oauth`, connect the mailbox by signing in at Microsoft 365 or Google; the last poll and its error, and the recent mails with their checks and answers; only with `mail.enabled` |
| OIDC login | owners | the redirect URI to register; on/off, issuer, client ID and secret (write only), scopes, e-mail/name/groups claims, allowed groups, auto provisioning (only if an administrator allows OIDC for the tenant) |
| Settings | owners | default report language; buffer TTL (`48h`, `7d`; empty is `buffer.ttl`; at most `buffer.max_ttl`); require [two-factor login](#two-factor-login) of every user with a password; who gets the [e-mail notifications](#e-mail-notifications) (the owners, up to ten addresses, or nobody) and a test mail to them; the weekly summary on or off, and last week's sent at once |
| Audit log | owners | the tenant's [audit log](#audit-log-backup-and-tenant-data), newest first, filtered by action |
| Data export | owners | all data of the tenant as a ZIP file, as the administrators' export (see [Audit log, backup and tenant data](#audit-log-backup-and-tenant-data)); in the navigation only when the retention service runs, which the export needs |

The panel is German or English: the first of the two in the browser's
`Accept-Language`, else the tenant's default language. It is server
rendered (`html/template`, templates and one stylesheet embedded in the
binary, no JavaScript; the charts are inline SVG).

Security: the session cookie is `__Host-invocheck_session` (`Secure`,
`HttpOnly`, `SameSite=Lax`, `Path=/`), a 256-bit random value of which
only the SHA-256 is stored; a session ends after 12 hours idle or 7 days,
on logout, and when the user is disabled or gets a new password (an
owner who sets their own keeps only the session that set it). A
session belongs to one tenant and counts as logged out on any other
tenant's prefix. Every form carries a synchroniser CSRF token (the login
form a double-submit token in the cookie `__Host-invocheck_login`), and
every POST without the right token is 403. Logins are limited to 5
attempts per user (one more per minute) and 20 per client address (one
more every 6 seconds); beyond that the answer is 429. An attempt refused
for its address does not count against the user it names. Pages are sent with
`Content-Security-Policy: default-src 'self'; frame-ancestors 'none'`
(and more), `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`,
`Referrer-Policy: same-origin` and `Cache-Control: no-store`. The HTML
report, which uses inline styles, is served on its own URL with a
`sandbox` policy that allows only inline styles and data images, and
shown in a sandboxed frame.

#### Two-factor login

A user who logs in with a password, administrators too, can turn on a
second factor on its Account page: a time-based one-time password (TOTP,
RFC 6238: SHA-1, six digits, 30 seconds), as authenticator apps such as
FreeOTP, Aegis, Google or Microsoft Authenticator make them. The page
shows the key as a QR code to scan (inline SVG, drawn on the server by
`server/qr`: byte mode, level M or L, versions 1 to 10; a URI beyond
271 bytes, from a very long e-mail address, gets none), grouped for
typing, and as an `otpauth://` link for the device with the app; the first code the app shows turns it on and the
page shows ten recovery codes once (`xxxxx-xxxxx`, stored as SHA-256).
Turning it on ends the user's other sessions.

With it on, a right password gives no session but a pending login (the
cookie `__Host-invocheck_mfa`, 5 minutes, its SHA-256 on the user's row,
a newer login replaces it), and the login asks for a code: one of the
app (one step either way of the server's clock; each step's code is
accepted once) or a recovery code (used up). The attempts at the code
count against the user's login limit, which is reset only when the code
is right, so the password does not buy new tries. The audit log records
`login` with `password+totp` or `password+recovery code`, and a wrong
code as `login.failed` with `totp`. New recovery codes and turning it
off take a current code. Who lost the device and the codes is reset by
an owner (Users) or, for an owner or administrator, by `user reset-2fa`.
An owner can require it of the tenant's users (Settings): a user with a
password and no second factor, already logged in or not, then reaches
only its Account page (and logout) until it has set one up, and cannot
turn it off. Single sign-on logins do not ask for it: the identity
provider has its own (a user with a password is held at the Account page
however it logged in). The key is stored in `main.db` as it is (like the rest of
`main.db`, not encrypted by invocheck).

#### OIDC login

A tenant can log its users in with its own OpenID Connect provider
(Keycloak, Entra ID, Okta, Authentik, Google, ...). The server uses the
authorization code flow with PKCE (S256), a state and a nonce; they live
in the cookie `__Host-invocheck_oidc` for 10 minutes and are used once.
Setup:

1. An administrator ticks "OIDC allowed" on the tenant's page in the
   admin panel.
2. At the provider, register a confidential web client with the redirect
   URI the tenant panel's OIDC page shows:
   `{public_url}/{tenant}/panel/oidc/callback` in path mode,
   `https://{tenant}.{base_domain}/panel/oidc/callback` in subdomain mode.
   Grant type authorization code; PKCE S256 allowed; scopes `openid
   email profile` (add the scope that carries groups, if you restrict by
   group).
3. An owner opens OIDC login in the tenant panel and enters the issuer
   URL (the URL before `/.well-known/openid-configuration`, e.g.
   `https://idp.example.com/realms/acme`), the client ID and secret,
   turns it on and saves; the page reports at once if the discovery
   document cannot be read.

The login page then shows "Log in with single sign-on". The ID token is
verified (signature against the provider's keys, issuer, audience,
expiry, nonce); it must carry an e-mail address in the e-mail claim
(default `email`), and if it has `email_verified`, that must be true. The
user is found by the token's subject, else by the e-mail address (and
then linked to the subject; an address linked to another subject is
refused); a disabled user is refused. Saving another issuer or client id
removes all links of the tenant's users, since a subject is only unique
at its issuer (and differs per client where the provider issues pairwise
subjects); each user is linked again at the next login with a verified
address. A login that was under way during such a change (it started at
the old issuer) is refused: it neither links nor finds a user. With auto provisioning an unknown
address becomes a member without a password; without it, an owner adds
users first. With allowed groups, the groups claim (a list or one string)
must name one of them. Discovery is cached per tenant for an hour and
fetched again after a failed login; if the provider cannot be reached,
the login page says so and the password login still works. An
administrator can turn password login off; the login page then shows
only the single sign-on button. Requests to providers are refused for
non-public addresses unless `oidc.allow_private` (checked on every
connection, after DNS), and issuers must be https unless
`oidc.allow_insecure`. The client secret is stored in `main.db` (like the
callback secret), never shown again and never logged; codes and tokens
are not logged either. Changing the issuer asks for the client secret
again (or to clear it): the stored secret is only sent to the issuer it
was entered for.

#### E-mail ingestion

An owner can let the server take invoices from a mailbox: on the panel's
E-mail page, give the IMAP server (TLS on 993 or STARTTLS on 143), the
login (a password, or OAuth2 with XOAUTH2: an access token, or a refresh
token with the provider's token URL, client ID and secret), the folder to
read (`INBOX`) and the folder of done mails (`invocheck-done`, created if
it is missing), and the poll interval. Every poll takes the mails of the
folder (at most `mail.max_mails`), checks every attachment named `*.xml`
or `*.pdf` (or of an XML or PDF type) as a job of its own, and moves the
mail to the folder of done mails. The jobs are ordinary jobs (on the
Checks page, in the queue's fairness and limits, each counted against
the daily quota) and are counted in the statistics as the processing
mode "e-mail". A mail is remembered by a hash of its `Message-ID` (else
of its content), so a mail that could not be moved is not checked again;
when the queue or the daily quota has no room, the mail waits in the
folder for the next poll.

With answers on, once every check of a mail has ended the server sends
the sender (its `Reply-To`, else `From`) or a fixed address a mail with a
line per invoice (verdict, format, check id), the attachments that were
not checked, and the HTML report of each invoice attached. The SMTP
server defaults to the IMAP server with the same login; give its own
user and password if it needs others. A mail that is itself automatic
(`Auto-Submitted`, `List-Id`, `Precedence: bulk`, a delivery report or
bounce) or that came from the
answers' own address is not answered, and the answers carry
`Auto-Submitted: auto-replied`, so two robots do not answer each other.
Answers to a fixed address are sent for automatic mails too, but never
for answers, bounces or mails from the answers' own address, so an
answer that comes back to the mailbox is not answered again.
An answer is tried up to five times, at each poll.

With forwarding on, the server also sends the invoices of each mail, as
they came, to an address of the tenant once their checks have ended,
such as the inbox of its accounts payable or ERP system: the valid
invoices only, or every checked invoice with its HTML report. The
forward names the original sender and subject with a line per invoice
(verdict, check id, attached or not), has `Reply-To` the original sender
and `Auto-Submitted: auto-generated`. A mail with no invoice to forward
is recorded as skipped; answers, bounces and mails from the answers' own
address are not forwarded (automatic mails, such as an ERP's, are), and
the forward address may not be the mailbox's own. With "valid
invoices", an invoice file that was forwarded before (the same bytes,
by an earlier mail or as another attachment) is not forwarded again,
and its line says so; a [repeat](#repeated-invoices) with other content
(a correction under the same number) and one received while forwarding
was off or failing are forwarded, marked as a repeat. With "every
checked invoice" all are, repeats marked. A forward is
tried up to five times; the recent mails on the E-mail page show its
state.

The passwords, tokens and client secrets are written only (never shown
again) and stored sealed with the tenant's data key when
[`blob.encryption`](#encryption-at-rest) is on, else in `main.db` like the
OIDC client secret. Changing the server asks for its secret again: a
stored secret is only sent to the server it was entered for. Mail servers
must have public addresses unless `mail.allow_private` (checked after
DNS on every connection; the OAuth2 token URL too, through no proxy and
without redirects), and must use TLS unless `mail.allow_insecure`.
With several gateways on PostgreSQL one of them polls (the lease
`mail.poll`). Workers and measurement servers older than the e-mail
ingestion refuse the mode `mail`: update them before the gateways.
A refresh token the provider rotates when it is used is stored in
place of the old one (Microsoft's expire after 90 days otherwise).

##### Connecting a mailbox by signing in

Microsoft 365 and Gmail take no passwords over IMAP. With `mail.oauth`
configured, the E-mail page shows "Connect with Microsoft 365" and
"Connect with Google": the owner signs in at the provider and grants
access to the mailbox, and the server keeps the refresh token (sealed as
above), sets the IMAP and SMTP servers of the provider
(`outlook.office365.com` and `smtp.office365.com`, `imap.gmail.com` and
`smtp.gmail.com`) and the signed-in address as user name. The folders,
the interval, the answers and whether the ingestion is on stay as they
were (a sender address set for another mailbox goes, and a forward to
the connected mailbox's own address is turned off); a new mailbox
starts off, to be checked and turned on. To use a
shared mailbox, change the user name to its address after connecting.
The tokens are fetched with the operator's application from the
configuration (not with a client of the tenant), so a changed client
secret applies to every connected mailbox; a mailbox whose provider is
removed from the configuration fails its polls until it is connected
again or set up by hand.

Register one application per provider, with one redirect URI for all
tenants: the shared entry point's `/mail/oauth`, that is
`https://invocheck.example.com/shared/mail/oauth` in path mode
(`http.public_url` plus `/shared/mail/oauth`; set `http.public_url`) and
`https://example.com/mail/oauth` (the base domain) in subdomain mode;
the start logs it. Microsoft (Entra ID, app registration, "Web"
platform): the delegated permissions `IMAP.AccessAsUser.All` and
`SMTP.Send` of Office 365 Exchange Online, plus `offline_access`,
`openid` and `email`; a client secret. Google (OAuth client of the type
"Web application"): the scope `https://mail.google.com/` (a restricted
scope: an app for users outside the own organization needs Google's
verification). The provider returns to the shared entry point, which
sends the browser on to the tenant named in the state; the tenant's
panel then checks that the sign-in was started in this browser, by this
owner, less than ten minutes ago (a cookie with the state and the PKCE
verifier), before it exchanges the code.

```yaml
mail:
  oauth:
    microsoft:
      client_id: 00000000-0000-0000-0000-000000000000
      client_secret_file: /run/secrets/ms_client_secret
    google:
      client_id: 1234-abc.apps.googleusercontent.com
      client_secret: ${GOOGLE_CLIENT_SECRET}
```

#### Share links

A tenant can send a check's report to someone without an account, for
example the supplier who is to correct the invoice: a share link shows
the job's HTML report (with the invoice) at `{tenant}/share/{token}`
(subdomain mode: `{tenant}.{base_domain}/share/{token}`), read only,
until it expires or is revoked. Create one on the page of a check (any
member; valid for 1 to 365 days, 30 by default) or with
`POST /api/v1/jobs/{id}/shares?days=N`; list them with `GET` and revoke
one with `DELETE /api/v1/jobs/{id}/shares/{share}`. The link is shown
once (the server keeps a SHA-256 hash of its 256-bit token); the lists
show its first characters, who made it, its expiry and how often it was
opened. A link never outlives its job: its expiry is at most the job's,
a deleted job takes its links along, and a job whose files have left the
buffer answers 410. Only a finished check with an HTML report can be
shared, a job has at most 20 live links, and the audit log records
`share.create` and `share.revoke`. The page is served like the API's
HTML report (no script, `default-src 'none'`), with `Referrer-Policy:
no-referrer`, `X-Robots-Tag: noindex` and no caching; the request log
shows only the token's first characters; an unknown,
revoked or expired link gets the same plain 404 page. Views do not spend
the tenant's API limits; a client address may open 60 links at once and
one a second after that. The buffer sweep removes expired links.

#### Report mails

With the platform's SMTP server set (`notify.smtp_host`, `notify.from`,
as for the [e-mail notifications](#e-mail-notifications)), any user mails
a check's result to the supplier from the check's page ("Mail the
report"), for example to have the invoice corrected. The form proposes
the address of the tenant's [seller contact](#seller-contacts), else the
seller's address from the invoice (the seller contact's e-mail,
BT-43, else the seller's electronic address, BT-34, of scheme `EM`; the
library's report has it as `document.seller_email`), takes one address,
the language of the mail (German or English, by default the report's)
and an optional message of up to 2,000 characters. The mail comes from
`notify.from` as "TENANT via invocheck" with `Reply-To` the user, so
answers reach the tenant; its text names the invoice (number, date,
amount), the verdict and up to 20 errors (rule and message), then the
user's message, and the HTML report is attached. Only a finished check
with an HTML report in the buffer can be mailed. A tenant mails at most
50 reports in 24 hours and 10 per check, failed ones included; the
check's page lists its mails (to, by, when, sent or the error), and the
audit log records `report.mail` (with `failed` if the SMTP server
refused it). The API does the same with `POST
/api/v1/jobs/{id}/mail` (`{"to":"...","language":"de","message":"...",
"reply_to":"..."}`, all optional; without `to` the seller contact's
address, else the invoice's, and 400 `no_address` if there is neither; 201 with the mail, 409
`not_done` or `no_html`, 429 `too_many_mails`, 502 with the mail and its
error if the SMTP server refused it) and lists them with `GET
/api/v1/jobs/{id}/mails`; an API key's mail has no `Reply-To` unless
`reply_to` is given. An owner can add a new [submission link](#submission-links)
for the corrected invoice to the mail (a box on the form, ticked for a
check that is not valid; in the API `"submit_link":true`): valid 90 days,
named by the invoice's seller (else the address), audited as
`submit_link.create` and in `report.mail` as `link=ID`, and deleted
again if the mail is not sent. Members have no such box.

Owners can also have the reports of invalid invoices mailed
automatically (Settings, "Automatic report mails"; only with
`notify.*`). Each minute a sweep (leader lease `panel.automail`) mails
every check made since they were turned on (at most a day back) that is
done, invalid and came by the API or a panel upload, as above, to the
seller's address (the [seller contact's](#seller-contacts), else the
invoice's), `Reply-To` the address the owners give
(else none), optionally with a new submission link (needs the link's
address without a request: `http.public_url` or subdomain addressing).
A check without the HTML report (`html=0`) is mailed without the
attachment. The mails carry `Auto-Submitted: auto-generated`, as do
the forwards of submission links, so absence notices do not answer
them. Not mailed: checks of the e-mail ingestion (the sender gets
an answer) and of submission links (the supplier sees the result),
[repeats](#repeated-invoices), invoices without the seller's
address, sellers whose contact leaves them out, and checks marked as
handled before the sweep mails them (by a user, or by a corrected
invoice). The mails count against the same bounds; a refused mail is
tried by the next two sweeps, then fails. The check's page tells the
outcome ("sent", "no address", "repeat", "the day's bound", "left
out", "failed");
the mails are listed with `sent_by` `automatic` (also in `GET
.../mails`) and audited with the actor `automatic`; `GET
/api/v1/jobs/{id}` has the outcome as `auto_mail`. The API reads and
sets the setting with `GET` and `PUT /api/v1/auto-mail`
(`{"enabled":true,"submit_link":true,"reply_to":"ap@example.com"}`).

#### Seller contacts

Many invoices give no address of the seller, or that of its sales
office, so the tenant keeps its own: on the Sellers page each seller
has "set contact", and the section "Seller contacts" lists, edits and
deletes them. A contact names the seller as
in its invoices (BT-27; case and runs of spaces do not matter, at most
200 bytes), an address for its report mails (empty: the invoice's), and
whether the automatic report mails leave the seller out. The mail form
of a check proposes the contact's address, the automatic report mails
use it before the invoice's (also when the invoice has none) and skip a
seller left out (outcome `left_out`), and `POST /api/v1/jobs/{id}/mail`
without `to` mails it. A contact can also name the user responsible
for the seller (any enabled user of the tenant): the seller's checks
that end invalid or rejected are [assigned](#handled-checks) to that
user, so each clerk's suppliers land in "My open checks". Without
`notify.*` the contacts are there for the responsible users only (the
panel hides the mail fields and keeps their values). Members and
owners set them; at most 2,000 a tenant; audited as `seller_contact.set` and `seller_contact.delete`. The
API: `GET /api/v1/seller-contacts`, `PUT` with
`{"seller":"ACME GmbH","email":"ar@acme.example","auto_mail":true,"assignee":"ann@tenant.example"}`
(replaces the contact of the same seller, 200, else adds one, 201; 409
`too_many_contacts`; `assignee` absent keeps it, empty is nobody, 400
`no_such_user` if no enabled user has it), `DELETE .../seller-contacts/{id}`; `GET
/api/v1/sellers` shows each seller's `contact`.

Many contacts at once, for example the suppliers of an ERP's vendor
master, come from a CSV file: "Import from a CSV file" on the Sellers
page, or `POST /api/v1/seller-contacts/import` with the file as the body
(`text/csv`) or the field `file` of a form. A header row names the
columns `seller` (also `name`, `Verkäufer`), `email` (also `e-mail`,
`address`, `Adresse`), `auto_mail` (also `automatic`, `automatisch`;
yes/no, true/false, 1/0, ja/nein, empty yes) and `assignee` (also
`responsible`, `zuständig`: a user's address, empty nobody; without the
column each contact keeps its user; 400 `no_such_user` for an unknown
one), in any order, other columns ignored; commas, semicolons or tabs separate them; UTF-8, at most
1 MiB. A seller with a contact gets the file's, a later row of the same
seller wins, and contacts not in the file stay. All or nothing: a line
that cannot be imported (400 `bad_csv` with `lines`, at most 20) or more
than 2,000 contacts (409 `too_many_contacts`) changes none; else 200
`{"added","changed","unchanged"}`, audited as `seller_contact.import`.
"Contacts as a CSV file" (`GET /api/v1/seller-contacts?format=csv`)
downloads them in the same form (with `updated_by`, `updated_at`), to
edit and import again:

```bash
printf 'seller;email;auto_mail\nZeta Supplies GmbH;ar@zeta.example;yes\nAlpha AG;;no\n' |
  curl -H "Authorization: Bearer $KEY" -H 'Content-Type: text/csv' --data-binary @- \
  http://localhost:8080/acme/api/v1/seller-contacts/import
# {"added":2,"changed":0,"unchanged":0}
```

#### Submission links

A tenant can let a supplier without an account check its invoices
before they count: an owner creates a submission link for the supplier
on the panel's page "Submission links" and sends it. At
`{tenant}/submit/{token}` (subdomain mode:
`{tenant}.{base_domain}/submit/{token}`) the supplier uploads an
invoice (XML or PDF); it is checked at once and the page shows the
verdict and a link to the HTML report (a [share link](#share-links) of
the check, made by "submission link: NAME", valid 30 days and never past
the check). The check is a check of the tenant like an upload in the
panel (mode sync, origin `link`; its page says "by a submission link",
the Checks list filters by it, and the API has `origin` and `origin=link`),
so it is in the Checks list, the Sellers page, repeats, exports and the
statistics, and it spends the tenant's daily quota and upload limits.
The token (`icu_` and 256 random bits) is shown once and kept as a
hash; the request log shows only its first characters. A link is valid
for 1 to 730 days (90 by default) and stops when deleted; a tenant has
at most 100 (expired ones count until deleted). A client address gets
60 requests at once and one a second, a link 30 uploads at once and one
a minute. An unknown, deleted or expired link gets a page that says so
(404). The audit log records `submit_link.create` and
`submit_link.delete`. The API manages them too: `POST /api/v1/submit-links`
(`{"name","days"}`, 201 with `url` once), `GET /api/v1/submit-links` and
`DELETE /api/v1/submit-links/{id}` (the audit log names the key).

A link can also forward the valid invoices to the tenant, so it is a
way in for invoices and not only a pre-check: with the platform's SMTP
server configured (`notify.*`), an owner gives a link a forward address,
such as the accounts payable inbox ("Forward valid invoices to", when
creating it or later in the list; empty stops it, also for the sends
still waiting, and a new address takes them over; by the API
`forward_to` on `POST`, or `PATCH /api/v1/submit-links/{id}`). Each
valid invoice uploaded through the link is mailed there as submitted
(its number, date, parties and amount in the text, `Reply-To` the
seller's address in the invoice), from "TENANT via invocheck". An
invalid invoice is not forwarded, nor a file the tenant forwarded before
(through a link or the e-mail ingestion), so an invoice is not booked
twice. The uploader is told whether its invoice was passed on, and the
check's page and the API's job (`forward`) show the forward. A failed send is tried again after 1, 5
and 15 minutes, 1 and 4 hours (one process of several, under a lease),
then fails for good (at once for a disabled tenant) and is part of the tenant's
[e-mail notifications](#e-mail-notifications). The audit log records
`submit_link.forward`.

#### Sellers

The Sellers page answers which suppliers send the invoices that fail.
It groups the tenant's done checks in the buffer by the seller the
invoice names (BT-27, as written: spellings that differ are separate
sellers) and shows per seller the checks, how many were valid, invalid,
rejected and not checked, the share of invalid or rejected ones, the
three rules its invoices broke most (fatal findings, counted once a
check; a finding without a rule by its source, such as `schema`) and the
last check; the sellers with the most problems come first. A seller
links to the checks page filtered to it (`seller=`, exact), where the
reports can be opened and [shared](#share-links) with the supplier. The
page shows 200 sellers, the CSV file (`sellers.csv`) all that match.
The API has the same as `GET /api/v1/sellers` (`q`, `order=problems|checks|last|name`,
`limit` 1 to 1000, default 100; `{"sellers":[...],"total":N}`) and
`GET /api/v1/jobs?seller=`. It covers what the buffer holds (the
buffer TTL, see Settings); checks past their expiry and invoices without
a seller are left out.

#### Repeated invoices

A supplier that sends the same invoice twice, by mail and by upload or
again after a reminder, is a risk of paying it twice. A check whose
invoice the tenant had checked before (the same seller identifier,
BT-31 or else BT-32, and invoice number, BT-1, as the statistics count
documents) is a repeat of the first check: the checks page marks it
with a link to the first check, the job's page counts the checks of the
invoice and links to them, and the filter "Repeats" shows only the
repeats or none. The API names the first check in `repeat_of` (with the
links `first_check` and `same_invoice`), and `GET /api/v1/jobs` takes
`repeat=true|false` and `same_as=<job id>`; the CSV of the checks has a
column `repeat_of`. Earlier checks count while their row is kept, also
after they expired; a deleted first check makes the next one the first.

#### Handled checks

An invalid invoice is work for someone: send it back, ask for a credit
note, book it anyway. Any user can mark a finished check as **handled**
on its page, with an optional note (at most 1000 bytes), and open it
again; the page shows who marked it and when. The checks page filters
"Handling" (open or handled), links the open invalid or rejected checks
as a work list (the verdict filter "invalid or rejected", `verdict=problem`,
also in the API), and marks handled checks in the list; the CSV has the columns
`handled_at`, `handled_by` and `handled_note`. The API does the same:
`PUT /api/v1/jobs/{id}/handled` with an optional `{"note"}` (200 with
the mark; 409 `not_done` while queued or running), `DELETE` opens the
job again, a job has `handled` (`at`, `by`, `note`), and `GET
/api/v1/jobs?handled=false` lists the open ones, so an ERP can close
the checks it dealt with. Marking and opening are in the audit log
(`job.handled`, `job.reopen`). The mark goes with the job's row.

When the supplier sends the invoice again, corrected, the work list
clears itself: a valid check of an invoice (the same seller identifier
and invoice number as for [repeats](#repeated-invoices)) marks the open
invalid and rejected checks of that invoice before it as handled, by
"check <id>" (`handled.corrected_by` in the API, a link to the valid
check on the page). A check a user marked keeps its mark; reopened, it
stays open until the next valid check. Owners turn this off in
Settings.

**Several checks at once:** the checks page has a tick box per check
(and "Tick all on this page") and a bulk action for the ticked ones, or
for all the checks matching the filters (at most 200): mark as handled
with a note, open again, assign to a user, unassign, comment (the
note field as the same comment on each check; mails nobody, a check
with 100 comments is skipped), or delete with
their files (in the panel only with "Yes, delete" ticked as well; each
deletion in the audit log as `job.delete`).
The list comes back with its filters and says how many checks changed;
each change is audited like one on the check's page, and a user gets
one mail for all the checks newly assigned to it. The API: `POST
/api/v1/jobs/bulk` with `{"action":"handle|reopen|assign|unassign|comment|delete",
"ids":[...],"note","email"}` (up to 200 ids) answers `{"done":n,
"results":[{"id","result"}]}`, each result `done`, `unchanged`,
`not_found`, `expired` or `not_done` (delete: `done` or `not_found`, in any state like `DELETE /jobs/{id}`; comment: `done`, `not_found` or `too_many_comments`; a check handled already keeps
its mark, one assigned to the same user who assigned it and when: both
`unchanged`); a note too long, a comment empty or over 2000 bytes, or an unknown
user (`no_such_user`) refuses the whole request before anything changes.

A check can be **assigned** to a user of the tenant, so the team knows
who deals with it: on its page any user picks an enabled user (itself
by default) and assigns it, or removes the assignment; the page shows
who assigned it to whom and when. The checks page filters "Assigned
to" (me, nobody, somebody or a user), links "My open checks" (assigned
to me and not handled), and shows the assignee in the list; the CSV has
the column `assigned_to`. The API: `PUT /api/v1/jobs/{id}/assignee`
with `{"email"}` (200 with `{"email","at","by"}`; 400 `no_such_user` if
no enabled user of the tenant has the address), `DELETE` removes it, a
job has `assignee`, and `GET /api/v1/jobs?assignee=<email>|none|any`
filters, so an ERP can route checks to people. Both are in the audit
log (`job.assign`, `job.unassign`). With [notifications](#e-mail-notifications)
on, a user to whom someone else assigns a check gets a short mail with
the invoice's facts and a link to the check (once: assigning the same
user again mails nothing). A disabled user keeps its
checks until someone assigns them anew. A [seller contact](#seller-contacts)
can name the user responsible for the seller: the seller's checks that
end invalid or rejected are then assigned to that user at once (by
"seller contact <name>", without a mail), unless they are assigned
already or the user is disabled.

**Reminder of open checks.** With [notifications](#e-mail-notifications)
configured, each user of a tenant may turn on, on its Account page, a
reminder of its open checks: each weekday (Monday to Friday) from 06:00
UTC the notify sweep mails it, once a day, the checks assigned to it and
not handled yet that are still in the buffer, the oldest first (the 25
oldest with the invoice's number, seller, amount, result, the day each
was assigned and its link; the rest counted), with a link to "My open
checks". No open checks, no mail. It is the user's own choice, in the
audit log (`user.change`, "reminder on/off"), off by default, and goes
even when the tenant's notifications are set to nobody; a disabled user
gets none. It also tells users of the checks assigned to them by a
seller contact, which are not mailed one by one. The third choice,
"those and the open invalid or rejected checks assigned to nobody", adds the
tenant's checks that ended invalid or rejected, are not handled and have nobody
responsible (the 25 oldest named, all counted, with a link to that
list), so invoices nobody owns do not lie unnoticed; the mail then
also goes when the user has no checks of its own. The job list links
the same list ("without anyone responsible", `jobs?assignee=none&handled=no&verdict=problem`).

Each check's page shows its **history**, oldest first: when it was
received (and how), started and checked (the verdict) or failed, and
what people and API keys did to it from the audit log (marked as
handled with the note, opened again, assigned, unassigned, the report
mailed, share links created and revoked, the callback delivered again),
and the marks the server set itself (handled by a correction, assigned
to the seller's responsible user). A platform administrator's step names
no one; IP addresses are left out. So every user, not only the owners
with the audit log, sees who did what to an invoice. The API: `GET
/api/v1/jobs/{id}/history` (`{"events":[{"at","kind","actor","detail"}]}`).

Users comment on a check under its history, such as "asked the supplier
for a credit note" (text up to 2000 bytes, 100 comments a check). The
comments stand in the history (kind `comment`) with their author, stay
with the check and go with it (deleted or archived checks keep none),
and are in the data export (`comments.json`). With `notify.*` the user
the check is assigned to gets each comment of someone else by mail, with
a link to the check. Each comment is in the audit log (`job.comment`).
The API: `POST /api/v1/jobs/{id}/comments` with `{"body"}` (201 with
`{"id","author","at","body"}`; 400, 409 `too_many_comments`) and `GET
/api/v1/jobs/{id}/comments` (`{"comments":[...]}`, oldest first).
A comment is deleted with the button "Delete comment" next to it: its
author deletes its own, an owner any. An API key deletes its own with
`DELETE /api/v1/jobs/{id}/comments/{comment}` (204; 403 `not_author`
for another's, 404). The text is gone; the history and the audit log
keep the deletion (`job.comment_delete` with the comment's id).

#### E-mail notifications

With `notify.smtp_host` and `notify.from` set, the server mails each
tenant what needs its attention, so nobody has to watch the panel for it:

- a callback of a job or batch that failed for good (after all retries;
  in the last 7 days), with its attempts and the last HTTP status or
  error;
- an API key that expires within `notify.key_warning` (7 days);
- the mailbox of the [e-mail ingestion](#e-mail-ingestion) failing (its
  error; again if it works and then fails anew);
- the daily quota of the [tenant limits](#tenant-limits-and-fair-scheduling)
  used up;
- an invoice uploaded through a [submission link](#submission-links)
  that could not be forwarded for good (in the last 7 days), with the
  address and the last error.

Every `notify.interval` (one gateway under a lease on PostgreSQL) the
server looks for these events of each enabled tenant and sends the new
ones in one mail (German or English, by the tenant's language) to the
tenant's enabled owners, or to the addresses its owners chose under
Settings (or to nobody). Each event is mailed once: the table `notices`
records it, and drops it when the event is over (the key expired, the
mailbox works again), so the same event coming back is mailed again. A
mail that could not be sent is tried again at the next sweep; the log
says why (`notify: a tenant's notification failed`). Settings has a
button for a test mail to the recipients (three at once, then one every
ten minutes per tenant); on the server,
`notify test ADDRESS` sends one and `notify pending` lists each tenant's
current events, sent or not, with their recipients.

**Weekly summary.** An owner may turn on, under Settings, a summary of
the past week mailed each Monday (from 06:00 UTC, by the same sweep) to
the same recipients: the checks that finished in the ISO week (every
channel: synchronous, asynchronous, panel, e-mail, submission links,
batches) against the week before, by verdict and by channel with the
share of invalid or rejected ones; the five sellers with the most
invalid or rejected invoices; the five rules broken most often; links to
the Sellers and Statistics pages. The checks are counted as they finish
(table `weekly_tally`, migration 0035, eight weeks kept), so the summary
does not depend on the buffer TTL and a deleted check stays counted. A
week without checks sends nothing; with the notifications set to nobody,
no summary goes. Settings also sends last week's summary at once
(bounded like the test mails), and `GET /api/v1/summary?week=2026-W49`
gives the same as JSON (the last complete week by default).

#### Rule profiles

An owner sets on the panel's Rule profile page (or with the API,
`GET`/`PUT`/`DELETE /api/v1/profile` and `/api/v1/profile/rules`) how
the tenant's invoices are judged, in every check of the tenant (upload,
API, jobs, batches, e-mail): a CIUS to check when the invoice names none
or always (e.g. always XRechnung), other severities for selected rules
(one `RULE severity` a line), and rules of its own as an uploaded XSLT or
Schematron file (at most 1 MiB), compiled and tried on upload; see
[Profiles](#profiles) for what each does and the sandbox of the rules.
Every change is in the audit log (`profile.cius`, `profile.severity`
with the old and the new severity, `profile.rules`), the reports say
which profile applied (`profile` in the JSON, a line under the verdict in
the HTML). A gateway reads a tenant's profile at most every 5 seconds
and sends it with each check to the worker, which compiles the rules once
(cached by their hash). Workers older than the profiles would read such a
check as an invoice of JSON: update them before the gateways.

### Admin panel

Platform administrators (users without a tenant) have their own panel at
`/admin/` (subdomain mode: `admin.{base_domain}/`). Bootstrap: create the
first administrator with `invocheck-server admin create-admin
root@example.com` (the password is printed once, or read with
`-password-stdin`), log in at `/admin/login`, create a tenant and add its
first owner on the tenant's page (a random password is shown once); the
owner manages the tenant's other users in the tenant panel. Pages:

| Page | What |
|---|---|
| Server | tenants (total, enabled), the job queue (waiting / places), checks running (in the local worker, or on all workers of a gateway); the driver of the main database (`sqlite` or `postgres`), the name of this process and the periodic tasks run under a leader lease with the process holding each and until when |
| Workers | a gateway's workers: up or down, checks in flight, checks and failures since the start, the last health check and error (`?format=json` gives the same as JSON); without a pool, a note |
| Tenants | the list with enable and disable buttons; create a tenant with its slug (a DNS label, not a reserved name, and fixed for good) and name |
| Tenant | add an owner (password shown once); facts (slug, address, API key prefix, users, buffered checks by state, OIDC login state and issuer, mapped domains) and the settings: name; enabled; login with password on or off (off: the tenant panel shows no password form and refuses password logins; API keys still work); OIDC allowed (lets the owners set up an OIDC login); the cap of the buffer TTL the owners may choose (at most `buffer.max_ttl`; it also shortens a TTL chosen before); retention days (0 or empty: off) and storage provider (one of `blob.providers`, shown with its type; empty: `blob.default`), see [Retention](#retention); the tenant's [limits](#tenant-limits-and-fair-scheduling) (checks at once, API requests a minute, largest upload such as `10MiB`, checks a day; empty or 0: none) with the current usage beside the facts |
| Statistics | checks and documents by processing mode, tenant and verdict, per day, week or month or for the whole range: checks, countable, not countable, new documents and duplicates (countable checks of a document counted before, so countable = documents + duplicates); the tenants side by side, busiest first, each with a small bar and a link to its own statistics; a stacked bar chart per mode over the chosen period (inline SVG drawn on the server, a tooltip per bar), or one bar per mode for the whole range; CSV export with the filter (see [Measurements](#measurements)). Screenshot: [docs/admin-stats-en.png](docs/admin-stats-en.png), [German](docs/admin-stats-de.png) |
| Measurement | the outbox of this process: events and batches waiting, the oldest, the last delivery and error, events dropped (see [Measurements](#measurements)) |
| Storage | the storage each tenant's archive uses (archives, objects, bytes), its retention days and provider, and the total; "Recount" lists the providers and corrects the numbers; below, the archive records summed up by storage provider (also archives a tenant left in its former provider) |
| Domains | the e-mail domain → tenant mappings of the [shared entry point](#shared-mode): add, remove; a domain is stored in lower case and belongs to one tenant |
| Audit log | the [audit log](#audit-log-backup-and-tenant-data) of the platform and every tenant, filtered by tenant (`-`: the platform's own) and action |

The tenant page also exports all data of the tenant as a ZIP file and
deletes the tenant with all its data (typing its slug confirms), see
[Audit log, backup and tenant data](#audit-log-backup-and-tenant-data).

Disabling a tenant takes effect with the next request: its API and panel
answer 404 and the sessions of its users end. The admin panel uses the
same session cookie, CSRF tokens, login limits and security headers as
the tenant panel; an administrator's session is no session on a tenant's
panel and an owner's session none on the admin panel. Path mode has one
session cookie per host, so a browser is logged in either to the admin
panel or to one tenant panel at a time.

### Panel layout and accessibility

The panels work without JavaScript, at phone width (the navigation wraps
below the name, wide tables scroll sideways) and in the browser's dark
scheme (`prefers-color-scheme`). They have a "skip to content" link as
the first stop of the keyboard, a visible focus ring, a label for every
form control and a named main navigation. Every chart is an image with a
name and a tooltip per bar, and below it a folded table "Numbers of the
chart" with the same numbers for screen readers and keyboard users. The
text colours of both schemes meet WCAG AA contrast (4.5:1). The tests
(`server/app/a11y_test.go`) render every page in both languages and
check these rules on the HTML.

| | |
|---|---|
| ![Admin statistics, English](docs/admin-stats-en.png) | ![Tenant overview, German](docs/panel-dashboard-de.png) |
| ![Admin statistics, dark](docs/admin-stats-dark-en.png) | ![Admin statistics on a phone, German](docs/admin-stats-phone-de.png) ![Checks on a phone, dark](docs/panel-jobs-phone-en.png) |

The screenshots in `docs/` come from `node tools/panelshots/shoot.js docs`
(Go and Playwright with Chromium), which starts a server with sample
data (the test `TestPanelDemoServer`); `node tools/panelshots/shoot.js
all <dir>` takes every page in both languages, at desktop and phone
width, light and dark, and the first Tab, for a review.

### Tenant limits and fair scheduling

Asynchronous jobs wait in one queue per tenant, and the runners
(`jobs.workers`) take the tenants' jobs in turn (round robin): a tenant
with a backlog of thousands delays another tenant's job by at most one
job per runner, not by its backlog. A platform administrator sets, per
tenant on its admin page (or with `tenant set-limits`), these limits
(empty or 0: the default of `tenant_limits` in the configuration, none
unless configured; the server's own limits apply regardless):

| Limit | Effect beyond it |
|---|---|
| Checks at once | synchronous checks in flight and asynchronous jobs being checked together. A sync check (API or panel upload) beyond it is 429 `too_many_checks` with `Retry-After: 1`; a job waits in the queue, and the runners take another tenant's job meanwhile |
| API requests a minute | of all the tenant's keys together, with a burst of as many at once: 429 `tenant_rate_limited` with `Retry-After` until the next request is allowed (`http.rate_per_key` limits each key on top) |
| Largest upload | a size such as `10MiB`, of the request body (with a multipart form, its overhead counts too): 413 `too_large`, at once when `Content-Length` says so; it cannot raise `http.max_body` |
| Checks a day | checks of the UTC day, sync and asynchronous, counted when accepted: 429 `daily_quota` with `Retry-After` until midnight UTC. A job refused for a full queue is not counted (the queue is asked first, so it answers `queue_full` or `tenant_queue_full` also when the quota is used up). A check the server could not do (no worker, internal error; a job that failed so or was still queued at its expiry; a panel upload whose check could not be recorded, so the panel shows an error and not the report; taken back from the day the check was accepted) is not counted; one that ran into `http.sync_timeout` or `jobs.check_timeout`, a job given up after `jobs.max_attempts` starts and a sync check whose client went away are |

The overview of the tenant panel and the tenant's admin page show the
limits with the usage: checks running and jobs waiting, checks today,
requests left now. A change applies within 5 seconds (at once in the
process that serves the admin panel); while the database cannot be read
(or does not answer within 2 s), a tenant keeps the limits read last. The counts of checks per day are
kept in `main.db` for 62 days; the rest is in the memory of the process
and starts afresh with a restart.

### Shared mode

Users and machine clients that do not know their tenant's address use the
shared entry point: `/shared/` in path mode, the bare base domain
(`{base_domain}/`) in subdomain mode.

- **Login.** `/shared/login` asks for the e-mail address only. Its
  domain (the part after the last `@`, exactly; subdomains are not
  matched) is looked up in the mappings of the admin panel's Domains page,
  and the browser goes on to that tenant's login with the address
  prefilled: the OIDC start if the tenant's OIDC login is on, else the
  password form (`/{tenant}/panel/login?email=...`, in subdomain mode
  `https://{tenant}.{base_domain}/panel/login?email=...`). An unknown
  domain, a disabled tenant or a malformed address gets the same message
  as a wrong password, and every answer takes at least 300 ms, so the time
  does not tell them apart. The form has a CSRF token and the login limit
  per client IP address; the e-mail address is not logged.
- **API.** `/shared/api/v1/...` (subdomain mode: `{base_domain}/api/v1/...`)
  is the tenant [API](#api), with the tenant taken from the API key (its
  prefix names the tenant). A client may name the
  tenant too, with the header `X-Invocheck-Tenant: acme` or the query
  `tenant=acme`; if that is not the key's tenant the answer is 404. A key
  of an unknown or disabled tenant is 401, like an unknown key. Job URLs
  in the answers stay below the shared prefix (`/shared/api/v1/jobs/{id}`).

```bash
curl -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  --data-binary @invoice.xml http://localhost:8080/shared/api/v1/check
```

### Retention

An administrator can switch on retention per tenant (admin panel, tenant
page: days, 1 to 3650, and storage provider). While it is on, the input
and the reports of every check that is done (`invoice.xml`,
`report.json`, `report.html` if it was built; failed checks are not
archived) are copied from the buffer to the tenant's storage provider
under `{tenant}/{yyyy}/{mm}/{dd}/{job id}/` (the day the check finished,
UTC) and kept for that many days after archiving. The copy runs in the
background right after the check; an hourly sweep archives what was
missed (a stop, a provider that was down, checks still in the buffer
when retention was switched on), deletes the archives past their expiry
and updates each tenant's usage. A done check that is not archived yet
keeps its files in the buffer past the buffer TTL (its URLs answer 410
all the same) until it is archived or the retention days have passed,
so a provider that is down for longer than the buffer TTL loses nothing;
the buffer grows meanwhile. The same holds for a provider removed from
the configuration while tenants still name it (each sweep logs that it
is not configured): move those tenants to another provider in the admin
panel first. A provider that fails is tried once per
sweep, and its checks and archives do not hold back those of the other
providers. Switching retention off stops new
archives and keeps the existing ones until their date; fewer days shorten
the existing archives at the next sweep. The tenant panel's archive page
lists them and serves the files through the server (the provider is
never exposed), none past its date even before the sweep has deleted it; the admin panel's storage page shows the usage per
tenant and in total.

Storage providers are named in the configuration (only the file can set
the map, environment variables cannot); a tenant without one uses
`blob.default`, and the admin panel offers the configured names:

```yaml
blob:
  default: default
  providers:
    default: {type: fs, root: /var/lib/invocheck/archive}   # root empty: data_dir/archive
    archive-sftp:
      type: sftp
      host: sftp.example.com:22
      user: invocheck
      key_file: /run/secrets/sftp_key          # or key, password, password_file
      host_key: "ssh-ed25519 AAAAC3Nz..."       # or "SHA256:..." (ssh-keygen -lf)
      root: /upload
    archive-s3:
      type: s3
      endpoint: s3.eu-central-1.amazonaws.com   # host[:port], no scheme
      region: eu-central-1
      bucket: invocheck-archive                 # must exist
      prefix: prod/                             # optional
      access_key_file: /run/secrets/s3_access_key
      secret_key_file: /run/secrets/s3_secret_key
      path_style: false                         # true for MinIO
      secure: true                              # false: plain HTTP
```

| Type | Keys | Notes |
|---|---|---|
| `fs` | `root` | Objects are files below the root (directories 0700, files 0600, written to a `.tmp-` file and renamed). Every access goes through an `os.Root`, so a symbolic link does not lead outside the root either. |
| `sftp` | `host` (port 22 if missing), `user`, `password` / `password_file` and/or `key` / `key_file` (unencrypted OpenSSH or PEM private key, tried first), `host_key` (required), `root` (default: the login directory), `timeout` (15s) | The server's host key must be the pinned one (its `authorized_keys` line or its SHA256 fingerprint); any other is refused before logging in. Directories are made as needed; an object is written to a `.tmp-` file and renamed in place (POSIX rename where the server offers it); deleting the last object of a directory removes the empty directories up to the root. A `.tmp-` file that a crash or a connection lost mid-way left (with part of an invoice in it) is removed with the archive at its date, with its tenant, and by `retention reconcile` once it is ten minutes old; the same holds for `fs`. One SSH connection, dialled on first use and again after it broke. `timeout` bounds the connection and every wait for the server: a request or transfer without progress for that long drops the connection and fails, so a server that hangs cannot hold the retention sweep or a download. |
| `s3` | `endpoint`, `region` (default: asked from the server), `bucket`, `prefix`, `access_key` / `access_key_file`, `secret_key` / `secret_key_file`, `path_style`, `secure` (default `true`), `timeout` (1m) | AWS S3 and compatible servers (MinIO: `path_style: true`). Nothing is created: the bucket must exist. A connection that makes no progress in either direction for `timeout` is dropped, so an answer that stalls mid-way cannot hold the retention sweep, the recount or a download. An object over 16 MiB is uploaded in parts; parts of an upload cut off by a crash or a shutdown stay in the bucket, unseen, until a lifecycle rule aborts incomplete multipart uploads (set one, a day is enough: `{"Rules":[{"ID":"abort-incomplete-multipart","Status":"Enabled","Filter":{"Prefix":""},"AbortIncompleteMultipartUpload":{"DaysAfterInitiation":1}}]}` with `aws s3api put-bucket-lifecycle-configuration --bucket B --lifecycle-configuration file://rule.json`, or the same in the provider's console). MinIO refuses that rule; it removes such uploads itself after `MINIO_API_STALE_UPLOADS_EXPIRY` (default 24h, checked every `MINIO_API_STALE_UPLOADS_CLEANUP_INTERVAL`, 6h), which deploy/docker-compose.yml sets explicitly. |

Several names may stand for one place, for example a provider renamed
while archives still name the old one: fs providers of the same
directory, sftp providers of the same server, login and directory, and
s3 providers of the same endpoint (in any case, with or without the
default port of `secure`), bucket and prefix are one provider
(the settings of the name first in alphabetical order, such as its
password or key, are used; every name's secrets must still be readable).
Two logins of one SFTP server are always two places, as a server may
confine each login to a directory of its own, so do not give one
directory to two logins. Nor name one server by two host names or
addresses in two providers, or one directory as an `fs` and an `sftp`
provider: they are taken for two places, each
archive is listed under both names, and `retention reconcile` leaves
such a copy (same key and sizes as the archive's own objects, times
within a second, as providers report them in different precision)
with a warning rather than deleting it as a second copy. Do not let the places of different providers
overlap (one `root` inside another, or prefixes `""` and `x/` in one
bucket): the outer provider lists the inner one's objects below the slug
named like the inner directory (`x`), so the recount counts them for
that tenant too, and deleting that tenant would delete them, of every
tenant. The same goes for an `fs` root that holds `data_dir` or is
it: the tenant named like the directory `data_dir` is in, or the tenant
`buffer`, would take the database or every tenant's buffer with it;
and a root inside `data_dir/buffer/{slug}` goes with that tenant. The
server warns of such places at its start, and refuses to delete a
tenant of such a slug (`tenant delete` and the admin panel say why;
nothing is changed).

Credentials can be written inline, as `${NAME}` references to environment
variables, or as `*_file` keys naming a file whose content (trimmed) is
the value (Docker secrets); a value and its `_file` together are refused.
`-print-config` masks the inline credentials. The providers do not
connect at start, so a provider that is down only delays its archives to
the next sweep. Keys are checked by every provider (relative, no `..`,
`.`, empty or dot-prefixed segments, no backslash, colon or control
characters), so no key leads outside a provider's root or prefix.

#### Encryption at rest

With master keys configured, invocheck encrypts every object it archives
before it reaches the provider (envelope encryption), whatever the
provider (`fs`, `sftp`, `s3`):

```yaml
blob:
  encryption:
    active: "2026-12"                                # wraps new data keys
    master_keys:
      "2026-12": {key_file: /run/secrets/master_key}  # or key: ${INVOCHECK_MASTER_KEY}
      "2025-06": {key: "${OLD_MASTER_KEY}"}           # only unwraps, until rotated
```

- A master key is 32 random bytes in base64 (or 64 hex digits):
  `invocheck-server keys generate` prints one. Ids are 1 to 32 letters,
  digits, `-` or `_`. `-print-config` masks the keys.
- Each tenant gets a random data key (AES-256) on its first encrypted
  archive. `main.db` keeps it only wrapped (AES-256-GCM) by the active
  master key, bound to its id and tenant. The master keys are never
  stored by invocheck.
- An object is sealed in 64 KiB chunks with AES-256-GCM, under a key of
  its own derived from the tenant's data key and a random 32-byte salt
  (HKDF-SHA256), so no two objects share a key and nonce however many a
  tenant has. Each chunk authenticates the header (format version, data
  key id, salt, random nonce prefix) and the object's key. A changed byte, chunks reordered,
  dropped or appended, an object cut off at a chunk boundary, or an
  object moved to another key or another tenant does not decrypt. A
  download then breaks off and an export fails; nothing unauthenticated
  is served. An archive written encrypted is marked so in `main.db`, and
  a plain object put in its place is refused as well.
- Retention, downloads, exports, deletion, the recount and
  `retention reconcile` work as before; the usage counts the stored
  (encrypted) bytes, 60 bytes plus 16 per 64 KiB more than the
  plaintext (28 for objects sealed before December 2026 in version 1 of
  the format, which are still read). An archive adopted by `retention reconcile` is marked
  encrypted if its objects are.
- **Existing archives.** Archives written before encryption was switched
  on stay readable as they are (both kinds are read).
  `invocheck-server retention encrypt` seals them: each object is copied
  to a temporary file in `data_dir` and put again encrypted under its
  key, and the archive is then marked encrypted. It can run while the
  server runs; an interrupted run is continued by the next.
- **Rotation.** Add the new master key, make it `active`, restart, then
  run `invocheck-server keys rotate`. It rewraps every data key with the
  active master key; the objects are not touched. Once every server
  runs with the new key active and `keys status` shows no data key under
  the old one, remove the old key from the configuration. `keys rotate
  -data-keys` also gives each tenant a new data key for its new
  archives; the old data keys stay for the old archives, and a running
  server uses the new one within five minutes. Rotations are in the
  audit log.
- `invocheck-server keys status` shows the master keys, how many data
  keys each wraps (a master key that is not configured is flagged), and
  how many of each tenant's archives are encrypted. The tenant panel's
  archive page says whether the tenant's archive is encrypted (and how
  many older archives are not yet); the admin panel's storage page has a
  column for it.
- **Backups.** The objects can only be read with `main.db` (the wrapped
  data keys) *and* the master key that wraps them. Back up the master
  keys separately from both, for example in a password manager or a
  KMS, never next to the database backups: a backup of `main.db` plus
  the bucket is unreadable without them, which is the point. Losing a
  master key loses every archive whose data keys it wraps. `db restore`
  keeps the data keys the replaced database made after the backup (a
  tenant's first sealed object, `keys rotate -data-keys`), so the
  objects sealed with them stay readable; a `main.db` restored without
  the database it replaces (another host, a lost disk) cannot read the
  archives sealed with a key newer than the backup: `retention
  reconcile` adopts them, but their downloads fail. With `keys rotate
  -data-keys`, take a database backup right after it.
  Keep a retired master key until every backup of `main.db` that still
  has data keys wrapped by it has expired, or rotate those keys again
  after a restore. Deleting a tenant deletes its data keys with its
  rows, so its objects left in a provider's backup can no longer be
  read.
- **Switching it off** (no master keys) stores new archives in the
  clear; encrypted archives then cannot be read until the keys are
  configured again.

Without master keys, nothing is encrypted by invocheck; use the
provider's own encryption (encrypted disk, S3 server-side encryption) as
well or instead. The encryption protects the archive at the provider. It
does not cover the job buffer in `data_dir/buffer` or `main.db`, which
stay on the server's own disk; a buffer in a provider of its own
(`buffer.provider`) is sealed too.

### Audit log, backup and tenant data

**Audit log.** The panels and the subcommands record who did what in
`main.db`: logins and failed logins (password and OIDC, with the e-mail
address tried), logouts, users created, disabled, enabled, given a new
password or unlinked from OIDC, API keys created and revoked, the
callback secret replaced, the OIDC login and the settings changed, jobs
deleted in the panel, and the administrators' changes: tenants created,
changed, enabled, disabled, exported and deleted, retention days and
storage provider, owners added, domain mappings, backups and restores.
An entry has the time, the tenant (none for the platform), the actor
(an e-mail address, or `cli` for the command line), the action, its
object, a detail and the client address; secrets are never part of it,
and control characters are stored as `?`.
A tenant's owners see the tenant's entries at `/panel/audit`, which
include what an administrator changed on their tenant and who (not the
administrator's address, also not in the export); the administrators
see all at `/admin/audit`; `invocheck-server audit list` prints them.
Logins refused by the login limits are not recorded, so a client cannot
fill the log faster than the limits let it try. Entries older than
`audit.retention` (default `8760h`, 365 days; `0` keeps them) are
removed hourly; a tenant's entries go with the tenant.

**Backup of the database.** `invocheck-server db backup FILE` writes a
consistent copy of `main.db` while the server runs (SQLite `VACUUM INTO`:
one snapshot including the WAL, compacted, no WAL of its own) and checks
it with SQLite's integrity check; the file must not exist yet. Run it
from cron or a systemd timer as the service's user and copy the file off
the host, for example:

```bash
sudo -u invocheck invocheck-server -config /etc/invocheck/server.yaml db backup /var/backups/invocheck/main-$(date +%F).db
```

Do not copy `main.db` with `cp` while the server runs: the WAL beside it
holds the latest changes. To restore, stop the server and run
`invocheck-server db restore -yes FILE`: it checks the file (integrity,
schema not newer than the binary), keeps the current database as
`main.db.before-restore-{time}` (with its `-wal` and `-shm`; a `-wal`
or `-shm` left without its `main.db` is moved aside too, as it belongs
to another database), puts a copy of the backup in place, as the check
read it (with a `FILE-wal` beside it, such as that of a kept database
after a crash), and applies the migrations a backup of an older version
lacks. The tenants of the replaced database that the backup lacks
(created after it) are recorded as deleted, so a new tenant never takes
one of their ids, by which the measurement keeps its counts; the
restore names them, and their files stay in `data_dir/buffer/{slug}` and
below `{slug}/` in the providers until removed by hand. The restore
ends every panel session of the backup (one ended after the backup, by
a logout, a new password or a disabled user, would come back to life),
so everyone logs in again. API keys revoked, users disabled or unlinked
from their single sign-on account (or linked to another one, which
is kept while the backup's tenant signs on at the same issuer with the
same client id, and else removed) and tenants disabled or deleted in the replaced database stay
so, so a key revoked
because it leaked does not work again; a deleted tenant comes back
disabled, with its users and audit log but without its files, and the
restore names it: delete it again (`tenant delete`) if its deletion
erased its data, or enable it to undo the deletion. Data keys made
after the backup (encryption at rest) are kept too, so what was sealed
with them stays readable, and share and submission links deleted after
the backup stay deleted. Keys and users created after the backup are gone, and one
enabled again after it stays disabled until enabled once more. Other settings are those of the backup: a password, a
callback secret or an OIDC client secret changed since is the old one
again (change it once more if it was changed because it leaked). The
restore is recorded in the audit log. An export interrupted by a crash leaves
an `export-*.zip.tmp` in `data_dir`, removed at the next start. What `main.db` holds:
tenants, users, sessions, API key hashes, jobs, callbacks, archive
records and usage, the audit log. The measurement database
(`measure.db` of the measurement role, the counts for billing) and the
outbox (`outbox.db`, events not delivered yet) are separate files in
their process's `data_dir`; `db backup -db measure FILE` and `-db outbox`
copy them the same way (restore them by putting the file in place while
the process is stopped, after moving its `-wal` and `-shm` aside: SQLite
would replay what they hold into the file put in place).

**Moving from SQLite to PostgreSQL.** A single node moves its main
database (and its measurement database) to PostgreSQL with `db copy`:
stop the server and back up `data_dir` (`main.db` is migrated to the
version of this server first, as a start would); create an empty
PostgreSQL database; set `database.driver: postgres` and `database.dsn`
(and `measurement.database` the same way, best a database or a
`search_path` of its own); then run

```sh
invocheck-server db copy                 # data_dir/main.db into database.dsn
invocheck-server db copy -db measure     # data_dir/measure.db into measurement.database.dsn
```

Each copies every table in one transaction, refuses a destination that
is not empty, continues the id sequences after the copied ids and
counts the rows of each table on both sides (`-from FILE` names another
SQLite file). Start the server on PostgreSQL afterwards; the old files
stay as they were. The job buffer is not touched: keep `data_dir/buffer`
(or set `buffer.provider` for several gateways, after the jobs in the
buffer expired or were fetched, as files are not moved between
providers).

**Backup of the buffer and the archive.** The buffer (`data_dir/buffer`)
holds checks for hours or days and is not worth a backup: after a
restore, jobs whose files are missing answer 410 like expired ones, and
the files of jobs the restored database does not have (made after the
backup) are removed at the next start and every six hours by the
sweeping gateway, as are those a crash left between a submission's files
and its record or a removal that failed (directories older than ten
minutes without their job; a directory of a slug without a tenant is
left). A job past its expiry whose files the buffer could not remove
stays unexpired (answered 410 all the same) until a later sweep removes
them. The
archive is the storage providers'; back them up with their own means and
keep the restore in step with the database's (an archive record without
its objects is listed but its download is 404). Objects without a
record, as the archives made after the backup are once `main.db` is
restored, were neither served nor deleted at their date; run
`invocheck-server retention reconcile` after a restore (the restore says
so; with the server running or stopped, the providers must be
reachable): it records each archive the providers hold without a record,
by its key `{slug}/{yyyy}/{mm}/{dd}/{job id}/`, created on that day and
expiring the tenant's retention days later (the next sweep deletes one
already past its date), with mode, name and verdict from the job if its
record is there; a second copy of a job archived under another key or
in another provider is deleted once the archive's own objects are
found, unless it has the archive's key and its files' sizes and times
(within a second; most likely the archive itself under a second name of its place: left
and named in the log); an archive of a tenant with retention off (its expiry is not
known), and one without its job's record below a slug another tenant had
before (it may be that tenant's), is left and named in the log; an
archive whose newest object is younger than ten minutes is left for a
later run, as a running server may be writing it; the `.tmp-` files
of interrupted writes (fs, sftp) older than ten minutes are removed
(`-grace DURATION` sets another age than ten minutes: shorter only
while the server is stopped, as right after a restore); other
objects, also those whose job id in the key is not one the server
makes, are left alone:

| Provider | Backup |
|---|---|
| `fs` | the directory `root` (default `data_dir/archive`): `rsync -a`, `restic`, a filesystem snapshot. Objects are written to a temporary file and renamed, so a copy never sees half an object. |
| `sftp` | the server's directory, with the SFTP host's own backup or snapshot. |
| `s3` | bucket versioning with a lifecycle rule, or replication to a second bucket (S3 replication, `mc mirror` for MinIO). The sweep deletes expired archives; versioning keeps them for the rule's time. |

**Export and deletion of a tenant (GDPR).** `invocheck-server tenant
export SLUG FILE`, the button on the admin panel's tenant page and the
tenant panel's "Data export" page (owners) write all data of a tenant as
a ZIP file (built in `data_dir` first, not in the container's small
`/tmp`): `tenant.json` (settings, domains,
OIDC login without its secret), `users.json` (no password hashes),
`api_keys.json` (name, hint and dates, no keys or hashes), `jobs.json`,
the files of its checks in the buffer (`buffer/{job id}/`) and in the
archive (`archive/{job id}/`, from whichever provider holds them),
`archives.json`, `audit.json`, `report_mails.json`, `submit_links.json`
(no tokens), `seller_contacts.json`, `comments.json` and `missing.txt` for files the records
name but no provider had (the first 1,000 and a count of the rest). The
rows are read and written a page at a time, so an export's memory does
not grow with the tenant's archive. In the panels, one export of a tenant is
written and downloaded at a time and two at most (else "try again in a
few minutes"), as each is a copy of the archive in `data_dir` until its
download ends;
its writing and download may take an hour, beyond `http.write_timeout`.
`tenant delete -confirm SLUG SLUG` and the
delete form on the tenant page (type the slug) disable the tenant (its
sessions end, its keys stop working), delete every object below
`{slug}/` in every configured provider, its buffer directory and all its
rows, then the buffer directory and the objects once more (for a check
that ended meanwhile; the CLI may run next to the server); if a provider fails, the tenant stays disabled and the deletion
can be run again. A failure after the rows are deleted (in the passes
once more) leaves the tenant deleted: both passes run, a failing
provider does not keep the others from being cleared, the deletion is
recorded, and the panel and the CLI name what is left below `{slug}/` to
remove by hand. The platform's audit log keeps an entry of the
deletion; the id of a deleted tenant is never given to a new one, as the
measurement keeps its counts (checks per day and mode, no invoice
content) by tenant id for billing. Backups made before keep the
tenant's data until they are rotated.

### Measurements

Every check (synchronous, asynchronous with polling, asynchronous with
callback, and an upload in the tenant panel, which counts as synchronous)
is recorded as an event: tenant id, mode, minute (UTC), verdict, input
format, the worker's name, whether it is countable and, if so, the hash
of its document key. The key is the seller's VAT identifier (BT-31), or
else its tax registration identifier, the Steuernummer (BT-32), and the
invoice number (BT-1), read from the BillingDocument of the report. The
identifier is trimmed, upper-cased and stripped of spaces, dots and
hyphens (`DE 314.159-262` is `DE314159262`), the number trimmed and
upper-cased. A check whose input could not be mapped, or whose
BillingDocument lacks both identifiers or the number, is *not countable*
and is shown apart.

A document counts once per tenant, ever: the second check of the same key
is a second check but no new document; it is counted on the day, and in
the mode and verdict, of its first check, also when the report of that
check arrives after the report of a later one. Per tenant and day, mode and
verdict the database keeps the checks, the new documents and the
checks that are not countable; the statistics page and the API sum these
up.

Privacy: the measurement database stores neither the identifier nor the
number, only `sha256(tenant id, scheme, identifier, invoice number)` in
hex; the tenant id in the hash keeps the documents of two tenants from
being correlated. The hash of a guessed key can be computed by whoever
has the database, so treat `measure.db` as confidential like `main.db`.
Nothing else of the invoice is kept for the statistics.

Every check first appends its event to the *outbox*, an SQLite file
`data_dir/outbox.db` of the process that checks, in its own transaction
before the check answers; sending happens in the background and never
delays a check. Events are packed into batches of `measurement.batch_size`
(500), or fewer after `measurement.batch_interval` (10 s); each batch gets
a random UUID as its id and the batches are sent in order. In the
all-in-one role without `measurement.url` they go into `data_dir/measure.db`
of the same process (so the statistics lag behind by up to the interval).
Delivery is *best effort*: a batch that cannot be delivered (the
measurement server is down, a network problem) stays in `outbox.db`, also
across restarts, and is retried with exponential backoff from 5 s to
10 min with jitter; one older than `measurement.max_age` (7 days) is
dropped with a warning in the log, and above `measurement.max_events`
(1 million) events the oldest batches are dropped. A batch the server
refuses for its content (400, 413 or 422) is dropped at once with an
error in the log, so it does not hold the later ones back. The server knows the
batch ids, so a batch sent twice (its answer was lost) counts once. On
shutdown the open events are closed into a batch and sent if the server
answers within 10 s; the rest waits for the next start. The admin panel's
page "Measurement" shows the outbox: events and batches waiting, the
oldest event, the last delivery, the last error and the events dropped
(`?format=json` gives the same as JSON).

A separate measurement server is `role: measurement` with
`measurement.shared_secret`; it serves only `/healthz` and, with
`Authorization: Bearer <secret>`:

| Request | What |
|---|---|
| `POST /measure/v1/batches` | Store a batch `{"id", "source", "events": [...]}` (at most 10000 events, 16 MiB): 200, or 409 and no change for an id seen before, so a retry counts nothing twice; an event whose `check` id the tenant has already counts nothing either; 400 for a bad batch, which stores nothing |
| `GET /measure/v1/stats?from=&to=&group=&tenant=` | Rows `{tenant, mode, verdict, period, checks, countable, uncountable, documents}`; `from` and `to` are days (UTC, inclusive), `group` a comma-separated list of `tenant`, `mode`, `verdict` and one of `day`, `week` (ISO, `2026-W45`), `month`; `tenant` an id |

A process with `measurement.url` sends its batches to that server and
takes the admin panel's statistics from it.

### Metrics

With `metrics.listen` set, every role serves `GET /metrics` in the
Prometheus text format (0.0.4) and `/healthz` on a listener of its own,
apart from the API, optionally behind a bearer token
(`metrics.token`). The exporter is part of the server (no client
library). What each role exports:

| Metric | Roles | Labels |
|---|---|---|
| `invocheck_http_requests_total`, `invocheck_http_request_duration_seconds` (histogram), `invocheck_http_requests_in_flight` | all | `route` (the API's pattern such as `POST /api/v1/check`, or `panel`, `admin`, `shared`, `healthz`, `readyz`, `openapi`, `internal_check`, `measure`, `unknown`, ...), `tenant` (a known tenant's slug, the first `metrics.max_tenants`, else `_other`; empty without a tenant), `code` (`2xx` ... `5xx`) |
| `invocheck_check_duration_seconds` (histogram), `invocheck_checks_in_flight`, `invocheck_check_slots` | the roles that check | `mode` (`sync`, `poll`, `callback`, `other`), `verdict` (`valid`, `invalid`, `reject`, `unchecked`, `error`) |
| `invocheck_jobs_queue_depth`, `invocheck_jobs_queue_capacity`, `invocheck_jobs_oldest_queued_age_seconds` | all-in-one, gateway | |
| `invocheck_worker_up`, `invocheck_worker_in_flight`, `invocheck_worker_checks_total`, `invocheck_worker_failures_total` | gateway | `worker` (its URL, or `local`) |
| `invocheck_callback_attempts_total`, `invocheck_callback_pending`, `invocheck_callback_oldest_pending_age_seconds` | all-in-one, gateway | `result` (`delivered`, `retry`, `failed`) |
| `invocheck_tenant_limit_refusals_total` | all-in-one, gateway | `limit` (`rate`, `upload`, `daily_quota`, `too_many_checks`): refusals by a [tenant limit](#tenant-limits-and-fair-scheduling); an upload cut off while its body is read (no `Content-Length`) is not counted |
| `invocheck_outbox_events`, `invocheck_outbox_batches`, `invocheck_outbox_oldest_age_seconds`, `invocheck_outbox_last_delivery_timestamp_seconds`, `invocheck_outbox_delivered_batches_total`, `invocheck_outbox_dropped_events_total` | all but measurement | |
| `invocheck_archive_bytes`, `invocheck_archive_objects`, `invocheck_archive_jobs` | all-in-one, gateway | `provider` |
| `process_start_time_seconds`, `go_goroutines`, `go_memstats_heap_alloc_bytes` | all | |

No label takes a value from a request unchecked: a tenant is labelled
only once it is resolved, the routes are a fixed set. A request whose
work ended because its client left (a timeout of the client, a closed
tab) is logged and counted with status 499 (`code` `4xx`), not as an error
of the server, so an alert on the 5xx answers does not fire for
clients that give up. The gauges of
queues, deliveries, outbox and archive are read from the databases at each
scrape. The compose file serves the metrics of each service on `:9100`
inside its network and publishes the gateway's on `127.0.0.1:9100`.
Example alerts (Prometheus rules) are in
[docs/server-design.md](docs/server-design.md), 2.14.

### API

The API is described in OpenAPI 3.1 in
[server/api/openapi.yaml](server/api/openapi.yaml); the server serves it
at `/openapi.yaml` on every host without a key, and the tenant panel
renders it under **API** (`/{tenant}/panel/api`). Client examples (curl,
Go, Python) and callback signature checks (Go, Python, Node.js) are in
[docs/api.md](docs/api.md).

Every request to a tenant's API needs an API key of that tenant, as
`Authorization: Bearer ick_...` or `X-API-Key: ick_...`. Without a key, or
with an unknown one, the answer is 401; with a revoked or expired key 403;
with the key of another tenant 404, as for an unknown or disabled tenant.

| Method and path | Effect |
|---|---|
| `GET /healthz` | `{"status":"ok"}` on every host; 503 when the database does not answer |
| `GET /openapi.yaml` | The OpenAPI description of the API, on every host, without a key |
| `POST /{tenant}/api/v1/check` | Checks the invoice and answers with the report |
| `POST /{tenant}/api/v1/jobs` | Queues the invoice as a job: 202 `{"id","status":"queued","url"}`, `Location` the job's URL; 429 `queue_full` when the queue is full, 429 `tenant_queue_full` when the tenant has `jobs.tenant_queue` jobs waiting. With `callback_url` a callback job |
| `GET /{tenant}/api/v1/jobs/{id}` | The job: `status` (`queued`, `running`, `done`, `failed`), times, summary, links, the `callback` delivery of a callback job, and when done the `report` (the JSON of `/check`) |
| `GET /{tenant}/api/v1/jobs/{id}/report.html` | The HTML report (409 `not_done` before; 404 `no_html` with `html=0`) |
| `GET /{tenant}/api/v1/jobs/{id}/invoice.xml` | The input, as a download (a PDF as `application/pdf`, `<id>.pdf`) |
| `POST /{tenant}/api/v1/jobs/{id}/mail` | Mails the job's result and HTML report to one address, for example the supplier's (`document.seller_email`); only with `notify.*` set; see [Report mails](#report-mails). `GET .../mails` lists the job's mails |
| `GET`, `PUT /{tenant}/api/v1/seller-contacts` | The tenant's [seller contacts](#seller-contacts): the address of a seller for its report mails and whether the automatic ones leave it out, and the user responsible for it (`{"seller","email","auto_mail","assignee"}`; `PUT` replaces by the seller's name or adds; `format=csv` a CSV file); `POST .../seller-contacts/import` sets those of a CSV file, all or none; `DELETE .../seller-contacts/{id}`; the addresses are used only with `notify.*` set |
| `GET`, `POST /{tenant}/api/v1/jobs/{id}/comments` | The job's [comments](#handled-checks), oldest first (`{"comments":[{"id","author","at","body"}]}`); `POST` `{"body"}` adds one (201; 400; 409 `too_many_comments`) and mails the job's assignee with `notify.*` |
| `DELETE /{tenant}/api/v1/jobs/{id}/comments/{comment}` | Deletes a [comment](#handled-checks) of the API key (204; 403 `not_author`; 404); in the history as `job.comment_delete` |
| `GET /{tenant}/api/v1/jobs/{id}/history` | The job's [history](#handled-checks), oldest first: `{"events":[{"at","kind","actor","detail","admin"}]}` (`kind` received, started, finished, failed, corrected, seller_assigned, comment or an audit action such as `job.handled`) |
| `POST /{tenant}/api/v1/jobs/bulk` | [Changes several jobs](#handled-checks) at once: `{"action":"handle\|reopen\|assign\|unassign\|comment\|delete","ids":[...],"note","email"}`, up to 200; 200 with `{"done","results":[{"id","result"}]}` |
| `PUT`, `DELETE /{tenant}/api/v1/jobs/{id}/assignee` | [Assigns](#handled-checks) the job to the tenant's enabled user `{"email"}` (200 with `{"email","at","by"}`; 400 `no_such_user`), or removes the assignment (204) |
| `PUT`, `DELETE /{tenant}/api/v1/jobs/{id}/handled` | Marks a finished job as [handled](#handled-checks) with an optional `{"note"}` (200 with the mark `{"at","by","note"}`; 409 `not_done` before), or opens it again (204); a valid check of the same invoice marks the invalid ones before it (`corrected_by`) |
| `GET`, `PUT /{tenant}/api/v1/auto-mail` | The tenant's [automatic report mails](#report-mails) of invalid checks (`enabled`, `submit_link`, `reply_to`; `since` read only); only with `notify.*` set |
| `POST /{tenant}/api/v1/submit-links` | Creates a [submission link](#submission-links) for a supplier (`{"name","days"}`; 201 with its `url` once); `GET` lists the tenant's links with their uploads, `DELETE .../submit-links/{id}` deletes one. Only where the links' pages are served (panel with share links) |
| `DELETE /{tenant}/api/v1/jobs/{id}` | Deletes the job and its files from the buffer: 204 (an archive made by retention stays until its date; files the buffer cannot remove at once, a shared provider out of reach, go with the sweep of files without their job, every six hours) |
| `GET /{tenant}/api/v1/jobs` | The tenant's jobs, newest first: `{"jobs":[...],"next":"<cursor>"}`; `limit` (1 to 200, default 50), `before=<next>` for the next page (the cursor is the last job's id and creation time, so it holds when that job is deleted meanwhile; a bare job id is taken too), `mode=sync\|poll\|callback`, `state=...`, `verdict=valid\|invalid\|reject\|unchecked\|problem` (problem: invalid or reject), `q=<text>` (at most 200 bytes: the invoice number, seller, buyer or file name contains it, ignoring case), `seller=<name>` (exactly, as `/sellers` lists it), `repeat=true\|false` (only the [repeats](#repeated-invoices), or none), `origin=direct\|mail\|link` (sent by the API or the panel, by the [e-mail ingestion](#e-mail-ingestion), or by a [submission link](#submission-links); a job of the last two has `origin`), `same_as=<job id>` (the checks of that job's invoice), `handled=true\|false` (only the [handled](#handled-checks) jobs, or the open ones; a handled job has `handled`), `assignee=<email>\|none\|any` (the jobs [assigned](#handled-checks) to that user, to nobody or to somebody; an assigned job has `assignee`). A repeat has `repeat_of`, the id of the first check of its invoice. Each job has `invoice` once checked: what the invoice says of itself (`number` BT-1, `issue_date` BT-2, `type_code` BT-3, `currency` BT-5, `seller` BT-27, `buyer` BT-44, `amount_due` BT-115), until it expires |
| `GET /{tenant}/api/v1/summary` | A week of the tenant's checks, as the [weekly summary](#e-mail-notifications) mails it: `{"week","from","to","checks","checks_week_before","verdicts","channels","sellers","seller_count","rules"}`, each list of `{"name","checks","problems"}` (sellers and rules at most 50); `week` an ISO week such as `2026-W49`, default the last complete one |
| `GET /{tenant}/api/v1/sellers` | The sellers of the tenant's done checks in the buffer: `{"sellers":[{"name","checks","valid","invalid","reject","unchecked","problem_percent","last_check","top_rules":[{"rule","checks"}]}],"total":N}`; `q` (in the name, ignoring case), `order=problems\|checks\|last\|name` (default problems: most invalid or rejected first), `limit` (1 to 1000, default 100). See [Sellers](#sellers) |

The invoice is the body (`Content-Type: application/xml` or `text/xml`, or
`application/pdf` for a PDF of ZUGFeRD / Factur-X) or the field `invoice`
of a `multipart/form-data` form. A PDF is recognised by its content; the
JSON then has `container` and findings of the source `pdf`, see
[ZUGFeRD and Factur-X in a PDF](#zugferd-and-factur-x-in-a-pdf). The
buffer and the archive keep the input as `invoice.xml` either way; the
API and the panel serve a PDF as `application/pdf`. Parameters, in the
query or as form fields: `lang=de|en` (default: the tenant's language,
`de` unless changed), `html=1` to add the
HTML report to the JSON as `html`. With `Accept: text/html` the answer is
the HTML report itself.

```bash
curl -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  --data-binary @invoice.xml 'http://localhost:8080/acme/api/v1/check?lang=en'
curl -H "Authorization: Bearer $KEY" -F invoice=@invoice.xml -H 'Accept: text/html' \
  http://localhost:8080/acme/api/v1/check > report.html
```

The answer is the `Report` of the library as JSON plus the id of the check
and the explanation of the verdict; the headers `X-Invocheck-Id` and
`X-Invocheck-Verdict` repeat them:

```json
{"id":"gfb2p2vsgudl2cv5nw5hpjwofm","format":"ubl-invoice","language":"en",
 "en16931":"CEN 1.3.16","valid":false,"verdict":"invalid",
 "findings":[{"rule":"BR-02","severity":"fatal","source":"en16931",
   "message":"An Invoice shall have an Invoice number (BT-1).",
   "location":"/Invoice[1]","billingLocation":"/BillingDocument[1]","line":3,"col":1}],
 "duration":17475173,"explanation":"The invoice does not conform to EN 16931."}
```

An invalid invoice is a 200 with the verdict `invalid`, as the CLI.

Asynchronous jobs take the same body and parameters; `html` defaults to
1 for a job (the HTML report is built for `report.html`), `html=0` saves
the time. `name=` (or the file name of the multipart field) is kept as the
job's `input_name`. Poll the job's URL until `status` is `done` (or
`failed`: the server could not check, for example after
`jobs.check_timeout`; an invalid invoice is `done` with the verdict
`invalid`):

```bash
URL=$(curl -s -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  --data-binary @invoice.xml http://localhost:8080/acme/api/v1/jobs | jq -r .url)
curl -s -H "Authorization: Bearer $KEY" http://localhost:8080$URL | jq .status,.verdict
curl -s -H "Authorization: Bearer $KEY" http://localhost:8080$URL/report.html > report.html
```

Every check, synchronous ones too (`mode` `sync`, id = `X-Invocheck-Id`),
is a job: a row in `main.db` and the files `invoice.xml`, `report.json`
and `report.html` in `data_dir/buffer/{tenant}/{job}/`. A job expires
`buffer.ttl` (or the tenant's TTL) after it finished; from then on its
URLs answer 410 `expired`, the list (`GET /jobs`, the panel) shows it as
`expired` (also while its files wait for a callback or an archive), and
the sweeper deletes its files; after
`buffer.keep_expired` the row goes too and the answer is 404. A job still
queued `buffer.ttl` after its submission (it waited that long for a
worker) is failed by the sweeper with an error that says so, and a
callback job gets its delivery, so no job ends without an answer. The queue is
in memory and rebuilt from the database on start, so jobs survive a
restart. A job of another tenant is 404, never 403.

#### Callbacks

A job with `callback_url` (in the query, as a form field, or as the header
`X-Callback-Url`) is a callback job: when it is done or failed, the server
POSTs the job to that URL, the JSON of `GET /jobs/{id}` with the `report`
but without `callback`. The tenant needs a callback secret first
(`tenant set-callback-secret`; without one the answer is 400
`no_callback_secret`); a URL that is not allowed is 400
`bad_callback_url`. Each request carries:

```
Content-Type: application/json
X-Invocheck-Job: <job id>
X-Invocheck-Attempt: <1, 2, ...>
X-Invocheck-Timestamp: <unix seconds>
X-Invocheck-Signature: v1=<hex HMAC-SHA256 of "<timestamp>.<body>" with the tenant's callback secret>
```

A 2xx answer within `callback.timeout` delivers it; anything else
(another status, a redirect, no answer) is retried after the waits of
`callback.schedule` and then given up as `failed`. Deliveries are rows of
the database and continue after a restart; the job's files stay until its
delivery has ended, even past its TTL. `GET /jobs/{id}` shows the
delivery as `callback`: `state` (`waiting` while the job runs, `pending`,
`delivered`, `failed`), `attempts`, `max_attempts`, `next_at`, `last_at`,
`last_status`, `last_error`, `done_at`. The receiver should answer quickly
and do its work afterwards, and treat a second delivery of the same job
id as a repeat (an answer lost on the way is retried).

`POST /api/v1/jobs/{id}/callback` (and `/batches/{id}/callback`) makes
an ended delivery, `delivered` or `failed`, again: pending, due now, with
the full schedule and `X-Invocheck-Attempt` from 1, signed with the
current secret; the answer is 202 with the new `callback` state. It
works while the job is before its expiry (410 `expired` after); 409
`no_callback`, `not_done` or `delivery_pending` otherwise. The tenant
panel's Callbacks page does the same.

`GET /api/v1/jobs/{id}/callback` (and `/batches/{id}/callback`) answers
the `callback` state with its `history`: each attempt, newest first, with
`attempt` (from 1 again after a redelivery), `at`, `status` (left out
without an answer), `error`, `duration_ms` and the `state` after it. The
newest 50 attempts of a delivery are kept, deleted with the job or batch
(migration 0039). The job and batch pages of the panel show the same
table under "History of the attempts".

`POST /api/v1/callbacks/test` with `{"url": "..."}` checks a receiver
before the first callback job: one signed test delivery at once, without
a job or retries, with `X-Invocheck-Test: test_<id>` in place of
`X-Invocheck-Job` and a body `{"event":"test","id","tenant","sent_at","message"}`.
The answer is 200 with `delivered`, `status`, `error`, `duration_ms`
and what was sent (`body`, `timestamp`, `signature`), also when the
receiver refused or did not answer; 400 `bad_callback_url`, 409
`no_callback_secret`, 429 `too_many_tests` (5 at once, then one a minute
per tenant, counted across the gateways on PostgreSQL). The Callbacks
page of the panel has the same form (audit log `callback.test`, the URL
without its query).

Verify the signature over the raw body before parsing it, and reject old
timestamps, for example in Go:

```go
func verify(secret string, r *http.Request, body []byte) bool {
	ts, err := strconv.ParseInt(r.Header.Get("X-Invocheck-Timestamp"), 10, 64)
	if err != nil || time.Since(time.Unix(ts, 0)).Abs() > 5*time.Minute {
		return false
	}
	m := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(m, "%d.", ts)
	m.Write(body)
	want := "v1=" + hex.EncodeToString(m.Sum(nil))
	return hmac.Equal([]byte(want), []byte(r.Header.Get("X-Invocheck-Signature")))
}
```

or in a shell: `printf '%s.%s' "$TS" "$BODY" | openssl dgst -sha256 -hmac "$SECRET"`.

The server guards against requests into the network it runs in: the URL
must be `https` (`callback.allow_insecure` allows `http`), without user
information; the host is resolved before every attempt and every address
must be public (not loopback, private, link-local such as the cloud
metadata address, unique-local, multicast, CGNAT, documentation or other
special ranges) unless `callback.allow_private` or the address is in
`callback.allow_networks`, and never in `callback.deny_networks` (an
IPv4-mapped network there counts as its IPv4 network); `0.0.0.0/8`, `::`
and addresses with an IPv6 zone are refused in every case; the connection goes to
the address that was checked; redirects are not followed; no proxy from
the environment is used; at most 64 KiB of the answer are read. With
`tenant set-callback-hosts` a tenant's callbacks are restricted to the
hosts listed (`.example.com` allows its subdomains).

Errors
are JSON `{"error":{"code","message"}}`: 400 for an empty invoice or a bad
parameter, 401/403/404 for API keys as above, 404 for an unknown tenant or path, 413 over `http.max_body`,
415 for another content type (and 413 over the tenant's upload limit), 503 `sync_timeout` (with `Retry-After`)
when the check takes longer than `http.sync_timeout`, 503 `busy` (with
`Retry-After`) beyond `http.max_uploads` uploads at once or the tenant's share of them, 503 `unavailable`
(with `Retry-After`) while the database cannot be read to look the tenant,
the shared API key's tenant or the API key up (not 404 or 401, which a client may take
as final), 410 `expired` for an
expired job, 429 `queue_full` or `tenant_queue_full` (with `Retry-After`) for a full queue or a full share of the tenant,
429 `tenant_rate_limited`, `daily_quota` or `too_many_checks` (with `Retry-After`) beyond the
tenant's [limits](#tenant-limits-and-fair-scheduling), 400
`no_callback_secret` or `bad_callback_url` for a callback job that cannot
be.

### Security

- **Input.** The library refuses DTDs (any `<!DOCTYPE`) and entity references,
  elements nested more than 10,000 levels deep and elements of more than
  10,000 attributes, reads no
  files and bounds the input (`http.max_body`, also the largest invoice)
  and its nodes (`http.max_nodes`, which bound the tree a check holds);
  at most `http.max_uploads` large bodies of authenticated requests are
  held at once (503 `busy` beyond), so their memory stays below about
  `max_uploads` × `max_body`, and a form read before any login is capped
  at 64 KiB;
  checks are bounded by `http.sync_timeout` and `jobs.check_timeout`.
- **Tenants.** Every query is scoped by the tenant of the address (path or
  subdomain), never by an id from the request; another tenant's job,
  archive, user or key is 404, a key of another tenant is 404, and a
  session is valid only at its tenant's address
  (`TestTenantIsolation`).
- **Secrets.** Passwords are stored as Argon2id hashes, API keys and
  sessions as SHA-256 hashes, and shown once. The log holds ids, never
  keys, passwords, secrets, `Authorization` headers or e-mail addresses at
  `info`.
- **Panels.** Session cookies are `__Host-`, `Secure`, `HttpOnly`,
  `SameSite=Lax`; every form has a CSRF token; the pages are sent with
  `Content-Security-Policy: default-src 'self'; base-uri 'none';
  form-action 'self'; frame-ancestors 'none'; object-src 'none'`,
  `X-Frame-Options: DENY`, `Referrer-Policy: same-origin` and `nosniff`,
  and need no script and no inline style. The HTML report is sent with
  `default-src 'none'; style-src 'unsafe-inline'; img-src data:` (in the
  panel additionally `sandbox`, framed by the panel only).
- **Rate limits.** Logins: 5 attempts per user and minute and a burst of
  20 per client address (one more every 6 s; IPv6 by /64); the client
  address is the peer, or behind a proxy in `http.trust_proxy` the last
  address of `X-Forwarded-For` that is not a trusted proxy; if there is
  none (clients in a trusted network behind the proxy), the last
  address, the one the proxy saw, not an earlier one the client may have
  sent itself. A hop that is no address, or one with an IPv6 zone, ends
  the search; if the last address is such a hop, the proxy is the
  client. Behind two trusted proxies in a row, clients in a trusted
  network share the outer proxy's limits. API:
  `http.rate_per_key` per API key (off by default).
- **Outbound requests.** Callbacks and OIDC providers must be public
  `https` hosts unless allowed otherwise (`callback.allow_*`,
  `oidc.allow_*`); a callback connects to the address that was checked
  and follows no redirects.
- **Deployment.** The image is `scratch` with the static binary, user
  65532, for a read-only root filesystem with `/tmp` as tmpfs and the data
  directory as a volume; the compose file adds no capabilities,
  `no-new-privileges`, memory, CPU and process limits and a stop grace
  period longer than `http.shutdown_timeout`. The systemd unit runs as the
  system user `invocheck` with `ProtectSystem=strict`, a system call
  filter, no capabilities, `PrivateUsers=` and memory and task limits
  (`systemd-analyze security`: 1.1).

### Load test

`invocheck-server loadtest` fires concurrent checks with a mix of
invoices (by default every invoice of `tests/scenarios`, so run it in
the root of the repository) and prints their rate and latencies per
mode: synchronous checks (`POST /check`) and jobs polled until they end
(`POST /jobs`, `GET /jobs/{id}`), with the verdicts and the failures by
status and code.

```sh
cd server && go build -o /tmp/ics ./cmd/invocheck-server && cd ..
# A server of its own in this process: temporary data_dir, a tenant
# without limits; -cpuprofile/-memprofile profile it. Whatever -config
# says, it runs all-in-one with nothing leaving the process: no remote
# workers, no measurement server, no other storage provider, no metrics.
/tmp/ics loadtest -c 8 -n 300 -async 0.5 -cpuprofile cpu.out
go tool pprof -top -cum /tmp/ics cpu.out
# A running server, e.g. the compose stack (the key of a tenant).
/tmp/ics loadtest -url http://localhost:8080/acme/api/v1 -key ick_... -c 16 -d 60s
```

`-c` is the number of clients with one check at a time each, `-n` the
checks in all and `-d` the longest run, `-async` the share of polled
jobs, `-callback` that of callback jobs (their callbacks go to a
receiver of the run on `-callback-listen`, which the server reaches at
`-callback-url`), `-large N` adds a copy of the first invoice with N more
lines to the mix, a PDF in `-invoices` is sent as `application/pdf`, and
`-workers` sets the slots of the server in the process (`jobs.workers`).
The table shows per mode (sync, async for polled jobs, callback) the
latency percentiles and, for jobs, the wait: the latency less the time
of the check (`duration_ms`), that is the time in the queue and until
the client learnt of the end.

`-profile tenants` loads several tenants at once (for `-d`, 30 s by
default): `noisy` with `-c` clients, `quiet-1` to `quiet-3` with one
client each and 250 ms between their checks, and a burst of `-c` more
clients on `quiet-1` after a third of the run; each sends half its
checks as jobs (with a receiver, a fifth as callback jobs), and the
table has a row per tenant and mode. In the process it creates the
tenants with callback secrets and keeps the configured upload slots and
queue places; against a stack `-url` holds `{tenant}` and `-keys` names
each tenant's key. [`deploy/ha/load.sh`](deploy/ha/load.sh) runs it
through the balancer of the HA stack and then measures how long each
gateway takes to apply a changed limit.

```sh
/tmp/ics loadtest -profile tenants -c 8 -large 2000 -lang en
/tmp/ics loadtest -profile tenants -c 32 -async 0 -callback 0 -d 20s   # a noisy tenant of sync checks
HA_CLIENTS=8 HA_DURATION=30s deploy/ha/load.sh
```
`-config` applies to the server in the process, but its data_dir,
rate limits, tenant limits and queue sizes are replaced.

What it found (4 CPUs shared with other work, so the numbers vary by a
third from run to run; the mix of 733 invoices, 8 clients, half jobs):

| Server | Checks a second | Sync p50 | Job p50 |
|---|---|---|---|
| `jobs.workers` 2 (the old default) | 17 | 230 ms | 570 ms |
| `jobs.workers` 4 (the default on 4 CPUs) | 33 to 45 | 125 to 160 ms | 240 ms |

The compose stack (a gateway, two workers with 2 CPUs and 2 slots each,
on the same 4 shared CPUs) did 17 checks a second with 8 clients (sync
p50 370 ms, job p50 490 ms) and no failures; the gateway used 30 MB afterwards,
the workers about 450 MB each.

The checks are bound by the CPU; SQLite, the HTTP layer and the job
queue take a few percent of it. Of the check, go-xslt's run of the
stylesheets takes most, above all the Schematron of ZUGFeRD: the 262
invoices with that CIUS take 190 ms on average, the others 20 to 25 ms.
[docs/go-xslt-notes.md](docs/go-xslt-notes.md) has the details for the
engine (an index of templates per mode made them three times faster in
an experiment).

### Capacity and sizing

Measured with `loadtest -profile tenants` (8 December 2026) on 4 shared
CPUs, so runs differ by up to a third; the mix is every invoice of
`tests/scenarios` plus one with 2000 more lines, half of the checks
jobs, a fifth of those callback jobs.

| Setup | Load | Checks a second | Sync p50 / p95 | Job p50 / p95 | Job wait p95 |
|---|---|---|---|---|---|
| One node, SQLite, `jobs.workers` 4 | noisy 8 clients, 3 quiet, burst | 27 | 275 / 690 ms | 400 ms / 1.2 s | 0.9 to 1.0 s |
| HA: 2 gateways × 2 workers, PostgreSQL, MinIO, Caddy | the same | 29 | 270 / 640 ms | 355 / 830 ms | 0.7 s |
| One node, noisy tenant of 32 sync clients | quiet tenants before the fix | 21 to 42 | quiet 0.8 to 1.4 s | quiet 1 to 3 s | |
| the same | after (slots in turn per tenant) | 21 to 38 | quiet 0.2 to 0.3 s | quiet 0.3 to 0.6 s | |

- **Throughput** follows the CPUs given to checks, about 7 checks a
  second per CPU for this mix (an XRechnung or UBL invoice costs 20 to
  25 ms, a ZUGFeRD one about 190 ms); the database, the buffer in S3 and
  the balancer took little: PostgreSQL stayed under half a CPU and idle
  between queries under full load. Two gateways on the same CPUs gave
  what one node gave; they add availability, and throughput only with
  more CPUs.
- **Fairness.** The queue of jobs is round robin by tenant, and since
  this run so are the check slots of a process (sync checks and job
  runners), so a tenant flooding sync checks no longer holds back the
  others by all of its own; quiet tenants' jobs waited no longer than
  the noisy tenant's in every run. In the HA stack under the flood of
  sync checks (2 slots per gateway, the CPUs saturated) the quiet
  tenants' few sync checks still took 1 to 2 s, about what the noisy
  tenant's took; the same server in one process on the same PostgreSQL
  showed the fair numbers above, so this is open. A per-tenant
  `concurrent` limit bounds a noisy tenant outright.
- **Upload slots** (`http.max_uploads`) were never short: bodies up to
  64 KiB take none, and of the mix only the large invoice took one.
- **Limits across gateways.** A changed limit of a tenant reached both
  gateways within the 5 s of their caches: 0.9 to 5.0 s after the
  change in six rounds, the two gateways within 0.2 s of each other
  (`deploy/ha/load.sh`).
- No run had a failed check (no 429, 503 or failed job).

Recommended settings:

| Deployment | Shape | Settings |
|---|---|---|
| Small (one office, up to ~5 checks a second at peak) | one all-in-one node, SQLite, 2 to 4 CPUs, 2 GB | `jobs.workers` 0 (the CPUs), the defaults otherwise; `tenant_limits.concurrent` about half the slots if tenants share it |
| Medium (many tenants, ~5 to 30 checks a second) | one node with 8 to 16 CPUs, or a gateway with remote workers (`workers.slots` = their CPUs, about 500 MB each) | `jobs.tenant_queue` a quarter of `jobs.queue`; `concurrent` per tenant about a quarter of all slots; `http.max_uploads` 16; callbacks for large invoices (`http.sync_timeout` stays 60 s) |
| Large or HA (above ~30 checks a second, no single point of failure) | 2 or more gateways on PostgreSQL, buffer in S3, measurement on PostgreSQL, behind a balancer; checks on remote workers or in-process (`jobs.workers` = CPUs of each gateway) | as medium; size the CPUs for the peak at ~7 checks a second per CPU plus a third; PostgreSQL 2 CPUs suffice for that; keep the limits' caches (5 s) in mind when changing a tenant's limit |

### High availability

Several gateways (or all-in-one processes) can serve one deployment
behind any HTTP load balancer, without sticky sessions; a gateway keeps
no state that another needs. What they share:

| Piece | Setting | Shared how |
|---|---|---|
| Main database | `database.driver: postgres`, `database.dsn` | tenants, users, sessions, keys, the job queue (claimed under leases), rate limits, audit log |
| Job buffer | `buffer.provider` (s3, sftp, or fs on a shared volume) | inputs and reports of the jobs, so every gateway serves every report; sealed with `blob.encryption` |
| Archive | `blob.providers` | as for one node |
| Measurement | `measurement.database` on PostgreSQL, or `measurement.url` to measurement servers on one PostgreSQL | every check counted once |

The gateways keep the time of the PostgreSQL server (each measures its
offset at the start and every minute and warns at the start when its own
clock is more than 2 s off), since the leases below are written by one
gateway and compared by another. A gateway that dies hands its running jobs to the others once their
lease ran out (30 s); one that stops hands them back at once. The
periodic tasks (lease recovery, buffer expiry, retention, panel sweep)
run on one gateway at a time under a leader lease (shown on the admin
status page); a finished job is archived by the gateway that ran it,
and the retention sweep takes only jobs that finished ten minutes ago
or earlier (one whose archiving failed). The limit of checks at once per tenant (`concurrent`) holds
across the gateways: each gateway keeps a row per tenant of the checks it
runs (a dead gateway's are free after 30 s), and a job of a tenant at
its limit waits in the queue. Still per gateway: the number of tenant
exports written at once (two per gateway; one export per tenant at a
time across the gateways). `deploy/ha/compose.ha.yml`
is an example with PostgreSQL, MinIO, two gateways and Caddy, and
`deploy/ha/run.sh` its test (see [Tests](#tests)); an existing single
node moves its databases with `db copy` (see "Moving from SQLite to
PostgreSQL" above).

### Known limits of the server

- **One main instance.** The all-in-one process (or the gateway) holds
  the tenants, sessions and jobs in its database; the waiting jobs are
  the queued rows of the jobs table, which the runners claim. On SQLite
  the process is the only one: after a restart the jobs its stop cut off
  are queued again at once (up to `jobs.max_attempts`). On PostgreSQL
  (`database.driver`) the queue is shared: several gateways may claim
  from it, each claimed job is held under a lease (30 s, renewed while
  the check runs), a job whose gateway died is queued again once its
  lease ran out, and a gateway that stops hands its running checks back
  at once. This is the high-availability design (milestones H1 to H9 in
  [docs/server-design.md](docs/server-design.md); see [High
  availability](#high-availability)): several gateways need one job
  buffer (`buffer.provider`), and the limit of checks at once per tenant
  is counted across them. The rate limits (per tenant, per API key, logins) are
  shared on PostgreSQL: each gateway's buckets in memory and then a
  counter in the database per fixed window (a minute for a tenant or
  API key, five minutes per user and two per address for logins), so
  across the edge of two windows a client can get up to twice its limit.
  Workers can be added.
- **No worker for long, no job.** When a gateway has no healthy worker,
  an asynchronous job waits for one for `jobs.no_worker_wait` (10 min)
  after its submission and then fails ("the check could not be done");
  the client submits it again.
- **Shared capacity.** Tenants share the check slots, the queue and the
  callback slots. One tenant is held back by the rate per API key
  (`http.rate_per_key`, off by default), its share of the queue (`jobs.tenant_queue`, off
  by default), half the callback slots while others wait, and the
  [limits](#tenant-limits-and-fair-scheduling) an administrator sets for it.
  The runners take the tenants' jobs in turn (round robin), without
  weights per tenant; synchronous checks are not queued and take the
  check slots in the order they come, bounded per tenant only by its
  limit of checks at once. The limits are in memory of the gateway
  (or all-in-one) process, except the daily counts in `main.db` (and,
  on PostgreSQL, the shared rates and checks at once).
- **Best-effort measurements.** Counted checks go through a durable outbox
  and batches with idempotent ids, but a batch older than
  `measurement.max_age` or beyond `measurement.max_events` is dropped
  with a warning, and events of a process that dies before appending them
  are lost. A check carries its id (the job id) to its event, and the
  measurement database counts an id once, so a check retried on another
  worker after its answer was lost, or a job checked again after a crash,
  counts once (an event of a worker older than this, without the id,
  still counts again). The statistics are for an overview, not for
  billing.
- **Time of a check.** Some rules of the CEN artefacts take time
  quadratic in the number of repeated elements: 8000 notes in one invoice
  (190 KB) take about 4 seconds, and an input within `http.max_nodes`
  can take far longer. `http.sync_timeout` and `jobs.check_timeout` stop
  such a check (the engine honours the deadline while the rules run), so
  it holds one check slot for at most that long.
- **Retention** archives a job when it is done; a provider that is down at
  that moment is retried by the sweeper (once per sweep: after its first
  failure the sweep leaves its other jobs for the next one), but there is no replication.
  Encryption at rest is optional (`blob.encryption`); the job buffer in
  `data_dir/buffer` and `main.db` are not encrypted by invocheck (a buffer
  in `buffer.provider` is).

## Tests

```bash
go test ./...                       # everything but the app
go test -race ./...                 # with the race detector
cd cmd/invocheck-app && go test ./  # the app without its window
cd server && go test -race ./...    # the server, its own module
```

The storage providers' conformance suite runs against `fs`, an
in-process SFTP server and an in-process fake of the S3 API every time,
and against a real S3 server when
`INVOCHECK_TEST_S3_ENDPOINT` is set, for example against the MinIO of the
compose file published on a local port:
`INVOCHECK_TEST_S3_ENDPOINT=127.0.0.1:9000 INVOCHECK_TEST_S3_ACCESS_KEY=...
INVOCHECK_TEST_S3_SECRET_KEY=... go test ./blob` in `server/` (bucket
`INVOCHECK_TEST_S3_BUCKET`, default `invocheck`; `INVOCHECK_TEST_S3_SECURE=true`
for TLS). The test writes below a fresh prefix and deletes what it wrote.

The tests of the store and of the packages on top of it (API, panels,
jobs, callbacks, limits, retention) run on SQLite, and on PostgreSQL
instead when `INVOCHECK_TEST_PG` holds a DSN; each test creates a schema
of its own and drops it at the end. CI runs them on both: the whole
suite with the race detector on SQLite, then these packages again against
a PostgreSQL service container of the oldest version supported (13), so
SQL that only a newer version takes fails there. Locally:
`docker run -d --rm -p 55432:5432 -e POSTGRES_PASSWORD=pw postgres:17-alpine`,
then `INVOCHECK_TEST_PG='postgres://postgres:pw@localhost:55432/postgres?sslmode=disable' go test ./...`.
The tests of backup and restore stay on SQLite.

`deploy/ha/run.sh` tests high availability (the job queue, the shared
job buffer, the measurement database and the limits of checks at once
on PostgreSQL): it builds the
image (`HA_SKIP_BUILD=1` skips that), brings up
`deploy/ha/compose.ha.yml` (PostgreSQL, two all-in-one gateways sharing
it and a job buffer in MinIO (`buffer.provider`), and Caddy as the
balancer on port 8090), creates a tenant and a key with the CLI, submits jobs
through the balancer, kills one gateway with SIGKILL and expects every
job done once its leases ran out (about 30 s), then starts it again,
stops the other gracefully and expects the jobs submitted meanwhile done
too, and a sync check through the balancer; both gateways' checks
counted in the one measurement database; and a load test through the
balancer (`invocheck-server loadtest`, built on the host with Go; 12
clients, 240 checks, half jobs; `HA_SKIP_LOAD=1` skips it) with a limit
of two checks at once for the tenant, expecting the slots in the
database never above two, sync checks beyond them refused with 429
`too_many_checks` and every job done. Where Docker Hub refuses
pulls, `HA_CADDY_IMAGE=mirror.gcr.io/library/caddy:2.8-alpine` and
`HA_POSTGRES_IMAGE=mirror.gcr.io/library/postgres:17` name other
registries (`HA_MINIO_IMAGE` the MinIO image, by default
`bitnamilegacy/minio`, which holds the server and `mc`); behind a
TLS-intercepting proxy pass its CA with
`HA_BUILD_CA=/path/ca.crt`.

`deploy/ha/load.sh` loads the same stack (with
`deploy/ha/compose.load.yml`: each gateway also on a port of its own,
`HA_WORKERS` checks at once per gateway, callbacks to the host allowed)
with `loadtest -profile tenants` through the balancer and then measures
how long each gateway takes to apply a changed limit of a tenant; it
uses the image `run.sh` built. Results are in [Capacity and
sizing](#capacity-and-sizing).

`deploy/e2e/run.sh` tests the compose stack end to end (Docker with
compose and Go on the host): it builds the image, brings up
`deploy/docker-compose.yml` with the overrides of
`deploy/e2e/compose.e2e.yml` (callbacks to the host allowed, MinIO on
`127.0.0.1:19000`, short health and batch intervals) as project
`invocheck-e2e` with fresh volumes, runs the S3 conformance test above
against its MinIO and then `go test -tags e2e ./e2e` in `server/`, and
tears the stack down (`E2E_KEEP=1` leaves it running). The test creates
an admin, three tenants and their API keys with the CLI in the gateway's
container, sets retention to MinIO and to SFTP in the admin panel, runs a
sync check, a job with polling and a job with a callback to a receiver in
the test (it verifies the signature), compares the usage page with the
objects in MinIO and the files on the SFTP server, waits for the
statistics of two countable checks of one document and one that is not
countable (3 checks, 2 countable, 1 not countable, 1 document), kills
the measurement server and checks that the checks made meanwhile count
once it is back, kills `worker1` to check that sync checks and jobs go
to `worker2` and that `worker1` comes back, and expects every check in
the statistics. Where
`minio/minio` cannot be pulled (MinIO no longer publishes community images
on Docker Hub) the script uses `bitnamilegacy/minio` through
`deploy/e2e/compose.minio-legacy.yml` (or set `E2E_MINIO=legacy`); behind
a TLS-intercepting proxy pass its CA with `E2E_BUILD_CA=/path/ca.crt`
(a build secret of `deploy/Dockerfile`, kept out of the image).
`E2E_ENCRYPT=1` runs the stack with encryption at rest (the gateway's
`compose-server.yaml` plus `blob.encryption` with a random master key):
the test then expects every object in MinIO and on the SFTP server to be
sealed, and the usage to count the sealed bytes, while downloads and the
export give the plaintext. `E2E_MAIL=1` adds the GreenMail service of
the compose profile `mail` (`deploy/e2e/compose.mail.yml`): an owner
configures acme's mailbox in the panel, a mail with an invoice is sent
to it, and the test expects the check and the answer in the sender's
mailbox. The gateway must be free on port 8080.

The server's tests (`server/app`) include three that guard properties
rather than features: `TestTenantIsolation` walks every route the API,
the tenant panel and the admin panel register (they report them) with two
tenants and asserts that one never reaches the other's jobs, archives,
users, keys or pages, and fails on a new route it cannot fill in;
`TestReportCSP` checks the HTML report as served by the API and the
panel, and the panel pages, against their Content-Security-Policy (no
scripts, handlers, external resources or inline styles where forbidden);
and after the whole run, `TestMain` greps every info line the servers of
the tests logged for API keys, passwords, secrets, `Authorization` values
and e-mail addresses, and fails the run if it finds one.

- `tests` checks the schema of the structure, the mappings and the HTML view
  on their own: every case of `tests/cases` has the structure, a round trip
  through every mapping, and that the view shows every value and its path.
- `tests/cases` holds BillingDocuments, one directory per rule of EN 16931,
  the source of `tests/ubl` and `tests/cii`, which must be what the mappings
  write from them (rewrite them with
  `go test -run TestSyntaxCases -update-cases`; the cases a syntax cannot
  hold are listed in `syntaxcases_test.go`). The findings of every case in
  UBL and CII are kept in `testdata/en16931-cases.txt`, rewritten with the
  same flag; review its diff. A valid case must have no error of CEN, an
  invalid one an error, except the cases CEN reads otherwise, listed with
  their reason: five valid CII cases CEN rejects (BR-E-01, and BR-AF-05/06/07
  for an IGIC rate of zero, although its text allows zero) and sixteen
  invalid cases CEN accepts (for example a VAT amount off by one, which
  BR-CO-17 tolerates, or a full card number, a warning in BR-51).
- `TestCENOneToOne`: invocheck reports exactly what the stylesheet of CEN
  reports, on all cases.
- A round trip: every valid case is mapped to UBL and CII, checked by
  invocheck, and must be valid (but for the cases above) and come back with
  the same values.
- `tests/invocheck` holds the cases of the rules of invocheck, in UBL and
  CII: for every state a valid VAT identifier, one with a wrong check
  character (BR-INVOCHECK-2) and one with a wrong structure
  (BR-INVOCHECK-1), plus separators, a state outside the EU, the buyer, and
  an invoice with findings of all stages. An invalid case must report exactly
  the rule of its directory and of a `rules` comment (warnings only where
  expected).
  Most cases are generated, made-up VAT identifiers with the right check
  character; rewrite them with `go test -run TestInvocheckCases -update-invocheck-cases`.
- `tests/scenarios` holds made-up invoices of whole business cases, one
  directory each: a domestic invoice with five lines in S 19 %, S 7 %, E and
  Z, allowances and charges on document and lines, a prepaid amount and
  rounding; reverse charge (AE); an intra-community supply (K) paid by SEPA
  direct debit; an export (G) in US dollars with the VAT in euro (BT-6,
  BT-111) paid by card; a small business with only a tax number (BT-32); an
  association not subject to VAT (O) with neither VAT identifier nor tax
  number; IGIC of the Canary Islands (L) at two rates; IPSI of Ceuta (M);
  a hotel bill in the profile BASIC of ZUGFeRD (CII); a credit note; the advance payment
  invoice (386) the domestic invoice deducts; a claim sold to a factoring
  company (payee, BG-10); a foreign seller with a tax representative
  (BG-11), which the server cannot count, whose variants leave out the
  representative's VAT identifier, name and address (BR-56, BR-18, BR-19)
  or its country (BR-20); an XRechnung with direct debit
  and attachments, and an XRechnung credit note; a corrected invoice (384)
  with the tax point as a code (BT-8), line allowances and charges and
  classified items; a self-billed invoice (389) of a seller with only a
  tax number; an XRechnung paid by SEPA credit transfer with a cash
  discount (Skonto) in the payment terms; a domestic invoice in US dollars
  with the VAT total in euro, and `resend-duplicate`, the same invoice sent
  again with the VAT identifier and number written differently (one
  document for the server); a wholesale invoice with prices of four
  decimals, a returned item (negative quantity) and rounding to five cents;
  a French invoice at 20 %, 10 % and 5.5 % paid by card in advance, so
  nothing is due; an XRechnung partial invoice (326) of a construction
  firm with tender, project and billed object references and the first
  partial invoice as preceding invoice; an invoice of an electrical
  wholesaler that names every reference of the order (BT-13 to BT-16,
  BT-19, per line BT-132, BT-133 and an object identifier BT-128), with a
  seller with both VAT identifier and tax number, a price per 100 metres
  and the document number of the domestic invoice from another seller (a
  key of its own); an Irish invoice with zero-rated goods (Z) besides 23 %
  and 13.5 %, item attributes and a deposit paid in advance; a credit note
  in Polish zloty under reverse charge (AE) with the VAT total in euro and
  a Polish buyer, whose VAT identifier with a wrong check digit breaks
  BR-INVOCHECK-2; an XRechnung of a medical laboratory with tests exempt
  from VAT (E) besides goods at 19 %, paid by credit card, from a seller
  with only a tax number; construction work under domestic reverse charge
  (§ 13b UStG, AE) from a seller with only a tax number to a buyer with
  only a register number, with an advance payment deducted; a cancellation
  written as an invoice (380) with negative quantities and totals; an
  XRechnung of a caterer at 19 % and 7 % paid to a payee (BG-10) other than
  the seller, delivered to a named place with a location identifier; an
  Italian invoice to a municipality under split payment (B) at 22 % and
  4 %, written for Peppol BIS because the profiles of ZUGFeRD do not allow
  the category B; an XRechnung for a yearly software subscription billed
  in advance, with an invoicing period (BG-14), a line allowance and a
  document allowance and charge with percentages and reason codes, whose
  variants break rules of Peppol that XRechnung takes over (an allowance
  amount that is not its percentage of its base, a line period outside
  the invoicing period); a press, spare parts and freight delivered to
  Austria as an intra-community supply (K) and its installation there under
  reverse charge (AE) in one invoice, with a gross price and price
  discount, a classified item with its country of origin and an advance
  payment deducted; the yearly settlement of a municipal utility for a
  household, electricity at 19 % with a price per 100 kWh (base quantity)
  and water at 7 %, whose monthly deposits collected by direct debit exceed
  the total, so the amount due is negative (a refund); an invoice in Swiss
  francs to a Swiss buyer with exported goods and packaging (G) besides a
  training taxable in Germany at 19 %, so the VAT total in euro (BT-111) is
  not zero; a web shop order of a consumer paid in advance through an
  online payment service (68), with the shipping split between 19 % and 7 %
  as two document level charges and delivery to a parcel locker; a
  credit note in the profile BASIC (CII) for returned goods at 19 % and 7 %
  with a restocking fee deducted; a Dutch wholesale invoice at 21 % and
  9 % that names parties, items and the delivery location by schemes (GLN,
  KvK, Dutch VAT number, GTIN, HS), whose variants use schemes and a
  country code of no list and a Dutch VAT identifier with a wrong check
  digit; a debit note (383) for default interest and a dunning fee, not
  subject to VAT (O), from a seller that gives only its tax number there; a
  Swedish conference centre in kronor with lodging at 12 %, the room and
  wine at 25 % and the course exempt as education (E) with an exemption
  code, paid to a Bankgiro account (no IBAN); the XRechnung final
  construction invoice (877) after the partial invoice, with a contractual
  allowance of 3 % and the payments of both partial invoices as prepaid
  amount; a Belgian beverage wholesaler's invoice at 21 % and 6 % settled
  by clearing (97), with delivery costs and returned empties as document
  level charge and allowance and register numbers of the scheme 0208; a
  credit note in pounds sterling for exported goods sent back from the
  United Kingdom (G), with the VAT total in euro and the refund by a
  transfer outside SEPA (30) to the buyer's account; a plumber's invoice
  to a household in the profile BASIC from a seller with only a tax
  number and a register number, with the labour costs for § 35a EStG in a
  note, whose CII variants use what BASIC leaves out (item attributes, the
  seller's item identifier, the account name); a domestic Austrian invoice
  of a garden centre at 20 %, 13 % and 10 % with a line allowance and a
  delivery charge; a stand builder's invoice to an Austrian exhibitor after
  a trade fair with five VAT categories in one document (AE, K, G, S and
  E), line and document level allowances and charges with percentages, a
  price per 100 pieces, a VAT amount rounded half up and a deposit
  deducted; an XRechnung credit note of a school caterer that corrects the
  prices of three monthly invoices in one document, with a period per
  line, VAT at 7 % and 19 % rounded half up, the refund to the buyer's
  account and a seller with only a tax number (CII holds the preceding
  invoice, BG-3, only once, so the mapping to CII refuses more); an
  XRechnung corrected invoice (384) of a conference hotel to a federal
  authority, paid at check-out with a purchase card (48), with an embedded
  PDF and PNG and a linked contract, whose variants mix up the payment
  means and their data (BR-DE-23 to BR-DE-25); `resend-tax-number`, the
  credit note of the caterer sent again as a plain invoice of EN 16931
  with the tax number and the document number written differently (one
  document for the server); a domestic Czech invoice in euros with the
  VAT total again in koruna (BT-6, BT-111), the date of the taxable supply
  (BT-7) and books at 0 % (Z) besides 21 % and 12 %; hydraulic parts
  from Germany to Northern Ireland, an intra-community supply (K) to a
  buyer with a VAT identifier of the prefix XI and an address in GB, with
  the freight as a charge in K; a carpenter's final invoice to a
  household with hours in quarter hours, a line allowance and a document
  level charge in percent that both need rounding, two instalments as
  prepaid amount and a negative rounding amount to a whole euro; an
  XRechnung of a district heating supplier to a municipality collected by
  SEPA direct debit by a billing service as payee, with the creditor
  identifier of the payee, whose variants leave out the creditor
  identifier, the debited account and parts of the delivery address
  (BR-DE-10, BR-DE-11, BR-DE-30, BR-DE-31); a wine merchant's invoice
  with lines worth nothing, a discount in kind as a line allowance of
  100 % and free samples at a price of 0.00, besides deposits at 19 % and
  food at 7 %; a self-billed credit note (261) of a recycling plant for
  scrap metal under domestic reverse charge (§ 13b UStG, AE), weighed in
  tonnes with an allowance for impurities; a monthly rent invoice of a
  landlord with only a tax number and a register entry (BR-CO-26 wants
  BT-29, BT-30 or BT-31 besides BT-32), the office at 19 % by option and
  the caretaker's flat exempt (E), with line periods of only a start or
  only an end; an XRechnung from an Austrian consultancy to a German
  federal agency under reverse charge (AE), counted by the Austrian VAT
  identifier; a solar installer's invoice with sixteen lines, the
  photovoltaic system at the zero rate (Z) besides 19 %, 7 % and an exempt
  insurance (E), line and document level allowances and charges in percent
  and as amounts, a price of three decimals, VAT rounded half up in two
  rates, a deposit and a negative rounding amount, an embedded PDF and an
  external document, and two accounts for the credit transfer (BG-17
  twice), whose variants break the zero rate (BR-Z-01, BR-Z-06, BR-Z-09),
  the totals (BR-CO-11, BR-CO-12, BR-CO-16), the freight's rate (BR-S-07),
  a price (BR-27), the exempt breakdown (BR-E-01), the second account
  (BR-50) and the documents (BR-52, the attachment's file name), and its
  credit note (381) for two modules sent back and a price reduction, with
  the invoice as preceding invoice and the share of the package discount
  as a document level allowance in Z (BR-Z-06, BR-Z-08); an
  XRechnung of a laboratory supplier to a university with GTINs,
  HS codes and the buyer's budget item per line, whose variants break the
  seller's contact (BR-DE-2, BR-DE-5), the buyer's city (BR-DE-8), the
  rate of a breakdown (BR-DE-14) and the payment means (BR-DE-23,
  BR-DE-25); `resend-lab-supplies`, that XRechnung sent again as a plain
  invoice of EN 16931 with the VAT identifier written `DE-135.724.680` (one
  document for the server); an XRechnung of a cleaning contractor with only
  a tax number for a month of office cleaning, a price of four decimals
  per square metre, a cancelled cleaning credited on a line with a
  negative quantity and a cash discount in two tiers, whose variants break
  the discount's format (BR-DE-18), the seller's identifiers (BR-DE-16,
  BR-S-02) and the end of a line period (PEPPOL-EN16931-R111); hydraulic
  parts exported (G) to a Norwegian shipyard with a gross price and price
  discount, a line allowance and a line charge in percent, a price per ten
  metres, a loyalty allowance and an insurance charge in percent besides a
  flat freight charge on document level, all in G, and a down payment,
  whose variants break the rules of G for allowances and the breakdown
  (BR-G-01, BR-G-03, BR-G-06, BR-CO-18), write amounts with three decimals
  without changing their value (BR-DEC-01 to BR-DEC-28; UBL-DT-01 in UBL)
  and use a note subject of no list (BR-CL-08); the yearly membership fees
  of a works sports group billed by a sports club, not subject to VAT (O),
  with a group allowance and admission fees as allowance and charge in O,
  from a club with only a tax number (counted by BT-32), whose variants break
  the rules of O (BR-O-01 to BR-O-09) and leave out the seller's name, the
  buyer's address and a charge amount (BR-06, BR-10, BR-36); an XRechnung
  of an occupational physician to municipal works, check-ups exempt (E)
  besides expert opinions at 19 %, with an allowance and a travel charge in
  E and a writing fee in S, from a seller with a tax number and a doctor
  number as seller identifier (BT-29), whose variants break the rates and
  identifiers of E and S for allowances and charges (BR-E-02 to BR-E-07,
  BR-S-04, BR-S-05, BR-S-10), the seller's electronic address scheme
  (BR-62), a charge's category (BR-37) and the taxable amount and category
  of a breakdown (BR-45, BR-47); fermentation tanks delivered
  to a Danish brewery (K) and their installation there under reverse
  charge (AE) in one invoice, with a line allowance, an allowance in
  percent and the freight in K, the fitters' travel costs in AE and a down
  payment, whose variants break the rates of K and AE (BR-IC-06,
  BR-AE-07), the seller's identifier (BR-IC-02 to BR-IC-04, BR-AE-02,
  BR-AE-04), the breakdowns of K and AE (BR-IC-01, BR-AE-01) and the
  decimals of totals, breakdown and line allowance (BR-DEC-12 to
  BR-DEC-24); a shop's invoice
  for a balcony solar system at the zero rate (Z) with accessories at
  19 %, a voucher and the delivery in Z, paid in cash with the total
  rounded up to five cents (BT-114), whose variants break the rate of a
  charge in Z (BR-Z-07), the seller's identifier (BR-Z-02 to BR-Z-04),
  the rounding amount's decimals (BR-DEC-17), the buyer's name (BR-07),
  the seller's address (BR-08), the totals and a line net amount (BR-13,
  BR-14, BR-24), the tax point date code (BR-CL-06) and the payment means
  code (BR-CL-16; the mappings always write the element of the code, so
  BR-49 cannot be broken from a BillingDocument, and a line without
  quantity keeps an empty element in UBL, which only the UBL schema would
  report); a wholesaler in Tenerife supplying a
  restaurant under IGIC (L) at 7 % and 3 %, with an allowance and a charge
  at 7 %, issued after 14 November 2026 and so checked by CEN 1.3.17, which
  names the IGIC rules BR-IG; its CII Schematron checks the category L
  under the ids of IPSI (BR-IP) and the copy of CEN in ZUGFeRD still says
  BR-AF, so the CII variants report both, and both want an IGIC rate above
  zero in a line, so the scenario has no line at 0 %. Its variants break
  the rates, identifiers, breakdown and exemption rules of IGIC (BR-IG-02
  to BR-IG-10) and leave out a line identifier, a net price, the sum of
  the line net amounts, the amount due and an allowance amount (BR-21,
  BR-26, BR-12, BR-15, BR-31) and give its breakdowns the category S
  (BR-IG-01, BR-S-01, BR-S-08; the CII Schematron of CEN checks the
  first two only from the breakdown to the lines and reports BR-S-08
  alone); an installer in Melilla billing air
  conditioners and their installation under IPSI (M) at 10 % and 4 %,
  with an allowance and a charge, issued before 15 November 2026 and so
  checked by CEN 1.3.16, whose variants break the rates, identifiers,
  breakdown and exemption rules of IPSI (BR-AG-01 to BR-AG-10; the CII
  Schematron of CEN checks BR-AG-01 and BR-O-01 only from the breakdown to
  the lines and never reports BR-AG-09); an XRechnung for an electric bus
  bought by tender, with the tender or lot (BT-17), contract and order
  references and the type approval as an external document, whose
  variants give that document a URL without scheme (BR-TMP-2) and classify
  the bus by the scheme CVD of the Clean Vehicles Directive, which UNTDID
  7143 does not list (BR-CL-13; the CVD extension of XRechnung requires
  such a line, so CEN reports BR-CL-13 for each of its invoices); a freight forwarder's
  monthly invoice to a Dutch shipper with seven VAT breakdowns (S 19 %,
  S 7 %, Z, E, AE, K and G), twelve lines with allowances and charges in
  percent and as amounts, a negative line, a price per 100 kg, a VAT amount
  rounded half up and a payment on account deducted, whose variants charge
  on the document in S at 0 % (BR-S-07, BR-S-08), give a zero rated
  breakdown an exemption reason (BR-Z-10), leave the seller with its tax
  number only, which K and G do not allow but AE does (BR-IC-02, BR-G-02),
  and use the category H of UNTDID 5305 that EN 16931 does not allow
  (BR-CL-17, BR-CL-18; in CII both are BR-CL-18); a beverage
  wholesaler's monthly invoice to an inn with the deposit on bottles and
  crates as lines at the rate of their drink, the returned empties as lines
  with negative quantities, a price per crate of six, a loyalty bonus in
  percent on the document for each rate, a part paid in cash and the rest
  collected by SEPA direct debit, whose variants put the deposit on milk
  at 19 % (BR-S-08), leave the bonus without reason (BR-33, BR-CO-21) and
  forget to deduct the cash (BR-CO-16); CEN has no rule for a direct debit
  without mandate, creditor or debited account (BT-89 to BT-91), so these
  are no variants; an XRechnung partial construction invoice (875) of a
  plumbing firm with only a tax number to a city, by the positions of the
  bill of quantities as order line references, with quantities of two
  decimals whose net amounts round, a line allowance and charge, an
  allowance of 2.5 % on the document, the first partial invoice as
  preceding invoice and its payment deducted, the measurement as an
  embedded CSV and the site diary by URL, whose variants leave the seller
  without any tax identifier (BR-DE-16, BR-S-02, BR-S-03), the attachment
  without file name (UBL-DT-07 or CII-DT-106: EN 16931 requires it only in
  its syntax bindings) and the seller contact without email (BR-DE-7, so
  reject); a used van sold under the margin scheme for second-hand goods
  (E with VATEX-EU-F, no VAT shown) with an allowance in E besides tyres,
  inspection and cleaning at 19 %, the van described by item attributes
  and as invoiced object (BT-18), and a deposit and a van taken in
  exchange deducted, whose variants use an exemption reason code of no
  list (BR-CL-22), give the breakdown at 19 % the exemption reason
  (BR-S-10) and show VAT on the van (BR-E-09; CEN has no rule for the
  rate of an exempt breakdown, so a rate of 19 % with a VAT amount of 0.00
  only breaks BR-CO-17); a travel agency's credit note (381) for a
  cancelled group trip under the margin scheme for travel agents (E with
  VATEX-EU-D) reduced by a cancellation fee as a line allowance, besides
  services at 19 %, with the corrected invoice (BG-3), its tax point date
  (BT-7) and the refund to the buyer's account, whose variants give the
  tax point also as a code (BR-CO-03), the buyer's VAT identifier without
  country prefix (BR-CO-09) and a note a subject code of no list
  (BR-CL-08); leasing rates of a quarter billed in advance and paid by
  standing order (payment means 57), each line with its own period, the
  quarter as the period of the document, an exempt insurance, and extra
  operating hours of the year before with a line period outside that of
  the document (which no rule forbids) and a net amount rounded half up,
  whose variants reverse the period of the document (BR-29), leave a line
  period empty (BR-CO-20) and the insurance without exemption reason
  (BR-E-10); wind turbine parts billed in Danish kroner with the VAT
  accounting currency euro (BT-6, BT-111), parts shipped to Denmark (K)
  with the freight as a charge in K besides a repair on site under reverse
  charge (AE), whose variants give the accounting currency of the document
  (in UBL two VAT totals in kroner then break BR-CO-15, in CII BT-111 is
  missing, BR-53) and charge the freight at 19 % without a breakdown for
  it (BR-S-01, BR-IC-08); a VAT total in the accounting currency above
  zero though no VAT is due breaks no rule; an XRechnung of a heating oil
  dealer to a school authority with heating oil for two schools priced per
  100 litres (base quantity) from a gross price less a price discount, a
  line allowance, an additive with a gross price per litre and a pump
  surcharge on the document, whose variants break rules of Peppol that
  XRechnung takes over (so reject): a gross price the discount does not
  lead to the net price (PEPPOL-EN16931-R046), a base quantity of 0 (R121)
  and one in another unit than the quantity (R130), besides the VAT
  accounting currency of the document (R005, BR-CO-15; in CII BR-53, R053
  and R054); a car repair shop's brake service for a care service's fleet
  vehicle (BT-18) with a line charge for the disposal of old parts, a line
  allowance in percent, a fleet discount of 5 % on the document, a deposit
  paid by card as prepaid amount and the rest by credit transfer, whose
  variants give the discount in S a rate of 0 % (BR-S-06, BR-S-08), leave
  out the line charge's amount (BR-43), the breakdown's VAT amount (BR-46),
  the document number (BR-02, so the server could not count it) and the
  issue date (BR-03), and deduct the deposit from the total with VAT as
  well (BR-CO-15); a factored credit note (396) of a packaging maker for
  misprinted boxes at a price of three decimals, damaged cartons and
  returned pallets, with the corrected invoice (BG-3), the factoring bank
  as payee (BG-10) and settlement by clearing (97), whose variants leave
  out the type code (BR-04), the currency (BR-05, BR-CL-03) and all lines
  (BR-16, BR-CO-10, BR-S-08; BR-S-01 only in UBL, since the CII
  Schematron of CEN checks it from the lines); an XRechnung in US dollars
  of an engineering office to a federal research institute with the VAT
  total in euro (BT-6, BT-111), a line allowance and a discount on the
  document in percent with their base amounts and a billing period,
  whose variants (reject) leave out the base amount of an allowance in
  percent (PEPPOL-EN16931-R041) or the percentage of one with a base
  amount (R042) and give the VAT total in euro a sign other than that in
  dollars (R055); a bakery's weekly invoice to a café in the profile
  BASIC (CII) collected by SEPA direct debit with mandate, creditor
  identifier and debited account, rolls, bread and cakes at 7 % with a
  line allowance, juice at 19 %, a delivery charge and the week as
  invoicing period, whose variants use what BASIC leaves out (a purchase
  order line reference BT-132, a buyer accounting reference of a line
  BT-133; a line note and a line period are part of BASIC) and give the
  charge a negative amount (BR-CO-12, BR-S-08); `resend-car-repair`, the
  car repair shop's invoice sent again with a tax number besides the VAT
  identifier and the document number in lower case (one document for the
  server, keyed by the VAT identifier); a Finnish food wholesaler's
  weekly delivery to a restaurant at the two rates with a decimal, 13.5 %
  for food and 25.5 % for drinks and supplies, with fourteen lines, line
  allowances and charges, eggs priced per 100, a gross price, a loyalty
  allowance of 2 % and a delivery charge on the document, a taxable amount
  of 659.00 whose VAT of 168.045 rounds half up, an RF creditor reference
  and SEPA credit transfer, whose variants put that VAT one euro off
  (BR-S-09; BR-CO-17 in UBL only, as CII allows exactly 1), the trout at
  the 14 % of 2025 (BR-S-08), the delivery charge without rate (BR-S-07,
  BR-S-08) and a wrong Finnish check digit (BR-INVOCHECK-2); a Hungarian
  printing house's invoice in euros to a publisher with the VAT in
  forints (BT-6 HUF, BT-111), the rate in a note, the date of supply
  (BT-7), books at 5 % (one run priced to a tenth of a cent) and flyers
  per thousand, typesetting and storage at 27 %, paid to a bank account
  (42), whose variants use an accounting currency of no list (BR-CL-05),
  leave out the VAT in forints (BR-53), put a run of books at 27 %
  (BR-S-08) or break the Hungarian check digit; `resend-hungarian-printer`,
  that invoice sent again with the domestic tax number (BT-32) added, the
  VAT identifier written with a space and a hyphen and the number in lower
  case (one document for the server); an XRechnung final invoice of an IT
  migration project to a state office, the three milestones, extra hours
  under a change order, rail and hotel at 7 %, breakfast at 19 %, a
  contractual penalty as document allowance and the payments of two partial
  invoices deducted with their VAT (BT-113), the last partial invoice as
  preceding invoice (CII D16B holds BG-3 once), an embedded PDF and XLSX
  and a handbook by URI, whose variants leave out the number of the
  preceding invoice (BR-55, UBL-SR-07 in UBL), attach the hours as ZIP
  (BR-CL-24) or under the file name of the other attachment (BR-DE-22,
  reject), or deduct the partial invoices net (BR-CO-16); a Luxembourg
  stationer and law bookshop's invoice to a law firm at three of the four
  Luxembourg rates (law books, a database subscription for the next year
  and a journal at 3 %, brochures per thousand at 14 %, supplies at 17 %),
  with a returned toner as a line of negative quantity, an assembly charge
  on a line, a loyalty allowance of 3 % with its base and a delivery
  charge, collected by SEPA direct debit, whose variants put the brochures
  at 17 % (BR-S-08), leave out the rate of the allowance (BR-S-06,
  BR-S-08), sum the lines without the return (BR-CO-10, BR-CO-13) or
  break the Luxembourg check digits; a Lisbon hotel's invoice to a German
  company for a conference, rooms at 6 % with a group rate, meals and
  coffee breaks at 13 %, wine and the conference room at 23 % and the
  municipal tourist tax as exempt with its reason, the deposit paid at the
  booking deducted (BT-113) and the rest paid by card (48), whose variants
  leave out the reason of the tourist tax (BR-E-10), put the coffee breaks
  at 6 % (BR-S-08), do not deduct the deposit (BR-CO-16) or break the
  Portuguese check digit; a Swiss mountain hotel's invoice in francs to a
  company in Zurich for a team retreat at the three Swiss rates with a
  decimal (rooms 3.8 %, packed lunches 2.6 %, meals, seminar room and ski
  rental 8.1 %), the amount due rounded down to five centimes with a
  rounding amount of -0.01 (BT-114), paid by QR-bill (credit transfer 30
  to a QR-IBAN with the QR reference) and the UID with the suffix MWST as
  seller VAT identifier, which is also its counting key, whose variants
  round up without changing the rounding amount (BR-CO-16), put the rooms
  at 8.1 % (BR-S-08), write the identifier as UID CHE-… without a country
  prefix (BR-CO-09; MWST CHE-… would pass, MW being Malawi) or leave out
  the QR-IBAN (BR-50; BR-61 and CII-SR-470 in CII); a Greek food
  wholesaler's invoice to a taverna in Thessaloniki at 13 % and 24 % with a
  document number in Greek letters and VAT identifiers with the prefix EL,
  issued under CEN 1.3.16 (the BR-CO-09 of CEN 1.3.17 lists no EL and
  rejects every Greek VAT identifier), whose variants put the detergent at
  13 % (BR-S-08) or leave the delivery charge out of the charge total
  (BR-CO-12, BR-CO-13); `resend-greek-wholesaler`, that invoice sent again
  with the number in lower case Greek letters and the VAT identifier with
  spaces (one document for the server; in lower case, the identifier would
  break BR-CO-09); a Polish coffee wholesaler's credit note (381) in złoty
  to an office service company, referring to the invoice it corrects
  (BG-3), with returned goods at 23 % and 8 %, a price correction and a
  rebate for a quarter with its period, refunded to the buyer's account,
  whose variants put the biscuits at 23 % (BR-S-08), leave out the number
  of the corrected invoice (BR-55 with UBL-SR-07 in UBL, FX-SCH-A-000415
  in CII) or break the Polish check digit; an XRechnung corrected invoice
  (384) of a canteen caterer to a federal authority, naming the invoice it
  replaces (BG-3): meals at 7 % with a volume discount per line, salad by
  weight, coffee with gross price and price discount, staff with a
  Saturday supplement as line charge, delivery as document charge at 7 %
  and a reduction at 19 %, whose variants leave the line charge out of
  the line net amount (BR-CO-10, BR-S-08) or give a gross price minus
  discount that is not the net price (PEPPOL-EN16931-R046, reject), and
  whose warning variants (see below) leave out BG-3 (BR-DE-26), send it
  as debit note 383 (BR-DE-17), write the seller's telephone without
  digits (BR-DE-27), with it an IBAN with a wrong check digit
  (BR-DE-19) or write the seller's e-mail with (at) (BR-DE-28; the
  direct debit of `xrechnung-direct-debit` from an IBAN with a wrong
  check digit is the warning BR-DE-20); a French drinks wholesaler's invoice to a brasserie at all
  four rates of mainland France (20 %, 10 %, 5.5 % and 2.1 %), with a line
  discount, a line charge, a loyalty discount on the document at 5.5 %, a
  deposit paid with the order (BT-113) and the rest by cheque (payment
  means 20), whose variants forget the deposit in the amount due
  (BR-CO-16), leave the rate out of the document allowance (BR-S-06,
  BR-S-08), put one newspaper too many into the 2.1 % breakdown (BR-S-08)
  or break the key of the French VAT identifier (BR-INVOCHECK-2); a hotel
  in Split billing a German company's team event in Croatian and in euros
  at 13 %, 25 % and 5 %, with a group discount on the rooms, a deposit
  paid on booking and the rest by SEPA credit transfer to a Croatian IBAN,
  whose variants bill in kuna, which CEN's code list no longer has
  (BR-CL-03, BR-CL-04; FX-SCH-A-000595 and FX-SCH-A-000606 in CII), break
  the check digit of the OIB (BR-INVOCHECK-2), put the guidebooks at 13 %
  in the line (BR-S-08), reverse the invoicing period (BR-29) or forget
  the deposit (BR-CO-16); a mill in Cluj billing a bakery in lei (RON)
  with flour at 11 % and a line discount, paper bags priced per thousand
  at 21 % and wheat grain under Romania's domestic reverse charge for
  cereals (AE), whose variants leave out the buyer's VAT identifier
  (BR-AE-02), break the Romanian check digit (BR-INVOCHECK-2), put VAT on
  the wheat in the breakdown only (BR-AE-09, BR-CO-14, BR-CO-17) or the
  wholemeal flour at 21 % (BR-S-08); an outdoor centre in Kranjska Gora
  billing a German school's support association (no VAT identifier) for
  a camp week at 9.5 % and 22 % with an exempt tourist tax, a line
  discount, a document allowance and charge at 9.5 %, a VAT amount that
  ends in a half cent and a deposit, whose variants break the Slovenian
  check digit (BR-INVOCHECK-2), put the bike rental at 9.5 % (BR-S-08),
  leave out the exemption reason (BR-E-10) or the reason of the line
  discount (BR-42, BR-CO-23), or drop the teachers' free places from
  the allowance total (BR-CO-11,
  BR-CO-13); a printing house in Sofia crediting a publisher in euros
  for an invoice of December 2025 in leva, issued in February 2026 and so
  before the profiles of ZUGFeRD 2.5.2 apply, whose variants leave out
  the number of the preceding invoice (BR-55, and UBL-SR-07 in UBL),
  break the Bulgarian check digit of seller or buyer (BR-INVOCHECK-2) or
  put the books at 20 % (BR-S-08); a dairy cooperative in Latvia
  collecting a week of deliveries to a supermarket by SEPA direct debit,
  with dairy at 21 %, berries and potatoes at 5 %, a line charge, a line
  discount and a volume bonus per rate, whose variants break the Latvian
  check digit (BR-INVOCHECK-2), put the lingonberries at 21 % (BR-S-08),
  leave out the rate of the bonus at 5 % (BR-S-06, BR-S-08) or raise the
  VAT at 5 % by one euro (BR-S-09, and BR-CO-17 in UBL only); an
  XRechnung of a software house in Bratislava to a German state office
  under the reverse charge (AE), with a travel charge, an attached
  timesheet and a linked specification, whose variants break the Slovak
  VAT identifier (not divisible by 11, BR-INVOCHECK-2), leave out the
  buyer's VAT identifier (BR-AE-02, BR-AE-04), the exemption reason
  (BR-AE-10), the buyer reference (BR-DE-15, reject) or the seller's
  telephone (BR-DE-6, reject); a ship agency in Limassol billing a
  Hamburg shipping company for a port call, with port dues, pilotage and
  the discounted agency fee zero-rated (Z) beside the crew hotel at 9 %
  and a transfer and courier at 19 %, paid by bank card (48), whose
  variants break the Cypriot check letter (BR-INVOCHECK-2), put the hotel
  at 19 % (BR-S-08) or give the zero-rated taxable amount before the
  discount (BR-Z-08); a medical wholesaler in Kaunas billing a clinic
  with gloves and syringes priced per 100 pieces (BT-149, BT-150), a
  gross price and its discount (BT-148, BT-147), medicines with GTINs at
  5 %, a document allowance and charge, a payment on account and an
  invoice number with spaces, whose variants break the Lithuanian check
  digit (BR-INVOCHECK-2), put the insulin at 21 % (BR-S-08), leave the
  cold chain out of the charge total (BR-CO-12, BR-CO-13) or forget the
  payment on account (BR-CO-16); `resend-lithuanian-medical`, that
  invoice sent again with the VAT identifier written `LT 215-438-711` and
  the number in lower case between spaces, which counts once, and
  `lithuanian-medical-number-compacted`, the number without its spaces,
  which counts as another document; a log house maker in Estonia sending
  the final invoice for a house kit delivered to Finland (K), naming the
  advance payment invoice (BG-3) and deducting what was paid on it,
  whose variants break the Estonian or the Finnish check digit
  (BR-INVOCHECK-2), put the windows at 24 % (BR-IC-05), leave out the
  exemption reason (BR-IC-10) or the deduction (BR-CO-16); a language
  school in Malta billing a German company's course with exempt tuition
  (E) and a corporate discount in E beside residence at 7 %, books at 5 %
  and transfers at 18 %, whose variants break the Maltese check digits
  (BR-INVOCHECK-2), give the tuition a rate (BR-E-05), the exempt taxable
  amount before the discount (BR-E-08) or the books the 7 % (BR-S-08);
  an optics maker in Wetzlar exporting (G) to Osaka in yen, every amount
  ending in .00, with a line allowance in percent, filters priced per ten
  pieces, an allowance in percent and air freight on document level,
  credit transfer (30) to a yen account and the export certificate linked
  by URI, whose variants break the German check digit (BR-INVOCHECK-2),
  leave out the exemption (BR-G-10), put the cameras at 10 % (BR-G-05) or
  give a net amount three decimals (BR-DEC-23, and UBL-DT-01 in UBL); a
  credit note (381) of a pottery under § 19 UStG (E) for the invoice it
  names, its seller identified only by the tax number (BT-32) besides an
  identifier (BT-29), so counted by BT-32, whose variants leave out the
  number of the preceding invoice (BR-55), the exemption reason (BR-E-10)
  or the postage from the exempt taxable amount (BR-E-08); an XRechnung
  prepayment invoice (386) of 30 % of a microscope to a university,
  valid with the warning BR-DE-17 of XRechnung on its type, with the
  order confirmation embedded as a PDF and the offer linked by URI, whose
  variants leave out the electronic address of the seller
  (PEPPOL-EN16931-R020, reject) or the buyer (PEPPOL-EN16931-R010,
  reject) or the IBAN (BR-50), take exactly one euro off the VAT
  (BR-S-09, and BR-CO-17 in UBL: CII allows one unit there as well) or
  link the offer by a drive path (BR-TMP-2, an error since the Summer
  2026 Bugfix, reject); `resend-pottery-vat-id`, the pottery's credit
  note sent again with a VAT identifier besides the tax number, which the
  server counts by BT-31 and so as another document; a bicycle dealer in
  Münster billing three cargo bikes at a gross price with its discount,
  taking back a battery as a line with a negative quantity and a positive
  price, with two sample helmets free of charge, a fleet allowance in
  percent and a transfer charge, whose variants give the battery a
  negative net price (BR-27) or the bikes a negative gross price
  (BR-28), add the battery to the line total instead of deducting it
  (BR-CO-10, BR-CO-13) or leave the rate off the allowance (BR-S-06,
  BR-S-08); a florist's credit note (381) in BASIC for wilted roses at 7 %
  and broken vases at 19 %, naming the invoice (BG-3) and refunded by
  credit transfer, whose variants add what BASIC leaves out, an item
  attribute, an item description or the account name (structural, CII
  only, reject), or put the VAT at 19 % one euro too high (BR-S-09, and
  BR-CO-17 in UBL); a caterer's wedding invoice in EN16931 with the
  buffet at 7 % and a line allowance in percent that rounds half up, a
  night surcharge as a line charge, a regular customer allowance on 7 %
  and a travel charge on 19 % on document level, a deposit deducted
  (BT-113) and the rest collected by SEPA direct debit, whose variants
  leave the line allowance out of the line amount (BR-CO-10, BR-S-08),
  deduct too little of the deposit (BR-CO-16), drop the reasons of the
  document allowance (BR-33, BR-CO-21) or of the line charge (BR-44,
  BR-CO-24), or put the allowance on 19 % (BR-S-08); a physiotherapy
  practice with only its tax number (BT-32, counted by it) billing exempt
  prescribed therapy (E) and a back training course at 19 % with a travel
  charge whose VAT rounds half up, whose variants drop the exemption reason
  (BR-E-10) or the tax number (BR-E-02, BR-S-02, BR-S-04) or put the
  charge on E (BR-E-08, BR-S-08). A bicycle workshop paid by card has
  allowances and charges on lines and document, a price per ten pieces and
  amounts that round half up; its variants add a second card (UBL-SR-54,
  CII-SR-495, which say what BR-66 says), empty the payment means code
  (BR-CL-16), put the express charge on 7 % (BR-S-08) or cut the allowance
  off at the cent (BR-CO-11, and BR-S-08 only in CII, as BR-S-08 of CEN
  for UBL allows a difference below one unit). An XRechnung of a music
  school with only its tax number dates its service only by the periods of
  all its lines; without one the variant gets the information BR-DE-TMP-32
  and stays valid. A credit note in US dollars with the VAT also in euro
  (BT-6) breaks BR-53 (and in CII BR-DEC-15 of CEN, which wants a total in
  the accounting currency as soon as there is one), BR-55 for the second
  of its two preceding invoices (BG-3) or BR-50. The CII of CEN allows one
  ram:InvoiceReferencedDocument, ZUGFeRD and Factur-X more; the way back
  from CII reads every one. An architects' final invoice deducts two instalments and carries
  an embedded PDF and PNG and an external URI (three BG-24); its variants
  leave out a file name (UBL-DT-07, CII-DT-106) or the reference of an
  external document (BR-52). EN 16931 does not check a charge against its
  base amount and percentage.
  Four XRechnung scenarios pin the releases of KoSIT that the issue date
  selects: a translation agency's invoice of 12 November 2024 (2.1.0), with
  a line allowance in percent and an express charge (before the oldest
  release of CEN invocheck has, so with the warning BR-INVOCHECK-5), where a missing
  electronic address of the seller (PEPPOL-EN16931-R020) and a line
  allowance that is not its percentage of its base (PEPPOL-EN16931-R040)
  are errors in UBL but only warnings in CII, and PEPPOL-EN16931-R120
  (the line net amount) is not checked in CII at all; a print shop's
  credit note of February 2025 (2.2.0) against its invoice, from a seller
  with only a tax number, where the missing electronic address breaks
  CII as well, and a refund without payment instructions breaks BR-DE-1;
  a surveyor's invoice of May 2025 (2.3.0) with an advance payment
  deducted and its report linked by URL, where a URL without scheme gets
  the warning BR-TMP-2; and a car sharing provider's bill of March 2026
  (2.4.0) collected by direct debit, where a URL without scheme is still a
  warning (the error of 2.6.0 is in the scenarios of today), the bill
  without any period or delivery date gets the note BR-DE-TMP-32 and the
  missing mandate reference breaks PEPPOL-EN16931-R061.
  Two exports (G) of surgical instruments to an aid organisation pin the
  releases of CEN: issued in June 2026 to Nairobi (CEN 1.3.16, no CIUS
  yet), a delivery to South Sudan (SS) breaks BR-CL-14 in CII only and a
  buyer in the withdrawn Netherlands Antilles (AN) in UBL only; issued in
  November 2026 to Juba (CEN 1.3.17, ZUGFeRD in CII), SS is valid in both
  syntaxes and AN breaks BR-CL-14 in both (in CII also FX-SCH-A-000586).
  A dental clinic in Madrid bills exempt dental care (E) besides 21 %,
  written for Peppol BIS, so no CIUS applies: in October 2026 (CEN
  1.3.16) with the exemption code VATEX-EU-132-1E, as VATEX-ES-IVA20
  breaks BR-CL-22 there; in November 2026 (CEN 1.3.17, which takes the
  Spanish codes over) with VATEX-ES-IVA20.
  Two Spanish special territories pin the rule ids of their taxes across
  the same switch: a ship chandler in Ceuta supplies a ferry in November
  2026 (CEN 1.3.17) under IPSI (M) at 10 %, 3 % and 0.5 %, with litres,
  kilograms and metres, a price of three decimals, a line allowance and a
  line charge, a document allowance and charge, a deposit deducted and the
  rest charged to a card (48); its variants break BR-IP-01 (breakdowns as
  S; in CII only BR-S-08), BR-IP-08 (UBL only), BR-IP-09 with BR-CO-17 (in
  CII only BR-CO-17 of ZUGFeRD, so the verdict is reject) and the seller's
  identifier, which the CII Schematron of CEN 1.3.17 reports for M as
  BR-IG-02 to BR-IG-04 and ZUGFeRD as BR-AG-02 to BR-AG-04. A car hire
  firm in Lanzarote corrects its September invoice in October 2026 (CEN
  1.3.16) with a corrective invoice (384, BT-25/BT-26) under IGIC (L) at
  7 % and 15 % with an exempt insurance (E) besides, paid by SEPA direct
  debit; its variants break BR-AF-01 and BR-AF-09 (UBL only), BR-E-10 and
  BR-55 (with UBL-SR-07 or FX-SCH-A-000415). The ship chandler then
  credits returned rope and gloves with the type code 81 (a credit note
  related to goods or services, a CreditNote in UBL) against its invoice;
  moving the gloves to 3 % without a breakdown of 3 % only breaks the
  taxable amount at 10 % (BR-IP-08), which the CII Schematron of CEN does
  not check, so in CII that credit note passes.
  A water utility's annual settlement is a metered services invoice (type
  code 82) with two line periods split by a price change, a monthly base
  fee, a standpipe rented for some days at 19 %, eleven instalments
  deducted and the rest collected by SEPA direct debit; its variants turn
  the settlement period (BR-29) and a line period (BR-30) around. Outside
  XRechnung no rule asks a direct debit for its mandate reference.
  A roofer's partial final construction invoice (876) to a district, as
  XRechnung, bills the positions of a bill of quantities (a lump sum,
  square metres, metres, hours) with a discount of 3 % on the whole, names
  the two partial invoices before it (BT-25, BT-26) and deducts their
  payments; its variants use the type code 82, which EN 16931 allows and
  XRechnung only warns about (BR-DE-17), and leave out the discount's base
  amount (PEPPOL-EN16931-R041, reject).
  An industrial laundry's XRechnung to a hospital for November 2026 bills
  linen by the kilogram, work wear at a price per 100 pieces, a line
  allowance and a line charge in percent, a negative line for a wrong
  delivery, an energy surcharge in percent and a discount as an amount on
  the document, and deducts an instalment (BT-113); its variants leave out
  the business process (PEPPOL-EN16931-R001, reject), raise the price per
  100 pieces without the line net amount (PEPPOL-EN16931-R120, only a
  warning in XRechnung), the surcharge's percentage without its amount
  (PEPPOL-EN16931-R040, reject) and the instalment without the amount due
  (BR-CO-16).
  A pharmaceutical wholesaler's collective invoice to a pharmacy for
  November has VAT due on the date of payment (BT-8, code 432), twelve
  lines at 19 % and 7 % with a wholesale allowance in percent, a cold
  chain charge, a gross price with a discount, a price per 1000 grams, a
  return as a negative line, a rented fridge with its line period and a
  line at a price of 0.00, a bonus of 2 % per rate and a courier charge on
  the document (which make the VAT at 19 % a case of rounding half up),
  and a partial payment (BT-113) before the SEPA direct debit; its
  variants drop the bonus at 7 % from the sum of allowances (BR-CO-11,
  BR-CO-13), make the return positive (BR-CO-10, BR-S-08), ignore the
  partial payment (BR-CO-16), add a tax point date (BR-CO-03), classify
  the substance under a scheme ATC (BR-CL-13) and round the VAT at 19 %
  down in the breakdown only: CEN accepts the rounding, not the sum
  (BR-CO-14). `pharmacy-wholesale-cancellation-same-number` cancels that
  invoice by a credit note (381) under the invoice's own number: the key
  of the server has no type code, so both count as one document.
  An adult education provider's XRechnung credit note (381) under the
  rules of summer 2026 credits a city for three cancelled course days
  (exempt, E, with line periods), the catering at 19 % and workbooks at
  7 %, takes the framework discount off in E, refers to the invoice of
  the course block (BG-3), embeds the list of participants as CSV and
  links the cancellation notice; its variants drop the exemption reason
  (BR-E-10), give an exempt line a rate (BR-E-05), put the discount in S
  (BR-E-08, BR-S-08), embed the CSV as text/plain (BR-CL-24), embed a
  second file under the same name (BR-DE-22, reject) and leave out the
  buyer reference (BR-DE-15, reject).
  A road haulier's freight invoice (780) bills one line per tour with its
  day as line period and the waybill number as object identifier (BT-128,
  scheme AAM), a toll surcharge of 12.5 % per tour, waiting hours, pallets
  exchanged and pallets not returned as a negative line, a discount in
  percent on a line, and on the document a diesel floater in percent of
  the tours and a goodwill allowance; its variants leave the floater out
  of the sum of charges (BR-CO-12, BR-CO-13), the allowance without
  reason (BR-33, BR-CO-21), the waybill number under a scheme of no list
  (BR-CL-07) and the type code 781 (BR-CL-01).
  A mutual insurer's invoice (575) to that haulier for the fleet insurance
  of 2027 has exempt premiums (E) with no-claims discounts in percent and
  the year as line period, and the insurance tax of 19 %, which is no VAT,
  as a charge in E beside an instalment surcharge, so the VAT total is
  0.00; the insurer has only a tax number (BT-32), so the server counts it
  by that. Its variants give the tax's charge a rate of 19 % (BR-E-07),
  put the tax in the VAT total too (BR-CO-14, and in UBL BR-CO-15: the CII
  Schematron of CEN lets BR-CO-15 pass when the grand total equals the
  total without VAT) and drop the tax number (BR-E-02, BR-E-04).
  A seed cooperative delivers seed to a Dutch farm as an intra-community
  supply (K): wheat and barley priced per 100 kg (base quantity), an early
  order allowance in percent and a seed treatment charge on lines, a
  loyalty bonus in percent and the freight on the document, all in K, paid
  by credit transfer (30) with a BIC; its variants give a line a rate of
  19 % (BR-IC-05), drop the exemption reason and code (BR-IC-10) and the
  buyer's VAT identifier (BR-IC-02, BR-IC-03, BR-IC-04). CEN has no rule
  that ties the exemption reason code to the category, so the code of an
  export (VATEX-EU-G) in K is no finding.
  A library supplier's XRechnung (summer 2026) bills books with the
  library discount as line allowance, e-book licences and subscriptions
  with line periods at 7 %, services, software maintenance and labels at a
  price of four decimals at 19 %, an allowance and a shipping charge on the
  document, two accounts to pay to (BG-17 twice), an embedded PDF and a
  linked title list; its variants drop the IBAN of the second account
  (BR-50, in UBL the empty element PEPPOL-EN16931-R008, in CII BR-61 and
  CII-SR-470), charge the shipping at 7 % (BR-S-08) and leave out the
  seller's telephone (BR-DE-6, reject).
  A literary translator with only a tax number (BT-32) and an identifier
  of her own (BT-29, for BR-CO-26) bills a publisher with a VAT identifier
  for a translation as rights of use at 7 % and proofreading and travel at
  19 %: the server counts it by her tax number, not by the buyer's VAT
  identifier. Its variants drop the tax number (BR-S-02) and the country
  prefix of the buyer's VAT identifier (BR-CO-09).
  `translator-number-without-hyphen` is another invoice of hers numbered
  UE2026-031 instead of UE-2026-031: the server keeps the inner characters
  of a number, so it is a document of its own.
  A dental laboratory bills a practice for crowns, models and the alloy by
  the gram at 7 % and cleaning tablets at 19 %, with a practice discount
  in percent and a courier charge on the document, collected by SEPA direct
  debit; its variants leave the discount out of the sum of allowances
  (BR-CO-11, BR-CO-13), write the payment means 590 (BR-CL-16) and the
  unit GRAMM (BR-CL-23). EN 16931 asks for neither the mandate reference
  (BT-89) nor the creditor identifier (BT-90) of a direct debit (Peppol
  and XRechnung do), so leaving them out is no variant.
  A seafood exporter in Lofoten bills a fish hall in Bergen in Norwegian
  kroner at the Norwegian rates of 15 %, 25 % and 12 %, with a line
  allowance in percent, a price per 10 kg, an allowance and a freight
  charge on the document, VAT identifiers with the suffix MVA (outside the
  EU, so BR-INVOCHECK-1 and 2 do not apply; the server counts it by
  NO914778271MVA) and a domestic credit transfer (30) to an account
  number that is no IBAN; its variants put the breakdown of the 12 % at
  11 % (BR-CO-17, BR-S-08, BR-S-09) and drop the reasons of the line
  allowance (BR-42, BR-CO-23). A bakery in Szeged bills a café in
  forints at 5 %, 18 % and 27 %, paid in cash (10) and rounded to five
  forints (BT-114 of -1.89); its variants drop the rounding amount
  (BR-CO-16) and break the check digit of the seller's VAT identifier
  (BR-INVOCHECK-2). Removing the payment means code or a line's quantity
  is no variant: the mappings keep the empty element (BR-CL-16 in both
  syntaxes for the code, nothing in UBL for the quantity).
  A scaffolding firm's hire invoice (387) with an invoicing period, line
  periods, a line charge and a line allowance in percent, a transport
  charge, an advance deducted and the rest collected by SEPA direct
  debit, from a seller with VAT identifier and tax number (counted by the
  VAT identifier); its variants end a line period before it starts
  (BR-30), drop the reason of the line charge (BR-44, BR-CO-24) and deduct
  too much of the advance (BR-CO-16). An Austrian costume maker's
  factored invoice (393) names the factoring bank as payee (BG-10) with
  its account; its variants write the type 3930 (BR-CL-01, in CII also
  FX-SCH-A-000555) and drop the reasons of the trade fair discount
  (BR-33, BR-CO-21). A Czech scrap dealer bills a steelworks in crowns:
  scrap under the domestic reverse charge (AE) with a deduction for
  impurities in AE, container hire and transport at 21 %, a tax point
  date (BT-7) before the issue date and an account number with bank code
  (42); its variants put the deduction at 21 % (BR-AE-08, BR-S-08), break
  the check digit of the buyer's VAT identifier (BR-INVOCHECK-2) and add
  a tax point date code besides the date (BR-CO-03).
  `resend-norwegian-seafood` is the Norwegian invoice sent again with the
  VAT identifier as NO 914.778.271 MVA and the number in lower case (the
  same document for the server); `resend-scaffolding-tax-number-only` is
  the hire invoice sent again with the tax number only, still valid, but
  keyed by BT-32 and so another document.
  A forklift lessor's lease invoice (394) bills rents with a long-term
  allowance on the line, operating hours and the machinery breakdown
  insurance, a separate supply exempt under § 4 Nr. 10 Buchst. a UStG
  (E), collected by direct debit (49); its variants put the insurance at
  19 % on its line (BR-E-05) or as zero rated (BR-E-08, BR-Z-01, in CII
  also BR-E-01). The lessor's XRechnung corrected invoice (384) to a
  city's depot names the invoice it replaces and is collected by SEPA
  direct debit (59); its variants pin the payment groups XRechnung allows
  per payment means: no direct debit group (BR-DE-25-a,
  PEPPOL-EN16931-R061), an account to pay to besides the mandate
  (BR-DE-25-b), the code of a card (BR-DE-24-a, BR-DE-24-b) or of a SEPA
  credit transfer (BR-DE-23-a, BR-DE-23-b, in UBL BR-61, in CII
  CII-SR-470); sent as a lease invoice (394) it only gets the warning
  BR-DE-17. A medical supplier's consignment invoice (395) at 19 % and
  7 % has a price per ten pieces rounded half up, a gross price, a line
  allowance, a line charge, a return to the stock with a negative
  quantity and allowance and charge on the document; its variants put a
  7 % line at 19 % (BR-S-08) and drop the category of the document charge
  (BR-37, BR-S-08, in CII also the schema and FX-SCH-A-000481). A pallet
  pool's balance in the profile BASIC has a return of wire mesh boxes as
  a line with a negative quantity and handling priced per 100 pallets; its
  variants add an item attribute (BG-32, which BASIC leaves out, as it does
  the seller's item identifier BT-155; a line period is allowed) and
  compute the document allowance from the wrong base (BR-CO-13, BR-S-08).
  An IT reseller's XRechnung to a municipal utility mixes tablets and
  smartphones under the domestic reverse charge for mobile devices (§ 13b
  Abs. 2 Nr. 10 UStG, AE) with accessories, set-up work with a weekend
  charge and a licence for the next year (line period) at 19 %, a
  discount on the devices only, an embedded CSV of serial numbers and a
  linked delivery note; its variants put the tablets at 19 % (BR-AE-05),
  drop the buyer's VAT identifier (BR-AE-02, BR-AE-03) or the exemption
  reason (BR-AE-10), move the discount to S (BR-AE-08, BR-S-08) and embed
  a ZIP (BR-CL-24). A Swedish publisher's credit note in euros gives the
  VAT again in kronor (BT-6, BT-111), names the invoice it credits and has
  rates of 25, 12 and 6 % with a VAT of half a cent rounded up; its
  variants give the kronor to three decimals (in UBL UBL-DT-01, in CII
  BR-DEC-15), a VAT amount more than one unit off (BR-CO-17, BR-S-09) and
  a line or the document allowance at the rate of another breakdown
  (BR-S-08). A caterer with only a tax number (BT-32) and the supplier
  number the buyer gave her (BT-29) bills a company party with food at
  7 % and drinks and service at 19 % in eleven lines, a weight rounded
  half up, a discount on the food only, a deposit deducted (BT-113) and
  the rest by card (48); its variants leave the weight unrounded
  (BR-DEC-23, in UBL also UBL-DT-01), do not deduct the deposit
  (BR-CO-16), put the soft drinks at 7 % (BR-S-08), drop the tax number
  (BR-S-02 to BR-S-04; the invoice could not be counted either) or the
  supplier number (BR-CO-26: with only a tax number nothing else
  identifies the seller to the buyer).
  `resend-caterer-tax-number-federal-format` is her invoice sent again
  with the tax number in the 13-digit federal format of ELSTER: the same
  tax number, but another key for the server, so another document.
  A hotel in the High Tatras bills a
  retreat at the three Slovak rates of 2025 (accommodation and books at
  5 %, meals at 19 %, wine, wellness and the conference room at 23 %),
  with an early booking discount on the accommodation only, an advance
  payment deducted and a VAT of half a cent rounded up; its variants
  break the seller's VAT identifier (not divisible by 11,
  BR-INVOCHECK-2), put the accommodation at the old rate of 10 %
  (BR-S-08), leave a line charge without reason (BR-44, BR-CO-24) and
  deduct the advance payment twice (BR-CO-16). A winery ships wine to a
  restaurant in Ghent as an intra-community supply (K, the freight in K
  too) and bills, in the same invoice, a tasting and a night at its guest
  house in Germany at 19 % and 7 % (S); its variants put a wine at 19 %
  (BR-IC-05), drop the buyer's VAT identifier (BR-IC-02, BR-IC-04) and
  move the freight to S (BR-IC-08, BR-S-08). An Irish farmers'
  co-operative bills a dairy farm at every Irish rate in one invoice:
  feed, fertiliser and seed zero-rated (Z), fencing at 23 %, hoof
  trimming at 13.5 %, calves at the livestock rate of 4.8 % and a safety
  course exempt (E), a fertiliser amount and a VAT of half a cent rounded
  up, a rebate on the feed in percent on the document, a deposit deducted
  and the rest by SEPA direct debit (59); its variants leave the
  fertiliser unrounded (BR-DEC-23; in UBL also UBL-DT-01 and BR-Z-08,
  which CEN's CII rule tolerates below one unit), put the calves at
  13.5 % (BR-S-08), give the zero-rated breakdown an exemption reason
  (BR-Z-10), move the rebate to E (BR-E-08, BR-Z-08) and break the check
  letter of the buyer's Irish VAT identifier (BR-INVOCHECK-2). A Swiss
  watchmaker's workshop bills a Munich jeweller from its consignment stock
  in Konstanz with only the German VAT identifier of its tax
  representative (BT-63), paid in full by card: valid, but not countable;
  its variants break the representative's check digit (BR-INVOCHECK-2),
  drop the representative (BR-S-02, and BR-S-04 for the charge), put the
  manual at 19 % (BR-S-08), code the card payment as a credit transfer
  without account (in UBL BR-61, in CII CII-SR-470: CEN's CII rule BR-61
  checks only an account that is there) and leave the paid amount due
  (BR-CO-16). `resend-swiss-watchmaker-own-vat-id` is that invoice sent
  again with the workshop's own German VAT identifier (BT-31), which makes
  it countable. An XRechnung bills a municipal school's class trip: the
  coach charter at 19 %, the transfers in city traffic (local passenger
  transport) and the driver's nights at 7 %, an early booking discount
  in percent and a cleaning charge on the document, a VAT at 7 % rounded
  up, a deposit deducted, two tiers of Skonto, an embedded itinerary and
  a linked passenger list; its variants put the toll at 7 % (BR-S-08),
  drop the seller contact's email (BR-DE-7) or write a Skonto percentage
  without its two decimals (BR-DE-18), both only rules of XRechnung, so
  reject, and reverse the trip's invoicing period (BR-29, and the Peppol
  rules R110 and R111 of XRechnung, as the line periods now fall outside
  it).
  A dance school with only a tax number (BT-32) and the supplier number
  the buyer gave it (BT-29) bills a company in the profile BASIC: a course
  exempt as training (E) with a company discount on the document, the
  closing party at 19 % and the course books at 7 %, a deposit deducted;
  its variants put VAT of 19 % on the course line (BR-E-05), move the
  discount to S (BR-E-08, BR-S-08), drop the tax number (BR-E-02,
  BR-E-03, BR-S-02) and add an item attribute or an account name, which
  BASIC leaves out (structural, CII only, reject).
  A Portuguese cork stopper maker bills a port wine house: stoppers
  priced per thousand (BT-149) with gross prices and price discounts, an
  amount of 1022.7575 rounded to 1022.76, a line allowance and a line
  charge, a free line at 0.00, books at 6 % with a VAT of half a cent
  rounded up, a quantity discount and the transport on the document at
  23 %; its variants break the check digit of the Portuguese VAT
  identifier (BR-INVOCHECK-2), leave the amount unrounded (BR-DEC-23, in
  UBL also UBL-DT-01), put the books at 23 % (BR-S-08), drop the line
  allowance's reason (BR-42, BR-CO-23) and leave the document allowance
  out of its total (BR-CO-11, BR-CO-13). A violin maker's credit note
  (381) refers to its advance payment invoice (386, BT-25, BT-26) and
  pays back the advance on a cancelled cello and its case less a
  cancellation fee of 10 % as a document allowance; its variants refer to
  the advance invoice by date only (BR-55, with UBL-SR-07 or
  FX-SCH-A-000415), drop the fee's reason (BR-33, BR-CO-21), put the case
  at 7 % (BR-S-08) and leave the fee unrounded (BR-DEC-01, in UBL also
  UBL-DT-01, in CII BR-CO-11, as CEN's CII rule adds it unrounded). A
  state forestry enterprise bills itself in XRechnung for a contractor
  with only a tax number (BT-32), a self-billed invoice (389) for timber
  harvesting per cubic metre with two decimals, a road repair with a line
  period, a deduction for damage on the document and the tally of logs
  embedded as CSV. A tax number does not identify a seller for BR-CO-26,
  so the contractor carries the supplier number the buyer gave it
  (BT-29); the variants drop it (BR-CO-26), drop the tax number (BR-S-02,
  BR-S-03, BR-DE-16), drop the Leitweg-ID (BR-DE-15) or the contact's
  telephone (BR-DE-6), both reject, write the cubic metres as FMQ
  (BR-CL-23) and embed the tally without file name (UBL-DT-07,
  CII-DT-106). `resend-forestry-self-billed-spaced` is that invoice sent
  again with its number in lower case and the tax number with spaces
  around the slashes: one document for the server.
  A steel stockholder bills a machine builder per tonne: plates in
  kilograms with a base quantity of 1000 KGM, a bar in tonnes with three
  decimals, the flame cutting and an alloy surcharge of 1500.6875 rounded
  as line charges, a quantity discount on a line, a loyalty discount of
  1.5 % and the freight on the document, and the VAT due on the delivery
  date (BT-8 code 35); its variants add a VAT point date besides the code
  (BR-CO-03), write the code as 1 (BR-CL-06, in CII also
  FX-SCH-A-000588), drop the surcharge's reason (BR-44, BR-CO-24) and, in
  UBL, name the profile MINIMUM of Factur-X in BT-24 (BR-INVOCHECK-4).
  `resend-steel-stockholder-spaced` is that invoice sent again with the
  VAT identifier in groups and the number in lower case: one document.
  A Rheingau winery bills an Australian importer in AUD with the VAT
  accounted for in EUR (BT-6, BT-111): wines exported (G) with an early
  order discount and the export papers on the document under G, guest
  rooms at 7 % and breakfasts at 19 % from the importer's visit, a
  deposit deducted and an international credit transfer (30) with BIC;
  its variants put a wine at 19 % (BR-G-05), write the buyer's country as
  AUS (BR-CL-14), the payment means as 99 (BR-CL-16) and charge the export
  papers without VAT category (BR-37, BR-G-08; in CII also the schema and
  FX-SCH-A-000481), each in CII with the code list rule of ZUGFeRD. A
  waste disposal company bills a town in XRechnung for a quarter (BG-14),
  each line with a period within it, a skip of rubble by weight in
  tonnes, three monthly instalments deducted (BT-113); its variants let
  the skip's transport end after the quarter (PEPPOL-EN16931-R111,
  reject), deduct one instalment only (BR-CO-16) and drop the seller's
  post code (BR-DE-4) or the buyer's city (BR-DE-8), both reject. A cash
  and carry grants a grocer its annual bonus as a credit note related to
  financial adjustments (83, a CreditNote in UBL) for a period (BG-14),
  at the rates of the purchases (7 % and 19 %) and referring to no single
  invoice; its variants put the food bonus at 19 % (BR-S-08), reverse
  the period (BR-29), drop the grocer's account (BR-50, in CII BR-61 and
  CII-SR-470) and give a VAT total of one rate only (BR-CO-14, BR-CO-15).
  A locksmith with only a tax number and the supplier number the town
  gave it (BT-29) bills a library in XRechnung for a night call paid on
  site by debit card (girocard, 55): a night surcharge of 50 % as a line
  charge, the whole amount paid (BT-113) and 0.00 due; its variants drop
  the card (BR-DE-24-a), add a credit transfer account besides it
  (BR-DE-24-b), state the surcharge as 40 % of its base
  (PEPPOL-EN16931-R040), all reject, and deduct too little as paid
  (BR-CO-16). A farmer taxed at the average rates of § 24 UStG sells hay
  and straw by the tonne and delivers it, all at the flat rate of 7.8 %
  (S with a decimal rate), with only a tax number and the farm number
  (BT-29) to identify him; its variants put the straw at 7 % (BR-S-08),
  compute the VAT at 7 % (BR-CO-17, BR-S-09) and drop the tax number
  (BR-S-02) or the farm number (BR-CO-26).
  A Dutch bicycle shop sells a cargo bike and a lock at 21 % with an
  allowance and a charge on their lines, repairs at the 9 % for bicycle
  repairs, credits a battery returned from the preceding invoice (BT-25) by
  a negative line, and has an allowance at 9 % and a charge at 21 % on the
  document and a deposit deducted; its variants credit the battery at 9 %
  (BR-S-08), leave it out of the line total (BR-CO-10, BR-CO-13), drop the
  allowance total (BR-CO-11, BR-CO-13), leave the deposit in the amount due
  (BR-CO-16) and drop the line charge's reason (BR-44, BR-CO-24). An
  XRechnung of tree care for a city's parks under a framework contract
  (BT-12) and a tender lot (BT-17), with the felling list embedded as CSV
  and the park as invoiced object (BT-18): its variants embed a ZIP file
  (BR-CL-24), drop the Leitweg-ID from BT-10 (BR-DE-15) or the seller's
  telephone (BR-DE-6), state the contract's allowance as 4 % of its base
  (PEPPOL-EN16931-R040), all reject, drop the line allowance's reason
  (BR-42, BR-CO-23) and compute the VAT before the allowance (BR-CO-17,
  BR-S-09).
  A Belgian caterer bills a staff party in the three Belgian rates (dinner
  and waiters at 12 % with a group allowance on the line rounded half up,
  drinks and tableware with a breakage charge at 21 %, sandwiches taken
  away at 6 %, travel costs on the document at 12 %), collected by SEPA
  direct debit with the Belgian structured communication; its variants put
  the sandwiches at 12 % or the travel costs at 21 % (BR-S-08), round the
  group allowance down a cent (BR-CO-10; in CII also BR-S-08, which CEN
  checks exactly in CII but to within one unit in UBL), count the breakage
  again in the charge total (BR-CO-12, BR-CO-13) and register the seller
  under a scheme of no list (BR-CL-11, in CII also FX-SCH-A-000581).
  `resend-belgian-caterer-dotted` is that invoice sent again with the VAT
  identifier as BE 0471.832.546 (the same document for the server). A
  driving school trains a haulier's drivers for the licence class CE and
  as professional drivers, exempt as vocational training (E, VATEX-EU-132-1I,
  with an allowance of 5 % on the document), besides textbooks at 7 % and
  the class B lessons of an apprentice at 19 % with a line allowance, two
  instalments paid; its variants exempt the class B lessons on their line
  or book the allowance at 19 % (BR-E-08, BR-S-08), give the exempt lessons
  a rate of 19 % (BR-E-05), drop the exemption reason (BR-E-10), use an
  exemption code of no list (BR-CL-22, in CII also FX-SCH-A-000589), deduct
  only one instalment (BR-CO-16) and reverse a line period (BR-30).
  A German webshop sells to a consumer in France under the One-Stop-Shop
  (French VAT at 20 % and 5.5 %, a voucher on the line, the shipping split
  over the two rates by the net amounts, paid by credit card when
  ordering, nothing due); its variants charge the whole shipping at 20 % or
  the book at 20 % (BR-S-08), leave the paid amount due (BR-CO-16), drop
  the reason of a shipping share (BR-38, BR-CO-22) and the seller's VAT
  identifier (BR-S-02, BR-S-04), and give the full card number (BR-51, in
  CII). The returned book is credited by a credit note naming the invoice
  (BT-25, BT-26) and refunded to the card; its variants credit the book at
  20 % (BR-S-08), compute the VAT at 20 % (BR-CO-17, BR-S-09) and name the
  invoice by its date only (BR-55, UBL-SR-07, in CII FX-SCH-A-000415).
  A wholesaler in the Azores supplies a hotel at the region's rates of
  4 %, 9 % and 16 %, lower than the mainland's, with a trade discount on
  the food at 4 % on the document; its variants put the wine at the
  mainland's 13 % or the discount at 16 % (BR-S-08), raise the VAT total a
  cent above the breakdowns (BR-CO-14) and break the check digit of the
  seller's NIF (BR-INVOCHECK-2).
  An oil mill in Apulia supplies a restaurant in Milan at the three
  Italian rates of 4 %, 10 % and 22 %, with the transport as a charge on
  the document at 22 % whose VAT of 58.564 rounds down; its variants put
  the honey at 22 % or the transport at 4 % (BR-S-08), give the VAT at
  22 % a euro and ten cents too high, beyond the unit of rounding the
  rules allow (BR-CO-17, BR-S-09), and break the check digit of the
  seller's partita IVA (BR-INVOCHECK-2).
  One case
  cannot be a variant: CEN does not report BR-CO-25 (an amount due
  without due date or payment terms). Nor does CEN check that the amount
  of an allowance or charge is its percentage of its base amount. The
  mappings write the elements of the quantity (BT-129) and of the code of
  the payment means (BT-81) even when they are empty, so leaving them out
  of `billing.xml` breaks the schema or BR-CL-16, not BR-22 or BR-49. CEN checks a VAT amount only to
  within one unit of the currency, so a VAT amount cut off at the cent
  instead of rounded breaks no rule.
  `billing.xml` is the BillingDocument written by hand, `valid-ubl.xml` and
  `valid-cii.xml` are written from it by the mappings and must be valid
  and map back to the same values, and every `invalid-<variant>-<syntax>.xml`
  breaks it on purpose and must report exactly the rules of its `rules`
  comment, with the verdict invalid, or reject where only the CIUS breaks.
  A `warning-<variant>-<syntax>.xml` gets only the warnings of its `rules`
  comment and stays valid (rules of XRechnung such as BR-DE-17, BR-DE-19,
  BR-DE-20, BR-DE-26, BR-DE-27 and BR-DE-28 are warnings); it has no line in `keys.txt`.
  `handwritten-prefixes` is written by hand instead, in UBL and CII with
  unusual namespace prefixes and a VAT identifier with spaces; both must map
  to the same values.
  `handwritten-hotel-split-cards` is a hotel bill paid by one card, written
  by hand as a BillingDocument holds one payment means: its invalid
  documents split the payment over two payment means, two cards
  (UBL-SR-54, CII-SR-495) or two SEPA direct debit mandates (UBL-SR-55; in
  CII CII-SR-496 and CII-SR-497 of the two mandate references, and the
  schema and FX-SCH-A-000174 of ZUGFeRD, which allow the payment terms
  once). These are BR-66 and BR-67 of EN 16931, which CEN checks under
  these IDs since its release 1.3.15.
  `handwritten-xrechnung-extension-sub-invoice-lines` is an XRechnung of
  the extension (BT-24) with a line broken down in two sub-invoice lines
  (`cac:SubInvoiceLine`), which EN 16931 does not provide for: they raise
  warnings only (UBL-CR-646), do not count in the sum of the lines
  (BT-106), and the rules of the extension (BR-DEX-n) are not checked;
  its invalid document raises the parent line, which counts (BR-CO-10,
  BR-S-08). Its CII has no sub-lines: in CII a sub-line (`ram:ParentLineID`,
  also of ZUGFeRD EXTENDED) is a line of its own to EN 16931 and would
  count twice in BT-106 (BR-CO-10, BR-S-08), so such invoices are not
  checked correctly yet.
  `handwritten-zugferd-extended-pdf-shopfitting-group-sub-lines` shows the
  way that works: EXTENDED in a PDF, 107 lines in three groups, each group
  line (`ram:LineStatusReasonCode` GROUP) of no amount and its sub-lines
  (DETAIL) pointing to it by `ram:ParentLineID`; CEN only warns
  (CII-SR-036, CII-SR-038). Its invalid documents give the group lines
  the subtotals FeRD allows them (BR-CO-10, BR-S-08) or no item name
  (BR-25). A handwritten scenario can have a PDF too.
  A scenario with a PDF also writes every CII document as
  `<name>-cii.pdf` (a PDF of ZUGFeRD / Factur-X made with
  `internal/pdfattach/pdfgen`), which must report the same as the XML and
  nothing about the container: `zugferd-extended-building-supplies-312-lines`
  (the profile EXTENDED, checked against EN 16931 alone, 312 lines in units
  of Rec 21 such as XCT, XPX, XRO, XTU) and
  `xrechnung-2026-library-books-pdf-120-lines` (the profile XRECHNUNG as
  `xrechnung.xml`, 120 lines with the library discount of § 7 BuchPrG) and
  `zugferd-en16931-pdf-office-supplies-264-lines` (the profile EN 16931 as
  `factur-x.xml`, 264 lines at 19, 7 and 0 %: postage stamps exempt at
  face value, prices per hundred, gross prices with a price discount,
  line allowances and charges, SEPA direct debit) and
  `zugferd-basic-pdf-heating-engineer-advance-paid` (the profile BASIC as
  a craftsman sends it: an advance paid, BT-113, deducted from the amount
  due), `zugferd-extended-pdf-garden-returns-credit-note-160-lines` (a
  credit note of the profile EXTENDED, 160 lines with GTIN, UNSPSC class
  TST and country of origin, units XBE, XCR, XSA, discount reason 68,
  charge reason ADT, set off with payment means 97) and
  `xrechnung-2026-pdf-fuel-card-fleet-discount-credit-note-210-lines` (an
  XRechnung credit note as `xrechnung.xml`, 210 lines with a price per 100
  litres, a period and three item attributes per line).
  `telecom-quarter-gln-rare-codes` uses valid codes seldom seen (BT-8 3,
  GLN 0088, EAS 9930, QAN, SAN, E48, allowance reason 105, note subject
  SUR, payment means 31) and breaks each of them, as does
  `danish-wind-service-swedish-park-cvr-orgnr` (the Danish CVR number
  0184 and the Swedish organisation number 0007 as legal registration and
  electronic address, DKK under reverse charge, units E49, KT, XBA,
  allowance reason 103, charge reason ADR), and
  `furniture-delcredere-390-buying-group-150-lines` (a delcredere invoice,
  BT-3 390, with a buying group as payee, a trading name, the buyer's item
  numbers and units SET, MTK). Two more with a PDF:
  `zugferd-extended-pdf-electronics-usd-vat-in-eur-420-lines` (EXTENDED in
  US dollars with the VAT also in euro, BT-6 and BT-111, 420 lines with
  base quantities of 100 and 1000, GTIN, HS code, origin and the buyer's
  item number) and
  `xrechnung-2026-pdf-hospital-kitchen-daily-deliveries-364-lines` (the
  profile XRECHNUNG, 364 lines with a delivery note in a line note and a
  day as line period, returned empties at a negative quantity, discounts
  per rate, the tender lot BT-17 and a cash discount with its base amount).
  In CII, CEN's BR-DEC-15 also fires when BT-6 is given without BT-111.
  Three more as PDF: `zugferd-extended-pdf-newspaper-photos-self-billed-389-214-lines`
  (EXTENDED for a self-billed invoice, BT-3 389, with the line object
  identifier BT-128, item attributes BG-32 and kilometres KMT),
  `zugferd-basic-pdf-motor-parts-core-deposits-266-lines` (BASIC with 266
  lines, GTINs, units SET, PR, LTR, XCI, XBG, core deposits credited at a
  negative quantity, direct debit) and
  `xrechnung-2026-pdf-university-lab-consumables-unspsc-version-181-lines`
  (UNSPSC with its list version, EAS 0060, third address lines, a GLN as
  delivery location). CEN's CII rule BR-CO-17 allows a VAT amount (BT-117)
  up to 1.00 off, UBL's does not.
  Two more of the profile EXTENDED as PDF with document types rarely seen:
  `zugferd-extended-pdf-textile-rental-consolidated-385-224-lines` (a
  consolidated invoice, BT-3 385, 224 lines with a delivery note, a week
  and a cost centre each, units KGM, XTY, XBG, allowance reasons 65 and
  104, charge reasons LA and AAT) and
  `zugferd-extended-pdf-book-returns-consolidated-credit-note-262-150-lines`
  (a consolidated credit note, BT-3 262, with three preceding invoices,
  list prices less the bookseller's discount and payment means ZZZ).
  `xrechnung-2026-pdf-belgian-seminars-reverse-charge-eas-0208-182-lines`
  is the profile XRECHNUNG from a Belgian seller under the reverse charge,
  reached by its enterprise number (EAS 0208), with 182 lines in days
  (DAY), labour hours (LH) and months (MON).
  `zugferd-extended-pdf-tool-wholesale-poland-intra-community-incoterm-241-lines`
  is an intra-community supply (K) as EXTENDED in a PDF: 241 lines with
  HS code and origin, prices per thousand (NAR), cases (XCS), a new
  outlet discount (66), an Incoterm discount (70), packing, freight and
  an insurance charge without reason code, and commissioning on site
  under the reverse charge (AE); its variants break the rules of K
  (BR-IC-02 to 05, 10 to 12) and the code lists.
  `xrechnung-2026-pdf-school-solar-zero-rate-z-179-lines` brings the
  zero rate (Z) of § 12 Abs. 3 UStG into the profile XRECHNUNG: solar
  systems on four schools beside work at 19 %, GTINs, units MTK, LS and
  ANN; a maintenance year after the delivery date is valid as line
  period, but outside an invoicing period (BG-14) breaks
  PEPPOL-EN16931-R111.
  `zugferd-en16931-pdf-restaurant-group-credit-note-381-168-lines` is a
  credit note of the profile EN 16931 in a PDF: 168 lines of returns and
  price corrections from three preceding invoices at 7 and 19 %, the
  tax point as a code (BT-8 35, in CII 29 of UNTDID 2475) and the refund
  paid to the buyer's account.
  `zugferd-extended-pdf-trade-fair-stands-basel-chf-not-subject-o-168-lines`
  is an EXTENDED PDF in CHF not subject to VAT (O) in all 168 lines:
  exhibition stands at a fair in Basel, the seller with only its tax
  number (counted under it), units MTK, MTR, KWH, DAY, HUR and KMT,
  reasons 64 and SH; a VAT identifier of seller or buyer breaks BR-O-02
  to 04, a line at 19 % in CII also BR-O-11.
  `xrechnung-2026-pdf-ev-fleet-charging-sessions-kwh-attributes-229-lines`
  is an XRechnung PDF of 229 charging sessions in KWH, each with its day
  as line period, the charging point and licence plate as item
  attributes (BG-32) and a cost centre, plus fees per month (MON) and
  minute (MIN); a session after the invoicing period breaks
  PEPPOL-EN16931-R111, an attribute without value BR-54.
  The test also checks the key the server counts a document by (BT-31 or
  else BT-32, plus BT-1): the UBL and the CII of a scenario have the same
  key, so they count once; `not-countable` has none. `keys.txt` lists the
  key of every valid document for the tests of the server. Rewrite the documents
  with `go test -run TestScenarios -update-scenarios`; `TestCENOneToOne`
  compares them with CEN too.
- Broken input (empty, not well-formed, foreign namespace, too large,
  nested too deep), a
  large invoice with 4000 lines, concurrent checks.
- The HTML report keeps every value of every test case and links findings
  and values both ways. Golden files in `testdata/golden` are rewritten with
  `go test -run TestGoldenHTML -update-golden`.

| Variable | Effect |
|---|---|
| `EN16931_UBL_SCHEMA_DIR` | Validates every UBL document the mapping writes against the UBL 2.1 schemas. |
| `EN16931_CII_SCHEMA_DIR` | Validates every CII document the mapping writes against `CrossIndustryInvoice_100pD16B.xsd` in that directory. |
| `EN16931_CEN_EXAMPLES` | A directory of invoices, for example the `examples` folders of the ZIPs of CEN: `TestCENOneToOne` compares invocheck with CEN on them too. |
| `EN16931_CEN_TESTS` | The folder `test` of eInvoicing-EN16931 at the tag of a release: `TestCENUnitTests` runs its unit tests (`Invoice-unit-UBL`, `CreditNote-unit-UBL`, `cii`) with the stylesheets of that release and checks the expectations of CEN (`success`, `error`, `warning` and their number). The release is the latest, or `EN16931_CEN_TESTS_RELEASE`. Tests of CEN that its own release does not meet are listed in `cenUnitTestsWrong`. |
| `MAPGEN_UBL`, `MAPGEN_CII` | Schemas of the syntaxes for the tests of `tools/mapgen`. |
| `CODELISTGEN_INPUT` | Genericode releases for the tests of `tools/codelistgen`. |
| `XRECHNUNG_GENERATED` | `generated/` of the release `xrechnung-3.0.2-schematron-2.1.0` of KoSIT: compares invocheck with the Schematron of every release on these documents. |
| `XRECHNUNG_KOSIT_TESTS` | `test/instances` of xrechnung-schematron at the tag of a release: `TestXRechnungKoSITUnitTests` applies the instructions of XML-Mutate in its unit tests (`identity`, `remove`, `code`, `empty`) and checks the expectations of KoSIT (`schematron-valid`, `schematron-invalid`) with the Schematron of that release. The release is the latest, or `XRECHNUNG_KOSIT_TESTS_RELEASE` (for example `2.4.0`). |
| `INVOCHECK_STDNUM_VAT` | `tests/test_eu_vat.doctest` of python-stdnum: its valid VAT identifiers must pass the rules. |
| `ZUGFERD_EXAMPLES` | `Beispiele` of the German package of ZUGFeRD: the examples of MINIMUM and BASIC WL, and only those, break BR-INVOCHECK-4; compares invocheck with the Schematron of FeRD for BASIC and EN16931 on all of them. |

## Licences

| Part | Licence |
|---|---|
| invocheck: code, schema, mappings, view, rules BR-INVOCHECK-n | Apache-2.0 (`LICENSE`) |
| XRechnung Schematron of KoSIT, `cius/xrechnung-*` | Apache-2.0 (`LICENSE` in each release) |
| ZUGFeRD / Factur-X profiles of FeRD, `cius/zugferd-*` | Apache-2.0, per the specification (`LICENSE` and `README.md` in each profile) |
| Peppol BIS Billing 3.0 of OpenPeppol | not included: published without a licence, see CIUS |
| EN 16931 code lists, from the genericode files of the European Commission | see the Registry of supporting artefacts; the codes come from ISO, UN/ECE and others |
| Go modules linked into CLI, app and server | MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0, each listed with its text and, if it has one, its `NOTICE` file |

`THIRD_PARTY_NOTICES.md` and the list the app shows,
`cmd/invocheck-app/frontend/licenses.json`, are generated by
`go run ./tools/licenses` from the `LICENSE` files in `cius/` and the Go
modules that `go list` finds in the CLI and the app for macOS arm64 and
Windows amd64 and in the server for Linux amd64 and arm64 (without cgo).
The app lists only what it includes. Run it after adding a CIUS or changing a dependency;
`go run ./tools/licenses -check` fails if the files are not current, and
the release pipeline runs it.

## Releases

Before a release, check the entries of [docs/deviations.md](docs/deviations.md)
whose review date has come.

`.github/workflows/release.yml` builds on a tag `v*` (`git tag v0.1.0 &&
git push origin v0.1.0`) and publishes a GitHub release with:

| Package | Contents |
|---|---|
| `invocheck-<version>-macos-arm64.zip` | `invocheck.app` (Apple silicon), `cli/invocheck` |
| `invocheck-<version>-windows-amd64.zip` | `invocheck.exe` (the app, needs the WebView2 runtime of Windows, which Windows 10 and 11 have), `cli/invocheck.exe` |
| `invocheck-server-<version>-linux-amd64.tar.gz`, `-linux-arm64.tar.gz` | The server `invocheck-server`, static (`CGO_ENABLED=0`), with the systemd units, sysusers/tmpfiles files, `server.example.yaml` and `install-linux.md` |
| `invocheck-server_<version>-1_amd64.deb`, `_arm64.deb`, `invocheck-server-<version>-1.x86_64.rpm`, `.aarch64.rpm` | The same server as a package (docs/install-linux.md) |
| `SHA256SUMS.txt` | Checksums of the packages |

Each package also holds `README.md`, `LICENSE` and `THIRD_PARTY_NOTICES.md`.
The Docker image of the server (`deploy/Dockerfile`, linux/amd64 and
linux/arm64) is pushed to `ghcr.io/<owner>/invocheck-server:<version>`
and `:latest`.
The pipeline first checks the formatting, vets and tests the library and
the server (with the race detector) on Linux, checks the licences and runs
`govulncheck` on all three modules (the app's for Windows, the platform
on which it needs no cgo), then builds on `macos-14` and `windows-latest`
(the app with Wails, its version taken from the tag), tests the app on
each, and releases. Started by hand it builds without releasing; the
packages are artifacts of the run. The workflows build with the latest
patch release of a supported Go minor version (`GO_VERSION: 1.27.x`),
not the exact `go` line of `go.mod` (setup-go would install 1.25.0, and
Go 1.25 no longer gets security fixes), so the programs carry the fixes
of the standard library; `deploy/Dockerfile` (`GO_VERSION=1.27`)
likewise. Raise both when a new Go minor version comes out (Go supports
the last two). The image's
build stage runs on the builder's platform and cross-compiles, so the
arm64 image needs no emulation.

### Release dry run

Most of the release can be reproduced without a tag (1 December 2026, on
Linux amd64):

```sh
actionlint                                    # with shellcheck installed
for a in amd64 arm64; do deploy/linux/package.sh 0.0.0-dev "$a" dist; done
dpkg-deb --info dist/*_amd64.deb; dpkg-deb --contents dist/*_amd64.deb
for a in amd64 arm64; do
  docker buildx build --platform "linux/$a" -f deploy/Dockerfile -t "invocheck-server:$a" --load .
done
go run ./tools/licenses -check
govulncheck ./...; (cd server && govulncheck ./...)
(cd cmd/invocheck-app && GOOS=windows govulncheck ./...)
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./cmd/invocheck   # and windows/amd64
(cd cmd/invocheck-app && wails build -clean -skipbindings -platform windows/amd64)
```

The dry run built all of these; the amd64 .deb and .rpm installed in
Debian 12 and Fedora 41 containers (user, modes, a subcommand as
`invocheck`, reinstall, removal), and the amd64 image answered
`/healthz` read-only with all capabilities dropped. Two builds of a
commit gave the same packages byte for byte.

Not reproducible locally: the app for macOS (Wails needs cgo and the
macOS SDK), the installation of the .deb under systemd
(`deploy/linux/smoke-test.sh` needs a machine that boots systemd, as the
GitHub runner does), the push to ghcr.io and `gh release create`.
`govulncheck` needs `vuln.go.dev`, which the dry run could not reach.
In its place the packages linked into the programs (`go list -deps` for
each program and platform) were matched against the OSV records of the
Go vulnerability database (github.com/golang/vulndb, `data/osv`, as of
24 November 2026), by version and import path but without
govulncheck's call graph. Built with Go 1.25.0 that found 58 records in
the standard library (Go 1.25 is out of support; the fixes are in 1.26.11
and 1.27.4) and five in modules: go-jose v4.1.3 (JWE panic, via
go-oidc), golang.org/x/crypto/ssh v0.55.0 (two DoS, via the SFTP
provider) and golang.org/x/net/html v0.56.0 (two, via Wails in the
app). After raising those modules (go-jose v4.1.9, x/crypto v0.59.0,
x/net v0.63.0) and the build to Go 1.27 nothing is left. govulncheck
itself runs in the release workflow.

The programs are not signed yet. macOS asks before the first start of
the app (open it with a right click → Open, or remove the quarantine with
`xattr -dr com.apple.quarantine invocheck.app`); Windows SmartScreen warns
likewise. Signing needs certificates that live as secrets of the
repository: on macOS a Developer ID Application certificate, `codesign
--options runtime` and notarisation with `xcrun notarytool`; on Windows an
Authenticode certificate and `signtool`. Both would be steps after the
build in the matrix.

## Code lists

invocheck checks the codes with the rules of CEN (BR-CL-n). The meanings of
the codes in the HTML view (`visualization/billing-to-html-codes.xsl`) are
generated by `tools/codelistgen` from every published release of the
EN 16931 genericode code lists; on request (`-out`) it also writes a schema
of code list checks, which invocheck no longer uses. Which business term
uses which list is set in `tools/codelistgen/bindings.xml`. The releases are published as
"Genericode files" in the
[Registry of supporting artefacts to implement EN16931](https://ec.europa.eu/digital-building-blocks/sites/spaces/DIGITAL/pages/467108974/Registry+of+supporting+artefacts+to+implement+EN16931);
the files in this repository are generated from the 9 releases from
2021-05-17 to 2026-05-15. When a new release comes out, download all
releases and generate the meanings again (directories or ZIP archives,
nested archives included):

```bash
go run ./tools/codelistgen -labels visualization/billing-to-html-codes.xsl <releases>...
CODELISTGEN_INPUT=<releases> go test ./tools/codelistgen
```

`TestGeneratedUpToDate` makes sure the generated file is not edited by hand;
it needs `CODELISTGEN_INPUT`.

The code lists 18.0 (published 12 October 2026, effective 15 November 2026)
are not read yet: the registry could not be reached when they were checked
for (1 December 2026). The checks are not affected, as CEN 1.3.17 has their
codes; but the HTML view shows the new codes without a name: ICD 0249 to
0251, EAS 9960 and the Spanish exemption reasons `VATEX-ES-*`.
`TestCENCodesHaveNames` lists them in `cenCodesAwaitingList`; generate the
names with all ten releases and empty that list.

## Layout

| Path | Content |
|---|---|
| `*.go` | The library: format detection, pipeline, HTML report |
| `cmd/invocheck` | Command line tool |
| `cmd/invocheck-app` | Desktop app, a Go module of its own because of Wails |
| `server/` | The HTTP server, a Go module of its own, see [Server](#server) |
| `deploy/` | Dockerfile, compose files and example configuration of the server; `deploy/linux/` the systemd units and the .deb/.rpm packaging |
| `cen/` | The validation artefacts of CEN for EN 16931, one directory per release, unchanged, EUPL 1.2, with the German texts of their rules (`messages.xml`). Embedded |
| `schema/` | XSD 1.1 of the structure of the BillingDocument, the format of the view: order, number and types of the business terms, no business rules. Entry point `en16931-billing-document.xsd`. Embedded |
| `mapping/<syntax>/mapping.xml` | Mapping table between BillingDocument and the syntax (`ubl`, `cii`), maintained by hand |
| `mapping/<syntax>/handlers.xsl` | Hand-written templates for entries that are not a plain path (UBL: BG-1, BG-16. CII: BG-16) |
| `mapping/<syntax>/*.xsl` | Generated by `tools/mapgen`: the syntax to BillingDocument and back, and the checks before each way, as SVRL. Embedded |
| `visualization/billing-to-html.xsl` | The invoice as HTML to read and print, in German or English (parameter `lang`). Embedded |
| `rules/invocheck-rules.xsl` | The rules of invocheck beyond EN 16931, BR-INVOCHECK-n. Embedded |
| `cius/` | The rules of the CIUS, as published, with the texts in the other language. Embedded |
| `visualization/billing-to-html-codes.xsl` | Meanings of the codes, generated by `tools/codelistgen`. Do not edit |
| `tests/cases` | One directory of BillingDocuments per business rule, and the tests of schema, mappings and view in `tests/` |
| `tests/ubl`, `tests/cii` | The same cases in UBL and CII, written by the mappings, to try invocheck on real syntaxes. Do not edit |
| `tests/invocheck` | Test cases of the rules of invocheck in UBL and CII, one directory per rule |
| `tests/cius` | Test cases of the rules of the CIUS in UBL and CII, one directory per CIUS and rule |
| `tests/scenarios` | Made-up invoices of whole business cases in UBL and CII, valid and broken on purpose |
| `testdata/` | Inputs and golden files of the library tests |
| `tools/mapgen` | Generates the mapping stylesheets from the mapping tables, see [its README](tools/mapgen/README.md) |
| `tools/codelistgen` | Generates the code list checks and the code meanings, see [Code lists](#code-lists) |
| `internal/pdfattach` | Reads the embedded files and XMP metadata of a PDF; `pdfgen` writes the test PDFs |
| `tools/pdfgen` | Embeds an invoice XML in a small PDF, to try invocheck on a PDF |
| `tools/licenses` | Writes `THIRD_PARTY_NOTICES.md` and the licences the app shows, see [Licences](#licences) |
| `.github/workflows/release.yml` | Release pipeline for macOS arm64 and Windows amd64, the Linux server and its Docker image, see [Releases](#releases) |
| `.github/workflows/ci.yml` | Vets and tests the library and the server (with the race detector) and checks the licences on every push |
| `docs/server-design.md` | Design of the invocheck server (multi-tenant HTTP service): requirements, architecture, decisions and milestones, with the status of each |
| `docs/server-history.md` | Build log of the server: every deviation from the design by milestone and every review finding in detail |

The schema needs an XSD 1.1 processor; the generated stylesheets are plain
XSLT 2.0.

After a change of a mapping table, generate the stylesheets again. The
schemas of the syntaxes are only needed for that and are not part of the
repository: put `xsdrt` of the OASIS `UBL-2.1.zip` and `cii/schema` of
eInvoicing-EN16931 into `syntax-schemas/`, which git ignores.

```bash
go run ./tools/mapgen -mapping mapping/ubl/mapping.xml -schema schema \
  -syntax <UBL-2.1.zip>/xsdrt -out mapping/ubl
go run ./tools/mapgen -mapping mapping/cii/mapping.xml -schema schema \
  -syntax "<eInvoicing-EN16931>/cii/schema/D16B SCRDM (Subset)/uncoupled clm/CII/uncefact/data/standard" \
  -out mapping/cii
```

Then run `go test ./...`, and rewrite the golden files with
`go test -run TestGoldenHTML -update-golden` if the report changes on
purpose.

## Known limits

- invocheck follows the artefacts of CEN 1:1, also where we read EN 16931
  otherwise; such points are listed with a review date in
  [docs/deviations.md](docs/deviations.md), to check before each release.
  Now: BR-49 in CII for payment instructions of nothing but BT-83, BT-89 and
  BT-90 (CEN issue #539).
- go-xslt cannot validate against a compiled schema, so every check compiles
  the schema of the structure again (a few milliseconds, nearly all the time
  of its validation).
- The stylesheets of CEN take most of the time of a large invoice: one with
  4000 lines takes about 5 s. Their time grows with the square of repeated
  elements (8000 notes about 4 s); go-xslt 0.4.3 made a large invoice about
  a fifth faster but did not change that growth.
- The HTML view takes about 0.2 ms per invoice line.

# Notes for go-xslt: where invocheck spends its time

Findings from profiling invocheck with go-xslt v0.4.3 (November 2026), for
the author of go-xslt. invocheck does not change go-xslt; these are the
places where a change in the engine would make the checks of invocheck
(and of its server) faster. All numbers are from a 4-core Xeon at
2.1 GHz shared with other work, so they are rough; the ratios held over
repeated runs.

How to reproduce:

```sh
# The library: a few invoices of tests/scenarios, one after the other.
go test -run '^$' -bench 'BenchmarkCheckScenario' -benchmem -cpuprofile cpu.out .
# The server: concurrent checks of the whole mix of tests/scenarios.
cd server && go build -o /tmp/ics ./cmd/invocheck-server && cd ..
/tmp/ics loadtest -c 8 -n 300 -cpuprofile cpu.out
go tool pprof -top -cum /tmp/ics cpu.out
```

## 1. Template matching scans every template of the stylesheet (largest)

`(*engine).matchingTemplates` (internal/xslt/modes.go) loops over
`eng.sheet.templates`, all templates of the stylesheet, for every node
that `xsl:apply-templates` (or a built-in template) reaches, and skips
those of other modes with `matchesMode`. A Schematron compiled to XSLT
has one mode per pattern and walks the whole document once per mode, so
the work is nodes x modes x all templates.

The Schematron of ZUGFeRD 2.5.2 EN16931
(`cius/zugferd-2.5.2-en16931/schematron/cii/FACTUR-X_EN16931.xslt`) has
522 templates in 72 modes. In the load test of the server with the 733
invoices of tests/scenarios, the 262 invoices with that CIUS took
190 ms on average against 20 to 25 ms for the others, and
`matchingTemplates` was 38% of all CPU time of the server (4 s of it
flat, in the loop itself), under `builtinTemplate`.

An experiment, an index of the templates per mode that keeps their order
(so the result and the precedence rules are unchanged):

```go
// in matchingTemplates
for _, t := range templatesForMode(eng.sheet, mode) { // was: eng.sheet.templates

var modeIndex sync.Map // modeKey -> []*Template

type modeKey struct {
	ss   *Stylesheet
	mode string
}

func templatesForMode(ss *Stylesheet, mode string) []*Template {
	k := modeKey{ss, mode}
	if v, ok := modeIndex.Load(k); ok {
		return v.([]*Template)
	}
	var ts []*Template
	for _, t := range ss.templates {
		if t.pattern != nil && t.matchesMode(mode) {
			ts = append(ts, t)
		}
	}
	modeIndex.Store(k, ts)
	return ts
}
```

| Check (`BenchmarkCheckScenario`) | v0.4.3 | with the index |
|---|---|---|
| advance-payment/valid-cii.xml (ZUGFeRD) | 80 ms | 30 ms |
| solar-installer-many-lines/valid-cii.xml (ZUGFeRD, 30 lines) | 479 ms | 144 ms |
| invoices without that CIUS | unchanged | unchanged |

`go test ./...` of invocheck passes with the patch (go-xslt's own suite
was not run). In the engine the index belongs on the compiled Stylesheet (built at compile
time, it is immutable afterwards, which keeps a Stylesheet safe for
concurrent use), not in a global map. After it, `matchingTemplates` is
still 18% of a ZUGFeRD check: a second level keyed by the node kind and
the expanded name of the last step of each pattern (with one list for
patterns that have none, such as `node()` or `*`, merged by precedence
and priority) would make most nodes meet only the templates that can
match them, as Saxon and libxslt do.

## 2. A schema cannot be compiled once and used for many validations

`engine.ValidateRequest` takes the schema documents as text, and package
`xsd` is a read-only view without a `Validate`, so every validation
compiles the schema again: compiling it alone takes 2.8 ms
(`BenchmarkSchemaCompile`), a whole validation 2.6 ms
(`BenchmarkValidate`), i.e. the compilation is nearly all the time of
the validation and about 10% of the check of a small invoice
(25 ms). An API like `xsd.Compile(...)` returning a `*Schema` with
`Validate(ctx, instance)`, safe for concurrent use, would remove it. A
CIUS with a schema of its own (ZUGFeRD) pays it twice per check.

## 3. The same document is parsed again for every stylesheet

A check runs four stylesheets on the invoice (syntax checks, mapping,
EN 16931, the CIUS) and three on the BillingDocument (rules, view,
validation), each with `TransformRequest.Source` as a string, so the
invoice is parsed four times. Parsing (`xmltree.parseDecoded`) is 6 to
14% of a check. An API to parse a document once into an immutable tree
and pass it to several transforms (`TransformRequest.Doc`, or
`engine.Parse` returning a value the requests accept) would save most of
it.

## 4. Allocations and the garbage collector

A check of a small invoice allocates 7.3 MB in 83,000 allocations; a
ZUGFeRD invoice with 30 lines 34 MB in 520,000. The collector is 17 to
28% of the CPU time (`runtime.gcBgMarkWorker`, `scanobject`), and one
shared Checker on 4 cores does 4 parallel checks only 1.6 times as fast
as one (`BenchmarkCheckParallel`: 21 ms per check against 33 ms
serially). With `GOGC=200` the parallel benchmark took 15.7 ms per check, but in the
load test of the server the runs with 100 and 200 overlapped (10 to 28
checks a second either way, on a machine busy with other work), and
the live heap of the server is already about 250 MB (the compiled
stylesheets, which every cycle marks again), so invocheck keeps the
default.
Fewer pointer-rich temporaries in pattern matching and path evaluation
(`evalPathNodes`, `collectDescendantsFiltered`, `appendMatches`) would
help every check.

## 5. xs:decimal values are compared as doubles (correctness)

Found with the unit tests of KoSIT (`TestXRechnungKoSITUnitTests`,
1 December 2026). Arithmetic on `xs:decimal` is exact in go-xslt v0.4.3
(`xs:decimal(158) div xs:decimal(14)` gives `11.285714285714285714`), but
the value comparisons (`=`, `<`, `<=`, ...) of two decimals are not:

```xpath
xs:decimal('563.2857142857143') <= xs:decimal('563.285714285714285714')  (: true, should be false :)
xs:decimal('563.2857142857143')  = xs:decimal('563.285714285714285714')  (: true, should be false :)
xs:decimal('1.00000000000000001') > 1                                    (: false, should be true :)
```

XPath 2.0 compares two `xs:decimal` (and `xs:integer`) values as decimals;
only a comparison with an `xs:double` or `xs:float` promotes to double. The
rules of the artefacts compare amounts with at most a few decimals, where a
double is exact enough, so no case of invocheck differs. Only the HUF test
of KoSIT for PEPPOL-EN16931-R120 hits it: a line net amount off by
1.000000000000015 against a slack of 1 passes. `kositUnitTestsEngine` in
`kosit_unittests_test.go` lists it and fails once the engine compares
decimals exactly.

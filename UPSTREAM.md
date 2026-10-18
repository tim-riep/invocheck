# Changes for en16931-xsd

`en16931-xsd/` is a copy of the project en16931-xsd and is replaced as a
whole by every new version. Everything invocheck changes in it is listed here
so that it goes back into en16931-xsd. Once a change has arrived there,
remove it from this file.

All tests of en16931-xsd pass with these changes, also with
`EN16931_MUTATION=1`, and those of `tools/mapgen` and of codelistgen, which
now lives in invocheck (see 6).

## 1. `data-path` on every value of the HTML view

**Where:** `visualization/billing-to-html.xsl`, new test
`tests/visualization_path_test.go`.

Every value (`span.v` of the template `v`, and the links of BT-124 and
BT-125) carries the path of its element in `data-path`, in the form of the
paths of go-xslt's validation errors:

```html
<span class="v amount" title="BT-131" data-path="/BillingDocument[1]/Line[2]/NetAmount[1]" data-value="100.00">100,00</span>
```

invocheck uses it to relate a schema error to the value it is about.

- The function `v:path` builds the path from local names and positions among
  the siblings of the same name. The positions are computed once, in one pass
  (`v:positions`, key `v:position`), because counting the preceding siblings
  for every value made the page quadratic in the number of lines. The
  elements of that table are in the namespace of `v`, because the default
  namespace of the stylesheet is XHTML and `match="p"` would not find them.
- `TestVisualizationPaths` checks for every valid test case that every
  element with a value has its `data-path` in the page and every `data-path`
  names such an element. `TestVisualization` still passes: no value is lost.

## 2. Code lookup by key in the HTML view

**Where:** `visualization/billing-to-html.xsl`, `v:code`.

`v:code` searched `$v:code-lists` (4790 codes) for every code. It now looks
codes up with the key `v:code` (list name and code). The generated
`billing-to-html-codes.xsl` is unchanged.

Measured with go-xslt on an Apple M4, with the change of 1 included: an
invoice with 2000 lines takes 0.45 s instead of 2.2 s; a small invoice takes
about 3.5 ms longer, the time to build the key.

## 3. No rule identifier at the start of the code list messages

**Where:** `tools/codelistgen/codelists.xsl` of invocheck (see 6) and the
generated `schema/en16931-codelists.xsd`.

The messages were "BT-55: the value is not a valid code …", while
`msg:message/@rule` carries BT-55 already, so a tool that shows rule and text
showed it twice. They now read "The value is not a valid code …" and "Der
Wert ist am Rechnungsdatum kein gültiger Code …".

The genericode releases were not at hand, so `en16931-codelists.xsd` was
changed by hand in the way the changed generator writes it: the prefix
removed from all 76 messages, "the" capitalised in English. Once the
releases are there, `TestGeneratedUpToDate` of codelistgen in invocheck shows
whether both agree; then generate the file again.

The tests still find the code list rules: `mentions` in `rules_test.go`
matches the "BT-55:" at the start of the `xs:documentation`, which stays.

## 4. Rules about one line, allowance, charge or VAT breakdown on its own type

**Where:** `schema/en16931-billing-document.xsd`.

54 assertions stood on `BillingDocumentType` as
`every $x in en:Line/en:VATInformation[…] satisfies …`, although they only
look at that one element. Their errors were reported at `/BillingDocument[1]`
and could not be related to the line. They now stand on the type of the
element, with the predicate turned into a condition:

```xml
<!-- before, on BillingDocumentType -->
<xs:assert test="every $i in en:Line/en:VATInformation[en:VATCategoryCode = 'S'] satisfies (exists($i/en:VATRate) and xs:decimal($i/en:VATRate) gt 0)">
<!-- after, on LineVATInformationType -->
<xs:assert test="not(en:VATCategoryCode = 'S') or (exists(en:VATRate) and xs:decimal(en:VATRate) gt 0)">
```

| Type | Rules, for every VAT category (S, Z, E, AE, IC, G, O, IG, IP) |
|---|---|
| `LineVATInformationType` | BR-x-5 |
| `DocumentAllowanceType` | BR-x-6 |
| `DocumentChargeType` | BR-x-7 |
| `VATBreakdownType` | BR-x-9, BR-x-10 |

Messages and documentation are unchanged. A document with two wrong lines
now gets one error per line instead of one for the document. BR-x-8 stays on
the document: it sums over lines, allowances and charges.

The move was done by a script. It takes only assertions whose body uses
nothing but the variable of the `every`, so the meaning is the same. It
is worth a look in review all the same.

## 5. `terms` on the messages of the rules about the whole document

**Where:** `schema/en16931-billing-document.xsd`.

The assertions that remain on `BillingDocumentType` (totals BR-CO-*, BR-53,
BR-x-1 to 4 and 8, BR-IC-11/12, BR-O-11 to 14, …) get an attribute `terms`
on their `msg:message`: the business terms the rule is about, in the order
the message names them.

```xml
<msg:message rule="BR-CO-10" terms="BT-106 BT-131" xml:lang="en">The sum of line net amounts (BT-106) …</msg:message>
```

go-xslt ignores the attribute. invocheck reads it from the schema and marks
the value of the first term that occurs exactly once in the invoice, for
BR-CO-10 the sum of the line net amounts. Code list rules need no `terms`:
their rule is the business term.

The terms were taken from the business terms in the English message of
each rule (100 messages, 50 rules), not chosen by hand. Rules whose
message names no business term (BR-S-1 and the like) have none. Where a rule
is about a missing element (BR-S-2: BT-31, BT-32, BT-63), there is no value
to mark and nothing happens. A review should check whether a term is
missing or one too many anywhere.

**Result:** of the 324 errors of the invalid test cases, invocheck can now
relate 223 to a value (before: 99).

## 6. codelistgen moves to invocheck

**Where:** `tools/codelistgen` (removed in the copy), `README.md`.

codelistgen, with its binding of business terms to code lists
(`bindings.xml`) and its stylesheet, is now part of invocheck as
`tools/codelistgen`, in the module of invocheck. en16931-xsd keeps only what
it generates, `schema/en16931-codelists.xsd` and
`visualization/billing-to-html-codes.xsl`, and takes them over from
invocheck.

- Remove `tools/codelistgen` from en16931-xsd.
- `README.md` of en16931-xsd says where the code list files come from and no
  longer lists codelistgen, its command and its test variables.
- In invocheck, `CODELISTGEN_SCHEMAS` defaults to the schema of the copy, and
  the new `TestGeneratedUpToDate` compares the generated files of the copy
  with what codelistgen writes from `CODELISTGEN_INPUT`.

# mapgen

Generates the mapping between the BillingDocument format and a syntax
binding of EN 16931 from one mapping table. The repository has two, in
`mapping`:

| Mapping | Syntax |
|---|---|
| `mapping/ubl/mapping.xml` | UBL 2.1 Invoice and CreditNote |
| `mapping/cii/mapping.xml` | UN/CEFACT CII D16B CrossIndustryInvoice |

```sh
go run . -mapping ../../mapping/ubl/mapping.xml -schema ../../schema \
  -syntax <UBL-2.1.zip>/xsdrt -out ../../mapping/ubl
go run . -mapping ../../mapping/cii/mapping.xml -schema ../../schema \
  -syntax "<eInvoicing-EN16931>/cii/schema/D16B SCRDM (Subset)/uncoupled clm/CII/uncefact/data/standard" \
  -out ../../mapping/cii
```

`-syntax` is the directory against which the schema paths of the root
elements in the mapping are resolved. `-dump` prints the input of the
generator, the mapping with both catalogs, instead of generating.

For a mapping with `syntax="cii"` mapgen writes

| File | Content |
|---|---|
| `billing-to-cii.xsl` | BillingDocument to CII |
| `cii-to-billing.xsl` | CII to BillingDocument |
| `cii-checks.xsl` | Checks of a CII document before the mapping, as SVRL |
| `billing-to-cii-checks.xsl` | Checks of a BillingDocument before the mapping, as SVRL |

The generated stylesheets are plain XSLT 2.0. They include `handlers.xsl`
of the mapping directory if the mapping has handlers.

## How it works

mapgen compiles the BillingDocument schema and the schemas of the syntax
with the XSD API of go-xslt and builds a catalog of each: the child elements
of every type in schema order, with type and cardinality, and the attributes
of our types. The syntax catalog is keyed by type, because the same element
name may stand for different types, as `ram:ID` in CII. An XSLT 3.0
stylesheet (`mapgen.xsl`) gets the mapping and the catalogs and writes the
stylesheets. The order of every element follows the target schema; it is
fixed at generation time, so the generated stylesheets need no schema.

## The mapping table

```xml
<mapping xmlns="urn:riep-tech:syntax-mapping" syntax="cii" title="UN/CEFACT CII D16B CrossIndustryInvoice">
  <namespace prefix="ram" uri="..."/>
  <root name="rsm:CrossIndustryInvoice" prefix="rsm" uri="..." schema="CrossIndustryInvoice_100pD16B.xsd"/>
  <conversion name="date102" write="..." read="..."/>
  <document ours="en:BillingDocument">
    <term .../> <group ...>...</group>
  </document>
  <check id="CII-MAP-1" test="..."><message xml:lang="en">...</message></check>
  <export-check id="CII-EXP-1" test="..."><message xml:lang="en">...</message></export-check>
  <allow cii="..." attributes="..."/>
</mapping>
```

`syntax` names the syntax. The paths on its side are read from the
attribute of that name (`ubl`, `cii`), the generated files, the handler
templates and the rules of the checks carry it too.

### Header

| Element, attribute | Meaning |
|---|---|
| `mapping/@title` | Name of the syntax in comments and messages |
| `namespace` | A namespace of the syntax, declared once on the root of the output |
| `root/@name` | Root element as written, `Invoice` (default namespace) or `rsm:CrossIndustryInvoice` |
| `root/@prefix`, `root/@uri` | Prefix and namespace of the root |
| `root/@schema` | Schema of the root, relative to `-syntax` |
| `root/@when` | Condition on our side under which this root is written. Exactly one root has none |
| `root/@paths` | Suffix of the attributes with paths of their own for this root, for example `credit-note` for `ubl-credit-note` |
| `conversion` | A conversion of values: `@write` turns our value into theirs, `@read` back, with `.` as the value |

### Terms and groups

| Attribute | Meaning |
|---|---|
| `term/@id`, `group/@id` | Business term or group |
| `term/@ours` | Element on our side, relative to the context. It may select occurrences with a predicate, `en:Identifier[@schemeID]`, or name an attribute, `en:BilledObjectIdentifier/@schemeID`, that the syntax holds in an element of its own. Such an attribute is no longer copied with its element |
| `group/@ours` | Element of the group on our side, the context of its children. Without it the children belong to the enclosing context |
| `@ubl`, `@cii` | Path in the syntax, relative to the context, for reading. A step may fix a value with a predicate, `ram:X[ram:TypeCode = '50']`: the value is written in one direction and selects the element in the other |
| `@ubl-write`, `@cii-write` | Path for writing, if it differs. It names the same elements, only the predicates differ: a predicate `[path != 'v']` or `[normalize-space(path) = 'v']` only selects when reading, a predicate here is only written |
| `@ubl-credit-note` | Path in the root with `paths="credit-note"`, if it differs |
| `group/@empty="keep"` | Our element of the group is written to the syntax even if it is empty, so that the validation of a document read back reports it, as an empty BG-14 (BR-CO-19) |
| `group/@present` | On a group with `ours` but without a path of its own: condition on the syntax side, in the context of the enclosing group with `ours`, under which our element is created, instead of the existence of one of its values |
| `group/@always` | On a group without `ours`: its element is written even if it stays empty, because the syntax requires it |
| `term/@select` | Instead of `ours`: an expression on our side that is only written, never read |
| `term/@read-by` | On a term with `select`: what reads the value instead, a handler or a check. Its path then counts as read for the checks |
| `term/@write-in` | Roots in which the term is written, if not in all. `none` makes a term read only |
| `term/@read` | `first` reads only the first occurrence, also where the syntax allows more; `all` (also on a group) reads every occurrence, also where the schema of the syntax allows one, as for BG-3 in CII: the CII of CEN allows one ram:InvoiceReferencedDocument, ZUGFeRD and Factur-X more, and EN 16931 any number |
| `term/@convert` | Name of a conversion |
| `term/@currency` | Expression for the currencyID of an amount. Without it, an amount whose type requires a currencyID gets the document currency (BT-5) |
| `term/@rename` | Attributes that have another name in the syntax, `schemeID=listID` |
| `term/@default`, `term/@default-if` | Value written when ours is missing but `default-if`, a sibling of ours, exists |
| `@handler` | Name of hand-written templates `to-<syntax>-<name>` and `from-<syntax>-<name>` in `handlers.xsl`. On a group, its children then only document the paths |
| `@handler-context="parent"` | The handler is called once with the enclosing element as context |
| `@present` | With `handler-context="parent"`: condition on the syntax side under which the handler is called on the way back, if not its path |

Attributes that our schema declares for an element, for example `schemeID`,
are copied in both directions under the same name.

Where the syntax allows a value more than once, the way back takes every
occurrence, even if our schema allows only one: the validation of the result
reports it. Where it allows it only once, only the first is taken, unless
`read="all"`.

### Checks

`<syntax>-checks.xsl` reports as SVRL

- `<SYNTAX>-MAP-0` (fatal): every element or attribute of the document that
  the mapping does not read, unless the schema of the syntax requires it or
  an `allow` element lists it. It would be lost. Predicates count: an
  element is read only if a path of the mapping selects it with its
  predicates, so a document reference with a type code that no entry reads,
  or a tax scheme " VAT" instead of "VAT", is reported. Elements named in a
  predicate count as read where the step of the predicate is read.
- every `check` that fails, with the root of the document as context.

`billing-to-<syntax>-checks.xsl` reports as SVRL

- `<SYNTAX>-EXP-0` (fatal): every place where our format allows an element
  more than once, but the syntax can hold it only once. mapgen finds these
  places by comparing both catalogs along the mapped paths. The report is at
  the second occurrence.
- every `export-check` that fails, with `en:BillingDocument` as context, or
  with each element its `context` selects (a path from `en:BillingDocument`,
  for example `context="en:PaymentInstructions"`); then the report is at
  that element.

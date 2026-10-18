# Deviations and open points

Where invocheck follows the official validation artefacts (CEN, KoSIT, FeRD)
although we read EN 16931 otherwise, or where it waits for a decision of a
publisher. Every entry has a date to look at it again; check them all before
each release.

## BR-49 in CII: payment instructions without payment means

- Since: 18 October 2026
- Review: at the next release, at the latest April 2027
- Reported: [ConnectingEurope/eInvoicing-EN16931#539](https://github.com/ConnectingEurope/eInvoicing-EN16931/issues/539),
  text in [cen-issue-br49-cii.md](cen-issue-br49-cii.md)

**The point.** In EN 16931-1 the remittance information (BT-83), the mandate
reference (BT-89) and the creditor identifier (BT-90) are part of the payment
instructions (BG-16), and BR-49 requires a payment means code (BT-81) in every
BG-16. In the CII binding (EN 16931-3-3) BG-16 is
`ram:SpecifiedTradeSettlementPaymentMeans`, but BT-83 (`ram:PaymentReference`),
BT-89 (`ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID`) and BT-90
(`ram:CreditorReferenceID`) are bound outside of it. The CII Schematron of CEN
checks BR-49 only in `ram:SpecifiedTradeSettlementPaymentMeans`: a CII invoice
with BT-83 and no payment means passes at CEN, KoSIT and FeRD. Semantically it
has a BG-16 without BT-81. In UBL the gap does not exist, as BT-83 and BT-89
are inside `cac:PaymentMeans`.

**What invocheck does until CEN decides.** It follows CEN:

- `schema/en16931-billing-document.xsd`, `PaymentInstructionsType`: BT-81 is
  optional; the assertion BR-49 requires it unless BG-16 holds nothing but
  BT-83, BT-89 and BT-90. For CII this is exactly "the invoice gives
  `ram:SpecifiedTradeSettlementPaymentMeans`".
- `mapping/ubl/mapping.xml`, check `BR-49` (generated into `ubl-checks.xsl`):
  every `cac:PaymentMeans` needs `cbc:PaymentMeansCode`, as at CEN for UBL.
- `mapping/cii/handlers.xsl`, `to-cii-payment-means`: such a BG-16 is written
  to CII without `ram:SpecifiedTradeSettlementPaymentMeans`.
- `mapping/ubl/mapping.xml`, export check `UBL-EXP-2`: UBL cannot hold such a
  BG-16 with BT-83 or BT-89 (they live in `cac:PaymentMeans`, which needs a
  code). For it mapgen got export checks with a `context`.
- Cases: `tests/cases/BR-49/valid-remittance-only.xml`,
  `valid-mandate-only.xml` (valid, written to CII; `cannotHold` in
  `syntaxcases_test.go` and `exportExpected` in `tests/mapping_test.go` for
  UBL), and `TestBR49` (`br49_test.go`): UBL `cac:PaymentMeans` without code.

**At the review.**

1. Look at issue #539 and the release notes of eInvoicing-EN16931.
2. If CEN adds the rule (as BR-49 or a new rule, maybe a warning first): go
   back to BR-49 for every BG-16, or take over the new rule with its severity.
   Then remove the exemption from the assertion, the check `BR-49` and the
   export check `UBL-EXP-2` in the UBL mapping, the condition in
   `to-cii-payment-means`, turn the two `valid-*-only` cases into invalid
   ones (and out of `cannotHold` and `exportExpected`), and update `TestBR49`
   and this entry.
3. If CEN keeps the CII rule as it is: keep this, set the next review date.

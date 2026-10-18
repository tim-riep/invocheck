Title: CII: BT-83, BT-89 and BT-90 without ram:SpecifiedTradeSettlementPaymentMeans are not covered by BR-49

## Summary

In EN 16931-1, the Remittance information (BT-83) is part of PAYMENT INSTRUCTIONS (BG-16), as are the Mandate reference identifier (BT-89) and the Bank assigned creditor identifier (BT-90) in BG-19. BR-49 requires every BG-16 to have a Payment means type code (BT-81).

In the CII binding (EN 16931-3-3), BG-16 is bound to `ram:SpecifiedTradeSettlementPaymentMeans`, but these three terms are bound outside of it:

| Term | CII path |
|---|---|
| BG-16 | `/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans` |
| BT-81 | `.../ram:SpecifiedTradeSettlementPaymentMeans/ram:TypeCode` |
| BT-83 | `.../ram:ApplicableHeaderTradeSettlement/ram:PaymentReference` |
| BT-89 | `.../ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID` |
| BT-90 | `.../ram:ApplicableHeaderTradeSettlement/ram:CreditorReferenceID` |

The CII Schematron checks BR-49 in the context `ram:SpecifiedTradeSettlementPaymentMeans` only. A CII invoice that gives BT-83 (or BT-89, BT-90) but no `ram:SpecifiedTradeSettlementPaymentMeans` therefore passes, although semantically it has a BG-16 without BT-81.

In UBL the gap does not exist: BT-83 is `cac:PaymentMeans/cbc:PaymentID`, inside the element bound to BG-16, so `cbc:PaymentMeansCode` is required by the UBL schema and BR-49 applies. The same semantic invoice is invalid in UBL and valid in CII.

## Example

A valid EN 16931 CII invoice with only the following in `ram:ApplicableHeaderTradeSettlement`, and no `ram:SpecifiedTradeSettlementPaymentMeans`:

```xml
<ram:ApplicableHeaderTradeSettlement>
  <ram:PaymentReference>RE-2026-0001</ram:PaymentReference>
  <ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>
  ...
</ram:ApplicableHeaderTradeSettlement>
```

Current result of the CII Schematron (checked with the CEN rules as included in Factur-X 1.09.2): no BR-49, the invoice is valid.

Expected: BR-49, as the invoice contains payment instructions (BG-16, through BT-83) without a payment means type code (BT-81). The same holds for `ram:CreditorReferenceID` (BT-90) and `ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID` (BT-89) without a payment means.

## Proposal

Check BR-49 for CII also when one of the terms of BG-16 bound outside `ram:SpecifiedTradeSettlementPaymentMeans` is present, for example in the context of `ram:ApplicableHeaderTradeSettlement`:

```xml
<rule context="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement">
  <assert id="BR-49" flag="fatal"
          test="not(ram:PaymentReference or ram:CreditorReferenceID or ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID)
                or ram:SpecifiedTradeSettlementPaymentMeans/ram:TypeCode">[BR-49]-A Payment instruction (BG-16) shall specify the Payment means type code (BT-81).</assert>
</rule>
```

As this makes invoices invalid that pass today, it may be introduced as a warning first.

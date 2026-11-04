<?xml version="1.0" encoding="UTF-8"?>
<!--
  Hand-written templates for mapping entries that are not a plain path. The
  generated stylesheets include this file and call

    to-cii-NAME     with an element of the BillingDocument as context,
                    returns the CII element
    from-cii-NAME   with the CII element as context, returns the element of
                    the BillingDocument

  for every entry with handler="NAME" in mapping.xml. With
  handler-context="parent" the generator calls the template once, with the
  enclosing element as context.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet version="2.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe"
    xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe"
    xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
    xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"
    xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100"
    exclude-result-prefixes="en rsm ram udt">

  <!--
    BG-16 payment instructions, with BG-17 credit transfer, BG-18 payment
    card and BG-19 direct debit. Called once with BillingDocument as context.

    CII has one payee account per ram:SpecifiedTradeSettlementPaymentMeans.
    Every credit transfer therefore becomes a payment means of its own,
    which repeats the code (BT-81) and its text (BT-82), as CII-SR-467 and
    CII-SR-468 allow. The payment card and the debited account are written
    into the first one only, as CII-SR-495 and CII-SR-496 allow them only
    once.

    The remittance information (BT-83), the creditor identifier (BT-90) and
    the mandate reference (BT-89) are not written here: they lie outside the
    payment means, see mapping.xml.

    An account identifier (BT-84) that has the form of an IBAN is written as
    ram:IBANID, any other as ram:ProprietaryID.

    Payment instructions of nothing but BT-83, BT-89 and BT-90 get no
    payment means: they need no payment means code (BR-49 as CEN checks it
    for CII, see the schema and docs/deviations.md).
  -->
  <xsl:template name="to-cii-payment-means">
    <xsl:param name="root"/>
    <xsl:variable name="instructions" select="en:PaymentInstructions"/>
    <xsl:for-each select="$instructions[en:PaymentMeansCode or en:PaymentMeansText or en:CreditTransfer or en:PaymentCard
                          or en:DirectDebit/en:DebitedAccountIdentifier
                          or not(en:RemittanceInformation or en:DirectDebit/en:MandateReference or en:DirectDebit/en:CreditorIdentifier)]">
      <xsl:for-each select="if (en:CreditTransfer) then en:CreditTransfer else .">
        <xsl:variable name="first" select="position() = 1"/>
        <ram:SpecifiedTradeSettlementPaymentMeans>
          <ram:TypeCode><xsl:value-of select="$instructions/en:PaymentMeansCode"/></ram:TypeCode>
          <xsl:for-each select="$instructions/en:PaymentMeansText">
            <ram:Information><xsl:value-of select="."/></ram:Information>
          </xsl:for-each>
          <xsl:if test="$first">
            <xsl:for-each select="$instructions/en:PaymentCard">
              <ram:ApplicableTradeSettlementFinancialCard>
                <ram:ID><xsl:value-of select="en:PrimaryAccountNumber"/></ram:ID>
                <xsl:for-each select="en:HolderName">
                  <ram:CardholderName><xsl:value-of select="."/></ram:CardholderName>
                </xsl:for-each>
              </ram:ApplicableTradeSettlementFinancialCard>
            </xsl:for-each>
            <xsl:for-each select="$instructions/en:DirectDebit/en:DebitedAccountIdentifier">
              <ram:PayerPartyDebtorFinancialAccount>
                <ram:IBANID><xsl:value-of select="."/></ram:IBANID>
              </ram:PayerPartyDebtorFinancialAccount>
            </xsl:for-each>
          </xsl:if>
          <xsl:for-each select="self::en:CreditTransfer">
            <ram:PayeePartyCreditorFinancialAccount>
              <!-- The schema orders IBANID, AccountName, ProprietaryID. -->
              <xsl:variable name="iban" select="en:AccountIdentifier[matches(., '^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$')]"/>
              <xsl:for-each select="$iban">
                <ram:IBANID><xsl:value-of select="."/></ram:IBANID>
              </xsl:for-each>
              <xsl:for-each select="en:AccountName">
                <ram:AccountName><xsl:value-of select="."/></ram:AccountName>
              </xsl:for-each>
              <xsl:for-each select="en:AccountIdentifier except $iban">
                <ram:ProprietaryID><xsl:value-of select="."/></ram:ProprietaryID>
              </xsl:for-each>
            </ram:PayeePartyCreditorFinancialAccount>
            <xsl:for-each select="en:ServiceProviderIdentifier">
              <ram:PayeeSpecifiedCreditorFinancialInstitution>
                <ram:BICID><xsl:value-of select="."/></ram:BICID>
              </ram:PayeeSpecifiedCreditorFinancialInstitution>
            </xsl:for-each>
          </xsl:for-each>
        </ram:SpecifiedTradeSettlementPaymentMeans>
      </xsl:for-each>
    </xsl:for-each>
  </xsl:template>

  <!--
    Called once with rsm:CrossIndustryInvoice as context, if one of the
    parts of BG-16 is there. Values that every payment means repeats are
    taken once. Different values are all taken over, so that the validation
    of the result rejects a document that our format cannot hold, for
    example two payment means codes. Every payment means with a payee
    account or a payee institution becomes a credit transfer.
  -->
  <xsl:template name="from-cii-payment-means">
    <xsl:variable name="settlement" select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement"/>
    <xsl:variable name="means" select="$settlement/ram:SpecifiedTradeSettlementPaymentMeans"/>
    <xsl:variable name="mandate" select="$settlement/ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID"/>
    <xsl:variable name="debited" select="$means/ram:PayerPartyDebtorFinancialAccount/ram:IBANID"/>
    <PaymentInstructions>
      <xsl:for-each select="distinct-values($means/ram:TypeCode)">
        <PaymentMeansCode><xsl:value-of select="."/></PaymentMeansCode>
      </xsl:for-each>
      <xsl:for-each select="distinct-values($means/ram:Information)">
        <PaymentMeansText><xsl:value-of select="."/></PaymentMeansText>
      </xsl:for-each>
      <xsl:for-each select="$settlement/ram:PaymentReference">
        <RemittanceInformation><xsl:value-of select="."/></RemittanceInformation>
      </xsl:for-each>
      <xsl:for-each select="$means[ram:PayeePartyCreditorFinancialAccount or ram:PayeeSpecifiedCreditorFinancialInstitution]">
        <CreditTransfer>
          <xsl:for-each select="ram:PayeePartyCreditorFinancialAccount/(ram:IBANID | ram:ProprietaryID)">
            <AccountIdentifier><xsl:value-of select="."/></AccountIdentifier>
          </xsl:for-each>
          <xsl:for-each select="ram:PayeePartyCreditorFinancialAccount/ram:AccountName">
            <AccountName><xsl:value-of select="."/></AccountName>
          </xsl:for-each>
          <xsl:for-each select="ram:PayeeSpecifiedCreditorFinancialInstitution/ram:BICID">
            <ServiceProviderIdentifier><xsl:value-of select="."/></ServiceProviderIdentifier>
          </xsl:for-each>
        </CreditTransfer>
      </xsl:for-each>
      <xsl:for-each select="$means/ram:ApplicableTradeSettlementFinancialCard">
        <PaymentCard>
          <PrimaryAccountNumber><xsl:value-of select="ram:ID"/></PrimaryAccountNumber>
          <xsl:for-each select="ram:CardholderName">
            <HolderName><xsl:value-of select="."/></HolderName>
          </xsl:for-each>
        </PaymentCard>
      </xsl:for-each>
      <xsl:if test="$mandate or $settlement/ram:CreditorReferenceID or $debited">
        <DirectDebit>
          <xsl:for-each select="distinct-values($mandate)">
            <MandateReference><xsl:value-of select="."/></MandateReference>
          </xsl:for-each>
          <xsl:for-each select="$settlement/ram:CreditorReferenceID">
            <CreditorIdentifier><xsl:value-of select="."/></CreditorIdentifier>
          </xsl:for-each>
          <xsl:for-each select="distinct-values($debited)">
            <DebitedAccountIdentifier><xsl:value-of select="."/></DebitedAccountIdentifier>
          </xsl:for-each>
        </DirectDebit>
      </xsl:if>
    </PaymentInstructions>
  </xsl:template>

</xsl:stylesheet>

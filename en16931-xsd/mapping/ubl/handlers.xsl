<?xml version="1.0" encoding="UTF-8"?>
<!--
  Hand-written templates for mapping entries that are not a plain path. The
  generated stylesheets include this file and call

    to-ubl-NAME     with an element of the BillingDocument as context,
                    returns the UBL element
    from-ubl-NAME   with the UBL element as context, returns the element of
                    the BillingDocument

  for every entry with handler="NAME" in mapping.xml. The generator places
  the calls in schema order and iterates over the occurrences, so a template
  only converts one occurrence. With handler-context="parent" it calls the
  template once instead, with the enclosing element as context.

  The templates to UBL get the parameter root, Invoice or CreditNote.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet version="2.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe"
    xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe"
    xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
    xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
    exclude-result-prefixes="en cbc cac">

  <!--
    BG-1 document note. UBL has a single text per note. The subject code
    (BT-21) is written in front of the content (BT-22) between two #, for
    example #AAI#Delivery at the rear entrance. A note without that prefix
    has no subject code.
  -->
  <xsl:template name="to-ubl-note">
    <xsl:param name="root"/>
    <cbc:Note>
      <xsl:if test="en:SubjectCode">
        <xsl:value-of select="concat('#', en:SubjectCode, '#')"/>
      </xsl:if>
      <xsl:value-of select="en:Content"/>
    </cbc:Note>
  </xsl:template>

  <xsl:template name="from-ubl-note">
    <Note>
      <xsl:analyze-string select="string(.)" regex="^#([^#]+)#(.*)$" flags="s">
        <xsl:matching-substring>
          <SubjectCode><xsl:value-of select="regex-group(1)"/></SubjectCode>
          <Content><xsl:value-of select="regex-group(2)"/></Content>
        </xsl:matching-substring>
        <xsl:non-matching-substring>
          <Content><xsl:value-of select="."/></Content>
        </xsl:non-matching-substring>
      </xsl:analyze-string>
    </Note>
  </xsl:template>

  <!--
    BG-16 payment instructions, with BG-17 credit transfer, BG-18 payment
    card and BG-19 direct debit. Called once with BillingDocument as context.

    UBL has one payee account per cac:PaymentMeans. Every credit transfer
    therefore becomes a cac:PaymentMeans of its own, which repeats the code
    (BT-81) and the remittance information (BT-83). The text of the code
    (BT-82), the payment card and the mandate are written into the first one
    only, as the CEN rules allow them only once. In a
    CreditNote the first also carries the payment due date (BT-9), which a
    UBL CreditNote cannot hold anywhere else.

    The creditor identifier (BT-90) is not written here: it belongs to the
    payee or the seller party, see mapping.xml.

    UBL requires a card network (cbc:NetworkID), which the core invoice
    model does not know. It is written as NA and not read back.
  -->
  <xsl:template name="to-ubl-payment-means">
    <xsl:param name="root"/>
    <xsl:variable name="instructions" select="en:PaymentInstructions"/>
    <xsl:if test="$root = 'CreditNote' and en:PaymentDueDate and empty($instructions)">
      <xsl:message>BT-9: a UBL CreditNote holds the payment due date only in cac:PaymentMeans, which requires a payment means code (BT-81). The due date is not written.</xsl:message>
    </xsl:if>
    <xsl:for-each select="$instructions">
      <xsl:variable name="due" select="../en:PaymentDueDate"/>
      <xsl:for-each select="if (en:CreditTransfer) then en:CreditTransfer else .">
        <xsl:variable name="first" select="position() = 1"/>
        <cac:PaymentMeans>
          <cbc:PaymentMeansCode>
            <!-- The text only once in the document (UBL-SR-46 of the CEN rules). -->
            <xsl:if test="$first and $instructions/en:PaymentMeansText">
              <xsl:attribute name="name" select="$instructions/en:PaymentMeansText"/>
            </xsl:if>
            <xsl:value-of select="$instructions/en:PaymentMeansCode"/>
          </cbc:PaymentMeansCode>
          <xsl:if test="$first and $root = 'CreditNote'">
            <xsl:for-each select="$due">
              <cbc:PaymentDueDate><xsl:value-of select="."/></cbc:PaymentDueDate>
            </xsl:for-each>
          </xsl:if>
          <xsl:for-each select="$instructions/en:RemittanceInformation">
            <cbc:PaymentID><xsl:value-of select="."/></cbc:PaymentID>
          </xsl:for-each>
          <xsl:if test="$first">
            <xsl:for-each select="$instructions/en:PaymentCard">
              <cac:CardAccount>
                <cbc:PrimaryAccountNumberID><xsl:value-of select="en:PrimaryAccountNumber"/></cbc:PrimaryAccountNumberID>
                <cbc:NetworkID>NA</cbc:NetworkID>
                <xsl:for-each select="en:HolderName">
                  <cbc:HolderName><xsl:value-of select="."/></cbc:HolderName>
                </xsl:for-each>
              </cac:CardAccount>
            </xsl:for-each>
          </xsl:if>
          <xsl:for-each select="self::en:CreditTransfer">
            <cac:PayeeFinancialAccount>
              <cbc:ID><xsl:value-of select="en:AccountIdentifier"/></cbc:ID>
              <xsl:for-each select="en:AccountName">
                <cbc:Name><xsl:value-of select="."/></cbc:Name>
              </xsl:for-each>
              <xsl:for-each select="en:ServiceProviderIdentifier">
                <cac:FinancialInstitutionBranch>
                  <cbc:ID><xsl:value-of select="."/></cbc:ID>
                </cac:FinancialInstitutionBranch>
              </xsl:for-each>
            </cac:PayeeFinancialAccount>
          </xsl:for-each>
          <xsl:if test="$first">
            <xsl:for-each select="$instructions/en:DirectDebit[en:MandateReference or en:DebitedAccountIdentifier]">
              <cac:PaymentMandate>
                <xsl:for-each select="en:MandateReference">
                  <cbc:ID><xsl:value-of select="."/></cbc:ID>
                </xsl:for-each>
                <xsl:for-each select="en:DebitedAccountIdentifier">
                  <cac:PayerFinancialAccount>
                    <cbc:ID><xsl:value-of select="."/></cbc:ID>
                  </cac:PayerFinancialAccount>
                </xsl:for-each>
              </cac:PaymentMandate>
            </xsl:for-each>
          </xsl:if>
        </cac:PaymentMeans>
      </xsl:for-each>
    </xsl:for-each>
  </xsl:template>

  <!--
    Called once with the UBL root as context, if there is a cac:PaymentMeans.
    Values that every cac:PaymentMeans repeats are taken once. Different
    values are all taken over, so that the validation of the result rejects
    a document that our format cannot hold, for example two payment means
    codes.
  -->
  <xsl:template name="from-ubl-payment-means">
    <xsl:variable name="means" select="cac:PaymentMeans"/>
    <xsl:variable name="sepa" select="(cac:AccountingSupplierParty/cac:Party | cac:PayeeParty)/cac:PartyIdentification/cbc:ID[@schemeID = 'SEPA']"/>
    <PaymentInstructions>
      <xsl:for-each select="distinct-values($means/cbc:PaymentMeansCode)">
        <PaymentMeansCode><xsl:value-of select="."/></PaymentMeansCode>
      </xsl:for-each>
      <xsl:for-each select="distinct-values($means/cbc:PaymentMeansCode/@name)">
        <PaymentMeansText><xsl:value-of select="."/></PaymentMeansText>
      </xsl:for-each>
      <xsl:for-each select="distinct-values($means/cbc:PaymentID)">
        <RemittanceInformation><xsl:value-of select="."/></RemittanceInformation>
      </xsl:for-each>
      <xsl:for-each select="$means/cac:PayeeFinancialAccount">
        <CreditTransfer>
          <xsl:for-each select="cbc:ID">
            <AccountIdentifier><xsl:value-of select="."/></AccountIdentifier>
          </xsl:for-each>
          <xsl:for-each select="cbc:Name">
            <AccountName><xsl:value-of select="."/></AccountName>
          </xsl:for-each>
          <xsl:for-each select="cac:FinancialInstitutionBranch/cbc:ID">
            <ServiceProviderIdentifier><xsl:value-of select="."/></ServiceProviderIdentifier>
          </xsl:for-each>
        </CreditTransfer>
      </xsl:for-each>
      <xsl:for-each select="$means/cac:CardAccount">
        <PaymentCard>
          <PrimaryAccountNumber><xsl:value-of select="cbc:PrimaryAccountNumberID"/></PrimaryAccountNumber>
          <xsl:for-each select="cbc:HolderName">
            <HolderName><xsl:value-of select="."/></HolderName>
          </xsl:for-each>
        </PaymentCard>
      </xsl:for-each>
      <xsl:if test="$means/cac:PaymentMandate or $sepa">
        <DirectDebit>
          <xsl:for-each select="distinct-values($means/cac:PaymentMandate/cbc:ID)">
            <MandateReference><xsl:value-of select="."/></MandateReference>
          </xsl:for-each>
          <xsl:for-each select="$sepa">
            <CreditorIdentifier><xsl:value-of select="."/></CreditorIdentifier>
          </xsl:for-each>
          <xsl:for-each select="distinct-values($means/cac:PaymentMandate/cac:PayerFinancialAccount/cbc:ID)">
            <DebitedAccountIdentifier><xsl:value-of select="."/></DebitedAccountIdentifier>
          </xsl:for-each>
        </DirectDebit>
      </xsl:if>
    </PaymentInstructions>
  </xsl:template>

</xsl:stylesheet>

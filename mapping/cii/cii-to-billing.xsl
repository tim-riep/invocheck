<?xml version="1.0" encoding="UTF-8"?><!--
  Mapping from UN/CEFACT CII D16B CrossIndustryInvoice to BillingDocument.

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:qdt="urn:un:unece:uncefact:data:standard:QualifiedDataType:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100" xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100" xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="2.0" exclude-result-prefixes="en rsm qdt ram udt">
  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>
  <xsl:include href="handlers.xsl"/><!-- The position of every element among its siblings of the same name, computed once for the source paths. -->
  <xsl:variable name="src-positions">
    <xsl:for-each select="/descendant-or-self::*">
      <xsl:for-each-group select="*" group-by="node-name(.)">
        <xsl:for-each select="current-group()">
          <src-position>
            <xsl:attribute name="id" select="generate-id()"/>
            <xsl:attribute name="n" select="position()"/>
          </src-position>
        </xsl:for-each>
      </xsl:for-each-group>
    </xsl:for-each>
  </xsl:variable>
  <xsl:key name="src-position" match="en:src-position" use="@id"/>
  <xsl:template match="/rsm:CrossIndustryInvoice">
    <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
    <BillingDocument>
      <xsl:for-each select="(rsm:ExchangedDocument/ram:ID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentNumber>
          <xsl:value-of select="."/>
        </DocumentNumber>
      </xsl:for-each>
      <xsl:for-each select="(rsm:ExchangedDocument/ram:IssueDateTime/udt:DateTimeString[@format = '102'])[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <IssueDate>
          <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
        </IssueDate>
      </xsl:for-each>
      <xsl:for-each select="(rsm:ExchangedDocument/ram:TypeCode)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentTypeCode>
          <xsl:value-of select="."/>
        </DocumentTypeCode>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceCurrencyCode)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentCurrencyCode>
          <xsl:value-of select="."/>
        </DocumentCurrencyCode>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:TaxCurrencyCode)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TaxCurrencyCode>
          <xsl:value-of select="."/>
        </TaxCurrencyCode>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:TaxPointDate/udt:DateString[@format = '102'])[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TaxPointDate>
          <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
        </TaxPointDate>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:DueDateTypeCode)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TaxPointDateCode>
          <xsl:value-of select="if (. = '5') then '3' else if (. = '29') then '35' else if (. = '72') then '432' else string(.)"/>
        </TaxPointDateCode>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:DueDateDateTime/udt:DateTimeString[@format = '102']">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <PaymentDueDate>
          <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
        </PaymentDueDate>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerReference)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <BuyerReference>
          <xsl:value-of select="."/>
        </BuyerReference>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SpecifiedProcuringProject/ram:ID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <ProjectReference>
          <xsl:value-of select="."/>
        </ProjectReference>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:ContractReferencedDocument/ram:IssuerAssignedID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <ContractReference>
          <xsl:value-of select="."/>
        </ContractReference>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerOrderReferencedDocument/ram:IssuerAssignedID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <PurchaseOrderReference>
          <xsl:value-of select="."/>
        </PurchaseOrderReference>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerOrderReferencedDocument/ram:IssuerAssignedID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <SalesOrderReference>
          <xsl:value-of select="."/>
        </SalesOrderReference>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ReceivingAdviceReferencedDocument/ram:IssuerAssignedID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <ReceivingAdviceReference>
          <xsl:value-of select="."/>
        </ReceivingAdviceReference>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:DespatchAdviceReferencedDocument/ram:IssuerAssignedID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DespatchAdviceReference>
          <xsl:value-of select="."/>
        </DespatchAdviceReference>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '50']/ram:IssuerAssignedID">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TenderOrLotReference>
          <xsl:value-of select="."/>
        </TenderOrLotReference>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:IssuerAssignedID">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <BilledObjectIdentifier>
          <xsl:for-each select="../ram:ReferenceTypeCode">
            <xsl:attribute name="schemeID" select="."/>
          </xsl:for-each>
          <xsl:value-of select="."/>
        </BilledObjectIdentifier>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount/ram:ID">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <BuyerAccountingReference>
          <xsl:value-of select="."/>
        </BuyerAccountingReference>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:Description">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <PaymentTerms>
          <xsl:value-of select="."/>
        </PaymentTerms>
      </xsl:for-each>
      <xsl:for-each select="rsm:ExchangedDocument/ram:IncludedNote">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Note>
          <xsl:for-each select="(ram:SubjectCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <SubjectCode>
              <xsl:value-of select="."/>
            </SubjectCode>
          </xsl:for-each>
          <xsl:for-each select="ram:Content">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Content>
              <xsl:value-of select="."/>
            </Content>
          </xsl:for-each>
        </Note>
      </xsl:for-each>
      <xsl:if test="rsm:ExchangedDocumentContext/ram:BusinessProcessSpecifiedDocumentContextParameter/ram:ID or rsm:ExchangedDocumentContext/ram:GuidelineSpecifiedDocumentContextParameter/ram:ID">
        <ProcessControl>
          <xsl:for-each select="rsm:ExchangedDocumentContext/ram:BusinessProcessSpecifiedDocumentContextParameter/ram:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BusinessProcess>
              <xsl:value-of select="."/>
            </BusinessProcess>
          </xsl:for-each>
          <xsl:for-each select="rsm:ExchangedDocumentContext/ram:GuidelineSpecifiedDocumentContextParameter/ram:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <SpecificationIdentifier>
              <xsl:value-of select="."/>
            </SpecificationIdentifier>
          </xsl:for-each>
        </ProcessControl>
      </xsl:if>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <PrecedingDocument>
          <xsl:for-each select="(ram:IssuerAssignedID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Reference>
              <xsl:value-of select="."/>
            </Reference>
          </xsl:for-each>
          <xsl:for-each select="(ram:FormattedIssueDateTime/qdt:DateTimeString[@format = '102'])[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <IssueDate>
              <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
            </IssueDate>
          </xsl:for-each>
        </PrecedingDocument>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Seller>
          <xsl:for-each select="(ram:Name)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Name>
              <xsl:value-of select="."/>
            </Name>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLegalOrganization/ram:TradingBusinessName)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TradingName>
              <xsl:value-of select="."/>
            </TradingName>
          </xsl:for-each>
          <xsl:for-each select="ram:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="ram:GlobalID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLegalOrganization/ram:ID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LegalRegistrationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LegalRegistrationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedTaxRegistration/ram:ID[@schemeID = 'VA']">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATIdentifier>
              <xsl:value-of select="."/>
            </VATIdentifier>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedTaxRegistration/ram:ID[@schemeID = 'FC']">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TaxRegistrationIdentifier>
              <xsl:value-of select="."/>
            </TaxRegistrationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="ram:Description">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <AdditionalLegalInformation>
              <xsl:value-of select="."/>
            </AdditionalLegalInformation>
          </xsl:for-each>
          <xsl:for-each select="ram:URIUniversalCommunication/ram:URIID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ElectronicAddress>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </ElectronicAddress>
          </xsl:for-each>
          <xsl:for-each select="(ram:PostalTradeAddress)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PostalAddress>
              <xsl:for-each select="(ram:LineOne)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line1>
                  <xsl:value-of select="."/>
                </Line1>
              </xsl:for-each>
              <xsl:for-each select="(ram:LineTwo)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line2>
                  <xsl:value-of select="."/>
                </Line2>
              </xsl:for-each>
              <xsl:for-each select="(ram:LineThree)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line3>
                  <xsl:value-of select="."/>
                </Line3>
              </xsl:for-each>
              <xsl:for-each select="(ram:CityName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <City>
                  <xsl:value-of select="."/>
                </City>
              </xsl:for-each>
              <xsl:for-each select="(ram:PostcodeCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PostCode>
                  <xsl:value-of select="."/>
                </PostCode>
              </xsl:for-each>
              <xsl:for-each select="ram:CountrySubDivisionName">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Region>
                  <xsl:value-of select="."/>
                </Region>
              </xsl:for-each>
              <xsl:for-each select="(ram:CountryID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <CountryCode>
                  <xsl:value-of select="."/>
                </CountryCode>
              </xsl:for-each>
            </PostalAddress>
          </xsl:for-each>
          <xsl:for-each select="ram:DefinedTradeContact">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Contact>
              <xsl:for-each select="(ram:PersonName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ContactPoint>
                  <xsl:value-of select="."/>
                </ContactPoint>
              </xsl:for-each>
              <xsl:for-each select="(ram:DepartmentName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ContactPoint>
                  <xsl:value-of select="."/>
                </ContactPoint>
              </xsl:for-each>
              <xsl:for-each select="(ram:TelephoneUniversalCommunication/ram:CompleteNumber)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Telephone>
                  <xsl:value-of select="."/>
                </Telephone>
              </xsl:for-each>
              <xsl:for-each select="(ram:EmailURIUniversalCommunication/ram:URIID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Email>
                  <xsl:value-of select="."/>
                </Email>
              </xsl:for-each>
            </Contact>
          </xsl:for-each>
        </Seller>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Buyer>
          <xsl:for-each select="(ram:Name)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Name>
              <xsl:value-of select="."/>
            </Name>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLegalOrganization/ram:TradingBusinessName)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TradingName>
              <xsl:value-of select="."/>
            </TradingName>
          </xsl:for-each>
          <xsl:for-each select="ram:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="ram:GlobalID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLegalOrganization/ram:ID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LegalRegistrationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LegalRegistrationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedTaxRegistration/ram:ID[@schemeID = 'VA']">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATIdentifier>
              <xsl:value-of select="."/>
            </VATIdentifier>
          </xsl:for-each>
          <xsl:for-each select="ram:URIUniversalCommunication/ram:URIID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ElectronicAddress>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </ElectronicAddress>
          </xsl:for-each>
          <xsl:for-each select="(ram:PostalTradeAddress)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PostalAddress>
              <xsl:for-each select="(ram:LineOne)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line1>
                  <xsl:value-of select="."/>
                </Line1>
              </xsl:for-each>
              <xsl:for-each select="(ram:LineTwo)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line2>
                  <xsl:value-of select="."/>
                </Line2>
              </xsl:for-each>
              <xsl:for-each select="(ram:LineThree)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line3>
                  <xsl:value-of select="."/>
                </Line3>
              </xsl:for-each>
              <xsl:for-each select="(ram:CityName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <City>
                  <xsl:value-of select="."/>
                </City>
              </xsl:for-each>
              <xsl:for-each select="(ram:PostcodeCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PostCode>
                  <xsl:value-of select="."/>
                </PostCode>
              </xsl:for-each>
              <xsl:for-each select="ram:CountrySubDivisionName">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Region>
                  <xsl:value-of select="."/>
                </Region>
              </xsl:for-each>
              <xsl:for-each select="(ram:CountryID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <CountryCode>
                  <xsl:value-of select="."/>
                </CountryCode>
              </xsl:for-each>
            </PostalAddress>
          </xsl:for-each>
          <xsl:for-each select="ram:DefinedTradeContact">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Contact>
              <xsl:for-each select="(ram:PersonName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ContactPoint>
                  <xsl:value-of select="."/>
                </ContactPoint>
              </xsl:for-each>
              <xsl:for-each select="(ram:DepartmentName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ContactPoint>
                  <xsl:value-of select="."/>
                </ContactPoint>
              </xsl:for-each>
              <xsl:for-each select="(ram:TelephoneUniversalCommunication/ram:CompleteNumber)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Telephone>
                  <xsl:value-of select="."/>
                </Telephone>
              </xsl:for-each>
              <xsl:for-each select="(ram:EmailURIUniversalCommunication/ram:URIID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Email>
                  <xsl:value-of select="."/>
                </Email>
              </xsl:for-each>
            </Contact>
          </xsl:for-each>
        </Buyer>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Payee>
          <xsl:for-each select="(ram:Name)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Name>
              <xsl:value-of select="."/>
            </Name>
          </xsl:for-each>
          <xsl:for-each select="ram:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="ram:GlobalID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLegalOrganization/ram:ID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LegalRegistrationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LegalRegistrationIdentifier>
          </xsl:for-each>
        </Payee>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TaxRepresentative>
          <xsl:for-each select="(ram:Name)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Name>
              <xsl:value-of select="."/>
            </Name>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedTaxRegistration/ram:ID[@schemeID = 'VA']">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATIdentifier>
              <xsl:value-of select="."/>
            </VATIdentifier>
          </xsl:for-each>
          <xsl:for-each select="(ram:PostalTradeAddress)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PostalAddress>
              <xsl:for-each select="(ram:LineOne)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line1>
                  <xsl:value-of select="."/>
                </Line1>
              </xsl:for-each>
              <xsl:for-each select="(ram:LineTwo)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line2>
                  <xsl:value-of select="."/>
                </Line2>
              </xsl:for-each>
              <xsl:for-each select="(ram:LineThree)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line3>
                  <xsl:value-of select="."/>
                </Line3>
              </xsl:for-each>
              <xsl:for-each select="(ram:CityName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <City>
                  <xsl:value-of select="."/>
                </City>
              </xsl:for-each>
              <xsl:for-each select="(ram:PostcodeCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PostCode>
                  <xsl:value-of select="."/>
                </PostCode>
              </xsl:for-each>
              <xsl:for-each select="ram:CountrySubDivisionName">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Region>
                  <xsl:value-of select="."/>
                </Region>
              </xsl:for-each>
              <xsl:for-each select="(ram:CountryID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <CountryCode>
                  <xsl:value-of select="."/>
                </CountryCode>
              </xsl:for-each>
            </PostalAddress>
          </xsl:for-each>
        </TaxRepresentative>
      </xsl:for-each>
      <xsl:if test="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:ID or rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:GlobalID or rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:Name or rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress or rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ActualDeliverySupplyChainEvent/ram:OccurrenceDateTime/udt:DateTimeString[@format = '102'] or rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod">
        <Delivery>
          <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:Name)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <RecipientName>
              <xsl:value-of select="."/>
            </RecipientName>
          </xsl:for-each>
          <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LocationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LocationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:GlobalID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LocationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LocationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ActualDeliverySupplyChainEvent/ram:OccurrenceDateTime/udt:DateTimeString[@format = '102'])[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ActualDeliveryDate>
              <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
            </ActualDeliveryDate>
          </xsl:for-each>
          <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BillingPeriod>
              <xsl:for-each select="(ram:StartDateTime/udt:DateTimeString[@format = '102'])[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <StartDate>
                  <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
                </StartDate>
              </xsl:for-each>
              <xsl:for-each select="(ram:EndDateTime/udt:DateTimeString[@format = '102'])[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <EndDate>
                  <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
                </EndDate>
              </xsl:for-each>
            </BillingPeriod>
          </xsl:for-each>
          <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Address>
              <xsl:for-each select="(ram:LineOne)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line1>
                  <xsl:value-of select="."/>
                </Line1>
              </xsl:for-each>
              <xsl:for-each select="(ram:LineTwo)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line2>
                  <xsl:value-of select="."/>
                </Line2>
              </xsl:for-each>
              <xsl:for-each select="(ram:LineThree)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line3>
                  <xsl:value-of select="."/>
                </Line3>
              </xsl:for-each>
              <xsl:for-each select="(ram:CityName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <City>
                  <xsl:value-of select="."/>
                </City>
              </xsl:for-each>
              <xsl:for-each select="(ram:PostcodeCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PostCode>
                  <xsl:value-of select="."/>
                </PostCode>
              </xsl:for-each>
              <xsl:for-each select="ram:CountrySubDivisionName">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Region>
                  <xsl:value-of select="."/>
                </Region>
              </xsl:for-each>
              <xsl:for-each select="(ram:CountryID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <CountryCode>
                  <xsl:value-of select="."/>
                </CountryCode>
              </xsl:for-each>
            </Address>
          </xsl:for-each>
        </Delivery>
      </xsl:if>
      <xsl:if test="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/(ram:SpecifiedTradeSettlementPaymentMeans | ram:PaymentReference | ram:CreditorReferenceID | ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID)">
        <xsl:call-template name="from-cii-payment-means"/>
      </xsl:if>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentAllowance>
          <xsl:for-each select="ram:ActualAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Amount>
              <xsl:value-of select="."/>
            </Amount>
          </xsl:for-each>
          <xsl:for-each select="(ram:BasisAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BaseAmount>
              <xsl:value-of select="."/>
            </BaseAmount>
          </xsl:for-each>
          <xsl:for-each select="(ram:CalculationPercent)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Percentage>
              <xsl:value-of select="."/>
            </Percentage>
          </xsl:for-each>
          <xsl:for-each select="ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:CategoryCode">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATCategoryCode>
              <xsl:value-of select="."/>
            </VATCategoryCode>
          </xsl:for-each>
          <xsl:for-each select="ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:RateApplicablePercent">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATRate>
              <xsl:value-of select="."/>
            </VATRate>
          </xsl:for-each>
          <xsl:for-each select="(ram:Reason)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Reason>
              <xsl:value-of select="."/>
            </Reason>
          </xsl:for-each>
          <xsl:for-each select="(ram:ReasonCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ReasonCode>
              <xsl:value-of select="."/>
            </ReasonCode>
          </xsl:for-each>
        </DocumentAllowance>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentCharge>
          <xsl:for-each select="ram:ActualAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Amount>
              <xsl:value-of select="."/>
            </Amount>
          </xsl:for-each>
          <xsl:for-each select="(ram:BasisAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BaseAmount>
              <xsl:value-of select="."/>
            </BaseAmount>
          </xsl:for-each>
          <xsl:for-each select="(ram:CalculationPercent)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Percentage>
              <xsl:value-of select="."/>
            </Percentage>
          </xsl:for-each>
          <xsl:for-each select="ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:CategoryCode">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATCategoryCode>
              <xsl:value-of select="."/>
            </VATCategoryCode>
          </xsl:for-each>
          <xsl:for-each select="ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:RateApplicablePercent">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATRate>
              <xsl:value-of select="."/>
            </VATRate>
          </xsl:for-each>
          <xsl:for-each select="(ram:Reason)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Reason>
              <xsl:value-of select="."/>
            </Reason>
          </xsl:for-each>
          <xsl:for-each select="(ram:ReasonCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ReasonCode>
              <xsl:value-of select="."/>
            </ReasonCode>
          </xsl:for-each>
        </DocumentCharge>
      </xsl:for-each>
      <xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentTotals>
          <xsl:for-each select="ram:LineTotalAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LineNetTotal>
              <xsl:value-of select="."/>
            </LineNetTotal>
          </xsl:for-each>
          <xsl:for-each select="ram:AllowanceTotalAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <AllowanceTotal>
              <xsl:value-of select="."/>
            </AllowanceTotal>
          </xsl:for-each>
          <xsl:for-each select="ram:ChargeTotalAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ChargeTotal>
              <xsl:value-of select="."/>
            </ChargeTotal>
          </xsl:for-each>
          <xsl:for-each select="ram:TaxBasisTotalAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TotalWithoutVAT>
              <xsl:value-of select="."/>
            </TotalWithoutVAT>
          </xsl:for-each>
          <xsl:for-each select="ram:TaxTotalAmount[@currencyID = /*/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceCurrencyCode]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATTotal>
              <xsl:value-of select="."/>
            </VATTotal>
          </xsl:for-each>
          <xsl:for-each select="ram:TaxTotalAmount[@currencyID = /*/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:TaxCurrencyCode]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATTotalInAccountingCurrency>
              <xsl:value-of select="."/>
            </VATTotalInAccountingCurrency>
          </xsl:for-each>
          <xsl:for-each select="ram:GrandTotalAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TotalWithVAT>
              <xsl:value-of select="."/>
            </TotalWithVAT>
          </xsl:for-each>
          <xsl:for-each select="ram:TotalPrepaidAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PaidAmount>
              <xsl:value-of select="."/>
            </PaidAmount>
          </xsl:for-each>
          <xsl:for-each select="ram:RoundingAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <RoundingAmount>
              <xsl:value-of select="."/>
            </RoundingAmount>
          </xsl:for-each>
          <xsl:for-each select="ram:DuePayableAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <AmountDue>
              <xsl:value-of select="."/>
            </AmountDue>
          </xsl:for-each>
        </DocumentTotals>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <VATBreakdown>
          <xsl:for-each select="ram:BasisAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TaxableAmount>
              <xsl:value-of select="."/>
            </TaxableAmount>
          </xsl:for-each>
          <xsl:for-each select="ram:CalculatedAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATAmount>
              <xsl:value-of select="."/>
            </VATAmount>
          </xsl:for-each>
          <xsl:for-each select="(ram:CategoryCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATCategoryCode>
              <xsl:value-of select="."/>
            </VATCategoryCode>
          </xsl:for-each>
          <xsl:for-each select="(ram:RateApplicablePercent)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATRate>
              <xsl:value-of select="."/>
            </VATRate>
          </xsl:for-each>
          <xsl:for-each select="(ram:ExemptionReason)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ExemptionReason>
              <xsl:value-of select="."/>
            </ExemptionReason>
          </xsl:for-each>
          <xsl:for-each select="(ram:ExemptionReasonCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ExemptionReasonCode>
              <xsl:value-of select="."/>
            </ExemptionReasonCode>
          </xsl:for-each>
        </VATBreakdown>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '916']">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <SupportingDocument>
          <xsl:for-each select="(ram:IssuerAssignedID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Reference>
              <xsl:value-of select="."/>
            </Reference>
          </xsl:for-each>
          <xsl:for-each select="ram:Name">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Description>
              <xsl:value-of select="."/>
            </Description>
          </xsl:for-each>
          <xsl:for-each select="(ram:URIID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ExternalLocation>
              <xsl:value-of select="."/>
            </ExternalLocation>
          </xsl:for-each>
          <xsl:for-each select="ram:AttachmentBinaryObject">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Attachment>
              <xsl:copy-of select="@filename | @mimeCode"/>
              <xsl:value-of select="."/>
            </Attachment>
          </xsl:for-each>
        </SupportingDocument>
      </xsl:for-each>
      <xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Line>
          <xsl:for-each select="(ram:AssociatedDocumentLineDocument/ram:LineID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LineIdentifier>
              <xsl:value-of select="."/>
            </LineIdentifier>
          </xsl:for-each>
          <xsl:for-each select="ram:AssociatedDocumentLineDocument/ram:IncludedNote/ram:Content">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Note>
              <xsl:value-of select="."/>
            </Note>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedLineTradeSettlement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:IssuerAssignedID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ObjectIdentifier>
              <xsl:for-each select="../ram:ReferenceTypeCode">
                <xsl:attribute name="schemeID" select="."/>
              </xsl:for-each>
              <xsl:value-of select="."/>
            </ObjectIdentifier>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLineTradeDelivery/ram:BilledQuantity)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Quantity>
              <xsl:value-of select="."/>
            </Quantity>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLineTradeDelivery/ram:BilledQuantity/@unitCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <UnitCode>
              <xsl:value-of select="."/>
            </UnitCode>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeSettlementLineMonetarySummation/ram:LineTotalAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <NetAmount>
              <xsl:value-of select="."/>
            </NetAmount>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLineTradeAgreement/ram:BuyerOrderReferencedDocument/ram:LineID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PurchaseOrderLineReference>
              <xsl:value-of select="."/>
            </PurchaseOrderLineReference>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedLineTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount/ram:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BuyerAccountingReference>
              <xsl:value-of select="."/>
            </BuyerAccountingReference>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedLineTradeSettlement/ram:BillingSpecifiedPeriod)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BillingPeriod>
              <xsl:for-each select="(ram:StartDateTime/udt:DateTimeString[@format = '102'])[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <StartDate>
                  <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
                </StartDate>
              </xsl:for-each>
              <xsl:for-each select="(ram:EndDateTime/udt:DateTimeString[@format = '102'])[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <EndDate>
                  <xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
                </EndDate>
              </xsl:for-each>
            </BillingPeriod>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Allowance>
              <xsl:for-each select="ram:ActualAmount">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Amount>
                  <xsl:value-of select="."/>
                </Amount>
              </xsl:for-each>
              <xsl:for-each select="(ram:BasisAmount)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BaseAmount>
                  <xsl:value-of select="."/>
                </BaseAmount>
              </xsl:for-each>
              <xsl:for-each select="(ram:CalculationPercent)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Percentage>
                  <xsl:value-of select="."/>
                </Percentage>
              </xsl:for-each>
              <xsl:for-each select="(ram:Reason)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Reason>
                  <xsl:value-of select="."/>
                </Reason>
              </xsl:for-each>
              <xsl:for-each select="(ram:ReasonCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ReasonCode>
                  <xsl:value-of select="."/>
                </ReasonCode>
              </xsl:for-each>
            </Allowance>
          </xsl:for-each>
          <xsl:for-each select="ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Charge>
              <xsl:for-each select="ram:ActualAmount">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Amount>
                  <xsl:value-of select="."/>
                </Amount>
              </xsl:for-each>
              <xsl:for-each select="(ram:BasisAmount)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BaseAmount>
                  <xsl:value-of select="."/>
                </BaseAmount>
              </xsl:for-each>
              <xsl:for-each select="(ram:CalculationPercent)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Percentage>
                  <xsl:value-of select="."/>
                </Percentage>
              </xsl:for-each>
              <xsl:for-each select="(ram:Reason)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Reason>
                  <xsl:value-of select="."/>
                </Reason>
              </xsl:for-each>
              <xsl:for-each select="(ram:ReasonCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ReasonCode>
                  <xsl:value-of select="."/>
                </ReasonCode>
              </xsl:for-each>
            </Charge>
          </xsl:for-each>
          <xsl:if test="ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:ChargeAmount or ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ActualAmount or ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:ChargeAmount or ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:BasisQuantity or ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:BasisQuantity/@unitCode">
            <PriceDetails>
              <xsl:for-each select="ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:ChargeAmount">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <NetPrice>
                  <xsl:value-of select="."/>
                </NetPrice>
              </xsl:for-each>
              <xsl:for-each select="ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ActualAmount">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PriceDiscount>
                  <xsl:value-of select="."/>
                </PriceDiscount>
              </xsl:for-each>
              <xsl:for-each select="ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:ChargeAmount">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <GrossPrice>
                  <xsl:value-of select="."/>
                </GrossPrice>
              </xsl:for-each>
              <xsl:for-each select="(ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:BasisQuantity)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BaseQuantity>
                  <xsl:value-of select="."/>
                </BaseQuantity>
              </xsl:for-each>
              <xsl:for-each select="(ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:BasisQuantity/@unitCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BaseQuantityUnitCode>
                  <xsl:value-of select="."/>
                </BaseQuantityUnitCode>
              </xsl:for-each>
            </PriceDetails>
          </xsl:if>
          <xsl:for-each select="ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATInformation>
              <xsl:for-each select="(ram:CategoryCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <VATCategoryCode>
                  <xsl:value-of select="."/>
                </VATCategoryCode>
              </xsl:for-each>
              <xsl:for-each select="(ram:RateApplicablePercent)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <VATRate>
                  <xsl:value-of select="."/>
                </VATRate>
              </xsl:for-each>
            </VATInformation>
          </xsl:for-each>
          <xsl:for-each select="(ram:SpecifiedTradeProduct)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ItemInformation>
              <xsl:for-each select="ram:Name">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Name>
                  <xsl:value-of select="."/>
                </Name>
              </xsl:for-each>
              <xsl:for-each select="(ram:Description)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Description>
                  <xsl:value-of select="."/>
                </Description>
              </xsl:for-each>
              <xsl:for-each select="(ram:SellerAssignedID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <SellerIdentifier>
                  <xsl:value-of select="."/>
                </SellerIdentifier>
              </xsl:for-each>
              <xsl:for-each select="(ram:BuyerAssignedID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BuyerIdentifier>
                  <xsl:value-of select="."/>
                </BuyerIdentifier>
              </xsl:for-each>
              <xsl:for-each select="(ram:GlobalID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <StandardIdentifier>
                  <xsl:copy-of select="@schemeID"/>
                  <xsl:value-of select="."/>
                </StandardIdentifier>
              </xsl:for-each>
              <xsl:for-each select="ram:DesignatedProductClassification/ram:ClassCode">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ClassificationIdentifier>
                  <xsl:for-each select="@listID">
                    <xsl:attribute name="schemeID" select="."/>
                  </xsl:for-each>
                  <xsl:for-each select="@listVersionID">
                    <xsl:attribute name="schemeVersionID" select="."/>
                  </xsl:for-each>
                  <xsl:value-of select="."/>
                </ClassificationIdentifier>
              </xsl:for-each>
              <xsl:for-each select="(ram:OriginTradeCountry/ram:ID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <OriginCountryCode>
                  <xsl:value-of select="."/>
                </OriginCountryCode>
              </xsl:for-each>
              <xsl:for-each select="ram:ApplicableProductCharacteristic">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Attribute>
                  <xsl:for-each select="ram:Description">
                    <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                    <Name>
                      <xsl:value-of select="."/>
                    </Name>
                  </xsl:for-each>
                  <xsl:for-each select="ram:Value">
                    <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                    <Value>
                      <xsl:value-of select="."/>
                    </Value>
                  </xsl:for-each>
                </Attribute>
              </xsl:for-each>
            </ItemInformation>
          </xsl:for-each>
        </Line>
      </xsl:for-each>
    </BillingDocument>
  </xsl:template>
</xsl:stylesheet>
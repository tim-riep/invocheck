<?xml version="1.0" encoding="UTF-8"?><!--
  Mapping from UBL 2.1 Invoice and CreditNote to BillingDocument.

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2" xmlns:cn="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2" xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:inv="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="2.0" exclude-result-prefixes="en inv cn cac cbc">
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
  <xsl:template match="/inv:Invoice | /cn:CreditNote">
    <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
    <BillingDocument>
      <xsl:for-each select="(cbc:ID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentNumber>
          <xsl:value-of select="."/>
        </DocumentNumber>
      </xsl:for-each>
      <xsl:for-each select="(cbc:IssueDate)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <IssueDate>
          <xsl:value-of select="."/>
        </IssueDate>
      </xsl:for-each>
      <xsl:for-each select="((self::inv:Invoice/cbc:InvoiceTypeCode | self::cn:CreditNote/cbc:CreditNoteTypeCode))[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentTypeCode>
          <xsl:value-of select="."/>
        </DocumentTypeCode>
      </xsl:for-each>
      <xsl:for-each select="(cbc:DocumentCurrencyCode)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentCurrencyCode>
          <xsl:value-of select="."/>
        </DocumentCurrencyCode>
      </xsl:for-each>
      <xsl:for-each select="(cbc:TaxCurrencyCode)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TaxCurrencyCode>
          <xsl:value-of select="."/>
        </TaxCurrencyCode>
      </xsl:for-each>
      <xsl:for-each select="(cbc:TaxPointDate)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TaxPointDate>
          <xsl:value-of select="."/>
        </TaxPointDate>
      </xsl:for-each>
      <xsl:for-each select="cac:InvoicePeriod/cbc:DescriptionCode">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TaxPointDateCode>
          <xsl:value-of select="."/>
        </TaxPointDateCode>
      </xsl:for-each>
      <xsl:for-each select="(self::inv:Invoice/cbc:DueDate | self::cn:CreditNote/cac:PaymentMeans/cbc:PaymentDueDate)">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <PaymentDueDate>
          <xsl:value-of select="."/>
        </PaymentDueDate>
      </xsl:for-each>
      <xsl:for-each select="(cbc:BuyerReference)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <BuyerReference>
          <xsl:value-of select="."/>
        </BuyerReference>
      </xsl:for-each>
      <xsl:for-each select="(self::inv:Invoice/cac:ProjectReference/cbc:ID | self::cn:CreditNote/cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']/cbc:ID)">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <ProjectReference>
          <xsl:value-of select="."/>
        </ProjectReference>
      </xsl:for-each>
      <xsl:for-each select="cac:ContractDocumentReference/cbc:ID">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <ContractReference>
          <xsl:value-of select="."/>
        </ContractReference>
      </xsl:for-each>
      <xsl:for-each select="(cac:OrderReference/cbc:ID[normalize-space(.) != ''])[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <PurchaseOrderReference>
          <xsl:value-of select="."/>
        </PurchaseOrderReference>
      </xsl:for-each>
      <xsl:for-each select="(cac:OrderReference/cbc:SalesOrderID)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <SalesOrderReference>
          <xsl:value-of select="."/>
        </SalesOrderReference>
      </xsl:for-each>
      <xsl:for-each select="cac:ReceiptDocumentReference/cbc:ID">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <ReceivingAdviceReference>
          <xsl:value-of select="."/>
        </ReceivingAdviceReference>
      </xsl:for-each>
      <xsl:for-each select="cac:DespatchDocumentReference/cbc:ID">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DespatchAdviceReference>
          <xsl:value-of select="."/>
        </DespatchAdviceReference>
      </xsl:for-each>
      <xsl:for-each select="cac:OriginatorDocumentReference/cbc:ID">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TenderOrLotReference>
          <xsl:value-of select="."/>
        </TenderOrLotReference>
      </xsl:for-each>
      <xsl:for-each select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']/cbc:ID">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <BilledObjectIdentifier>
          <xsl:copy-of select="@schemeID"/>
          <xsl:value-of select="."/>
        </BilledObjectIdentifier>
      </xsl:for-each>
      <xsl:for-each select="(cbc:AccountingCost)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <BuyerAccountingReference>
          <xsl:value-of select="."/>
        </BuyerAccountingReference>
      </xsl:for-each>
      <xsl:for-each select="cac:PaymentTerms/cbc:Note">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <PaymentTerms>
          <xsl:value-of select="."/>
        </PaymentTerms>
      </xsl:for-each>
      <xsl:for-each select="cbc:Note">
        <xsl:call-template name="from-ubl-note"/>
      </xsl:for-each>
      <xsl:if test="cbc:ProfileID or cbc:CustomizationID">
        <ProcessControl>
          <xsl:for-each select="(cbc:ProfileID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BusinessProcess>
              <xsl:value-of select="."/>
            </BusinessProcess>
          </xsl:for-each>
          <xsl:for-each select="(cbc:CustomizationID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <SpecificationIdentifier>
              <xsl:value-of select="."/>
            </SpecificationIdentifier>
          </xsl:for-each>
        </ProcessControl>
      </xsl:if>
      <xsl:for-each select="cac:BillingReference/cac:InvoiceDocumentReference">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <PrecedingDocument>
          <xsl:for-each select="(cbc:ID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Reference>
              <xsl:value-of select="."/>
            </Reference>
          </xsl:for-each>
          <xsl:for-each select="(cbc:IssueDate)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <IssueDate>
              <xsl:value-of select="."/>
            </IssueDate>
          </xsl:for-each>
        </PrecedingDocument>
      </xsl:for-each>
      <xsl:for-each select="(cac:AccountingSupplierParty)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Seller>
          <xsl:for-each select="cac:Party/cac:PartyLegalEntity/cbc:RegistrationName">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Name>
              <xsl:value-of select="."/>
            </Name>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyName/cbc:Name">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TradingName>
              <xsl:value-of select="."/>
            </TradingName>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyIdentification/cbc:ID[not(@schemeID = 'SEPA')]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyLegalEntity/cbc:CompanyID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LegalRegistrationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LegalRegistrationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/cbc:CompanyID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATIdentifier>
              <xsl:value-of select="."/>
            </VATIdentifier>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cbc:CompanyID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TaxRegistrationIdentifier>
              <xsl:value-of select="."/>
            </TaxRegistrationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyLegalEntity/cbc:CompanyLegalForm">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <AdditionalLegalInformation>
              <xsl:value-of select="."/>
            </AdditionalLegalInformation>
          </xsl:for-each>
          <xsl:for-each select="(cac:Party/cbc:EndpointID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ElectronicAddress>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </ElectronicAddress>
          </xsl:for-each>
          <xsl:for-each select="(cac:Party/cac:PostalAddress)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PostalAddress>
              <xsl:for-each select="(cbc:StreetName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line1>
                  <xsl:value-of select="."/>
                </Line1>
              </xsl:for-each>
              <xsl:for-each select="(cbc:AdditionalStreetName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line2>
                  <xsl:value-of select="."/>
                </Line2>
              </xsl:for-each>
              <xsl:for-each select="cac:AddressLine/cbc:Line">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line3>
                  <xsl:value-of select="."/>
                </Line3>
              </xsl:for-each>
              <xsl:for-each select="(cbc:CityName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <City>
                  <xsl:value-of select="."/>
                </City>
              </xsl:for-each>
              <xsl:for-each select="(cbc:PostalZone)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PostCode>
                  <xsl:value-of select="."/>
                </PostCode>
              </xsl:for-each>
              <xsl:for-each select="(cbc:CountrySubentity)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Region>
                  <xsl:value-of select="."/>
                </Region>
              </xsl:for-each>
              <xsl:for-each select="(cac:Country/cbc:IdentificationCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <CountryCode>
                  <xsl:value-of select="."/>
                </CountryCode>
              </xsl:for-each>
            </PostalAddress>
          </xsl:for-each>
          <xsl:for-each select="(cac:Party/cac:Contact)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Contact>
              <xsl:for-each select="(cbc:Name)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ContactPoint>
                  <xsl:value-of select="."/>
                </ContactPoint>
              </xsl:for-each>
              <xsl:for-each select="(cbc:Telephone)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Telephone>
                  <xsl:value-of select="."/>
                </Telephone>
              </xsl:for-each>
              <xsl:for-each select="(cbc:ElectronicMail)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Email>
                  <xsl:value-of select="."/>
                </Email>
              </xsl:for-each>
            </Contact>
          </xsl:for-each>
        </Seller>
      </xsl:for-each>
      <xsl:for-each select="(cac:AccountingCustomerParty)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Buyer>
          <xsl:for-each select="cac:Party/cac:PartyLegalEntity/cbc:RegistrationName">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Name>
              <xsl:value-of select="."/>
            </Name>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyName/cbc:Name">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TradingName>
              <xsl:value-of select="."/>
            </TradingName>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyIdentification/cbc:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyLegalEntity/cbc:CompanyID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LegalRegistrationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LegalRegistrationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="cac:Party/cac:PartyTaxScheme/cbc:CompanyID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATIdentifier>
              <xsl:value-of select="."/>
            </VATIdentifier>
          </xsl:for-each>
          <xsl:for-each select="(cac:Party/cbc:EndpointID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ElectronicAddress>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </ElectronicAddress>
          </xsl:for-each>
          <xsl:for-each select="(cac:Party/cac:PostalAddress)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PostalAddress>
              <xsl:for-each select="(cbc:StreetName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line1>
                  <xsl:value-of select="."/>
                </Line1>
              </xsl:for-each>
              <xsl:for-each select="(cbc:AdditionalStreetName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line2>
                  <xsl:value-of select="."/>
                </Line2>
              </xsl:for-each>
              <xsl:for-each select="cac:AddressLine/cbc:Line">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line3>
                  <xsl:value-of select="."/>
                </Line3>
              </xsl:for-each>
              <xsl:for-each select="(cbc:CityName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <City>
                  <xsl:value-of select="."/>
                </City>
              </xsl:for-each>
              <xsl:for-each select="(cbc:PostalZone)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PostCode>
                  <xsl:value-of select="."/>
                </PostCode>
              </xsl:for-each>
              <xsl:for-each select="(cbc:CountrySubentity)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Region>
                  <xsl:value-of select="."/>
                </Region>
              </xsl:for-each>
              <xsl:for-each select="(cac:Country/cbc:IdentificationCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <CountryCode>
                  <xsl:value-of select="."/>
                </CountryCode>
              </xsl:for-each>
            </PostalAddress>
          </xsl:for-each>
          <xsl:for-each select="(cac:Party/cac:Contact)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Contact>
              <xsl:for-each select="(cbc:Name)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ContactPoint>
                  <xsl:value-of select="."/>
                </ContactPoint>
              </xsl:for-each>
              <xsl:for-each select="(cbc:Telephone)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Telephone>
                  <xsl:value-of select="."/>
                </Telephone>
              </xsl:for-each>
              <xsl:for-each select="(cbc:ElectronicMail)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Email>
                  <xsl:value-of select="."/>
                </Email>
              </xsl:for-each>
            </Contact>
          </xsl:for-each>
        </Buyer>
      </xsl:for-each>
      <xsl:for-each select="(cac:PayeeParty)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Payee>
          <xsl:for-each select="cac:PartyName/cbc:Name">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Name>
              <xsl:value-of select="."/>
            </Name>
          </xsl:for-each>
          <xsl:for-each select="cac:PartyIdentification/cbc:ID[not(@schemeID = 'SEPA')]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Identifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </Identifier>
          </xsl:for-each>
          <xsl:for-each select="cac:PartyLegalEntity/cbc:CompanyID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LegalRegistrationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LegalRegistrationIdentifier>
          </xsl:for-each>
        </Payee>
      </xsl:for-each>
      <xsl:for-each select="(cac:TaxRepresentativeParty)[1]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <TaxRepresentative>
          <xsl:for-each select="cac:PartyName/cbc:Name">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Name>
              <xsl:value-of select="."/>
            </Name>
          </xsl:for-each>
          <xsl:for-each select="cac:PartyTaxScheme/cbc:CompanyID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATIdentifier>
              <xsl:value-of select="."/>
            </VATIdentifier>
          </xsl:for-each>
          <xsl:for-each select="(cac:PostalAddress)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PostalAddress>
              <xsl:for-each select="(cbc:StreetName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line1>
                  <xsl:value-of select="."/>
                </Line1>
              </xsl:for-each>
              <xsl:for-each select="(cbc:AdditionalStreetName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line2>
                  <xsl:value-of select="."/>
                </Line2>
              </xsl:for-each>
              <xsl:for-each select="cac:AddressLine/cbc:Line">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line3>
                  <xsl:value-of select="."/>
                </Line3>
              </xsl:for-each>
              <xsl:for-each select="(cbc:CityName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <City>
                  <xsl:value-of select="."/>
                </City>
              </xsl:for-each>
              <xsl:for-each select="(cbc:PostalZone)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PostCode>
                  <xsl:value-of select="."/>
                </PostCode>
              </xsl:for-each>
              <xsl:for-each select="(cbc:CountrySubentity)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Region>
                  <xsl:value-of select="."/>
                </Region>
              </xsl:for-each>
              <xsl:for-each select="(cac:Country/cbc:IdentificationCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <CountryCode>
                  <xsl:value-of select="."/>
                </CountryCode>
              </xsl:for-each>
            </PostalAddress>
          </xsl:for-each>
        </TaxRepresentative>
      </xsl:for-each>
      <xsl:if test="cac:Delivery/cac:DeliveryParty/cac:PartyName/cbc:Name or cac:Delivery/cac:DeliveryLocation/cbc:ID or cac:Delivery/cbc:ActualDeliveryDate or cac:Delivery/cac:DeliveryLocation/cac:Address or cac:InvoicePeriod[cbc:StartDate or cbc:EndDate or not(cbc:DescriptionCode)] or cac:InvoicePeriod/cbc:StartDate or cac:InvoicePeriod/cbc:EndDate">
        <Delivery>
          <xsl:for-each select="cac:Delivery/cac:DeliveryParty/cac:PartyName/cbc:Name">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <RecipientName>
              <xsl:value-of select="."/>
            </RecipientName>
          </xsl:for-each>
          <xsl:for-each select="cac:Delivery/cac:DeliveryLocation/cbc:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LocationIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </LocationIdentifier>
          </xsl:for-each>
          <xsl:for-each select="cac:Delivery/cbc:ActualDeliveryDate">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ActualDeliveryDate>
              <xsl:value-of select="."/>
            </ActualDeliveryDate>
          </xsl:for-each>
          <xsl:if test="cac:InvoicePeriod[cbc:StartDate or cbc:EndDate or not(cbc:DescriptionCode)]">
            <xsl:for-each select="(cac:InvoicePeriod[cbc:StartDate or cbc:EndDate or not(cbc:DescriptionCode)])[1]">
              <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            </xsl:for-each>
            <BillingPeriod>
              <xsl:for-each select="cac:InvoicePeriod/cbc:StartDate">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <StartDate>
                  <xsl:value-of select="."/>
                </StartDate>
              </xsl:for-each>
              <xsl:for-each select="cac:InvoicePeriod/cbc:EndDate">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <EndDate>
                  <xsl:value-of select="."/>
                </EndDate>
              </xsl:for-each>
            </BillingPeriod>
          </xsl:if>
          <xsl:for-each select="cac:Delivery/cac:DeliveryLocation/cac:Address">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Address>
              <xsl:for-each select="(cbc:StreetName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line1>
                  <xsl:value-of select="."/>
                </Line1>
              </xsl:for-each>
              <xsl:for-each select="(cbc:AdditionalStreetName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line2>
                  <xsl:value-of select="."/>
                </Line2>
              </xsl:for-each>
              <xsl:for-each select="cac:AddressLine/cbc:Line">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Line3>
                  <xsl:value-of select="."/>
                </Line3>
              </xsl:for-each>
              <xsl:for-each select="(cbc:CityName)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <City>
                  <xsl:value-of select="."/>
                </City>
              </xsl:for-each>
              <xsl:for-each select="(cbc:PostalZone)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PostCode>
                  <xsl:value-of select="."/>
                </PostCode>
              </xsl:for-each>
              <xsl:for-each select="(cbc:CountrySubentity)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Region>
                  <xsl:value-of select="."/>
                </Region>
              </xsl:for-each>
              <xsl:for-each select="(cac:Country/cbc:IdentificationCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <CountryCode>
                  <xsl:value-of select="."/>
                </CountryCode>
              </xsl:for-each>
            </Address>
          </xsl:for-each>
        </Delivery>
      </xsl:if>
      <xsl:if test="cac:PaymentMeans">
        <xsl:call-template name="from-ubl-payment-means"/>
      </xsl:if>
      <xsl:for-each select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentAllowance>
          <xsl:for-each select="(cbc:Amount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Amount>
              <xsl:value-of select="."/>
            </Amount>
          </xsl:for-each>
          <xsl:for-each select="(cbc:BaseAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BaseAmount>
              <xsl:value-of select="."/>
            </BaseAmount>
          </xsl:for-each>
          <xsl:for-each select="(cbc:MultiplierFactorNumeric)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Percentage>
              <xsl:value-of select="."/>
            </Percentage>
          </xsl:for-each>
          <xsl:for-each select="cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATCategoryCode>
              <xsl:value-of select="."/>
            </VATCategoryCode>
          </xsl:for-each>
          <xsl:for-each select="cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:Percent">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATRate>
              <xsl:value-of select="."/>
            </VATRate>
          </xsl:for-each>
          <xsl:for-each select="cbc:AllowanceChargeReason">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Reason>
              <xsl:value-of select="."/>
            </Reason>
          </xsl:for-each>
          <xsl:for-each select="(cbc:AllowanceChargeReasonCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ReasonCode>
              <xsl:value-of select="."/>
            </ReasonCode>
          </xsl:for-each>
        </DocumentAllowance>
      </xsl:for-each>
      <xsl:for-each select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <DocumentCharge>
          <xsl:for-each select="(cbc:Amount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Amount>
              <xsl:value-of select="."/>
            </Amount>
          </xsl:for-each>
          <xsl:for-each select="(cbc:BaseAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BaseAmount>
              <xsl:value-of select="."/>
            </BaseAmount>
          </xsl:for-each>
          <xsl:for-each select="(cbc:MultiplierFactorNumeric)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Percentage>
              <xsl:value-of select="."/>
            </Percentage>
          </xsl:for-each>
          <xsl:for-each select="cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATCategoryCode>
              <xsl:value-of select="."/>
            </VATCategoryCode>
          </xsl:for-each>
          <xsl:for-each select="cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:Percent">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATRate>
              <xsl:value-of select="."/>
            </VATRate>
          </xsl:for-each>
          <xsl:for-each select="cbc:AllowanceChargeReason">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Reason>
              <xsl:value-of select="."/>
            </Reason>
          </xsl:for-each>
          <xsl:for-each select="(cbc:AllowanceChargeReasonCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ReasonCode>
              <xsl:value-of select="."/>
            </ReasonCode>
          </xsl:for-each>
        </DocumentCharge>
      </xsl:for-each>
      <xsl:if test="cac:LegalMonetaryTotal/cbc:LineExtensionAmount or cac:LegalMonetaryTotal/cbc:AllowanceTotalAmount or cac:LegalMonetaryTotal/cbc:ChargeTotalAmount or cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount or cac:LegalMonetaryTotal/cbc:TaxInclusiveAmount or cac:LegalMonetaryTotal/cbc:PrepaidAmount or cac:LegalMonetaryTotal/cbc:PayableRoundingAmount or cac:LegalMonetaryTotal/cbc:PayableAmount or cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cbc:TaxAmount or cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]/cbc:TaxAmount">
        <DocumentTotals>
          <xsl:for-each select="(cac:LegalMonetaryTotal/cbc:LineExtensionAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LineNetTotal>
              <xsl:value-of select="."/>
            </LineNetTotal>
          </xsl:for-each>
          <xsl:for-each select="(cac:LegalMonetaryTotal/cbc:AllowanceTotalAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <AllowanceTotal>
              <xsl:value-of select="."/>
            </AllowanceTotal>
          </xsl:for-each>
          <xsl:for-each select="(cac:LegalMonetaryTotal/cbc:ChargeTotalAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ChargeTotal>
              <xsl:value-of select="."/>
            </ChargeTotal>
          </xsl:for-each>
          <xsl:for-each select="(cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TotalWithoutVAT>
              <xsl:value-of select="."/>
            </TotalWithoutVAT>
          </xsl:for-each>
          <xsl:for-each select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cbc:TaxAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATTotal>
              <xsl:value-of select="."/>
            </VATTotal>
          </xsl:for-each>
          <xsl:for-each select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]/cbc:TaxAmount">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATTotalInAccountingCurrency>
              <xsl:value-of select="."/>
            </VATTotalInAccountingCurrency>
          </xsl:for-each>
          <xsl:for-each select="(cac:LegalMonetaryTotal/cbc:TaxInclusiveAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TotalWithVAT>
              <xsl:value-of select="."/>
            </TotalWithVAT>
          </xsl:for-each>
          <xsl:for-each select="(cac:LegalMonetaryTotal/cbc:PrepaidAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PaidAmount>
              <xsl:value-of select="."/>
            </PaidAmount>
          </xsl:for-each>
          <xsl:for-each select="(cac:LegalMonetaryTotal/cbc:PayableRoundingAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <RoundingAmount>
              <xsl:value-of select="."/>
            </RoundingAmount>
          </xsl:for-each>
          <xsl:for-each select="(cac:LegalMonetaryTotal/cbc:PayableAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <AmountDue>
              <xsl:value-of select="."/>
            </AmountDue>
          </xsl:for-each>
        </DocumentTotals>
      </xsl:if>
      <xsl:for-each select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <VATBreakdown>
          <xsl:for-each select="(cbc:TaxableAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <TaxableAmount>
              <xsl:value-of select="."/>
            </TaxableAmount>
          </xsl:for-each>
          <xsl:for-each select="(cbc:TaxAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATAmount>
              <xsl:value-of select="."/>
            </VATAmount>
          </xsl:for-each>
          <xsl:for-each select="(cac:TaxCategory/cbc:ID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATCategoryCode>
              <xsl:value-of select="."/>
            </VATCategoryCode>
          </xsl:for-each>
          <xsl:for-each select="(cac:TaxCategory/cbc:Percent)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATRate>
              <xsl:value-of select="."/>
            </VATRate>
          </xsl:for-each>
          <xsl:for-each select="cac:TaxCategory/cbc:TaxExemptionReason">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ExemptionReason>
              <xsl:value-of select="."/>
            </ExemptionReason>
          </xsl:for-each>
          <xsl:for-each select="(cac:TaxCategory/cbc:TaxExemptionReasonCode)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ExemptionReasonCode>
              <xsl:value-of select="."/>
            </ExemptionReasonCode>
          </xsl:for-each>
        </VATBreakdown>
      </xsl:for-each>
      <xsl:for-each select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <SupportingDocument>
          <xsl:for-each select="(cbc:ID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Reference>
              <xsl:value-of select="."/>
            </Reference>
          </xsl:for-each>
          <xsl:for-each select="cbc:DocumentDescription">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Description>
              <xsl:value-of select="."/>
            </Description>
          </xsl:for-each>
          <xsl:for-each select="(cac:Attachment/cac:ExternalReference/cbc:URI)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ExternalLocation>
              <xsl:value-of select="."/>
            </ExternalLocation>
          </xsl:for-each>
          <xsl:for-each select="(cac:Attachment/cbc:EmbeddedDocumentBinaryObject)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Attachment>
              <xsl:copy-of select="@filename | @mimeCode"/>
              <xsl:value-of select="."/>
            </Attachment>
          </xsl:for-each>
        </SupportingDocument>
      </xsl:for-each>
      <xsl:for-each select="(self::inv:Invoice/cac:InvoiceLine | self::cn:CreditNote/cac:CreditNoteLine)">
        <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
        <Line>
          <xsl:for-each select="(cbc:ID)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <LineIdentifier>
              <xsl:value-of select="."/>
            </LineIdentifier>
          </xsl:for-each>
          <xsl:for-each select="cbc:Note">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Note>
              <xsl:value-of select="."/>
            </Note>
          </xsl:for-each>
          <xsl:for-each select="cac:DocumentReference[cbc:DocumentTypeCode = '130']/cbc:ID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ObjectIdentifier>
              <xsl:copy-of select="@schemeID"/>
              <xsl:value-of select="."/>
            </ObjectIdentifier>
          </xsl:for-each>
          <xsl:for-each select="((cbc:InvoicedQuantity | cbc:CreditedQuantity))[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Quantity>
              <xsl:value-of select="."/>
            </Quantity>
          </xsl:for-each>
          <xsl:for-each select="((cbc:InvoicedQuantity/@unitCode | cbc:CreditedQuantity/@unitCode))[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <UnitCode>
              <xsl:value-of select="."/>
            </UnitCode>
          </xsl:for-each>
          <xsl:for-each select="(cbc:LineExtensionAmount)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <NetAmount>
              <xsl:value-of select="."/>
            </NetAmount>
          </xsl:for-each>
          <xsl:for-each select="cac:OrderLineReference/cbc:LineID">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PurchaseOrderLineReference>
              <xsl:value-of select="."/>
            </PurchaseOrderLineReference>
          </xsl:for-each>
          <xsl:for-each select="(cbc:AccountingCost)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BuyerAccountingReference>
              <xsl:value-of select="."/>
            </BuyerAccountingReference>
          </xsl:for-each>
          <xsl:for-each select="cac:InvoicePeriod">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <BillingPeriod>
              <xsl:for-each select="(cbc:StartDate)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <StartDate>
                  <xsl:value-of select="."/>
                </StartDate>
              </xsl:for-each>
              <xsl:for-each select="(cbc:EndDate)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <EndDate>
                  <xsl:value-of select="."/>
                </EndDate>
              </xsl:for-each>
            </BillingPeriod>
          </xsl:for-each>
          <xsl:for-each select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Allowance>
              <xsl:for-each select="(cbc:Amount)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Amount>
                  <xsl:value-of select="."/>
                </Amount>
              </xsl:for-each>
              <xsl:for-each select="(cbc:BaseAmount)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BaseAmount>
                  <xsl:value-of select="."/>
                </BaseAmount>
              </xsl:for-each>
              <xsl:for-each select="(cbc:MultiplierFactorNumeric)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Percentage>
                  <xsl:value-of select="."/>
                </Percentage>
              </xsl:for-each>
              <xsl:for-each select="cbc:AllowanceChargeReason">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Reason>
                  <xsl:value-of select="."/>
                </Reason>
              </xsl:for-each>
              <xsl:for-each select="(cbc:AllowanceChargeReasonCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ReasonCode>
                  <xsl:value-of select="."/>
                </ReasonCode>
              </xsl:for-each>
            </Allowance>
          </xsl:for-each>
          <xsl:for-each select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <Charge>
              <xsl:for-each select="(cbc:Amount)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Amount>
                  <xsl:value-of select="."/>
                </Amount>
              </xsl:for-each>
              <xsl:for-each select="(cbc:BaseAmount)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BaseAmount>
                  <xsl:value-of select="."/>
                </BaseAmount>
              </xsl:for-each>
              <xsl:for-each select="(cbc:MultiplierFactorNumeric)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Percentage>
                  <xsl:value-of select="."/>
                </Percentage>
              </xsl:for-each>
              <xsl:for-each select="cbc:AllowanceChargeReason">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Reason>
                  <xsl:value-of select="."/>
                </Reason>
              </xsl:for-each>
              <xsl:for-each select="(cbc:AllowanceChargeReasonCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <ReasonCode>
                  <xsl:value-of select="."/>
                </ReasonCode>
              </xsl:for-each>
            </Charge>
          </xsl:for-each>
          <xsl:for-each select="(cac:Price)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <PriceDetails>
              <xsl:for-each select="(cbc:PriceAmount)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <NetPrice>
                  <xsl:value-of select="."/>
                </NetPrice>
              </xsl:for-each>
              <xsl:for-each select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:Amount[number(.) != 0]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <PriceDiscount>
                  <xsl:value-of select="."/>
                </PriceDiscount>
              </xsl:for-each>
              <xsl:for-each select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:BaseAmount">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <GrossPrice>
                  <xsl:value-of select="."/>
                </GrossPrice>
              </xsl:for-each>
              <xsl:for-each select="(cbc:BaseQuantity)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BaseQuantity>
                  <xsl:value-of select="."/>
                </BaseQuantity>
              </xsl:for-each>
              <xsl:for-each select="(cbc:BaseQuantity/@unitCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BaseQuantityUnitCode>
                  <xsl:value-of select="."/>
                </BaseQuantityUnitCode>
              </xsl:for-each>
            </PriceDetails>
          </xsl:for-each>
          <xsl:for-each select="cac:Item/cac:ClassifiedTaxCategory">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <VATInformation>
              <xsl:for-each select="(cbc:ID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <VATCategoryCode>
                  <xsl:value-of select="."/>
                </VATCategoryCode>
              </xsl:for-each>
              <xsl:for-each select="(cbc:Percent)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <VATRate>
                  <xsl:value-of select="."/>
                </VATRate>
              </xsl:for-each>
            </VATInformation>
          </xsl:for-each>
          <xsl:for-each select="(cac:Item)[1]">
            <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
            <ItemInformation>
              <xsl:for-each select="(cbc:Name)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Name>
                  <xsl:value-of select="."/>
                </Name>
              </xsl:for-each>
              <xsl:for-each select="cbc:Description">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Description>
                  <xsl:value-of select="."/>
                </Description>
              </xsl:for-each>
              <xsl:for-each select="(cac:SellersItemIdentification/cbc:ID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <SellerIdentifier>
                  <xsl:value-of select="."/>
                </SellerIdentifier>
              </xsl:for-each>
              <xsl:for-each select="(cac:BuyersItemIdentification/cbc:ID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <BuyerIdentifier>
                  <xsl:value-of select="."/>
                </BuyerIdentifier>
              </xsl:for-each>
              <xsl:for-each select="(cac:StandardItemIdentification/cbc:ID)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <StandardIdentifier>
                  <xsl:copy-of select="@schemeID"/>
                  <xsl:value-of select="."/>
                </StandardIdentifier>
              </xsl:for-each>
              <xsl:for-each select="cac:CommodityClassification/cbc:ItemClassificationCode">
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
              <xsl:for-each select="(cac:OriginCountry/cbc:IdentificationCode)[1]">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <OriginCountryCode>
                  <xsl:value-of select="."/>
                </OriginCountryCode>
              </xsl:for-each>
              <xsl:for-each select="cac:AdditionalItemProperty">
                <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                <Attribute>
                  <xsl:for-each select="(cbc:Name)[1]">
                    <xsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
                    <Name>
                      <xsl:value-of select="."/>
                    </Name>
                  </xsl:for-each>
                  <xsl:for-each select="(cbc:Value)[1]">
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
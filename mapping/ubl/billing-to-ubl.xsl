<?xml version="1.0" encoding="UTF-8"?><!--
  Mapping from BillingDocument to UBL 2.1 Invoice and CreditNote.

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2" xmlns:cn="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2" xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:inv="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="2.0" exclude-result-prefixes="en inv cn">
  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>
  <xsl:include href="handlers.xsl"/>
  <xsl:template match="/en:BillingDocument">
    <xsl:choose>
      <xsl:when test="en:DocumentTypeCode = ('81', '83', '261', '262', '296', '308', '381', '396', '420', '458', '502', '503', '532')">
        <xsl:element name="CreditNote" namespace="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2">
          <xsl:namespace name="cac" select="'urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2'"/>
          <xsl:namespace name="cbc" select="'urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2'"/>
          <xsl:for-each select="en:ProcessControl/en:SpecificationIdentifier">
            <cbc:CustomizationID>
              <xsl:value-of select="."/>
            </cbc:CustomizationID>
          </xsl:for-each>
          <xsl:for-each select="en:ProcessControl/en:BusinessProcess">
            <cbc:ProfileID>
              <xsl:value-of select="."/>
            </cbc:ProfileID>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentNumber">
            <cbc:ID>
              <xsl:value-of select="."/>
            </cbc:ID>
          </xsl:for-each>
          <xsl:for-each select="en:IssueDate">
            <cbc:IssueDate>
              <xsl:value-of select="."/>
            </cbc:IssueDate>
          </xsl:for-each>
          <xsl:for-each select="en:TaxPointDate">
            <cbc:TaxPointDate>
              <xsl:value-of select="."/>
            </cbc:TaxPointDate>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentTypeCode">
            <cbc:CreditNoteTypeCode>
              <xsl:value-of select="."/>
            </cbc:CreditNoteTypeCode>
          </xsl:for-each>
          <xsl:for-each select="en:Note">
            <xsl:call-template name="to-ubl-note">
              <xsl:with-param name="root" select="'CreditNote'"/>
            </xsl:call-template>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentCurrencyCode">
            <cbc:DocumentCurrencyCode>
              <xsl:value-of select="."/>
            </cbc:DocumentCurrencyCode>
          </xsl:for-each>
          <xsl:for-each select="en:TaxCurrencyCode">
            <cbc:TaxCurrencyCode>
              <xsl:value-of select="."/>
            </cbc:TaxCurrencyCode>
          </xsl:for-each>
          <xsl:for-each select="en:BuyerAccountingReference">
            <cbc:AccountingCost>
              <xsl:value-of select="."/>
            </cbc:AccountingCost>
          </xsl:for-each>
          <xsl:for-each select="en:BuyerReference">
            <cbc:BuyerReference>
              <xsl:value-of select="."/>
            </cbc:BuyerReference>
          </xsl:for-each>
          <xsl:if test="en:TaxPointDateCode or en:Delivery/en:BillingPeriod or en:Delivery/en:BillingPeriod/en:StartDate or en:Delivery/en:BillingPeriod/en:EndDate">
            <cac:InvoicePeriod>
              <xsl:for-each select="en:Delivery/en:BillingPeriod/en:StartDate">
                <cbc:StartDate>
                  <xsl:value-of select="."/>
                </cbc:StartDate>
              </xsl:for-each>
              <xsl:for-each select="en:Delivery/en:BillingPeriod/en:EndDate">
                <cbc:EndDate>
                  <xsl:value-of select="."/>
                </cbc:EndDate>
              </xsl:for-each>
              <xsl:for-each select="en:TaxPointDateCode">
                <cbc:DescriptionCode>
                  <xsl:value-of select="."/>
                </cbc:DescriptionCode>
              </xsl:for-each>
            </cac:InvoicePeriod>
          </xsl:if>
          <xsl:if test="en:PurchaseOrderReference or en:SalesOrderReference">
            <cac:OrderReference>
              <xsl:for-each select="en:PurchaseOrderReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <xsl:if test="not(en:PurchaseOrderReference) and (en:SalesOrderReference)">
                <cbc:ID>
                  <xsl:value-of select="''"/>
                </cbc:ID>
              </xsl:if>
              <xsl:for-each select="en:SalesOrderReference">
                <cbc:SalesOrderID>
                  <xsl:value-of select="."/>
                </cbc:SalesOrderID>
              </xsl:for-each>
            </cac:OrderReference>
          </xsl:if>
          <xsl:for-each select="en:PrecedingDocument">
            <cac:BillingReference>
              <cac:InvoiceDocumentReference>
                <xsl:for-each select="en:Reference">
                  <cbc:ID>
                    <xsl:value-of select="."/>
                  </cbc:ID>
                </xsl:for-each>
                <xsl:for-each select="en:IssueDate">
                  <cbc:IssueDate>
                    <xsl:value-of select="."/>
                  </cbc:IssueDate>
                </xsl:for-each>
              </cac:InvoiceDocumentReference>
            </cac:BillingReference>
          </xsl:for-each>
          <xsl:if test="en:DespatchAdviceReference">
            <cac:DespatchDocumentReference>
              <xsl:for-each select="en:DespatchAdviceReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:DespatchDocumentReference>
          </xsl:if>
          <xsl:if test="en:ReceivingAdviceReference">
            <cac:ReceiptDocumentReference>
              <xsl:for-each select="en:ReceivingAdviceReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:ReceiptDocumentReference>
          </xsl:if>
          <xsl:if test="en:ContractReference">
            <cac:ContractDocumentReference>
              <xsl:for-each select="en:ContractReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:ContractDocumentReference>
          </xsl:if>
          <xsl:if test="en:ProjectReference">
            <cac:AdditionalDocumentReference>
              <xsl:for-each select="en:ProjectReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <cbc:DocumentTypeCode>50</cbc:DocumentTypeCode>
            </cac:AdditionalDocumentReference>
          </xsl:if>
          <xsl:if test="en:BilledObjectIdentifier">
            <cac:AdditionalDocumentReference>
              <xsl:for-each select="en:BilledObjectIdentifier">
                <cbc:ID>
                  <xsl:copy-of select="@schemeID"/>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <cbc:DocumentTypeCode>130</cbc:DocumentTypeCode>
            </cac:AdditionalDocumentReference>
          </xsl:if>
          <xsl:for-each select="en:SupportingDocument">
            <cac:AdditionalDocumentReference>
              <xsl:for-each select="en:Reference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <xsl:for-each select="en:Description">
                <cbc:DocumentDescription>
                  <xsl:value-of select="."/>
                </cbc:DocumentDescription>
              </xsl:for-each>
              <xsl:if test="en:ExternalLocation or en:Attachment">
                <cac:Attachment>
                  <xsl:for-each select="en:Attachment">
                    <cbc:EmbeddedDocumentBinaryObject>
                      <xsl:copy-of select="@filename | @mimeCode"/>
                      <xsl:value-of select="."/>
                    </cbc:EmbeddedDocumentBinaryObject>
                  </xsl:for-each>
                  <xsl:if test="en:ExternalLocation">
                    <cac:ExternalReference>
                      <xsl:for-each select="en:ExternalLocation">
                        <cbc:URI>
                          <xsl:value-of select="."/>
                        </cbc:URI>
                      </xsl:for-each>
                    </cac:ExternalReference>
                  </xsl:if>
                </cac:Attachment>
              </xsl:if>
            </cac:AdditionalDocumentReference>
          </xsl:for-each>
          <xsl:if test="en:TenderOrLotReference">
            <cac:OriginatorDocumentReference>
              <xsl:for-each select="en:TenderOrLotReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:OriginatorDocumentReference>
          </xsl:if>
          <xsl:if test="en:Seller/en:Name or en:Seller/en:TradingName or en:Seller/en:Identifier or en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:VATIdentifier or en:Seller/en:TaxRegistrationIdentifier or en:Seller/en:AdditionalLegalInformation or en:Seller/en:ElectronicAddress or en:Seller/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier[not(../../../en:Payee)] or en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Region or en:Seller/en:PostalAddress/en:CountryCode or en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email">
            <cac:AccountingSupplierParty>
              <xsl:if test="en:Seller/en:Name or en:Seller/en:TradingName or en:Seller/en:Identifier or en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:VATIdentifier or en:Seller/en:TaxRegistrationIdentifier or en:Seller/en:AdditionalLegalInformation or en:Seller/en:ElectronicAddress or en:Seller/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier[not(../../../en:Payee)] or en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Region or en:Seller/en:PostalAddress/en:CountryCode or en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email">
                <cac:Party>
                  <xsl:for-each select="en:Seller/en:ElectronicAddress">
                    <cbc:EndpointID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:EndpointID>
                  </xsl:for-each>
                  <xsl:for-each select="en:Seller/en:Identifier">
                    <cac:PartyIdentification>
                      <xsl:for-each select=".">
                        <cbc:ID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:PartyIdentification>
                  </xsl:for-each>
                  <xsl:if test="en:Seller/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier[not(../../../en:Payee)]">
                    <cac:PartyIdentification>
                      <xsl:for-each select="en:Seller/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier[not(../../../en:Payee)]">
                        <cbc:ID>
                          <xsl:attribute name="schemeID" select="'SEPA'"/>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:PartyIdentification>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:TradingName">
                    <cac:PartyName>
                      <xsl:for-each select="en:Seller/en:TradingName">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                    </cac:PartyName>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Region or en:Seller/en:PostalAddress/en:CountryCode">
                    <cac:PostalAddress>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:Line1">
                        <cbc:StreetName>
                          <xsl:value-of select="."/>
                        </cbc:StreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:Line2">
                        <cbc:AdditionalStreetName>
                          <xsl:value-of select="."/>
                        </cbc:AdditionalStreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:City">
                        <cbc:CityName>
                          <xsl:value-of select="."/>
                        </cbc:CityName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:PostCode">
                        <cbc:PostalZone>
                          <xsl:value-of select="."/>
                        </cbc:PostalZone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:Region">
                        <cbc:CountrySubentity>
                          <xsl:value-of select="."/>
                        </cbc:CountrySubentity>
                      </xsl:for-each>
                      <xsl:if test="en:Seller/en:PostalAddress/en:Line3">
                        <cac:AddressLine>
                          <xsl:for-each select="en:Seller/en:PostalAddress/en:Line3">
                            <cbc:Line>
                              <xsl:value-of select="."/>
                            </cbc:Line>
                          </xsl:for-each>
                        </cac:AddressLine>
                      </xsl:if>
                      <xsl:if test="en:Seller/en:PostalAddress/en:CountryCode">
                        <cac:Country>
                          <xsl:for-each select="en:Seller/en:PostalAddress/en:CountryCode">
                            <cbc:IdentificationCode>
                              <xsl:value-of select="."/>
                            </cbc:IdentificationCode>
                          </xsl:for-each>
                        </cac:Country>
                      </xsl:if>
                    </cac:PostalAddress>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:VATIdentifier">
                    <cac:PartyTaxScheme>
                      <xsl:for-each select="en:Seller/en:VATIdentifier">
                        <cbc:CompanyID>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>VAT</cbc:ID>
                      </cac:TaxScheme>
                    </cac:PartyTaxScheme>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:TaxRegistrationIdentifier">
                    <cac:PartyTaxScheme>
                      <xsl:for-each select="en:Seller/en:TaxRegistrationIdentifier">
                        <cbc:CompanyID>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>TAX</cbc:ID>
                      </cac:TaxScheme>
                    </cac:PartyTaxScheme>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:Name or en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:AdditionalLegalInformation">
                    <cac:PartyLegalEntity>
                      <xsl:for-each select="en:Seller/en:Name">
                        <cbc:RegistrationName>
                          <xsl:value-of select="."/>
                        </cbc:RegistrationName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:LegalRegistrationIdentifier">
                        <cbc:CompanyID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:AdditionalLegalInformation">
                        <cbc:CompanyLegalForm>
                          <xsl:value-of select="."/>
                        </cbc:CompanyLegalForm>
                      </xsl:for-each>
                    </cac:PartyLegalEntity>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email">
                    <cac:Contact>
                      <xsl:for-each select="en:Seller/en:Contact/en:ContactPoint">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:Contact/en:Telephone">
                        <cbc:Telephone>
                          <xsl:value-of select="."/>
                        </cbc:Telephone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:Contact/en:Email">
                        <cbc:ElectronicMail>
                          <xsl:value-of select="."/>
                        </cbc:ElectronicMail>
                      </xsl:for-each>
                    </cac:Contact>
                  </xsl:if>
                </cac:Party>
              </xsl:if>
            </cac:AccountingSupplierParty>
          </xsl:if>
          <xsl:if test="en:Buyer/en:Name or en:Buyer/en:TradingName or en:Buyer/en:Identifier or en:Buyer/en:LegalRegistrationIdentifier or en:Buyer/en:VATIdentifier or en:Buyer/en:ElectronicAddress or en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Region or en:Buyer/en:PostalAddress/en:CountryCode or en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email">
            <cac:AccountingCustomerParty>
              <xsl:if test="en:Buyer/en:Name or en:Buyer/en:TradingName or en:Buyer/en:Identifier or en:Buyer/en:LegalRegistrationIdentifier or en:Buyer/en:VATIdentifier or en:Buyer/en:ElectronicAddress or en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Region or en:Buyer/en:PostalAddress/en:CountryCode or en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email">
                <cac:Party>
                  <xsl:for-each select="en:Buyer/en:ElectronicAddress">
                    <cbc:EndpointID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:EndpointID>
                  </xsl:for-each>
                  <xsl:if test="en:Buyer/en:Identifier">
                    <cac:PartyIdentification>
                      <xsl:for-each select="en:Buyer/en:Identifier">
                        <cbc:ID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:PartyIdentification>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:TradingName">
                    <cac:PartyName>
                      <xsl:for-each select="en:Buyer/en:TradingName">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                    </cac:PartyName>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Region or en:Buyer/en:PostalAddress/en:CountryCode">
                    <cac:PostalAddress>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line1">
                        <cbc:StreetName>
                          <xsl:value-of select="."/>
                        </cbc:StreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line2">
                        <cbc:AdditionalStreetName>
                          <xsl:value-of select="."/>
                        </cbc:AdditionalStreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:City">
                        <cbc:CityName>
                          <xsl:value-of select="."/>
                        </cbc:CityName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:PostCode">
                        <cbc:PostalZone>
                          <xsl:value-of select="."/>
                        </cbc:PostalZone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:Region">
                        <cbc:CountrySubentity>
                          <xsl:value-of select="."/>
                        </cbc:CountrySubentity>
                      </xsl:for-each>
                      <xsl:if test="en:Buyer/en:PostalAddress/en:Line3">
                        <cac:AddressLine>
                          <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line3">
                            <cbc:Line>
                              <xsl:value-of select="."/>
                            </cbc:Line>
                          </xsl:for-each>
                        </cac:AddressLine>
                      </xsl:if>
                      <xsl:if test="en:Buyer/en:PostalAddress/en:CountryCode">
                        <cac:Country>
                          <xsl:for-each select="en:Buyer/en:PostalAddress/en:CountryCode">
                            <cbc:IdentificationCode>
                              <xsl:value-of select="."/>
                            </cbc:IdentificationCode>
                          </xsl:for-each>
                        </cac:Country>
                      </xsl:if>
                    </cac:PostalAddress>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:VATIdentifier">
                    <cac:PartyTaxScheme>
                      <xsl:for-each select="en:Buyer/en:VATIdentifier">
                        <cbc:CompanyID>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>VAT</cbc:ID>
                      </cac:TaxScheme>
                    </cac:PartyTaxScheme>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:Name or en:Buyer/en:LegalRegistrationIdentifier">
                    <cac:PartyLegalEntity>
                      <xsl:for-each select="en:Buyer/en:Name">
                        <cbc:RegistrationName>
                          <xsl:value-of select="."/>
                        </cbc:RegistrationName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:LegalRegistrationIdentifier">
                        <cbc:CompanyID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                    </cac:PartyLegalEntity>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email">
                    <cac:Contact>
                      <xsl:for-each select="en:Buyer/en:Contact/en:ContactPoint">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:Contact/en:Telephone">
                        <cbc:Telephone>
                          <xsl:value-of select="."/>
                        </cbc:Telephone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:Contact/en:Email">
                        <cbc:ElectronicMail>
                          <xsl:value-of select="."/>
                        </cbc:ElectronicMail>
                      </xsl:for-each>
                    </cac:Contact>
                  </xsl:if>
                </cac:Party>
              </xsl:if>
            </cac:AccountingCustomerParty>
          </xsl:if>
          <xsl:if test="en:Payee/en:Name or en:Payee/en:Identifier or en:Payee/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier or en:Payee/en:LegalRegistrationIdentifier">
            <cac:PayeeParty>
              <xsl:if test="en:Payee/en:Identifier">
                <cac:PartyIdentification>
                  <xsl:for-each select="en:Payee/en:Identifier">
                    <cbc:ID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                </cac:PartyIdentification>
              </xsl:if>
              <xsl:if test="en:Payee/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier">
                <cac:PartyIdentification>
                  <xsl:for-each select="en:Payee/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier">
                    <cbc:ID>
                      <xsl:attribute name="schemeID" select="'SEPA'"/>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                </cac:PartyIdentification>
              </xsl:if>
              <xsl:if test="en:Payee/en:Name">
                <cac:PartyName>
                  <xsl:for-each select="en:Payee/en:Name">
                    <cbc:Name>
                      <xsl:value-of select="."/>
                    </cbc:Name>
                  </xsl:for-each>
                </cac:PartyName>
              </xsl:if>
              <xsl:if test="en:Payee/en:LegalRegistrationIdentifier">
                <cac:PartyLegalEntity>
                  <xsl:for-each select="en:Payee/en:LegalRegistrationIdentifier">
                    <cbc:CompanyID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:CompanyID>
                  </xsl:for-each>
                </cac:PartyLegalEntity>
              </xsl:if>
            </cac:PayeeParty>
          </xsl:if>
          <xsl:if test="en:TaxRepresentative/en:Name or en:TaxRepresentative/en:VATIdentifier or en:TaxRepresentative/en:PostalAddress/en:Line1 or en:TaxRepresentative/en:PostalAddress/en:Line2 or en:TaxRepresentative/en:PostalAddress/en:Line3 or en:TaxRepresentative/en:PostalAddress/en:City or en:TaxRepresentative/en:PostalAddress/en:PostCode or en:TaxRepresentative/en:PostalAddress/en:Region or en:TaxRepresentative/en:PostalAddress/en:CountryCode">
            <cac:TaxRepresentativeParty>
              <xsl:if test="en:TaxRepresentative/en:Name">
                <cac:PartyName>
                  <xsl:for-each select="en:TaxRepresentative/en:Name">
                    <cbc:Name>
                      <xsl:value-of select="."/>
                    </cbc:Name>
                  </xsl:for-each>
                </cac:PartyName>
              </xsl:if>
              <xsl:if test="en:TaxRepresentative/en:PostalAddress/en:Line1 or en:TaxRepresentative/en:PostalAddress/en:Line2 or en:TaxRepresentative/en:PostalAddress/en:Line3 or en:TaxRepresentative/en:PostalAddress/en:City or en:TaxRepresentative/en:PostalAddress/en:PostCode or en:TaxRepresentative/en:PostalAddress/en:Region or en:TaxRepresentative/en:PostalAddress/en:CountryCode">
                <cac:PostalAddress>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line1">
                    <cbc:StreetName>
                      <xsl:value-of select="."/>
                    </cbc:StreetName>
                  </xsl:for-each>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line2">
                    <cbc:AdditionalStreetName>
                      <xsl:value-of select="."/>
                    </cbc:AdditionalStreetName>
                  </xsl:for-each>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:City">
                    <cbc:CityName>
                      <xsl:value-of select="."/>
                    </cbc:CityName>
                  </xsl:for-each>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:PostCode">
                    <cbc:PostalZone>
                      <xsl:value-of select="."/>
                    </cbc:PostalZone>
                  </xsl:for-each>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Region">
                    <cbc:CountrySubentity>
                      <xsl:value-of select="."/>
                    </cbc:CountrySubentity>
                  </xsl:for-each>
                  <xsl:if test="en:TaxRepresentative/en:PostalAddress/en:Line3">
                    <cac:AddressLine>
                      <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line3">
                        <cbc:Line>
                          <xsl:value-of select="."/>
                        </cbc:Line>
                      </xsl:for-each>
                    </cac:AddressLine>
                  </xsl:if>
                  <xsl:if test="en:TaxRepresentative/en:PostalAddress/en:CountryCode">
                    <cac:Country>
                      <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:CountryCode">
                        <cbc:IdentificationCode>
                          <xsl:value-of select="."/>
                        </cbc:IdentificationCode>
                      </xsl:for-each>
                    </cac:Country>
                  </xsl:if>
                </cac:PostalAddress>
              </xsl:if>
              <xsl:if test="en:TaxRepresentative/en:VATIdentifier">
                <cac:PartyTaxScheme>
                  <xsl:for-each select="en:TaxRepresentative/en:VATIdentifier">
                    <cbc:CompanyID>
                      <xsl:value-of select="."/>
                    </cbc:CompanyID>
                  </xsl:for-each>
                  <cac:TaxScheme>
                    <cbc:ID>VAT</cbc:ID>
                  </cac:TaxScheme>
                </cac:PartyTaxScheme>
              </xsl:if>
            </cac:TaxRepresentativeParty>
          </xsl:if>
          <xsl:if test="en:Delivery/en:RecipientName or en:Delivery/en:LocationIdentifier or en:Delivery/en:ActualDeliveryDate or en:Delivery/en:Address/en:Line1 or en:Delivery/en:Address/en:Line2 or en:Delivery/en:Address/en:Line3 or en:Delivery/en:Address/en:City or en:Delivery/en:Address/en:PostCode or en:Delivery/en:Address/en:Region or en:Delivery/en:Address/en:CountryCode">
            <cac:Delivery>
              <xsl:for-each select="en:Delivery/en:ActualDeliveryDate">
                <cbc:ActualDeliveryDate>
                  <xsl:value-of select="."/>
                </cbc:ActualDeliveryDate>
              </xsl:for-each>
              <xsl:if test="en:Delivery/en:LocationIdentifier or en:Delivery/en:Address/en:Line1 or en:Delivery/en:Address/en:Line2 or en:Delivery/en:Address/en:Line3 or en:Delivery/en:Address/en:City or en:Delivery/en:Address/en:PostCode or en:Delivery/en:Address/en:Region or en:Delivery/en:Address/en:CountryCode">
                <cac:DeliveryLocation>
                  <xsl:for-each select="en:Delivery/en:LocationIdentifier">
                    <cbc:ID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                  <xsl:if test="en:Delivery/en:Address/en:Line1 or en:Delivery/en:Address/en:Line2 or en:Delivery/en:Address/en:Line3 or en:Delivery/en:Address/en:City or en:Delivery/en:Address/en:PostCode or en:Delivery/en:Address/en:Region or en:Delivery/en:Address/en:CountryCode">
                    <cac:Address>
                      <xsl:for-each select="en:Delivery/en:Address/en:Line1">
                        <cbc:StreetName>
                          <xsl:value-of select="."/>
                        </cbc:StreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Delivery/en:Address/en:Line2">
                        <cbc:AdditionalStreetName>
                          <xsl:value-of select="."/>
                        </cbc:AdditionalStreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Delivery/en:Address/en:City">
                        <cbc:CityName>
                          <xsl:value-of select="."/>
                        </cbc:CityName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Delivery/en:Address/en:PostCode">
                        <cbc:PostalZone>
                          <xsl:value-of select="."/>
                        </cbc:PostalZone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Delivery/en:Address/en:Region">
                        <cbc:CountrySubentity>
                          <xsl:value-of select="."/>
                        </cbc:CountrySubentity>
                      </xsl:for-each>
                      <xsl:if test="en:Delivery/en:Address/en:Line3">
                        <cac:AddressLine>
                          <xsl:for-each select="en:Delivery/en:Address/en:Line3">
                            <cbc:Line>
                              <xsl:value-of select="."/>
                            </cbc:Line>
                          </xsl:for-each>
                        </cac:AddressLine>
                      </xsl:if>
                      <xsl:if test="en:Delivery/en:Address/en:CountryCode">
                        <cac:Country>
                          <xsl:for-each select="en:Delivery/en:Address/en:CountryCode">
                            <cbc:IdentificationCode>
                              <xsl:value-of select="."/>
                            </cbc:IdentificationCode>
                          </xsl:for-each>
                        </cac:Country>
                      </xsl:if>
                    </cac:Address>
                  </xsl:if>
                </cac:DeliveryLocation>
              </xsl:if>
              <xsl:if test="en:Delivery/en:RecipientName">
                <cac:DeliveryParty>
                  <xsl:if test="en:Delivery/en:RecipientName">
                    <cac:PartyName>
                      <xsl:for-each select="en:Delivery/en:RecipientName">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                    </cac:PartyName>
                  </xsl:if>
                </cac:DeliveryParty>
              </xsl:if>
            </cac:Delivery>
          </xsl:if>
          <xsl:call-template name="to-ubl-payment-means">
            <xsl:with-param name="root" select="'CreditNote'"/>
          </xsl:call-template>
          <xsl:if test="en:PaymentTerms">
            <cac:PaymentTerms>
              <xsl:for-each select="en:PaymentTerms">
                <cbc:Note>
                  <xsl:value-of select="."/>
                </cbc:Note>
              </xsl:for-each>
            </cac:PaymentTerms>
          </xsl:if>
          <xsl:for-each select="en:DocumentAllowance">
            <cac:AllowanceCharge>
              <cbc:ChargeIndicator>false</cbc:ChargeIndicator>
              <xsl:for-each select="en:ReasonCode">
                <cbc:AllowanceChargeReasonCode>
                  <xsl:value-of select="."/>
                </cbc:AllowanceChargeReasonCode>
              </xsl:for-each>
              <xsl:for-each select="en:Reason">
                <cbc:AllowanceChargeReason>
                  <xsl:value-of select="."/>
                </cbc:AllowanceChargeReason>
              </xsl:for-each>
              <xsl:for-each select="en:Percentage">
                <cbc:MultiplierFactorNumeric>
                  <xsl:value-of select="."/>
                </cbc:MultiplierFactorNumeric>
              </xsl:for-each>
              <xsl:for-each select="en:Amount">
                <cbc:Amount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:Amount>
              </xsl:for-each>
              <xsl:for-each select="en:BaseAmount">
                <cbc:BaseAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:BaseAmount>
              </xsl:for-each>
              <xsl:if test="en:VATCategoryCode or en:VATRate">
                <cac:TaxCategory>
                  <xsl:for-each select="en:VATCategoryCode">
                    <cbc:ID>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                  <xsl:for-each select="en:VATRate">
                    <cbc:Percent>
                      <xsl:value-of select="."/>
                    </cbc:Percent>
                  </xsl:for-each>
                  <cac:TaxScheme>
                    <cbc:ID>VAT</cbc:ID>
                  </cac:TaxScheme>
                </cac:TaxCategory>
              </xsl:if>
            </cac:AllowanceCharge>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentCharge">
            <cac:AllowanceCharge>
              <cbc:ChargeIndicator>true</cbc:ChargeIndicator>
              <xsl:for-each select="en:ReasonCode">
                <cbc:AllowanceChargeReasonCode>
                  <xsl:value-of select="."/>
                </cbc:AllowanceChargeReasonCode>
              </xsl:for-each>
              <xsl:for-each select="en:Reason">
                <cbc:AllowanceChargeReason>
                  <xsl:value-of select="."/>
                </cbc:AllowanceChargeReason>
              </xsl:for-each>
              <xsl:for-each select="en:Percentage">
                <cbc:MultiplierFactorNumeric>
                  <xsl:value-of select="."/>
                </cbc:MultiplierFactorNumeric>
              </xsl:for-each>
              <xsl:for-each select="en:Amount">
                <cbc:Amount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:Amount>
              </xsl:for-each>
              <xsl:for-each select="en:BaseAmount">
                <cbc:BaseAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:BaseAmount>
              </xsl:for-each>
              <xsl:if test="en:VATCategoryCode or en:VATRate">
                <cac:TaxCategory>
                  <xsl:for-each select="en:VATCategoryCode">
                    <cbc:ID>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                  <xsl:for-each select="en:VATRate">
                    <cbc:Percent>
                      <xsl:value-of select="."/>
                    </cbc:Percent>
                  </xsl:for-each>
                  <cac:TaxScheme>
                    <cbc:ID>VAT</cbc:ID>
                  </cac:TaxScheme>
                </cac:TaxCategory>
              </xsl:if>
            </cac:AllowanceCharge>
          </xsl:for-each>
          <xsl:if test="en:DocumentTotals/en:VATTotal or en:VATBreakdown">
            <cac:TaxTotal>
              <xsl:for-each select="en:DocumentTotals/en:VATTotal">
                <cbc:TaxAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:TaxAmount>
              </xsl:for-each>
              <xsl:for-each select="en:VATBreakdown">
                <cac:TaxSubtotal>
                  <xsl:for-each select="en:TaxableAmount">
                    <cbc:TaxableAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:TaxableAmount>
                  </xsl:for-each>
                  <xsl:for-each select="en:VATAmount">
                    <cbc:TaxAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:TaxAmount>
                  </xsl:for-each>
                  <xsl:if test="en:VATCategoryCode or en:VATRate or en:ExemptionReason or en:ExemptionReasonCode">
                    <cac:TaxCategory>
                      <xsl:for-each select="en:VATCategoryCode">
                        <cbc:ID>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                      <xsl:for-each select="en:VATRate">
                        <cbc:Percent>
                          <xsl:value-of select="."/>
                        </cbc:Percent>
                      </xsl:for-each>
                      <xsl:for-each select="en:ExemptionReasonCode">
                        <cbc:TaxExemptionReasonCode>
                          <xsl:value-of select="."/>
                        </cbc:TaxExemptionReasonCode>
                      </xsl:for-each>
                      <xsl:for-each select="en:ExemptionReason">
                        <cbc:TaxExemptionReason>
                          <xsl:value-of select="."/>
                        </cbc:TaxExemptionReason>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>VAT</cbc:ID>
                      </cac:TaxScheme>
                    </cac:TaxCategory>
                  </xsl:if>
                </cac:TaxSubtotal>
              </xsl:for-each>
            </cac:TaxTotal>
          </xsl:if>
          <xsl:if test="en:DocumentTotals/en:VATTotalInAccountingCurrency">
            <cac:TaxTotal>
              <xsl:for-each select="en:DocumentTotals/en:VATTotalInAccountingCurrency">
                <cbc:TaxAmount>
                  <xsl:attribute name="currencyID" select="/*/en:TaxCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:TaxAmount>
              </xsl:for-each>
            </cac:TaxTotal>
          </xsl:if>
          <xsl:if test="en:DocumentTotals/en:LineNetTotal or en:DocumentTotals/en:AllowanceTotal or en:DocumentTotals/en:ChargeTotal or en:DocumentTotals/en:TotalWithoutVAT or en:DocumentTotals/en:TotalWithVAT or en:DocumentTotals/en:PaidAmount or en:DocumentTotals/en:RoundingAmount or en:DocumentTotals/en:AmountDue">
            <cac:LegalMonetaryTotal>
              <xsl:for-each select="en:DocumentTotals/en:LineNetTotal">
                <cbc:LineExtensionAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:LineExtensionAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:TotalWithoutVAT">
                <cbc:TaxExclusiveAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:TaxExclusiveAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:TotalWithVAT">
                <cbc:TaxInclusiveAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:TaxInclusiveAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:AllowanceTotal">
                <cbc:AllowanceTotalAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:AllowanceTotalAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:ChargeTotal">
                <cbc:ChargeTotalAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:ChargeTotalAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:PaidAmount">
                <cbc:PrepaidAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:PrepaidAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:RoundingAmount">
                <cbc:PayableRoundingAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:PayableRoundingAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:AmountDue">
                <cbc:PayableAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:PayableAmount>
              </xsl:for-each>
            </cac:LegalMonetaryTotal>
          </xsl:if>
          <xsl:for-each select="en:Line">
            <cac:CreditNoteLine>
              <xsl:for-each select="en:LineIdentifier">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <xsl:for-each select="en:Note">
                <cbc:Note>
                  <xsl:value-of select="."/>
                </cbc:Note>
              </xsl:for-each>
              <xsl:if test="en:Quantity or en:UnitCode">
                <cbc:CreditedQuantity>
                  <xsl:for-each select="en:UnitCode">
                    <xsl:attribute name="unitCode" select="."/>
                  </xsl:for-each>
                  <xsl:for-each select="en:Quantity">
                    <xsl:value-of select="."/>
                  </xsl:for-each>
                </cbc:CreditedQuantity>
              </xsl:if>
              <xsl:for-each select="en:NetAmount">
                <cbc:LineExtensionAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:LineExtensionAmount>
              </xsl:for-each>
              <xsl:for-each select="en:BuyerAccountingReference">
                <cbc:AccountingCost>
                  <xsl:value-of select="."/>
                </cbc:AccountingCost>
              </xsl:for-each>
              <xsl:if test="en:BillingPeriod or en:BillingPeriod/en:StartDate or en:BillingPeriod/en:EndDate">
                <cac:InvoicePeriod>
                  <xsl:for-each select="en:BillingPeriod/en:StartDate">
                    <cbc:StartDate>
                      <xsl:value-of select="."/>
                    </cbc:StartDate>
                  </xsl:for-each>
                  <xsl:for-each select="en:BillingPeriod/en:EndDate">
                    <cbc:EndDate>
                      <xsl:value-of select="."/>
                    </cbc:EndDate>
                  </xsl:for-each>
                </cac:InvoicePeriod>
              </xsl:if>
              <xsl:if test="en:PurchaseOrderLineReference">
                <cac:OrderLineReference>
                  <xsl:for-each select="en:PurchaseOrderLineReference">
                    <cbc:LineID>
                      <xsl:value-of select="."/>
                    </cbc:LineID>
                  </xsl:for-each>
                </cac:OrderLineReference>
              </xsl:if>
              <xsl:if test="en:ObjectIdentifier">
                <cac:DocumentReference>
                  <xsl:for-each select="en:ObjectIdentifier">
                    <cbc:ID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                  <cbc:DocumentTypeCode>130</cbc:DocumentTypeCode>
                </cac:DocumentReference>
              </xsl:if>
              <xsl:for-each select="en:Allowance">
                <cac:AllowanceCharge>
                  <cbc:ChargeIndicator>false</cbc:ChargeIndicator>
                  <xsl:for-each select="en:ReasonCode">
                    <cbc:AllowanceChargeReasonCode>
                      <xsl:value-of select="."/>
                    </cbc:AllowanceChargeReasonCode>
                  </xsl:for-each>
                  <xsl:for-each select="en:Reason">
                    <cbc:AllowanceChargeReason>
                      <xsl:value-of select="."/>
                    </cbc:AllowanceChargeReason>
                  </xsl:for-each>
                  <xsl:for-each select="en:Percentage">
                    <cbc:MultiplierFactorNumeric>
                      <xsl:value-of select="."/>
                    </cbc:MultiplierFactorNumeric>
                  </xsl:for-each>
                  <xsl:for-each select="en:Amount">
                    <cbc:Amount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:Amount>
                  </xsl:for-each>
                  <xsl:for-each select="en:BaseAmount">
                    <cbc:BaseAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:BaseAmount>
                  </xsl:for-each>
                </cac:AllowanceCharge>
              </xsl:for-each>
              <xsl:for-each select="en:Charge">
                <cac:AllowanceCharge>
                  <cbc:ChargeIndicator>true</cbc:ChargeIndicator>
                  <xsl:for-each select="en:ReasonCode">
                    <cbc:AllowanceChargeReasonCode>
                      <xsl:value-of select="."/>
                    </cbc:AllowanceChargeReasonCode>
                  </xsl:for-each>
                  <xsl:for-each select="en:Reason">
                    <cbc:AllowanceChargeReason>
                      <xsl:value-of select="."/>
                    </cbc:AllowanceChargeReason>
                  </xsl:for-each>
                  <xsl:for-each select="en:Percentage">
                    <cbc:MultiplierFactorNumeric>
                      <xsl:value-of select="."/>
                    </cbc:MultiplierFactorNumeric>
                  </xsl:for-each>
                  <xsl:for-each select="en:Amount">
                    <cbc:Amount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:Amount>
                  </xsl:for-each>
                  <xsl:for-each select="en:BaseAmount">
                    <cbc:BaseAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:BaseAmount>
                  </xsl:for-each>
                </cac:AllowanceCharge>
              </xsl:for-each>
              <xsl:if test="en:VATInformation/en:VATCategoryCode or en:VATInformation/en:VATRate or en:ItemInformation/en:Name or en:ItemInformation/en:Description or en:ItemInformation/en:SellerIdentifier or en:ItemInformation/en:BuyerIdentifier or en:ItemInformation/en:StandardIdentifier or en:ItemInformation/en:ClassificationIdentifier or en:ItemInformation/en:OriginCountryCode or en:ItemInformation/en:Attribute">
                <cac:Item>
                  <xsl:for-each select="en:ItemInformation/en:Description">
                    <cbc:Description>
                      <xsl:value-of select="."/>
                    </cbc:Description>
                  </xsl:for-each>
                  <xsl:for-each select="en:ItemInformation/en:Name">
                    <cbc:Name>
                      <xsl:value-of select="."/>
                    </cbc:Name>
                  </xsl:for-each>
                  <xsl:if test="en:ItemInformation/en:BuyerIdentifier">
                    <cac:BuyersItemIdentification>
                      <xsl:for-each select="en:ItemInformation/en:BuyerIdentifier">
                        <cbc:ID>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:BuyersItemIdentification>
                  </xsl:if>
                  <xsl:if test="en:ItemInformation/en:SellerIdentifier">
                    <cac:SellersItemIdentification>
                      <xsl:for-each select="en:ItemInformation/en:SellerIdentifier">
                        <cbc:ID>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:SellersItemIdentification>
                  </xsl:if>
                  <xsl:if test="en:ItemInformation/en:StandardIdentifier">
                    <cac:StandardItemIdentification>
                      <xsl:for-each select="en:ItemInformation/en:StandardIdentifier">
                        <cbc:ID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:StandardItemIdentification>
                  </xsl:if>
                  <xsl:if test="en:ItemInformation/en:OriginCountryCode">
                    <cac:OriginCountry>
                      <xsl:for-each select="en:ItemInformation/en:OriginCountryCode">
                        <cbc:IdentificationCode>
                          <xsl:value-of select="."/>
                        </cbc:IdentificationCode>
                      </xsl:for-each>
                    </cac:OriginCountry>
                  </xsl:if>
                  <xsl:for-each select="en:ItemInformation/en:ClassificationIdentifier">
                    <cac:CommodityClassification>
                      <xsl:for-each select=".">
                        <cbc:ItemClassificationCode>
                          <xsl:for-each select="@schemeID">
                            <xsl:attribute name="listID" select="."/>
                          </xsl:for-each>
                          <xsl:for-each select="@schemeVersionID">
                            <xsl:attribute name="listVersionID" select="."/>
                          </xsl:for-each>
                          <xsl:value-of select="."/>
                        </cbc:ItemClassificationCode>
                      </xsl:for-each>
                    </cac:CommodityClassification>
                  </xsl:for-each>
                  <xsl:if test="en:VATInformation/en:VATCategoryCode or en:VATInformation/en:VATRate">
                    <cac:ClassifiedTaxCategory>
                      <xsl:for-each select="en:VATInformation/en:VATCategoryCode">
                        <cbc:ID>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                      <xsl:for-each select="en:VATInformation/en:VATRate">
                        <cbc:Percent>
                          <xsl:value-of select="."/>
                        </cbc:Percent>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>VAT</cbc:ID>
                      </cac:TaxScheme>
                    </cac:ClassifiedTaxCategory>
                  </xsl:if>
                  <xsl:for-each select="en:ItemInformation/en:Attribute">
                    <cac:AdditionalItemProperty>
                      <xsl:for-each select="en:Name">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                      <xsl:for-each select="en:Value">
                        <cbc:Value>
                          <xsl:value-of select="."/>
                        </cbc:Value>
                      </xsl:for-each>
                    </cac:AdditionalItemProperty>
                  </xsl:for-each>
                </cac:Item>
              </xsl:if>
              <xsl:if test="en:PriceDetails/en:NetPrice or en:PriceDetails/en:PriceDiscount or en:PriceDetails/en:GrossPrice or en:PriceDetails/en:BaseQuantity or en:PriceDetails/en:BaseQuantityUnitCode">
                <cac:Price>
                  <xsl:for-each select="en:PriceDetails/en:NetPrice">
                    <cbc:PriceAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:PriceAmount>
                  </xsl:for-each>
                  <xsl:if test="en:PriceDetails/en:BaseQuantity or en:PriceDetails/en:BaseQuantityUnitCode">
                    <cbc:BaseQuantity>
                      <xsl:for-each select="en:PriceDetails/en:BaseQuantityUnitCode">
                        <xsl:attribute name="unitCode" select="."/>
                      </xsl:for-each>
                      <xsl:for-each select="en:PriceDetails/en:BaseQuantity">
                        <xsl:value-of select="."/>
                      </xsl:for-each>
                    </cbc:BaseQuantity>
                  </xsl:if>
                  <xsl:if test="en:PriceDetails/en:PriceDiscount or en:PriceDetails/en:GrossPrice">
                    <cac:AllowanceCharge>
                      <cbc:ChargeIndicator>false</cbc:ChargeIndicator>
                      <xsl:for-each select="en:PriceDetails/en:PriceDiscount">
                        <cbc:Amount>
                          <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                          <xsl:value-of select="."/>
                        </cbc:Amount>
                      </xsl:for-each>
                      <xsl:if test="not(en:PriceDetails/en:PriceDiscount) and (en:PriceDetails/en:GrossPrice)">
                        <cbc:Amount>
                          <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                          <xsl:value-of select="'0.00'"/>
                        </cbc:Amount>
                      </xsl:if>
                      <xsl:for-each select="en:PriceDetails/en:GrossPrice">
                        <cbc:BaseAmount>
                          <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                          <xsl:value-of select="."/>
                        </cbc:BaseAmount>
                      </xsl:for-each>
                    </cac:AllowanceCharge>
                  </xsl:if>
                </cac:Price>
              </xsl:if>
            </cac:CreditNoteLine>
          </xsl:for-each>
        </xsl:element>
      </xsl:when>
      <xsl:otherwise>
        <xsl:element name="Invoice" namespace="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2">
          <xsl:namespace name="cac" select="'urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2'"/>
          <xsl:namespace name="cbc" select="'urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2'"/>
          <xsl:for-each select="en:ProcessControl/en:SpecificationIdentifier">
            <cbc:CustomizationID>
              <xsl:value-of select="."/>
            </cbc:CustomizationID>
          </xsl:for-each>
          <xsl:for-each select="en:ProcessControl/en:BusinessProcess">
            <cbc:ProfileID>
              <xsl:value-of select="."/>
            </cbc:ProfileID>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentNumber">
            <cbc:ID>
              <xsl:value-of select="."/>
            </cbc:ID>
          </xsl:for-each>
          <xsl:for-each select="en:IssueDate">
            <cbc:IssueDate>
              <xsl:value-of select="."/>
            </cbc:IssueDate>
          </xsl:for-each>
          <xsl:for-each select="en:PaymentDueDate">
            <cbc:DueDate>
              <xsl:value-of select="."/>
            </cbc:DueDate>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentTypeCode">
            <cbc:InvoiceTypeCode>
              <xsl:value-of select="."/>
            </cbc:InvoiceTypeCode>
          </xsl:for-each>
          <xsl:for-each select="en:Note">
            <xsl:call-template name="to-ubl-note">
              <xsl:with-param name="root" select="'Invoice'"/>
            </xsl:call-template>
          </xsl:for-each>
          <xsl:for-each select="en:TaxPointDate">
            <cbc:TaxPointDate>
              <xsl:value-of select="."/>
            </cbc:TaxPointDate>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentCurrencyCode">
            <cbc:DocumentCurrencyCode>
              <xsl:value-of select="."/>
            </cbc:DocumentCurrencyCode>
          </xsl:for-each>
          <xsl:for-each select="en:TaxCurrencyCode">
            <cbc:TaxCurrencyCode>
              <xsl:value-of select="."/>
            </cbc:TaxCurrencyCode>
          </xsl:for-each>
          <xsl:for-each select="en:BuyerAccountingReference">
            <cbc:AccountingCost>
              <xsl:value-of select="."/>
            </cbc:AccountingCost>
          </xsl:for-each>
          <xsl:for-each select="en:BuyerReference">
            <cbc:BuyerReference>
              <xsl:value-of select="."/>
            </cbc:BuyerReference>
          </xsl:for-each>
          <xsl:if test="en:TaxPointDateCode or en:Delivery/en:BillingPeriod or en:Delivery/en:BillingPeriod/en:StartDate or en:Delivery/en:BillingPeriod/en:EndDate">
            <cac:InvoicePeriod>
              <xsl:for-each select="en:Delivery/en:BillingPeriod/en:StartDate">
                <cbc:StartDate>
                  <xsl:value-of select="."/>
                </cbc:StartDate>
              </xsl:for-each>
              <xsl:for-each select="en:Delivery/en:BillingPeriod/en:EndDate">
                <cbc:EndDate>
                  <xsl:value-of select="."/>
                </cbc:EndDate>
              </xsl:for-each>
              <xsl:for-each select="en:TaxPointDateCode">
                <cbc:DescriptionCode>
                  <xsl:value-of select="."/>
                </cbc:DescriptionCode>
              </xsl:for-each>
            </cac:InvoicePeriod>
          </xsl:if>
          <xsl:if test="en:PurchaseOrderReference or en:SalesOrderReference">
            <cac:OrderReference>
              <xsl:for-each select="en:PurchaseOrderReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <xsl:if test="not(en:PurchaseOrderReference) and (en:SalesOrderReference)">
                <cbc:ID>
                  <xsl:value-of select="''"/>
                </cbc:ID>
              </xsl:if>
              <xsl:for-each select="en:SalesOrderReference">
                <cbc:SalesOrderID>
                  <xsl:value-of select="."/>
                </cbc:SalesOrderID>
              </xsl:for-each>
            </cac:OrderReference>
          </xsl:if>
          <xsl:for-each select="en:PrecedingDocument">
            <cac:BillingReference>
              <cac:InvoiceDocumentReference>
                <xsl:for-each select="en:Reference">
                  <cbc:ID>
                    <xsl:value-of select="."/>
                  </cbc:ID>
                </xsl:for-each>
                <xsl:for-each select="en:IssueDate">
                  <cbc:IssueDate>
                    <xsl:value-of select="."/>
                  </cbc:IssueDate>
                </xsl:for-each>
              </cac:InvoiceDocumentReference>
            </cac:BillingReference>
          </xsl:for-each>
          <xsl:if test="en:DespatchAdviceReference">
            <cac:DespatchDocumentReference>
              <xsl:for-each select="en:DespatchAdviceReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:DespatchDocumentReference>
          </xsl:if>
          <xsl:if test="en:ReceivingAdviceReference">
            <cac:ReceiptDocumentReference>
              <xsl:for-each select="en:ReceivingAdviceReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:ReceiptDocumentReference>
          </xsl:if>
          <xsl:if test="en:TenderOrLotReference">
            <cac:OriginatorDocumentReference>
              <xsl:for-each select="en:TenderOrLotReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:OriginatorDocumentReference>
          </xsl:if>
          <xsl:if test="en:ContractReference">
            <cac:ContractDocumentReference>
              <xsl:for-each select="en:ContractReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:ContractDocumentReference>
          </xsl:if>
          <xsl:if test="en:BilledObjectIdentifier">
            <cac:AdditionalDocumentReference>
              <xsl:for-each select="en:BilledObjectIdentifier">
                <cbc:ID>
                  <xsl:copy-of select="@schemeID"/>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <cbc:DocumentTypeCode>130</cbc:DocumentTypeCode>
            </cac:AdditionalDocumentReference>
          </xsl:if>
          <xsl:for-each select="en:SupportingDocument">
            <cac:AdditionalDocumentReference>
              <xsl:for-each select="en:Reference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <xsl:for-each select="en:Description">
                <cbc:DocumentDescription>
                  <xsl:value-of select="."/>
                </cbc:DocumentDescription>
              </xsl:for-each>
              <xsl:if test="en:ExternalLocation or en:Attachment">
                <cac:Attachment>
                  <xsl:for-each select="en:Attachment">
                    <cbc:EmbeddedDocumentBinaryObject>
                      <xsl:copy-of select="@filename | @mimeCode"/>
                      <xsl:value-of select="."/>
                    </cbc:EmbeddedDocumentBinaryObject>
                  </xsl:for-each>
                  <xsl:if test="en:ExternalLocation">
                    <cac:ExternalReference>
                      <xsl:for-each select="en:ExternalLocation">
                        <cbc:URI>
                          <xsl:value-of select="."/>
                        </cbc:URI>
                      </xsl:for-each>
                    </cac:ExternalReference>
                  </xsl:if>
                </cac:Attachment>
              </xsl:if>
            </cac:AdditionalDocumentReference>
          </xsl:for-each>
          <xsl:if test="en:ProjectReference">
            <cac:ProjectReference>
              <xsl:for-each select="en:ProjectReference">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
            </cac:ProjectReference>
          </xsl:if>
          <xsl:if test="en:Seller/en:Name or en:Seller/en:TradingName or en:Seller/en:Identifier or en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:VATIdentifier or en:Seller/en:TaxRegistrationIdentifier or en:Seller/en:AdditionalLegalInformation or en:Seller/en:ElectronicAddress or en:Seller/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier[not(../../../en:Payee)] or en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Region or en:Seller/en:PostalAddress/en:CountryCode or en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email">
            <cac:AccountingSupplierParty>
              <xsl:if test="en:Seller/en:Name or en:Seller/en:TradingName or en:Seller/en:Identifier or en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:VATIdentifier or en:Seller/en:TaxRegistrationIdentifier or en:Seller/en:AdditionalLegalInformation or en:Seller/en:ElectronicAddress or en:Seller/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier[not(../../../en:Payee)] or en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Region or en:Seller/en:PostalAddress/en:CountryCode or en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email">
                <cac:Party>
                  <xsl:for-each select="en:Seller/en:ElectronicAddress">
                    <cbc:EndpointID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:EndpointID>
                  </xsl:for-each>
                  <xsl:for-each select="en:Seller/en:Identifier">
                    <cac:PartyIdentification>
                      <xsl:for-each select=".">
                        <cbc:ID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:PartyIdentification>
                  </xsl:for-each>
                  <xsl:if test="en:Seller/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier[not(../../../en:Payee)]">
                    <cac:PartyIdentification>
                      <xsl:for-each select="en:Seller/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier[not(../../../en:Payee)]">
                        <cbc:ID>
                          <xsl:attribute name="schemeID" select="'SEPA'"/>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:PartyIdentification>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:TradingName">
                    <cac:PartyName>
                      <xsl:for-each select="en:Seller/en:TradingName">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                    </cac:PartyName>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Region or en:Seller/en:PostalAddress/en:CountryCode">
                    <cac:PostalAddress>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:Line1">
                        <cbc:StreetName>
                          <xsl:value-of select="."/>
                        </cbc:StreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:Line2">
                        <cbc:AdditionalStreetName>
                          <xsl:value-of select="."/>
                        </cbc:AdditionalStreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:City">
                        <cbc:CityName>
                          <xsl:value-of select="."/>
                        </cbc:CityName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:PostCode">
                        <cbc:PostalZone>
                          <xsl:value-of select="."/>
                        </cbc:PostalZone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:PostalAddress/en:Region">
                        <cbc:CountrySubentity>
                          <xsl:value-of select="."/>
                        </cbc:CountrySubentity>
                      </xsl:for-each>
                      <xsl:if test="en:Seller/en:PostalAddress/en:Line3">
                        <cac:AddressLine>
                          <xsl:for-each select="en:Seller/en:PostalAddress/en:Line3">
                            <cbc:Line>
                              <xsl:value-of select="."/>
                            </cbc:Line>
                          </xsl:for-each>
                        </cac:AddressLine>
                      </xsl:if>
                      <xsl:if test="en:Seller/en:PostalAddress/en:CountryCode">
                        <cac:Country>
                          <xsl:for-each select="en:Seller/en:PostalAddress/en:CountryCode">
                            <cbc:IdentificationCode>
                              <xsl:value-of select="."/>
                            </cbc:IdentificationCode>
                          </xsl:for-each>
                        </cac:Country>
                      </xsl:if>
                    </cac:PostalAddress>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:VATIdentifier">
                    <cac:PartyTaxScheme>
                      <xsl:for-each select="en:Seller/en:VATIdentifier">
                        <cbc:CompanyID>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>VAT</cbc:ID>
                      </cac:TaxScheme>
                    </cac:PartyTaxScheme>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:TaxRegistrationIdentifier">
                    <cac:PartyTaxScheme>
                      <xsl:for-each select="en:Seller/en:TaxRegistrationIdentifier">
                        <cbc:CompanyID>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>TAX</cbc:ID>
                      </cac:TaxScheme>
                    </cac:PartyTaxScheme>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:Name or en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:AdditionalLegalInformation">
                    <cac:PartyLegalEntity>
                      <xsl:for-each select="en:Seller/en:Name">
                        <cbc:RegistrationName>
                          <xsl:value-of select="."/>
                        </cbc:RegistrationName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:LegalRegistrationIdentifier">
                        <cbc:CompanyID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:AdditionalLegalInformation">
                        <cbc:CompanyLegalForm>
                          <xsl:value-of select="."/>
                        </cbc:CompanyLegalForm>
                      </xsl:for-each>
                    </cac:PartyLegalEntity>
                  </xsl:if>
                  <xsl:if test="en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email">
                    <cac:Contact>
                      <xsl:for-each select="en:Seller/en:Contact/en:ContactPoint">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:Contact/en:Telephone">
                        <cbc:Telephone>
                          <xsl:value-of select="."/>
                        </cbc:Telephone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Seller/en:Contact/en:Email">
                        <cbc:ElectronicMail>
                          <xsl:value-of select="."/>
                        </cbc:ElectronicMail>
                      </xsl:for-each>
                    </cac:Contact>
                  </xsl:if>
                </cac:Party>
              </xsl:if>
            </cac:AccountingSupplierParty>
          </xsl:if>
          <xsl:if test="en:Buyer/en:Name or en:Buyer/en:TradingName or en:Buyer/en:Identifier or en:Buyer/en:LegalRegistrationIdentifier or en:Buyer/en:VATIdentifier or en:Buyer/en:ElectronicAddress or en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Region or en:Buyer/en:PostalAddress/en:CountryCode or en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email">
            <cac:AccountingCustomerParty>
              <xsl:if test="en:Buyer/en:Name or en:Buyer/en:TradingName or en:Buyer/en:Identifier or en:Buyer/en:LegalRegistrationIdentifier or en:Buyer/en:VATIdentifier or en:Buyer/en:ElectronicAddress or en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Region or en:Buyer/en:PostalAddress/en:CountryCode or en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email">
                <cac:Party>
                  <xsl:for-each select="en:Buyer/en:ElectronicAddress">
                    <cbc:EndpointID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:EndpointID>
                  </xsl:for-each>
                  <xsl:if test="en:Buyer/en:Identifier">
                    <cac:PartyIdentification>
                      <xsl:for-each select="en:Buyer/en:Identifier">
                        <cbc:ID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:PartyIdentification>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:TradingName">
                    <cac:PartyName>
                      <xsl:for-each select="en:Buyer/en:TradingName">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                    </cac:PartyName>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Region or en:Buyer/en:PostalAddress/en:CountryCode">
                    <cac:PostalAddress>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line1">
                        <cbc:StreetName>
                          <xsl:value-of select="."/>
                        </cbc:StreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line2">
                        <cbc:AdditionalStreetName>
                          <xsl:value-of select="."/>
                        </cbc:AdditionalStreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:City">
                        <cbc:CityName>
                          <xsl:value-of select="."/>
                        </cbc:CityName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:PostCode">
                        <cbc:PostalZone>
                          <xsl:value-of select="."/>
                        </cbc:PostalZone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:PostalAddress/en:Region">
                        <cbc:CountrySubentity>
                          <xsl:value-of select="."/>
                        </cbc:CountrySubentity>
                      </xsl:for-each>
                      <xsl:if test="en:Buyer/en:PostalAddress/en:Line3">
                        <cac:AddressLine>
                          <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line3">
                            <cbc:Line>
                              <xsl:value-of select="."/>
                            </cbc:Line>
                          </xsl:for-each>
                        </cac:AddressLine>
                      </xsl:if>
                      <xsl:if test="en:Buyer/en:PostalAddress/en:CountryCode">
                        <cac:Country>
                          <xsl:for-each select="en:Buyer/en:PostalAddress/en:CountryCode">
                            <cbc:IdentificationCode>
                              <xsl:value-of select="."/>
                            </cbc:IdentificationCode>
                          </xsl:for-each>
                        </cac:Country>
                      </xsl:if>
                    </cac:PostalAddress>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:VATIdentifier">
                    <cac:PartyTaxScheme>
                      <xsl:for-each select="en:Buyer/en:VATIdentifier">
                        <cbc:CompanyID>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>VAT</cbc:ID>
                      </cac:TaxScheme>
                    </cac:PartyTaxScheme>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:Name or en:Buyer/en:LegalRegistrationIdentifier">
                    <cac:PartyLegalEntity>
                      <xsl:for-each select="en:Buyer/en:Name">
                        <cbc:RegistrationName>
                          <xsl:value-of select="."/>
                        </cbc:RegistrationName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:LegalRegistrationIdentifier">
                        <cbc:CompanyID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:CompanyID>
                      </xsl:for-each>
                    </cac:PartyLegalEntity>
                  </xsl:if>
                  <xsl:if test="en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email">
                    <cac:Contact>
                      <xsl:for-each select="en:Buyer/en:Contact/en:ContactPoint">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:Contact/en:Telephone">
                        <cbc:Telephone>
                          <xsl:value-of select="."/>
                        </cbc:Telephone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Buyer/en:Contact/en:Email">
                        <cbc:ElectronicMail>
                          <xsl:value-of select="."/>
                        </cbc:ElectronicMail>
                      </xsl:for-each>
                    </cac:Contact>
                  </xsl:if>
                </cac:Party>
              </xsl:if>
            </cac:AccountingCustomerParty>
          </xsl:if>
          <xsl:if test="en:Payee/en:Name or en:Payee/en:Identifier or en:Payee/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier or en:Payee/en:LegalRegistrationIdentifier">
            <cac:PayeeParty>
              <xsl:if test="en:Payee/en:Identifier">
                <cac:PartyIdentification>
                  <xsl:for-each select="en:Payee/en:Identifier">
                    <cbc:ID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                </cac:PartyIdentification>
              </xsl:if>
              <xsl:if test="en:Payee/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier">
                <cac:PartyIdentification>
                  <xsl:for-each select="en:Payee/../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier">
                    <cbc:ID>
                      <xsl:attribute name="schemeID" select="'SEPA'"/>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                </cac:PartyIdentification>
              </xsl:if>
              <xsl:if test="en:Payee/en:Name">
                <cac:PartyName>
                  <xsl:for-each select="en:Payee/en:Name">
                    <cbc:Name>
                      <xsl:value-of select="."/>
                    </cbc:Name>
                  </xsl:for-each>
                </cac:PartyName>
              </xsl:if>
              <xsl:if test="en:Payee/en:LegalRegistrationIdentifier">
                <cac:PartyLegalEntity>
                  <xsl:for-each select="en:Payee/en:LegalRegistrationIdentifier">
                    <cbc:CompanyID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:CompanyID>
                  </xsl:for-each>
                </cac:PartyLegalEntity>
              </xsl:if>
            </cac:PayeeParty>
          </xsl:if>
          <xsl:if test="en:TaxRepresentative/en:Name or en:TaxRepresentative/en:VATIdentifier or en:TaxRepresentative/en:PostalAddress/en:Line1 or en:TaxRepresentative/en:PostalAddress/en:Line2 or en:TaxRepresentative/en:PostalAddress/en:Line3 or en:TaxRepresentative/en:PostalAddress/en:City or en:TaxRepresentative/en:PostalAddress/en:PostCode or en:TaxRepresentative/en:PostalAddress/en:Region or en:TaxRepresentative/en:PostalAddress/en:CountryCode">
            <cac:TaxRepresentativeParty>
              <xsl:if test="en:TaxRepresentative/en:Name">
                <cac:PartyName>
                  <xsl:for-each select="en:TaxRepresentative/en:Name">
                    <cbc:Name>
                      <xsl:value-of select="."/>
                    </cbc:Name>
                  </xsl:for-each>
                </cac:PartyName>
              </xsl:if>
              <xsl:if test="en:TaxRepresentative/en:PostalAddress/en:Line1 or en:TaxRepresentative/en:PostalAddress/en:Line2 or en:TaxRepresentative/en:PostalAddress/en:Line3 or en:TaxRepresentative/en:PostalAddress/en:City or en:TaxRepresentative/en:PostalAddress/en:PostCode or en:TaxRepresentative/en:PostalAddress/en:Region or en:TaxRepresentative/en:PostalAddress/en:CountryCode">
                <cac:PostalAddress>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line1">
                    <cbc:StreetName>
                      <xsl:value-of select="."/>
                    </cbc:StreetName>
                  </xsl:for-each>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line2">
                    <cbc:AdditionalStreetName>
                      <xsl:value-of select="."/>
                    </cbc:AdditionalStreetName>
                  </xsl:for-each>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:City">
                    <cbc:CityName>
                      <xsl:value-of select="."/>
                    </cbc:CityName>
                  </xsl:for-each>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:PostCode">
                    <cbc:PostalZone>
                      <xsl:value-of select="."/>
                    </cbc:PostalZone>
                  </xsl:for-each>
                  <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Region">
                    <cbc:CountrySubentity>
                      <xsl:value-of select="."/>
                    </cbc:CountrySubentity>
                  </xsl:for-each>
                  <xsl:if test="en:TaxRepresentative/en:PostalAddress/en:Line3">
                    <cac:AddressLine>
                      <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line3">
                        <cbc:Line>
                          <xsl:value-of select="."/>
                        </cbc:Line>
                      </xsl:for-each>
                    </cac:AddressLine>
                  </xsl:if>
                  <xsl:if test="en:TaxRepresentative/en:PostalAddress/en:CountryCode">
                    <cac:Country>
                      <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:CountryCode">
                        <cbc:IdentificationCode>
                          <xsl:value-of select="."/>
                        </cbc:IdentificationCode>
                      </xsl:for-each>
                    </cac:Country>
                  </xsl:if>
                </cac:PostalAddress>
              </xsl:if>
              <xsl:if test="en:TaxRepresentative/en:VATIdentifier">
                <cac:PartyTaxScheme>
                  <xsl:for-each select="en:TaxRepresentative/en:VATIdentifier">
                    <cbc:CompanyID>
                      <xsl:value-of select="."/>
                    </cbc:CompanyID>
                  </xsl:for-each>
                  <cac:TaxScheme>
                    <cbc:ID>VAT</cbc:ID>
                  </cac:TaxScheme>
                </cac:PartyTaxScheme>
              </xsl:if>
            </cac:TaxRepresentativeParty>
          </xsl:if>
          <xsl:if test="en:Delivery/en:RecipientName or en:Delivery/en:LocationIdentifier or en:Delivery/en:ActualDeliveryDate or en:Delivery/en:Address/en:Line1 or en:Delivery/en:Address/en:Line2 or en:Delivery/en:Address/en:Line3 or en:Delivery/en:Address/en:City or en:Delivery/en:Address/en:PostCode or en:Delivery/en:Address/en:Region or en:Delivery/en:Address/en:CountryCode">
            <cac:Delivery>
              <xsl:for-each select="en:Delivery/en:ActualDeliveryDate">
                <cbc:ActualDeliveryDate>
                  <xsl:value-of select="."/>
                </cbc:ActualDeliveryDate>
              </xsl:for-each>
              <xsl:if test="en:Delivery/en:LocationIdentifier or en:Delivery/en:Address/en:Line1 or en:Delivery/en:Address/en:Line2 or en:Delivery/en:Address/en:Line3 or en:Delivery/en:Address/en:City or en:Delivery/en:Address/en:PostCode or en:Delivery/en:Address/en:Region or en:Delivery/en:Address/en:CountryCode">
                <cac:DeliveryLocation>
                  <xsl:for-each select="en:Delivery/en:LocationIdentifier">
                    <cbc:ID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                  <xsl:if test="en:Delivery/en:Address/en:Line1 or en:Delivery/en:Address/en:Line2 or en:Delivery/en:Address/en:Line3 or en:Delivery/en:Address/en:City or en:Delivery/en:Address/en:PostCode or en:Delivery/en:Address/en:Region or en:Delivery/en:Address/en:CountryCode">
                    <cac:Address>
                      <xsl:for-each select="en:Delivery/en:Address/en:Line1">
                        <cbc:StreetName>
                          <xsl:value-of select="."/>
                        </cbc:StreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Delivery/en:Address/en:Line2">
                        <cbc:AdditionalStreetName>
                          <xsl:value-of select="."/>
                        </cbc:AdditionalStreetName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Delivery/en:Address/en:City">
                        <cbc:CityName>
                          <xsl:value-of select="."/>
                        </cbc:CityName>
                      </xsl:for-each>
                      <xsl:for-each select="en:Delivery/en:Address/en:PostCode">
                        <cbc:PostalZone>
                          <xsl:value-of select="."/>
                        </cbc:PostalZone>
                      </xsl:for-each>
                      <xsl:for-each select="en:Delivery/en:Address/en:Region">
                        <cbc:CountrySubentity>
                          <xsl:value-of select="."/>
                        </cbc:CountrySubentity>
                      </xsl:for-each>
                      <xsl:if test="en:Delivery/en:Address/en:Line3">
                        <cac:AddressLine>
                          <xsl:for-each select="en:Delivery/en:Address/en:Line3">
                            <cbc:Line>
                              <xsl:value-of select="."/>
                            </cbc:Line>
                          </xsl:for-each>
                        </cac:AddressLine>
                      </xsl:if>
                      <xsl:if test="en:Delivery/en:Address/en:CountryCode">
                        <cac:Country>
                          <xsl:for-each select="en:Delivery/en:Address/en:CountryCode">
                            <cbc:IdentificationCode>
                              <xsl:value-of select="."/>
                            </cbc:IdentificationCode>
                          </xsl:for-each>
                        </cac:Country>
                      </xsl:if>
                    </cac:Address>
                  </xsl:if>
                </cac:DeliveryLocation>
              </xsl:if>
              <xsl:if test="en:Delivery/en:RecipientName">
                <cac:DeliveryParty>
                  <xsl:if test="en:Delivery/en:RecipientName">
                    <cac:PartyName>
                      <xsl:for-each select="en:Delivery/en:RecipientName">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                    </cac:PartyName>
                  </xsl:if>
                </cac:DeliveryParty>
              </xsl:if>
            </cac:Delivery>
          </xsl:if>
          <xsl:call-template name="to-ubl-payment-means">
            <xsl:with-param name="root" select="'Invoice'"/>
          </xsl:call-template>
          <xsl:if test="en:PaymentTerms">
            <cac:PaymentTerms>
              <xsl:for-each select="en:PaymentTerms">
                <cbc:Note>
                  <xsl:value-of select="."/>
                </cbc:Note>
              </xsl:for-each>
            </cac:PaymentTerms>
          </xsl:if>
          <xsl:for-each select="en:DocumentAllowance">
            <cac:AllowanceCharge>
              <cbc:ChargeIndicator>false</cbc:ChargeIndicator>
              <xsl:for-each select="en:ReasonCode">
                <cbc:AllowanceChargeReasonCode>
                  <xsl:value-of select="."/>
                </cbc:AllowanceChargeReasonCode>
              </xsl:for-each>
              <xsl:for-each select="en:Reason">
                <cbc:AllowanceChargeReason>
                  <xsl:value-of select="."/>
                </cbc:AllowanceChargeReason>
              </xsl:for-each>
              <xsl:for-each select="en:Percentage">
                <cbc:MultiplierFactorNumeric>
                  <xsl:value-of select="."/>
                </cbc:MultiplierFactorNumeric>
              </xsl:for-each>
              <xsl:for-each select="en:Amount">
                <cbc:Amount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:Amount>
              </xsl:for-each>
              <xsl:for-each select="en:BaseAmount">
                <cbc:BaseAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:BaseAmount>
              </xsl:for-each>
              <xsl:if test="en:VATCategoryCode or en:VATRate">
                <cac:TaxCategory>
                  <xsl:for-each select="en:VATCategoryCode">
                    <cbc:ID>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                  <xsl:for-each select="en:VATRate">
                    <cbc:Percent>
                      <xsl:value-of select="."/>
                    </cbc:Percent>
                  </xsl:for-each>
                  <cac:TaxScheme>
                    <cbc:ID>VAT</cbc:ID>
                  </cac:TaxScheme>
                </cac:TaxCategory>
              </xsl:if>
            </cac:AllowanceCharge>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentCharge">
            <cac:AllowanceCharge>
              <cbc:ChargeIndicator>true</cbc:ChargeIndicator>
              <xsl:for-each select="en:ReasonCode">
                <cbc:AllowanceChargeReasonCode>
                  <xsl:value-of select="."/>
                </cbc:AllowanceChargeReasonCode>
              </xsl:for-each>
              <xsl:for-each select="en:Reason">
                <cbc:AllowanceChargeReason>
                  <xsl:value-of select="."/>
                </cbc:AllowanceChargeReason>
              </xsl:for-each>
              <xsl:for-each select="en:Percentage">
                <cbc:MultiplierFactorNumeric>
                  <xsl:value-of select="."/>
                </cbc:MultiplierFactorNumeric>
              </xsl:for-each>
              <xsl:for-each select="en:Amount">
                <cbc:Amount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:Amount>
              </xsl:for-each>
              <xsl:for-each select="en:BaseAmount">
                <cbc:BaseAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:BaseAmount>
              </xsl:for-each>
              <xsl:if test="en:VATCategoryCode or en:VATRate">
                <cac:TaxCategory>
                  <xsl:for-each select="en:VATCategoryCode">
                    <cbc:ID>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                  <xsl:for-each select="en:VATRate">
                    <cbc:Percent>
                      <xsl:value-of select="."/>
                    </cbc:Percent>
                  </xsl:for-each>
                  <cac:TaxScheme>
                    <cbc:ID>VAT</cbc:ID>
                  </cac:TaxScheme>
                </cac:TaxCategory>
              </xsl:if>
            </cac:AllowanceCharge>
          </xsl:for-each>
          <xsl:if test="en:DocumentTotals/en:VATTotal or en:VATBreakdown">
            <cac:TaxTotal>
              <xsl:for-each select="en:DocumentTotals/en:VATTotal">
                <cbc:TaxAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:TaxAmount>
              </xsl:for-each>
              <xsl:for-each select="en:VATBreakdown">
                <cac:TaxSubtotal>
                  <xsl:for-each select="en:TaxableAmount">
                    <cbc:TaxableAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:TaxableAmount>
                  </xsl:for-each>
                  <xsl:for-each select="en:VATAmount">
                    <cbc:TaxAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:TaxAmount>
                  </xsl:for-each>
                  <xsl:if test="en:VATCategoryCode or en:VATRate or en:ExemptionReason or en:ExemptionReasonCode">
                    <cac:TaxCategory>
                      <xsl:for-each select="en:VATCategoryCode">
                        <cbc:ID>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                      <xsl:for-each select="en:VATRate">
                        <cbc:Percent>
                          <xsl:value-of select="."/>
                        </cbc:Percent>
                      </xsl:for-each>
                      <xsl:for-each select="en:ExemptionReasonCode">
                        <cbc:TaxExemptionReasonCode>
                          <xsl:value-of select="."/>
                        </cbc:TaxExemptionReasonCode>
                      </xsl:for-each>
                      <xsl:for-each select="en:ExemptionReason">
                        <cbc:TaxExemptionReason>
                          <xsl:value-of select="."/>
                        </cbc:TaxExemptionReason>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>VAT</cbc:ID>
                      </cac:TaxScheme>
                    </cac:TaxCategory>
                  </xsl:if>
                </cac:TaxSubtotal>
              </xsl:for-each>
            </cac:TaxTotal>
          </xsl:if>
          <xsl:if test="en:DocumentTotals/en:VATTotalInAccountingCurrency">
            <cac:TaxTotal>
              <xsl:for-each select="en:DocumentTotals/en:VATTotalInAccountingCurrency">
                <cbc:TaxAmount>
                  <xsl:attribute name="currencyID" select="/*/en:TaxCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:TaxAmount>
              </xsl:for-each>
            </cac:TaxTotal>
          </xsl:if>
          <xsl:if test="en:DocumentTotals/en:LineNetTotal or en:DocumentTotals/en:AllowanceTotal or en:DocumentTotals/en:ChargeTotal or en:DocumentTotals/en:TotalWithoutVAT or en:DocumentTotals/en:TotalWithVAT or en:DocumentTotals/en:PaidAmount or en:DocumentTotals/en:RoundingAmount or en:DocumentTotals/en:AmountDue">
            <cac:LegalMonetaryTotal>
              <xsl:for-each select="en:DocumentTotals/en:LineNetTotal">
                <cbc:LineExtensionAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:LineExtensionAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:TotalWithoutVAT">
                <cbc:TaxExclusiveAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:TaxExclusiveAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:TotalWithVAT">
                <cbc:TaxInclusiveAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:TaxInclusiveAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:AllowanceTotal">
                <cbc:AllowanceTotalAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:AllowanceTotalAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:ChargeTotal">
                <cbc:ChargeTotalAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:ChargeTotalAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:PaidAmount">
                <cbc:PrepaidAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:PrepaidAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:RoundingAmount">
                <cbc:PayableRoundingAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:PayableRoundingAmount>
              </xsl:for-each>
              <xsl:for-each select="en:DocumentTotals/en:AmountDue">
                <cbc:PayableAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:PayableAmount>
              </xsl:for-each>
            </cac:LegalMonetaryTotal>
          </xsl:if>
          <xsl:for-each select="en:Line">
            <cac:InvoiceLine>
              <xsl:for-each select="en:LineIdentifier">
                <cbc:ID>
                  <xsl:value-of select="."/>
                </cbc:ID>
              </xsl:for-each>
              <xsl:for-each select="en:Note">
                <cbc:Note>
                  <xsl:value-of select="."/>
                </cbc:Note>
              </xsl:for-each>
              <xsl:if test="en:Quantity or en:UnitCode">
                <cbc:InvoicedQuantity>
                  <xsl:for-each select="en:UnitCode">
                    <xsl:attribute name="unitCode" select="."/>
                  </xsl:for-each>
                  <xsl:for-each select="en:Quantity">
                    <xsl:value-of select="."/>
                  </xsl:for-each>
                </cbc:InvoicedQuantity>
              </xsl:if>
              <xsl:for-each select="en:NetAmount">
                <cbc:LineExtensionAmount>
                  <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                  <xsl:value-of select="."/>
                </cbc:LineExtensionAmount>
              </xsl:for-each>
              <xsl:for-each select="en:BuyerAccountingReference">
                <cbc:AccountingCost>
                  <xsl:value-of select="."/>
                </cbc:AccountingCost>
              </xsl:for-each>
              <xsl:if test="en:BillingPeriod or en:BillingPeriod/en:StartDate or en:BillingPeriod/en:EndDate">
                <cac:InvoicePeriod>
                  <xsl:for-each select="en:BillingPeriod/en:StartDate">
                    <cbc:StartDate>
                      <xsl:value-of select="."/>
                    </cbc:StartDate>
                  </xsl:for-each>
                  <xsl:for-each select="en:BillingPeriod/en:EndDate">
                    <cbc:EndDate>
                      <xsl:value-of select="."/>
                    </cbc:EndDate>
                  </xsl:for-each>
                </cac:InvoicePeriod>
              </xsl:if>
              <xsl:if test="en:PurchaseOrderLineReference">
                <cac:OrderLineReference>
                  <xsl:for-each select="en:PurchaseOrderLineReference">
                    <cbc:LineID>
                      <xsl:value-of select="."/>
                    </cbc:LineID>
                  </xsl:for-each>
                </cac:OrderLineReference>
              </xsl:if>
              <xsl:if test="en:ObjectIdentifier">
                <cac:DocumentReference>
                  <xsl:for-each select="en:ObjectIdentifier">
                    <cbc:ID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </cbc:ID>
                  </xsl:for-each>
                  <cbc:DocumentTypeCode>130</cbc:DocumentTypeCode>
                </cac:DocumentReference>
              </xsl:if>
              <xsl:for-each select="en:Allowance">
                <cac:AllowanceCharge>
                  <cbc:ChargeIndicator>false</cbc:ChargeIndicator>
                  <xsl:for-each select="en:ReasonCode">
                    <cbc:AllowanceChargeReasonCode>
                      <xsl:value-of select="."/>
                    </cbc:AllowanceChargeReasonCode>
                  </xsl:for-each>
                  <xsl:for-each select="en:Reason">
                    <cbc:AllowanceChargeReason>
                      <xsl:value-of select="."/>
                    </cbc:AllowanceChargeReason>
                  </xsl:for-each>
                  <xsl:for-each select="en:Percentage">
                    <cbc:MultiplierFactorNumeric>
                      <xsl:value-of select="."/>
                    </cbc:MultiplierFactorNumeric>
                  </xsl:for-each>
                  <xsl:for-each select="en:Amount">
                    <cbc:Amount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:Amount>
                  </xsl:for-each>
                  <xsl:for-each select="en:BaseAmount">
                    <cbc:BaseAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:BaseAmount>
                  </xsl:for-each>
                </cac:AllowanceCharge>
              </xsl:for-each>
              <xsl:for-each select="en:Charge">
                <cac:AllowanceCharge>
                  <cbc:ChargeIndicator>true</cbc:ChargeIndicator>
                  <xsl:for-each select="en:ReasonCode">
                    <cbc:AllowanceChargeReasonCode>
                      <xsl:value-of select="."/>
                    </cbc:AllowanceChargeReasonCode>
                  </xsl:for-each>
                  <xsl:for-each select="en:Reason">
                    <cbc:AllowanceChargeReason>
                      <xsl:value-of select="."/>
                    </cbc:AllowanceChargeReason>
                  </xsl:for-each>
                  <xsl:for-each select="en:Percentage">
                    <cbc:MultiplierFactorNumeric>
                      <xsl:value-of select="."/>
                    </cbc:MultiplierFactorNumeric>
                  </xsl:for-each>
                  <xsl:for-each select="en:Amount">
                    <cbc:Amount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:Amount>
                  </xsl:for-each>
                  <xsl:for-each select="en:BaseAmount">
                    <cbc:BaseAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:BaseAmount>
                  </xsl:for-each>
                </cac:AllowanceCharge>
              </xsl:for-each>
              <xsl:if test="en:VATInformation/en:VATCategoryCode or en:VATInformation/en:VATRate or en:ItemInformation/en:Name or en:ItemInformation/en:Description or en:ItemInformation/en:SellerIdentifier or en:ItemInformation/en:BuyerIdentifier or en:ItemInformation/en:StandardIdentifier or en:ItemInformation/en:ClassificationIdentifier or en:ItemInformation/en:OriginCountryCode or en:ItemInformation/en:Attribute">
                <cac:Item>
                  <xsl:for-each select="en:ItemInformation/en:Description">
                    <cbc:Description>
                      <xsl:value-of select="."/>
                    </cbc:Description>
                  </xsl:for-each>
                  <xsl:for-each select="en:ItemInformation/en:Name">
                    <cbc:Name>
                      <xsl:value-of select="."/>
                    </cbc:Name>
                  </xsl:for-each>
                  <xsl:if test="en:ItemInformation/en:BuyerIdentifier">
                    <cac:BuyersItemIdentification>
                      <xsl:for-each select="en:ItemInformation/en:BuyerIdentifier">
                        <cbc:ID>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:BuyersItemIdentification>
                  </xsl:if>
                  <xsl:if test="en:ItemInformation/en:SellerIdentifier">
                    <cac:SellersItemIdentification>
                      <xsl:for-each select="en:ItemInformation/en:SellerIdentifier">
                        <cbc:ID>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:SellersItemIdentification>
                  </xsl:if>
                  <xsl:if test="en:ItemInformation/en:StandardIdentifier">
                    <cac:StandardItemIdentification>
                      <xsl:for-each select="en:ItemInformation/en:StandardIdentifier">
                        <cbc:ID>
                          <xsl:copy-of select="@schemeID"/>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                    </cac:StandardItemIdentification>
                  </xsl:if>
                  <xsl:if test="en:ItemInformation/en:OriginCountryCode">
                    <cac:OriginCountry>
                      <xsl:for-each select="en:ItemInformation/en:OriginCountryCode">
                        <cbc:IdentificationCode>
                          <xsl:value-of select="."/>
                        </cbc:IdentificationCode>
                      </xsl:for-each>
                    </cac:OriginCountry>
                  </xsl:if>
                  <xsl:for-each select="en:ItemInformation/en:ClassificationIdentifier">
                    <cac:CommodityClassification>
                      <xsl:for-each select=".">
                        <cbc:ItemClassificationCode>
                          <xsl:for-each select="@schemeID">
                            <xsl:attribute name="listID" select="."/>
                          </xsl:for-each>
                          <xsl:for-each select="@schemeVersionID">
                            <xsl:attribute name="listVersionID" select="."/>
                          </xsl:for-each>
                          <xsl:value-of select="."/>
                        </cbc:ItemClassificationCode>
                      </xsl:for-each>
                    </cac:CommodityClassification>
                  </xsl:for-each>
                  <xsl:if test="en:VATInformation/en:VATCategoryCode or en:VATInformation/en:VATRate">
                    <cac:ClassifiedTaxCategory>
                      <xsl:for-each select="en:VATInformation/en:VATCategoryCode">
                        <cbc:ID>
                          <xsl:value-of select="."/>
                        </cbc:ID>
                      </xsl:for-each>
                      <xsl:for-each select="en:VATInformation/en:VATRate">
                        <cbc:Percent>
                          <xsl:value-of select="."/>
                        </cbc:Percent>
                      </xsl:for-each>
                      <cac:TaxScheme>
                        <cbc:ID>VAT</cbc:ID>
                      </cac:TaxScheme>
                    </cac:ClassifiedTaxCategory>
                  </xsl:if>
                  <xsl:for-each select="en:ItemInformation/en:Attribute">
                    <cac:AdditionalItemProperty>
                      <xsl:for-each select="en:Name">
                        <cbc:Name>
                          <xsl:value-of select="."/>
                        </cbc:Name>
                      </xsl:for-each>
                      <xsl:for-each select="en:Value">
                        <cbc:Value>
                          <xsl:value-of select="."/>
                        </cbc:Value>
                      </xsl:for-each>
                    </cac:AdditionalItemProperty>
                  </xsl:for-each>
                </cac:Item>
              </xsl:if>
              <xsl:if test="en:PriceDetails/en:NetPrice or en:PriceDetails/en:PriceDiscount or en:PriceDetails/en:GrossPrice or en:PriceDetails/en:BaseQuantity or en:PriceDetails/en:BaseQuantityUnitCode">
                <cac:Price>
                  <xsl:for-each select="en:PriceDetails/en:NetPrice">
                    <cbc:PriceAmount>
                      <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                      <xsl:value-of select="."/>
                    </cbc:PriceAmount>
                  </xsl:for-each>
                  <xsl:if test="en:PriceDetails/en:BaseQuantity or en:PriceDetails/en:BaseQuantityUnitCode">
                    <cbc:BaseQuantity>
                      <xsl:for-each select="en:PriceDetails/en:BaseQuantityUnitCode">
                        <xsl:attribute name="unitCode" select="."/>
                      </xsl:for-each>
                      <xsl:for-each select="en:PriceDetails/en:BaseQuantity">
                        <xsl:value-of select="."/>
                      </xsl:for-each>
                    </cbc:BaseQuantity>
                  </xsl:if>
                  <xsl:if test="en:PriceDetails/en:PriceDiscount or en:PriceDetails/en:GrossPrice">
                    <cac:AllowanceCharge>
                      <cbc:ChargeIndicator>false</cbc:ChargeIndicator>
                      <xsl:for-each select="en:PriceDetails/en:PriceDiscount">
                        <cbc:Amount>
                          <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                          <xsl:value-of select="."/>
                        </cbc:Amount>
                      </xsl:for-each>
                      <xsl:if test="not(en:PriceDetails/en:PriceDiscount) and (en:PriceDetails/en:GrossPrice)">
                        <cbc:Amount>
                          <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                          <xsl:value-of select="'0.00'"/>
                        </cbc:Amount>
                      </xsl:if>
                      <xsl:for-each select="en:PriceDetails/en:GrossPrice">
                        <cbc:BaseAmount>
                          <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                          <xsl:value-of select="."/>
                        </cbc:BaseAmount>
                      </xsl:for-each>
                    </cac:AllowanceCharge>
                  </xsl:if>
                </cac:Price>
              </xsl:if>
            </cac:InvoiceLine>
          </xsl:for-each>
        </xsl:element>
      </xsl:otherwise>
    </xsl:choose>
  </xsl:template>
</xsl:stylesheet>
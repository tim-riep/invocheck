<?xml version="1.0" encoding="UTF-8"?><!--
  Checks of UBL 2.1 Invoice and CreditNote documents before the mapping to BillingDocument. The result is an SVRL report.

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2" xmlns:cn="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2" xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:inv="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="2.0" exclude-result-prefixes="en inv cn cac cbc">
  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>
  <xsl:template match="/">
    <svrl:schematron-output xmlns:svrl="http://purl.oclc.org/dsdl/svrl" title="Checks of the UBL mapping">
      <xsl:for-each select="/inv:Invoice">
        <xsl:variable name="read" as="element()*">
          <xsl:sequence select="."/>
          <xsl:sequence select="cac:AccountingCustomerParty"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:Contact"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:ElectronicMail"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:Name"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:Telephone"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/cbc:ID"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyTaxScheme"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyTaxScheme/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:AddressLine"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:AddressLine/cbc:Line"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:Country"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:Country/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:AdditionalStreetName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CityName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CountrySubentity"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:PostalZone"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:StreetName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cbc:EndpointID"/>
          <xsl:sequence select="cac:AccountingSupplierParty"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:Contact"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:ElectronicMail"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Name"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Telephone"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/cbc:ID[not(@schemeID = 'SEPA')]"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyLegalForm"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cac:TaxScheme"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cac:TaxScheme/cbc:ID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme/cbc:ID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:AddressLine"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:AddressLine/cbc:Line"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:Country"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:Country/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:AdditionalStreetName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CityName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CountrySubentity"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:PostalZone"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:StreetName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cbc:EndpointID"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']/cbc:DocumentTypeCode"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']/cbc:ID"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cac:Attachment"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cac:Attachment/cac:ExternalReference"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cac:Attachment/cac:ExternalReference/cbc:URI"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cac:Attachment/cbc:EmbeddedDocumentBinaryObject"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cbc:DocumentDescription"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cbc:DocumentTypeCode"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:Percent"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:AllowanceChargeReason"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:AllowanceChargeReasonCode"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:Amount"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:MultiplierFactorNumeric"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:Percent"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:AllowanceChargeReason"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:AllowanceChargeReasonCode"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:Amount"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:MultiplierFactorNumeric"/>
          <xsl:sequence select="cac:BillingReference"/>
          <xsl:sequence select="cac:BillingReference/cac:InvoiceDocumentReference"/>
          <xsl:sequence select="cac:BillingReference/cac:InvoiceDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:BillingReference/cac:InvoiceDocumentReference/cbc:IssueDate"/>
          <xsl:sequence select="cac:ContractDocumentReference"/>
          <xsl:sequence select="cac:ContractDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:Delivery"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:AddressLine"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:AddressLine/cbc:Line"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:Country"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:Country/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:AdditionalStreetName"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CityName"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CountrySubentity"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:PostalZone"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:StreetName"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cbc:ID"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryParty"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryParty/cac:PartyName"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryParty/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:Delivery/cbc:ActualDeliveryDate"/>
          <xsl:sequence select="cac:DespatchDocumentReference"/>
          <xsl:sequence select="cac:DespatchDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:InvoiceLine"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:AllowanceChargeReason"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:AllowanceChargeReasonCode"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:Amount"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:MultiplierFactorNumeric"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:AllowanceChargeReason"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:AllowanceChargeReasonCode"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:Amount"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:MultiplierFactorNumeric"/>
          <xsl:sequence select="cac:InvoiceLine/cac:DocumentReference[cbc:DocumentTypeCode = '130']"/>
          <xsl:sequence select="cac:InvoiceLine/cac:DocumentReference[cbc:DocumentTypeCode = '130']/cbc:DocumentTypeCode"/>
          <xsl:sequence select="cac:InvoiceLine/cac:DocumentReference[cbc:DocumentTypeCode = '130']/cbc:ID"/>
          <xsl:sequence select="cac:InvoiceLine/cac:InvoicePeriod"/>
          <xsl:sequence select="cac:InvoiceLine/cac:InvoicePeriod/cbc:EndDate"/>
          <xsl:sequence select="cac:InvoiceLine/cac:InvoicePeriod/cbc:StartDate"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:AdditionalItemProperty"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:AdditionalItemProperty/cbc:Name"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:AdditionalItemProperty/cbc:Value"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:BuyersItemIdentification"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:BuyersItemIdentification/cbc:ID"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:ClassifiedTaxCategory"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:ClassifiedTaxCategory/cbc:ID"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:ClassifiedTaxCategory/cbc:Percent"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:CommodityClassification"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:CommodityClassification/cbc:ItemClassificationCode"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:OriginCountry"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:OriginCountry/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:SellersItemIdentification"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:SellersItemIdentification/cbc:ID"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:StandardItemIdentification"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:StandardItemIdentification/cbc:ID"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cbc:Description"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cbc:Name"/>
          <xsl:sequence select="cac:InvoiceLine/cac:OrderLineReference"/>
          <xsl:sequence select="cac:InvoiceLine/cac:OrderLineReference/cbc:LineID"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cac:AllowanceCharge[cbc:ChargeIndicator = 'false']"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cac:AllowanceCharge[cbc:ChargeIndicator = 'false']/cbc:Amount"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:Amount[number(.) != 0]"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cbc:BaseQuantity"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cbc:PriceAmount"/>
          <xsl:sequence select="cac:InvoiceLine/cbc:AccountingCost"/>
          <xsl:sequence select="cac:InvoiceLine/cbc:ID"/>
          <xsl:sequence select="cac:InvoiceLine/cbc:InvoicedQuantity"/>
          <xsl:sequence select="cac:InvoiceLine/cbc:LineExtensionAmount"/>
          <xsl:sequence select="cac:InvoiceLine/cbc:Note"/>
          <xsl:sequence select="cac:InvoicePeriod"/>
          <xsl:sequence select="cac:InvoicePeriod/cbc:DescriptionCode"/>
          <xsl:sequence select="cac:InvoicePeriod/cbc:EndDate"/>
          <xsl:sequence select="cac:InvoicePeriod/cbc:StartDate"/>
          <xsl:sequence select="cac:LegalMonetaryTotal"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:AllowanceTotalAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:ChargeTotalAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:LineExtensionAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:PayableAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:PayableRoundingAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:PrepaidAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:TaxInclusiveAmount"/>
          <xsl:sequence select="cac:OrderReference"/>
          <xsl:sequence select="cac:OrderReference/cbc:ID"/>
          <xsl:sequence select="cac:OrderReference/cbc:ID[normalize-space(.) != '']"/>
          <xsl:sequence select="cac:OrderReference/cbc:SalesOrderID"/>
          <xsl:sequence select="cac:OriginatorDocumentReference"/>
          <xsl:sequence select="cac:OriginatorDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:PayeeParty"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyIdentification"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyIdentification/cbc:ID[not(@schemeID = 'SEPA')]"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyLegalEntity"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyLegalEntity/cbc:CompanyID"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyName"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:PaymentMeans"/>
          <xsl:sequence select="cac:PaymentMeans/cac:CardAccount"/>
          <xsl:sequence select="cac:PaymentMeans/cac:CardAccount/cbc:HolderName"/>
          <xsl:sequence select="cac:PaymentMeans/cac:CardAccount/cbc:PrimaryAccountNumberID"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount/cac:FinancialInstitutionBranch"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount/cac:FinancialInstitutionBranch/cbc:ID"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:ID"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:Name"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PaymentMandate"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PaymentMandate/cac:PayerFinancialAccount"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PaymentMandate/cac:PayerFinancialAccount/cbc:ID"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PaymentMandate/cbc:ID"/>
          <xsl:sequence select="cac:PaymentMeans/cbc:PaymentID"/>
          <xsl:sequence select="cac:PaymentMeans/cbc:PaymentMeansCode"/>
          <xsl:sequence select="cac:PaymentTerms"/>
          <xsl:sequence select="cac:PaymentTerms/cbc:Note"/>
          <xsl:sequence select="cac:ProjectReference"/>
          <xsl:sequence select="cac:ProjectReference/cbc:ID"/>
          <xsl:sequence select="cac:ReceiptDocumentReference"/>
          <xsl:sequence select="cac:ReceiptDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:TaxRepresentativeParty"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyName"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyTaxScheme"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyTaxScheme/cbc:CompanyID"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:AddressLine"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:AddressLine/cbc:Line"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:Country"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:Country/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:AdditionalStreetName"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:CityName"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:CountrySubentity"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:PostalZone"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:StreetName"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/cbc:ID"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/cbc:Percent"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReason"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReasonCode"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cbc:TaxAmount"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cbc:TaxableAmount"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cbc:TaxAmount"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]/cbc:TaxAmount"/>
          <xsl:sequence select="cbc:AccountingCost"/>
          <xsl:sequence select="cbc:BuyerReference"/>
          <xsl:sequence select="cbc:CustomizationID"/>
          <xsl:sequence select="cbc:DocumentCurrencyCode"/>
          <xsl:sequence select="cbc:DueDate"/>
          <xsl:sequence select="cbc:ID"/>
          <xsl:sequence select="cbc:InvoiceTypeCode"/>
          <xsl:sequence select="cbc:IssueDate"/>
          <xsl:sequence select="cbc:Note"/>
          <xsl:sequence select="cbc:ProfileID"/>
          <xsl:sequence select="cbc:TaxCurrencyCode"/>
          <xsl:sequence select="cbc:TaxPointDate"/>
          <xsl:sequence select="/*/cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/cbc:ID[@schemeID = 'SEPA'] | /*/cac:PayeeParty/cac:PartyIdentification/cbc:ID[@schemeID = 'SEPA']"/>
        </xsl:variable>
        <xsl:variable name="required" as="element()*">
          <xsl:sequence select="(cbc:ID | cbc:IssueDate | cac:AccountingSupplierParty | cac:AccountingCustomerParty | cac:LegalMonetaryTotal | cac:InvoiceLine)"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyTaxScheme/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:AddressLine/(cbc:Line)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:AddressLine/(cbc:Line)"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']/(cbc:ID)"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/(cbc:ID)"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:BillingReference/cac:InvoiceDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:ContractDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:AddressLine/(cbc:Line)"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryParty/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:DespatchDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:InvoiceLine/(cbc:ID | cbc:LineExtensionAmount | cac:Item)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:DocumentReference[cbc:DocumentTypeCode = '130']/(cbc:ID)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:AdditionalItemProperty/(cbc:Name)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:BuyersItemIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:ClassifiedTaxCategory/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:SellersItemIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Item/cac:StandardItemIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:OrderLineReference/(cbc:LineID)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/(cbc:PriceAmount)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cac:AllowanceCharge[cbc:ChargeIndicator = 'false']/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:InvoiceLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/(cbc:PayableAmount)"/>
          <xsl:sequence select="cac:OrderReference/(cbc:ID)"/>
          <xsl:sequence select="cac:OriginatorDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:PaymentMeans/(cbc:PaymentMeansCode)"/>
          <xsl:sequence select="cac:PaymentMeans/cac:CardAccount/(cbc:PrimaryAccountNumberID | cbc:NetworkID)"/>
          <xsl:sequence select="cac:ProjectReference/(cbc:ID)"/>
          <xsl:sequence select="cac:ReceiptDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyTaxScheme/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:AddressLine/(cbc:Line)"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/(cbc:TaxAmount)"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/(cbc:TaxAmount | cac:TaxCategory)"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]/(cbc:TaxAmount)"/>
        </xsl:variable>
        <xsl:for-each select="$read/* except ($read | $required)">
          <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
            <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
            <svrl:text xml:lang="en">
              <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
            </svrl:text>
            <svrl:text xml:lang="de">
              <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
            </svrl:text>
          </svrl:failed-assert>
        </xsl:for-each>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:ElectronicMail/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:Telephone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyTaxScheme/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:AddressLine/cbc:Line/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:Country/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:AdditionalStreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CountrySubentity/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:PostalZone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:StreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingCustomerParty/cac:Party/cbc:EndpointID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:ElectronicMail/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Telephone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyLegalForm/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme/cac:TaxScheme/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:AddressLine/cbc:Line/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:Country/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:AdditionalStreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CountrySubentity/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:PostalZone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:StreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AccountingSupplierParty/cac:Party/cbc:EndpointID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AdditionalDocumentReference/cac:Attachment/cac:ExternalReference/cbc:URI/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AdditionalDocumentReference/cac:Attachment/cbc:EmbeddedDocumentBinaryObject/@*[not(namespace-uri() = '' and local-name() = ('filename', 'mimeCode'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AdditionalDocumentReference/cbc:DocumentDescription/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AdditionalDocumentReference/cbc:DocumentTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AdditionalDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cac:TaxCategory/cac:TaxScheme/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cac:TaxCategory/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cac:TaxCategory/cbc:Percent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cbc:AllowanceChargeReason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cbc:AllowanceChargeReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cbc:Amount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cbc:BaseAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cbc:ChargeIndicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:AllowanceCharge/cbc:MultiplierFactorNumeric/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:BillingReference/cac:InvoiceDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:BillingReference/cac:InvoiceDocumentReference/cbc:IssueDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:ContractDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryLocation/cac:Address/cac:AddressLine/cbc:Line/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryLocation/cac:Address/cac:Country/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:AdditionalStreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CountrySubentity/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:PostalZone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:StreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryLocation/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cac:DeliveryParty/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:Delivery/cbc:ActualDeliveryDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:DespatchDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:AllowanceCharge/cbc:AllowanceChargeReason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:AllowanceCharge/cbc:AllowanceChargeReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:AllowanceCharge/cbc:Amount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:AllowanceCharge/cbc:BaseAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:AllowanceCharge/cbc:ChargeIndicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:AllowanceCharge/cbc:MultiplierFactorNumeric/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:DocumentReference/cbc:DocumentTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:DocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:InvoicePeriod/cbc:EndDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:InvoicePeriod/cbc:StartDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:AdditionalItemProperty/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:AdditionalItemProperty/cbc:Value/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:BuyersItemIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:ClassifiedTaxCategory/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:ClassifiedTaxCategory/cbc:Percent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:CommodityClassification/cbc:ItemClassificationCode/@*[not(namespace-uri() = '' and local-name() = ('listID', 'listVersionID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:OriginCountry/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:SellersItemIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cac:StandardItemIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cbc:Description/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Item/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:OrderLineReference/cbc:LineID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Price/cac:AllowanceCharge/cbc:Amount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Price/cac:AllowanceCharge/cbc:BaseAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Price/cac:AllowanceCharge/cbc:ChargeIndicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Price/cbc:BaseQuantity/@*[not(namespace-uri() = '' and local-name() = ('unitCode'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cac:Price/cbc:PriceAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cbc:AccountingCost/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cbc:InvoicedQuantity/@*[not(namespace-uri() = '' and local-name() = ('unitCode'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cbc:LineExtensionAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoiceLine/cbc:Note/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoicePeriod/cbc:DescriptionCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoicePeriod/cbc:EndDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:InvoicePeriod/cbc:StartDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:LegalMonetaryTotal/cbc:AllowanceTotalAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:LegalMonetaryTotal/cbc:ChargeTotalAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:LegalMonetaryTotal/cbc:LineExtensionAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:LegalMonetaryTotal/cbc:PayableAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:LegalMonetaryTotal/cbc:PayableRoundingAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:LegalMonetaryTotal/cbc:PrepaidAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:LegalMonetaryTotal/cbc:TaxInclusiveAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:OrderReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:OrderReference/cbc:SalesOrderID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:OriginatorDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PayeeParty/cac:PartyIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PayeeParty/cac:PartyLegalEntity/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PayeeParty/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cac:CardAccount/cbc:HolderName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cac:CardAccount/cbc:PrimaryAccountNumberID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cac:PayeeFinancialAccount/cac:FinancialInstitutionBranch/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cac:PaymentMandate/cac:PayerFinancialAccount/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cac:PaymentMandate/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cbc:PaymentID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentMeans/cbc:PaymentMeansCode/@*[not(namespace-uri() = '' and local-name() = ('name'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:PaymentTerms/cbc:Note/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:ProjectReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:ReceiptDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PartyTaxScheme/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PostalAddress/cac:AddressLine/cbc:Line/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PostalAddress/cac:Country/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:AdditionalStreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:CountrySubentity/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:PostalZone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:StreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:Percent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxTotal/cac:TaxSubtotal/cbc:TaxAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxTotal/cac:TaxSubtotal/cbc:TaxableAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cac:TaxTotal/cbc:TaxAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:AccountingCost/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:BuyerReference/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:CustomizationID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:DocumentCurrencyCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:DueDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:InvoiceTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:IssueDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:Note/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:ProfileID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:TaxCurrencyCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice/cbc:TaxPointDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote">
        <xsl:variable name="read" as="element()*">
          <xsl:sequence select="."/>
          <xsl:sequence select="cac:AccountingCustomerParty"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:Contact"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:ElectronicMail"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:Name"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:Telephone"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/cbc:ID"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyTaxScheme"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyTaxScheme/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:AddressLine"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:AddressLine/cbc:Line"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:Country"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:Country/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:AdditionalStreetName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CityName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CountrySubentity"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:PostalZone"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:StreetName"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cbc:EndpointID"/>
          <xsl:sequence select="cac:AccountingSupplierParty"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:Contact"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:ElectronicMail"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Name"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Telephone"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/cbc:ID[not(@schemeID = 'SEPA')]"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyLegalForm"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cac:TaxScheme"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cac:TaxScheme/cbc:ID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme/cbc:ID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/cbc:CompanyID"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:AddressLine"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:AddressLine/cbc:Line"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:Country"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:Country/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:AdditionalStreetName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CityName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CountrySubentity"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:PostalZone"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:StreetName"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cbc:EndpointID"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']/cbc:DocumentTypeCode"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']/cbc:ID"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']/cbc:DocumentTypeCode"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']/cbc:ID"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cac:Attachment"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cac:Attachment/cac:ExternalReference"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cac:Attachment/cac:ExternalReference/cbc:URI"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cac:Attachment/cbc:EmbeddedDocumentBinaryObject"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cbc:DocumentDescription"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cbc:DocumentTypeCode"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:Percent"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:AllowanceChargeReason"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:AllowanceChargeReasonCode"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:Amount"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:MultiplierFactorNumeric"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cac:TaxScheme/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:ID"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/cbc:Percent"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:AllowanceChargeReason"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:AllowanceChargeReasonCode"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:Amount"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:MultiplierFactorNumeric"/>
          <xsl:sequence select="cac:BillingReference"/>
          <xsl:sequence select="cac:BillingReference/cac:InvoiceDocumentReference"/>
          <xsl:sequence select="cac:BillingReference/cac:InvoiceDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:BillingReference/cac:InvoiceDocumentReference/cbc:IssueDate"/>
          <xsl:sequence select="cac:ContractDocumentReference"/>
          <xsl:sequence select="cac:ContractDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:CreditNoteLine"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:AllowanceChargeReason"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:AllowanceChargeReasonCode"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:Amount"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:MultiplierFactorNumeric"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:AllowanceChargeReason"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:AllowanceChargeReasonCode"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:Amount"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cbc:MultiplierFactorNumeric"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:DocumentReference[cbc:DocumentTypeCode = '130']"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:DocumentReference[cbc:DocumentTypeCode = '130']/cbc:DocumentTypeCode"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:DocumentReference[cbc:DocumentTypeCode = '130']/cbc:ID"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:InvoicePeriod"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:InvoicePeriod/cbc:EndDate"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:InvoicePeriod/cbc:StartDate"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:AdditionalItemProperty"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:AdditionalItemProperty/cbc:Name"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:AdditionalItemProperty/cbc:Value"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:BuyersItemIdentification"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:BuyersItemIdentification/cbc:ID"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:ClassifiedTaxCategory"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:ClassifiedTaxCategory/cbc:ID"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:ClassifiedTaxCategory/cbc:Percent"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:CommodityClassification"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:CommodityClassification/cbc:ItemClassificationCode"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:OriginCountry"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:OriginCountry/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:SellersItemIdentification"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:SellersItemIdentification/cbc:ID"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:StandardItemIdentification"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:StandardItemIdentification/cbc:ID"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cbc:Description"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cbc:Name"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:OrderLineReference"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:OrderLineReference/cbc:LineID"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cac:AllowanceCharge[cbc:ChargeIndicator = 'false']"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cac:AllowanceCharge[cbc:ChargeIndicator = 'false']/cbc:Amount"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:Amount[number(.) != 0]"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:BaseAmount"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cbc:ChargeIndicator"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cbc:BaseQuantity"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cbc:PriceAmount"/>
          <xsl:sequence select="cac:CreditNoteLine/cbc:AccountingCost"/>
          <xsl:sequence select="cac:CreditNoteLine/cbc:CreditedQuantity"/>
          <xsl:sequence select="cac:CreditNoteLine/cbc:ID"/>
          <xsl:sequence select="cac:CreditNoteLine/cbc:LineExtensionAmount"/>
          <xsl:sequence select="cac:CreditNoteLine/cbc:Note"/>
          <xsl:sequence select="cac:Delivery"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:AddressLine"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:AddressLine/cbc:Line"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:Country"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:Country/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:AdditionalStreetName"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CityName"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CountrySubentity"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:PostalZone"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:StreetName"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cbc:ID"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryParty"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryParty/cac:PartyName"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryParty/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:Delivery/cbc:ActualDeliveryDate"/>
          <xsl:sequence select="cac:DespatchDocumentReference"/>
          <xsl:sequence select="cac:DespatchDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:InvoicePeriod"/>
          <xsl:sequence select="cac:InvoicePeriod/cbc:DescriptionCode"/>
          <xsl:sequence select="cac:InvoicePeriod/cbc:EndDate"/>
          <xsl:sequence select="cac:InvoicePeriod/cbc:StartDate"/>
          <xsl:sequence select="cac:LegalMonetaryTotal"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:AllowanceTotalAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:ChargeTotalAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:LineExtensionAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:PayableAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:PayableRoundingAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:PrepaidAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/cbc:TaxInclusiveAmount"/>
          <xsl:sequence select="cac:OrderReference"/>
          <xsl:sequence select="cac:OrderReference/cbc:ID"/>
          <xsl:sequence select="cac:OrderReference/cbc:ID[normalize-space(.) != '']"/>
          <xsl:sequence select="cac:OrderReference/cbc:SalesOrderID"/>
          <xsl:sequence select="cac:OriginatorDocumentReference"/>
          <xsl:sequence select="cac:OriginatorDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:PayeeParty"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyIdentification"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyIdentification/cbc:ID[not(@schemeID = 'SEPA')]"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyLegalEntity"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyLegalEntity/cbc:CompanyID"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyName"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:PaymentMeans"/>
          <xsl:sequence select="cac:PaymentMeans/cac:CardAccount"/>
          <xsl:sequence select="cac:PaymentMeans/cac:CardAccount/cbc:HolderName"/>
          <xsl:sequence select="cac:PaymentMeans/cac:CardAccount/cbc:PrimaryAccountNumberID"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount/cac:FinancialInstitutionBranch"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount/cac:FinancialInstitutionBranch/cbc:ID"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:ID"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:Name"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PaymentMandate"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PaymentMandate/cac:PayerFinancialAccount"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PaymentMandate/cac:PayerFinancialAccount/cbc:ID"/>
          <xsl:sequence select="cac:PaymentMeans/cac:PaymentMandate/cbc:ID"/>
          <xsl:sequence select="cac:PaymentMeans/cbc:PaymentDueDate"/>
          <xsl:sequence select="cac:PaymentMeans/cbc:PaymentID"/>
          <xsl:sequence select="cac:PaymentMeans/cbc:PaymentMeansCode"/>
          <xsl:sequence select="cac:PaymentTerms"/>
          <xsl:sequence select="cac:PaymentTerms/cbc:Note"/>
          <xsl:sequence select="cac:ReceiptDocumentReference"/>
          <xsl:sequence select="cac:ReceiptDocumentReference/cbc:ID"/>
          <xsl:sequence select="cac:TaxRepresentativeParty"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyName"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyName/cbc:Name"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyTaxScheme"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyTaxScheme/cbc:CompanyID"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:AddressLine"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:AddressLine/cbc:Line"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:Country"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:Country/cbc:IdentificationCode"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:AdditionalStreetName"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:CityName"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:CountrySubentity"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:PostalZone"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cbc:StreetName"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/cbc:ID"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/cbc:Percent"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReason"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReasonCode"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cbc:TaxAmount"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cbc:TaxableAmount"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cbc:TaxAmount"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]/cbc:TaxAmount"/>
          <xsl:sequence select="cbc:AccountingCost"/>
          <xsl:sequence select="cbc:BuyerReference"/>
          <xsl:sequence select="cbc:CreditNoteTypeCode"/>
          <xsl:sequence select="cbc:CustomizationID"/>
          <xsl:sequence select="cbc:DocumentCurrencyCode"/>
          <xsl:sequence select="cbc:ID"/>
          <xsl:sequence select="cbc:IssueDate"/>
          <xsl:sequence select="cbc:Note"/>
          <xsl:sequence select="cbc:ProfileID"/>
          <xsl:sequence select="cbc:TaxCurrencyCode"/>
          <xsl:sequence select="cbc:TaxPointDate"/>
          <xsl:sequence select="/*/cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/cbc:ID[@schemeID = 'SEPA'] | /*/cac:PayeeParty/cac:PartyIdentification/cbc:ID[@schemeID = 'SEPA']"/>
        </xsl:variable>
        <xsl:variable name="required" as="element()*">
          <xsl:sequence select="(cbc:ID | cbc:IssueDate | cac:AccountingSupplierParty | cac:AccountingCustomerParty | cac:LegalMonetaryTotal | cac:CreditNoteLine)"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PartyTaxScheme/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:AddressLine/(cbc:Line)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:AddressLine/(cbc:Line)"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '130']/(cbc:ID)"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']/(cbc:ID)"/>
          <xsl:sequence select="cac:AdditionalDocumentReference[not(cbc:DocumentTypeCode = '130') and not(cbc:DocumentTypeCode = '50' and parent::cn:CreditNote)]/(cbc:ID)"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/cac:TaxCategory[cac:TaxScheme/cbc:ID = 'VAT']/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:BillingReference/cac:InvoiceDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:ContractDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:CreditNoteLine/(cbc:ID)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('true', '1')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:DocumentReference[cbc:DocumentTypeCode = '130']/(cbc:ID)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:AdditionalItemProperty/(cbc:Name)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:BuyersItemIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:ClassifiedTaxCategory/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:SellersItemIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Item/cac:StandardItemIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:OrderLineReference/(cbc:LineID)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/(cbc:PriceAmount)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cac:AllowanceCharge[cbc:ChargeIndicator = 'false']/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:CreditNoteLine/cac:Price/cac:AllowanceCharge[normalize-space(cbc:ChargeIndicator) = ('false', '0')]/(cbc:ChargeIndicator | cbc:Amount)"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryLocation/cac:Address/cac:AddressLine/(cbc:Line)"/>
          <xsl:sequence select="cac:Delivery/cac:DeliveryParty/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:DespatchDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:LegalMonetaryTotal/(cbc:PayableAmount)"/>
          <xsl:sequence select="cac:OrderReference/(cbc:ID)"/>
          <xsl:sequence select="cac:OriginatorDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyIdentification/(cbc:ID)"/>
          <xsl:sequence select="cac:PayeeParty/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:PaymentMeans/(cbc:PaymentMeansCode)"/>
          <xsl:sequence select="cac:PaymentMeans/cac:CardAccount/(cbc:PrimaryAccountNumberID | cbc:NetworkID)"/>
          <xsl:sequence select="cac:ReceiptDocumentReference/(cbc:ID)"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyName/(cbc:Name)"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PartyTaxScheme/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:TaxRepresentativeParty/cac:PostalAddress/cac:AddressLine/(cbc:Line)"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/(cbc:TaxAmount)"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/(cbc:TaxAmount | cac:TaxCategory)"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cac:TaxSubtotal/cac:TaxCategory/(cac:TaxScheme)"/>
          <xsl:sequence select="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]/(cbc:TaxAmount)"/>
        </xsl:variable>
        <xsl:for-each select="$read/* except ($read | $required)">
          <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
            <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
            <svrl:text xml:lang="en">
              <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
            </svrl:text>
            <svrl:text xml:lang="de">
              <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
            </svrl:text>
          </svrl:failed-assert>
        </xsl:for-each>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:ElectronicMail/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:Contact/cbc:Telephone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PartyIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PartyTaxScheme/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:AddressLine/cbc:Line/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cac:Country/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:AdditionalStreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CountrySubentity/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:PostalZone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:StreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingCustomerParty/cac:Party/cbc:EndpointID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:ElectronicMail/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Telephone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:CompanyLegalForm/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme/cac:TaxScheme/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:AddressLine/cbc:Line/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cac:Country/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:AdditionalStreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CountrySubentity/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:PostalZone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:StreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AccountingSupplierParty/cac:Party/cbc:EndpointID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AdditionalDocumentReference/cac:Attachment/cac:ExternalReference/cbc:URI/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AdditionalDocumentReference/cac:Attachment/cbc:EmbeddedDocumentBinaryObject/@*[not(namespace-uri() = '' and local-name() = ('filename', 'mimeCode'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AdditionalDocumentReference/cbc:DocumentDescription/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AdditionalDocumentReference/cbc:DocumentTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AdditionalDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cac:TaxCategory/cac:TaxScheme/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cac:TaxCategory/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cac:TaxCategory/cbc:Percent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cbc:AllowanceChargeReason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cbc:AllowanceChargeReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cbc:Amount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cbc:BaseAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cbc:ChargeIndicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:AllowanceCharge/cbc:MultiplierFactorNumeric/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:BillingReference/cac:InvoiceDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:BillingReference/cac:InvoiceDocumentReference/cbc:IssueDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:ContractDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:AllowanceCharge/cbc:AllowanceChargeReason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:AllowanceCharge/cbc:AllowanceChargeReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:AllowanceCharge/cbc:Amount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:AllowanceCharge/cbc:BaseAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:AllowanceCharge/cbc:ChargeIndicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:AllowanceCharge/cbc:MultiplierFactorNumeric/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:DocumentReference/cbc:DocumentTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:DocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:InvoicePeriod/cbc:EndDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:InvoicePeriod/cbc:StartDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:AdditionalItemProperty/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:AdditionalItemProperty/cbc:Value/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:BuyersItemIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:ClassifiedTaxCategory/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:ClassifiedTaxCategory/cbc:Percent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:CommodityClassification/cbc:ItemClassificationCode/@*[not(namespace-uri() = '' and local-name() = ('listID', 'listVersionID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:OriginCountry/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:SellersItemIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cac:StandardItemIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cbc:Description/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Item/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:OrderLineReference/cbc:LineID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Price/cac:AllowanceCharge/cbc:Amount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Price/cac:AllowanceCharge/cbc:BaseAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Price/cac:AllowanceCharge/cbc:ChargeIndicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Price/cbc:BaseQuantity/@*[not(namespace-uri() = '' and local-name() = ('unitCode'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cac:Price/cbc:PriceAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cbc:AccountingCost/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cbc:CreditedQuantity/@*[not(namespace-uri() = '' and local-name() = ('unitCode'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cbc:LineExtensionAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:CreditNoteLine/cbc:Note/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryLocation/cac:Address/cac:AddressLine/cbc:Line/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryLocation/cac:Address/cac:Country/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:AdditionalStreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CountrySubentity/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:PostalZone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:StreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryLocation/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cac:DeliveryParty/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:Delivery/cbc:ActualDeliveryDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:DespatchDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:InvoicePeriod/cbc:DescriptionCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:InvoicePeriod/cbc:EndDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:InvoicePeriod/cbc:StartDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:LegalMonetaryTotal/cbc:AllowanceTotalAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:LegalMonetaryTotal/cbc:ChargeTotalAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:LegalMonetaryTotal/cbc:LineExtensionAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:LegalMonetaryTotal/cbc:PayableAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:LegalMonetaryTotal/cbc:PayableRoundingAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:LegalMonetaryTotal/cbc:PrepaidAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:LegalMonetaryTotal/cbc:TaxInclusiveAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:OrderReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:OrderReference/cbc:SalesOrderID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:OriginatorDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PayeeParty/cac:PartyIdentification/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PayeeParty/cac:PartyLegalEntity/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PayeeParty/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cac:CardAccount/cbc:HolderName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cac:CardAccount/cbc:PrimaryAccountNumberID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cac:PayeeFinancialAccount/cac:FinancialInstitutionBranch/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cac:PaymentMandate/cac:PayerFinancialAccount/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cac:PaymentMandate/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cbc:PaymentDueDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cbc:PaymentID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentMeans/cbc:PaymentMeansCode/@*[not(namespace-uri() = '' and local-name() = ('name'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:PaymentTerms/cbc:Note/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:ReceiptDocumentReference/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PartyName/cbc:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PartyTaxScheme/cbc:CompanyID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PostalAddress/cac:AddressLine/cbc:Line/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PostalAddress/cac:Country/cbc:IdentificationCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:AdditionalStreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:CountrySubentity/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:PostalZone/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxRepresentativeParty/cac:PostalAddress/cbc:StreetName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:Percent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:TaxExemptionReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxTotal/cac:TaxSubtotal/cbc:TaxAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxTotal/cac:TaxSubtotal/cbc:TaxableAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cac:TaxTotal/cbc:TaxAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:AccountingCost/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:BuyerReference/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:CreditNoteTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:CustomizationID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:DocumentCurrencyCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:IssueDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:Note/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:ProfileID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:TaxCurrencyCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/cn:CreditNote/cbc:TaxPointDate/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="UBL-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/inv:Invoice | /cn:CreditNote">
        <xsl:if test="not(count((cac:AccountingSupplierParty/cac:Party | cac:PayeeParty)/cac:PartyIdentification/cbc:ID[@schemeID = 'SEPA']) le 1)">
          <svrl:failed-assert id="UBL-MAP-1" location="/{name()}" test="count((cac:AccountingSupplierParty/cac:Party | cac:PayeeParty)/cac:PartyIdentification/cbc:ID[@schemeID = 'SEPA']) le 1">
            <svrl:text xml:lang="en">BT-90: at most one SEPA creditor identifier may be given, either for the seller or for the payee.</svrl:text>
            <svrl:text xml:lang="de">BT-90: Es darf höchstens eine SEPA-Gläubiger-ID angegeben sein, entweder beim Verkäufer oder beim Zahlungsempfänger.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(every $p in cac:PaymentMeans satisfies exists($p/cbc:PaymentMeansCode))">
          <svrl:failed-assert id="BR-49" location="/{name()}" test="every $p in cac:PaymentMeans satisfies exists($p/cbc:PaymentMeansCode)">
            <svrl:text xml:lang="en">The payment instructions (BG-16) have no payment means code (BT-81).</svrl:text>
            <svrl:text xml:lang="de">Die Zahlungsanweisungen (BG-16) haben keinen Code für die Zahlungsart (BT-81).</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(count(distinct-values(cac:PaymentMeans/cbc:PaymentMeansCode)) le 1)">
          <svrl:failed-assert id="UBL-MAP-2" location="/{name()}" test="count(distinct-values(cac:PaymentMeans/cbc:PaymentMeansCode)) le 1">
            <svrl:text xml:lang="en">BT-81: all payment means (cac:PaymentMeans) must have the same payment means code.</svrl:text>
            <svrl:text xml:lang="de">BT-81: Alle Zahlungsarten (cac:PaymentMeans) müssen denselben Zahlungsartcode haben.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(count(distinct-values(cac:PaymentMeans/cbc:PaymentMeansCode/@name)) le 1)">
          <svrl:failed-assert id="UBL-MAP-3" location="/{name()}" test="count(distinct-values(cac:PaymentMeans/cbc:PaymentMeansCode/@name)) le 1">
            <svrl:text xml:lang="en">BT-82: the payment means (cac:PaymentMeans) give different payment means texts.</svrl:text>
            <svrl:text xml:lang="de">BT-82: Die Zahlungsarten (cac:PaymentMeans) enthalten unterschiedliche Zahlungsarttexte.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(count(distinct-values(cac:PaymentMeans/cbc:PaymentID)) le 1)">
          <svrl:failed-assert id="UBL-MAP-4" location="/{name()}" test="count(distinct-values(cac:PaymentMeans/cbc:PaymentID)) le 1">
            <svrl:text xml:lang="en">BT-83: the payment means (cac:PaymentMeans) give different remittance information.</svrl:text>
            <svrl:text xml:lang="de">BT-83: Die Zahlungsarten (cac:PaymentMeans) enthalten unterschiedliche Verwendungszwecke.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(every $a in .//@currencyID satisfies ($a = /*/cbc:DocumentCurrencyCode or (exists($a/.. intersect /*/cac:TaxTotal/cbc:TaxAmount) and $a = /*/cbc:TaxCurrencyCode)))">
          <svrl:failed-assert id="UBL-MAP-5" location="/{name()}" test="every $a in .//@currencyID satisfies ($a = /*/cbc:DocumentCurrencyCode or (exists($a/.. intersect /*/cac:TaxTotal/cbc:TaxAmount) and $a = /*/cbc:TaxCurrencyCode))">
            <svrl:text xml:lang="en">An amount is given in a currency other than the document currency (BT-5). Only the VAT total in accounting currency (BT-111) may use the VAT accounting currency (BT-6).</svrl:text>
            <svrl:text xml:lang="de">Ein Betrag ist in einer anderen Währung als der Rechnungswährung (BT-5) angegeben. Nur die Umsatzsteuer in Buchungswährung (BT-111) darf in der Buchungswährung (BT-6) stehen.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(not(self::cn:CreditNote) or count(cac:PaymentMeans/cbc:PaymentDueDate) le 1)">
          <svrl:failed-assert id="UBL-MAP-6" location="/{name()}" test="not(self::cn:CreditNote) or count(cac:PaymentMeans/cbc:PaymentDueDate) le 1">
            <svrl:text xml:lang="en">BT-9: in a credit note only one payment means (cac:PaymentMeans) may give a payment due date.</svrl:text>
            <svrl:text xml:lang="de">BT-9: In einer Gutschrift darf nur eine Zahlungsart (cac:PaymentMeans) ein Fälligkeitsdatum enthalten.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
      </xsl:for-each>
    </svrl:schematron-output>
  </xsl:template>
</xsl:stylesheet>
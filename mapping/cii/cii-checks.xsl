<?xml version="1.0" encoding="UTF-8"?><!--
  Checks of UN/CEFACT CII D16B CrossIndustryInvoice documents before the mapping to BillingDocument. The result is an SVRL report.

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:qdt="urn:un:unece:uncefact:data:standard:QualifiedDataType:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100" xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="2.0" exclude-result-prefixes="en rsm qdt ram udt">
  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>
  <xsl:template match="/">
    <svrl:schematron-output xmlns:svrl="http://purl.oclc.org/dsdl/svrl" title="Checks of the CII mapping">
      <xsl:for-each select="/rsm:CrossIndustryInvoice">
        <xsl:variable name="read" as="element()*">
          <xsl:sequence select="."/>
          <xsl:sequence select="rsm:ExchangedDocument"/>
          <xsl:sequence select="rsm:ExchangedDocument/ram:ID"/>
          <xsl:sequence select="rsm:ExchangedDocument/ram:IncludedNote"/>
          <xsl:sequence select="rsm:ExchangedDocument/ram:IncludedNote/ram:Content"/>
          <xsl:sequence select="rsm:ExchangedDocument/ram:IncludedNote/ram:SubjectCode"/>
          <xsl:sequence select="rsm:ExchangedDocument/ram:IssueDateTime"/>
          <xsl:sequence select="rsm:ExchangedDocument/ram:IssueDateTime/udt:DateTimeString[@format = '102']"/>
          <xsl:sequence select="rsm:ExchangedDocument/ram:TypeCode"/>
          <xsl:sequence select="rsm:ExchangedDocumentContext"/>
          <xsl:sequence select="rsm:ExchangedDocumentContext/ram:BusinessProcessSpecifiedDocumentContextParameter"/>
          <xsl:sequence select="rsm:ExchangedDocumentContext/ram:BusinessProcessSpecifiedDocumentContextParameter/ram:ID"/>
          <xsl:sequence select="rsm:ExchangedDocumentContext/ram:GuidelineSpecifiedDocumentContextParameter"/>
          <xsl:sequence select="rsm:ExchangedDocumentContext/ram:GuidelineSpecifiedDocumentContextParameter/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:ReferenceTypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '50']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '50']/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '50']/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '916']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '916']/ram:AttachmentBinaryObject"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '916']/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '916']/ram:Name"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '916']/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument[ram:TypeCode = '916']/ram:URIID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerOrderReferencedDocument"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerOrderReferencedDocument/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerReference"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:DepartmentName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:EmailURIUniversalCommunication"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:EmailURIUniversalCommunication/ram:URIID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:PersonName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:TelephoneUniversalCommunication"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:TelephoneUniversalCommunication/ram:CompleteNumber"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:GlobalID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:Name"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:CityName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:CountryID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:CountrySubDivisionName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:LineOne"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:LineThree"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:LineTwo"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:PostcodeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:SpecifiedLegalOrganization"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:SpecifiedLegalOrganization/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:SpecifiedLegalOrganization/ram:TradingBusinessName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:SpecifiedTaxRegistration"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:SpecifiedTaxRegistration/ram:ID[@schemeID = 'VA']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:URIUniversalCommunication"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:URIUniversalCommunication/ram:URIID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:ContractReferencedDocument"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:ContractReferencedDocument/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerOrderReferencedDocument"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerOrderReferencedDocument/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:Name"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:CityName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:CountryID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:CountrySubDivisionName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:LineOne"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:LineThree"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:LineTwo"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:PostcodeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:SpecifiedTaxRegistration"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:SpecifiedTaxRegistration/ram:ID[@schemeID = 'VA']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:DepartmentName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:EmailURIUniversalCommunication"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:EmailURIUniversalCommunication/ram:URIID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:PersonName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:TelephoneUniversalCommunication"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:TelephoneUniversalCommunication/ram:CompleteNumber"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:Description"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:GlobalID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:Name"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:CityName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:CountryID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:CountrySubDivisionName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:LineOne"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:LineThree"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:LineTwo"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:PostcodeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedLegalOrganization"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedLegalOrganization/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedLegalOrganization/ram:TradingBusinessName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedTaxRegistration"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedTaxRegistration/ram:ID[@schemeID = 'FC']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedTaxRegistration/ram:ID[@schemeID = 'VA']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:URIUniversalCommunication"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:URIUniversalCommunication/ram:URIID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SpecifiedProcuringProject"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SpecifiedProcuringProject/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ActualDeliverySupplyChainEvent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ActualDeliverySupplyChainEvent/ram:OccurrenceDateTime"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ActualDeliverySupplyChainEvent/ram:OccurrenceDateTime/udt:DateTimeString[@format = '102']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:DespatchAdviceReferencedDocument"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:DespatchAdviceReferencedDocument/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ReceivingAdviceReferencedDocument"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ReceivingAdviceReferencedDocument/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:GlobalID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:Name"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:CityName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:CountryID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:CountrySubDivisionName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:LineOne"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:LineThree"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:LineTwo"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:PostcodeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:BasisAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:CalculatedAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:CategoryCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:DueDateTypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:ExemptionReason"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:ExemptionReasonCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:RateApplicablePercent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:TaxPointDate"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:TaxPointDate/udt:DateString[@format = '102']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod/ram:EndDateTime"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod/ram:EndDateTime/udt:DateTimeString[@format = '102']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod/ram:StartDateTime"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod/ram:StartDateTime/udt:DateTimeString[@format = '102']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:CreditorReferenceID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceCurrencyCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument/ram:FormattedIssueDateTime"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument/ram:FormattedIssueDateTime/qdt:DateTimeString[@format = '102']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:GlobalID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:Name"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:SpecifiedLegalOrganization"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:SpecifiedLegalOrganization/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PaymentReference"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ActualAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:BasisAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:CalculationPercent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:CategoryTradeTax[ram:TypeCode = 'VAT']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:CategoryCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:RateApplicablePercent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ChargeIndicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ChargeIndicator/udt:Indicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:Reason"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ReasonCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:ActualAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:BasisAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:CalculationPercent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:CategoryTradeTax[ram:TypeCode = 'VAT']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:CategoryCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:RateApplicablePercent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:CategoryTradeTax[ram:TypeCode = 'VAT']/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:ChargeIndicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:ChargeIndicator/udt:Indicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:Reason"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:ReasonCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:Description"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:DueDateDateTime"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:DueDateDateTime/udt:DateTimeString[@format = '102']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:AllowanceTotalAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:ChargeTotalAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:DuePayableAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:GrandTotalAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:LineTotalAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:RoundingAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TaxBasisTotalAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TaxTotalAmount[@currencyID = /*/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceCurrencyCode]"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TaxTotalAmount[@currencyID = /*/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:TaxCurrencyCode]"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TotalPrepaidAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:ApplicableTradeSettlementFinancialCard"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:ApplicableTradeSettlementFinancialCard/ram:CardholderName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:ApplicableTradeSettlementFinancialCard/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:Information"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeePartyCreditorFinancialAccount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeePartyCreditorFinancialAccount/ram:AccountName"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeePartyCreditorFinancialAccount/ram:IBANID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeePartyCreditorFinancialAccount/ram:ProprietaryID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeeSpecifiedCreditorFinancialInstitution"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeeSpecifiedCreditorFinancialInstitution/ram:BICID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayerPartyDebtorFinancialAccount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayerPartyDebtorFinancialAccount/ram:IBANID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:TaxCurrencyCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:AssociatedDocumentLineDocument"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:AssociatedDocumentLineDocument/ram:IncludedNote"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:AssociatedDocumentLineDocument/ram:IncludedNote/ram:Content"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:AssociatedDocumentLineDocument/ram:LineID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:BuyerOrderReferencedDocument"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:BuyerOrderReferencedDocument/ram:LineID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ActualAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ChargeIndicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ChargeIndicator/udt:Indicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:BasisQuantity"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:ChargeAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:BasisQuantity"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:ChargeAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeDelivery"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeDelivery/ram:BilledQuantity"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:IssuerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:ReferenceTypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:CategoryCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:RateApplicablePercent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax[ram:TypeCode = 'VAT']/ram:TypeCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:BillingSpecifiedPeriod"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:BillingSpecifiedPeriod/ram:EndDateTime"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:BillingSpecifiedPeriod/ram:EndDateTime/udt:DateTimeString[@format = '102']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:BillingSpecifiedPeriod/ram:StartDateTime"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:BillingSpecifiedPeriod/ram:StartDateTime/udt:DateTimeString[@format = '102']"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ActualAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:BasisAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:CalculationPercent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ChargeIndicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ChargeIndicator/udt:Indicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:Reason"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('false', '0')]/ram:ReasonCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:ActualAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:BasisAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:CalculationPercent"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:ChargeIndicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:ChargeIndicator/udt:Indicator"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:Reason"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge[normalize-space(ram:ChargeIndicator/udt:Indicator) = ('true', '1')]/ram:ReasonCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeSettlementLineMonetarySummation"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeSettlementLineMonetarySummation/ram:LineTotalAmount"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:ApplicableProductCharacteristic"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:ApplicableProductCharacteristic/ram:Description"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:ApplicableProductCharacteristic/ram:Value"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:BuyerAssignedID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:Description"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:DesignatedProductClassification"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:DesignatedProductClassification/ram:ClassCode"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:GlobalID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:Name"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:OriginTradeCountry"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:OriginTradeCountry/ram:ID"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:SellerAssignedID"/>
        </xsl:variable>
        <xsl:variable name="required" as="element()*">
          <xsl:sequence select="(rsm:ExchangedDocumentContext | rsm:ExchangedDocument | rsm:SupplyChainTradeTransaction)"/>
          <xsl:sequence select="rsm:ExchangedDocument/(ram:ID | ram:IssueDateTime)"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/(ram:ApplicableHeaderTradeAgreement | ram:ApplicableHeaderTradeDelivery | ram:ApplicableHeaderTradeSettlement)"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SpecifiedProcuringProject/(ram:ID | ram:Name)"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument/ram:FormattedIssueDateTime/(qdt:DateTimeString)"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount/(ram:ID)"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/(ram:AssociatedDocumentLineDocument | ram:SpecifiedLineTradeSettlement)"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/(ram:ChargeAmount)"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/(ram:ChargeAmount)"/>
          <xsl:sequence select="rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount/(ram:ID)"/>
        </xsl:variable>
        <xsl:for-each select="$read/* except ($read | $required)">
          <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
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
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:ExchangedDocument/ram:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:ExchangedDocument/ram:IncludedNote/ram:Content/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:ExchangedDocument/ram:IncludedNote/ram:SubjectCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:ExchangedDocument/ram:IssueDateTime/udt:DateTimeString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:ExchangedDocument/ram:TypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:ExchangedDocumentContext/ram:BusinessProcessSpecifiedDocumentContextParameter/ram:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:ExchangedDocumentContext/ram:GuidelineSpecifiedDocumentContextParameter/ram:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument/ram:AttachmentBinaryObject/@*[not(namespace-uri() = '' and local-name() = ('filename', 'mimeCode'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument/ram:IssuerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument/ram:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument/ram:ReferenceTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument/ram:TypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:AdditionalReferencedDocument/ram:URIID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerOrderReferencedDocument/ram:IssuerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerReference/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:DepartmentName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:EmailURIUniversalCommunication/ram:URIID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:PersonName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:DefinedTradeContact/ram:TelephoneUniversalCommunication/ram:CompleteNumber/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:GlobalID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:CountryID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:CountrySubDivisionName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:LineOne/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:LineThree/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:LineTwo/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:PostalTradeAddress/ram:PostcodeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:SpecifiedLegalOrganization/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:SpecifiedLegalOrganization/ram:TradingBusinessName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:SpecifiedTaxRegistration/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:BuyerTradeParty/ram:URIUniversalCommunication/ram:URIID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:ContractReferencedDocument/ram:IssuerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerOrderReferencedDocument/ram:IssuerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:CountryID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:CountrySubDivisionName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:LineOne/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:LineThree/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:LineTwo/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:PostalTradeAddress/ram:PostcodeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTaxRepresentativeTradeParty/ram:SpecifiedTaxRegistration/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:DepartmentName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:EmailURIUniversalCommunication/ram:URIID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:PersonName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:DefinedTradeContact/ram:TelephoneUniversalCommunication/ram:CompleteNumber/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:Description/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:GlobalID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:CountryID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:CountrySubDivisionName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:LineOne/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:LineThree/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:LineTwo/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:PostalTradeAddress/ram:PostcodeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedLegalOrganization/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedLegalOrganization/ram:TradingBusinessName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:SpecifiedTaxRegistration/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:URIUniversalCommunication/ram:URIID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SpecifiedProcuringProject/ram:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ActualDeliverySupplyChainEvent/ram:OccurrenceDateTime/udt:DateTimeString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:DespatchAdviceReferencedDocument/ram:IssuerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ReceivingAdviceReferencedDocument/ram:IssuerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:GlobalID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:CityName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:CountryID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:CountrySubDivisionName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:LineOne/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:LineThree/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:LineTwo/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery/ram:ShipToTradeParty/ram:PostalTradeAddress/ram:PostcodeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:BasisAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:CalculatedAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:CategoryCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:DueDateTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:ExemptionReason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:ExemptionReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:RateApplicablePercent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:TaxPointDate/udt:DateString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:TypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod/ram:EndDateTime/udt:DateTimeString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:BillingSpecifiedPeriod/ram:StartDateTime/udt:DateTimeString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:CreditorReferenceID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceCurrencyCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument/ram:FormattedIssueDateTime/qdt:DateTimeString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument/ram:IssuerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:GlobalID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PayeeTradeParty/ram:SpecifiedLegalOrganization/ram:ID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:PaymentReference/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount/ram:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:ActualAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:BasisAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:CalculationPercent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:CategoryTradeTax/ram:CategoryCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:CategoryTradeTax/ram:RateApplicablePercent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:CategoryTradeTax/ram:TypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:ChargeIndicator/udt:Indicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:Reason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:ReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:Description/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradePaymentTerms/ram:DueDateDateTime/udt:DateTimeString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:AllowanceTotalAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:ChargeTotalAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:DuePayableAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:GrandTotalAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:LineTotalAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:RoundingAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TaxBasisTotalAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TaxTotalAmount/@*[not(namespace-uri() = '' and local-name() = ('currencyID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TotalPrepaidAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:ApplicableTradeSettlementFinancialCard/ram:CardholderName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:ApplicableTradeSettlementFinancialCard/ram:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:Information/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeePartyCreditorFinancialAccount/ram:AccountName/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeePartyCreditorFinancialAccount/ram:IBANID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeePartyCreditorFinancialAccount/ram:ProprietaryID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeeSpecifiedCreditorFinancialInstitution/ram:BICID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:PayerPartyDebtorFinancialAccount/ram:IBANID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:TypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:TaxCurrencyCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:AssociatedDocumentLineDocument/ram:IncludedNote/ram:Content/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:AssociatedDocumentLineDocument/ram:LineID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:BuyerOrderReferencedDocument/ram:LineID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge/ram:ActualAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge/ram:ChargeIndicator/udt:Indicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:BasisQuantity/@*[not(namespace-uri() = '' and local-name() = ('unitCode'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:GrossPriceProductTradePrice/ram:ChargeAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:BasisQuantity/@*[not(namespace-uri() = '' and local-name() = ('unitCode'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement/ram:NetPriceProductTradePrice/ram:ChargeAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeDelivery/ram:BilledQuantity/@*[not(namespace-uri() = '' and local-name() = ('unitCode'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:AdditionalReferencedDocument/ram:IssuerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:AdditionalReferencedDocument/ram:ReferenceTypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:AdditionalReferencedDocument/ram:TypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax/ram:CategoryCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax/ram:RateApplicablePercent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax/ram:TypeCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:BillingSpecifiedPeriod/ram:EndDateTime/udt:DateTimeString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:BillingSpecifiedPeriod/ram:StartDateTime/udt:DateTimeString/@*[not(namespace-uri() = '' and local-name() = ('format'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:ReceivableSpecifiedTradeAccountingAccount/ram:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:ActualAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:BasisAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:CalculationPercent/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:ChargeIndicator/udt:Indicator/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:Reason/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeAllowanceCharge/ram:ReasonCode/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeSettlement/ram:SpecifiedTradeSettlementLineMonetarySummation/ram:LineTotalAmount/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:ApplicableProductCharacteristic/ram:Description/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:ApplicableProductCharacteristic/ram:Value/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:BuyerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:Description/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:DesignatedProductClassification/ram:ClassCode/@*[not(namespace-uri() = '' and local-name() = ('listID', 'listVersionID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:GlobalID/@*[not(namespace-uri() = '' and local-name() = ('schemeID'))]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:Name/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:OriginTradeCountry/ram:ID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedTradeProduct/ram:SellerAssignedID/@*[not(namespace-uri() = '' and local-name() = ())]">
        <svrl:failed-assert id="CII-MAP-0" role="fatal" test="not(.)">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/rsm:CrossIndustryInvoice">
        <xsl:if test="not(every $a in rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement[ram:GrossPriceProductTradePrice/ram:BasisQuantity] satisfies (number($a/ram:GrossPriceProductTradePrice/ram:BasisQuantity) = number($a/ram:NetPriceProductTradePrice/ram:BasisQuantity) and string($a/ram:GrossPriceProductTradePrice/ram:BasisQuantity/@unitCode) = string($a/ram:NetPriceProductTradePrice/ram:BasisQuantity/@unitCode)))">
          <svrl:failed-assert id="CII-MAP-1" location="/{name()}" test="every $a in rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement[ram:GrossPriceProductTradePrice/ram:BasisQuantity] satisfies (number($a/ram:GrossPriceProductTradePrice/ram:BasisQuantity) = number($a/ram:NetPriceProductTradePrice/ram:BasisQuantity) and string($a/ram:GrossPriceProductTradePrice/ram:BasisQuantity/@unitCode) = string($a/ram:NetPriceProductTradePrice/ram:BasisQuantity/@unitCode))">
            <svrl:text xml:lang="en">BT-149, BT-150: the base quantity of the gross price must be the same as that of the net price. Our format has one base quantity for both prices.</svrl:text>
            <svrl:text xml:lang="de">BT-149, BT-150: Die Basismenge des Bruttopreises muss der des Nettopreises entsprechen. Unser Format hat eine Basismenge für beide Preise.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(count(distinct-values(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:TypeCode/normalize-space(.))) le 1)">
          <svrl:failed-assert id="CII-MAP-2" location="/{name()}" test="count(distinct-values(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:TypeCode/normalize-space(.))) le 1">
            <svrl:text xml:lang="en">BT-81: all payment means (ram:SpecifiedTradeSettlementPaymentMeans) must have the same payment means code.</svrl:text>
            <svrl:text xml:lang="de">BT-81: Alle Zahlungsarten (ram:SpecifiedTradeSettlementPaymentMeans) müssen denselben Zahlungsartcode haben.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(count(distinct-values(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:Information/normalize-space(.))) le 1)">
          <svrl:failed-assert id="CII-MAP-3" location="/{name()}" test="count(distinct-values(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementPaymentMeans/ram:Information/normalize-space(.))) le 1">
            <svrl:text xml:lang="en">BT-82: the payment means (ram:SpecifiedTradeSettlementPaymentMeans) give different payment means texts.</svrl:text>
            <svrl:text xml:lang="de">BT-82: Die Zahlungsarten (ram:SpecifiedTradeSettlementPaymentMeans) enthalten unterschiedliche Zahlungsarttexte.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(count(distinct-values(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:TaxPointDate/udt:DateString)) le 1)">
          <svrl:failed-assert id="CII-MAP-4" location="/{name()}" test="count(distinct-values(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:TaxPointDate/udt:DateString)) le 1">
            <svrl:text xml:lang="en">BT-7: the VAT breakdowns (ram:ApplicableTradeTax) give different tax point dates.</svrl:text>
            <svrl:text xml:lang="de">BT-7: Die Umsatzsteueraufschlüsselungen (ram:ApplicableTradeTax) enthalten unterschiedliche Steuerzeitpunkte.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(count(distinct-values(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:DueDateTypeCode/normalize-space(.))) le 1)">
          <svrl:failed-assert id="CII-MAP-5" location="/{name()}" test="count(distinct-values(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:DueDateTypeCode/normalize-space(.))) le 1">
            <svrl:text xml:lang="en">BT-8: the VAT breakdowns (ram:ApplicableTradeTax) give different codes for the tax point date.</svrl:text>
            <svrl:text xml:lang="de">BT-8: Die Umsatzsteueraufschlüsselungen (ram:ApplicableTradeTax) enthalten unterschiedliche Codes für den Steuerzeitpunkt.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(every $t in rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TaxTotalAmount satisfies $t/@currencyID = rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/(ram:InvoiceCurrencyCode | ram:TaxCurrencyCode))">
          <svrl:failed-assert id="CII-MAP-6" location="/{name()}" test="every $t in rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:TaxTotalAmount satisfies $t/@currencyID = rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/(ram:InvoiceCurrencyCode | ram:TaxCurrencyCode)">
            <svrl:text xml:lang="en">BT-110, BT-111: every VAT total (ram:TaxTotalAmount) must name the invoice currency (BT-5) or the VAT accounting currency (BT-6) in currencyID.</svrl:text>
            <svrl:text xml:lang="de">BT-110, BT-111: Jede Umsatzsteuersumme (ram:TaxTotalAmount) muss in currencyID die Rechnungswährung (BT-5) oder die Buchungswährung (BT-6) angeben.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(every $d in .//(udt:DateTimeString | udt:DateString | qdt:DateTimeString) satisfies $d/@format = '102')">
          <svrl:failed-assert id="CII-MAP-7" location="/{name()}" test="every $d in .//(udt:DateTimeString | udt:DateString | qdt:DateTimeString) satisfies $d/@format = '102'">
            <svrl:text xml:lang="en">A date is not given in format 102 (YYYYMMDD).</svrl:text>
            <svrl:text xml:lang="de">Ein Datum ist nicht im Format 102 (JJJJMMTT) angegeben.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(every $i in .//ram:ChargeIndicator satisfies normalize-space($i/udt:Indicator) = ('true', 'false', '1', '0'))">
          <svrl:failed-assert id="CII-MAP-8" location="/{name()}" test="every $i in .//ram:ChargeIndicator satisfies normalize-space($i/udt:Indicator) = ('true', 'false', '1', '0')">
            <svrl:text xml:lang="en">An allowance or charge indicator (ram:ChargeIndicator) is not given as udt:Indicator with true or false.</svrl:text>
            <svrl:text xml:lang="de">Ein Kennzeichen für Abschlag oder Zuschlag (ram:ChargeIndicator) ist nicht als udt:Indicator mit true oder false angegeben.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:if test="not(every $t in .//(ram:ApplicableTradeTax | ram:CategoryTradeTax) satisfies $t/ram:TypeCode = 'VAT')">
          <svrl:failed-assert id="CII-MAP-9" location="/{name()}" test="every $t in .//(ram:ApplicableTradeTax | ram:CategoryTradeTax) satisfies $t/ram:TypeCode = 'VAT'">
            <svrl:text xml:lang="en">A tax (ram:ApplicableTradeTax or ram:CategoryTradeTax) does not have the type code VAT. Our format only holds value added tax.</svrl:text>
            <svrl:text xml:lang="de">Eine Steuer (ram:ApplicableTradeTax oder ram:CategoryTradeTax) hat nicht den Typcode VAT. Unser Format kennt nur die Umsatzsteuer.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
      </xsl:for-each>
    </svrl:schematron-output>
  </xsl:template>
</xsl:stylesheet>
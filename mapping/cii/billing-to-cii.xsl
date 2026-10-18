<?xml version="1.0" encoding="UTF-8"?><!--
  Mapping from BillingDocument to UN/CEFACT CII D16B CrossIndustryInvoice.

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:qdt="urn:un:unece:uncefact:data:standard:QualifiedDataType:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100" xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="2.0" exclude-result-prefixes="en rsm">
  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>
  <xsl:include href="handlers.xsl"/>
  <xsl:template match="/en:BillingDocument">
    <xsl:element name="rsm:CrossIndustryInvoice" namespace="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100">
      <xsl:namespace name="qdt" select="'urn:un:unece:uncefact:data:standard:QualifiedDataType:100'"/>
      <xsl:namespace name="ram" select="'urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100'"/>
      <xsl:namespace name="udt" select="'urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100'"/>
      <xsl:if test="en:ProcessControl/en:BusinessProcess or en:ProcessControl/en:SpecificationIdentifier">
        <rsm:ExchangedDocumentContext>
          <xsl:if test="en:ProcessControl/en:BusinessProcess">
            <ram:BusinessProcessSpecifiedDocumentContextParameter>
              <xsl:for-each select="en:ProcessControl/en:BusinessProcess">
                <ram:ID>
                  <xsl:value-of select="."/>
                </ram:ID>
              </xsl:for-each>
            </ram:BusinessProcessSpecifiedDocumentContextParameter>
          </xsl:if>
          <xsl:if test="en:ProcessControl/en:SpecificationIdentifier">
            <ram:GuidelineSpecifiedDocumentContextParameter>
              <xsl:for-each select="en:ProcessControl/en:SpecificationIdentifier">
                <ram:ID>
                  <xsl:value-of select="."/>
                </ram:ID>
              </xsl:for-each>
            </ram:GuidelineSpecifiedDocumentContextParameter>
          </xsl:if>
        </rsm:ExchangedDocumentContext>
      </xsl:if>
      <xsl:if test="en:DocumentNumber or en:DocumentTypeCode or en:IssueDate or en:Note">
        <rsm:ExchangedDocument>
          <xsl:for-each select="en:DocumentNumber">
            <ram:ID>
              <xsl:value-of select="."/>
            </ram:ID>
          </xsl:for-each>
          <xsl:for-each select="en:DocumentTypeCode">
            <ram:TypeCode>
              <xsl:value-of select="."/>
            </ram:TypeCode>
          </xsl:for-each>
          <xsl:if test="en:IssueDate">
            <ram:IssueDateTime>
              <xsl:for-each select="en:IssueDate">
                <udt:DateTimeString>
                  <xsl:attribute name="format" select="'102'"/>
                  <xsl:value-of select="translate(., '-', '')"/>
                </udt:DateTimeString>
              </xsl:for-each>
            </ram:IssueDateTime>
          </xsl:if>
          <xsl:for-each select="en:Note">
            <ram:IncludedNote>
              <xsl:for-each select="en:Content">
                <ram:Content>
                  <xsl:value-of select="."/>
                </ram:Content>
              </xsl:for-each>
              <xsl:for-each select="en:SubjectCode">
                <ram:SubjectCode>
                  <xsl:value-of select="."/>
                </ram:SubjectCode>
              </xsl:for-each>
            </ram:IncludedNote>
          </xsl:for-each>
        </rsm:ExchangedDocument>
      </xsl:if>
      <rsm:SupplyChainTradeTransaction>
        <xsl:for-each select="en:Line">
          <ram:IncludedSupplyChainTradeLineItem>
            <xsl:if test="en:LineIdentifier or en:Note">
              <ram:AssociatedDocumentLineDocument>
                <xsl:for-each select="en:LineIdentifier">
                  <ram:LineID>
                    <xsl:value-of select="."/>
                  </ram:LineID>
                </xsl:for-each>
                <xsl:if test="en:Note">
                  <ram:IncludedNote>
                    <xsl:for-each select="en:Note">
                      <ram:Content>
                        <xsl:value-of select="."/>
                      </ram:Content>
                    </xsl:for-each>
                  </ram:IncludedNote>
                </xsl:if>
              </ram:AssociatedDocumentLineDocument>
            </xsl:if>
            <xsl:if test="en:ItemInformation/en:StandardIdentifier or en:ItemInformation/en:SellerIdentifier or en:ItemInformation/en:BuyerIdentifier or en:ItemInformation/en:Name or en:ItemInformation/en:Description or en:ItemInformation/en:Attribute or en:ItemInformation/en:ClassificationIdentifier or en:ItemInformation/en:OriginCountryCode">
              <ram:SpecifiedTradeProduct>
                <xsl:for-each select="en:ItemInformation/en:StandardIdentifier">
                  <ram:GlobalID>
                    <xsl:copy-of select="@schemeID"/>
                    <xsl:value-of select="."/>
                  </ram:GlobalID>
                </xsl:for-each>
                <xsl:for-each select="en:ItemInformation/en:SellerIdentifier">
                  <ram:SellerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:SellerAssignedID>
                </xsl:for-each>
                <xsl:for-each select="en:ItemInformation/en:BuyerIdentifier">
                  <ram:BuyerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:BuyerAssignedID>
                </xsl:for-each>
                <xsl:for-each select="en:ItemInformation/en:Name">
                  <ram:Name>
                    <xsl:value-of select="."/>
                  </ram:Name>
                </xsl:for-each>
                <xsl:for-each select="en:ItemInformation/en:Description">
                  <ram:Description>
                    <xsl:value-of select="."/>
                  </ram:Description>
                </xsl:for-each>
                <xsl:for-each select="en:ItemInformation/en:Attribute">
                  <ram:ApplicableProductCharacteristic>
                    <xsl:for-each select="en:Name">
                      <ram:Description>
                        <xsl:value-of select="."/>
                      </ram:Description>
                    </xsl:for-each>
                    <xsl:for-each select="en:Value">
                      <ram:Value>
                        <xsl:value-of select="."/>
                      </ram:Value>
                    </xsl:for-each>
                  </ram:ApplicableProductCharacteristic>
                </xsl:for-each>
                <xsl:for-each select="en:ItemInformation/en:ClassificationIdentifier">
                  <ram:DesignatedProductClassification>
                    <xsl:for-each select=".">
                      <ram:ClassCode>
                        <xsl:for-each select="@schemeID">
                          <xsl:attribute name="listID" select="."/>
                        </xsl:for-each>
                        <xsl:for-each select="@schemeVersionID">
                          <xsl:attribute name="listVersionID" select="."/>
                        </xsl:for-each>
                        <xsl:value-of select="."/>
                      </ram:ClassCode>
                    </xsl:for-each>
                  </ram:DesignatedProductClassification>
                </xsl:for-each>
                <xsl:if test="en:ItemInformation/en:OriginCountryCode">
                  <ram:OriginTradeCountry>
                    <xsl:for-each select="en:ItemInformation/en:OriginCountryCode">
                      <ram:ID>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                  </ram:OriginTradeCountry>
                </xsl:if>
              </ram:SpecifiedTradeProduct>
            </xsl:if>
            <xsl:if test="en:PurchaseOrderLineReference or en:PriceDetails/en:GrossPrice or en:PriceDetails/en:BaseQuantity[../en:GrossPrice] or en:PriceDetails/en:BaseQuantityUnitCode[../en:GrossPrice] or en:PriceDetails/en:PriceDiscount or en:PriceDetails/en:NetPrice or en:PriceDetails/en:BaseQuantity or en:PriceDetails/en:BaseQuantityUnitCode">
              <ram:SpecifiedLineTradeAgreement>
                <xsl:if test="en:PurchaseOrderLineReference">
                  <ram:BuyerOrderReferencedDocument>
                    <xsl:for-each select="en:PurchaseOrderLineReference">
                      <ram:LineID>
                        <xsl:value-of select="."/>
                      </ram:LineID>
                    </xsl:for-each>
                  </ram:BuyerOrderReferencedDocument>
                </xsl:if>
                <xsl:if test="en:PriceDetails/en:GrossPrice or en:PriceDetails/en:BaseQuantity[../en:GrossPrice] or en:PriceDetails/en:BaseQuantityUnitCode[../en:GrossPrice] or en:PriceDetails/en:PriceDiscount">
                  <ram:GrossPriceProductTradePrice>
                    <xsl:for-each select="en:PriceDetails/en:GrossPrice">
                      <ram:ChargeAmount>
                        <xsl:value-of select="."/>
                      </ram:ChargeAmount>
                    </xsl:for-each>
                    <xsl:if test="en:PriceDetails/en:BaseQuantity[../en:GrossPrice] or en:PriceDetails/en:BaseQuantityUnitCode[../en:GrossPrice]">
                      <ram:BasisQuantity>
                        <xsl:for-each select="en:PriceDetails/en:BaseQuantityUnitCode[../en:GrossPrice]">
                          <xsl:attribute name="unitCode" select="."/>
                        </xsl:for-each>
                        <xsl:for-each select="en:PriceDetails/en:BaseQuantity[../en:GrossPrice]">
                          <xsl:value-of select="."/>
                        </xsl:for-each>
                      </ram:BasisQuantity>
                    </xsl:if>
                    <xsl:if test="en:PriceDetails/en:PriceDiscount">
                      <ram:AppliedTradeAllowanceCharge>
                        <ram:ChargeIndicator>
                          <udt:Indicator>false</udt:Indicator>
                        </ram:ChargeIndicator>
                        <xsl:for-each select="en:PriceDetails/en:PriceDiscount">
                          <ram:ActualAmount>
                            <xsl:value-of select="."/>
                          </ram:ActualAmount>
                        </xsl:for-each>
                      </ram:AppliedTradeAllowanceCharge>
                    </xsl:if>
                  </ram:GrossPriceProductTradePrice>
                </xsl:if>
                <xsl:if test="en:PriceDetails/en:NetPrice or en:PriceDetails/en:BaseQuantity or en:PriceDetails/en:BaseQuantityUnitCode">
                  <ram:NetPriceProductTradePrice>
                    <xsl:for-each select="en:PriceDetails/en:NetPrice">
                      <ram:ChargeAmount>
                        <xsl:value-of select="."/>
                      </ram:ChargeAmount>
                    </xsl:for-each>
                    <xsl:if test="en:PriceDetails/en:BaseQuantity or en:PriceDetails/en:BaseQuantityUnitCode">
                      <ram:BasisQuantity>
                        <xsl:for-each select="en:PriceDetails/en:BaseQuantityUnitCode">
                          <xsl:attribute name="unitCode" select="."/>
                        </xsl:for-each>
                        <xsl:for-each select="en:PriceDetails/en:BaseQuantity">
                          <xsl:value-of select="."/>
                        </xsl:for-each>
                      </ram:BasisQuantity>
                    </xsl:if>
                  </ram:NetPriceProductTradePrice>
                </xsl:if>
              </ram:SpecifiedLineTradeAgreement>
            </xsl:if>
            <xsl:if test="en:Quantity or en:UnitCode">
              <ram:SpecifiedLineTradeDelivery>
                <xsl:if test="en:Quantity or en:UnitCode">
                  <ram:BilledQuantity>
                    <xsl:for-each select="en:UnitCode">
                      <xsl:attribute name="unitCode" select="."/>
                    </xsl:for-each>
                    <xsl:for-each select="en:Quantity">
                      <xsl:value-of select="."/>
                    </xsl:for-each>
                  </ram:BilledQuantity>
                </xsl:if>
              </ram:SpecifiedLineTradeDelivery>
            </xsl:if>
            <xsl:if test="en:VATInformation/en:VATCategoryCode or en:VATInformation/en:VATRate or en:BillingPeriod or en:BillingPeriod/en:StartDate or en:BillingPeriod/en:EndDate or en:Allowance or en:Charge or en:NetAmount or en:ObjectIdentifier or en:ObjectIdentifier/@schemeID or en:BuyerAccountingReference">
              <ram:SpecifiedLineTradeSettlement>
                <xsl:if test="en:VATInformation/en:VATCategoryCode or en:VATInformation/en:VATRate">
                  <ram:ApplicableTradeTax>
                    <ram:TypeCode>VAT</ram:TypeCode>
                    <xsl:for-each select="en:VATInformation/en:VATCategoryCode">
                      <ram:CategoryCode>
                        <xsl:value-of select="."/>
                      </ram:CategoryCode>
                    </xsl:for-each>
                    <xsl:for-each select="en:VATInformation/en:VATRate">
                      <ram:RateApplicablePercent>
                        <xsl:value-of select="."/>
                      </ram:RateApplicablePercent>
                    </xsl:for-each>
                  </ram:ApplicableTradeTax>
                </xsl:if>
                <xsl:if test="en:BillingPeriod or en:BillingPeriod/en:StartDate or en:BillingPeriod/en:EndDate">
                  <ram:BillingSpecifiedPeriod>
                    <xsl:if test="en:BillingPeriod/en:StartDate">
                      <ram:StartDateTime>
                        <xsl:for-each select="en:BillingPeriod/en:StartDate">
                          <udt:DateTimeString>
                            <xsl:attribute name="format" select="'102'"/>
                            <xsl:value-of select="translate(., '-', '')"/>
                          </udt:DateTimeString>
                        </xsl:for-each>
                      </ram:StartDateTime>
                    </xsl:if>
                    <xsl:if test="en:BillingPeriod/en:EndDate">
                      <ram:EndDateTime>
                        <xsl:for-each select="en:BillingPeriod/en:EndDate">
                          <udt:DateTimeString>
                            <xsl:attribute name="format" select="'102'"/>
                            <xsl:value-of select="translate(., '-', '')"/>
                          </udt:DateTimeString>
                        </xsl:for-each>
                      </ram:EndDateTime>
                    </xsl:if>
                  </ram:BillingSpecifiedPeriod>
                </xsl:if>
                <xsl:for-each select="en:Allowance">
                  <ram:SpecifiedTradeAllowanceCharge>
                    <ram:ChargeIndicator>
                      <udt:Indicator>false</udt:Indicator>
                    </ram:ChargeIndicator>
                    <xsl:for-each select="en:Percentage">
                      <ram:CalculationPercent>
                        <xsl:value-of select="."/>
                      </ram:CalculationPercent>
                    </xsl:for-each>
                    <xsl:for-each select="en:BaseAmount">
                      <ram:BasisAmount>
                        <xsl:value-of select="."/>
                      </ram:BasisAmount>
                    </xsl:for-each>
                    <xsl:for-each select="en:Amount">
                      <ram:ActualAmount>
                        <xsl:value-of select="."/>
                      </ram:ActualAmount>
                    </xsl:for-each>
                    <xsl:for-each select="en:ReasonCode">
                      <ram:ReasonCode>
                        <xsl:value-of select="."/>
                      </ram:ReasonCode>
                    </xsl:for-each>
                    <xsl:for-each select="en:Reason">
                      <ram:Reason>
                        <xsl:value-of select="."/>
                      </ram:Reason>
                    </xsl:for-each>
                  </ram:SpecifiedTradeAllowanceCharge>
                </xsl:for-each>
                <xsl:for-each select="en:Charge">
                  <ram:SpecifiedTradeAllowanceCharge>
                    <ram:ChargeIndicator>
                      <udt:Indicator>true</udt:Indicator>
                    </ram:ChargeIndicator>
                    <xsl:for-each select="en:Percentage">
                      <ram:CalculationPercent>
                        <xsl:value-of select="."/>
                      </ram:CalculationPercent>
                    </xsl:for-each>
                    <xsl:for-each select="en:BaseAmount">
                      <ram:BasisAmount>
                        <xsl:value-of select="."/>
                      </ram:BasisAmount>
                    </xsl:for-each>
                    <xsl:for-each select="en:Amount">
                      <ram:ActualAmount>
                        <xsl:value-of select="."/>
                      </ram:ActualAmount>
                    </xsl:for-each>
                    <xsl:for-each select="en:ReasonCode">
                      <ram:ReasonCode>
                        <xsl:value-of select="."/>
                      </ram:ReasonCode>
                    </xsl:for-each>
                    <xsl:for-each select="en:Reason">
                      <ram:Reason>
                        <xsl:value-of select="."/>
                      </ram:Reason>
                    </xsl:for-each>
                  </ram:SpecifiedTradeAllowanceCharge>
                </xsl:for-each>
                <xsl:if test="en:NetAmount">
                  <ram:SpecifiedTradeSettlementLineMonetarySummation>
                    <xsl:for-each select="en:NetAmount">
                      <ram:LineTotalAmount>
                        <xsl:value-of select="."/>
                      </ram:LineTotalAmount>
                    </xsl:for-each>
                  </ram:SpecifiedTradeSettlementLineMonetarySummation>
                </xsl:if>
                <xsl:if test="en:ObjectIdentifier or en:ObjectIdentifier/@schemeID">
                  <ram:AdditionalReferencedDocument>
                    <xsl:for-each select="en:ObjectIdentifier">
                      <ram:IssuerAssignedID>
                        <xsl:value-of select="."/>
                      </ram:IssuerAssignedID>
                    </xsl:for-each>
                    <ram:TypeCode>130</ram:TypeCode>
                    <xsl:for-each select="en:ObjectIdentifier/@schemeID">
                      <ram:ReferenceTypeCode>
                        <xsl:value-of select="."/>
                      </ram:ReferenceTypeCode>
                    </xsl:for-each>
                  </ram:AdditionalReferencedDocument>
                </xsl:if>
                <xsl:if test="en:BuyerAccountingReference">
                  <ram:ReceivableSpecifiedTradeAccountingAccount>
                    <xsl:for-each select="en:BuyerAccountingReference">
                      <ram:ID>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                  </ram:ReceivableSpecifiedTradeAccountingAccount>
                </xsl:if>
              </ram:SpecifiedLineTradeSettlement>
            </xsl:if>
          </ram:IncludedSupplyChainTradeLineItem>
        </xsl:for-each>
        <xsl:if test="en:BuyerReference or en:Seller/en:Identifier[not(@schemeID)] or en:Seller/en:Identifier[@schemeID] or en:Seller/en:Name or en:Seller/en:AdditionalLegalInformation or en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:TradingName or en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email or en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:CountryCode or en:Seller/en:PostalAddress/en:Region or en:Seller/en:ElectronicAddress or en:Seller/en:VATIdentifier or en:Seller/en:TaxRegistrationIdentifier or en:Buyer/en:Identifier[not(@schemeID)] or en:Buyer/en:Identifier[@schemeID] or en:Buyer/en:Name or en:Buyer/en:LegalRegistrationIdentifier or en:Buyer/en:TradingName or en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email or en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:CountryCode or en:Buyer/en:PostalAddress/en:Region or en:Buyer/en:ElectronicAddress or en:Buyer/en:VATIdentifier or en:TaxRepresentative/en:Name or en:TaxRepresentative/en:PostalAddress/en:PostCode or en:TaxRepresentative/en:PostalAddress/en:Line1 or en:TaxRepresentative/en:PostalAddress/en:Line2 or en:TaxRepresentative/en:PostalAddress/en:Line3 or en:TaxRepresentative/en:PostalAddress/en:City or en:TaxRepresentative/en:PostalAddress/en:CountryCode or en:TaxRepresentative/en:PostalAddress/en:Region or en:TaxRepresentative/en:VATIdentifier or en:SalesOrderReference or en:PurchaseOrderReference or en:ContractReference or en:TenderOrLotReference or en:BilledObjectIdentifier or en:BilledObjectIdentifier/@schemeID or en:SupportingDocument or en:ProjectReference">
          <ram:ApplicableHeaderTradeAgreement>
            <xsl:for-each select="en:BuyerReference">
              <ram:BuyerReference>
                <xsl:value-of select="."/>
              </ram:BuyerReference>
            </xsl:for-each>
            <xsl:if test="en:Seller/en:Identifier[not(@schemeID)] or en:Seller/en:Identifier[@schemeID] or en:Seller/en:Name or en:Seller/en:AdditionalLegalInformation or en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:TradingName or en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email or en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:CountryCode or en:Seller/en:PostalAddress/en:Region or en:Seller/en:ElectronicAddress or en:Seller/en:VATIdentifier or en:Seller/en:TaxRegistrationIdentifier">
              <ram:SellerTradeParty>
                <xsl:for-each select="en:Seller/en:Identifier[not(@schemeID)]">
                  <xsl:for-each select=".">
                    <ram:ID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </ram:ID>
                  </xsl:for-each>
                </xsl:for-each>
                <xsl:for-each select="en:Seller/en:Identifier[@schemeID]">
                  <xsl:for-each select=".">
                    <ram:GlobalID>
                      <xsl:copy-of select="@schemeID"/>
                      <xsl:value-of select="."/>
                    </ram:GlobalID>
                  </xsl:for-each>
                </xsl:for-each>
                <xsl:for-each select="en:Seller/en:Name">
                  <ram:Name>
                    <xsl:value-of select="."/>
                  </ram:Name>
                </xsl:for-each>
                <xsl:for-each select="en:Seller/en:AdditionalLegalInformation">
                  <ram:Description>
                    <xsl:value-of select="."/>
                  </ram:Description>
                </xsl:for-each>
                <xsl:if test="en:Seller/en:LegalRegistrationIdentifier or en:Seller/en:TradingName">
                  <ram:SpecifiedLegalOrganization>
                    <xsl:for-each select="en:Seller/en:LegalRegistrationIdentifier">
                      <ram:ID>
                        <xsl:copy-of select="@schemeID"/>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                    <xsl:for-each select="en:Seller/en:TradingName">
                      <ram:TradingBusinessName>
                        <xsl:value-of select="."/>
                      </ram:TradingBusinessName>
                    </xsl:for-each>
                  </ram:SpecifiedLegalOrganization>
                </xsl:if>
                <xsl:if test="en:Seller/en:Contact/en:ContactPoint or en:Seller/en:Contact/en:Telephone or en:Seller/en:Contact/en:Email">
                  <ram:DefinedTradeContact>
                    <xsl:for-each select="en:Seller/en:Contact/en:ContactPoint">
                      <ram:PersonName>
                        <xsl:value-of select="."/>
                      </ram:PersonName>
                    </xsl:for-each>
                    <xsl:if test="en:Seller/en:Contact/en:Telephone">
                      <ram:TelephoneUniversalCommunication>
                        <xsl:for-each select="en:Seller/en:Contact/en:Telephone">
                          <ram:CompleteNumber>
                            <xsl:value-of select="."/>
                          </ram:CompleteNumber>
                        </xsl:for-each>
                      </ram:TelephoneUniversalCommunication>
                    </xsl:if>
                    <xsl:if test="en:Seller/en:Contact/en:Email">
                      <ram:EmailURIUniversalCommunication>
                        <xsl:for-each select="en:Seller/en:Contact/en:Email">
                          <ram:URIID>
                            <xsl:value-of select="."/>
                          </ram:URIID>
                        </xsl:for-each>
                      </ram:EmailURIUniversalCommunication>
                    </xsl:if>
                  </ram:DefinedTradeContact>
                </xsl:if>
                <xsl:if test="en:Seller/en:PostalAddress/en:PostCode or en:Seller/en:PostalAddress/en:Line1 or en:Seller/en:PostalAddress/en:Line2 or en:Seller/en:PostalAddress/en:Line3 or en:Seller/en:PostalAddress/en:City or en:Seller/en:PostalAddress/en:CountryCode or en:Seller/en:PostalAddress/en:Region">
                  <ram:PostalTradeAddress>
                    <xsl:for-each select="en:Seller/en:PostalAddress/en:PostCode">
                      <ram:PostcodeCode>
                        <xsl:value-of select="."/>
                      </ram:PostcodeCode>
                    </xsl:for-each>
                    <xsl:for-each select="en:Seller/en:PostalAddress/en:Line1">
                      <ram:LineOne>
                        <xsl:value-of select="."/>
                      </ram:LineOne>
                    </xsl:for-each>
                    <xsl:for-each select="en:Seller/en:PostalAddress/en:Line2">
                      <ram:LineTwo>
                        <xsl:value-of select="."/>
                      </ram:LineTwo>
                    </xsl:for-each>
                    <xsl:for-each select="en:Seller/en:PostalAddress/en:Line3">
                      <ram:LineThree>
                        <xsl:value-of select="."/>
                      </ram:LineThree>
                    </xsl:for-each>
                    <xsl:for-each select="en:Seller/en:PostalAddress/en:City">
                      <ram:CityName>
                        <xsl:value-of select="."/>
                      </ram:CityName>
                    </xsl:for-each>
                    <xsl:for-each select="en:Seller/en:PostalAddress/en:CountryCode">
                      <ram:CountryID>
                        <xsl:value-of select="."/>
                      </ram:CountryID>
                    </xsl:for-each>
                    <xsl:for-each select="en:Seller/en:PostalAddress/en:Region">
                      <ram:CountrySubDivisionName>
                        <xsl:value-of select="."/>
                      </ram:CountrySubDivisionName>
                    </xsl:for-each>
                  </ram:PostalTradeAddress>
                </xsl:if>
                <xsl:if test="en:Seller/en:ElectronicAddress">
                  <ram:URIUniversalCommunication>
                    <xsl:for-each select="en:Seller/en:ElectronicAddress">
                      <ram:URIID>
                        <xsl:copy-of select="@schemeID"/>
                        <xsl:value-of select="."/>
                      </ram:URIID>
                    </xsl:for-each>
                  </ram:URIUniversalCommunication>
                </xsl:if>
                <xsl:if test="en:Seller/en:VATIdentifier">
                  <ram:SpecifiedTaxRegistration>
                    <xsl:for-each select="en:Seller/en:VATIdentifier">
                      <ram:ID>
                        <xsl:attribute name="schemeID" select="'VA'"/>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                  </ram:SpecifiedTaxRegistration>
                </xsl:if>
                <xsl:if test="en:Seller/en:TaxRegistrationIdentifier">
                  <ram:SpecifiedTaxRegistration>
                    <xsl:for-each select="en:Seller/en:TaxRegistrationIdentifier">
                      <ram:ID>
                        <xsl:attribute name="schemeID" select="'FC'"/>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                  </ram:SpecifiedTaxRegistration>
                </xsl:if>
              </ram:SellerTradeParty>
            </xsl:if>
            <xsl:if test="en:Buyer/en:Identifier[not(@schemeID)] or en:Buyer/en:Identifier[@schemeID] or en:Buyer/en:Name or en:Buyer/en:LegalRegistrationIdentifier or en:Buyer/en:TradingName or en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email or en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:CountryCode or en:Buyer/en:PostalAddress/en:Region or en:Buyer/en:ElectronicAddress or en:Buyer/en:VATIdentifier">
              <ram:BuyerTradeParty>
                <xsl:for-each select="en:Buyer/en:Identifier[not(@schemeID)]">
                  <ram:ID>
                    <xsl:copy-of select="@schemeID"/>
                    <xsl:value-of select="."/>
                  </ram:ID>
                </xsl:for-each>
                <xsl:for-each select="en:Buyer/en:Identifier[@schemeID]">
                  <ram:GlobalID>
                    <xsl:copy-of select="@schemeID"/>
                    <xsl:value-of select="."/>
                  </ram:GlobalID>
                </xsl:for-each>
                <xsl:for-each select="en:Buyer/en:Name">
                  <ram:Name>
                    <xsl:value-of select="."/>
                  </ram:Name>
                </xsl:for-each>
                <xsl:if test="en:Buyer/en:LegalRegistrationIdentifier or en:Buyer/en:TradingName">
                  <ram:SpecifiedLegalOrganization>
                    <xsl:for-each select="en:Buyer/en:LegalRegistrationIdentifier">
                      <ram:ID>
                        <xsl:copy-of select="@schemeID"/>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                    <xsl:for-each select="en:Buyer/en:TradingName">
                      <ram:TradingBusinessName>
                        <xsl:value-of select="."/>
                      </ram:TradingBusinessName>
                    </xsl:for-each>
                  </ram:SpecifiedLegalOrganization>
                </xsl:if>
                <xsl:if test="en:Buyer/en:Contact/en:ContactPoint or en:Buyer/en:Contact/en:Telephone or en:Buyer/en:Contact/en:Email">
                  <ram:DefinedTradeContact>
                    <xsl:for-each select="en:Buyer/en:Contact/en:ContactPoint">
                      <ram:PersonName>
                        <xsl:value-of select="."/>
                      </ram:PersonName>
                    </xsl:for-each>
                    <xsl:if test="en:Buyer/en:Contact/en:Telephone">
                      <ram:TelephoneUniversalCommunication>
                        <xsl:for-each select="en:Buyer/en:Contact/en:Telephone">
                          <ram:CompleteNumber>
                            <xsl:value-of select="."/>
                          </ram:CompleteNumber>
                        </xsl:for-each>
                      </ram:TelephoneUniversalCommunication>
                    </xsl:if>
                    <xsl:if test="en:Buyer/en:Contact/en:Email">
                      <ram:EmailURIUniversalCommunication>
                        <xsl:for-each select="en:Buyer/en:Contact/en:Email">
                          <ram:URIID>
                            <xsl:value-of select="."/>
                          </ram:URIID>
                        </xsl:for-each>
                      </ram:EmailURIUniversalCommunication>
                    </xsl:if>
                  </ram:DefinedTradeContact>
                </xsl:if>
                <xsl:if test="en:Buyer/en:PostalAddress/en:PostCode or en:Buyer/en:PostalAddress/en:Line1 or en:Buyer/en:PostalAddress/en:Line2 or en:Buyer/en:PostalAddress/en:Line3 or en:Buyer/en:PostalAddress/en:City or en:Buyer/en:PostalAddress/en:CountryCode or en:Buyer/en:PostalAddress/en:Region">
                  <ram:PostalTradeAddress>
                    <xsl:for-each select="en:Buyer/en:PostalAddress/en:PostCode">
                      <ram:PostcodeCode>
                        <xsl:value-of select="."/>
                      </ram:PostcodeCode>
                    </xsl:for-each>
                    <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line1">
                      <ram:LineOne>
                        <xsl:value-of select="."/>
                      </ram:LineOne>
                    </xsl:for-each>
                    <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line2">
                      <ram:LineTwo>
                        <xsl:value-of select="."/>
                      </ram:LineTwo>
                    </xsl:for-each>
                    <xsl:for-each select="en:Buyer/en:PostalAddress/en:Line3">
                      <ram:LineThree>
                        <xsl:value-of select="."/>
                      </ram:LineThree>
                    </xsl:for-each>
                    <xsl:for-each select="en:Buyer/en:PostalAddress/en:City">
                      <ram:CityName>
                        <xsl:value-of select="."/>
                      </ram:CityName>
                    </xsl:for-each>
                    <xsl:for-each select="en:Buyer/en:PostalAddress/en:CountryCode">
                      <ram:CountryID>
                        <xsl:value-of select="."/>
                      </ram:CountryID>
                    </xsl:for-each>
                    <xsl:for-each select="en:Buyer/en:PostalAddress/en:Region">
                      <ram:CountrySubDivisionName>
                        <xsl:value-of select="."/>
                      </ram:CountrySubDivisionName>
                    </xsl:for-each>
                  </ram:PostalTradeAddress>
                </xsl:if>
                <xsl:if test="en:Buyer/en:ElectronicAddress">
                  <ram:URIUniversalCommunication>
                    <xsl:for-each select="en:Buyer/en:ElectronicAddress">
                      <ram:URIID>
                        <xsl:copy-of select="@schemeID"/>
                        <xsl:value-of select="."/>
                      </ram:URIID>
                    </xsl:for-each>
                  </ram:URIUniversalCommunication>
                </xsl:if>
                <xsl:if test="en:Buyer/en:VATIdentifier">
                  <ram:SpecifiedTaxRegistration>
                    <xsl:for-each select="en:Buyer/en:VATIdentifier">
                      <ram:ID>
                        <xsl:attribute name="schemeID" select="'VA'"/>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                  </ram:SpecifiedTaxRegistration>
                </xsl:if>
              </ram:BuyerTradeParty>
            </xsl:if>
            <xsl:if test="en:TaxRepresentative/en:Name or en:TaxRepresentative/en:PostalAddress/en:PostCode or en:TaxRepresentative/en:PostalAddress/en:Line1 or en:TaxRepresentative/en:PostalAddress/en:Line2 or en:TaxRepresentative/en:PostalAddress/en:Line3 or en:TaxRepresentative/en:PostalAddress/en:City or en:TaxRepresentative/en:PostalAddress/en:CountryCode or en:TaxRepresentative/en:PostalAddress/en:Region or en:TaxRepresentative/en:VATIdentifier">
              <ram:SellerTaxRepresentativeTradeParty>
                <xsl:for-each select="en:TaxRepresentative/en:Name">
                  <ram:Name>
                    <xsl:value-of select="."/>
                  </ram:Name>
                </xsl:for-each>
                <xsl:if test="en:TaxRepresentative/en:PostalAddress/en:PostCode or en:TaxRepresentative/en:PostalAddress/en:Line1 or en:TaxRepresentative/en:PostalAddress/en:Line2 or en:TaxRepresentative/en:PostalAddress/en:Line3 or en:TaxRepresentative/en:PostalAddress/en:City or en:TaxRepresentative/en:PostalAddress/en:CountryCode or en:TaxRepresentative/en:PostalAddress/en:Region">
                  <ram:PostalTradeAddress>
                    <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:PostCode">
                      <ram:PostcodeCode>
                        <xsl:value-of select="."/>
                      </ram:PostcodeCode>
                    </xsl:for-each>
                    <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line1">
                      <ram:LineOne>
                        <xsl:value-of select="."/>
                      </ram:LineOne>
                    </xsl:for-each>
                    <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line2">
                      <ram:LineTwo>
                        <xsl:value-of select="."/>
                      </ram:LineTwo>
                    </xsl:for-each>
                    <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Line3">
                      <ram:LineThree>
                        <xsl:value-of select="."/>
                      </ram:LineThree>
                    </xsl:for-each>
                    <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:City">
                      <ram:CityName>
                        <xsl:value-of select="."/>
                      </ram:CityName>
                    </xsl:for-each>
                    <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:CountryCode">
                      <ram:CountryID>
                        <xsl:value-of select="."/>
                      </ram:CountryID>
                    </xsl:for-each>
                    <xsl:for-each select="en:TaxRepresentative/en:PostalAddress/en:Region">
                      <ram:CountrySubDivisionName>
                        <xsl:value-of select="."/>
                      </ram:CountrySubDivisionName>
                    </xsl:for-each>
                  </ram:PostalTradeAddress>
                </xsl:if>
                <xsl:if test="en:TaxRepresentative/en:VATIdentifier">
                  <ram:SpecifiedTaxRegistration>
                    <xsl:for-each select="en:TaxRepresentative/en:VATIdentifier">
                      <ram:ID>
                        <xsl:attribute name="schemeID" select="'VA'"/>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                  </ram:SpecifiedTaxRegistration>
                </xsl:if>
              </ram:SellerTaxRepresentativeTradeParty>
            </xsl:if>
            <xsl:if test="en:SalesOrderReference">
              <ram:SellerOrderReferencedDocument>
                <xsl:for-each select="en:SalesOrderReference">
                  <ram:IssuerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:IssuerAssignedID>
                </xsl:for-each>
              </ram:SellerOrderReferencedDocument>
            </xsl:if>
            <xsl:if test="en:PurchaseOrderReference">
              <ram:BuyerOrderReferencedDocument>
                <xsl:for-each select="en:PurchaseOrderReference">
                  <ram:IssuerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:IssuerAssignedID>
                </xsl:for-each>
              </ram:BuyerOrderReferencedDocument>
            </xsl:if>
            <xsl:if test="en:ContractReference">
              <ram:ContractReferencedDocument>
                <xsl:for-each select="en:ContractReference">
                  <ram:IssuerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:IssuerAssignedID>
                </xsl:for-each>
              </ram:ContractReferencedDocument>
            </xsl:if>
            <xsl:if test="en:TenderOrLotReference">
              <ram:AdditionalReferencedDocument>
                <xsl:for-each select="en:TenderOrLotReference">
                  <ram:IssuerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:IssuerAssignedID>
                </xsl:for-each>
                <ram:TypeCode>50</ram:TypeCode>
              </ram:AdditionalReferencedDocument>
            </xsl:if>
            <xsl:if test="en:BilledObjectIdentifier or en:BilledObjectIdentifier/@schemeID">
              <ram:AdditionalReferencedDocument>
                <xsl:for-each select="en:BilledObjectIdentifier">
                  <ram:IssuerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:IssuerAssignedID>
                </xsl:for-each>
                <ram:TypeCode>130</ram:TypeCode>
                <xsl:for-each select="en:BilledObjectIdentifier/@schemeID">
                  <ram:ReferenceTypeCode>
                    <xsl:value-of select="."/>
                  </ram:ReferenceTypeCode>
                </xsl:for-each>
              </ram:AdditionalReferencedDocument>
            </xsl:if>
            <xsl:for-each select="en:SupportingDocument">
              <ram:AdditionalReferencedDocument>
                <xsl:for-each select="en:Reference">
                  <ram:IssuerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:IssuerAssignedID>
                </xsl:for-each>
                <xsl:for-each select="en:ExternalLocation">
                  <ram:URIID>
                    <xsl:value-of select="."/>
                  </ram:URIID>
                </xsl:for-each>
                <ram:TypeCode>916</ram:TypeCode>
                <xsl:for-each select="en:Description">
                  <ram:Name>
                    <xsl:value-of select="."/>
                  </ram:Name>
                </xsl:for-each>
                <xsl:for-each select="en:Attachment">
                  <ram:AttachmentBinaryObject>
                    <xsl:copy-of select="@filename | @mimeCode"/>
                    <xsl:value-of select="."/>
                  </ram:AttachmentBinaryObject>
                </xsl:for-each>
              </ram:AdditionalReferencedDocument>
            </xsl:for-each>
            <xsl:if test="en:ProjectReference">
              <ram:SpecifiedProcuringProject>
                <xsl:for-each select="en:ProjectReference">
                  <ram:ID>
                    <xsl:value-of select="."/>
                  </ram:ID>
                </xsl:for-each>
                <ram:Name>Project reference</ram:Name>
              </ram:SpecifiedProcuringProject>
            </xsl:if>
          </ram:ApplicableHeaderTradeAgreement>
        </xsl:if>
        <ram:ApplicableHeaderTradeDelivery>
          <xsl:if test="en:Delivery/en:LocationIdentifier[not(@schemeID)] or en:Delivery/en:LocationIdentifier[@schemeID] or en:Delivery/en:RecipientName or en:Delivery/en:Address/en:PostCode or en:Delivery/en:Address/en:Line1 or en:Delivery/en:Address/en:Line2 or en:Delivery/en:Address/en:Line3 or en:Delivery/en:Address/en:City or en:Delivery/en:Address/en:CountryCode or en:Delivery/en:Address/en:Region">
            <ram:ShipToTradeParty>
              <xsl:for-each select="en:Delivery/en:LocationIdentifier[not(@schemeID)]">
                <ram:ID>
                  <xsl:copy-of select="@schemeID"/>
                  <xsl:value-of select="."/>
                </ram:ID>
              </xsl:for-each>
              <xsl:for-each select="en:Delivery/en:LocationIdentifier[@schemeID]">
                <ram:GlobalID>
                  <xsl:copy-of select="@schemeID"/>
                  <xsl:value-of select="."/>
                </ram:GlobalID>
              </xsl:for-each>
              <xsl:for-each select="en:Delivery/en:RecipientName">
                <ram:Name>
                  <xsl:value-of select="."/>
                </ram:Name>
              </xsl:for-each>
              <xsl:if test="en:Delivery/en:Address/en:PostCode or en:Delivery/en:Address/en:Line1 or en:Delivery/en:Address/en:Line2 or en:Delivery/en:Address/en:Line3 or en:Delivery/en:Address/en:City or en:Delivery/en:Address/en:CountryCode or en:Delivery/en:Address/en:Region">
                <ram:PostalTradeAddress>
                  <xsl:for-each select="en:Delivery/en:Address/en:PostCode">
                    <ram:PostcodeCode>
                      <xsl:value-of select="."/>
                    </ram:PostcodeCode>
                  </xsl:for-each>
                  <xsl:for-each select="en:Delivery/en:Address/en:Line1">
                    <ram:LineOne>
                      <xsl:value-of select="."/>
                    </ram:LineOne>
                  </xsl:for-each>
                  <xsl:for-each select="en:Delivery/en:Address/en:Line2">
                    <ram:LineTwo>
                      <xsl:value-of select="."/>
                    </ram:LineTwo>
                  </xsl:for-each>
                  <xsl:for-each select="en:Delivery/en:Address/en:Line3">
                    <ram:LineThree>
                      <xsl:value-of select="."/>
                    </ram:LineThree>
                  </xsl:for-each>
                  <xsl:for-each select="en:Delivery/en:Address/en:City">
                    <ram:CityName>
                      <xsl:value-of select="."/>
                    </ram:CityName>
                  </xsl:for-each>
                  <xsl:for-each select="en:Delivery/en:Address/en:CountryCode">
                    <ram:CountryID>
                      <xsl:value-of select="."/>
                    </ram:CountryID>
                  </xsl:for-each>
                  <xsl:for-each select="en:Delivery/en:Address/en:Region">
                    <ram:CountrySubDivisionName>
                      <xsl:value-of select="."/>
                    </ram:CountrySubDivisionName>
                  </xsl:for-each>
                </ram:PostalTradeAddress>
              </xsl:if>
            </ram:ShipToTradeParty>
          </xsl:if>
          <xsl:if test="en:Delivery/en:ActualDeliveryDate">
            <ram:ActualDeliverySupplyChainEvent>
              <xsl:if test="en:Delivery/en:ActualDeliveryDate">
                <ram:OccurrenceDateTime>
                  <xsl:for-each select="en:Delivery/en:ActualDeliveryDate">
                    <udt:DateTimeString>
                      <xsl:attribute name="format" select="'102'"/>
                      <xsl:value-of select="translate(., '-', '')"/>
                    </udt:DateTimeString>
                  </xsl:for-each>
                </ram:OccurrenceDateTime>
              </xsl:if>
            </ram:ActualDeliverySupplyChainEvent>
          </xsl:if>
          <xsl:if test="en:DespatchAdviceReference">
            <ram:DespatchAdviceReferencedDocument>
              <xsl:for-each select="en:DespatchAdviceReference">
                <ram:IssuerAssignedID>
                  <xsl:value-of select="."/>
                </ram:IssuerAssignedID>
              </xsl:for-each>
            </ram:DespatchAdviceReferencedDocument>
          </xsl:if>
          <xsl:if test="en:ReceivingAdviceReference">
            <ram:ReceivingAdviceReferencedDocument>
              <xsl:for-each select="en:ReceivingAdviceReference">
                <ram:IssuerAssignedID>
                  <xsl:value-of select="."/>
                </ram:IssuerAssignedID>
              </xsl:for-each>
            </ram:ReceivingAdviceReferencedDocument>
          </xsl:if>
        </ram:ApplicableHeaderTradeDelivery>
        <xsl:if test="en:Delivery/en:BillingPeriod or en:Delivery/en:BillingPeriod/en:StartDate or en:Delivery/en:BillingPeriod/en:EndDate or en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier or en:PaymentInstructions/en:RemittanceInformation or en:TaxCurrencyCode or en:DocumentCurrencyCode or en:Payee/en:Identifier[not(@schemeID)] or en:Payee/en:Identifier[@schemeID] or en:Payee/en:Name or en:Payee/en:LegalRegistrationIdentifier or en:PaymentInstructions or en:VATBreakdown or en:DocumentAllowance or en:DocumentCharge or en:PaymentTerms or en:PaymentDueDate or en:PaymentInstructions/en:DirectDebit/en:MandateReference or en:DocumentTotals/en:LineNetTotal or en:DocumentTotals/en:ChargeTotal or en:DocumentTotals/en:AllowanceTotal or en:DocumentTotals/en:TotalWithoutVAT or en:DocumentTotals/en:VATTotal or en:DocumentTotals/en:VATTotalInAccountingCurrency or en:DocumentTotals/en:RoundingAmount or en:DocumentTotals/en:TotalWithVAT or en:DocumentTotals/en:PaidAmount or en:DocumentTotals/en:AmountDue or en:PrecedingDocument or en:BuyerAccountingReference">
          <ram:ApplicableHeaderTradeSettlement>
            <xsl:for-each select="en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier">
              <ram:CreditorReferenceID>
                <xsl:value-of select="."/>
              </ram:CreditorReferenceID>
            </xsl:for-each>
            <xsl:for-each select="en:PaymentInstructions/en:RemittanceInformation">
              <ram:PaymentReference>
                <xsl:value-of select="."/>
              </ram:PaymentReference>
            </xsl:for-each>
            <xsl:for-each select="en:TaxCurrencyCode">
              <ram:TaxCurrencyCode>
                <xsl:value-of select="."/>
              </ram:TaxCurrencyCode>
            </xsl:for-each>
            <xsl:for-each select="en:DocumentCurrencyCode">
              <ram:InvoiceCurrencyCode>
                <xsl:value-of select="."/>
              </ram:InvoiceCurrencyCode>
            </xsl:for-each>
            <xsl:if test="en:Payee/en:Identifier[not(@schemeID)] or en:Payee/en:Identifier[@schemeID] or en:Payee/en:Name or en:Payee/en:LegalRegistrationIdentifier">
              <ram:PayeeTradeParty>
                <xsl:for-each select="en:Payee/en:Identifier[not(@schemeID)]">
                  <ram:ID>
                    <xsl:copy-of select="@schemeID"/>
                    <xsl:value-of select="."/>
                  </ram:ID>
                </xsl:for-each>
                <xsl:for-each select="en:Payee/en:Identifier[@schemeID]">
                  <ram:GlobalID>
                    <xsl:copy-of select="@schemeID"/>
                    <xsl:value-of select="."/>
                  </ram:GlobalID>
                </xsl:for-each>
                <xsl:for-each select="en:Payee/en:Name">
                  <ram:Name>
                    <xsl:value-of select="."/>
                  </ram:Name>
                </xsl:for-each>
                <xsl:if test="en:Payee/en:LegalRegistrationIdentifier">
                  <ram:SpecifiedLegalOrganization>
                    <xsl:for-each select="en:Payee/en:LegalRegistrationIdentifier">
                      <ram:ID>
                        <xsl:copy-of select="@schemeID"/>
                        <xsl:value-of select="."/>
                      </ram:ID>
                    </xsl:for-each>
                  </ram:SpecifiedLegalOrganization>
                </xsl:if>
              </ram:PayeeTradeParty>
            </xsl:if>
            <xsl:call-template name="to-cii-payment-means">
              <xsl:with-param name="root" select="'CrossIndustryInvoice'"/>
            </xsl:call-template>
            <xsl:for-each select="en:VATBreakdown">
              <ram:ApplicableTradeTax>
                <xsl:for-each select="en:VATAmount">
                  <ram:CalculatedAmount>
                    <xsl:value-of select="."/>
                  </ram:CalculatedAmount>
                </xsl:for-each>
                <ram:TypeCode>VAT</ram:TypeCode>
                <xsl:for-each select="en:ExemptionReason">
                  <ram:ExemptionReason>
                    <xsl:value-of select="."/>
                  </ram:ExemptionReason>
                </xsl:for-each>
                <xsl:for-each select="en:TaxableAmount">
                  <ram:BasisAmount>
                    <xsl:value-of select="."/>
                  </ram:BasisAmount>
                </xsl:for-each>
                <xsl:for-each select="en:VATCategoryCode">
                  <ram:CategoryCode>
                    <xsl:value-of select="."/>
                  </ram:CategoryCode>
                </xsl:for-each>
                <xsl:for-each select="en:ExemptionReasonCode">
                  <ram:ExemptionReasonCode>
                    <xsl:value-of select="."/>
                  </ram:ExemptionReasonCode>
                </xsl:for-each>
                <xsl:if test="../en:TaxPointDate[not(current()/preceding-sibling::en:VATBreakdown)]">
                  <ram:TaxPointDate>
                    <xsl:for-each select="../en:TaxPointDate[not(current()/preceding-sibling::en:VATBreakdown)]">
                      <udt:DateString>
                        <xsl:attribute name="format" select="'102'"/>
                        <xsl:value-of select="translate(., '-', '')"/>
                      </udt:DateString>
                    </xsl:for-each>
                  </ram:TaxPointDate>
                </xsl:if>
                <xsl:for-each select="../en:TaxPointDateCode[not(current()/preceding-sibling::en:VATBreakdown)]">
                  <ram:DueDateTypeCode>
                    <xsl:value-of select="if (. = '3') then '5' else if (. = '35') then '29' else if (. = '432') then '72' else string(.)"/>
                  </ram:DueDateTypeCode>
                </xsl:for-each>
                <xsl:for-each select="en:VATRate">
                  <ram:RateApplicablePercent>
                    <xsl:value-of select="."/>
                  </ram:RateApplicablePercent>
                </xsl:for-each>
              </ram:ApplicableTradeTax>
            </xsl:for-each>
            <xsl:if test="en:Delivery/en:BillingPeriod or en:Delivery/en:BillingPeriod/en:StartDate or en:Delivery/en:BillingPeriod/en:EndDate">
              <ram:BillingSpecifiedPeriod>
                <xsl:if test="en:Delivery/en:BillingPeriod/en:StartDate">
                  <ram:StartDateTime>
                    <xsl:for-each select="en:Delivery/en:BillingPeriod/en:StartDate">
                      <udt:DateTimeString>
                        <xsl:attribute name="format" select="'102'"/>
                        <xsl:value-of select="translate(., '-', '')"/>
                      </udt:DateTimeString>
                    </xsl:for-each>
                  </ram:StartDateTime>
                </xsl:if>
                <xsl:if test="en:Delivery/en:BillingPeriod/en:EndDate">
                  <ram:EndDateTime>
                    <xsl:for-each select="en:Delivery/en:BillingPeriod/en:EndDate">
                      <udt:DateTimeString>
                        <xsl:attribute name="format" select="'102'"/>
                        <xsl:value-of select="translate(., '-', '')"/>
                      </udt:DateTimeString>
                    </xsl:for-each>
                  </ram:EndDateTime>
                </xsl:if>
              </ram:BillingSpecifiedPeriod>
            </xsl:if>
            <xsl:for-each select="en:DocumentAllowance">
              <ram:SpecifiedTradeAllowanceCharge>
                <ram:ChargeIndicator>
                  <udt:Indicator>false</udt:Indicator>
                </ram:ChargeIndicator>
                <xsl:for-each select="en:Percentage">
                  <ram:CalculationPercent>
                    <xsl:value-of select="."/>
                  </ram:CalculationPercent>
                </xsl:for-each>
                <xsl:for-each select="en:BaseAmount">
                  <ram:BasisAmount>
                    <xsl:value-of select="."/>
                  </ram:BasisAmount>
                </xsl:for-each>
                <xsl:for-each select="en:Amount">
                  <ram:ActualAmount>
                    <xsl:value-of select="."/>
                  </ram:ActualAmount>
                </xsl:for-each>
                <xsl:for-each select="en:ReasonCode">
                  <ram:ReasonCode>
                    <xsl:value-of select="."/>
                  </ram:ReasonCode>
                </xsl:for-each>
                <xsl:for-each select="en:Reason">
                  <ram:Reason>
                    <xsl:value-of select="."/>
                  </ram:Reason>
                </xsl:for-each>
                <xsl:if test="en:VATCategoryCode or en:VATRate">
                  <ram:CategoryTradeTax>
                    <ram:TypeCode>VAT</ram:TypeCode>
                    <xsl:for-each select="en:VATCategoryCode">
                      <ram:CategoryCode>
                        <xsl:value-of select="."/>
                      </ram:CategoryCode>
                    </xsl:for-each>
                    <xsl:for-each select="en:VATRate">
                      <ram:RateApplicablePercent>
                        <xsl:value-of select="."/>
                      </ram:RateApplicablePercent>
                    </xsl:for-each>
                  </ram:CategoryTradeTax>
                </xsl:if>
              </ram:SpecifiedTradeAllowanceCharge>
            </xsl:for-each>
            <xsl:for-each select="en:DocumentCharge">
              <ram:SpecifiedTradeAllowanceCharge>
                <ram:ChargeIndicator>
                  <udt:Indicator>true</udt:Indicator>
                </ram:ChargeIndicator>
                <xsl:for-each select="en:Percentage">
                  <ram:CalculationPercent>
                    <xsl:value-of select="."/>
                  </ram:CalculationPercent>
                </xsl:for-each>
                <xsl:for-each select="en:BaseAmount">
                  <ram:BasisAmount>
                    <xsl:value-of select="."/>
                  </ram:BasisAmount>
                </xsl:for-each>
                <xsl:for-each select="en:Amount">
                  <ram:ActualAmount>
                    <xsl:value-of select="."/>
                  </ram:ActualAmount>
                </xsl:for-each>
                <xsl:for-each select="en:ReasonCode">
                  <ram:ReasonCode>
                    <xsl:value-of select="."/>
                  </ram:ReasonCode>
                </xsl:for-each>
                <xsl:for-each select="en:Reason">
                  <ram:Reason>
                    <xsl:value-of select="."/>
                  </ram:Reason>
                </xsl:for-each>
                <xsl:if test="en:VATCategoryCode or en:VATRate">
                  <ram:CategoryTradeTax>
                    <ram:TypeCode>VAT</ram:TypeCode>
                    <xsl:for-each select="en:VATCategoryCode">
                      <ram:CategoryCode>
                        <xsl:value-of select="."/>
                      </ram:CategoryCode>
                    </xsl:for-each>
                    <xsl:for-each select="en:VATRate">
                      <ram:RateApplicablePercent>
                        <xsl:value-of select="."/>
                      </ram:RateApplicablePercent>
                    </xsl:for-each>
                  </ram:CategoryTradeTax>
                </xsl:if>
              </ram:SpecifiedTradeAllowanceCharge>
            </xsl:for-each>
            <xsl:if test="en:PaymentTerms or en:PaymentDueDate or en:PaymentInstructions/en:DirectDebit/en:MandateReference">
              <ram:SpecifiedTradePaymentTerms>
                <xsl:for-each select="en:PaymentTerms">
                  <ram:Description>
                    <xsl:value-of select="."/>
                  </ram:Description>
                </xsl:for-each>
                <xsl:if test="en:PaymentDueDate">
                  <ram:DueDateDateTime>
                    <xsl:for-each select="en:PaymentDueDate">
                      <udt:DateTimeString>
                        <xsl:attribute name="format" select="'102'"/>
                        <xsl:value-of select="translate(., '-', '')"/>
                      </udt:DateTimeString>
                    </xsl:for-each>
                  </ram:DueDateDateTime>
                </xsl:if>
                <xsl:for-each select="en:PaymentInstructions/en:DirectDebit/en:MandateReference">
                  <ram:DirectDebitMandateID>
                    <xsl:value-of select="."/>
                  </ram:DirectDebitMandateID>
                </xsl:for-each>
              </ram:SpecifiedTradePaymentTerms>
            </xsl:if>
            <xsl:if test="en:DocumentTotals/en:LineNetTotal or en:DocumentTotals/en:ChargeTotal or en:DocumentTotals/en:AllowanceTotal or en:DocumentTotals/en:TotalWithoutVAT or en:DocumentTotals/en:VATTotal or en:DocumentTotals/en:VATTotalInAccountingCurrency or en:DocumentTotals/en:RoundingAmount or en:DocumentTotals/en:TotalWithVAT or en:DocumentTotals/en:PaidAmount or en:DocumentTotals/en:AmountDue">
              <ram:SpecifiedTradeSettlementHeaderMonetarySummation>
                <xsl:for-each select="en:DocumentTotals/en:LineNetTotal">
                  <ram:LineTotalAmount>
                    <xsl:value-of select="."/>
                  </ram:LineTotalAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:ChargeTotal">
                  <ram:ChargeTotalAmount>
                    <xsl:value-of select="."/>
                  </ram:ChargeTotalAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:AllowanceTotal">
                  <ram:AllowanceTotalAmount>
                    <xsl:value-of select="."/>
                  </ram:AllowanceTotalAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:TotalWithoutVAT">
                  <ram:TaxBasisTotalAmount>
                    <xsl:value-of select="."/>
                  </ram:TaxBasisTotalAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:VATTotal">
                  <ram:TaxTotalAmount>
                    <xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>
                    <xsl:value-of select="."/>
                  </ram:TaxTotalAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:VATTotalInAccountingCurrency">
                  <ram:TaxTotalAmount>
                    <xsl:attribute name="currencyID" select="/*/en:TaxCurrencyCode"/>
                    <xsl:value-of select="."/>
                  </ram:TaxTotalAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:RoundingAmount">
                  <ram:RoundingAmount>
                    <xsl:value-of select="."/>
                  </ram:RoundingAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:TotalWithVAT">
                  <ram:GrandTotalAmount>
                    <xsl:value-of select="."/>
                  </ram:GrandTotalAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:PaidAmount">
                  <ram:TotalPrepaidAmount>
                    <xsl:value-of select="."/>
                  </ram:TotalPrepaidAmount>
                </xsl:for-each>
                <xsl:for-each select="en:DocumentTotals/en:AmountDue">
                  <ram:DuePayableAmount>
                    <xsl:value-of select="."/>
                  </ram:DuePayableAmount>
                </xsl:for-each>
              </ram:SpecifiedTradeSettlementHeaderMonetarySummation>
            </xsl:if>
            <xsl:for-each select="en:PrecedingDocument">
              <ram:InvoiceReferencedDocument>
                <xsl:for-each select="en:Reference">
                  <ram:IssuerAssignedID>
                    <xsl:value-of select="."/>
                  </ram:IssuerAssignedID>
                </xsl:for-each>
                <xsl:if test="en:IssueDate">
                  <ram:FormattedIssueDateTime>
                    <xsl:for-each select="en:IssueDate">
                      <qdt:DateTimeString>
                        <xsl:attribute name="format" select="'102'"/>
                        <xsl:value-of select="translate(., '-', '')"/>
                      </qdt:DateTimeString>
                    </xsl:for-each>
                  </ram:FormattedIssueDateTime>
                </xsl:if>
              </ram:InvoiceReferencedDocument>
            </xsl:for-each>
            <xsl:if test="en:BuyerAccountingReference">
              <ram:ReceivableSpecifiedTradeAccountingAccount>
                <xsl:for-each select="en:BuyerAccountingReference">
                  <ram:ID>
                    <xsl:value-of select="."/>
                  </ram:ID>
                </xsl:for-each>
              </ram:ReceivableSpecifiedTradeAccountingAccount>
            </xsl:if>
          </ram:ApplicableHeaderTradeSettlement>
        </xsl:if>
      </rsm:SupplyChainTradeTransaction>
    </xsl:element>
  </xsl:template>
</xsl:stylesheet>
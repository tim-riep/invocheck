<?xml version="1.0" encoding="UTF-8"?><!--
  Checks of BillingDocument documents before the mapping to UN/CEFACT CII D16B CrossIndustryInvoice. The result is an SVRL report.

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:qdt="urn:un:unece:uncefact:data:standard:QualifiedDataType:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100" xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="2.0" exclude-result-prefixes="en rsm qdt ram udt">
  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>
  <xsl:template match="/">
    <svrl:schematron-output xmlns:svrl="http://purl.oclc.org/dsdl/svrl" title="Checks of BillingDocument before the CII mapping">
      <xsl:for-each select="/en:BillingDocument/en:PrecedingDocument[position() gt 1]">
        <svrl:failed-assert id="CII-EXP-0" role="fatal" test="count(en:PrecedingDocument) le 1">
          <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
          <svrl:text xml:lang="en">
            <xsl:value-of select="concat('BG-3: ', local-name(), ' occurs more than once, but UN/CEFACT CII D16B CrossIndustryInvoice can hold it only once (rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument).')"/>
          </svrl:text>
          <svrl:text xml:lang="de">
            <xsl:value-of select="concat('BG-3: ', local-name(), ' kommt mehrfach vor, UN/CEFACT CII D16B CrossIndustryInvoice kann es aber nur einmal aufnehmen (rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument).')"/>
          </svrl:text>
        </svrl:failed-assert>
      </xsl:for-each>
      <xsl:for-each select="/en:BillingDocument">
        <xsl:if test="not(every $p in en:Line/en:PriceDetails[en:PriceDiscount] satisfies $p/en:GrossPrice)">
          <svrl:failed-assert id="CII-EXP-1" location="/{name()}" test="every $p in en:Line/en:PriceDetails[en:PriceDiscount] satisfies $p/en:GrossPrice">
            <svrl:text xml:lang="en">BT-147: CII holds an item price discount only with the gross price (BT-148), as ram:GrossPriceProductTradePrice requires ram:ChargeAmount.</svrl:text>
            <svrl:text xml:lang="de">BT-147: CII kann einen Artikelpreisnachlass nur zusammen mit dem Bruttopreis (BT-148) aufnehmen, da ram:GrossPriceProductTradePrice ein ram:ChargeAmount verlangt.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
      </xsl:for-each>
    </svrl:schematron-output>
  </xsl:template>
</xsl:stylesheet>
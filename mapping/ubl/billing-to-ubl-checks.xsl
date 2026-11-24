<?xml version="1.0" encoding="UTF-8"?><!--
  Checks of BillingDocument documents before the mapping to UBL 2.1 Invoice and CreditNote. The result is an SVRL report.

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2" xmlns:cn="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2" xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe" xmlns:inv="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="2.0" exclude-result-prefixes="en inv cn cac cbc">
  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>
  <xsl:template match="/">
    <svrl:schematron-output xmlns:svrl="http://purl.oclc.org/dsdl/svrl" title="Checks of BillingDocument before the UBL mapping">
      <xsl:for-each select="/en:BillingDocument">
        <xsl:if test="not(not(en:DocumentTypeCode = ('81', '83', '261', '262', '296', '308', '381', '396', '420', '458', '502', '503', '532') and en:PaymentDueDate and not(en:PaymentInstructions)))">
          <svrl:failed-assert id="UBL-EXP-1" location="/{name()}" test="not(en:DocumentTypeCode = ('81', '83', '261', '262', '296', '308', '381', '396', '420', '458', '502', '503', '532') and en:PaymentDueDate and not(en:PaymentInstructions))">
            <svrl:text xml:lang="en">BT-9: a UBL CreditNote holds the payment due date only in cac:PaymentMeans, which requires payment instructions (BG-16) with a payment means code (BT-81).</svrl:text>
            <svrl:text xml:lang="de">BT-9: Eine UBL-CreditNote kann das Fälligkeitsdatum nur in cac:PaymentMeans aufnehmen, was Zahlungsanweisungen (BG-16) mit einem Zahlungsartcode (BT-81) voraussetzt.</svrl:text>
          </svrl:failed-assert>
        </xsl:if>
        <xsl:for-each select="en:PaymentInstructions">
          <xsl:if test="not(exists(en:PaymentMeansCode) or empty(en:RemittanceInformation | en:DirectDebit/en:MandateReference))">
            <svrl:failed-assert id="UBL-EXP-2" test="exists(en:PaymentMeansCode) or empty(en:RemittanceInformation | en:DirectDebit/en:MandateReference)">
              <xsl:attribute name="location" select="string-join((for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), self::attribute()/concat('/@', name())), '')"/>
              <svrl:text xml:lang="en">BT-83, BT-89: UBL holds the remittance information and the mandate reference only in cac:PaymentMeans, which requires a payment means code (BT-81).</svrl:text>
              <svrl:text xml:lang="de">BT-83, BT-89: UBL kann Verwendungszweck und Mandatsreferenz nur in cac:PaymentMeans aufnehmen, was einen Zahlungsartcode (BT-81) voraussetzt.</svrl:text>
            </svrl:failed-assert>
          </xsl:if>
        </xsl:for-each>
      </xsl:for-each>
    </svrl:schematron-output>
  </xsl:template>
</xsl:stylesheet>
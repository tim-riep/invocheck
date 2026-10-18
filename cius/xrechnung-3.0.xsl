<?xml version="1.0" encoding="UTF-8"?>
<!--
  Rules of the CIUS XRechnung 3.0.2 beyond EN 16931, reported as SVRL.
  invocheck runs them on invoices whose specification identifier (BT-24) is
  urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0.

  So far: the rules taken over from Peppol BIS Billing 3.0 (chapter 12.5 of
  the specification XRechnung 3.0.2), with their original identifiers.

  The stylesheet runs twice:
  - pass="syntax" on the original document (UBL, CII or BillingDocument):
    PEPPOL-EN16931-R008, no empty elements;
  - pass="semantic" on the BillingDocument: all other rules. The parameter
    syntax (ubl, cii, billing) names the syntax of the original document.
    PEPPOL-EN16931-R120 is not checked for CII, as in XRechnung, because of
    ambiguities of the syntax binding.

  The rules follow the Schematron of KoSIT for XRechnung 3.0.2 (release
  2.1.0): for CII they are warnings there, for UBL errors, and so they are
  here, by the syntax of the original document. Amounts are compared with
  a tolerance of 0.02, 0.5 for HUF. Values that are no numbers or dates are
  left to the schema.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet version="2.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns:xs="http://www.w3.org/2001/XMLSchema"
    xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe"
    xmlns:svrl="http://purl.oclc.org/dsdl/svrl"
    xmlns:c="urn:riep-tech:invocheck-cius"
    exclude-result-prefixes="xs en c">

  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>

  <xsl:param name="pass" select="'semantic'"/>
  <xsl:param name="syntax" select="'billing'"/>

  <xsl:variable name="flag" select="if ($syntax = 'cii') then 'warning' else 'fatal'"/>
  <xsl:variable name="slack" select="if (normalize-space(/*/*:DocumentCurrencyCode) = 'HUF') then 0.5 else 0.02" as="xs:decimal"/>

  <!-- ===== Helpers ===== -->

  <!-- The path of a node with the names as written, /Invoice[1]/cbc:Note[2]. -->
  <xsl:function name="c:path" as="xs:string">
    <xsl:param name="node" as="element()"/>
    <xsl:sequence select="string-join(for $n in $node/ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), '')"/>
  </xsl:function>

  <xsl:function name="c:num" as="xs:boolean">
    <xsl:param name="n" as="item()*"/>
    <xsl:sequence select="count($n) = 1 and string($n) castable as xs:decimal"/>
  </xsl:function>

  <xsl:function name="c:dec" as="xs:decimal">
    <xsl:param name="n" as="item()"/>
    <xsl:sequence select="xs:decimal(string($n))"/>
  </xsl:function>

  <xsl:function name="c:date" as="xs:boolean">
    <xsl:param name="n" as="item()*"/>
    <xsl:sequence select="count($n) = 1 and string($n) castable as xs:date"/>
  </xsl:function>

  <!--
    Whether the amount given a lies within the slack around the computed b,
    in the form of u:slack of KoSIT, so that decimal rounding at the bounds
    comes out the same.
  -->
  <xsl:function name="c:near" as="xs:boolean">
    <xsl:param name="a" as="xs:decimal"/>
    <xsl:param name="b" as="xs:decimal"/>
    <xsl:param name="slack" as="xs:decimal"/>
    <xsl:sequence select="xs:decimal($a + $slack) ge $b and xs:decimal($a - $slack) le $b"/>
  </xsl:function>

  <!-- A failed rule, with the text in German and English. -->
  <xsl:template name="fail">
    <xsl:param name="rule" as="xs:string"/>
    <xsl:param name="at" as="element()"/>
    <xsl:param name="de" as="xs:string"/>
    <xsl:param name="en" as="xs:string"/>
    <svrl:failed-assert id="{$rule}" flag="{$flag}" location="{c:path($at)}">
      <svrl:text xml:lang="de"><xsl:value-of select="$de"/></svrl:text>
      <svrl:text xml:lang="en"><xsl:value-of select="$en"/></svrl:text>
    </svrl:failed-assert>
  </xsl:template>

  <!-- ===== Report ===== -->

  <xsl:template match="/">
    <svrl:schematron-output title="XRechnung 3.0.2">
      <xsl:choose>
        <xsl:when test="$pass = 'syntax'">
          <xsl:call-template name="syntax"/>
        </xsl:when>
        <xsl:otherwise>
          <xsl:apply-templates select="en:BillingDocument"/>
        </xsl:otherwise>
      </xsl:choose>
    </svrl:schematron-output>
  </xsl:template>

  <!-- ===== Rules on the original document ===== -->

  <xsl:template name="syntax">
    <!-- CII requires ram:ApplicableHeaderTradeDelivery even without content. -->
    <xsl:for-each select="//*[not(*) and normalize-space(.) = '']
        [not($syntax = 'cii' and local-name() = 'ApplicableHeaderTradeDelivery')]">
      <xsl:call-template name="fail">
        <xsl:with-param name="rule" select="'PEPPOL-EN16931-R008'"/>
        <xsl:with-param name="at" select="."/>
        <xsl:with-param name="de" select="concat('Ein Dokument darf keine leeren Elemente enthalten: ', name(), ' ist leer.')"/>
        <xsl:with-param name="en" select="concat('A document must not contain empty elements: ', name(), ' is empty.')"/>
      </xsl:call-template>
    </xsl:for-each>
  </xsl:template>

  <!-- ===== Rules on the BillingDocument ===== -->

  <xsl:template match="en:BillingDocument">
    <!-- R001 -->
    <xsl:if test="not(en:ProcessControl/en:BusinessProcess)">
      <xsl:call-template name="fail">
        <xsl:with-param name="rule" select="'PEPPOL-EN16931-R001'"/>
        <xsl:with-param name="at" select="(en:ProcessControl, .)[1]"/>
        <xsl:with-param name="de" select="'Das Element &quot;Business process type&quot; (BT-23) muss übermittelt werden.'"/>
        <xsl:with-param name="en" select="'Business process type (BT-23) must be provided.'"/>
      </xsl:call-template>
    </xsl:if>
    <!-- R005 -->
    <xsl:for-each select="en:TaxCurrencyCode[normalize-space(.) = normalize-space(../en:DocumentCurrencyCode)]">
      <xsl:call-template name="fail">
        <xsl:with-param name="rule" select="'PEPPOL-EN16931-R005'"/>
        <xsl:with-param name="at" select="."/>
        <xsl:with-param name="de" select="'Der Code der Buchungswährung der USt (BT-6) muss sich vom Code der Rechnungswährung (BT-5) unterscheiden.'"/>
        <xsl:with-param name="en" select="'VAT accounting currency code (BT-6) must be different from invoice currency code (BT-5) when provided.'"/>
      </xsl:call-template>
    </xsl:for-each>
    <!-- R010 -->
    <xsl:for-each select="en:Buyer[not(en:ElectronicAddress)]">
      <xsl:call-template name="fail">
        <xsl:with-param name="rule" select="'PEPPOL-EN16931-R010'"/>
        <xsl:with-param name="at" select="."/>
        <xsl:with-param name="de" select="'Das Element &quot;Buyer electronic address&quot; (BT-49) muss übermittelt werden.'"/>
        <xsl:with-param name="en" select="'Buyer electronic address (BT-49) must be provided.'"/>
      </xsl:call-template>
    </xsl:for-each>
    <!-- R020 -->
    <xsl:for-each select="en:Seller[not(en:ElectronicAddress)]">
      <xsl:call-template name="fail">
        <xsl:with-param name="rule" select="'PEPPOL-EN16931-R020'"/>
        <xsl:with-param name="at" select="."/>
        <xsl:with-param name="de" select="'Das Element &quot;Seller electronic address&quot; (BT-34) muss übermittelt werden.'"/>
        <xsl:with-param name="en" select="'Seller electronic address (BT-34) must be provided.'"/>
      </xsl:call-template>
    </xsl:for-each>
    <!-- R040, R041, R042: allowances and charges of the document and the lines -->
    <xsl:for-each select="en:DocumentAllowance | en:DocumentCharge | en:Line/en:Allowance | en:Line/en:Charge">
      <xsl:variable name="what" select="concat(if (local-name() = ('DocumentAllowance', 'Allowance')) then 'Nachlass' else 'Abgabe', if (parent::en:Line) then ' der Position' else ' auf Dokumentebene')"/>
      <xsl:variable name="group" select="if (self::en:DocumentAllowance) then 'BG-20' else if (self::en:DocumentCharge) then 'BG-21' else if (self::en:Allowance) then 'BG-27' else 'BG-28'"/>
      <!-- A missing amount counts as 0, as at KoSIT. -->
      <xsl:if test="c:num(en:BaseAmount) and c:num(en:Percentage) and (empty(en:Amount) or c:num(en:Amount))
          and not(c:near(if (en:Amount) then c:dec(en:Amount) else 0, c:dec(en:BaseAmount) * c:dec(en:Percentage) div 100, $slack))">
        <xsl:call-template name="fail">
          <xsl:with-param name="rule" select="'PEPPOL-EN16931-R040'"/>
          <xsl:with-param name="at" select="(en:Amount, .)[1]"/>
          <xsl:with-param name="de" select="concat('Der Betrag ', (en:Amount, '0')[1], ' (', $what, ', ', $group, ') entspricht nicht dem Hundertsten des Basisbetrags ', en:BaseAmount, ' multipliziert mit dem Prozentsatz ', en:Percentage, '.')"/>
          <xsl:with-param name="en" select="concat('The amount ', (en:Amount, '0')[1], ' (', $group, ') must equal the base amount ', en:BaseAmount, ' * percentage ', en:Percentage, ' / 100.')"/>
        </xsl:call-template>
      </xsl:if>
      <xsl:if test="en:Percentage and not(en:BaseAmount)">
        <xsl:call-template name="fail">
          <xsl:with-param name="rule" select="'PEPPOL-EN16931-R041'"/>
          <xsl:with-param name="at" select="en:Percentage"/>
          <xsl:with-param name="de" select="concat('Der Basisbetrag (', $what, ', ', $group, ') muss übermittelt werden, wenn ein Prozentsatz übermittelt wird.')"/>
          <xsl:with-param name="en" select="concat('The base amount (', $group, ') must be provided when a percentage is provided.')"/>
        </xsl:call-template>
      </xsl:if>
      <xsl:if test="en:BaseAmount and not(en:Percentage)">
        <xsl:call-template name="fail">
          <xsl:with-param name="rule" select="'PEPPOL-EN16931-R042'"/>
          <xsl:with-param name="at" select="en:BaseAmount"/>
          <xsl:with-param name="de" select="concat('Der Prozentsatz (', $what, ', ', $group, ') muss übermittelt werden, wenn ein Basisbetrag übermittelt wird.')"/>
          <xsl:with-param name="en" select="concat('The percentage (', $group, ') must be provided when a base amount is provided.')"/>
        </xsl:call-template>
      </xsl:if>
    </xsl:for-each>
    <!-- R046 -->
    <xsl:for-each select="en:Line/en:PriceDetails[c:num(en:GrossPrice) and c:num(en:NetPrice) and (empty(en:PriceDiscount) or c:num(en:PriceDiscount))]">
      <xsl:if test="c:dec(en:NetPrice) ne c:dec(en:GrossPrice) - (if (en:PriceDiscount) then c:dec(en:PriceDiscount) else 0)">
        <xsl:call-template name="fail">
          <xsl:with-param name="rule" select="'PEPPOL-EN16931-R046'"/>
          <xsl:with-param name="at" select="en:NetPrice"/>
          <xsl:with-param name="de" select="concat('Der Nettopreis ', en:NetPrice, ' (BT-146) entspricht nicht dem Bruttopreis ', en:GrossPrice, ' (BT-148) abzüglich des Preisnachlasses ', (en:PriceDiscount, '0')[1], ' (BT-147).')"/>
          <xsl:with-param name="en" select="concat('Item net price ', en:NetPrice, ' (BT-146) must equal item gross price ', en:GrossPrice, ' (BT-148) less item price discount ', (en:PriceDiscount, '0')[1], ' (BT-147).')"/>
        </xsl:call-template>
      </xsl:if>
    </xsl:for-each>
    <!-- R055: with a VAT accounting currency, both totals with the same sign. -->
    <xsl:for-each select="en:DocumentTotals[../en:TaxCurrencyCode and c:num(en:VATTotal)
        and (empty(en:VATTotalInAccountingCurrency) or c:num(en:VATTotalInAccountingCurrency))]">
      <xsl:variable name="a" select="c:dec(en:VATTotal)"/>
      <xsl:variable name="b" select="if (en:VATTotalInAccountingCurrency) then c:dec(en:VATTotalInAccountingCurrency) else ()"/>
      <xsl:if test="not(exists($b) and (($a ge 0 and $b ge 0) or ($a le 0 and $b le 0)))">
        <xsl:call-template name="fail">
          <xsl:with-param name="rule" select="'PEPPOL-EN16931-R055'"/>
          <xsl:with-param name="at" select="(en:VATTotalInAccountingCurrency, en:VATTotal)[1]"/>
          <xsl:with-param name="de" select="'Der Umsatzsteuerbetrag (BT-110) und der Umsatzsteuerbetrag in Buchungswährung (BT-111) müssen dasselbe Vorzeichen haben.'"/>
          <xsl:with-param name="en" select="'Invoice total VAT amount (BT-110) and invoice total VAT amount in accounting currency (BT-111) must have the same operational sign.'"/>
        </xsl:call-template>
      </xsl:if>
    </xsl:for-each>
    <!-- R061: direct debit by its payment means code -->
    <xsl:for-each select="en:PaymentInstructions[normalize-space(en:PaymentMeansCode) = ('49', '59') and not(en:DirectDebit/en:MandateReference)]">
      <xsl:call-template name="fail">
        <xsl:with-param name="rule" select="'PEPPOL-EN16931-R061'"/>
        <xsl:with-param name="at" select="(en:DirectDebit, en:PaymentMeansCode)[1]"/>
        <xsl:with-param name="de" select="'Die Mandatsreferenz (BT-89) muss für eine Lastschrift (Zahlungsart 49 oder 59, BG-19) übermittelt werden.'"/>
        <xsl:with-param name="en" select="'Mandate reference (BT-89) must be provided for direct debit (payment means 49 or 59, BG-19).'"/>
      </xsl:call-template>
    </xsl:for-each>
    <!-- R110, R111 -->
    <xsl:variable name="start" select="en:Delivery/en:BillingPeriod/en:StartDate[c:date(.)]"/>
    <xsl:variable name="end" select="en:Delivery/en:BillingPeriod/en:EndDate[c:date(.)]"/>
    <xsl:for-each select="en:Line/en:BillingPeriod/en:StartDate[c:date(.)]">
      <xsl:if test="$start and xs:date(.) lt xs:date($start)">
        <xsl:call-template name="fail">
          <xsl:with-param name="rule" select="'PEPPOL-EN16931-R110'"/>
          <xsl:with-param name="at" select="."/>
          <xsl:with-param name="de" select="concat('Das Anfangsdatum ', ., ' des Abrechnungszeitraums der Position (BT-134) liegt vor dem Anfang ', $start, ' des Abrechnungszeitraums der Rechnung (BG-14).')"/>
          <xsl:with-param name="en" select="concat('Start date ', ., ' of the invoice line period (BT-134) must be within the invoicing period (BG-14).')"/>
        </xsl:call-template>
      </xsl:if>
    </xsl:for-each>
    <xsl:for-each select="en:Line/en:BillingPeriod/en:EndDate[c:date(.)]">
      <xsl:if test="$end and xs:date(.) gt xs:date($end)">
        <xsl:call-template name="fail">
          <xsl:with-param name="rule" select="'PEPPOL-EN16931-R111'"/>
          <xsl:with-param name="at" select="."/>
          <xsl:with-param name="de" select="concat('Das Enddatum ', ., ' des Abrechnungszeitraums der Position (BT-135) liegt nach dem Ende ', $end, ' des Abrechnungszeitraums der Rechnung (BG-14).')"/>
          <xsl:with-param name="en" select="concat('End date ', ., ' of the invoice line period (BT-135) must be within the invoicing period (BG-14).')"/>
        </xsl:call-template>
      </xsl:if>
    </xsl:for-each>
    <!-- R120, not for CII. Missing values count as in the Schematron of KoSIT. -->
    <xsl:if test="$syntax != 'cii'">
      <xsl:for-each select="en:Line[(empty(en:NetAmount) or c:num(en:NetAmount)) and (empty(en:Quantity) or c:num(en:Quantity))
          and (empty(en:PriceDetails/en:NetPrice) or c:num(en:PriceDetails/en:NetPrice))
          and (empty(en:PriceDetails/en:BaseQuantity) or c:num(en:PriceDetails/en:BaseQuantity))
          and (every $a in (en:Allowance/en:Amount, en:Charge/en:Amount) satisfies c:num($a))]">
        <xsl:variable name="net" select="if (en:NetAmount) then c:dec(en:NetAmount) else 0"/>
        <xsl:variable name="quantity" select="if (en:Quantity) then c:dec(en:Quantity) else 1"/>
        <xsl:variable name="price" select="if (en:PriceDetails/en:NetPrice) then c:dec(en:PriceDetails/en:NetPrice) else 0"/>
        <xsl:variable name="base" select="if (en:PriceDetails/en:BaseQuantity and c:dec(en:PriceDetails/en:BaseQuantity) != 0) then c:dec(en:PriceDetails/en:BaseQuantity) else 1"/>
        <xsl:variable name="allowances" select="round(sum(for $a in en:Allowance/en:Amount return c:dec($a)) * 100) div 100"/>
        <xsl:variable name="charges" select="round(sum(for $a in en:Charge/en:Amount return c:dec($a)) * 100) div 100"/>
        <xsl:variable name="computed" select="$quantity * ($price div $base) + $charges - $allowances"/>
        <xsl:if test="not(c:near($net, $computed, $slack))">
          <xsl:call-template name="fail">
            <xsl:with-param name="rule" select="'PEPPOL-EN16931-R120'"/>
            <xsl:with-param name="at" select="(en:NetAmount, .)[1]"/>
            <xsl:with-param name="de" select="concat('Der Nettobetrag der Position ', $net, ' (BT-131) entspricht nicht Menge (BT-129) mal Nettopreis (BT-146) durch Basismenge (BT-149) plus Abgaben (BT-141) minus Nachlässe (BT-136) = ', $computed, '.')"/>
            <xsl:with-param name="en" select="concat('Invoice line net amount ', $net, ' (BT-131) must equal invoiced quantity (BT-129) * (item net price (BT-146) / item price base quantity (BT-149)) + charges (BT-141) - allowances (BT-136) = ', $computed, '.')"/>
          </xsl:call-template>
        </xsl:if>
      </xsl:for-each>
    </xsl:if>
    <!-- R121 -->
    <xsl:for-each select="en:Line/en:PriceDetails/en:BaseQuantity[c:num(.) and c:dec(.) le 0]">
      <xsl:call-template name="fail">
        <xsl:with-param name="rule" select="'PEPPOL-EN16931-R121'"/>
        <xsl:with-param name="at" select="."/>
        <xsl:with-param name="de" select="concat('Die Basismenge ', ., ' (BT-149) muss eine positive Zahl größer Null sein.')"/>
        <xsl:with-param name="en" select="concat('Base quantity ', ., ' (BT-149) must be a positive number above zero.')"/>
      </xsl:call-template>
    </xsl:for-each>
    <!-- R130 -->
    <xsl:for-each select="en:Line/en:PriceDetails/en:BaseQuantityUnitCode[normalize-space(.) != normalize-space(../../en:UnitCode)]">
      <xsl:call-template name="fail">
        <xsl:with-param name="rule" select="'PEPPOL-EN16931-R130'"/>
        <xsl:with-param name="at" select="."/>
        <xsl:with-param name="de" select="concat('Die Einheit der Basismenge ', ., ' (BT-150) muss mit der Einheit der Menge ', ../../en:UnitCode, ' (BT-130) identisch sein.')"/>
        <xsl:with-param name="en" select="concat('Unit code of price base quantity ', ., ' (BT-150) must be the same as the unit code of the invoiced quantity ', ../../en:UnitCode, ' (BT-130).')"/>
      </xsl:call-template>
    </xsl:for-each>
  </xsl:template>

</xsl:stylesheet>

<?xml version="1.0" encoding="UTF-8"?>
<!--
  Renders a BillingDocument as an HTML page for people to read, check and
  print.

  Parameter $lang: de (default) or en, the language of labels, numbers and
  dates.

  Nothing of the document is left out. Every value carries its business
  term in the title attribute, so hovering a value shows for example BT-1,
  and the path of its element in data-path, for example
  /BillingDocument[1]/Line[2]/NetAmount[1], in the form of the paths of
  validation errors, so that a tool can relate an error to the value.
  Numbers and dates are formatted for reading. Their value as written in
  the document stays in data-value. Codes are shown with their meaning where
  the code lists of EN 16931 give it, and always with the code itself.
  The meanings come from billing-to-html-codes.xsl, which codelistgen
  generates from the genericode releases.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet version="2.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns:xs="http://www.w3.org/2001/XMLSchema"
    xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe"
    xmlns:v="urn:riep-tech:billing-html"
    xmlns="http://www.w3.org/1999/xhtml"
    exclude-result-prefixes="xs en v">

  <xsl:output method="xhtml" html-version="5" indent="no" omit-xml-declaration="yes" encoding="UTF-8"/>

  <xsl:param name="lang" select="'de'"/>

  <xsl:variable name="l" select="if ($lang = 'en') then 'en' else 'de'"/>

  <xsl:decimal-format name="de" decimal-separator="," grouping-separator="."/>

  <!-- ===== Texts ===== -->

  <xsl:variable name="texts">
    <t k="seller" de="Verkäufer" en="Seller"/>
    <t k="buyer" de="Rechnungsempfänger" en="Buyer"/>
    <t k="payee" de="Zahlungsempfänger" en="Payee"/>
    <t k="taxrep" de="Steuervertreter des Verkäufers" en="Seller tax representative"/>
    <t k="delivery" de="Lieferung" en="Delivery"/>
    <t k="number" de="Nummer" en="Number"/>
    <t k="typecode" de="Dokumentart" en="Document type"/>
    <t k="date" de="Datum" en="Date"/>
    <t k="due" de="Fällig am" en="Due date"/>
    <t k="currency" de="Währung" en="Currency"/>
    <t k="taxcurrency" de="Buchungswährung der USt" en="VAT accounting currency"/>
    <t k="taxpoint" de="Steuerzeitpunkt" en="Tax point date"/>
    <t k="taxpointcode" de="Steuerzeitpunkt nach" en="Tax point by"/>
    <t k="period" de="Abrechnungszeitraum" en="Invoicing period"/>
    <t k="deliverydate" de="Lieferdatum" en="Delivery date"/>
    <t k="to" de="bis" en="to"/>
    <t k="tradingname" de="Handelsname" en="Trading name"/>
    <t k="identifier" de="Kennung" en="Identifier"/>
    <t k="legalid" de="Registernummer" en="Legal registration"/>
    <t k="vatid" de="USt-IdNr." en="VAT identifier"/>
    <t k="taxid" de="Steuernummer" en="Tax registration"/>
    <t k="legalinfo" de="Rechtliche Angaben" en="Legal information"/>
    <t k="eaddress" de="Elektronische Adresse" en="Electronic address"/>
    <t k="contact" de="Kontakt" en="Contact"/>
    <t k="phone" de="Telefon" en="Phone"/>
    <t k="email" de="E-Mail" en="Email"/>
    <t k="recipient" de="Empfänger" en="Recipient"/>
    <t k="location" de="Lieferort" en="Location"/>
    <t k="references" de="Bezüge" en="References"/>
    <t k="buyerref" de="Käuferreferenz" en="Buyer reference"/>
    <t k="project" de="Projekt" en="Project"/>
    <t k="contract" de="Vertrag" en="Contract"/>
    <t k="order" de="Bestellung" en="Purchase order"/>
    <t k="salesorder" de="Auftrag" en="Sales order"/>
    <t k="receiving" de="Wareneingangsmeldung" en="Receiving advice"/>
    <t k="despatch" de="Versandanzeige" en="Despatch advice"/>
    <t k="tender" de="Ausschreibung oder Los" en="Tender or lot"/>
    <t k="object" de="Objektkennung" en="Object identifier"/>
    <t k="accounting" de="Buchungsreferenz des Käufers" en="Buyer accounting reference"/>
    <t k="preceding" de="Vorausgegangene Rechnung" en="Preceding invoice"/>
    <t k="of" de="vom" en="of"/>
    <t k="notes" de="Bemerkungen" en="Notes"/>
    <t k="lines" de="Positionen" en="Lines"/>
    <t k="pos" de="Pos." en="Line"/>
    <t k="item" de="Artikel" en="Item"/>
    <t k="quantity" de="Menge" en="Quantity"/>
    <t k="price" de="Einzelpreis" en="Unit price"/>
    <t k="vat" de="USt" en="VAT"/>
    <t k="amount" de="Betrag" en="Amount"/>
    <t k="sellerno" de="Artikelnr. Verkäufer" en="Seller item ID"/>
    <t k="buyerno" de="Artikelnr. Käufer" en="Buyer item ID"/>
    <t k="standardno" de="Standardkennung" en="Standard ID"/>
    <t k="classification" de="Klassifikation" en="Classification"/>
    <t k="origin" de="Herkunftsland" en="Country of origin"/>
    <t k="orderline" de="Bestellposition" en="Order line"/>
    <t k="gross" de="Bruttopreis" en="Gross price"/>
    <t k="discount" de="Preisnachlass" en="Price discount"/>
    <t k="per" de="je" en="per"/>
    <t k="allowance" de="Abschlag" en="Allowance"/>
    <t k="charge" de="Zuschlag" en="Charge"/>
    <t k="allowancescharges" de="Abschläge und Zuschläge" en="Allowances and charges"/>
    <t k="reason" de="Grund" en="Reason"/>
    <t k="base" de="Basis" en="Base"/>
    <t k="percent" de="Prozent" en="Percent"/>
    <t k="vatbreakdown" de="Umsatzsteuer" en="VAT breakdown"/>
    <t k="category" de="Kategorie" en="Category"/>
    <t k="rate" de="Satz" en="Rate"/>
    <t k="taxable" de="Bemessungsgrundlage" en="Taxable amount"/>
    <t k="tax" de="Steuer" en="Tax"/>
    <t k="exemption" de="Befreiungsgrund" en="Exemption reason"/>
    <t k="linetotal" de="Summe der Positionen" en="Sum of lines"/>
    <t k="allowancetotal" de="Summe der Abschläge" en="Sum of allowances"/>
    <t k="chargetotal" de="Summe der Zuschläge" en="Sum of charges"/>
    <t k="net" de="Gesamtbetrag netto" en="Total without VAT"/>
    <t k="vattotal" de="Umsatzsteuer" en="VAT total"/>
    <t k="vataccounting" de="Umsatzsteuer in Buchungswährung" en="VAT in accounting currency"/>
    <t k="gross-total" de="Gesamtbetrag brutto" en="Total with VAT"/>
    <t k="paid" de="Bereits gezahlt" en="Paid amount"/>
    <t k="rounding" de="Rundung" en="Rounding"/>
    <t k="amountdue" de="Zu zahlen" en="Amount due"/>
    <t k="payment" de="Zahlung" en="Payment"/>
    <t k="means" de="Zahlungsart" en="Payment means"/>
    <t k="remittance" de="Verwendungszweck" en="Remittance information"/>
    <t k="terms" de="Zahlungsbedingungen" en="Payment terms"/>
    <t k="account" de="Konto" en="Account"/>
    <t k="accountname" de="Kontoinhaber" en="Account name"/>
    <t k="bic" de="Zahlungsdienstleister" en="Payment service provider"/>
    <t k="card" de="Karte" en="Card"/>
    <t k="holder" de="Karteninhaber" en="Card holder"/>
    <t k="mandate" de="Mandatsreferenz" en="Mandate reference"/>
    <t k="creditor" de="Gläubiger-ID" en="Creditor identifier"/>
    <t k="debited" de="Belastetes Konto" en="Debited account"/>
    <t k="supporting" de="Belege" en="Supporting documents"/>
    <t k="attachment" de="Anhang" en="Attachment"/>
    <t k="process" de="Geschäftsprozess" en="Business process"/>
    <t k="specification" de="Spezifikation" en="Specification"/>
    <t k="footer" de="Darstellung eines Dokuments im Format BillingDocument nach EN 16931-1. Fahren Sie über einen Wert, um den Geschäftsbegriff zu sehen." en="View of a document in the BillingDocument format of EN 16931-1. Hover a value to see its business term."/>
  </xsl:variable>

  <xsl:function name="v:t" as="xs:string">
    <xsl:param name="key" as="xs:string"/>
    <xsl:variable name="e" select="$texts/*[@k = $key]"/>
    <xsl:sequence select="if ($e) then string($e/@*[local-name() = $l]) else $key"/>
  </xsl:function>

  <!-- ===== Code lists ===== -->

  <!--
    The meanings of the codes come from the genericode releases of the
    EN 16931 code lists, generated into billing-to-html-codes.xsl by
    codelistgen. They are English in both languages, as published. Only the
    code of the tax point date (BT-8) has no genericode list.
  -->
  <xsl:include href="billing-to-html-codes.xsl"/>

  <xsl:variable name="taxpoint-codes">
    <c k="3" de="Rechnungsdatum" en="Invoice date"/>
    <c k="35" de="Lieferdatum" en="Delivery date"/>
    <c k="432" de="Zahlungsdatum" en="Payment date"/>
  </xsl:variable>

  <!-- The list of the scheme of an identifier, by business term. -->
  <xsl:function name="v:scheme-list" as="xs:string">
    <xsl:param name="bt" as="xs:string"/>
    <xsl:sequence select="if ($bt = ('BT-29', 'BT-30', 'BT-46', 'BT-47', 'BT-60', 'BT-61', 'BT-71', 'BT-157')) then 'ICD'
        else if ($bt = ('BT-34', 'BT-49')) then 'EAS'
        else if ($bt = 'BT-158') then 'Item'
        else if ($bt = ('BT-18', 'BT-128')) then '1153'
        else ''"/>
  </xsl:function>

  <!-- The codes by list and code, so that a lookup does not search the lists. -->
  <xsl:key name="v:code" match="c" use="concat(../@name, '|', @k)"/>

  <!-- The meaning of a code, or the empty string. -->
  <xsl:function name="v:code" as="xs:string">
    <xsl:param name="list" as="xs:string"/>
    <xsl:param name="code" as="xs:string?"/>
    <xsl:variable name="k" select="normalize-space($code)"/>
    <xsl:sequence select="if ($list = 'taxpoint') then string($taxpoint-codes/*[@k = $k]/@*[local-name() = $l])
        else string(key('v:code', concat($list, '|', $k), $v:code-lists)[1])"/>
  </xsl:function>

  <!-- The heading: invoice or credit note. -->
  <xsl:function name="v:title" as="xs:string">
    <xsl:param name="code" as="xs:string?"/>
    <xsl:variable name="credit" select="normalize-space($code) = ('81', '83', '261', '262', '296', '308', '381', '396', '420', '458', '532')"/>
    <xsl:sequence select="if ($l = 'de') then (if ($credit) then 'Gutschrift' else 'Rechnung')
        else (if ($credit) then 'Credit note' else 'Invoice')"/>
  </xsl:function>

  <!-- ===== Values ===== -->

  <xsl:function name="v:amount" as="xs:string">
    <xsl:param name="value" as="xs:string"/>
    <xsl:sequence select="if (not($value castable as xs:decimal)) then $value
        else if ($l = 'de') then format-number(xs:decimal($value), '#.##0,00######', 'de')
        else format-number(xs:decimal($value), '#,##0.00######')"/>
  </xsl:function>

  <xsl:function name="v:number" as="xs:string">
    <xsl:param name="value" as="xs:string"/>
    <xsl:sequence select="if (not($value castable as xs:decimal)) then $value
        else if ($l = 'de') then format-number(xs:decimal($value), '#.##0,######', 'de')
        else format-number(xs:decimal($value), '#,##0.######')"/>
  </xsl:function>

  <xsl:function name="v:date" as="xs:string">
    <xsl:param name="value" as="xs:string"/>
    <xsl:sequence select="if (not($value castable as xs:date)) then $value
        else if ($l = 'de') then format-date(xs:date($value), '[D01].[M01].[Y0001]')
        else format-date(xs:date($value), '[D1] [MNn] [Y0001]', 'en', (), ())"/>
  </xsl:function>

  <!--
    The path of an element by local names and positions among the siblings
    of the same name, /BillingDocument[1]/Line[2]/NetAmount[1].

    Counting the preceding siblings for every value would take quadratic
    time in the number of lines, so the positions are computed once, in one
    pass over the document, and looked up by key.
  -->
  <xsl:variable name="v:positions">
    <xsl:for-each select="/descendant-or-self::*">
      <xsl:for-each-group select="*" group-by="node-name(.)">
        <xsl:for-each select="current-group()">
          <v:p id="{generate-id()}" n="{position()}"/>
        </xsl:for-each>
      </xsl:for-each-group>
    </xsl:for-each>
  </xsl:variable>

  <xsl:key name="v:position" match="v:p" use="@id"/>

  <xsl:function name="v:path" as="xs:string">
    <xsl:param name="node" as="element()"/>
    <xsl:sequence select="string-join(for $n in $node/ancestor-or-self::* return concat('/', local-name($n), '[', (key('v:position', generate-id($n), $v:positions)/@n, 1)[1], ']'), '')"/>
  </xsl:function>

  <!--
    One value with its business term. $as: text, amount, number, percent,
    date, or a code list (doc, vat, pay, taxpoint, unit).
  -->
  <xsl:template name="v">
    <xsl:param name="node" select="."/>
    <xsl:param name="bt" as="xs:string"/>
    <xsl:param name="as" select="'text'"/>
    <xsl:for-each select="$node">
      <xsl:variable name="raw" select="string(.)"/>
      <span class="v {$as}" title="{$bt}" data-path="{v:path(.)}">
        <xsl:choose>
          <xsl:when test="$as = 'amount'">
            <xsl:attribute name="data-value" select="$raw"/>
            <xsl:value-of select="v:amount($raw)"/>
          </xsl:when>
          <xsl:when test="$as = ('number', 'percent')">
            <xsl:attribute name="data-value" select="$raw"/>
            <xsl:value-of select="v:number($raw)"/>
            <xsl:if test="$as = 'percent'"> %</xsl:if>
          </xsl:when>
          <xsl:when test="$as = 'date'">
            <xsl:attribute name="data-value" select="$raw"/>
            <xsl:value-of select="v:date($raw)"/>
          </xsl:when>
          <xsl:when test="$as = 'text'">
            <xsl:value-of select="$raw"/>
          </xsl:when>
          <xsl:when test="$as = 'Unit'">
            <!-- A unit is shown as its code, the name follows on hover. -->
            <xsl:variable name="meaning" select="v:code($as, $raw)"/>
            <xsl:if test="$meaning != ''">
              <xsl:attribute name="title" select="concat($bt, ': ', $meaning)"/>
            </xsl:if>
            <xsl:value-of select="$raw"/>
          </xsl:when>
          <xsl:otherwise>
            <xsl:variable name="meaning" select="v:code($as, $raw)"/>
            <xsl:if test="$meaning != ''">
              <xsl:value-of select="$meaning"/>
              <xsl:text>&#160;</xsl:text>
            </xsl:if>
            <span class="code"><xsl:value-of select="$raw"/></span>
          </xsl:otherwise>
        </xsl:choose>
        <xsl:for-each select="@schemeID">
          <xsl:variable name="scheme" select="v:code(v:scheme-list($bt), .)"/>
          <span class="scheme" title="{$bt}, scheme{if ($scheme != '') then concat(': ', $scheme) else ''}">
            <xsl:value-of select="."/>
            <xsl:for-each select="../@schemeVersionID">
              <xsl:value-of select="concat(' ', .)"/>
            </xsl:for-each>
          </span>
        </xsl:for-each>
      </span>
    </xsl:for-each>
  </xsl:template>

  <!-- A row of a definition list, if the value exists. -->
  <xsl:template name="row">
    <xsl:param name="key" as="xs:string"/>
    <xsl:param name="node"/>
    <xsl:param name="bt" as="xs:string"/>
    <xsl:param name="as" select="'text'"/>
    <xsl:if test="$node">
      <dt><xsl:value-of select="v:t($key)"/></dt>
      <dd>
        <xsl:for-each select="$node">
          <xsl:if test="position() gt 1"><br/></xsl:if>
          <xsl:call-template name="v">
            <xsl:with-param name="bt" select="$bt"/>
            <xsl:with-param name="as" select="$as"/>
          </xsl:call-template>
        </xsl:for-each>
      </dd>
    </xsl:if>
  </xsl:template>

  <!-- ===== Page ===== -->

  <xsl:template match="/en:BillingDocument">
    <xsl:variable name="title" select="v:title(en:DocumentTypeCode)"/>
    <html lang="{$l}">
      <head>
        <meta name="viewport" content="width=device-width, initial-scale=1"/>
        <title><xsl:value-of select="concat($title, ' ', en:DocumentNumber)"/></title>
        <style><xsl:value-of select="$css"/></style>
      </head>
      <body>
        <main class="sheet">
          <header class="head">
            <div class="issuer">
              <p class="issuer-name">
                <xsl:call-template name="v">
                  <xsl:with-param name="node" select="en:Seller/en:Name"/>
                  <xsl:with-param name="bt" select="'BT-27'"/>
                </xsl:call-template>
              </p>
              <xsl:for-each select="en:Seller/en:TradingName">
                <p class="issuer-trading">
                  <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-28'"/></xsl:call-template>
                </p>
              </xsl:for-each>
              <xsl:apply-templates select="en:Seller/en:PostalAddress">
                <xsl:with-param name="bts" select="('BT-35', 'BT-36', 'BT-162', 'BT-37', 'BT-38', 'BT-39', 'BT-40')"/>
              </xsl:apply-templates>
            </div>
            <div class="title-block">
              <h1>
                <span class="v doc" title="BT-3"><xsl:value-of select="$title"/></span>
              </h1>
              <p class="doc-number">
                <xsl:call-template name="v">
                  <xsl:with-param name="node" select="en:DocumentNumber"/>
                  <xsl:with-param name="bt" select="'BT-1'"/>
                </xsl:call-template>
              </p>
              <dl class="facts">
                <xsl:call-template name="row"><xsl:with-param name="key" select="'date'"/><xsl:with-param name="node" select="en:IssueDate"/><xsl:with-param name="bt" select="'BT-2'"/><xsl:with-param name="as" select="'date'"/></xsl:call-template>
                <xsl:call-template name="row"><xsl:with-param name="key" select="'due'"/><xsl:with-param name="node" select="en:PaymentDueDate"/><xsl:with-param name="bt" select="'BT-9'"/><xsl:with-param name="as" select="'date'"/></xsl:call-template>
                <xsl:call-template name="row"><xsl:with-param name="key" select="'deliverydate'"/><xsl:with-param name="node" select="en:Delivery/en:ActualDeliveryDate"/><xsl:with-param name="bt" select="'BT-72'"/><xsl:with-param name="as" select="'date'"/></xsl:call-template>
                <xsl:for-each select="en:Delivery/en:BillingPeriod">
                  <dt><xsl:value-of select="v:t('period')"/></dt>
                  <dd><xsl:call-template name="period"><xsl:with-param name="bts" select="('BT-73', 'BT-74')"/></xsl:call-template></dd>
                </xsl:for-each>
                <xsl:call-template name="row"><xsl:with-param name="key" select="'taxpoint'"/><xsl:with-param name="node" select="en:TaxPointDate"/><xsl:with-param name="bt" select="'BT-7'"/><xsl:with-param name="as" select="'date'"/></xsl:call-template>
                <xsl:call-template name="row"><xsl:with-param name="key" select="'taxpointcode'"/><xsl:with-param name="node" select="en:TaxPointDateCode"/><xsl:with-param name="bt" select="'BT-8'"/><xsl:with-param name="as" select="'taxpoint'"/></xsl:call-template>
                <xsl:call-template name="row"><xsl:with-param name="key" select="'currency'"/><xsl:with-param name="node" select="en:DocumentCurrencyCode"/><xsl:with-param name="bt" select="'BT-5'"/><xsl:with-param name="as" select="'Currency'"/></xsl:call-template>
                <xsl:call-template name="row"><xsl:with-param name="key" select="'taxcurrency'"/><xsl:with-param name="node" select="en:TaxCurrencyCode"/><xsl:with-param name="bt" select="'BT-6'"/><xsl:with-param name="as" select="'Currency'"/></xsl:call-template>
                <xsl:call-template name="row"><xsl:with-param name="key" select="'typecode'"/><xsl:with-param name="node" select="en:DocumentTypeCode"/><xsl:with-param name="bt" select="'BT-3'"/><xsl:with-param name="as" select="'1001'"/></xsl:call-template>
              </dl>
            </div>
          </header>

          <section class="parties">
            <xsl:apply-templates select="en:Buyer"/>
            <xsl:apply-templates select="en:Seller" mode="details"/>
            <xsl:apply-templates select="en:Delivery[* except en:BillingPeriod except en:ActualDeliveryDate]"/>
            <xsl:apply-templates select="en:Payee"/>
            <xsl:apply-templates select="en:TaxRepresentative"/>
          </section>

          <xsl:call-template name="references"/>

          <xsl:if test="en:Note">
            <section class="notes">
              <h2><xsl:value-of select="v:t('notes')"/></h2>
              <xsl:for-each select="en:Note">
                <div class="note">
                  <xsl:for-each select="en:SubjectCode">
                    <p class="note-subject"><xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-21'"/><xsl:with-param name="as" select="'Text'"/></xsl:call-template></p>
                  </xsl:for-each>
                  <p class="note-text"><xsl:call-template name="v"><xsl:with-param name="node" select="en:Content"/><xsl:with-param name="bt" select="'BT-22'"/></xsl:call-template></p>
                </div>
              </xsl:for-each>
            </section>
          </xsl:if>

          <xsl:call-template name="lines"/>
          <xsl:call-template name="allowances-charges"/>

          <section class="settlement">
            <div class="settlement-left">
              <xsl:call-template name="vat-breakdown"/>
              <xsl:apply-templates select="en:PaymentInstructions"/>
              <xsl:if test="en:PaymentTerms and not(en:PaymentInstructions)">
                <section class="payment">
                  <h2><xsl:value-of select="v:t('payment')"/></h2>
                  <dl class="pairs">
                    <xsl:call-template name="row"><xsl:with-param name="key" select="'terms'"/><xsl:with-param name="node" select="en:PaymentTerms"/><xsl:with-param name="bt" select="'BT-20'"/></xsl:call-template>
                  </dl>
                </section>
              </xsl:if>
            </div>
            <xsl:apply-templates select="en:DocumentTotals"/>
          </section>

          <xsl:if test="en:SupportingDocument">
            <section class="supporting">
              <h2><xsl:value-of select="v:t('supporting')"/></h2>
              <ul class="documents">
                <xsl:apply-templates select="en:SupportingDocument"/>
              </ul>
            </section>
          </xsl:if>

          <footer class="foot">
            <dl class="pairs">
              <xsl:call-template name="row"><xsl:with-param name="key" select="'process'"/><xsl:with-param name="node" select="en:ProcessControl/en:BusinessProcess"/><xsl:with-param name="bt" select="'BT-23'"/></xsl:call-template>
              <xsl:call-template name="row"><xsl:with-param name="key" select="'specification'"/><xsl:with-param name="node" select="en:ProcessControl/en:SpecificationIdentifier"/><xsl:with-param name="bt" select="'BT-24'"/></xsl:call-template>
            </dl>
            <p><xsl:value-of select="v:t('footer')"/></p>
          </footer>
        </main>
      </body>
    </html>
  </xsl:template>

  <!-- ===== Parties ===== -->

  <xsl:template match="en:PostalAddress | en:Address">
    <xsl:param name="bts" as="xs:string*"/>
    <p class="address">
      <xsl:for-each select="en:Line1, en:Line2, en:Line3">
        <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[index-of(('Line1', 'Line2', 'Line3'), local-name(current()))]"/></xsl:call-template>
        <br/>
      </xsl:for-each>
      <xsl:for-each select="en:PostCode">
        <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[5]"/></xsl:call-template>
        <xsl:text> </xsl:text>
      </xsl:for-each>
      <xsl:for-each select="en:City">
        <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[4]"/></xsl:call-template>
      </xsl:for-each>
      <xsl:if test="en:PostCode or en:City"><br/></xsl:if>
      <xsl:for-each select="en:Region">
        <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[6]"/></xsl:call-template>
        <xsl:text>, </xsl:text>
      </xsl:for-each>
      <xsl:for-each select="en:CountryCode">
        <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[7]"/><xsl:with-param name="as" select="'Country'"/></xsl:call-template>
      </xsl:for-each>
    </p>
  </xsl:template>

  <xsl:template name="contact">
    <xsl:param name="bts" as="xs:string*"/>
    <xsl:for-each select="en:Contact">
      <dt><xsl:value-of select="v:t('contact')"/></dt>
      <dd>
        <xsl:for-each select="en:ContactPoint, en:Telephone, en:Email">
          <xsl:if test="position() gt 1"><br/></xsl:if>
          <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[index-of(('ContactPoint', 'Telephone', 'Email'), local-name(current()))]"/></xsl:call-template>
        </xsl:for-each>
      </dd>
    </xsl:for-each>
  </xsl:template>

  <xsl:template match="en:Buyer">
    <section class="party party-main">
      <h2><xsl:value-of select="v:t('buyer')"/></h2>
      <p class="party-name"><xsl:call-template name="v"><xsl:with-param name="node" select="en:Name"/><xsl:with-param name="bt" select="'BT-44'"/></xsl:call-template></p>
      <xsl:apply-templates select="en:PostalAddress">
        <xsl:with-param name="bts" select="('BT-50', 'BT-51', 'BT-163', 'BT-52', 'BT-53', 'BT-54', 'BT-55')"/>
      </xsl:apply-templates>
      <dl class="pairs">
        <xsl:call-template name="row"><xsl:with-param name="key" select="'tradingname'"/><xsl:with-param name="node" select="en:TradingName"/><xsl:with-param name="bt" select="'BT-45'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'identifier'"/><xsl:with-param name="node" select="en:Identifier"/><xsl:with-param name="bt" select="'BT-46'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'legalid'"/><xsl:with-param name="node" select="en:LegalRegistrationIdentifier"/><xsl:with-param name="bt" select="'BT-47'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'vatid'"/><xsl:with-param name="node" select="en:VATIdentifier"/><xsl:with-param name="bt" select="'BT-48'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'eaddress'"/><xsl:with-param name="node" select="en:ElectronicAddress"/><xsl:with-param name="bt" select="'BT-49'"/></xsl:call-template>
        <xsl:call-template name="contact"><xsl:with-param name="bts" select="('BT-56', 'BT-57', 'BT-58')"/></xsl:call-template>
      </dl>
    </section>
  </xsl:template>

  <!-- The seller's name and address stand in the head, the rest here. -->
  <xsl:template match="en:Seller" mode="details">
    <section class="party">
      <h2><xsl:value-of select="v:t('seller')"/></h2>
      <dl class="pairs">
        <xsl:call-template name="row"><xsl:with-param name="key" select="'identifier'"/><xsl:with-param name="node" select="en:Identifier"/><xsl:with-param name="bt" select="'BT-29'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'legalid'"/><xsl:with-param name="node" select="en:LegalRegistrationIdentifier"/><xsl:with-param name="bt" select="'BT-30'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'vatid'"/><xsl:with-param name="node" select="en:VATIdentifier"/><xsl:with-param name="bt" select="'BT-31'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'taxid'"/><xsl:with-param name="node" select="en:TaxRegistrationIdentifier"/><xsl:with-param name="bt" select="'BT-32'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'legalinfo'"/><xsl:with-param name="node" select="en:AdditionalLegalInformation"/><xsl:with-param name="bt" select="'BT-33'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'eaddress'"/><xsl:with-param name="node" select="en:ElectronicAddress"/><xsl:with-param name="bt" select="'BT-34'"/></xsl:call-template>
        <xsl:call-template name="contact"><xsl:with-param name="bts" select="('BT-41', 'BT-42', 'BT-43')"/></xsl:call-template>
      </dl>
    </section>
  </xsl:template>

  <xsl:template match="en:Delivery">
    <section class="party">
      <h2><xsl:value-of select="v:t('delivery')"/></h2>
      <xsl:for-each select="en:RecipientName">
        <p class="party-name"><xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-70'"/></xsl:call-template></p>
      </xsl:for-each>
      <xsl:apply-templates select="en:Address">
        <xsl:with-param name="bts" select="('BT-75', 'BT-76', 'BT-165', 'BT-77', 'BT-78', 'BT-79', 'BT-80')"/>
      </xsl:apply-templates>
      <dl class="pairs">
        <xsl:call-template name="row"><xsl:with-param name="key" select="'location'"/><xsl:with-param name="node" select="en:LocationIdentifier"/><xsl:with-param name="bt" select="'BT-71'"/></xsl:call-template>
      </dl>
    </section>
  </xsl:template>

  <xsl:template match="en:Payee">
    <section class="party">
      <h2><xsl:value-of select="v:t('payee')"/></h2>
      <p class="party-name"><xsl:call-template name="v"><xsl:with-param name="node" select="en:Name"/><xsl:with-param name="bt" select="'BT-59'"/></xsl:call-template></p>
      <dl class="pairs">
        <xsl:call-template name="row"><xsl:with-param name="key" select="'identifier'"/><xsl:with-param name="node" select="en:Identifier"/><xsl:with-param name="bt" select="'BT-60'"/></xsl:call-template>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'legalid'"/><xsl:with-param name="node" select="en:LegalRegistrationIdentifier"/><xsl:with-param name="bt" select="'BT-61'"/></xsl:call-template>
      </dl>
    </section>
  </xsl:template>

  <xsl:template match="en:TaxRepresentative">
    <section class="party">
      <h2><xsl:value-of select="v:t('taxrep')"/></h2>
      <p class="party-name"><xsl:call-template name="v"><xsl:with-param name="node" select="en:Name"/><xsl:with-param name="bt" select="'BT-62'"/></xsl:call-template></p>
      <xsl:apply-templates select="en:PostalAddress">
        <xsl:with-param name="bts" select="('BT-64', 'BT-65', 'BT-164', 'BT-66', 'BT-67', 'BT-68', 'BT-69')"/>
      </xsl:apply-templates>
      <dl class="pairs">
        <xsl:call-template name="row"><xsl:with-param name="key" select="'vatid'"/><xsl:with-param name="node" select="en:VATIdentifier"/><xsl:with-param name="bt" select="'BT-63'"/></xsl:call-template>
      </dl>
    </section>
  </xsl:template>

  <!-- ===== References ===== -->

  <xsl:template name="references">
    <xsl:variable name="refs" select="en:BuyerReference, en:ProjectReference, en:ContractReference, en:PurchaseOrderReference,
        en:SalesOrderReference, en:ReceivingAdviceReference, en:DespatchAdviceReference, en:TenderOrLotReference,
        en:BilledObjectIdentifier, en:BuyerAccountingReference, en:PrecedingDocument"/>
    <xsl:if test="$refs">
      <section class="references">
        <h2><xsl:value-of select="v:t('references')"/></h2>
        <dl class="pairs columns">
          <xsl:call-template name="row"><xsl:with-param name="key" select="'buyerref'"/><xsl:with-param name="node" select="en:BuyerReference"/><xsl:with-param name="bt" select="'BT-10'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'order'"/><xsl:with-param name="node" select="en:PurchaseOrderReference"/><xsl:with-param name="bt" select="'BT-13'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'salesorder'"/><xsl:with-param name="node" select="en:SalesOrderReference"/><xsl:with-param name="bt" select="'BT-14'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'contract'"/><xsl:with-param name="node" select="en:ContractReference"/><xsl:with-param name="bt" select="'BT-12'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'project'"/><xsl:with-param name="node" select="en:ProjectReference"/><xsl:with-param name="bt" select="'BT-11'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'despatch'"/><xsl:with-param name="node" select="en:DespatchAdviceReference"/><xsl:with-param name="bt" select="'BT-16'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'receiving'"/><xsl:with-param name="node" select="en:ReceivingAdviceReference"/><xsl:with-param name="bt" select="'BT-15'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'tender'"/><xsl:with-param name="node" select="en:TenderOrLotReference"/><xsl:with-param name="bt" select="'BT-17'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'object'"/><xsl:with-param name="node" select="en:BilledObjectIdentifier"/><xsl:with-param name="bt" select="'BT-18'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'accounting'"/><xsl:with-param name="node" select="en:BuyerAccountingReference"/><xsl:with-param name="bt" select="'BT-19'"/></xsl:call-template>
          <xsl:for-each select="en:PrecedingDocument">
            <dt><xsl:value-of select="v:t('preceding')"/></dt>
            <dd>
              <xsl:call-template name="v"><xsl:with-param name="node" select="en:Reference"/><xsl:with-param name="bt" select="'BT-25'"/></xsl:call-template>
              <xsl:for-each select="en:IssueDate">
                <xsl:value-of select="concat(' ', v:t('of'), ' ')"/>
                <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-26'"/><xsl:with-param name="as" select="'date'"/></xsl:call-template>
              </xsl:for-each>
            </dd>
          </xsl:for-each>
        </dl>
      </section>
    </xsl:if>
  </xsl:template>

  <xsl:template name="period">
    <xsl:param name="bts" as="xs:string*"/>
    <xsl:for-each select="en:StartDate">
      <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[1]"/><xsl:with-param name="as" select="'date'"/></xsl:call-template>
    </xsl:for-each>
    <xsl:if test="en:StartDate and en:EndDate">
      <xsl:value-of select="concat(' ', v:t('to'), ' ')"/>
    </xsl:if>
    <xsl:for-each select="en:EndDate">
      <xsl:if test="not(../en:StartDate)"><xsl:value-of select="concat(v:t('to'), ' ')"/></xsl:if>
      <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[2]"/><xsl:with-param name="as" select="'date'"/></xsl:call-template>
    </xsl:for-each>
  </xsl:template>

  <!-- ===== Lines ===== -->

  <xsl:template name="lines">
    <section class="lines">
      <h2><xsl:value-of select="v:t('lines')"/></h2>
      <table>
        <thead>
          <tr>
            <th class="col-pos"><xsl:value-of select="v:t('pos')"/></th>
            <th class="col-item"><xsl:value-of select="v:t('item')"/></th>
            <th class="col-num"><xsl:value-of select="v:t('quantity')"/></th>
            <th class="col-num"><xsl:value-of select="v:t('price')"/></th>
            <th class="col-vat"><xsl:value-of select="v:t('vat')"/></th>
            <th class="col-num"><xsl:value-of select="v:t('amount')"/></th>
          </tr>
        </thead>
        <tbody>
          <xsl:apply-templates select="en:Line"/>
        </tbody>
      </table>
    </section>
  </xsl:template>

  <xsl:template match="en:Line">
    <xsl:variable name="item" select="en:ItemInformation"/>
    <xsl:variable name="price" select="en:PriceDetails"/>
    <tr>
      <td class="col-pos"><xsl:call-template name="v"><xsl:with-param name="node" select="en:LineIdentifier"/><xsl:with-param name="bt" select="'BT-126'"/></xsl:call-template></td>
      <td class="col-item">
        <p class="item-name"><xsl:call-template name="v"><xsl:with-param name="node" select="$item/en:Name"/><xsl:with-param name="bt" select="'BT-153'"/></xsl:call-template></p>
        <xsl:for-each select="$item/en:Description">
          <p class="item-description"><xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-154'"/></xsl:call-template></p>
        </xsl:for-each>
        <xsl:variable name="details">
          <xsl:call-template name="row"><xsl:with-param name="key" select="'sellerno'"/><xsl:with-param name="node" select="$item/en:SellerIdentifier"/><xsl:with-param name="bt" select="'BT-155'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'buyerno'"/><xsl:with-param name="node" select="$item/en:BuyerIdentifier"/><xsl:with-param name="bt" select="'BT-156'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'standardno'"/><xsl:with-param name="node" select="$item/en:StandardIdentifier"/><xsl:with-param name="bt" select="'BT-157'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'classification'"/><xsl:with-param name="node" select="$item/en:ClassificationIdentifier"/><xsl:with-param name="bt" select="'BT-158'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'origin'"/><xsl:with-param name="node" select="$item/en:OriginCountryCode"/><xsl:with-param name="bt" select="'BT-159'"/><xsl:with-param name="as" select="'Country'"/></xsl:call-template>
          <xsl:for-each select="$item/en:Attribute">
            <dt><xsl:call-template name="v"><xsl:with-param name="node" select="en:Name"/><xsl:with-param name="bt" select="'BT-160'"/></xsl:call-template></dt>
            <dd><xsl:call-template name="v"><xsl:with-param name="node" select="en:Value"/><xsl:with-param name="bt" select="'BT-161'"/></xsl:call-template></dd>
          </xsl:for-each>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'object'"/><xsl:with-param name="node" select="en:ObjectIdentifier"/><xsl:with-param name="bt" select="'BT-128'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'orderline'"/><xsl:with-param name="node" select="en:PurchaseOrderLineReference"/><xsl:with-param name="bt" select="'BT-132'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'accounting'"/><xsl:with-param name="node" select="en:BuyerAccountingReference"/><xsl:with-param name="bt" select="'BT-133'"/></xsl:call-template>
          <xsl:for-each select="en:BillingPeriod">
            <dt><xsl:value-of select="v:t('period')"/></dt>
            <dd><xsl:call-template name="period"><xsl:with-param name="bts" select="('BT-134', 'BT-135')"/></xsl:call-template></dd>
          </xsl:for-each>
          <xsl:if test="$price/en:GrossPrice">
            <dt><xsl:value-of select="v:t('gross')"/></dt>
            <dd><xsl:call-template name="v"><xsl:with-param name="node" select="$price/en:GrossPrice"/><xsl:with-param name="bt" select="'BT-148'"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template></dd>
          </xsl:if>
          <xsl:if test="$price/en:PriceDiscount">
            <dt><xsl:value-of select="v:t('discount')"/></dt>
            <dd><xsl:call-template name="v"><xsl:with-param name="node" select="$price/en:PriceDiscount"/><xsl:with-param name="bt" select="'BT-147'"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template></dd>
          </xsl:if>
          <xsl:for-each select="en:Allowance, en:Charge">
            <dt><xsl:value-of select="v:t(if (self::en:Allowance) then 'allowance' else 'charge')"/></dt>
            <dd>
              <xsl:call-template name="allowance-charge-text">
                <xsl:with-param name="bts" select="if (self::en:Allowance) then ('BT-136', 'BT-137', 'BT-138', 'BT-139', 'BT-140') else ('BT-141', 'BT-142', 'BT-143', 'BT-144', 'BT-145')"/>
              </xsl:call-template>
            </dd>
          </xsl:for-each>
        </xsl:variable>
        <xsl:if test="$details/*">
          <dl class="item-details"><xsl:sequence select="$details"/></dl>
        </xsl:if>
        <xsl:for-each select="en:Note">
          <p class="line-note"><xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-127'"/></xsl:call-template></p>
        </xsl:for-each>
      </td>
      <td class="col-num">
        <xsl:call-template name="v"><xsl:with-param name="node" select="en:Quantity"/><xsl:with-param name="bt" select="'BT-129'"/><xsl:with-param name="as" select="'number'"/></xsl:call-template>
        <xsl:text> </xsl:text>
        <xsl:call-template name="v"><xsl:with-param name="node" select="en:UnitCode"/><xsl:with-param name="bt" select="'BT-130'"/><xsl:with-param name="as" select="'Unit'"/></xsl:call-template>
      </td>
      <td class="col-num">
        <xsl:call-template name="v"><xsl:with-param name="node" select="$price/en:NetPrice"/><xsl:with-param name="bt" select="'BT-146'"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template>
        <xsl:if test="$price/en:BaseQuantity or $price/en:BaseQuantityUnitCode">
          <span class="per">
            <xsl:value-of select="concat(v:t('per'), ' ')"/>
            <xsl:call-template name="v"><xsl:with-param name="node" select="$price/en:BaseQuantity"/><xsl:with-param name="bt" select="'BT-149'"/><xsl:with-param name="as" select="'number'"/></xsl:call-template>
            <xsl:text> </xsl:text>
            <xsl:call-template name="v"><xsl:with-param name="node" select="$price/en:BaseQuantityUnitCode"/><xsl:with-param name="bt" select="'BT-150'"/><xsl:with-param name="as" select="'Unit'"/></xsl:call-template>
          </span>
        </xsl:if>
      </td>
      <td class="col-vat">
        <xsl:call-template name="v"><xsl:with-param name="node" select="en:VATInformation/en:VATCategoryCode"/><xsl:with-param name="bt" select="'BT-151'"/><xsl:with-param name="as" select="'5305'"/></xsl:call-template>
        <xsl:for-each select="en:VATInformation/en:VATRate">
          <br/>
          <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-152'"/><xsl:with-param name="as" select="'percent'"/></xsl:call-template>
        </xsl:for-each>
      </td>
      <td class="col-num amount-cell"><xsl:call-template name="v"><xsl:with-param name="node" select="en:NetAmount"/><xsl:with-param name="bt" select="'BT-131'"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template></td>
    </tr>
  </xsl:template>

  <!-- Amount, reason and calculation of an allowance or charge on line level. -->
  <xsl:template name="allowance-charge-text">
    <xsl:param name="bts" as="xs:string*"/>
    <xsl:call-template name="v"><xsl:with-param name="node" select="en:Amount"/><xsl:with-param name="bt" select="$bts[1]"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template>
    <xsl:if test="en:Percentage or en:BaseAmount">
      <xsl:text> (</xsl:text>
      <xsl:call-template name="v"><xsl:with-param name="node" select="en:Percentage"/><xsl:with-param name="bt" select="$bts[3]"/><xsl:with-param name="as" select="'percent'"/></xsl:call-template>
      <xsl:if test="en:Percentage and en:BaseAmount"> × </xsl:if>
      <xsl:call-template name="v"><xsl:with-param name="node" select="en:BaseAmount"/><xsl:with-param name="bt" select="$bts[2]"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template>
      <xsl:text>)</xsl:text>
    </xsl:if>
    <xsl:for-each select="en:Reason">
      <xsl:text>, </xsl:text>
      <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[4]"/></xsl:call-template>
    </xsl:for-each>
    <xsl:for-each select="en:ReasonCode">
      <xsl:text>, </xsl:text>
      <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[5]"/><xsl:with-param name="as" select="if (parent::en:Allowance) then 'Allowance' else 'Charge'"/></xsl:call-template>
    </xsl:for-each>
  </xsl:template>

  <!-- ===== Document level allowances and charges ===== -->

  <xsl:template name="allowances-charges">
    <xsl:if test="en:DocumentAllowance or en:DocumentCharge">
      <section class="allowances">
        <h2><xsl:value-of select="v:t('allowancescharges')"/></h2>
        <table>
          <thead>
            <tr>
              <th class="col-item"><xsl:value-of select="v:t('reason')"/></th>
              <th class="col-num"><xsl:value-of select="v:t('base')"/></th>
              <th class="col-num"><xsl:value-of select="v:t('percent')"/></th>
              <th class="col-vat"><xsl:value-of select="v:t('vat')"/></th>
              <th class="col-num"><xsl:value-of select="v:t('amount')"/></th>
            </tr>
          </thead>
          <tbody>
            <xsl:for-each select="en:DocumentAllowance, en:DocumentCharge">
              <xsl:variable name="bts" select="if (self::en:DocumentAllowance)
                  then ('BT-92', 'BT-93', 'BT-94', 'BT-95', 'BT-96', 'BT-97', 'BT-98')
                  else ('BT-99', 'BT-100', 'BT-101', 'BT-102', 'BT-103', 'BT-104', 'BT-105')"/>
              <tr class="{if (self::en:DocumentAllowance) then 'is-allowance' else 'is-charge'}">
                <td class="col-item">
                  <span class="kind"><xsl:value-of select="v:t(if (self::en:DocumentAllowance) then 'allowance' else 'charge')"/></span>
                  <xsl:for-each select="en:Reason">
                    <xsl:text> </xsl:text>
                    <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[6]"/></xsl:call-template>
                  </xsl:for-each>
                  <xsl:for-each select="en:ReasonCode">
                    <span class="reason-code">
                      <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[7]"/><xsl:with-param name="as" select="if (parent::en:DocumentAllowance) then 'Allowance' else 'Charge'"/></xsl:call-template>
                    </span>
                  </xsl:for-each>
                </td>
                <td class="col-num"><xsl:call-template name="v"><xsl:with-param name="node" select="en:BaseAmount"/><xsl:with-param name="bt" select="$bts[2]"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template></td>
                <td class="col-num"><xsl:call-template name="v"><xsl:with-param name="node" select="en:Percentage"/><xsl:with-param name="bt" select="$bts[3]"/><xsl:with-param name="as" select="'percent'"/></xsl:call-template></td>
                <td class="col-vat">
                  <xsl:call-template name="v"><xsl:with-param name="node" select="en:VATCategoryCode"/><xsl:with-param name="bt" select="$bts[4]"/><xsl:with-param name="as" select="'5305'"/></xsl:call-template>
                  <xsl:for-each select="en:VATRate">
                    <br/>
                    <xsl:call-template name="v"><xsl:with-param name="bt" select="$bts[5]"/><xsl:with-param name="as" select="'percent'"/></xsl:call-template>
                  </xsl:for-each>
                </td>
                <td class="col-num amount-cell">
                  <xsl:if test="self::en:DocumentAllowance"><span class="sign">−</span></xsl:if>
                  <xsl:call-template name="v"><xsl:with-param name="node" select="en:Amount"/><xsl:with-param name="bt" select="$bts[1]"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template>
                </td>
              </tr>
            </xsl:for-each>
          </tbody>
        </table>
      </section>
    </xsl:if>
  </xsl:template>

  <!-- ===== VAT, totals, payment ===== -->

  <xsl:template name="vat-breakdown">
    <section class="vat">
      <h2><xsl:value-of select="v:t('vatbreakdown')"/></h2>
      <table>
        <thead>
          <tr>
            <th class="col-item"><xsl:value-of select="v:t('category')"/></th>
            <th class="col-num"><xsl:value-of select="v:t('rate')"/></th>
            <th class="col-num"><xsl:value-of select="v:t('taxable')"/></th>
            <th class="col-num"><xsl:value-of select="v:t('tax')"/></th>
          </tr>
        </thead>
        <tbody>
          <xsl:for-each select="en:VATBreakdown">
            <tr>
              <td class="col-item">
                <xsl:call-template name="v"><xsl:with-param name="node" select="en:VATCategoryCode"/><xsl:with-param name="bt" select="'BT-118'"/><xsl:with-param name="as" select="'5305'"/></xsl:call-template>
                <xsl:if test="en:ExemptionReason or en:ExemptionReasonCode">
                  <span class="exemption">
                    <xsl:value-of select="concat(v:t('exemption'), ': ')"/>
                    <xsl:call-template name="v"><xsl:with-param name="node" select="en:ExemptionReason"/><xsl:with-param name="bt" select="'BT-120'"/></xsl:call-template>
                    <xsl:for-each select="en:ExemptionReasonCode">
                      <xsl:if test="../en:ExemptionReason"><br/></xsl:if>
                      <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-121'"/><xsl:with-param name="as" select="'VATEX'"/></xsl:call-template>
                    </xsl:for-each>
                  </span>
                </xsl:if>
              </td>
              <td class="col-num"><xsl:call-template name="v"><xsl:with-param name="node" select="en:VATRate"/><xsl:with-param name="bt" select="'BT-119'"/><xsl:with-param name="as" select="'percent'"/></xsl:call-template></td>
              <td class="col-num"><xsl:call-template name="v"><xsl:with-param name="node" select="en:TaxableAmount"/><xsl:with-param name="bt" select="'BT-116'"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template></td>
              <td class="col-num"><xsl:call-template name="v"><xsl:with-param name="node" select="en:VATAmount"/><xsl:with-param name="bt" select="'BT-117'"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template></td>
            </tr>
          </xsl:for-each>
        </tbody>
      </table>
    </section>
  </xsl:template>

  <xsl:template match="en:DocumentTotals">
    <xsl:variable name="cur" select="string(../en:DocumentCurrencyCode)"/>
    <section class="totals">
      <table>
        <tbody>
          <xsl:call-template name="total"><xsl:with-param name="key" select="'linetotal'"/><xsl:with-param name="node" select="en:LineNetTotal"/><xsl:with-param name="bt" select="'BT-106'"/></xsl:call-template>
          <xsl:call-template name="total"><xsl:with-param name="key" select="'allowancetotal'"/><xsl:with-param name="node" select="en:AllowanceTotal"/><xsl:with-param name="bt" select="'BT-107'"/><xsl:with-param name="sign" select="'−'"/></xsl:call-template>
          <xsl:call-template name="total"><xsl:with-param name="key" select="'chargetotal'"/><xsl:with-param name="node" select="en:ChargeTotal"/><xsl:with-param name="bt" select="'BT-108'"/><xsl:with-param name="sign" select="'+'"/></xsl:call-template>
          <xsl:call-template name="total"><xsl:with-param name="key" select="'net'"/><xsl:with-param name="node" select="en:TotalWithoutVAT"/><xsl:with-param name="bt" select="'BT-109'"/><xsl:with-param name="class" select="'subtotal'"/></xsl:call-template>
          <xsl:call-template name="total"><xsl:with-param name="key" select="'vattotal'"/><xsl:with-param name="node" select="en:VATTotal"/><xsl:with-param name="bt" select="'BT-110'"/><xsl:with-param name="sign" select="'+'"/></xsl:call-template>
          <xsl:call-template name="total"><xsl:with-param name="key" select="'gross-total'"/><xsl:with-param name="node" select="en:TotalWithVAT"/><xsl:with-param name="bt" select="'BT-112'"/><xsl:with-param name="class" select="'subtotal'"/></xsl:call-template>
          <xsl:call-template name="total"><xsl:with-param name="key" select="'paid'"/><xsl:with-param name="node" select="en:PaidAmount"/><xsl:with-param name="bt" select="'BT-113'"/><xsl:with-param name="sign" select="'−'"/></xsl:call-template>
          <xsl:call-template name="total"><xsl:with-param name="key" select="'rounding'"/><xsl:with-param name="node" select="en:RoundingAmount"/><xsl:with-param name="bt" select="'BT-114'"/><xsl:with-param name="sign" select="'+'"/></xsl:call-template>
        </tbody>
      </table>
      <div class="due">
        <p class="due-label"><xsl:value-of select="v:t('amountdue')"/></p>
        <p class="due-amount">
          <xsl:call-template name="v"><xsl:with-param name="node" select="en:AmountDue"/><xsl:with-param name="bt" select="'BT-115'"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template>
          <span class="currency"><xsl:value-of select="concat(' ', $cur)"/></span>
        </p>
        <xsl:for-each select="../en:PaymentDueDate">
          <p class="due-date">
            <xsl:value-of select="concat(v:t('due'), ' ')"/>
            <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-9'"/><xsl:with-param name="as" select="'date'"/></xsl:call-template>
          </p>
        </xsl:for-each>
      </div>
      <xsl:for-each select="en:VATTotalInAccountingCurrency">
        <p class="accounting-vat">
          <xsl:value-of select="concat(v:t('vataccounting'), ': ')"/>
          <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-111'"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template>
          <xsl:value-of select="concat(' ', ../../en:TaxCurrencyCode)"/>
        </p>
      </xsl:for-each>
    </section>
  </xsl:template>

  <xsl:template name="total">
    <xsl:param name="key" as="xs:string"/>
    <xsl:param name="node"/>
    <xsl:param name="bt" as="xs:string"/>
    <xsl:param name="sign" select="''"/>
    <xsl:param name="class" select="''"/>
    <xsl:if test="$node">
      <tr class="{$class}">
        <th><xsl:value-of select="v:t($key)"/></th>
        <td>
          <xsl:if test="$sign != ''"><span class="sign"><xsl:value-of select="$sign"/></span></xsl:if>
          <xsl:call-template name="v"><xsl:with-param name="node" select="$node"/><xsl:with-param name="bt" select="$bt"/><xsl:with-param name="as" select="'amount'"/></xsl:call-template>
        </td>
      </tr>
    </xsl:if>
  </xsl:template>

  <xsl:template match="en:PaymentInstructions">
    <section class="payment">
      <h2><xsl:value-of select="v:t('payment')"/></h2>
      <dl class="pairs">
        <dt><xsl:value-of select="v:t('means')"/></dt>
        <dd>
          <xsl:call-template name="v"><xsl:with-param name="node" select="en:PaymentMeansCode"/><xsl:with-param name="bt" select="'BT-81'"/><xsl:with-param name="as" select="'Payment'"/></xsl:call-template>
          <xsl:for-each select="en:PaymentMeansText">
            <br/>
            <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-82'"/></xsl:call-template>
          </xsl:for-each>
        </dd>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'remittance'"/><xsl:with-param name="node" select="en:RemittanceInformation"/><xsl:with-param name="bt" select="'BT-83'"/></xsl:call-template>
        <xsl:for-each select="en:CreditTransfer">
          <dt><xsl:value-of select="v:t('account')"/></dt>
          <dd class="account">
            <xsl:call-template name="v"><xsl:with-param name="node" select="en:AccountIdentifier"/><xsl:with-param name="bt" select="'BT-84'"/></xsl:call-template>
            <xsl:for-each select="en:ServiceProviderIdentifier">
              <br/>
              <xsl:value-of select="concat(v:t('bic'), ' ')"/>
              <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-86'"/></xsl:call-template>
            </xsl:for-each>
            <xsl:for-each select="en:AccountName">
              <br/>
              <xsl:value-of select="concat(v:t('accountname'), ' ')"/>
              <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-85'"/></xsl:call-template>
            </xsl:for-each>
          </dd>
        </xsl:for-each>
        <xsl:for-each select="en:PaymentCard">
          <dt><xsl:value-of select="v:t('card')"/></dt>
          <dd>
            <xsl:call-template name="v"><xsl:with-param name="node" select="en:PrimaryAccountNumber"/><xsl:with-param name="bt" select="'BT-87'"/></xsl:call-template>
            <xsl:for-each select="en:HolderName">
              <br/>
              <xsl:value-of select="concat(v:t('holder'), ' ')"/>
              <xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-88'"/></xsl:call-template>
            </xsl:for-each>
          </dd>
        </xsl:for-each>
        <xsl:for-each select="en:DirectDebit">
          <xsl:call-template name="row"><xsl:with-param name="key" select="'mandate'"/><xsl:with-param name="node" select="en:MandateReference"/><xsl:with-param name="bt" select="'BT-89'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'creditor'"/><xsl:with-param name="node" select="en:CreditorIdentifier"/><xsl:with-param name="bt" select="'BT-90'"/></xsl:call-template>
          <xsl:call-template name="row"><xsl:with-param name="key" select="'debited'"/><xsl:with-param name="node" select="en:DebitedAccountIdentifier"/><xsl:with-param name="bt" select="'BT-91'"/></xsl:call-template>
        </xsl:for-each>
        <xsl:call-template name="row"><xsl:with-param name="key" select="'terms'"/><xsl:with-param name="node" select="../en:PaymentTerms"/><xsl:with-param name="bt" select="'BT-20'"/></xsl:call-template>
      </dl>
    </section>
  </xsl:template>

  <!-- ===== Supporting documents ===== -->

  <xsl:template match="en:SupportingDocument">
    <li>
      <p class="doc-ref"><xsl:call-template name="v"><xsl:with-param name="node" select="en:Reference"/><xsl:with-param name="bt" select="'BT-122'"/></xsl:call-template></p>
      <xsl:for-each select="en:Description">
        <p><xsl:call-template name="v"><xsl:with-param name="bt" select="'BT-123'"/></xsl:call-template></p>
      </xsl:for-each>
      <xsl:for-each select="en:ExternalLocation">
        <p><a class="v" title="BT-124" href="{.}" data-path="{v:path(.)}"><xsl:value-of select="."/></a></p>
      </xsl:for-each>
      <xsl:for-each select="en:Attachment">
        <p>
          <a class="v attachment" title="BT-125" href="data:{(@mimeCode, 'application/octet-stream')[1]};base64,{normalize-space(.)}"
             download="{(@filename, ../en:Reference)[1]}" data-value="{.}" data-path="{v:path(.)}">
            <xsl:value-of select="concat(v:t('attachment'), ' ', (@filename, ../en:Reference)[1])"/>
          </a>
          <xsl:for-each select="@mimeCode">
            <span class="code" title="BT-125, mime code"><xsl:value-of select="."/></span>
          </xsl:for-each>
        </p>
      </xsl:for-each>
    </li>
  </xsl:template>

  <!-- ===== Style ===== -->

  <!--
    A sheet of paper on a grey desk on screen, the bare sheet in print.
    Ledger green is the only colour, kept for the amount due and the
    markers of business terms. Figures are tabular so columns line up.
  -->
  <xsl:variable name="css">
:root {
  --desk: #e4e5e0;
  --paper: #ffffff;
  --ink: #22231f;
  --ink-soft: #5c5e56;
  --rule: #d3d5cc;
  --rule-strong: #22231f;
  --ledger: #2e5b3f;
  --ledger-tint: #e8f0ea;
  --serif: Charter, "Bitstream Charter", "Sitka Text", Cambria, Georgia, serif;
  --sans: "Segoe UI", "Helvetica Neue", Arial, system-ui, sans-serif;
}
* { box-sizing: border-box; }
html { background: var(--desk); }
body { margin: 0; padding: 32px 16px; color: var(--ink); font: 14px/1.45 var(--sans); }
.sheet { max-width: 210mm; margin: 0 auto; background: var(--paper); padding: 18mm 16mm 14mm; box-shadow: 0 1px 2px rgba(34, 35, 31, .18), 0 8px 24px rgba(34, 35, 31, .08); }
h1, h2, p, dl, dd, ul { margin: 0; }
h2 { font: 600 13px/1.3 var(--sans); color: var(--ink-soft); margin-bottom: 8px; }
.v[title] { text-decoration: underline dotted transparent; text-underline-offset: 3px; cursor: help; }
.v[title]:hover { text-decoration-color: var(--ledger); }
.amount, .number, .percent, .col-num { font-variant-numeric: tabular-nums; }
.code { color: var(--ink-soft); font-size: 12px; }
.v .code:only-child { color: inherit; font-size: inherit; }
.scheme { margin-left: 6px; padding: 0 4px; border: 1px solid var(--rule); border-radius: 3px; color: var(--ink-soft); font-size: 11px; vertical-align: 1px; }

.head { display: grid; grid-template-columns: 1fr auto; gap: 24px 40px; padding-bottom: 20px; border-bottom: 2px solid var(--rule-strong); }
.issuer-name { font: 600 22px/1.2 var(--serif); }
.issuer-trading { color: var(--ink-soft); }
.address { margin-top: 6px; }
.title-block { text-align: right; min-width: 15em; }
h1 { font: 400 34px/1.05 var(--serif); letter-spacing: -.01em; }
.doc-number { font: 600 17px/1.3 var(--sans); margin-top: 4px; }
.facts { display: grid; grid-template-columns: auto auto; justify-content: end; gap: 2px 14px; margin-top: 12px; }
.facts dt { color: var(--ink-soft); }
.facts dd { text-align: right; }

.parties { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr)); gap: 20px 32px; padding: 20px 0; border-bottom: 1px solid var(--rule); }
.party-name { font: 600 16px/1.3 var(--serif); }
.party-main .party-name { font-size: 18px; }
.pairs { display: grid; grid-template-columns: minmax(6em, auto) minmax(0, 1fr); gap: 2px 12px; margin-top: 8px; }
.pairs dd, .item-details dd { min-width: 0; overflow-wrap: anywhere; }
.scheme { white-space: nowrap; }
.pairs dt { color: var(--ink-soft); }
.pairs.columns { grid-template-columns: minmax(6em, auto) minmax(0, 1fr) minmax(6em, auto) minmax(0, 1fr); }

.references, .notes, .lines, .allowances, .supporting { padding: 18px 0; border-bottom: 1px solid var(--rule); }
.note + .note { margin-top: 10px; }
.note-subject { font-size: 12px; color: var(--ink-soft); }
.note-text, .line-note { white-space: pre-line; }

table { width: 100%; border-collapse: collapse; }
th { font: 600 12px/1.3 var(--sans); color: var(--ink-soft); text-align: left; padding: 6px 8px; border-bottom: 1px solid var(--rule-strong); }
td { padding: 8px; vertical-align: top; border-bottom: 1px solid var(--rule); }
tbody tr:last-child td { border-bottom: 0; }
th.col-num, td.col-num { text-align: right; white-space: nowrap; }
.col-pos { width: 3em; color: var(--ink-soft); }
.lines .col-item { width: 55%; }
.code { white-space: nowrap; }
.col-vat { white-space: nowrap; font-size: 13px; }
.item-name { font-weight: 600; }
.item-description { color: var(--ink-soft); }
.item-details { display: grid; grid-template-columns: fit-content(13em) minmax(9em, 1fr); gap: 0 10px; margin-top: 6px; font-size: 12.5px; }
.item-details dt { color: var(--ink-soft); }
.line-note { margin-top: 6px; font-size: 12.5px; font-style: italic; }
.per { display: block; font-size: 12px; color: var(--ink-soft); }
.amount-cell { font-weight: 600; }
.sign { margin-right: 4px; color: var(--ink-soft); }
.kind { font-weight: 600; }
.reason-code { display: block; font-size: 12.5px; color: var(--ink-soft); }

.settlement { display: grid; grid-template-columns: 1fr minmax(220px, 260px); gap: 28px; padding: 18px 0; border-bottom: 1px solid var(--rule); }
.settlement-left { display: grid; gap: 22px; align-content: start; }
.exemption { display: block; font-size: 12.5px; color: var(--ink-soft); }
.totals table th { font: 400 14px/1.4 var(--sans); color: var(--ink); border: 0; padding: 3px 0; }
.totals table td { border: 0; padding: 3px 0; text-align: right; font-variant-numeric: tabular-nums; }
.totals tr.subtotal th, .totals tr.subtotal td { border-top: 1px solid var(--rule); padding-top: 6px; font-weight: 600; }
.due { margin-top: 14px; padding: 14px 16px; background: var(--ledger-tint); border-left: 4px solid var(--ledger); }
.due-label { font-size: 13px; color: var(--ledger); font-weight: 600; }
.due-amount { font: 600 30px/1.15 var(--serif); color: var(--ledger); font-variant-numeric: tabular-nums; }
.due-amount .currency { font-size: 18px; }
.due-date { margin-top: 4px; }
.accounting-vat { margin-top: 10px; font-size: 12.5px; color: var(--ink-soft); }

.documents { list-style: none; padding: 0; display: grid; gap: 10px; }
.doc-ref { font-weight: 600; }
a { color: var(--ledger); }
.attachment + .code { margin-left: 8px; }

.foot { padding-top: 14px; font-size: 12px; color: var(--ink-soft); }
.foot .pairs { margin: 0 0 8px; }

@media (max-width: 720px) {
  body { padding: 0; }
  .sheet { padding: 20px 16px; box-shadow: none; }
  .head, .settlement { grid-template-columns: 1fr; }
  .title-block { text-align: left; }
  .facts { justify-content: start; }
  .facts dd { text-align: left; }
  .pairs.columns { grid-template-columns: minmax(6em, auto) minmax(0, 1fr); }
  .lines table, .allowances table { display: block; overflow-x: auto; }
  .col-item { min-width: 19em; }
}
@media print {
  html, body { background: none; padding: 0; }
  .sheet { box-shadow: none; max-width: none; padding: 0; }
  @page { size: A4; margin: 16mm 14mm; }
  tr { break-inside: avoid; }
  .v[title]:hover { text-decoration-color: transparent; }
}
  </xsl:variable>

</xsl:stylesheet>

<?xml version="1.0" encoding="UTF-8"?>
<!--
  Rules of invocheck beyond EN 16931, run on a BillingDocument after the
  validation against the schema. The result is an SVRL report, like the
  checks of the syntaxes. Every rule is fatal: an invoice that breaks one is
  invalid.

  BR-INVOCHECK-1  A VAT identifier (BT-31, BT-48, BT-63) with the prefix of an
                  EU member state, EL for Greece or XI for Northern Ireland has
                  the structure of that state: length, digits, letters.
  BR-INVOCHECK-2  Its check digit is right, where the state defines one.
  BR-INVOCHECK-4  The specification identifier (BT-24) names no profile of
                  ZUGFeRD / Factur-X that is no invoice under § 14 UStG:
                  MINIMUM and BASIC WL, as the letter of the German Federal
                  Ministry of Finance (BMF) on the e-invoice says. They lack
                  required content of an invoice, BASIC WL the lines.

  (BR-INVOCHECK-3, a CIUS outside its validity, is reported by the library.)

  Spaces, dots and hyphens in the identifier are ignored. Prefixes of other
  states are left to EN 16931 (BR-CO-9).

  The check digits follow the algorithms the member states publish, as
  implemented for example in python-stdnum. Where a state has no check
  digit, or more than one form whose algorithm is not public, only the
  structure is checked:
  - CZ: 9 digits (birth numbers before 1954 and special numbers),
  - FR: a key with letters (new numbers),
  - LV: personal codes (first digit 0 to 3),
  - XI: government departments (GD) and health authorities (HA).

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet version="2.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns:xs="http://www.w3.org/2001/XMLSchema"
    xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe"
    xmlns:svrl="http://purl.oclc.org/dsdl/svrl"
    xmlns:r="urn:riep-tech:invocheck-rules"
    exclude-result-prefixes="xs en r">

  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>

  <!-- ===== The states ===== -->

  <!--
    Per prefix: the pattern of the number after the prefix, and its
    structure and the name of the state in both languages.
  -->
  <xsl:variable name="r:states">
    <s p="AT" re="^U[0-9]{{8}}$" de="Österreich" en="Austria" fde="U und 8 Ziffern" fen="U and 8 digits"/>
    <s p="BE" re="^([01][0-9]{{9}}|[0-9]{{9}})$" de="Belgien" en="Belgium" fde="10 Ziffern, beginnend mit 0 oder 1" fen="10 digits starting with 0 or 1"/>
    <s p="BG" re="^[0-9]{{9,10}}$" de="Bulgarien" en="Bulgaria" fde="9 oder 10 Ziffern" fen="9 or 10 digits"/>
    <s p="CY" re="^[0-9]{{8}}[A-Z]$" de="Zypern" en="Cyprus" fde="8 Ziffern und ein Buchstabe" fen="8 digits and a letter"/>
    <s p="CZ" re="^[0-9]{{8,10}}$" de="Tschechien" en="Czechia" fde="8, 9 oder 10 Ziffern" fen="8, 9 or 10 digits"/>
    <s p="DE" re="^[1-9][0-9]{{8}}$" de="Deutschland" en="Germany" fde="9 Ziffern, nicht beginnend mit 0" fen="9 digits, not starting with 0"/>
    <s p="DK" re="^[1-9][0-9]{{7}}$" de="Dänemark" en="Denmark" fde="8 Ziffern, nicht beginnend mit 0" fen="8 digits, not starting with 0"/>
    <s p="EE" re="^10[0-9]{{7}}$" de="Estland" en="Estonia" fde="9 Ziffern, beginnend mit 10" fen="9 digits starting with 10"/>
    <s p="EL" re="^[0-9]{{9}}$" de="Griechenland" en="Greece" fde="9 Ziffern" fen="9 digits"/>
    <s p="ES" re="^[0-9A-Z][0-9]{{7}}[0-9A-Z]$" de="Spanien" en="Spain" fde="9 Zeichen: Buchstabe oder Ziffer, 7 Ziffern, Buchstabe oder Ziffer" fen="9 characters: a letter or digit, 7 digits, a letter or digit"/>
    <s p="FI" re="^[0-9]{{8}}$" de="Finnland" en="Finland" fde="8 Ziffern" fen="8 digits"/>
    <s p="FR" re="^[0-9A-HJ-NP-Z]{{2}}[0-9]{{9}}$" de="Frankreich" en="France" fde="2 Zeichen Schlüssel und 9 Ziffern (SIREN)" fen="a key of 2 characters and 9 digits (SIREN)"/>
    <s p="HR" re="^[0-9]{{11}}$" de="Kroatien" en="Croatia" fde="11 Ziffern" fen="11 digits"/>
    <s p="HU" re="^[0-9]{{8}}$" de="Ungarn" en="Hungary" fde="8 Ziffern" fen="8 digits"/>
    <s p="IE" re="^([0-9]{{7}}[A-W][A-IW]?|[0-9][A-Z+*][0-9]{{5}}[A-W])$" de="Irland" en="Ireland" fde="7 Ziffern und 1 oder 2 Buchstaben" fen="7 digits and 1 or 2 letters"/>
    <s p="IT" re="^[0-9]{{11}}$" de="Italien" en="Italy" fde="11 Ziffern" fen="11 digits"/>
    <s p="LT" re="^([0-9]{{7}}1[0-9]|[0-9]{{10}}1[0-9])$" de="Litauen" en="Lithuania" fde="9 oder 12 Ziffern, die vorletzte eine 1" fen="9 or 12 digits, the last but one a 1"/>
    <s p="LU" re="^[0-9]{{8}}$" de="Luxemburg" en="Luxembourg" fde="8 Ziffern" fen="8 digits"/>
    <s p="LV" re="^[0-9]{{11}}$" de="Lettland" en="Latvia" fde="11 Ziffern" fen="11 digits"/>
    <s p="MT" re="^[1-9][0-9]{{7}}$" de="Malta" en="Malta" fde="8 Ziffern, nicht beginnend mit 0" fen="8 digits, not starting with 0"/>
    <s p="NL" re="^[0-9]{{9}}B[0-9]{{2}}$" de="Niederlande" en="Netherlands" fde="9 Ziffern, B und 2 Ziffern" fen="9 digits, B and 2 digits"/>
    <s p="PL" re="^[0-9]{{10}}$" de="Polen" en="Poland" fde="10 Ziffern" fen="10 digits"/>
    <s p="PT" re="^[1-9][0-9]{{8}}$" de="Portugal" en="Portugal" fde="9 Ziffern, nicht beginnend mit 0" fen="9 digits, not starting with 0"/>
    <s p="RO" re="^[1-9][0-9]{{1,9}}$" de="Rumänien" en="Romania" fde="2 bis 10 Ziffern, nicht beginnend mit 0" fen="2 to 10 digits, not starting with 0"/>
    <s p="SE" re="^[0-9]{{10}}01$" de="Schweden" en="Sweden" fde="12 Ziffern, endend auf 01" fen="12 digits ending with 01"/>
    <s p="SI" re="^[1-9][0-9]{{7}}$" de="Slowenien" en="Slovenia" fde="8 Ziffern, nicht beginnend mit 0" fen="8 digits, not starting with 0"/>
    <s p="SK" re="^[1-9][0-9][2-47-9][0-9]{{7}}$" de="Slowakei" en="Slovakia" fde="10 Ziffern, die dritte 2, 3, 4, 7, 8 oder 9" fen="10 digits, the third 2, 3, 4, 7, 8 or 9"/>
    <s p="XI" re="^([0-9]{{9}}|[0-9]{{12}}|GD[0-4][0-9]{{2}}|HA[5-9][0-9]{{2}})$" de="Nordirland" en="Northern Ireland" fde="9 oder 12 Ziffern, oder GD bzw. HA und 3 Ziffern" fen="9 or 12 digits, or GD or HA and 3 digits"/>
  </xsl:variable>

  <!-- ===== Profiles of ZUGFeRD / Factur-X ===== -->

  <!-- The profiles that are no invoice, by their specification identifier
       (Factur-X 1.0 and ZUGFeRD 2.1 and later; ZUGFeRD 2.0). -->
  <xsl:variable name="r:profiles">
    <p id="urn:factur-x.eu:1p0:minimum" name="MINIMUM"/>
    <p id="urn:factur-x.eu:1p0:basicwl" name="BASIC WL"/>
    <p id="urn:zugferd.de:2p0:minimum" name="MINIMUM"/>
    <p id="urn:zugferd.de:2p0:basicwl" name="BASIC WL"/>
  </xsl:variable>

  <!-- ===== Arithmetic ===== -->

  <xsl:function name="r:digits" as="xs:integer*">
    <xsl:param name="s" as="xs:string"/>
    <xsl:sequence select="for $c in string-to-codepoints($s) return $c - 48"/>
  </xsl:function>

  <!-- The sum of the digits times the weights, as far as both go. -->
  <xsl:function name="r:weighted" as="xs:integer">
    <xsl:param name="d" as="xs:integer*"/>
    <xsl:param name="w" as="xs:integer*"/>
    <xsl:sequence select="sum(for $i in 1 to min((count($d), count($w))) return $d[$i] * $w[$i])"/>
  </xsl:function>

  <xsl:function name="r:digit-sum" as="xs:integer">
    <xsl:param name="n" as="xs:integer"/>
    <xsl:sequence select="$n idiv 10 + $n mod 10"/>
  </xsl:function>

  <!-- Luhn: every second digit from the right doubled. -->
  <xsl:function name="r:luhn" as="xs:boolean">
    <xsl:param name="s" as="xs:string"/>
    <xsl:variable name="d" select="reverse(r:digits($s))"/>
    <xsl:sequence select="sum(for $i in 1 to count($d) return if ($i mod 2 = 0) then r:digit-sum(2 * $d[$i]) else $d[$i]) mod 10 = 0"/>
  </xsl:function>

  <!-- ISO 7064 MOD 11,10: the check digit of the digits, recursively. -->
  <xsl:function name="r:mod-11-10" as="xs:integer">
    <xsl:param name="d" as="xs:integer*"/>
    <xsl:param name="p" as="xs:integer"/>
    <xsl:choose>
      <xsl:when test="empty($d)">
        <xsl:sequence select="(11 - $p) mod 10"/>
      </xsl:when>
      <xsl:otherwise>
        <xsl:variable name="s" select="($d[1] + $p) mod 10"/>
        <xsl:sequence select="r:mod-11-10(subsequence($d, 2), (2 * (if ($s = 0) then 10 else $s)) mod 11)"/>
      </xsl:otherwise>
    </xsl:choose>
  </xsl:function>

  <!-- The check digit "11 minus the weighted sum modulo 11", 10 and 11 as given. -->
  <xsl:function name="r:eleven" as="xs:integer">
    <xsl:param name="sum" as="xs:integer"/>
    <xsl:sequence select="(11 - $sum mod 11) mod 11"/>
  </xsl:function>

  <!-- The Spanish check letter of a number. -->
  <xsl:function name="r:es-letter" as="xs:string">
    <xsl:param name="n" as="xs:integer"/>
    <xsl:sequence select="substring('TRWAGMYFPDXBNJZSQVHLCKE', $n mod 23 + 1, 1)"/>
  </xsl:function>

  <!-- ===== Check digits per state ===== -->

  <!-- Whether the check digit of the number n (without prefix) of state p is right. -->
  <xsl:function name="r:check" as="xs:boolean">
    <xsl:param name="p" as="xs:string"/>
    <xsl:param name="n" as="xs:string"/>
    <xsl:variable name="d" select="r:digits($n)"/>
    <xsl:variable name="last" select="$d[last()]"/>
    <xsl:choose>
      <xsl:when test="$p = 'AT'">
        <xsl:variable name="a" select="r:digits(substring($n, 2))"/>
        <xsl:variable name="s" select="sum(for $i in 1 to 7 return r:digit-sum($a[$i] * (if ($i mod 2 = 0) then 2 else 1)))"/>
        <xsl:sequence select="(10 - ($s + 4) mod 10) mod 10 = $a[8]"/>
      </xsl:when>
      <xsl:when test="$p = 'BE'">
        <xsl:variable name="b" select="if (string-length($n) = 9) then concat('0', $n) else $n"/>
        <xsl:sequence select="xs:integer(substring($b, 1, 8)) mod 97 + xs:integer(substring($b, 9)) = 97"/>
      </xsl:when>
      <xsl:when test="$p = 'BG' and count($d) = 9">
        <xsl:variable name="c1" select="r:weighted($d, 1 to 8) mod 11"/>
        <xsl:variable name="c" select="if ($c1 ne 10) then $c1 else (r:weighted($d, 3 to 10) mod 11) mod 10"/>
        <xsl:sequence select="$c = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'BG'">
        <!-- A person, a foreigner, or someone else. -->
        <xsl:variable name="other" select="11 - r:weighted($d, (4, 3, 2, 7, 6, 5, 4, 3, 2)) mod 11"/>
        <xsl:sequence select="(r:weighted($d, (2, 4, 8, 5, 10, 9, 7, 3, 6)) mod 11) mod 10 = $last
            or r:weighted($d, (21, 19, 17, 13, 11, 9, 7, 3, 1)) mod 10 = $last
            or ($other ne 10 and $other mod 11 = $last)"/>
      </xsl:when>
      <xsl:when test="$p = 'CY'">
        <xsl:variable name="odd" select="(1, 0, 5, 7, 9, 13, 15, 17, 19, 21)"/>
        <xsl:variable name="s" select="sum(for $i in 1 to 8 return if ($i mod 2 = 1) then $odd[$d[$i] + 1] else $d[$i])"/>
        <xsl:sequence select="not(starts-with($n, '12')) and codepoints-to-string(65 + $s mod 26) = substring($n, 9)"/>
      </xsl:when>
      <xsl:when test="$p = 'CZ' and count($d) = 8">
        <!-- The rest 0 gives 1, 10 gives 0. -->
        <xsl:variable name="c" select="r:eleven(r:weighted($d, reverse(2 to 8)))"/>
        <xsl:sequence select="$d[1] ne 9 and (if ($c = 0) then 1 else $c mod 10) = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'CZ' and count($d) = 10">
        <!-- A birth number: divisible by 11, or the rest 10 written as 0. -->
        <xsl:sequence select="xs:integer($n) mod 11 = 0 or (xs:integer(substring($n, 1, 9)) mod 11 = 10 and $last = 0)"/>
      </xsl:when>
      <xsl:when test="$p = ('DE', 'HR')">
        <xsl:sequence select="r:mod-11-10(subsequence($d, 1, count($d) - 1), 10) = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'DK'">
        <xsl:sequence select="r:weighted($d, (2, 7, 6, 5, 4, 3, 2, 1)) mod 11 = 0"/>
      </xsl:when>
      <xsl:when test="$p = 'EE'">
        <xsl:sequence select="r:weighted($d, (3, 7, 1, 3, 7, 1, 3, 7, 1)) mod 10 = 0"/>
      </xsl:when>
      <xsl:when test="$p = 'EL'">
        <xsl:sequence select="(r:weighted($d, (256, 128, 64, 32, 16, 8, 4, 2)) mod 11) mod 10 = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'ES'">
        <xsl:variable name="first" select="substring($n, 1, 1)"/>
        <xsl:variable name="check" select="substring($n, 9, 1)"/>
        <xsl:choose>
          <xsl:when test="matches($n, '^[0-9]{8}[A-Z]$')">
            <!-- DNI of a person. -->
            <xsl:sequence select="r:es-letter(xs:integer(substring($n, 1, 8))) = $check"/>
          </xsl:when>
          <xsl:when test="matches($n, '^[XYZ][0-9]{7}[A-Z]$')">
            <!-- NIE of a foreigner: X, Y and Z stand for 0, 1 and 2. -->
            <xsl:sequence select="r:es-letter(xs:integer(concat(string(index-of(('X', 'Y', 'Z'), $first) - 1), substring($n, 2, 7)))) = $check"/>
          </xsl:when>
          <xsl:when test="matches($n, '^[KLM][0-9]{7}[A-Z]$')">
            <xsl:sequence select="r:es-letter(xs:integer(substring($n, 2, 7))) = $check"/>
          </xsl:when>
          <xsl:when test="matches($n, '^[ABCDEFGHJNPQRSUVW][0-9]{7}[0-9A-J]$')">
            <!-- CIF of a legal entity: the check is a digit or a letter. -->
            <xsl:variable name="c" select="r:digits(substring($n, 2, 7))"/>
            <xsl:variable name="s" select="sum(for $i in 1 to 7 return if ($i mod 2 = 1) then r:digit-sum(2 * $c[$i]) else $c[$i])"/>
            <xsl:variable name="k" select="(10 - $s mod 10) mod 10"/>
            <xsl:sequence select="$check = (string($k), substring('JABCDEFGHI', $k + 1, 1))"/>
          </xsl:when>
          <xsl:otherwise>
            <xsl:sequence select="false()"/>
          </xsl:otherwise>
        </xsl:choose>
      </xsl:when>
      <xsl:when test="$p = 'FI'">
        <xsl:sequence select="r:weighted($d, (7, 9, 10, 5, 8, 4, 2, 1)) mod 11 = 0"/>
      </xsl:when>
      <xsl:when test="$p = 'FR'">
        <!-- A numeric key; one with letters is only checked for its structure. -->
        <xsl:sequence select="not(matches($n, '^[0-9]{2}')) or xs:integer(substring($n, 1, 2)) = (12 + 3 * (xs:integer(substring($n, 3)) mod 97)) mod 97"/>
      </xsl:when>
      <xsl:when test="$p = 'HU'">
        <xsl:sequence select="r:weighted($d, (9, 7, 3, 1, 9, 7, 3, 1)) mod 10 = 0"/>
      </xsl:when>
      <xsl:when test="$p = 'IE'">
        <!-- The old form 1X23456A becomes 0234561A. -->
        <xsl:variable name="m" select="if (matches($n, '^[0-9][A-Z+*]')) then concat('0', substring($n, 3, 5), substring($n, 1, 1), substring($n, 8, 1)) else $n"/>
        <xsl:variable name="c" select="r:digits(substring($m, 1, 7))"/>
        <xsl:variable name="extra" select="if (string-length($m) = 9) then 9 * (index-of(('W', 'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'I'), substring($m, 9, 1)) - 1) else 0"/>
        <xsl:variable name="s" select="r:weighted($c, reverse(2 to 8)) + $extra"/>
        <xsl:sequence select="substring('WABCDEFGHIJKLMNOPQRSTUV', $s mod 23 + 1, 1) = substring($m, 8, 1)"/>
      </xsl:when>
      <xsl:when test="$p = 'IT'">
        <xsl:sequence select="r:luhn($n)"/>
      </xsl:when>
      <xsl:when test="$p = 'LT'">
        <xsl:variable name="c" select="subsequence($d, 1, count($d) - 1)"/>
        <xsl:variable name="c1" select="r:weighted($c, for $i in 1 to count($c) return 1 + ($i - 1) mod 9) mod 11"/>
        <xsl:variable name="c2" select="if ($c1 ne 10) then $c1 else (r:weighted($c, for $i in 1 to count($c) return 1 + ($i + 1) mod 9) mod 11) mod 10"/>
        <xsl:sequence select="$c2 = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'LU'">
        <xsl:sequence select="xs:integer(substring($n, 1, 6)) mod 89 = xs:integer(substring($n, 7))"/>
      </xsl:when>
      <xsl:when test="$p = 'LV'">
        <!-- Legal persons; personal codes (0 to 3) only by their structure. -->
        <xsl:sequence select="$d[1] le 3 or r:weighted($d, (9, 1, 4, 8, 3, 10, 2, 5, 7, 6, 1)) mod 11 = 3"/>
      </xsl:when>
      <xsl:when test="$p = 'MT'">
        <xsl:sequence select="r:weighted($d, (3, 4, 6, 7, 8, 9, 10, 1)) mod 37 = 0"/>
      </xsl:when>
      <xsl:when test="$p = 'NL'">
        <!-- The tax number of a company (11 test), or of a sole trader (MOD 97 over NL...). -->
        <xsl:variable name="c" select="r:weighted($d, reverse(2 to 9)) mod 11"/>
        <xsl:variable name="mod97" select="xs:integer(concat('2321', substring($n, 1, 9), '11', substring($n, 11))) mod 97 = 1"/>
        <xsl:sequence select="($c ne 10 and $c = $d[9]) or $mod97"/>
      </xsl:when>
      <xsl:when test="$p = 'PL'">
        <xsl:variable name="c" select="r:weighted($d, (6, 5, 7, 2, 3, 4, 5, 6, 7)) mod 11"/>
        <xsl:sequence select="$c ne 10 and $c = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'PT'">
        <xsl:variable name="c" select="11 - r:weighted($d, reverse(2 to 9)) mod 11"/>
        <xsl:sequence select="(if ($c ge 10) then 0 else $c) = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'RO'">
        <xsl:variable name="c" select="r:digits(substring(concat('0000000000', $n), string-length($n) + 1, 9))"/>
        <xsl:sequence select="((r:weighted($c, (7, 5, 3, 2, 1, 7, 5, 3, 2)) * 10) mod 11) mod 10 = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'SE'">
        <xsl:sequence select="r:luhn(substring($n, 1, 10))"/>
      </xsl:when>
      <xsl:when test="$p = 'SI'">
        <xsl:variable name="c" select="11 - r:weighted($d, reverse(2 to 8)) mod 11"/>
        <xsl:sequence select="$c ne 11 and (if ($c = 10) then 0 else $c) = $last"/>
      </xsl:when>
      <xsl:when test="$p = 'SK'">
        <xsl:sequence select="xs:integer($n) mod 11 = 0"/>
      </xsl:when>
      <xsl:when test="$p = 'XI' and matches($n, '^[0-9]')">
        <!-- The first 9 digits, by the old and the new rule (+55). -->
        <xsl:variable name="s" select="r:weighted($d, (8, 7, 6, 5, 4, 3, 2, 10, 1)) mod 97"/>
        <xsl:sequence select="$s = (0, 42)"/>
      </xsl:when>
      <xsl:otherwise>
        <xsl:sequence select="true()"/>
      </xsl:otherwise>
    </xsl:choose>
  </xsl:function>

  <!-- ===== Report ===== -->

  <xsl:template match="/">
    <svrl:schematron-output title="invocheck rules">
      <xsl:for-each select="/en:BillingDocument/(en:Seller | en:Buyer | en:TaxRepresentative)/en:VATIdentifier">
        <!-- Lenient: spaces, dots, hyphens and lower case letters are accepted. -->
        <xsl:variable name="v" select="upper-case(replace(string(.), '[\s.\-]', ''))"/>
        <xsl:variable name="p" select="substring($v, 1, 2)"/>
        <xsl:variable name="n" select="substring($v, 3)"/>
        <xsl:variable name="state" select="$r:states/s[@p = $p]"/>
        <xsl:variable name="term" select="if (parent::en:Seller) then 'BT-31' else if (parent::en:Buyer) then 'BT-48' else 'BT-63'"/>
        <xsl:variable name="location" select="concat('/BillingDocument[1]/', local-name(..), '[1]/VATIdentifier[1]')"/>
        <xsl:choose>
          <xsl:when test="empty($state)"/>
          <xsl:when test="not(matches($n, $state/@re))">
            <svrl:failed-assert id="BR-INVOCHECK-1" flag="fatal" location="{$location}" test="matches($n, $state/@re)">
              <svrl:text xml:lang="en"><xsl:value-of select="concat('The VAT identifier ', ., ' (', $term, ') does not have the structure of ', $state/@en, ': ', $state/@fen, ' after the prefix ', $p, '.')"/></svrl:text>
              <svrl:text xml:lang="de"><xsl:value-of select="concat('Die USt-IdNr. ', ., ' (', $term, ') hat nicht den Aufbau für ', $state/@de, ': ', $state/@fde, ' nach dem Präfix ', $p, '.')"/></svrl:text>
            </svrl:failed-assert>
          </xsl:when>
          <xsl:when test="not(r:check($p, $n))">
            <svrl:failed-assert id="BR-INVOCHECK-2" flag="fatal" location="{$location}" test="r:check($p, $n)">
              <svrl:text xml:lang="en"><xsl:value-of select="concat('The check digit of the VAT identifier ', ., ' (', $term, ') of ', $state/@en, ' is wrong. The number is probably mistyped.')"/></svrl:text>
              <svrl:text xml:lang="de"><xsl:value-of select="concat('Die Prüfziffer der USt-IdNr. ', ., ' (', $term, ') für ', $state/@de, ' stimmt nicht. Vermutlich ist die Nummer falsch geschrieben.')"/></svrl:text>
            </svrl:failed-assert>
          </xsl:when>
        </xsl:choose>
      </xsl:for-each>
      <xsl:for-each select="/en:BillingDocument/en:ProcessControl/en:SpecificationIdentifier">
        <xsl:variable name="profile" select="$r:profiles/p[@id = normalize-space(current())]"/>
        <xsl:if test="exists($profile)">
          <svrl:failed-assert id="BR-INVOCHECK-4" flag="fatal" location="/BillingDocument[1]/ProcessControl[1]/SpecificationIdentifier[1]" test="empty($profile)">
            <svrl:text xml:lang="en"><xsl:value-of select="concat('The profile ', $profile/@name, ' of ZUGFeRD / Factur-X (', $profile/@id, ', BT-24) is no e-invoice under § 14 UStG, as the letter of the German Federal Ministry of Finance (BMF) on the e-invoice says: it lacks required content of an invoice', if ($profile/@name = 'BASIC WL') then ', such as the invoice lines' else '', '. The invoice is not admissible.')"/></svrl:text>
            <svrl:text xml:lang="de"><xsl:value-of select="concat('Das Profil ', $profile/@name, ' von ZUGFeRD / Factur-X (', $profile/@id, ', BT-24) ist laut BMF-Schreiben zur E-Rechnung keine E-Rechnung im Sinne des § 14 UStG: Ihm fehlen Pflichtangaben einer Rechnung', if ($profile/@name = 'BASIC WL') then ', etwa die Rechnungspositionen' else '', '. Die Rechnung ist nicht zulässig.')"/></svrl:text>
          </svrl:failed-assert>
        </xsl:if>
      </xsl:for-each>
    </svrl:schematron-output>
  </xsl:template>

</xsl:stylesheet>

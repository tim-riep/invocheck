<?xml version="1.0" encoding="UTF-8"?>
<!--
  Generates en16931-codelists.xsd from all published genericode releases.

  Input (assembled by codelistgen):
    <input>
      <codeListBindings .../>                    which element uses which list
      <release version="YYYY-MM-DD">             one per code list release
        <gc:CodeList>...</gc:CodeList>           one per list in that release
      </release>
    </input>

  Output: an XSD 1.1 schema with one complex type that carries one assertion
  per binding. Each assertion picks the code list version that applies on the
  issue date of the document and checks the bound element against it.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet version="3.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns:xs="http://www.w3.org/2001/XMLSchema"
    xmlns:vc="http://www.w3.org/2007/XMLSchema-versioning"
    xmlns:gc="http://docs.oasis-open.org/codelist/ns/genericode/1.0/"
    xmlns:map="http://www.w3.org/2005/xpath-functions/map"
    xmlns:cl="urn:riep-tech:codelistgen"
    xmlns:msg="https://github.com/tim-riep/go-xslt/xsd/messages"
    exclude-result-prefixes="gc map cl"
    expand-text="yes">

  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>

  <!-- Documentation texts of the generated schema, wrapped by cl:wrap. -->
  <xsl:variable name="doc-schema" as="xs:string">
    Checks coded values against the code lists of the core invoice model.
    Code lists are revised regularly, so a code may be valid for an older
    document and invalid for a newer one, or the other way round. Every check
    therefore takes the issue date of the document and uses the code list
    version that was in force on that day. A version applies from its release
    date until the next release with different content. Documents issued
    before the oldest release are checked against the oldest release.
  </xsl:variable>
  <xsl:variable name="doc-type" as="xs:string">
    Base type of the billing document that holds the code list assertions.
    It has no content of its own. The billing document type extends it and
    thereby inherits all assertions.
  </xsl:variable>

  <xsl:variable name="input" select="/input"/>
  <xsl:variable name="bindings" select="$input/codeListBindings"/>
  <xsl:variable name="releases" as="element(release)*">
    <xsl:perform-sort select="$input/release">
      <xsl:sort select="xs:date(@version)"/>
    </xsl:perform-sort>
  </xsl:variable>

  <!--
    All versions of one code list, oldest first, with consecutive versions of
    identical content merged. Each segment is a map with
      from  : first release date the content applies to
      codes : the codes in the order of that release's file
  -->
  <xsl:function name="cl:segments" as="map(*)*">
    <xsl:param name="list" as="xs:string"/>
    <xsl:variable name="versions" as="map(*)*">
      <xsl:for-each select="$releases">
        <xsl:variable name="doc" select="gc:CodeList[Identification/ShortName = $list]"/>
        <xsl:if test="exists($doc)">
          <xsl:variable name="codes" as="xs:string*"
              select="$doc/SimpleCodeList/Row/Value[@ColumnRef = 'Code']/SimpleValue ! normalize-space(.)"/>
          <xsl:sequence select="map {
              'from'  : string(@version),
              'codes' : distinct-values($codes),
              'key'   : string-join(sort(distinct-values($codes)), ' ')
            }"/>
        </xsl:if>
      </xsl:for-each>
    </xsl:variable>
    <xsl:iterate select="$versions">
      <xsl:param name="last-key" as="xs:string?" select="()"/>
      <xsl:if test="not(.?key = $last-key)">
        <xsl:sequence select="."/>
      </xsl:if>
      <xsl:next-iteration>
        <xsl:with-param name="last-key" select="string(.?key)"/>
      </xsl:next-iteration>
    </xsl:iterate>
  </xsl:function>

  <!--
    Wraps a text to lines of at most 72 characters. Each line is indented by
    $indent spaces, the closing line by two spaces less, so the text sits
    neatly inside an indented xs:documentation element.
  -->
  <xsl:function name="cl:wrap" as="xs:string">
    <xsl:param name="text" as="xs:string"/>
    <xsl:param name="indent" as="xs:integer"/>
    <xsl:variable name="pad" select="string-join((1 to $indent) ! ' ')"/>
    <xsl:variable name="lines" as="xs:string*">
      <xsl:iterate select="tokenize(normalize-space($text), ' ')">
        <xsl:param name="line" as="xs:string" select="''"/>
        <xsl:on-completion>
          <xsl:sequence select="$line[. != '']"/>
        </xsl:on-completion>
        <xsl:choose>
          <xsl:when test="$line = ''">
            <xsl:next-iteration><xsl:with-param name="line" select="string(.)"/></xsl:next-iteration>
          </xsl:when>
          <xsl:when test="string-length($line) + 1 + string-length(.) le 72">
            <xsl:next-iteration><xsl:with-param name="line" select="$line || ' ' || ."/></xsl:next-iteration>
          </xsl:when>
          <xsl:otherwise>
            <xsl:sequence select="$line"/>
            <xsl:next-iteration><xsl:with-param name="line" select="string(.)"/></xsl:next-iteration>
          </xsl:otherwise>
        </xsl:choose>
      </xsl:iterate>
    </xsl:variable>
    <xsl:sequence select="string-join($lines ! ('&#10;' || $pad || .)) || '&#10;' || substring($pad, 3)"/>
  </xsl:function>

  <!--
    Membership test of a value in a list of codes. $value is an XPath
    expression over $c, by default string($c). The codes are joined into one
    string literal with | as separator, for example
      (not(contains(string($c), '|')) and contains('|380|381|', concat('|', string($c), '|')))
    A single string keeps the expression flat even for lists with thousands
    of codes, where a sequence literal of the same size overflows the parser
    stack of some XPath processors. The first condition rules out values
    that contain the separator and could otherwise match across two codes.
  -->
  <xsl:function name="cl:member" as="xs:string">
    <xsl:param name="codes" as="xs:string*"/>
    <xsl:param name="value" as="xs:string"/>
    <xsl:variable name="list" select="string-join($codes ! replace(., '''', ''''''), '|')"/>
    <xsl:sequence select="'(not(contains(' || $value || ', ''|'')) and contains(''|' || $list || '|'', concat(''|'', ' || $value || ', ''|'')))'"/>
  </xsl:function>

  <!--
    Assertion test for one binding. binding/@value optionally replaces the
    compared value, for example substring(string($c), 1, 2) to check a
    prefix. binding/@additional adds codes, separated by spaces, that are
    accepted on top of every version of the list.
  -->
  <xsl:function name="cl:test" as="xs:string">
    <xsl:param name="binding" as="element(binding)"/>
    <xsl:param name="segments" as="map(*)+"/>
    <xsl:variable name="date" select="'xs:date(' || $bindings/@issueDatePath || ')'"/>
    <xsl:variable name="value" select="string(($binding/@value, 'string($c)')[1])"/>
    <xsl:variable name="additional" select="tokenize(normalize-space($binding/@additional), ' ')"/>
    <xsl:variable name="check" as="xs:string+">
      <xsl:for-each select="$segments">
        <xsl:variable name="pos" select="position()"/>
        <xsl:variable name="codes" select="distinct-values((.?codes, $additional))"/>
        <xsl:choose>
          <xsl:when test="$pos lt count($segments)">
            <xsl:sequence select="'if (' || $date || ' lt xs:date(''' || $segments[$pos + 1]?from || ''')) then ' || cl:member($codes, $value)"/>
          </xsl:when>
          <xsl:otherwise>
            <xsl:sequence select="cl:member($codes, $value)"/>
          </xsl:otherwise>
        </xsl:choose>
      </xsl:for-each>
    </xsl:variable>
    <xsl:sequence select="'every $c in ' || $binding/@path || ' satisfies (' || string-join($check, ' else ') || ')'"/>
  </xsl:function>

  <xsl:template match="/">
    <xsl:if test="empty($bindings)">
      <xsl:message terminate="yes">No codeListBindings element in the input.</xsl:message>
    </xsl:if>
    <xsl:if test="empty($releases)">
      <xsl:message terminate="yes">No genericode release in the input.</xsl:message>
    </xsl:if>

    <xsl:comment>
  Code list rules for an XML representation of the EN 16931-1:2017
  core invoice model.

  GENERATED FILE, DO NOT EDIT. Created by codelistgen from the genericode
  releases {string-join($releases/@version, ', ')}.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
</xsl:comment>
    <xsl:text>&#10;</xsl:text>

    <xs:schema
        targetNamespace="{$bindings/@targetNamespace}"
        elementFormDefault="qualified"
        attributeFormDefault="unqualified"
        vc:minVersion="1.1"
        version="{$releases[last()]/@version}">
      <xsl:namespace name="en" select="string($bindings/@targetNamespace)"/>
      <xsl:namespace name="msg" select="'https://github.com/tim-riep/go-xslt/xsd/messages'"/>

      <xs:annotation>
        <xs:documentation xml:lang="en">{cl:wrap($doc-schema, 6)}</xs:documentation>
      </xs:annotation>

      <xs:complexType name="{$bindings/@typeName}">
        <xs:annotation>
          <xs:documentation xml:lang="en">{cl:wrap($doc-type, 8)}</xs:documentation>
        </xs:annotation>
        <xs:sequence/>

        <xsl:for-each select="$bindings/binding">
          <xsl:variable name="segments" select="cl:segments(@list)"/>
          <xsl:if test="some $code in $segments ! .?codes satisfies contains($code, '|')">
            <xsl:message terminate="yes">Code list '{@list}' contains a code with the separator character |.</xsl:message>
          </xsl:if>
          <xsl:if test="empty($segments)">
            <xsl:message terminate="yes">Binding {@term} refers to code list '{@list}', which is not part of any release.</xsl:message>
          </xsl:if>
          <xs:assert test="{cl:test(., $segments)}">
            <xs:annotation>
              <!-- Readable messages for validators that support them, see go-xslt. -->
              <xs:appinfo>
                <msg:message rule="{@term}" xml:lang="en">{@term}: {if (@value) then 'the prefix of the value' else 'the value'} is not a valid code of list {@list} on the issue date.</msg:message>
                <msg:message rule="{@term}" xml:lang="de">{@term}: {if (@value) then 'Das Präfix des Werts' else 'Der Wert'} ist am Rechnungsdatum kein gültiger Code der Liste {@list}.</msg:message>
              </xs:appinfo>
              <xsl:variable name="doc-assert" as="xs:string">
                {@term}: {if (@value) then 'the value ' || @value || ' of' else ''}
                every {@path} must be a code of list {@list}{if (@additional) then ' or one of ' || @additional else ''}
                in the version that applies on the issue date. Versions with
                distinct content start on {string-join($segments ! .?from, ', ')}.
                {if (@rule) then 'This implements ' || @rule || '.' else ''}
              </xsl:variable>
              <xs:documentation xml:lang="en">{cl:wrap($doc-assert, 10)}</xs:documentation>
            </xs:annotation>
          </xs:assert>
        </xsl:for-each>
      </xs:complexType>

    </xs:schema>
  </xsl:template>

</xsl:stylesheet>

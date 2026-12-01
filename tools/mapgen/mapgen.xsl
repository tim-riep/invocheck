<?xml version="1.0" encoding="UTF-8"?>
<!--
  Generates the mapping stylesheets between a syntax binding of EN 16931,
  such as UBL 2.1 or UN/CEFACT CII D16B, and the BillingDocument format from
  one mapping table.

  Input (assembled by mapgen):
    <input>
      <m:mapping>...</m:mapping>   the mapping table
      <syntax>...</syntax>         catalog of the schemas of the syntax
      <ours>...</ours>             catalog of the BillingDocument schema
    </input>

  The catalogs are built by mapgen with the XSD API of go-xslt, see
  catalog.go. They hold child elements in schema order with their types and
  cardinalities, and the attributes of our types. The syntax catalog is
  keyed by type, so every lookup on the syntax side walks a path of steps
  from a root type.

  The mapping names its syntax in @syntax, for example ubl. The paths on the
  syntax side are then read from the attributes ubl, ubl-write and so on,
  and the generated files, handlers and check rules carry that name.

  Parameter $direction: to-syntax, from-syntax or checks.

  The output order of every element follows the target schema. It is fixed
  at generation time, so the generated stylesheets need no schema at run
  time and contain no sorting logic.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet version="3.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns:xs="http://www.w3.org/2001/XMLSchema"
    xmlns:map="http://www.w3.org/2005/xpath-functions/map"
    xmlns:axsl="urn:riep-tech:mapgen:alias"
    xmlns:m="urn:riep-tech:syntax-mapping"
    xmlns:g="urn:riep-tech:mapgen"
    exclude-result-prefixes="xs map m g"
    expand-text="yes">

  <xsl:namespace-alias stylesheet-prefix="axsl" result-prefix="xsl"/>
  <xsl:output method="xml" indent="yes" encoding="UTF-8"/>

  <xsl:param name="direction" as="xs:string" select="'to-syntax'"/>

  <xsl:variable name="mapping" select="/input/m:mapping"/>
  <xsl:variable name="document" select="$mapping/m:document"/>
  <xsl:variable name="ours" select="/input/ours"/>
  <xsl:variable name="syntax" select="/input/syntax"/>

  <!-- Name of the syntax, for example ubl: the attribute of the paths. -->
  <xsl:variable name="sx" select="string($mapping/@syntax)"/>
  <!-- Prefix of the check rules, for example UBL-MAP. -->
  <xsl:variable name="rule-prefix" select="upper-case($sx) || '-MAP'"/>

  <!--
    Root elements of the syntax. A root with @when is written when the
    condition holds on our side, the root without @when otherwise. A root
    with @paths reads its own paths from the attributes ubl-<paths>, if
    given, for example ubl-credit-note.
  -->
  <xsl:variable name="roots" select="$mapping/m:root"/>
  <xsl:variable name="variant" select="$roots[@paths]"/>

  <xsl:variable name="ns" as="map(xs:string, xs:string)" select="map:merge((
      map { 'en' : 'https://xsd.riep-tech.de/electronic-invoicing/europe' },
      $mapping/m:namespace ! map { string(@prefix) : string(@uri) },
      $roots ! map { string(@prefix) : string(@uri) }))"/>

  <!-- Component prefixes, declared once on the root element of the output. -->
  <xsl:variable name="components" as="xs:string*">
    <xsl:perform-sort select="$mapping/m:namespace/string(@prefix)">
      <xsl:sort select="."/>
    </xsl:perform-sort>
  </xsl:variable>

  <!-- ===== Paths of a mapping entry on the syntax side ===== -->

  <xsl:function name="g:attr" as="attribute()?">
    <xsl:param name="node" as="element()"/>
    <xsl:param name="name" as="xs:string"/>
    <xsl:sequence select="$node/@*[namespace-uri() = '' and local-name() = $name]"/>
  </xsl:function>

  <!-- The path for reading, for example @ubl. -->
  <xsl:function name="g:read-path" as="attribute()?">
    <xsl:param name="node" as="element()"/>
    <xsl:sequence select="g:attr($node, $sx)"/>
  </xsl:function>

  <!-- The path for writing, if it differs, for example @ubl-write. -->
  <xsl:function name="g:write-path" as="attribute()?">
    <xsl:param name="node" as="element()"/>
    <xsl:sequence select="g:attr($node, $sx || '-write')"/>
  </xsl:function>

  <!-- The path in the variant root, if it differs, for example @ubl-credit-note. -->
  <xsl:function name="g:variant-path" as="attribute()?">
    <xsl:param name="node" as="element()"/>
    <xsl:sequence select="if ($variant) then g:attr($node, $sx || '-' || $variant/@paths) else ()"/>
  </xsl:function>

  <!-- The path of a mapping entry for one root, empty if it has none. -->
  <xsl:function name="g:syn-path" as="xs:string?">
    <xsl:param name="node" as="element()"/>
    <xsl:param name="root" as="xs:string"/>
    <xsl:sequence select="(if ($root = $variant/g:key(.)) then g:variant-path($node) else (), g:read-path($node))[1]/string()"/>
  </xsl:function>

  <!-- Key of a root: its local name, for example Invoice. -->
  <xsl:function name="g:key" as="xs:string">
    <xsl:param name="root" as="element(m:root)"/>
    <xsl:sequence select="replace($root/@name, '^.*:', '')"/>
  </xsl:function>

  <!-- The root element as it is named in XPath, for example inv:Invoice. -->
  <xsl:function name="g:root-qname" as="xs:string">
    <xsl:param name="root" as="element(m:root)"/>
    <xsl:sequence select="$root/@prefix || ':' || g:key($root)"/>
  </xsl:function>

  <xsl:function name="g:root-type" as="xs:string">
    <xsl:param name="key" as="xs:string"/>
    <xsl:variable name="decl" select="$syntax/root[@name = $key]"/>
    <xsl:if test="empty($decl)">
      <xsl:message terminate="yes">Root {$key} is not in the catalog.</xsl:message>
    </xsl:if>
    <xsl:sequence select="string($decl/@type)"/>
  </xsl:function>

  <!-- ===== Schema lookups, answered from the catalog ===== -->

  <xsl:function name="g:ours-type-decl" as="element(type)">
    <xsl:param name="type" as="xs:string"/>
    <xsl:variable name="decl" select="$ours/type[@name = $type]"/>
    <xsl:if test="count($decl) ne 1">
      <xsl:message terminate="yes">Type {$type} is not declared in the BillingDocument schema.</xsl:message>
    </xsl:if>
    <xsl:sequence select="$decl"/>
  </xsl:function>

  <xsl:function name="g:ours-child" as="element(child)">
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="child" as="xs:string"/>
    <xsl:variable name="decl" select="g:ours-type-decl($type)/child[@name = 'en:' || $child]"/>
    <xsl:if test="empty($decl)">
      <xsl:message terminate="yes">en:{$child} is not a child of type {$type} in the schema.</xsl:message>
    </xsl:if>
    <xsl:sequence select="$decl"/>
  </xsl:function>

  <!-- Type name of a child element in one of our types. -->
  <xsl:function name="g:ours-child-type" as="xs:string">
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="child" as="xs:string"/>
    <xsl:sequence select="string(g:ours-child($type, $child)/@type)"/>
  </xsl:function>

  <!--
    Attribute names of a child element of one of our types. These attributes
    are copied in both directions under the same name.
  -->
  <xsl:function name="g:ours-child-attributes" as="xs:string*">
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="child" as="xs:string"/>
    <xsl:sequence select="$ours/type[@name = g:ours-child-type($type, $child)]/attribute/string(@name)"/>
  </xsl:function>

  <!--
    Attributes of a term that are copied under their own name: those of our
    type, without the ones that other terms map to an element of their own,
    as the scheme of an object identifier to ram:ReferenceTypeCode in CII.
  -->
  <xsl:function name="g:copied-attributes" as="xs:string*">
    <xsl:param name="term" as="element()"/>
    <xsl:param name="type" as="xs:string"/>
    <xsl:variable name="child" select="g:local($term)"/>
    <xsl:variable name="taken" select="$term/../m:term[@ours][g:ours-attribute(.) != ''][g:local(.) = $child] ! g:ours-attribute(.)"/>
    <xsl:sequence select="g:ours-child-attributes($type, $child)[not(. = $taken)]"/>
  </xsl:function>

  <!--
    Copies the given attributes, as an instruction of the generated
    stylesheet. $rename maps our names to names in the syntax, for example
    schemeID=listID. $to-syntax gives the direction.
  -->
  <xsl:template name="copy-attributes">
    <xsl:param name="names" as="xs:string*"/>
    <xsl:param name="rename" as="xs:string?" select="()"/>
    <xsl:param name="to-syntax" as="xs:boolean" select="true()"/>
    <xsl:variable name="pairs" select="tokenize($rename)"/>
    <xsl:for-each select="$pairs[not(substring-before(., '=') = $names)]">
      <xsl:message terminate="yes">Attribute rename {.}: our type has no attribute {substring-before(., '=')}.</xsl:message>
    </xsl:for-each>
    <xsl:variable name="plain" select="$names[not(. = $pairs ! substring-before(., '='))]"/>
    <xsl:if test="exists($plain)">
      <axsl:copy-of select="{string-join($plain ! ('@' || .), ' | ')}"/>
    </xsl:if>
    <xsl:for-each select="$pairs">
      <xsl:variable name="ours" select="substring-before(., '=')"/>
      <xsl:variable name="theirs" select="substring-after(., '=')"/>
      <axsl:for-each select="@{if ($to-syntax) then $ours else $theirs}">
        <axsl:attribute name="{if ($to-syntax) then $theirs else $ours}" select="."/>
      </axsl:for-each>
    </xsl:for-each>
  </xsl:template>

  <!-- Child element names of one of our types, prefixed with en:, in schema order. -->
  <xsl:function name="g:ours-order" as="xs:string*">
    <xsl:param name="type" as="xs:string"/>
    <xsl:sequence select="g:ours-type-decl($type)/child/string(@name)"/>
  </xsl:function>

  <xsl:function name="g:ours-repeats" as="xs:boolean">
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="child" as="xs:string"/>
    <xsl:sequence select="g:ours-child($type, $child)/@max != '1'"/>
  </xsl:function>

  <!-- Children of a type of the syntax, in schema order. -->
  <xsl:function name="g:syn-children" as="element(child)*">
    <xsl:param name="type" as="xs:string"/>
    <xsl:variable name="decl" select="$syntax/type[@name = $type][child]"/>
    <xsl:if test="empty($decl)">
      <xsl:message terminate="yes">Type {$type} of the syntax has no child elements.</xsl:message>
    </xsl:if>
    <xsl:sequence select="$decl/child"/>
  </xsl:function>

  <!-- Type of a child element of a type of the syntax, with a clear error if it is no child. -->
  <xsl:function name="g:child-type" as="xs:string">
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="child" as="xs:string"/>
    <xsl:variable name="decl" select="g:syn-children($type)[@name = $child]"/>
    <xsl:if test="empty($decl)">
      <xsl:message terminate="yes">{$child} is not a child of {$type} in the schema.</xsl:message>
    </xsl:if>
    <xsl:sequence select="string($decl[1]/@type)"/>
  </xsl:function>

  <!-- Type at the end of a path of steps; attribute steps are skipped. -->
  <xsl:function name="g:path-type" as="xs:string">
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="steps" as="xs:string*"/>
    <xsl:variable name="elements" select="$steps[not(starts-with(., '@'))]"/>
    <xsl:sequence select="if (empty($elements)) then $type
        else g:path-type(g:child-type($type, g:name($elements[1])), subsequence($elements, 2))"/>
  </xsl:function>

  <!-- Required attributes of a value type, for example currencyID of a UBL amount. -->
  <xsl:function name="g:syn-required" as="xs:string*">
    <xsl:param name="type" as="xs:string"/>
    <xsl:sequence select="tokenize($syntax/type[@name = $type]/@required)"/>
  </xsl:function>

  <xsl:function name="g:syn-order" as="xs:string*">
    <xsl:param name="type" as="xs:string"/>
    <xsl:sequence select="g:syn-children($type)/string(@name)"/>
  </xsl:function>

  <!--
    Whether a path may yield more than one value below an element of the
    given type: true as soon as one of its steps may occur more than once.
  -->
  <xsl:function name="g:syn-multiple" as="xs:boolean">
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="steps" as="xs:string*"/>
    <xsl:choose>
      <xsl:when test="empty($steps) or starts-with($steps[1], '@')">
        <xsl:sequence select="false()"/>
      </xsl:when>
      <xsl:otherwise>
        <xsl:variable name="name" select="g:name($steps[1])"/>
        <xsl:sequence select="g:syn-repeatable($type, $name)
            or g:syn-multiple(g:child-type($type, $name), subsequence($steps, 2))"/>
      </xsl:otherwise>
    </xsl:choose>
  </xsl:function>

  <!-- Position of a step in an order, with a clear error if it is not allowed there. -->
  <xsl:function name="g:position" as="xs:integer">
    <xsl:param name="step" as="xs:string"/>
    <xsl:param name="order" as="xs:string*"/>
    <xsl:param name="parent" as="xs:string"/>
    <xsl:variable name="pos" select="index-of($order, $step)"/>
    <xsl:if test="empty($pos)">
      <xsl:message terminate="yes">{$step} is not a child of {$parent} in the schema.</xsl:message>
    </xsl:if>
    <xsl:sequence select="$pos[1]"/>
  </xsl:function>

  <!--
    Splits a path into steps. A step is a QName with an optional predicate
    that fixes a value, for example
      cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']
      cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']
  -->
  <xsl:function name="g:steps" as="xs:string+">
    <xsl:param name="path" as="xs:string"/>
    <xsl:variable name="step" select="'([a-z]+:[A-Za-z][A-Za-z0-9]*(\[[^\]]*\])?|@[A-Za-z]+)'"/>
    <xsl:if test="not(matches(normalize-space($path), '^' || $step || '(\s*/\s*' || $step || ')*$'))">
      <xsl:message terminate="yes">Path {$path} is not supported. Use steps like cac:X/cbc:Y with predicates of the form [path = 'value'].</xsl:message>
    </xsl:if>
    <xsl:analyze-string select="normalize-space($path)" regex="{$step}">
      <xsl:matching-substring>
        <xsl:sequence select="."/>
      </xsl:matching-substring>
    </xsl:analyze-string>
  </xsl:function>

  <xsl:function name="g:name" as="xs:string">
    <xsl:param name="step" as="xs:string"/>
    <xsl:sequence select="replace($step, '\[.*$', '')"/>
  </xsl:function>

  <!-- The fixed value of a step predicate as an item, or nothing. -->
  <xsl:function name="g:fixed" as="element(g:item)?">
    <xsl:param name="step" as="xs:string"/>
    <xsl:analyze-string select="$step" regex="^[^\[]+\[\s*([^=\]]+?)\s*=\s*'([^']*)'\s*\]$">
      <xsl:matching-substring>
        <g:item ours="" id="fixed" repeats="false" const="{regex-group(2)}">
          <xsl:for-each select="g:steps(regex-group(1))">
            <g:s>{.}</g:s>
          </xsl:for-each>
        </g:item>
      </xsl:matching-substring>
    </xsl:analyze-string>
    <xsl:if test="contains($step, '[') and not(matches($step, '^[^\[]+\[\s*[^=\]]+?\s*=\s*''[^'']*''\s*\]$'))">
      <xsl:message terminate="yes">Predicate in {$step} is not supported. Use [path = 'value'].</xsl:message>
    </xsl:if>
  </xsl:function>

  <!--
    Our side of an entry. @ours names a single element such as en:Name. It
    may carry a predicate that selects some occurrences, such as
    en:Identifier[@schemeID], and it may end in an attribute of the element,
    such as en:BilledObjectIdentifier/@schemeID, for a term that maps that
    attribute to an element of its own.
  -->
  <xsl:variable name="ours-pattern" select="'^en:([A-Za-z][A-Za-z0-9]*)(\[.+\])?(/@([A-Za-z]+))?$'"/>

  <!-- Local name of the element on our side, with a clear error otherwise. -->
  <xsl:function name="g:local" as="xs:string">
    <xsl:param name="node" as="element()"/>
    <xsl:variable name="ours" select="normalize-space($node/@ours)"/>
    <xsl:if test="not(matches($ours, $ours-pattern))">
      <xsl:message terminate="yes">{$node/@id}: ours must be a single element such as en:Name, found {$ours}.</xsl:message>
    </xsl:if>
    <xsl:sequence select="replace($ours, $ours-pattern, '$1')"/>
  </xsl:function>

  <!-- The attribute that an entry maps, or the empty string. -->
  <xsl:function name="g:ours-attribute" as="xs:string">
    <xsl:param name="node" as="element()"/>
    <xsl:variable name="ours" select="normalize-space($node/@ours)"/>
    <xsl:sequence select="if (matches($ours, $ours-pattern)) then replace($ours, $ours-pattern, '$4') else ''"/>
  </xsl:function>

  <!-- A conversion of the value, named in @convert. -->
  <xsl:function name="g:conversion" as="element(m:conversion)?">
    <xsl:param name="name" as="xs:string?"/>
    <xsl:if test="$name">
      <xsl:variable name="decl" select="$mapping/m:conversion[@name = $name]"/>
      <xsl:if test="count($decl) ne 1">
        <xsl:message terminate="yes">Conversion {$name} is not defined in the mapping.</xsl:message>
      </xsl:if>
      <xsl:sequence select="$decl"/>
    </xsl:if>
  </xsl:function>

  <!-- Expression for the value written to the syntax, with . as our value. -->
  <xsl:function name="g:write-value" as="xs:string">
    <xsl:param name="convert" as="xs:string?"/>
    <xsl:sequence select="(g:conversion($convert)/@write, '.')[1]"/>
  </xsl:function>

  <!-- Expression for the value read from the syntax, with . as its value. -->
  <xsl:function name="g:read-value" as="xs:string">
    <xsl:param name="convert" as="xs:string?"/>
    <xsl:sequence select="(g:conversion($convert)/@read, '.')[1]"/>
  </xsl:function>

  <!-- A copy of an item with other values for some attributes. -->
  <xsl:function name="g:with" as="element(g:item)">
    <xsl:param name="item" as="element(g:item)"/>
    <xsl:param name="ours" as="xs:string"/>
    <xsl:param name="steps" as="xs:string*"/>
    <xsl:param name="repeats" as="xs:string"/>
    <g:item>
      <xsl:sequence select="$item/@*"/>
      <xsl:attribute name="ours" select="$ours"/>
      <xsl:attribute name="repeats" select="$repeats"/>
      <xsl:for-each select="$steps">
        <g:s>{.}</g:s>
      </xsl:for-each>
      <xsl:sequence select="$item/g:children"/>
    </g:item>
  </xsl:function>

  <!--
    Steps for writing. By default the same path is written that is read.
    The write path (for example @ubl-write) gives a different path for
    writing, with the same elements but other predicates: for example a
    fixed [cac:TaxScheme/cbc:ID = 'VAT'] that is written but not required
    when reading, or a value for a predicate [path != 'VAT'] that only
    selects when reading.
  -->
  <xsl:function name="g:write-steps" as="xs:string*">
    <xsl:param name="steps" as="xs:string*"/>
    <xsl:param name="node" as="element()"/>
    <xsl:variable name="write" select="if (g:write-path($node)) then g:steps(g:write-path($node)) else $steps"/>
    <xsl:if test="g:write-path($node) and g:variant-path($node)">
      <xsl:message terminate="yes">{$node/@id}: {$sx}-write together with {$sx}-{$variant/@paths} is not supported.</xsl:message>
    </xsl:if>
    <xsl:if test="g:write-path($node) and not(deep-equal($write ! g:name(.), $steps ! g:name(.)))">
      <xsl:message terminate="yes">{$node/@id}: {$sx}-write must name the same elements as {$sx}, only the predicates may differ.</xsl:message>
    </xsl:if>
    <xsl:for-each select="$write[contains(., '!=')]">
      <xsl:message terminate="yes">{$node/@id}: the predicate in {.} only selects when reading. Give the path to write in {$sx}-write.</xsl:message>
    </xsl:for-each>
    <xsl:sequence select="$write"/>
  </xsl:function>

  <!--
    Whether two items that share a container need the same single child
    element of it in different ways, so that they cannot share it.
  -->
  <xsl:function name="g:conflict" as="xs:boolean">
    <xsl:param name="a" as="element(g:item)"/>
    <xsl:param name="b" as="element(g:item)"/>
    <xsl:param name="container" as="xs:string"/>
    <xsl:sequence select="count($a/g:s) gt 1 and count($b/g:s) gt 1
        and not($a/@kind = ('always', 'present') or $b/@kind = ('always', 'present'))
        and g:name($a/g:s[2]) = g:name($b/g:s[2])
        and not(g:syn-repeatable($container, g:name($a/g:s[2])))
        and ($a/g:s[2] != $b/g:s[2] or count($a/g:s) = 2 or count($b/g:s) = 2)
        and not(g:value-or-attribute($a) and g:value-or-attribute($b) and $a/g:s[2] = $b/g:s[2]
                and not(count($a/g:s) = 2 and count($b/g:s) = 2)
                and not($a/g:s[3] = $b/g:s[3]))"/>
  </xsl:function>

  <!-- Whether an item fills the element of its second step, or an attribute of it. -->
  <xsl:function name="g:value-or-attribute" as="xs:boolean">
    <xsl:param name="item" as="element(g:item)"/>
    <xsl:sequence select="count($item/g:s) = 2 or (count($item/g:s) = 3 and starts-with($item/g:s[3], '@'))"/>
  </xsl:function>

  <!-- Splits items into as few conflict-free groups as possible, greedily. -->
  <xsl:function name="g:partition" as="element(g:part)*">
    <xsl:param name="items" as="element(g:item)*"/>
    <xsl:param name="container" as="xs:string"/>
    <xsl:iterate select="$items">
      <xsl:param name="parts" as="element(g:part)*" select="()"/>
      <xsl:on-completion>
        <xsl:sequence select="$parts"/>
      </xsl:on-completion>
      <xsl:variable name="item" select="."/>
      <xsl:variable name="fit" select="($parts[every $i in g:item satisfies not(g:conflict($i, $item, $container))])[1]"/>
      <xsl:next-iteration>
        <xsl:with-param name="parts" as="element(g:part)*">
          <xsl:for-each select="$parts">
            <g:part>
              <xsl:sequence select="g:item"/>
              <xsl:if test=". is $fit">
                <xsl:sequence select="$item"/>
              </xsl:if>
            </g:part>
          </xsl:for-each>
          <xsl:if test="empty($fit)">
            <g:part>
              <xsl:sequence select="$item"/>
            </g:part>
          </xsl:if>
        </xsl:with-param>
      </xsl:next-iteration>
    </xsl:iterate>
  </xsl:function>

  <!--
    Whether an item gets its own path from its next step on. A repeating
    item gets it at the last step of its path that the syntax allows more
    than once: the steps before are shared, as cac:TaxTotal is shared by all
    cac:TaxSubtotal in UBL.
  -->
  <xsl:function name="g:starts-own" as="xs:boolean">
    <xsl:param name="item" as="element(g:item)"/>
    <xsl:param name="parent" as="xs:string"/>
    <xsl:sequence select="$item/@ours != '.' and (
        ($item/@repeats = 'true' and (count($item/g:s) = 1
            or (g:syn-repeatable($parent, g:name($item/g:s[1]))
                and not(g:syn-multiple(g:child-type($parent, g:name($item/g:s[1])), $item/g:s[position() gt 1] ! g:name(.))))))
        or ($item/@kind = 'group' and count($item/g:s) = 1))"/>
  </xsl:function>

  <!-- Whether a child element may occur more than once in an element of the given type. -->
  <xsl:function name="g:syn-repeatable" as="xs:boolean">
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="child" as="xs:string"/>
    <xsl:variable name="decl" select="g:syn-children($type)[@name = $child]"/>
    <xsl:if test="empty($decl)">
      <xsl:message terminate="yes">{$child} is not a child of {$type} in the schema.</xsl:message>
    </xsl:if>
    <xsl:sequence select="$decl[1]/@max != '1'"/>
  </xsl:function>

  <!--
    Items for the way to the syntax. Every term becomes an item with its
    path of steps. A group with both sides becomes a group item, whose
    children are items in the context of the group element. A group that
    exists only on our side passes its children up with our path prefixed.
    A group that exists only in the syntax passes its children up with its
    path prefixed.
  -->
  <xsl:function name="g:items" as="element(g:item)*">
    <xsl:param name="nodes" as="element()*"/>
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="root" as="xs:string"/>
    <xsl:for-each select="$nodes">
      <xsl:variable name="path" select="g:syn-path(., $root)"/>
      <xsl:choose>
        <xsl:when test="(self::m:term or @handler) and not(tokenize(@write-in) = $root) and @write-in">
          <!-- Not written for this root. -->
        </xsl:when>
        <xsl:when test="self::m:term and @select">
          <!-- Written to the syntax only, from an expression on our side. -->
          <g:item kind="term" ours="{@select}" id="{@id}" repeats="false" attributes="">
            <xsl:sequence select="@convert"/>
            <xsl:for-each select="g:write-steps(g:steps($path), .)">
              <g:s>{.}</g:s>
            </xsl:for-each>
          </g:item>
        </xsl:when>
        <xsl:when test="self::m:term or @handler">
          <xsl:variable name="child" select="g:local(.)"/>
          <xsl:if test="empty($path)">
            <xsl:message terminate="yes">{@id}: a term needs a path in {$sx}.</xsl:message>
          </xsl:if>
          <g:item kind="term" ours="{@ours}" id="{@id}" repeats="{g:ours-repeats($type, $child)}"
                  attributes="{if (@handler or g:ours-attribute(.) != '') then '' else g:copied-attributes(., $type)}">
            <xsl:sequence select="@handler, @handler-context, @currency, @rename, @default, @default-if, @convert"/>
            <xsl:for-each select="g:write-steps(g:steps($path), .)">
              <g:s>{.}</g:s>
            </xsl:for-each>
          </g:item>
        </xsl:when>
        <xsl:when test="@ours and exists($path) and not(g:ours-repeats($type, g:local(.)))">
          <!--
            A group that occurs at most once on our side: its children are
            passed up with both paths prefixed, so that its element can be
            shared with siblings, as cac:Item is shared by BG-30 and BG-31
            in UBL.
          -->
          <xsl:variable name="child" select="g:local(.)"/>
          <xsl:variable name="prefix" select="string(@ours)"/>
          <xsl:variable name="container" select="g:write-steps(g:steps($path), .)"/>
          <xsl:if test="@empty = 'keep'">
            <!-- Its container is written as soon as our element exists, also empty. -->
            <g:item kind="present" ours="{$prefix}" id="{@id}" repeats="false">
              <xsl:for-each select="$container">
                <g:s>{.}</g:s>
              </xsl:for-each>
            </g:item>
          </xsl:if>
          <xsl:for-each select="g:items(m:term | m:group, g:ours-child-type($type, $child), $root)">
            <g:item>
              <xsl:sequence select="@*"/>
              <xsl:attribute name="ours" select="if (@ours = '.') then '.' else $prefix || '/' || @ours"/>
              <xsl:if test="@default-if">
                <xsl:attribute name="default-if" select="$prefix || '/' || @default-if"/>
              </xsl:if>
              <xsl:for-each select="$container">
                <g:s>{.}</g:s>
              </xsl:for-each>
              <xsl:sequence select="node()"/>
            </g:item>
          </xsl:for-each>
        </xsl:when>
        <xsl:when test="@ours and exists($path)">
          <xsl:variable name="child" select="g:local(.)"/>
          <g:item kind="group" ours="{@ours}" id="{@id}" repeats="{g:ours-repeats($type, $child)}">
            <xsl:for-each select="g:write-steps(g:steps($path), .)">
              <g:s>{.}</g:s>
            </xsl:for-each>
            <g:children>
              <xsl:sequence select="g:items(m:term | m:group, g:ours-child-type($type, $child), $root)"/>
            </g:children>
          </g:item>
        </xsl:when>
        <xsl:when test="@ours">
          <xsl:variable name="child" select="g:local(.)"/>
          <xsl:if test="g:ours-repeats($type, $child)">
            <xsl:message terminate="yes">{@id}: en:{$child} repeats, so it needs an element of the syntax per occurrence.</xsl:message>
          </xsl:if>
          <xsl:variable name="prefix" select="string(@ours)"/>
          <xsl:if test="@empty = 'keep'">
            <!-- The container of the enclosing group is written as soon as our element exists. -->
            <g:item kind="present" ours="{$prefix}" id="{@id}" repeats="false"/>
          </xsl:if>
          <xsl:for-each select="g:items(m:term | m:group, g:ours-child-type($type, $child), $root)">
            <g:item>
              <xsl:sequence select="@*"/>
              <xsl:attribute name="ours" select="if (@ours = '.') then '.' else $prefix || '/' || @ours"/>
              <xsl:if test="@default-if">
                <xsl:attribute name="default-if" select="$prefix || '/' || @default-if"/>
              </xsl:if>
              <xsl:sequence select="node()"/>
            </g:item>
          </xsl:for-each>
        </xsl:when>
        <xsl:otherwise>
          <xsl:if test="empty($path)">
            <xsl:message terminate="yes">{@id}: a group needs ours, {$sx} or both.</xsl:message>
          </xsl:if>
          <xsl:variable name="container" select="g:write-steps(g:steps($path), .)"/>
          <xsl:if test="@always = 'true'">
            <!-- The container is written even if it stays empty, because the syntax requires it. -->
            <g:item kind="always" ours="." id="{@id}" repeats="false">
              <xsl:for-each select="$container">
                <g:s>{.}</g:s>
              </xsl:for-each>
            </g:item>
          </xsl:if>
          <xsl:for-each select="g:items(m:term | m:group, $type, $root)">
            <g:item>
              <xsl:sequence select="@*"/>
              <xsl:for-each select="$container">
                <g:s>{.}</g:s>
              </xsl:for-each>
              <xsl:sequence select="node()"/>
            </g:item>
          </xsl:for-each>
        </xsl:otherwise>
      </xsl:choose>
    </xsl:for-each>
  </xsl:function>

  <!-- ===== Shared output ===== -->

  <xsl:template match="/">
    <xsl:if test="empty($document)">
      <xsl:message terminate="yes">The mapping has no document element.</xsl:message>
    </xsl:if>
    <xsl:if test="$sx = '' or empty($roots)">
      <xsl:message terminate="yes">The mapping needs a syntax attribute and at least one root element.</xsl:message>
    </xsl:if>
    <xsl:if test="count($roots[not(@when)]) ne 1">
      <xsl:message terminate="yes">Exactly one root must be written without condition (when).</xsl:message>
    </xsl:if>
    <xsl:if test="count($variant) gt 1">
      <xsl:message terminate="yes">Only one root may have paths of its own.</xsl:message>
    </xsl:if>
    <xsl:if test="not($direction = ('to-syntax', 'from-syntax', 'checks', 'export-checks'))">
      <xsl:message terminate="yes">Unknown direction {$direction}.</xsl:message>
    </xsl:if>
    <xsl:comment>
  {if ($direction = 'to-syntax') then 'Mapping from BillingDocument to ' || $mapping/@title || '.'
   else if ($direction = 'from-syntax') then 'Mapping from ' || $mapping/@title || ' to BillingDocument.'
   else if ($direction = 'checks') then 'Checks of ' || $mapping/@title || ' documents before the mapping to BillingDocument. The result is an SVRL report.'
   else 'Checks of BillingDocument documents before the mapping to ' || $mapping/@title || '. The result is an SVRL report.'}

  GENERATED FILE, DO NOT EDIT. Created by mapgen from mapping.xml.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
</xsl:comment>
    <xsl:text>&#10;</xsl:text>
    <axsl:stylesheet version="2.0" exclude-result-prefixes="{string-join(('en', $roots/@prefix, if ($direction = 'to-syntax') then () else $components), ' ')}">
      <xsl:for-each select="map:keys($ns)">
        <xsl:sort select="."/>
        <xsl:namespace name="{.}" select="$ns(.)"/>
      </xsl:for-each>
      <xsl:if test="$direction = 'from-syntax'">
        <!-- BillingDocument output uses the default namespace. -->
        <xsl:namespace name="" select="$ns('en')"/>
      </xsl:if>
      <axsl:output method="xml" indent="yes" encoding="UTF-8"/>
      <xsl:if test="$direction = ('to-syntax', 'from-syntax') and $document//*[@handler]">
        <!-- Hand-written templates for terms that are not a plain path. -->
        <axsl:include href="handlers.xsl"/>
      </xsl:if>
      <xsl:choose>
        <xsl:when test="$direction = 'to-syntax'">
          <xsl:call-template name="to-syntax"/>
        </xsl:when>
        <xsl:when test="$direction = 'checks'">
          <xsl:call-template name="checks"/>
        </xsl:when>
        <xsl:when test="$direction = 'export-checks'">
          <xsl:call-template name="export-checks"/>
        </xsl:when>
        <xsl:otherwise>
          <xsl:call-template name="from-syntax"/>
        </xsl:otherwise>
      </xsl:choose>
    </axsl:stylesheet>
  </xsl:template>

  <!-- ===== Checks of documents in the syntax ===== -->

  <!--
    Some documents cannot be mapped unambiguously, for example with two SEPA
    creditor identifiers. The mapping lists such conditions as check
    elements. They become a stylesheet that reports every failed check as
    SVRL, the report format of Schematron.
  -->
  <!--
    ===== Content of a document that the mapping cannot take over =====

    Every element or attribute that the mapping does not read is lost on the
    way to BillingDocument. The checks therefore report each of them as fatal
    (rule <SYNTAX>-MAP-0), unless the syntax requires it or the mapping lists
    it in an allow element. The facts are collected from the mapping:

      g:u  a path the mapping reads, relative to the root, without
           predicates. Elements in predicates count as read.
           @path   element path, for example cac:Party/cac:PartyName/cbc:Name
           @attrs  attributes of that element that are taken over
  -->
  <xsl:function name="g:used" as="element(g:u)*">
    <xsl:param name="nodes" as="element()*"/>
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="root" as="xs:string"/>
    <xsl:param name="prefix" as="xs:string*"/>
    <xsl:for-each select="$nodes">
      <xsl:variable name="path" select="string(g:syn-path(., $root))"/>
      <xsl:choose>
        <xsl:when test="@select and not(@read-by)">
          <!-- Written only. -->
        </xsl:when>
        <xsl:when test="starts-with($path, '/')">
          <!-- Read with an absolute path, as BT-90 in UBL. -->
          <g:u path="" attrs="" abs="{$path}"/>
        </xsl:when>
        <xsl:otherwise>
          <xsl:variable name="steps" select="$prefix, (if ($path != '') then g:steps($path) else ())"/>
          <!-- Elements and attributes referenced in predicates. -->
          <xsl:for-each select="$steps">
            <xsl:variable name="i" select="position()"/>
            <xsl:variable name="base" select="string-join(subsequence($steps, 1, $i) ! g:name(.), '/')"/>
            <xsl:analyze-string select="if (contains(., '[')) then '[' || substring-after(., '[') else ''" regex="(::|/|')?(@[A-Za-z]+|[a-z]+:[A-Za-z][A-Za-z0-9]*(/[a-z]+:[A-Za-z][A-Za-z0-9]*)*(/@[A-Za-z]+)?)">
              <xsl:matching-substring>
                <xsl:if test="regex-group(1) = ''">
                  <xsl:variable name="ref" select="regex-group(2)"/>
                  <xsl:variable name="element" select="replace($ref, '/?@[A-Za-z]+$', '')"/>
                  <g:u path="{string-join(($base, $element[. != '']), '/')}"
                       attrs="{if (contains($ref, '@')) then substring-after($ref, '@') else ''}">
                    <xsl:for-each select="subsequence($steps, 1, $i), tokenize($element, '/')[. != '']">
                      <g:s>{.}</g:s>
                    </xsl:for-each>
                  </g:u>
                </xsl:if>
              </xsl:matching-substring>
            </xsl:analyze-string>
          </xsl:for-each>
          <xsl:choose>
            <xsl:when test="self::m:term">
              <xsl:variable name="names" select="$steps ! g:name(.)"/>
              <xsl:variable name="attribute" select="$names[last()][starts-with(., '@')]"/>
              <xsl:variable name="ours-attributes" select="if (@select or g:ours-attribute(.) != '') then () else g:copied-attributes(., $type)"/>
              <xsl:variable name="renamed" select="for $a in $ours-attributes return
                  (tokenize(@rename)[substring-before(., '=') = $a] ! substring-after(., '='), $a)[1]"/>
              <g:u path="{string-join($names[not(starts-with(., '@'))], '/')}"
                   attrs="{string-join(($renamed, $attribute ! substring-after(., '@')), ' ')}">
                <xsl:for-each select="$steps[not(starts-with(., '@'))]">
                  <g:s>{.}</g:s>
                </xsl:for-each>
              </g:u>
              <xsl:if test="@default">
                <!-- The default value is written, so the path written counts as read. -->
                <g:u path="{string-join($names[not(starts-with(., '@'))], '/')}" attrs="">
                  <xsl:for-each select="($prefix, g:write-steps(g:steps($path), .))[not(starts-with(., '@'))]">
                    <g:s>{.}</g:s>
                  </xsl:for-each>
                </g:u>
              </xsl:if>
            </xsl:when>
            <xsl:otherwise>
              <xsl:variable name="child-type" select="if (@ours) then g:ours-child-type($type, g:local(.)) else $type"/>
              <xsl:if test="exists($steps)">
                <g:u path="{string-join($steps ! g:name(.), '/')}" attrs="">
                  <xsl:for-each select="$steps">
                    <g:s>{.}</g:s>
                  </xsl:for-each>
                </g:u>
              </xsl:if>
              <xsl:sequence select="g:used(m:term | m:group, $child-type, $root, $steps)"/>
            </xsl:otherwise>
          </xsl:choose>
        </xsl:otherwise>
      </xsl:choose>
    </xsl:for-each>
  </xsl:function>

  <!-- A path of steps as an expression and as names. -->
  <xsl:function name="g:prefix" as="element(g:p)">
    <xsl:param name="steps" as="xs:string*"/>
    <g:p expr="{string-join($steps, '/')}" names="{string-join($steps ! g:name(.), '/')}"/>
  </xsl:function>

  <!-- XPath of the context node, for the location of a report. -->
  <xsl:variable name="location" as="xs:string"
      select="'string-join((for $n in ancestor-or-self::* return concat(''/'', name($n), ''['', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, '']''), self::attribute()/concat(''/@'', name())), '''')'"/>

  <xsl:template name="unmapped">
    <xsl:param name="root" as="element(m:root)"/>
    <xsl:variable name="key" select="g:key($root)"/>
    <xsl:variable name="root-type" select="g:root-type($key)"/>
    <xsl:variable name="root-select" select="'/' || g:root-qname($root)"/>
    <xsl:variable name="used" as="element(g:u)*">
      <xsl:sequence select="g:used($document/(m:term | m:group), string($ours/@root), $key, ())"/>
      <xsl:for-each select="$mapping/m:allow">
        <g:u path="{string-join(g:steps(g:read-path(.)) ! g:name(.), '/')}" attrs="{@attributes}">
          <xsl:for-each select="g:steps(g:read-path(.))">
            <g:s>{.}</g:s>
          </xsl:for-each>
        </g:u>
      </xsl:for-each>
    </xsl:variable>
    <!--
      An element is read if one of the paths of the mapping selects it,
      predicates included: an element that a predicate does not select is
      lost and reported, as cac:AdditionalDocumentReference with a document
      type code that no entry reads. Every step of a path is read, and so is
      every element named in a predicate of a step that is read. Elements
      that the schema requires in an element that is read are not reported,
      nor is their content.
    -->
    <xsl:variable name="prefixes" as="element(g:p)*">
      <xsl:for-each-group select="$used[g:s] ! (for $n in 1 to count(g:s) return g:prefix(subsequence(g:s, 1, $n)))" group-by="@expr">
        <xsl:sequence select="."/>
      </xsl:for-each-group>
    </xsl:variable>
    <xsl:variable name="containers" select="distinct-values(('', for $u in $used, $n in 1 to count(tokenize($u/@path, '/')) - 1
        return string-join(subsequence(tokenize($u/@path, '/'), 1, $n), '/')))"/>
    <axsl:for-each select="{$root-select}">
      <axsl:variable name="read" as="element()*">
        <axsl:sequence select="."/>
        <xsl:for-each select="$prefixes">
          <xsl:sort select="@expr"/>
          <axsl:sequence select="{@expr}"/>
        </xsl:for-each>
        <xsl:for-each select="distinct-values($used/@abs)">
          <axsl:sequence select="{.}"/>
        </xsl:for-each>
      </axsl:variable>
      <axsl:variable name="required" as="element()*">
        <xsl:for-each select="g:prefix(())[1], $prefixes">
          <xsl:sort select="@expr"/>
          <xsl:variable name="type" select="g:path-type($root-type, tokenize(@names, '/')[. != ''])"/>
          <xsl:variable name="names" select="$syntax/type[@name = $type]/child[@min != '0']/string(@name)"/>
          <xsl:if test="exists($names)">
            <axsl:sequence select="{if (@expr = '') then '' else @expr || '/'}({string-join($names, ' | ')})"/>
          </xsl:if>
        </xsl:for-each>
      </axsl:variable>
      <axsl:for-each select="$read/* except ($read | $required)">
        <xsl:call-template name="unmapped-report"/>
      </axsl:for-each>
    </axsl:for-each>
    <!-- Attributes of the values. -->
    <xsl:for-each-group select="$used[@path != '']" group-by="@path">
      <xsl:sort select="current-grouping-key()"/>
      <xsl:variable name="type" select="g:path-type($root-type, tokenize(current-grouping-key(), '/'))"/>
      <xsl:variable name="allowed" select="distinct-values((current-group()/@attrs ! tokenize(.), g:syn-required($type)))"/>
      <xsl:if test="not(current-grouping-key() = $containers)">
        <axsl:for-each select="{$root-select}/{current-grouping-key()}/@*[not(namespace-uri() = '' and local-name() = ({string-join($allowed ! ('''' || . || ''''), ', ')}))]">
          <xsl:call-template name="unmapped-report"/>
        </axsl:for-each>
      </xsl:if>
    </xsl:for-each-group>
  </xsl:template>

  <xsl:template name="unmapped-report">
    <svrl:failed-assert xmlns:svrl="http://purl.oclc.org/dsdl/svrl" id="{$rule-prefix}-0" role="fatal" test="not(.)">
      <axsl:attribute name="location" select="{$location}"/>
      <svrl:text xml:lang="en">
        <axsl:value-of select="concat(name(), ' is not provided for by EN 16931 and cannot be checked.')"/>
      </svrl:text>
      <svrl:text xml:lang="de">
        <axsl:value-of select="concat(name(), ' ist in EN 16931 nicht vorgesehen und kann nicht geprüft werden.')"/>
      </svrl:text>
    </svrl:failed-assert>
  </xsl:template>

  <xsl:template name="checks">
    <axsl:template match="/">
      <svrl:schematron-output xmlns:svrl="http://purl.oclc.org/dsdl/svrl" title="Checks of the {upper-case($sx)} mapping">
        <xsl:for-each select="$roots">
          <xsl:call-template name="unmapped">
            <xsl:with-param name="root" select="."/>
          </xsl:call-template>
        </xsl:for-each>
        <axsl:for-each select="{string-join($roots ! ('/' || g:root-qname(.)), ' | ')}">
          <xsl:for-each select="$mapping/m:check">
            <axsl:if test="not({normalize-space(@test)})">
              <svrl:failed-assert xmlns:svrl="http://purl.oclc.org/dsdl/svrl" id="{@id}" location="/{{name()}}" test="{normalize-space(@test)}">
                <xsl:for-each select="m:message">
                  <svrl:text xml:lang="{@xml:lang}">{normalize-space(.)}</svrl:text>
                </xsl:for-each>
              </svrl:failed-assert>
            </axsl:if>
          </xsl:for-each>
        </axsl:for-each>
      </svrl:schematron-output>
    </axsl:template>
  </xsl:template>

  <!-- ===== Checks of BillingDocument documents ===== -->

  <!--
    Where our format allows an element more than once but the syntax can hold
    it only once, a document with several occurrences cannot be written
    validly. The generator finds these places from the two catalogs: an item
    that repeats on our side, none of whose steps the syntax allows more than
    once. Each becomes a fatal report (rule <SYNTAX>-EXP-0) at the second
    occurrence. The mapping adds conditions of its own in export-check
    elements, with the BillingDocument as context.

      g:x  a place where the syntax holds fewer occurrences than our format
           @context  our path of the enclosing element, from the root
           @ours     our element, relative to the context
           @path     the path in the syntax, for the message
  -->
  <xsl:function name="g:export-conflicts" as="element(g:x)*">
    <xsl:param name="items" as="element(g:item)*"/>
    <xsl:param name="parent" as="xs:string"/>
    <xsl:param name="context" as="xs:string"/>
    <xsl:for-each select="$items[not(@kind = 'always' or @const or @handler)]">
      <xsl:variable name="elements" select="g:s[not(starts-with(., '@'))] ! string()"/>
      <xsl:if test="@repeats = 'true' and not(g:syn-multiple($parent, $elements))">
        <g:x id="{@id}" context="{$context}" ours="{@ours}" path="{string-join(g:s, '/')}"/>
      </xsl:if>
      <xsl:if test="@kind = 'group'">
        <xsl:sequence select="g:export-conflicts(g:children/g:item, g:path-type($parent, $elements), $context || '/' || @ours)"/>
      </xsl:if>
    </xsl:for-each>
  </xsl:function>

  <xsl:template name="export-checks">
    <axsl:template match="/">
      <svrl:schematron-output xmlns:svrl="http://purl.oclc.org/dsdl/svrl" title="Checks of BillingDocument before the {upper-case($sx)} mapping">
        <xsl:for-each select="$roots">
          <xsl:variable name="key" select="g:key(.)"/>
          <xsl:variable name="reports">
            <xsl:for-each select="g:export-conflicts(g:items($document/(m:term | m:group), string($ours/@root), $key), g:root-type($key), '/en:BillingDocument')">
              <axsl:for-each select="{@context}/{@ours}[position() gt 1]">
                <svrl:failed-assert id="{upper-case($sx)}-EXP-0" role="fatal" test="count({@ours}) le 1">
                  <axsl:attribute name="location" select="{$location}"/>
                  <svrl:text xml:lang="en">
                    <axsl:value-of select="concat('{@id}: ', local-name(), ' occurs more than once, but {$mapping/@title} can hold it only once ({@path}).')"/>
                  </svrl:text>
                  <svrl:text xml:lang="de">
                    <axsl:value-of select="concat('{@id}: ', local-name(), ' kommt mehrfach vor, {$mapping/@title} kann es aber nur einmal aufnehmen ({@path}).')"/>
                  </svrl:text>
                </svrl:failed-assert>
              </axsl:for-each>
            </xsl:for-each>
          </xsl:variable>
          <xsl:choose>
            <xsl:when test="empty($reports/node())"/>
            <xsl:when test="count($roots) = 1">
              <xsl:sequence select="$reports"/>
            </xsl:when>
            <xsl:otherwise>
              <!-- Only for the root that the document is written as. -->
              <axsl:if test="{if (@when) then '/en:BillingDocument[' || normalize-space(@when) || ']'
                  else 'not(/en:BillingDocument[' || string-join($roots/@when ! normalize-space(.), ' or ') || '])'}">
                <xsl:sequence select="$reports"/>
              </axsl:if>
            </xsl:otherwise>
          </xsl:choose>
        </xsl:for-each>
        <xsl:if test="$mapping/m:export-check">
          <axsl:for-each select="/en:BillingDocument">
            <xsl:for-each select="$mapping/m:export-check[not(@context)]">
              <axsl:if test="not({normalize-space(@test)})">
                <svrl:failed-assert id="{@id}" location="/{{name()}}" test="{normalize-space(@test)}">
                  <xsl:for-each select="m:message">
                    <svrl:text xml:lang="{@xml:lang}">{normalize-space(.)}</svrl:text>
                  </xsl:for-each>
                </svrl:failed-assert>
              </axsl:if>
            </xsl:for-each>
            <!-- A check with a context, relative to en:BillingDocument, is
                 tested on every element of it and reports its place. -->
            <xsl:for-each select="$mapping/m:export-check[@context]">
              <axsl:for-each select="{normalize-space(@context)}">
                <axsl:if test="not({normalize-space(@test)})">
                  <svrl:failed-assert id="{@id}" test="{normalize-space(@test)}">
                    <axsl:attribute name="location" select="{$location}"/>
                    <xsl:for-each select="m:message">
                      <svrl:text xml:lang="{@xml:lang}">{normalize-space(.)}</svrl:text>
                    </xsl:for-each>
                  </svrl:failed-assert>
                </axsl:if>
              </axsl:for-each>
            </xsl:for-each>
          </axsl:for-each>
        </xsl:if>
      </svrl:schematron-output>
    </axsl:template>
  </xsl:template>

  <!-- ===== BillingDocument to the syntax ===== -->

  <xsl:template name="to-syntax">
    <axsl:template match="/en:BillingDocument">
      <xsl:choose>
        <xsl:when test="count($roots) = 1">
          <xsl:call-template name="to-syntax-root">
            <xsl:with-param name="root" select="$roots"/>
          </xsl:call-template>
        </xsl:when>
        <xsl:otherwise>
          <axsl:choose>
            <xsl:for-each select="$roots[@when]">
              <axsl:when test="{normalize-space(@when)}">
                <xsl:call-template name="to-syntax-root">
                  <xsl:with-param name="root" select="."/>
                </xsl:call-template>
              </axsl:when>
            </xsl:for-each>
            <axsl:otherwise>
              <xsl:call-template name="to-syntax-root">
                <xsl:with-param name="root" select="$roots[not(@when)]"/>
              </xsl:call-template>
            </axsl:otherwise>
          </axsl:choose>
        </xsl:otherwise>
      </xsl:choose>
    </axsl:template>
  </xsl:template>

  <xsl:template name="to-syntax-root">
    <xsl:param name="root" as="element(m:root)"/>
    <xsl:variable name="key" select="g:key($root)"/>
    <axsl:element name="{$root/@name}" namespace="{$ns(string($root/@prefix))}">
      <!-- Declares the component namespaces once on the root element. -->
      <xsl:for-each select="$components">
        <axsl:namespace name="{.}" select="'{$ns(.)}'"/>
      </xsl:for-each>
      <xsl:call-template name="to-syntax-children">
        <xsl:with-param name="items" select="g:items($document/(m:term | m:group), string($ours/@root), $key)"/>
        <xsl:with-param name="parent" select="g:root-type($key)"/>
        <xsl:with-param name="root" select="$key" tunnel="yes"/>
      </xsl:call-template>
    </axsl:element>
  </xsl:template>

  <!-- An element of the syntax, named by its step. -->
  <xsl:template name="element">
    <xsl:param name="name" as="xs:string"/>
    <xsl:param name="content" as="item()*"/>
    <xsl:element name="{$name}" namespace="{$ns(substring-before($name, ':'))}">
      <xsl:sequence select="$content"/>
    </xsl:element>
  </xsl:template>

  <!--
    Emits the children of one element of the syntax, given by its type.
    Items whose remaining paths share a first step, predicate included, are
    merged into one element. A repeating source element and every group get
    their own path per occurrence. A step predicate such as
    [cbc:DocumentTypeCode = '50'] adds that fixed value to the element it
    belongs to.
  -->
  <xsl:template name="to-syntax-children">
    <xsl:param name="items" as="element(g:item)*"/>
    <xsl:param name="parent" as="xs:string"/>
    <xsl:param name="root" as="xs:string" tunnel="yes"/>
    <xsl:variable name="order" select="g:syn-order($parent)"/>
    <!-- A presence item without steps has no container of the syntax. -->
    <xsl:variable name="placed" select="$items[not(@kind = 'present' and empty(g:s))]"/>
    <xsl:variable name="groups" as="element(g:group)*">
      <!--
        A repeating item starts its own path at the last step that the
        syntax allows more than once, or at its last step. A group always
        starts it at its last step. Steps before are containers shared with
        the other items. A container that is always written needs no mark
        of its own where other items fill it.
      -->
      <xsl:for-each-group select="$placed" group-by="if (@kind = 'present') then g:s[1] else if ((@handler and count(g:s) = 1) or g:starts-own(., $parent)) then generate-id() else g:s[1]">
        <xsl:variable name="filled" select="current-group()[not(@kind = 'always' and count(g:s) = 1)]"/>
        <g:group step="{g:s[1]}" pos="{g:position(g:name(g:s[1]), $order, $parent)}"
                 own="{count(current-group()) = 1 and not(@handler) and not(@kind = 'present') and g:starts-own(., $parent)}"
                 always="{exists(current-group()[@kind = 'always'])}">
          <xsl:sequence select="if (exists($filled)) then $filled else current-group()"/>
        </g:group>
      </xsl:for-each-group>
    </xsl:variable>
    <xsl:for-each select="$groups">
      <xsl:sort select="xs:integer(@pos)"/>
      <xsl:variable name="step" select="string(@step)"/>
      <xsl:variable name="name" select="g:name($step)"/>
      <xsl:choose>
        <xsl:when test="every $i in g:item satisfies $i/@kind = 'always' and count($i/g:s) = 1">
          <!-- A container that the syntax requires, without content. -->
          <xsl:element name="{$name}" namespace="{$ns(substring-before($name, ':'))}"/>
        </xsl:when>
        <xsl:when test="g:item/@handler and count(g:item) = 1 and count(g:item/g:s) = 1">
          <xsl:variable name="call">
            <axsl:call-template name="to-{$sx}-{g:item/@handler}">
              <axsl:with-param name="root" select="'{$root}'"/>
            </axsl:call-template>
          </xsl:variable>
          <xsl:choose>
            <xsl:when test="g:item/@handler-context = 'parent'">
              <!-- Called once with the enclosing element as context. -->
              <xsl:sequence select="$call"/>
            </xsl:when>
            <xsl:otherwise>
              <axsl:for-each select="{g:item/@ours}">
                <xsl:sequence select="$call"/>
              </axsl:for-each>
            </xsl:otherwise>
          </xsl:choose>
        </xsl:when>
        <xsl:when test="@own = 'true'">
          <!-- One complete path per occurrence. -->
          <axsl:for-each select="{g:item/@ours}">
            <xsl:call-template name="to-syntax-children">
              <xsl:with-param name="items" select="g:with(g:item, '.', g:item/g:s, 'false')"/>
              <xsl:with-param name="parent" select="$parent"/>
            </xsl:call-template>
          </axsl:for-each>
        </xsl:when>
        <xsl:when test="g:item/@kind = 'group' and count(g:item/g:s) = 1">
          <xsl:element name="{$name}" namespace="{$ns(substring-before($name, ':'))}">
            <xsl:call-template name="to-syntax-children">
              <xsl:with-param name="items" select="g:item/g:children/g:item, g:fixed($step)"/>
              <xsl:with-param name="parent" select="g:child-type($parent, $name)"/>
            </xsl:call-template>
          </xsl:element>
        </xsl:when>
        <xsl:when test="some $i in g:item satisfies (count($i/g:s) = 2 and starts-with($i/g:s[2], '@'))">
          <!--
            Values that end in an attribute of the element, such as
            cbc:InvoicedQuantity/@unitCode, together with at most one value
            of the element itself.
          -->
          <xsl:variable name="values" select="g:item[count(g:s) = 1]"/>
          <xsl:variable name="type" select="g:child-type($parent, $name)"/>
          <xsl:if test="count($values) gt 1 or (some $i in g:item satisfies count($i/g:s) gt 2 or (count($i/g:s) = 2 and not(starts-with($i/g:s[2], '@'))))">
            <xsl:message terminate="yes">{string-join(g:item/@id, ', ')}: {$step} may only carry one value and attributes.</xsl:message>
          </xsl:if>
          <xsl:if test="$values/@repeats = 'true'">
            <xsl:message terminate="yes">{$values/@id}: a value with attributes from other terms must not repeat.</xsl:message>
          </xsl:if>
          <axsl:if test="{string-join(g:item/@ours, ' or ')}">
            <xsl:element name="{$name}" namespace="{$ns(substring-before($name, ':'))}">
              <xsl:for-each select="g:item[count(g:s) = 2]">
                <axsl:for-each select="{@ours}">
                  <axsl:attribute name="{substring-after(g:s[2], '@')}" select="{g:write-value(@convert)}"/>
                </axsl:for-each>
              </xsl:for-each>
              <xsl:for-each select="$values">
                <axsl:for-each select="{@ours}">
                  <xsl:call-template name="copy-attributes">
                    <xsl:with-param name="names" select="tokenize(@attributes)"/>
                    <xsl:with-param name="rename" select="@rename"/>
                  </xsl:call-template>
                  <xsl:if test="g:syn-required($type) = 'currencyID' or @currency">
                    <axsl:attribute name="currencyID" select="{(@currency, '/*/en:DocumentCurrencyCode')[1]}"/>
                  </xsl:if>
                  <axsl:value-of select="{g:write-value(@convert)}"/>
                </axsl:for-each>
              </xsl:for-each>
            </xsl:element>
          </axsl:if>
        </xsl:when>
        <xsl:when test="every $i in g:item satisfies count($i/g:s) = 1 and not($i/@kind = 'present')">
          <xsl:if test="count(g:item) gt 1 and not(g:syn-repeatable($parent, $name))">
            <xsl:message terminate="yes">{string-join(g:item/@id, ', ')} all map to {$step} under {$parent}.</xsl:message>
          </xsl:if>
          <xsl:if test="contains($step, '[') and not(matches($step, '^[^\[]+\[\s*@[A-Za-z]+\s*=\s*''[^'']*''\s*\]$'))">
            <xsl:message terminate="yes">{g:item[1]/@id}: the value element {$step} can only have a predicate [@attribute = 'value'].</xsl:message>
          </xsl:if>
          <xsl:variable name="type" select="g:child-type($parent, $name)"/>
          <!-- Several items here fill an element that may repeat, each its own occurrences. -->
          <xsl:for-each select="g:item">
            <xsl:choose>
              <xsl:when test="@const">
                <xsl:element name="{$name}" namespace="{$ns(substring-before($name, ':'))}">{@const}</xsl:element>
              </xsl:when>
              <xsl:otherwise>
                <axsl:for-each select="{@ours}">
                  <xsl:element name="{$name}" namespace="{$ns(substring-before($name, ':'))}">
                    <xsl:call-template name="copy-attributes">
                      <xsl:with-param name="names" select="tokenize(@attributes)"/>
                      <xsl:with-param name="rename" select="@rename"/>
                    </xsl:call-template>
                    <xsl:if test="g:syn-required($type) = 'currencyID' or @currency">
                      <!--
                        UBL amounts carry their currency. Ours are in the document
                        currency (BT-5), unless the term names another in @currency.
                      -->
                      <axsl:attribute name="currencyID" select="{(@currency, '/*/en:DocumentCurrencyCode')[1]}"/>
                    </xsl:if>
                    <xsl:analyze-string select="$step" regex="\[\s*@([A-Za-z]+)\s*=\s*'([^']*)'\s*\]$">
                      <xsl:matching-substring>
                        <axsl:attribute name="{regex-group(1)}" select="'{regex-group(2)}'"/>
                      </xsl:matching-substring>
                    </xsl:analyze-string>
                    <axsl:value-of select="{g:write-value(@convert)}"/>
                  </xsl:element>
                </axsl:for-each>
                <xsl:if test="@default">
                  <!-- Value written when ours is missing but @default-if holds. -->
                  <axsl:if test="not({@ours}) and ({@default-if})">
                    <xsl:element name="{$name}" namespace="{$ns(substring-before($name, ':'))}">
                      <xsl:if test="g:syn-required($type) = 'currencyID' or @currency">
                        <axsl:attribute name="currencyID" select="{(@currency, '/*/en:DocumentCurrencyCode')[1]}"/>
                      </xsl:if>
                      <axsl:value-of select="'{@default}'"/>
                    </xsl:element>
                  </axsl:if>
                </xsl:if>
              </xsl:otherwise>
            </xsl:choose>
          </xsl:for-each>
        </xsl:when>
        <xsl:when test="some $i in g:item[not(@kind = 'present')] satisfies count($i/g:s) = 1">
          <xsl:message terminate="yes">{$step} under {$parent} is used as a value and as a container ({string-join(g:item/@id, ', ')}).</xsl:message>
        </xsl:when>
        <xsl:when test="count(g:partition(g:item, g:child-type($parent, $name))) gt 1">
          <!--
            Some items need the same single child element with different
            content, for example two cbc:TaxAmount in one cac:TaxTotal. The
            items are split greedily into as few containers as possible, in
            the order of the mapping.
          -->
          <xsl:for-each select="g:partition(g:item, g:child-type($parent, $name))">
            <xsl:call-template name="to-syntax-children">
              <xsl:with-param name="items" select="g:item"/>
              <xsl:with-param name="parent" select="$parent"/>
            </xsl:call-template>
          </xsl:for-each>
        </xsl:when>
        <xsl:otherwise>
          <xsl:variable name="children" as="element(g:item)*">
            <xsl:for-each select="g:item[not(@kind = 'present' and count(g:s) = 1)]">
              <xsl:sequence select="g:with(., @ours, g:s[position() gt 1], @repeats)"/>
            </xsl:for-each>
            <xsl:sequence select="g:fixed($step)"/>
          </xsl:variable>
          <!-- Inside the for-each of a group the context itself is the group: no test needed. -->
          <xsl:variable name="real" select="g:item[not(@const)]/@ours[. != '.'], g:item/@default-if"/>
          <!-- An item of kind present is a group with empty="keep": its element alone is reason enough. -->
          <xsl:variable name="content">
            <xsl:element name="{$name}" namespace="{$ns(substring-before($name, ':'))}">
              <xsl:call-template name="to-syntax-children">
                <xsl:with-param name="items" select="$children"/>
                <xsl:with-param name="parent" select="g:child-type($parent, $name)"/>
              </xsl:call-template>
            </xsl:element>
          </xsl:variable>
          <xsl:choose>
            <xsl:when test="empty($real) or @always = 'true'">
              <!-- Written in any case, without condition. -->
              <xsl:sequence select="$content"/>
            </xsl:when>
            <xsl:otherwise>
              <axsl:if test="{string-join(distinct-values($real), ' or ')}">
                <xsl:sequence select="$content"/>
              </axsl:if>
            </xsl:otherwise>
          </xsl:choose>
        </xsl:otherwise>
      </xsl:choose>
    </xsl:for-each>
  </xsl:template>

  <!-- ===== The syntax to BillingDocument ===== -->

  <!--
    Entries for the way from the syntax, in the context of one of our types
    and one element of the syntax. Each entry carries the select expression
    relative to that element and whether the syntax allows it more than
    once there.

    $parents   the types of the context: those of the roots at the top, of
               the element of the enclosing group below
    $prefix    steps of enclosing groups that exist only in the syntax
  -->
  <xsl:function name="g:entries" as="element(g:e)*">
    <xsl:param name="nodes" as="element()*"/>
    <xsl:param name="type" as="xs:string"/>
    <xsl:param name="parents" as="xs:string+"/>
    <xsl:param name="prefix" as="xs:string*"/>
    <xsl:for-each select="$nodes">
      <xsl:variable name="node" select="."/>
      <xsl:variable name="root-level" select="$parents[1] = g:root-type(g:key($roots[1])) and empty($prefix)"/>
      <xsl:if test="g:variant-path(.) and not(@ours)">
        <xsl:message terminate="yes">{@id}: {$sx}-{$variant/@paths} needs ours.</xsl:message>
      </xsl:if>
      <xsl:variable name="steps" select="if (g:read-path(.)) then ($prefix, g:steps(g:read-path(.))) else ()"/>
      <xsl:variable name="cn-steps" select="if (g:variant-path(.)) then ($prefix, g:steps(g:variant-path(.))) else $steps"/>
      <!--
        A different path in the variant root is selected by the root at the
        top, and as a union below, where only one of the two can exist.
      -->
      <xsl:variable name="path" select="if (not(g:variant-path(.))) then string-join($steps, '/')
          else if ($root-level)
          then '(self::' || g:root-qname($roots[1]) || '/' || string-join($steps, '/') || ' | self::' || g:root-qname($variant) || '/' || string-join($cn-steps, '/') || ')'
          else '(' || string-join($steps, '/') || ' | ' || string-join($cn-steps, '/') || ')'"/>
      <xsl:variable name="multiple" select="@read = 'all' or exists($steps)
          and (g:syn-multiple($parents[1], $steps) or g:syn-multiple($parents[last()], $cn-steps))"/>
      <xsl:choose>
        <xsl:when test="self::m:term and @select">
          <!-- Written to the syntax only. -->
        </xsl:when>
        <xsl:when test="self::m:term or @handler">
          <g:e kind="term" ours="{g:local(.)}" id="{@id}" path="{$path}" multiple="{$multiple}"
               attr="{if (@handler) then '' else g:ours-attribute(.)}">
            <xsl:sequence select="@handler, @handler-context, @rename, @convert, @read, @present"/>
            <xsl:if test="self::m:term">
              <xsl:attribute name="copied" select="if (g:ours-attribute(.) != '') then '' else g:copied-attributes(., $type)"/>
            </xsl:if>
            <xsl:for-each select="$steps">
              <g:s>{.}</g:s>
            </xsl:for-each>
          </g:e>
        </xsl:when>
        <xsl:when test="@ours and g:read-path(.)">
          <xsl:variable name="child" select="g:local(.)"/>
          <g:e kind="group" ours="{$child}" id="{@id}" path="{$path}" multiple="{$multiple}"
               type="{g:ours-child-type($type, $child)}"
               parent="{g:path-type($parents[1], $steps)}" cn-parent="{g:path-type($parents[last()], $cn-steps)}">
            <xsl:sequence select="m:term | m:group"/>
          </g:e>
        </xsl:when>
        <xsl:when test="@ours">
          <xsl:variable name="child" select="g:local(.)"/>
          <g:e kind="ours-group" ours="{$child}" id="{@id}" type="{g:ours-child-type($type, $child)}">
            <xsl:sequence select="@present"/>
            <xsl:sequence select="g:entries($node/(m:term | m:group), g:ours-child-type($type, $child), $parents, $prefix)"/>
          </g:e>
        </xsl:when>
        <xsl:otherwise>
          <xsl:sequence select="g:entries($node/(m:term | m:group), $type, $parents, $steps)"/>
        </xsl:otherwise>
      </xsl:choose>
    </xsl:for-each>
  </xsl:function>

  <!-- Path from the node of one path to the node of another, both as steps from the same context. -->
  <xsl:function name="g:relative" as="xs:string">
    <xsl:param name="from" as="xs:string*"/>
    <xsl:param name="to" as="xs:string*"/>
    <xsl:variable name="common" select="(for $i in 1 to min((count($from), count($to)))
        return if ($from[$i] = $to[$i]) then () else $i - 1, min((count($from), count($to))))[1]"/>
    <xsl:sequence select="string-join(((for $i in $common + 1 to count($from) return '..'), subsequence($to, $common + 1)), '/')"/>
  </xsl:function>

  <!-- Emits the children of one of our elements, in schema order. -->
  <xsl:template name="from-syntax-children">
    <xsl:param name="entries" as="element(g:e)*"/>
    <xsl:param name="type" as="xs:string"/>
    <xsl:variable name="order" select="g:ours-order($type)"/>
    <!-- Terms for an attribute of our element are written with the element. -->
    <xsl:variable name="attribute-entries" select="$entries[@attr != '']"/>
    <xsl:for-each select="$entries[not(@attr != '')]">
      <xsl:sort select="g:position('en:' || @ours, $order, $type)"/>
      <!--
        Where the syntax allows a value more than once, every occurrence is
        taken over, even if our schema allows only one: the mapping does not
        check cardinalities, the validation of the result does. Where it
        allows it only once, only the first is taken. A term with
        read="first" takes the first in any case, a term or group with
        read="all" every occurrence in any case.
      -->
      <xsl:variable name="select" select="if (@multiple = 'true' and not(@read = 'first')) then string(@path) else '(' || @path || ')[1]'"/>
      <xsl:choose>
        <xsl:when test="@kind = 'ours-group'">
          <!-- Our element exists as soon as one of its values does, or where @present holds. -->
          <axsl:if test="{(@present, string-join(.//g:e[@path or (@kind = 'ours-group' and @present)]/(@present, @path)[1], ' or '))[1]}">
            <xsl:if test="@present">
              <!-- The element @present names is the place of ours in the syntax. -->
              <axsl:for-each select="({@present})[1]">
                <xsl:call-template name="src"/>
              </axsl:for-each>
            </xsl:if>
            <xsl:element name="{@ours}" namespace="{$ns('en')}">
              <xsl:call-template name="from-syntax-children">
                <xsl:with-param name="entries" select="g:e"/>
                <xsl:with-param name="type" select="string(@type)"/>
              </xsl:call-template>
            </xsl:element>
          </axsl:if>
        </xsl:when>
        <xsl:when test="@kind = 'group'">
          <axsl:for-each select="{$select}">
            <xsl:call-template name="src"/>
            <xsl:element name="{@ours}" namespace="{$ns('en')}">
              <xsl:call-template name="from-syntax-children">
                <xsl:with-param name="entries" select="g:entries(m:term | m:group, string(@type), (string(@parent), string(@cn-parent)), ())"/>
                <xsl:with-param name="type" select="string(@type)"/>
              </xsl:call-template>
            </xsl:element>
          </axsl:for-each>
        </xsl:when>
        <xsl:when test="@handler-context = 'parent'">
          <!-- Called once with the enclosing element as context. -->
          <axsl:if test="{(@present, @path)[1]}">
            <axsl:call-template name="from-{$sx}-{@handler}"/>
          </axsl:if>
        </xsl:when>
        <xsl:when test="@handler">
          <axsl:for-each select="{$select}">
            <axsl:call-template name="from-{$sx}-{@handler}"/>
          </axsl:for-each>
        </xsl:when>
        <xsl:otherwise>
          <xsl:variable name="element" select="."/>
          <axsl:for-each select="{$select}">
            <xsl:call-template name="src"/>
            <xsl:element name="{@ours}" namespace="{$ns('en')}">
              <xsl:call-template name="copy-attributes">
                <xsl:with-param name="names" select="tokenize(@copied)"/>
                <xsl:with-param name="rename" select="@rename"/>
                <xsl:with-param name="to-syntax" select="false()"/>
              </xsl:call-template>
              <xsl:for-each select="$attribute-entries[@ours = $element/@ours]">
                <axsl:for-each select="{g:relative($element/g:s, g:s)}">
                  <axsl:attribute name="{@attr}" select="{g:read-value(@convert)}"/>
                </axsl:for-each>
              </xsl:for-each>
              <axsl:value-of select="{g:read-value(@convert)}"/>
            </xsl:element>
          </axsl:for-each>
        </xsl:otherwise>
      </xsl:choose>
    </xsl:for-each>
  </xsl:template>

  <!--
    Before every element it writes, the mapping writes the path of the
    element of the syntax it comes from as a processing instruction,
    <?src /Invoice[1]/cac:InvoiceLine[2]?>, so that an error found in the
    BillingDocument can be shown at its place in the original document. The
    schema ignores processing instructions. Elements written by handlers
    have none and belong to the place of their parent.
  -->
  <xsl:template name="src">
    <axsl:processing-instruction name="src" select="string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', (key('src-position', generate-id($n), $src-positions)/@n, 1)[1], ']'), '')"/>
  </xsl:template>

  <xsl:template name="from-syntax">
    <xsl:variable name="root-type" select="string($ours/@root)"/>
    <xsl:comment> The position of every element among its siblings of the same name, computed once for the source paths. </xsl:comment>
    <axsl:variable name="src-positions">
      <axsl:for-each select="/descendant-or-self::*">
        <axsl:for-each-group select="*" group-by="node-name(.)">
          <axsl:for-each select="current-group()">
            <xsl:element name="src-position" namespace="{$ns('en')}">
              <axsl:attribute name="id" select="generate-id()"/>
              <axsl:attribute name="n" select="position()"/>
            </xsl:element>
          </axsl:for-each>
        </axsl:for-each-group>
      </axsl:for-each>
    </axsl:variable>
    <axsl:key name="src-position" match="en:src-position" use="@id"/>
    <axsl:template match="{string-join($roots ! ('/' || g:root-qname(.)), ' | ')}">
      <xsl:call-template name="src"/>
      <xsl:element name="BillingDocument" namespace="{$ns('en')}">
        <xsl:call-template name="from-syntax-children">
          <xsl:with-param name="entries" select="g:entries($document/(m:term | m:group), $root-type, $roots ! g:root-type(g:key(.)), ())"/>
          <xsl:with-param name="type" select="$root-type"/>
        </xsl:call-template>
      </xsl:element>
    </axsl:template>
  </xsl:template>

</xsl:stylesheet>

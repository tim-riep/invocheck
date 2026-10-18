package main

import (
	"encoding/xml"
	"fmt"
	"sort"
	"strings"
)

// The meanings of the codes, for the HTML view of a billing document. Every
// code of every release gets the name of the newest release that has it, so
// that a code removed from a list is still explained in older documents.

type gcFile struct {
	ShortName string  `xml:"Identification>ShortName"`
	Rows      []gcRow `xml:"SimpleCodeList>Row"`
}

type gcRow struct {
	Values []gcValue `xml:"Value"`
}

type gcValue struct {
	Ref   string `xml:"ColumnRef,attr"`
	Value string `xml:"SimpleValue"`
}

// labels returns, per list, the name of each code. Lists without a Name
// column, such as MIME, are left out. lists must be sorted by version.
func labels(lists []*codeList) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	for _, l := range lists {
		var f gcFile
		if err := xml.Unmarshal(l.Data, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", l.Origin, err)
		}
		for _, r := range f.Rows {
			var code, name string
			for _, v := range r.Values {
				switch v.Ref {
				case "Code":
					code = strings.TrimSpace(v.Value)
				case "Name":
					name = strings.Join(strings.Fields(v.Value), " ")
				}
			}
			if code == "" || name == "" {
				continue
			}
			if out[l.ShortName] == nil {
				out[l.ShortName] = map[string]string{}
			}
			out[l.ShortName][code] = name
		}
	}
	return out, nil
}

// labelsModule writes the names as an XSLT module for billing-to-html.xsl:
//
//	<xsl:variable name="v:code-lists">
//	  <list name="1001"><c k="380">Commercial invoice</c>...</list>
//	</xsl:variable>
func labelsModule(names map[string]map[string]string, releases []string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!--
  Meanings of the codes of the EN 16931 code lists, for billing-to-html.xsl.

  GENERATED FILE, DO NOT EDIT. Created by codelistgen from the genericode
  releases ` + strings.Join(releases, ", ") + `.
  Every code has the name of the newest release that contains it.

  Licensed under the Apache License, Version 2.0 (the "License").
  You may not use this file except in compliance with the License.
  You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0
-->
<xsl:stylesheet version="2.0"
    xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
    xmlns:v="urn:riep-tech:billing-html"
    exclude-result-prefixes="v">

  <xsl:variable name="v:code-lists">
`)
	var lists []string
	for l := range names {
		lists = append(lists, l)
	}
	sort.Strings(lists)
	for _, l := range lists {
		fmt.Fprintf(&b, "    <list xmlns=\"\" name=%q>\n", l)
		var codes []string
		for c := range names[l] {
			codes = append(codes, c)
		}
		sort.Strings(codes)
		for _, c := range codes {
			fmt.Fprintf(&b, "      <c k=\"%s\">%s</c>\n", esc(c), esc(names[l][c]))
		}
		b.WriteString("    </list>\n")
	}
	b.WriteString("  </xsl:variable>\n\n</xsl:stylesheet>\n")
	return b.String()
}

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

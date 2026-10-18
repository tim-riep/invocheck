package main

import (
	"strings"
	"testing"
)

func labelList(version, rows string) *codeList {
	return &codeList{ShortName: "X", Version: version, Origin: version, Data: []byte(`<gc:CodeList xmlns:gc="http://docs.oasis-open.org/codelist/ns/genericode/1.0/">
  <Identification><ShortName>X</ShortName><Version>` + version + `</Version></Identification>
  <SimpleCodeList>` + rows + `</SimpleCodeList></gc:CodeList>`)}
}

func row(code, name string) string {
	return `<Row><Value ColumnRef="Code"><SimpleValue>` + code + `</SimpleValue></Value><Value ColumnRef="Name"><SimpleValue>` + name + `</SimpleValue></Value></Row>`
}

// TestLabels checks that every code of every release is named, with the
// name of the newest release that has it.
func TestLabels(t *testing.T) {
	names, err := labels([]*codeList{
		labelList("2024-05-15", row("A", "Old name")+row("B", "Removed later")),
		labelList("2026-05-15", row("A", "New  name")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := names["X"]["A"]; got != "New name" {
		t.Errorf("A = %q, want the newest name", got)
	}
	if got := names["X"]["B"]; got != "Removed later" {
		t.Errorf("B = %q, want the name of the last release that has it", got)
	}
	module := labelsModule(names, []string{"2024-05-15", "2026-05-15"})
	for _, w := range []string{`<list xmlns="" name="X">`, `<c k="A">New name</c>`, `releases 2024-05-15, 2026-05-15`} {
		if !strings.Contains(module, w) {
			t.Errorf("module lacks %s\n%s", w, module)
		}
	}
}

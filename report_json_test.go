package invocheck

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestReportJSONRoundTrip(t *testing.T) {
	want := Report{
		Format: CII, Language: "de", CIUS: "XRechnung 3.0.2", EN16931: "CEN 1.3.16",
		Valid: false, Verdict: VerdictReject, Duration: 1500 * time.Millisecond,
		Findings: []Finding{
			{Rule: "BR-2", Severity: Fatal, Source: SourceEN16931, Message: "m", Line: 3, Col: 4},
			{Severity: Warning, Source: SourceSchema, Message: "w", BillingLocation: "/BillingDocument[1]"},
			{Severity: Info, Source: SourceCIUS, Message: "i"},
		},
	}
	b, err := json.Marshal(&want)
	if err != nil {
		t.Fatal(err)
	}
	var got Report
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip:\n got %+v\nwant %+v", got, want)
	}
	for _, bad := range []string{`{"format":"pdf"}`, `{"verdict":"maybe"}`, `{"findings":[{"severity":"x"}]}`, `{"findings":[{"source":"x"}]}`} {
		if err := json.Unmarshal([]byte(bad), new(Report)); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestEnumNamesRoundTrip(t *testing.T) {
	for i := range formatNames {
		var f Format
		if err := f.UnmarshalText([]byte(Format(i).String())); err != nil || f != Format(i) {
			t.Errorf("format %d: %v %v", i, f, err)
		}
	}
	for i := range sourceNames {
		var s Source
		if err := s.UnmarshalText([]byte(Source(i).String())); err != nil || s != Source(i) {
			t.Errorf("source %d: %v %v", i, s, err)
		}
	}
	for i := range verdictNames {
		var v Verdict
		if err := v.UnmarshalText([]byte(Verdict(i).String())); err != nil || v != Verdict(i) {
			t.Errorf("verdict %d: %v %v", i, v, err)
		}
	}
}

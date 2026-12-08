package checker

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
)

type profRecorder struct{ got Request }

func (r *profRecorder) Check(_ context.Context, req Request) (*invocheck.Report, error) {
	r.got = req
	return &invocheck.Report{}, nil
}

func TestWithProfiles(t *testing.T) {
	var calls atomic.Int32
	src := func(_ context.Context, tenant int64) (*Profile, error) {
		calls.Add(1)
		switch tenant {
		case 1:
			return &Profile{CIUS: "urn:x"}, nil
		case 3:
			return nil, errors.New("db down")
		}
		return nil, nil
	}
	rec := &profRecorder{}
	w := WithProfiles(rec, src, time.Hour)
	ctx := context.Background()
	if _, err := w.Check(ctx, Request{TenantID: 1}); err != nil || rec.got.Profile == nil || rec.got.Profile.CIUS != "urn:x" {
		t.Fatalf("%v %+v", err, rec.got.Profile)
	}
	w.Check(ctx, Request{TenantID: 1})
	if calls.Load() != 1 {
		t.Errorf("the profile was not cached: %d lookups", calls.Load())
	}
	if _, err := w.Check(ctx, Request{TenantID: 2}); err != nil || rec.got.Profile != nil {
		t.Errorf("tenant without a profile: %v %+v", err, rec.got.Profile)
	}
	if _, err := w.Check(ctx, Request{}); err != nil || rec.got.Profile != nil {
		t.Errorf("check without a tenant: %v %+v", err, rec.got.Profile)
	}
	if _, err := w.Check(ctx, Request{TenantID: 3}); err == nil {
		t.Error("a failed lookup did not fail the check")
	}
	// A request that has its profile keeps it.
	own := &Profile{CIUS: "urn:own"}
	w.Check(ctx, Request{TenantID: 1, Profile: own})
	if rec.got.Profile != own {
		t.Error("the request's own profile was replaced")
	}
}

func TestProfileValidate(t *testing.T) {
	const xr = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0"
	for _, p := range []Profile{
		{CIUS: "urn:nothing"},
		{ForceCIUS: true},
		{Severities: map[string]string{"BR 1": "warning"}},
		{Severities: map[string]string{"BR-1": "loud"}},
		{RulesName: "x", Rules: []byte("<a/>")},
	} {
		if err := p.Validate(); err == nil {
			t.Errorf("%+v: valid", p)
		}
	}
	ok := Profile{CIUS: xr, ForceCIUS: true, Severities: map[string]string{"BR-DE-15": "warning", "BR-1": "error"}}
	if err := ok.Validate(); err != nil {
		t.Error(err)
	}
}

func TestLocalWorkerProfile(t *testing.T) {
	w, err := NewLocal(invocheck.Options{SkipHTML: true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	data, err := os.ReadFile("../../tests/ubl/BASE/valid-header-invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	rules := []byte(`<schema xmlns="http://purl.oclc.org/dsdl/schematron"><ns prefix="en" uri="https://xsd.riep-tech.de/electronic-invoicing/europe"/>
	  <pattern><rule context="en:BillingDocument"><report id="X-1" test="true()">always</report></rule></pattern></schema>`)
	prof := &Profile{Name: "acme", RulesName: "x.sch", Rules: rules, Severities: map[string]string{"X-1": "warning"}}
	for range 2 { // the second time from the cache
		rep, err := w.Check(context.Background(), Request{Data: data, Profile: prof})
		if err != nil {
			t.Fatal(err)
		}
		if rep.Profile == nil || rep.Profile.Rules != "x.sch" || rep.Verdict != invocheck.VerdictValid {
			t.Fatalf("report %+v %+v", rep.Profile, rep.Verdict)
		}
		found := false
		for _, f := range rep.Findings {
			found = found || (f.Rule == "X-1" && f.Severity == invocheck.Warning)
		}
		if !found {
			t.Fatalf("X-1 missing: %+v", rep.Findings)
		}
	}
	if len(w.rules.m) != 1 {
		t.Errorf("rule cache: %d entries", len(w.rules.m))
	}
	_, err = w.Check(context.Background(), Request{Data: data, Profile: &Profile{Rules: []byte("<broken")}})
	if err == nil || !strings.Contains(err.Error(), "rules of the profile") {
		t.Errorf("broken rules: %v", err)
	}
}

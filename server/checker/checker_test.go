package checker

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/metrics"
)

func TestLocalWorker(t *testing.T) {
	w, err := NewLocal(invocheck.Options{SkipHTML: true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	b, err := os.ReadFile("../../tests/ubl/BR-2/invalid-number-missing.xml")
	if err != nil {
		t.Fatal(err)
	}
	r, err := w.Check(context.Background(), Request{Data: b, Language: "en", HTML: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Verdict != invocheck.VerdictInvalid || r.Language != "en" || len(r.HTML) == 0 {
		t.Errorf("verdict %v, language %q, %d bytes of HTML", r.Verdict, r.Language, len(r.HTML))
	}
	r, err = w.Check(context.Background(), Request{Data: b})
	if err != nil || r.Language != "de" || len(r.HTML) != 0 {
		t.Errorf("defaults: %v %q %d", err, r.Language, len(r.HTML))
	}

	// With the only slot taken, a check waits until its context is done.
	w.slots.acquire(context.Background(), 0)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := w.Check(ctx, Request{Data: b}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("waiting for a slot: %v", err)
	}
	if w.InFlight() != 1 {
		t.Errorf("in flight %d", w.InFlight())
	}
	w.slots.release()
}

type recorder struct{ evs []measure.Event }

func (r *recorder) Record(_ context.Context, e measure.Event) error {
	r.evs = append(r.evs, e)
	return nil
}

// The event of a check carries the id of the check, so the measurement
// store counts a check reported twice once.
func TestEventCarriesCheckID(t *testing.T) {
	w, err := NewLocal(invocheck.Options{SkipHTML: true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	rec := &recorder{}
	w.Measure(rec, "w1", nil)
	b, err := os.ReadFile("../../tests/ubl/BR-2/invalid-number-missing.xml")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"abcdefghijklmnopqrstuvwxyz", ""} {
		if _, err := w.Check(context.Background(), Request{Data: b, TenantID: 3, Mode: measure.ModePoll, ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if len(rec.evs) != 2 || rec.evs[0].Check != "abcdefghijklmnopqrstuvwxyz" || rec.evs[1].Check != "" || rec.evs[0].Worker != "w1" {
		t.Fatalf("events %+v", rec.evs)
	}
}

func TestInstrument(t *testing.T) {
	w, err := NewLocal(invocheck.Options{SkipHTML: true}, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	reg := metrics.NewRegistry()
	w.Instrument(reg)
	b, err := os.ReadFile("../../tests/ubl/BR-2/invalid-number-missing.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Check(context.Background(), Request{Data: b, Mode: "poll"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.Check(ctx, Request{Data: b, Mode: "nonsense"}) // canceled before a slot or during the check
	var out strings.Builder
	reg.Write(context.Background(), &out)
	for _, s := range []string{
		`invocheck_check_duration_seconds_count{mode="poll",verdict="invalid"} 1`,
		"invocheck_check_slots 2",
		"invocheck_checks_in_flight 0",
	} {
		if !strings.Contains(out.String(), s+"\n") {
			t.Errorf("no %q in\n%s", s, out.String())
		}
	}
	if strings.Contains(out.String(), "nonsense") {
		t.Errorf("an unknown mode is a label value:\n%s", out.String())
	}
}

// A check that panics is an error, with its slot given back and no
// measurement recorded; the worker checks on (AA2).
func TestCheckPanic(t *testing.T) {
	rec := &recorder{}
	calls := 0
	w := &LocalWorker{slots: newSlots(1), checkWith: func(context.Context, []byte, invocheck.Options) (*invocheck.Report, error) {
		if calls++; calls == 1 {
			panic("index out of range")
		}
		return &invocheck.Report{Verdict: invocheck.VerdictValid}, nil
	}}
	w.Measure(rec, "w1", nil)
	req := Request{Data: []byte("<x/>"), Language: "en", TenantID: 1, Mode: measure.ModeSync, ID: "c1"}
	if _, err := w.Check(context.Background(), req); !errors.Is(err, ErrPanic) || !strings.Contains(err.Error(), "index out of range") {
		t.Fatalf("panicking check: %v", err)
	}
	if w.InFlight() != 0 || len(rec.evs) != 0 {
		t.Errorf("after the panic: %d in flight, %d events", w.InFlight(), len(rec.evs))
	}
	if r, err := w.Check(context.Background(), req); err != nil || r.Verdict != invocheck.VerdictValid || len(rec.evs) != 1 {
		t.Errorf("next check: %v %v, %d events", r, err, len(rec.evs))
	}
}

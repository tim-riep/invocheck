package checker

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/measure"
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
	w.slots <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := w.Check(ctx, Request{Data: b}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("waiting for a slot: %v", err)
	}
	if w.InFlight() != 1 {
		t.Errorf("in flight %d", w.InFlight())
	}
	<-w.slots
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

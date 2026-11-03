package checker

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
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

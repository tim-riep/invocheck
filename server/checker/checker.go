// Package checker runs the checks of the server. A Worker checks one
// invoice; LocalWorker does it in this process with the library.
package checker

import (
	"context"

	"github.com/tim-riep/invocheck"
)

// Request is one invoice to check.
type Request struct {
	Data []byte
	// Language of the report, "de" or "en"; empty is the worker's default.
	Language string
	// HTML builds the HTML report too.
	HTML bool
}

// Worker checks invoices. Check returns an error only if the check could
// not be done (ctx was done, no capacity); a bad invoice is a report.
type Worker interface {
	Check(ctx context.Context, req Request) (*invocheck.Report, error)
}

// LocalWorker checks with one compiled invocheck.Checker in this process,
// with at most a fixed number of checks at once. Further checks wait for a
// slot until their context is done.
type LocalWorker struct {
	c     *invocheck.Checker
	slots chan struct{}
}

// NewLocal compiles a Checker with opts and allows slots checks at once.
func NewLocal(opts invocheck.Options, slots int) (*LocalWorker, error) {
	if slots < 1 {
		slots = 1
	}
	c, err := invocheck.New(opts)
	if err != nil {
		return nil, err
	}
	return &LocalWorker{c: c, slots: make(chan struct{}, slots)}, nil
}

// Check waits for a slot and checks req.
func (w *LocalWorker) Check(ctx context.Context, req Request) (*invocheck.Report, error) {
	select {
	case w.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-w.slots }()
	lang := req.Language
	if lang == "" {
		lang = w.c.Options().Language
	}
	return w.c.CheckWith(ctx, req.Data, invocheck.Options{Language: lang, SkipHTML: !req.HTML})
}

// InFlight is the number of checks running now.
func (w *LocalWorker) InFlight() int { return len(w.slots) }

// Close removes the files of the Checker.
func (w *LocalWorker) Close() error { return w.c.Close() }

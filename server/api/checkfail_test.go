package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
)

// brokenWorker fails every check with an error of the server.
type brokenWorker struct{}

func (brokenWorker) Check(context.Context, checker.Request) (*invocheck.Report, error) {
	return nil, errors.New("worker http://worker1:8081: reading the answer: unexpected EOF")
}

// A sync check that failed for the server is answered 500 check_failed
// with its cause logged at level ERROR (review BO2): the cause, a
// worker's answer the gateway could not read or one it refused, reached
// no log.
func TestSyncCheckFailureIsLogged(t *testing.T) {
	var logs strings.Builder
	o := Options{Worker: brokenWorker{}, Log: slog.New(slog.NewTextHandler(&logs, nil))}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/check", strings.NewReader("<Invoice/>"))
	r.Header.Set("Content-Type", "application/xml")
	w := httptest.NewRecorder()
	o.check(w, r)
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "check_failed") {
		t.Errorf("status %d: %s", w.Code, w.Body)
	}
	if !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "unexpected EOF") {
		t.Errorf("the cause is not logged:\n%s", logs.String())
	}
}

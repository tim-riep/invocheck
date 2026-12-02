package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// A request whose client has left while its job was read or listed is
// answered 499 and logged at level INFO, not as the server's error with
// 500 (BN2): the database query ended with the request's context.
func TestClientThatLeftIsNoServerError(t *testing.T) {
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, err := db.CreateTenant(context.Background(), "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	o := Options{Jobs: jobs.New(jobs.Options{DB: db}), Log: slog.New(slog.NewTextHandler(&logs, nil))}
	for name, serve := range map[string]func(http.ResponseWriter, *http.Request){
		"list": o.list, "job": o.job, "delete": o.deleteJob,
	} {
		logs.Reset()
		ctx, cancel := context.WithCancel(tenancy.WithTenant(context.Background(), &tenancy.Tenant{ID: tn.ID, Slug: tn.Slug}))
		cancel()
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/jobs", nil)
		r.SetPathValue("id", httpx.NewID())
		w := httptest.NewRecorder()
		serve(w, r)
		if w.Code != StatusClientClosed {
			t.Errorf("%s: status %d, want %d: %s", name, w.Code, StatusClientClosed, w.Body)
		}
		if strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "the client left") {
			t.Errorf("%s: logs:\n%s", name, logs.String())
		}
	}
}

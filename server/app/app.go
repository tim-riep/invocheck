// Package app wires the parts of the server into one http.Handler for a
// configuration.
package app

import (
	"log/slog"
	"net/http"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Deps are what the handler is built from.
type Deps struct {
	Worker    checker.Worker
	Directory tenancy.Directory
	Keys      auth.KeyStore
	// Health is checked by /healthz (nil: always healthy).
	Health func() error
	Log    *slog.Logger
}

// New returns the handler of the all-in-one role: /healthz on every host,
// and the API of each tenant below the tenant's address, behind the API
// key middleware. Everything else is 404 for now.
func New(c config.Config, d Deps) http.Handler {
	res := tenancy.NewResolver(c.Tenancy, c.HTTP.TrustProxy, d.Directory)
	tenantAPI := auth.RequireAPIKey(d.Keys, nil)(api.Handler(api.Options{Worker: d.Worker, SyncTimeout: c.HTTP.SyncTimeout.D()}))
	health := httpx.Healthz(d.Health)
	root := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			health.ServeHTTP(rw, r)
			return
		}
		t := res.Resolve(r)
		switch t.Kind {
		case tenancy.TenantKind:
			r2 := r.Clone(tenancy.WithTenant(r.Context(), t.Tenant))
			r2.URL.Path, r2.URL.RawPath = t.Path, ""
			tenantAPI.ServeHTTP(rw, r2)
		default:
			// The admin panel, the shared entry point and the other
			// reserved prefixes come with later milestones. An unknown
			// tenant looks like any unknown path.
			httpx.Error(rw, http.StatusNotFound, "not_found", "not found")
		}
	})
	return httpx.Middleware(root, d.Log, int64(c.HTTP.MaxBody))
}

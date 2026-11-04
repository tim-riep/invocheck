package app

import (
	"context"
	"log/slog"

	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// DBDirectory finds the enabled tenants of the database.
type DBDirectory struct {
	DB  *store.DB
	Log *slog.Logger
}

// Lookup implements tenancy.Directory. A disabled tenant is not found.
func (d DBDirectory) Lookup(ctx context.Context, slug string) (*tenancy.Tenant, bool) {
	t, err := d.DB.TenantBySlug(ctx, slug)
	if err != nil {
		if err != store.ErrNotFound && d.Log != nil {
			d.Log.Error("tenant lookup", "slug", slug, "error", err.Error())
		}
		return nil, false
	}
	if !t.Enabled {
		return nil, false
	}
	return &tenancy.Tenant{ID: t.ID, Slug: t.Slug, Name: t.Name, KeyPrefix: t.KeyPrefix, Language: t.Language}, true
}

// LookupKeyPrefix implements tenancy.KeyDirectory. A disabled tenant is
// not found.
func (d DBDirectory) LookupKeyPrefix(ctx context.Context, prefix string) (*tenancy.Tenant, bool) {
	t, err := d.DB.TenantByKeyPrefix(ctx, prefix)
	if err != nil {
		if err != store.ErrNotFound && d.Log != nil {
			d.Log.Error("tenant lookup by key prefix", "error", err.Error())
		}
		return nil, false
	}
	if !t.Enabled {
		return nil, false
	}
	return &tenancy.Tenant{ID: t.ID, Slug: t.Slug, Name: t.Name, KeyPrefix: t.KeyPrefix, Language: t.Language}, true
}

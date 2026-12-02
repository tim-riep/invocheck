package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// DBDirectory finds the enabled tenants of the database.
type DBDirectory struct {
	DB  *store.DB
	Log *slog.Logger
}

// Lookup implements tenancy.Directory. A disabled tenant is not found; a
// database error is returned (and logged), so the request is answered
// 503 rather than 404.
func (d DBDirectory) Lookup(ctx context.Context, slug string) (*tenancy.Tenant, error) {
	t, err := d.DB.TenantBySlug(ctx, slug)
	return d.found(t, err, "tenant lookup", slog.String("slug", slug))
}

// LookupKeyPrefix implements tenancy.KeyDirectory. A disabled tenant is
// not found.
func (d DBDirectory) LookupKeyPrefix(ctx context.Context, prefix string) (*tenancy.Tenant, error) {
	t, err := d.DB.TenantByKeyPrefix(ctx, prefix)
	return d.found(t, err, "tenant lookup by key prefix")
}

func (d DBDirectory) found(t *store.Tenant, err error, msg string, attrs ...slog.Attr) (*tenancy.Tenant, error) {
	if errors.Is(err, store.ErrNotFound) || (err == nil && !t.Enabled) {
		return nil, tenancy.ErrNotFound
	}
	if err != nil {
		// Not when the client went away: that is no fault of the database.
		if d.Log != nil && !errors.Is(err, context.Canceled) {
			d.Log.LogAttrs(context.Background(), slog.LevelError, msg, append(attrs, slog.String("error", err.Error()))...)
		}
		return nil, err
	}
	return &tenancy.Tenant{ID: t.ID, Slug: t.Slug, Name: t.Name, KeyPrefix: t.KeyPrefix, Language: t.Language}, nil
}

package blob

import (
	"fmt"
	"path/filepath"

	"github.com/tim-riep/invocheck/server/config"
)

// Open opens the providers of the configuration. An fs provider without a
// root uses dataDir/archive.
func Open(c config.Blob, dataDir string) (*Registry, error) {
	stores := map[string]Store{}
	fail := func(err error) (*Registry, error) {
		for _, s := range stores {
			s.Close()
		}
		return nil, err
	}
	for name, p := range c.Providers {
		switch p.Type {
		case "fs":
			root := p.Root
			if root == "" {
				root = filepath.Join(dataDir, "archive")
			}
			s, err := NewFS(root)
			if err != nil {
				return fail(fmt.Errorf("blob.providers.%s: %w", name, err))
			}
			stores[name] = s
		default:
			return fail(fmt.Errorf("blob.providers.%s: unknown type %q", name, p.Type))
		}
	}
	r, err := NewRegistry(stores, c.Default)
	if err != nil {
		return fail(err)
	}
	return r, nil
}

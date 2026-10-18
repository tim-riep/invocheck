package invocheck

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

// The artefacts of en16931-xsd are embedded as they are, without a copy. The
// directive has to live in the root package because go:embed does not allow
// "..".
//
//go:embed en16931-xsd/schema/*.xsd en16931-xsd/mapping/*/*.xsl en16931-xsd/visualization/*.xsl
var assets embed.FS

// Paths of the artefacts, relative to the root of assets.
const (
	assetRoot   = "en16931-xsd"
	schemaDir   = assetRoot + "/schema"
	entrySchema = schemaDir + "/en16931-billing-document.xsd"
	ublDir      = assetRoot + "/mapping/ubl"
	ciiDir      = assetRoot + "/mapping/cii"
	visualDir   = assetRoot + "/visualization"
)

// extractAssets writes the embedded artefacts into dir, keeping their
// layout. go-xslt resolves xsl:include and xs:include only against a base
// directory on disk, so the files have to exist there.
func extractAssets(dir string) error {
	return fs.WalkDir(assets, assetRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		b, err := assets.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o600)
	})
}

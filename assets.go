package invocheck

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

// The schema and the stylesheets are embedded, so that the library needs no
// files at run time.
//
//go:embed schema/*.xsd mapping/*/*.xsl visualization/*.xsl rules/*.xsl cius/*/schematron/*/*.xsl cius/*/schematron/*/*.xslt cius/*/schematron/*/*_codedb.xml cius/*/schema/*.xsd cius/*/messages.xml cen/*/*/xslt/*.xslt cen/messages.xml
var assets embed.FS

// Paths of the artefacts in assets.
const (
	schemaDir   = "schema"
	entrySchema = schemaDir + "/en16931-billing-document.xsd"
	ublDir      = "mapping/ubl"
	ciiDir      = "mapping/cii"
	visualDir   = "visualization"
	rulesDir    = "rules"
	ciusDir     = "cius"
	cenDir      = "cen"
)

// assetDirs are the top directories of assets.
var assetDirs = []string{"schema", "mapping", "visualization", "rules", "cius", "cen"}

// extractAssets writes the embedded artefacts into dir, keeping their
// layout. go-xslt resolves xsl:include and xs:include only against a base
// directory on disk, so the files have to exist there.
func extractAssets(dir string) error {
	for _, root := range assetDirs {
		err := fs.WalkDir(assets, root, func(path string, d fs.DirEntry, err error) error {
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
		if err != nil {
			return err
		}
	}
	return nil
}

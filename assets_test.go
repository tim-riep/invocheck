package invocheck

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"io/fs"
	"os"
	"strings"
	"testing"
)

var updateAssets = flag.Bool("update-assets", false, "rewrite ASSETS.sum from the embedded artefacts")

const assetsSum = "ASSETS.sum"

// assetSums lists the SHA-256 of every embedded file, one per line, sorted
// by path, in the format of sha256sum.
func assetSums(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	err := fs.WalkDir(assets, assetRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := assets.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		b.WriteString(hex.EncodeToString(sum[:]) + "  " + path + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestAssets makes every new version of the embedded artefacts of
// en16931-xsd visible in the review: ASSETS.sum has to be rewritten with
// go test -run TestAssets -update-assets.
func TestAssets(t *testing.T) {
	got := assetSums(t)
	if *updateAssets {
		if err := os.WriteFile(assetsSum, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(assetsSum)
	if err != nil {
		t.Fatalf("%v: write it with go test -run TestAssets -update-assets", err)
	}
	if got == string(want) {
		return
	}
	wantLines := map[string]bool{}
	for _, l := range strings.Split(string(want), "\n") {
		wantLines[l] = true
	}
	var changed []string
	for _, l := range strings.Split(got, "\n") {
		if !wantLines[l] {
			changed = append(changed, l[strings.Index(l, "  ")+2:])
		}
	}
	t.Errorf("the embedded artefacts of en16931-xsd differ from %s (changed or new: %v).\n"+
		"If this is an intended new version, run the tests and then rewrite the file with\n"+
		"  go test -run TestAssets -update-assets", assetsSum, changed)
}

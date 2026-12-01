package invocheck

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestCENValidity checks the validity dates of the releases of CEN: in
// order, without gap or overlap, only the latest open, and releaseFor picks
// each on its first and last day.
func TestCENValidity(t *testing.T) {
	for i, rel := range releases {
		last := i == len(releases)-1
		if last != rel.ValidTo.IsZero() {
			t.Errorf("CEN %s: only the latest release has no end, ValidTo %v", rel.Version, rel.ValidTo)
		}
		if !last {
			if rel.ValidTo.Before(rel.ValidFrom) {
				t.Errorf("CEN %s: ends before it starts", rel.Version)
			}
			if next := releases[i+1].ValidFrom; !rel.ValidTo.AddDate(0, 0, 1).Equal(next) {
				t.Errorf("CEN %s ends %s, %s starts %s", rel.Version, rel.ValidTo.Format(time.DateOnly), releases[i+1].Version, next.Format(time.DateOnly))
			}
		}
		days := []time.Time{rel.ValidFrom}
		if !last {
			days = append(days, rel.ValidTo)
		}
		for _, d := range days {
			got, ok := releaseFor(d.Format(time.DateOnly))
			if !ok || got.Version != rel.Version {
				t.Errorf("releaseFor(%s) = %s, %v, want %s", d.Format(time.DateOnly), got.Version, ok, rel.Version)
			}
		}
	}
	before := releases[0].ValidFrom.AddDate(0, 0, -1).Format(time.DateOnly)
	if got, ok := releaseFor(before); ok || got.Version != releases[0].Version {
		t.Errorf("releaseFor(%s) = %s, %v, want %s with a warning", before, got.Version, ok, releases[0].Version)
	}
}

// TestCIUSValidity checks the releases of each CIUS the same way: those of
// one identifier follow each other without gap or overlap, and only the
// latest is open.
func TestCIUSValidity(t *testing.T) {
	bySpec := map[string][]CIUS{}
	var specs []string
	for _, c := range cius {
		if bySpec[c.Specification] == nil {
			specs = append(specs, c.Specification)
		}
		bySpec[c.Specification] = append(bySpec[c.Specification], c)
	}
	for _, spec := range specs {
		rs := bySpec[spec]
		for i, c := range rs {
			last := i == len(rs)-1
			if last != c.ValidTo.IsZero() {
				t.Errorf("%s: only the latest release of %s has no end", c.Name, spec)
			}
			if !last {
				if !c.ValidTo.AddDate(0, 0, 1).Equal(rs[i+1].ValidFrom) {
					t.Errorf("%s ends %s, %s starts %s", c.Name, c.ValidTo.Format(time.DateOnly), rs[i+1].Name, rs[i+1].ValidFrom.Format(time.DateOnly))
				}
				if !c.appliesOn(c.ValidTo) || c.appliesOn(rs[i+1].ValidFrom) {
					t.Errorf("%s: appliesOn is wrong at its end", c.Name)
				}
			}
			if !c.appliesOn(c.ValidFrom) || c.appliesOn(c.ValidFrom.AddDate(0, 0, -1)) {
				t.Errorf("%s: appliesOn is wrong at its start", c.Name)
			}
		}
	}
}

// TestArtefactInventory makes sure that every directory of artefacts is
// used, embedded, licensed and documented, and that nothing is used that is
// not there: what a new release must bring along, see the README.
func TestArtefactInventory(t *testing.T) {
	notices, err := os.ReadFile("THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	cenReadme, err := os.ReadFile("cen/README.md")
	if err != nil {
		t.Fatal(err)
	}

	// The directory of each asset, and that it is embedded.
	used := map[string]bool{}
	embedded := func(owner, p string) {
		if p == "" {
			return
		}
		if _, err := fs.Stat(assets, p); err != nil {
			t.Errorf("%s: %s is not embedded: %v", owner, p, err)
		}
		parts := strings.SplitN(p, "/", 3)
		if len(parts) == 3 {
			used[parts[0]+"/"+parts[1]] = true
		}
	}
	for _, rel := range releases {
		embedded("CEN "+rel.Version, rel.UBL)
		embedded("CEN "+rel.Version, rel.CII)
		if !strings.Contains(string(readme), "| CEN "+rel.Version+" |") {
			t.Errorf("CEN %s is missing in the table of releases in README.md", rel.Version)
		}
		if !strings.Contains(string(cenReadme), "`en16931-"+rel.Version+"`") {
			t.Errorf("CEN %s is missing in cen/README.md", rel.Version)
		}
	}
	for _, c := range cius {
		for _, p := range []string{c.UBL, c.CII, c.CIISchema, c.Messages} {
			embedded(c.Name, p)
		}
		if c.UBL == "" && c.CII == "" {
			t.Errorf("%s has no rules", c.Name)
		}
		if !strings.Contains(string(readme), "| "+c.Name+" |") {
			t.Errorf("%s is missing in the table of CIUS in README.md", c.Name)
		}
	}

	for _, top := range []string{cenDir, ciusDir} {
		entries, err := os.ReadDir(top)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := path.Join(top, e.Name())
			if !used[dir] {
				t.Errorf("%s is used by no release", dir)
			}
			licensed := false
			for _, l := range []string{"LICENSE", "LICENSE.txt"} {
				if _, err := os.Stat(path.Join(dir, l)); err == nil {
					licensed = true
				}
			}
			if !licensed {
				t.Errorf("%s has no LICENSE of its publisher", dir)
			}
			if !strings.Contains(string(notices), dir) {
				t.Errorf("%s is missing in THIRD_PARTY_NOTICES.md: go run ./tools/licenses", dir)
			}
		}
	}
}

var updateArtefactSums = flag.Bool("update-artefact-sums", false, "write testdata/artefacts.sha256 from the embedded artefacts")

const artefactSums = "testdata/artefacts.sha256"

// TestArtefactsUnchanged makes sure that the artefacts of the publishers
// stay as they were taken over: every embedded file under cen/ and cius/
// (but the texts of invocheck, messages.xml) and every licence has the
// SHA-256 in testdata/artefacts.sha256, in the form of sha256sum, so that
// `sha256sum -c testdata/artefacts.sha256` checks them too. A new release
// is added with -update-artefact-sums.
func TestArtefactsUnchanged(t *testing.T) {
	var files []string
	for _, top := range []string{cenDir, ciusDir} {
		err := fs.WalkDir(assets, top, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && path.Base(p) != "messages.xml" {
				files = append(files, p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		licences, _ := filepath.Glob(filepath.Join(top, "*", "LICENSE*"))
		files = append(files, licences...)
	}
	sort.Strings(files)
	var sums strings.Builder
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(b), f)
	}
	if *updateArtefactSums {
		if err := os.WriteFile(artefactSums, []byte(sums.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(artefactSums)
	if err != nil {
		t.Fatalf("%v: run with -update-artefact-sums", err)
	}
	parse := func(s string) map[string]string {
		m := map[string]string{}
		for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
			if sum, file, ok := strings.Cut(strings.TrimRight(l, "\r"), "  "); ok {
				m[file] = sum
			}
		}
		return m
	}
	wantSums, gotSums := parse(string(want)), parse(sums.String())
	for file, sum := range gotSums {
		switch w, ok := wantSums[file]; {
		case !ok:
			t.Errorf("%s is new: a new release is added with -update-artefact-sums", file)
		case w != sum:
			t.Errorf("%s changed: the artefacts are taken over unchanged", file)
		}
	}
	for file := range wantSums {
		if _, ok := gotSums[file]; !ok {
			t.Errorf("%s is missing", file)
		}
	}
}

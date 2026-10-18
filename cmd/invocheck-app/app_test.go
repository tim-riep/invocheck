package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck"
)

const cases = "../../en16931-xsd/tests/cases"

func newTestCore(t *testing.T) (*core, string) {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "invocheck", "config.json")
	c := newCore(cfg)
	t.Cleanup(c.close)
	if c.problem != "" {
		t.Fatal(c.problem)
	}
	return c, cfg
}

func TestCheck(t *testing.T) {
	c, _ := newTestCore(t)
	ctx := context.Background()
	r := c.check(ctx, cases+"/BASE/valid-totals-full.xml")
	if !r.Valid || !r.Checked || r.Error != "" || !strings.Contains(r.HTML, "<html") || r.Language != "de" {
		t.Errorf("%+v", r.Error)
	}
	if _, ok := c.report(r.Path); !ok {
		t.Error("report not kept for saving")
	}
	r = c.check(ctx, cases+"/BR-2/invalid-number-missing.xml")
	if r.Valid || r.Fatal != 1 {
		t.Errorf("valid=%v fatal=%d", r.Valid, r.Fatal)
	}
	for name, tc := range map[string]struct{ path, want string }{
		"missing":   {filepath.Join(t.TempDir(), "gone.xml"), "nicht gefunden"},
		"directory": {t.TempDir(), "ist ein Ordner"},
	} {
		if r := c.check(ctx, tc.path); !strings.Contains(r.Error, tc.want) {
			t.Errorf("%s: %q", name, r.Error)
		}
	}
	// Not an e-invoice: a report, but not checked.
	bad := filepath.Join(t.TempDir(), "notes.xml")
	os.WriteFile(bad, []byte("<notes/>"), 0o644)
	if r := c.check(ctx, bad); r.Checked || r.Error != "" || r.HTML == "" {
		t.Errorf("%+v", r)
	}
}

func TestLanguage(t *testing.T) {
	c, cfg := newTestCore(t)
	if err := c.setLanguage("en"); err != nil {
		t.Fatal(err)
	}
	r := c.check(context.Background(), filepath.Join(t.TempDir(), "gone.xml"))
	if !strings.Contains(r.Error, "was not found") {
		t.Errorf("%q", r.Error)
	}
	if err := c.setLanguage("fr"); err == nil {
		t.Error("fr accepted")
	}
	if got := loadConfig(cfg).Language; got != "en" {
		t.Errorf("saved language %q", got)
	}
	if reportName("/x/RE-1.xml", "en") != "RE-1-report.html" || reportName("/x/RE-1.xml", "de") != "RE-1-pruefbericht.html" {
		t.Error(reportName("/x/RE-1.xml", "de"))
	}
}

func TestCENSetting(t *testing.T) {
	c, cfg := newTestCore(t)
	empty := t.TempDir()
	s, err := c.setCEN(empty)
	if err == nil || !strings.Contains(err.Error(), "keine CEN-Validierungsartefakte") {
		t.Errorf("%v", err)
	}
	if s.CENArtefacts != "" || loadConfig(cfg).CENArtefacts != "" {
		t.Error("setting changed although the folder holds no artefacts")
	}
	// A folder that is gone at the start: checking works without it and
	// the settings say why.
	if err := saveConfig(cfg, config{Language: "de", CENArtefacts: empty}); err != nil {
		t.Fatal(err)
	}
	c2 := newCore(cfg)
	defer c2.close()
	if c2.checker == nil || !strings.Contains(c2.settings().Problem, empty) {
		t.Errorf("%+v", c2.settings())
	}
	if _, err := invocheck.New(invocheck.Options{CENArtefacts: empty}); !errors.Is(err, invocheck.ErrCENNotFound) {
		t.Error(err)
	}
}

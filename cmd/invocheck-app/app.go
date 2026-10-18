package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tim-riep/invocheck"
)

// config is what the app keeps between runs, in the configuration
// directory of the user.
type config struct {
	Language string `json:"language"`
}

// configPath returns the file of the configuration.
func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "invocheck", "config.json"), nil
}

func loadConfig(path string) config {
	cfg := config{Language: "de"}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	if cfg.Language != "en" {
		cfg.Language = "de"
	}
	return cfg
}

func saveConfig(path string, cfg config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// Settings are what the window needs at the start.
type Settings struct {
	Language string `json:"language"`
	// Problem says why checking is not possible, empty if it is.
	Problem string `json:"problem"`
}

// Result is the check of one file for the window.
type Result struct {
	Path        string `json:"path"`
	Name        string `json:"name"`
	Language    string `json:"language"`
	Format      string `json:"format"`
	FormatTitle string `json:"formatTitle"`
	Valid       bool   `json:"valid"`
	// Verdict is valid, invalid, reject or unchecked, see invocheck.Verdict.
	Verdict  string `json:"verdict"`
	Checked  bool   `json:"checked"` // false if the file is no e-invoice
	Fatal    int    `json:"fatal"`
	Warnings int    `json:"warnings"`
	HTML     string `json:"html"`
	// Error says what went wrong and what to do, if the file could not be
	// checked at all.
	Error string `json:"error"`
}

// core is the part of the app without the window, so that it can be
// tested.
type core struct {
	configFile string

	mu      sync.Mutex
	cfg     config
	checker *invocheck.Checker
	problem string
	reports map[string][]byte // path + "\x00" + language -> HTML
}

func newCore(configFile string) *core {
	c := &core{configFile: configFile, cfg: loadConfig(configFile), reports: map[string][]byte{}}
	checker, err := invocheck.New(invocheck.Options{Language: c.cfg.Language})
	if err != nil {
		c.problem = text(c.cfg.Language, "start-failed", err)
	}
	c.checker = checker
	return c
}

func (c *core) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.checker != nil {
		c.checker.Close()
	}
}

func (c *core) settings() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Settings{Language: c.cfg.Language, Problem: c.problem}
}

func (c *core) language() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Language
}

func (c *core) setLanguage(lang string) error {
	if lang != "de" && lang != "en" {
		return fmt.Errorf("unsupported language %q", lang)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cfg.Language = lang
	return saveConfig(c.configFile, c.cfg)
}

// check checks the file at path in the current language.
func (c *core) check(ctx context.Context, path string) Result {
	lang := c.language()
	r := Result{Path: path, Name: filepath.Base(path), Language: lang}
	c.mu.Lock()
	checker := c.checker
	c.mu.Unlock()
	if checker == nil {
		r.Error = text(lang, "no-checker")
		return r
	}
	data, err := os.ReadFile(path)
	if err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			r.Error = text(lang, "not-found", r.Name)
		case errors.Is(err, fs.ErrPermission):
			r.Error = text(lang, "no-permission", r.Name)
		default:
			if st, serr := os.Stat(path); serr == nil && st.IsDir() {
				r.Error = text(lang, "is-dir", r.Name)
			} else {
				r.Error = text(lang, "read-failed", r.Name, err)
			}
		}
		return r
	}
	rep, err := checker.CheckLanguage(ctx, data, lang)
	if err != nil {
		r.Error = text(lang, "check-failed", r.Name, err)
		return r
	}
	r.Format = rep.Format.String()
	r.FormatTitle = rep.Format.Title()
	r.Checked = rep.Format != invocheck.Unknown
	r.Valid = rep.Valid
	r.Verdict = rep.Verdict.String()
	r.Fatal = rep.Count(invocheck.Fatal)
	r.Warnings = rep.Count(invocheck.Warning)
	r.HTML = string(rep.HTML)
	c.mu.Lock()
	c.reports[path+"\x00"+lang] = rep.HTML
	c.mu.Unlock()
	return r
}

// report returns the HTML of the last check of path in the current
// language.
func (c *core) report(path string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.reports[path+"\x00"+c.cfg.Language]
	return b, ok
}

// reportName proposes a file name for the report of path.
func reportName(path, lang string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if lang == "en" {
		return base + "-report.html"
	}
	return base + "-pruefbericht.html"
}

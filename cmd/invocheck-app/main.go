// Command invocheck-app is a small desktop app around invocheck: open or
// drop e-invoices, read the report next to the invoice, switch between
// German and English, save the report as HTML and print it.
//
// Build it with the Wails v2 CLI from this directory:
//
//	wails build -skipbindings
package main

import (
	"context"
	"embed"
	"errors"
	"log"
	"os"
	"runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend
var frontend embed.FS

// App is bound to the window. Its exported methods are called from the
// frontend as window.go.main.App.<Method>.
type App struct {
	ctx  context.Context
	core *core
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// Dropped files go to the frontend, which opens them one after the
	// other.
	wr.OnFileDrop(ctx, func(_, _ int, paths []string) {
		wr.EventsEmit(ctx, "files", paths)
	})
}

func (a *App) shutdown(context.Context) { a.core.close() }

// Settings returns the current settings.
func (a *App) Settings() Settings { return a.core.settings() }

// SetLanguage switches the language. The frontend checks the open files
// again.
func (a *App) SetLanguage(lang string) error {
	if err := a.core.setLanguage(lang); err != nil {
		return errors.New(text(lang, "config-failed", err))
	}
	a.updateMenu()
	return nil
}

// Choose lets the user choose invoices and returns their paths.
func (a *App) Choose() ([]string, error) {
	lang := a.core.language()
	paths, err := wr.OpenMultipleFilesDialog(a.ctx, wr.OpenDialogOptions{
		Title: text(lang, "open-title"),
		Filters: []wr.FileFilter{
			{DisplayName: text(lang, "xml-files") + " (*.xml)", Pattern: "*.xml;*.XML"},
			{DisplayName: text(lang, "all-files"), Pattern: "*"},
		},
	})
	if err != nil {
		return nil, errors.New(text(lang, "dialog-failed", err))
	}
	return paths, nil
}

// Check checks the invoice at path.
func (a *App) Check(path string) Result { return a.core.check(a.ctx, path) }

// Save asks where to save the report of path and writes it there. It
// returns the file written, or "" if the user cancelled.
func (a *App) Save(path string) (string, error) {
	lang := a.core.language()
	html, ok := a.core.report(path)
	if !ok {
		return "", errors.New(text(lang, "no-report"))
	}
	out, err := wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{
		Title:           text(lang, "save-title"),
		DefaultFilename: reportName(path, lang),
		Filters:         []wr.FileFilter{{DisplayName: text(lang, "html-files") + " (*.html)", Pattern: "*.html"}},
	})
	if err != nil {
		return "", errors.New(text(lang, "dialog-failed", err))
	}
	if out == "" {
		return "", nil
	}
	if err := os.WriteFile(out, html, 0o644); err != nil {
		return "", errors.New(text(lang, "save-failed", err))
	}
	return out, nil
}

// Print opens the print dialog of the system, which also saves as PDF.
func (a *App) Print() { wr.WindowPrint(a.ctx) }

// ChooseCEN lets the user choose the folder of the CEN artefacts.
func (a *App) ChooseCEN() (Settings, error) {
	lang := a.core.language()
	dir, err := wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: text(lang, "cen-title")})
	if err != nil {
		return a.core.settings(), errors.New(text(lang, "dialog-failed", err))
	}
	if dir == "" {
		return a.core.settings(), nil
	}
	return a.core.setCEN(dir)
}

// ClearCEN checks without the CEN artefacts from now on.
func (a *App) ClearCEN() (Settings, error) { return a.core.setCEN("") }

// menu builds the application menu in the current language. Its entries
// send events to the frontend, which does the same as for its buttons.
func (a *App) menu() *menu.Menu {
	lang := a.core.language()
	emit := func(name string, data ...any) func(*menu.CallbackData) {
		return func(*menu.CallbackData) {
			if a.ctx != nil {
				wr.EventsEmit(a.ctx, name, data...)
			}
		}
	}
	m := menu.NewMenu()
	if runtime.GOOS == "darwin" {
		m.Append(menu.AppMenu())
	}
	file := m.AddSubmenu(text(lang, "menu-file"))
	file.AddText(text(lang, "menu-open"), keys.CmdOrCtrl("o"), emit("menu", "open"))
	file.AddText(text(lang, "menu-save"), keys.CmdOrCtrl("s"), emit("menu", "save"))
	file.AddText(text(lang, "menu-print"), keys.CmdOrCtrl("p"), emit("menu", "print"))
	file.AddSeparator()
	file.AddText(text(lang, "menu-close"), keys.CmdOrCtrl("w"), emit("menu", "close"))
	if runtime.GOOS == "darwin" {
		m.Append(menu.EditMenu())
	}
	view := m.AddSubmenu(text(lang, "menu-view"))
	view.AddText(text(lang, "menu-german"), keys.CmdOrCtrl("1"), emit("menu", "de"))
	view.AddText(text(lang, "menu-english"), keys.CmdOrCtrl("2"), emit("menu", "en"))
	view.AddSeparator()
	view.AddText(text(lang, "menu-settings"), keys.CmdOrCtrl(","), emit("menu", "settings"))
	if runtime.GOOS == "darwin" {
		m.Append(menu.WindowMenu())
	}
	return m
}

func (a *App) updateMenu() {
	if a.ctx == nil {
		return
	}
	wr.MenuSetApplicationMenu(a.ctx, a.menu())
	wr.MenuUpdateApplicationMenu(a.ctx)
}

func main() {
	cfgFile, err := configPath()
	if err != nil {
		log.Fatal(err)
	}
	app := &App{core: newCore(cfgFile)}
	err = wails.Run(&options.App{
		Title:            "invocheck",
		Width:            1180,
		Height:           860,
		MinWidth:         640,
		MinHeight:        480,
		BackgroundColour: &options.RGBA{R: 0xe4, G: 0xe5, B: 0xe0, A: 0xff},
		AssetServer:      &assetserver.Options{Assets: frontend},
		Menu:             app.menu(),
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind:             []any{app},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
		},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   "invocheck",
				Message: "Prüft E-Rechnungen gegen EN 16931.\nChecks e-invoices against EN 16931.\n\nApache License 2.0",
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

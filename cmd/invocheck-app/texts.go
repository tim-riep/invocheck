package main

import "fmt"

// texts of the Go side of the app, German and English. Every error message
// says what happened and what to do.
var texts = map[string][2]string{
	"not-found": {
		"„%s“ wurde nicht gefunden. Vielleicht wurde die Datei verschoben oder gelöscht. Öffnen Sie sie erneut.",
		"“%s” was not found. The file may have been moved or deleted. Open it again.",
	},
	"no-permission": {
		"„%s“ darf nicht gelesen werden. Prüfen Sie die Zugriffsrechte der Datei oder kopieren Sie sie an einen anderen Ort.",
		"“%s” may not be read. Check the permissions of the file or copy it to another place.",
	},
	"is-dir": {
		"„%s“ ist ein Ordner. Öffnen Sie die Rechnungen darin einzeln.",
		"“%s” is a folder. Open the invoices in it one by one.",
	},
	"read-failed": {
		"„%s“ konnte nicht gelesen werden (%v). Prüfen Sie, ob die Datei vollständig ist, und versuchen Sie es erneut.",
		"“%s” could not be read (%v). Check that the file is complete and try again.",
	},
	"check-failed": {
		"Die Prüfung von „%s“ wurde abgebrochen (%v). Öffnen Sie die Datei erneut.",
		"The check of “%s” was stopped (%v). Open the file again.",
	},
	"no-checker": {
		"Die Prüfung ist nicht verfügbar, weil invocheck nicht starten konnte. Starten Sie die App neu.",
		"Checking is not available because invocheck could not start. Restart the app.",
	},
	"start-failed": {
		"invocheck konnte nicht starten: %v. Starten Sie die App neu. Wenn der Fehler bleibt, installieren Sie sie neu.",
		"invocheck could not start: %v. Restart the app. If the error remains, install it again.",
	},
	"config-failed": {
		"Die Einstellung gilt, konnte aber nicht gespeichert werden (%v). Beim nächsten Start ist sie wieder weg.",
		"The setting applies but could not be saved (%v). It will be gone at the next start.",
	},
	"save-failed": {
		"Der Bericht konnte nicht gespeichert werden (%v). Wählen Sie einen anderen Ort oder Dateinamen.",
		"The report could not be saved (%v). Choose another place or file name.",
	},
	"no-report": {
		"Es gibt noch keinen Bericht zum Speichern. Öffnen Sie zuerst eine Rechnung.",
		"There is no report to save yet. Open an invoice first.",
	},
	"dialog-failed": {
		"Der Dialog konnte nicht geöffnet werden (%v). Ziehen Sie die Datei stattdessen in das Fenster.",
		"The dialog could not be opened (%v). Drag the file into the window instead.",
	},

	// Dialogs and menu.
	"open-title":    {"Rechnung öffnen", "Open invoice"},
	"xml-files":     {"E-Rechnungen (XML, PDF)", "E-invoices (XML, PDF)"},
	"all-files":     {"Alle Dateien", "All files"},
	"save-title":    {"Bericht speichern", "Save report"},
	"html-files":    {"HTML-Dateien", "HTML files"},
	"menu-file":     {"Ablage", "File"},
	"menu-open":     {"Öffnen …", "Open …"},
	"menu-save":     {"Bericht speichern …", "Save report …"},
	"menu-print":    {"Drucken …", "Print …"},
	"menu-close":    {"Rechnung schließen", "Close invoice"},
	"menu-view":     {"Darstellung", "View"},
	"menu-german":   {"Deutsch", "German"},
	"menu-english":  {"Englisch", "English"},
	"menu-help":     {"Hilfe", "Help"},
	"menu-licenses": {"Lizenzen", "Licences"},
}

func text(lang, key string, args ...any) string {
	t, ok := texts[key]
	if !ok {
		return key
	}
	s := t[0]
	if lang == "en" {
		s = t[1]
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

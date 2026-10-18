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
		"„%s“ ist ein Ordner. Öffnen Sie die XML-Dateien darin einzeln.",
		"“%s” is a folder. Open the XML files in it one by one.",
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
	"cen-gone": {
		"Die CEN-Artefakte aus den Einstellungen („%s“) konnten nicht geladen werden (%v). Geprüft wird ohne sie. Wählen Sie in den Einstellungen den richtigen Ordner oder entfernen Sie den Pfad.",
		"The CEN artefacts of the settings (“%s”) could not be loaded (%v). Invoices are checked without them. Choose the right folder in the settings or remove the path.",
	},
	"cen-missing": {
		"In „%s“ wurden keine CEN-Validierungsartefakte gefunden. Wählen Sie den Ordner, der EN16931-UBL-validation.xslt oder EN16931-CII-validation.xslt enthält, oder das Wurzelverzeichnis des CEN-Repositorys eInvoicing-EN16931.",
		"No CEN validation artefacts were found in “%s”. Choose the folder that holds EN16931-UBL-validation.xslt or EN16931-CII-validation.xslt, or the root of the CEN repository eInvoicing-EN16931.",
	},
	"cen-failed": {
		"Die CEN-Artefakte in „%s“ konnten nicht geladen werden (%v). Prüfen Sie, ob der Ordner die unveränderten XSLT-Dateien der CEN-Validierungsartefakte enthält.",
		"The CEN artefacts in “%s” could not be loaded (%v). Check that the folder holds the unchanged XSLT files of the CEN validation artefacts.",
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
	"xml-files":     {"XML-Dateien", "XML files"},
	"all-files":     {"Alle Dateien", "All files"},
	"save-title":    {"Bericht speichern", "Save report"},
	"html-files":    {"HTML-Dateien", "HTML files"},
	"cen-title":     {"Ordner der CEN-Validierungsartefakte", "Folder of the CEN validation artefacts"},
	"menu-file":     {"Ablage", "File"},
	"menu-open":     {"Öffnen …", "Open …"},
	"menu-save":     {"Bericht speichern …", "Save report …"},
	"menu-print":    {"Drucken …", "Print …"},
	"menu-close":    {"Rechnung schließen", "Close invoice"},
	"menu-view":     {"Darstellung", "View"},
	"menu-german":   {"Deutsch", "German"},
	"menu-english":  {"Englisch", "English"},
	"menu-settings": {"Einstellungen …", "Settings …"},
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

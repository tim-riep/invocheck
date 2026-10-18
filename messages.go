package invocheck

import "fmt"

// messages holds the texts invocheck itself shows to people, in German and
// English. The texts of the rules come from the artefacts.
var messages = map[string][2]string{
	// Problems of the input.
	"empty": {
		"Die Datei ist leer. Wählen Sie eine E-Rechnung als XML-Datei.",
		"The file is empty. Choose an e-invoice as an XML file.",
	},
	"malformed": {
		"Die Datei ist kein wohlgeformtes XML (Zeile %d: %s). Prüfen Sie, ob die Datei vollständig ist und wirklich eine XML-Rechnung enthält.",
		"The file is not well-formed XML (line %d: %s). Check that the file is complete and really holds an XML invoice.",
	},
	"noroot": {
		"Die Datei enthält kein XML-Element. Wählen Sie eine E-Rechnung als XML-Datei.",
		"The file holds no XML element. Choose an e-invoice as an XML file.",
	},
	"unknownroot": {
		"Das Wurzelelement %s ist keine unterstützte E-Rechnung. Unterstützt werden UBL 2.1 Invoice und CreditNote, UN/CEFACT CII D16B und BillingDocument. Eine PDF-Datei (ZUGFeRD, Factur-X) muss zuerst entpackt werden.",
		"The root element %s is not a supported e-invoice. Supported are UBL 2.1 Invoice and CreditNote, UN/CEFACT CII D16B and BillingDocument. A PDF file (ZUGFeRD, Factur-X) has to be unpacked first.",
	},
	"toolarge": {
		"Die Datei ist mit %d Bytes größer als die erlaubten %d Bytes.",
		"The file has %d bytes, more than the allowed %d bytes.",
	},
	"mappingfailed": {
		"Die Rechnung konnte nicht in das BillingDocument-Format übertragen werden: %s",
		"The invoice could not be mapped to the BillingDocument format: %s",
	},
	"cenfailed": {
		"Die CEN-Validierungsartefakte konnten nicht ausgeführt werden: %s",
		"The CEN validation artefacts could not be run: %s",
	},
	"syntaxfailed": {
		"Die Prüfung der Syntax konnte nicht ausgeführt werden: %s",
		"The syntax checks could not be run: %s",
	},

	// The HTML report.
	"report":       {"Prüfbericht", "Validation report"},
	"valid":        {"Gültig", "Valid"},
	"invalid":      {"Ungültig", "Invalid"},
	"valid-text":   {"Die Rechnung erfüllt EN 16931.", "The invoice conforms to EN 16931."},
	"invalid-text": {"Die Rechnung erfüllt EN 16931 nicht.", "The invoice does not conform to EN 16931."},
	"unchecked":    {"Nicht geprüft", "Not checked"},
	"format":       {"Format", "Format"},
	"checked-at":   {"Geprüft", "Checked"},
	"duration":     {"Dauer", "Duration"},
	"fatal":        {"Fehler", "Errors"},
	"warning":      {"Warnungen", "Warnings"},
	"info":         {"Hinweise", "Notes"},
	"fatal-one":    {"Fehler", "Error"},
	"warning-one":  {"Warnung", "Warning"},
	"info-one":     {"Hinweis", "Note"},
	"no-findings":  {"Keine Befunde.", "No findings."},
	"source":       {"Quelle", "Source"},
	"location":     {"Fundstelle", "Location"},
	"show-value":   {"Zum Wert", "Show value"},
	"back":         {"Zum Befund", "Back to finding"},
	"src-input":    {"Eingabe", "Input"},
	"src-syntax":   {"Syntaxprüfung", "Syntax check"},
	"src-mapping":  {"Mapping", "Mapping"},
	"src-schema":   {"EN 16931", "EN 16931"},
	"src-cen":      {"CEN-Artefakte", "CEN artefacts"},
	"no-invoice":   {"Die Rechnung kann nicht angezeigt werden, weil sie nicht gelesen werden konnte.", "The invoice cannot be shown because it could not be read."},
	"line":         {"Zeile", "line"},
	"in-original":  {"im Originaldokument", "in the original document"},
	"in-billing":   {"im BillingDocument", "in the BillingDocument"},
	"generated-by": {"Erstellt mit invocheck", "Created with invocheck"},
}

// msg returns the text of key in lang, formatted with args.
func msg(lang, key string, args ...any) string {
	m, ok := messages[key]
	if !ok {
		return key
	}
	s := m[0]
	if lang == "en" {
		s = m[1]
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

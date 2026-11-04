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
	"toodeep": {
		"Die Elemente der Datei sind tiefer als %[2]d Ebenen verschachtelt (Zeile %[1]d). So tief ist keine E-Rechnung; die Datei wird nicht geprüft.",
		"The elements of the file are nested more than %[2]d levels deep (line %[1]d). No e-invoice is that deep; the file is not checked.",
	},
	"toomany": {
		"Die Datei hat mehr als %[2]d Knoten (Elemente, Attribute, Texte; Zeile %[1]d). Das ist mehr, als eine Prüfung im Speicher halten darf; die Datei wird nicht geprüft.",
		"The file has more than %[2]d nodes (elements, attributes, texts; line %[1]d). That is more than one check may hold in memory; the file is not checked.",
	},
	"doctype": {
		"Die Datei hat eine DTD (<!DOCTYPE, Zeile %[1]d). Eine E-Rechnung braucht keine DTD; die Datei wird nicht geprüft.",
		"The file has a DTD (<!DOCTYPE, line %[1]d). An e-invoice needs no DTD; the file is not checked.",
	},
	"toomanyns": {
		"Die Datei deklariert zu viele Namensräume (Zeile %[1]d): Tausende auf einmal, und neue in vielen Elementen darunter. So viele hat keine E-Rechnung; die Datei wird nicht geprüft.",
		"The file declares too many namespaces (line %[1]d): thousands at once, and more in many elements below them. No e-invoice has that many; the file is not checked.",
	},
	"toomanyattrs": {
		"Ein Element der Datei hat mehr als %[2]d Attribute (Zeile %[1]d). So viele hat keine E-Rechnung; die Datei wird nicht geprüft.",
		"An element of the file has more than %[2]d attributes (line %[1]d). No e-invoice has that many; the file is not checked.",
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
	"rulesfailed": {
		"Die Regeln von invocheck konnten nicht ausgeführt werden: %s",
		"The rules of invocheck could not be run: %s",
	},
	"syntaxfailed": {
		"Die Prüfung der Syntax konnte nicht ausgeführt werden: %s",
		"The syntax checks could not be run: %s",
	},

	// The HTML report.
	"report":          {"Prüfbericht", "Validation report"},
	"valid":           {"Gültig", "Valid"},
	"invalid":         {"Ungültig", "Invalid"},
	"valid-text":      {"Die Rechnung erfüllt EN 16931.", "The invoice conforms to EN 16931."},
	"invalid-text":    {"Die Rechnung erfüllt EN 16931 nicht.", "The invoice does not conform to EN 16931."},
	"valid-cius-text": {"Die Rechnung erfüllt EN 16931 und %s.", "The invoice conforms to EN 16931 and %s."},
	"reject":          {"Ablehnung empfohlen", "Rejection recommended"},
	"reject-text": {
		"Die Rechnung erfüllt EN 16931 und wäre damit nach § 14 UStG akzeptabel. Nach ihrer Selbstdeklaration als %s (BT-24) ist sie aber fehlerhaft. Es wird empfohlen, die E-Rechnung abzulehnen.",
		"The invoice conforms to EN 16931 and would thus be acceptable under § 14 UStG (German VAT Act). But it declares itself an invoice of %s (BT-24), and as such it is faulty. It is recommended to reject the e-invoice.",
	},
	"cius-fatal":    {"Verstöße gegen %s", "Violations of %s"},
	"unchecked":     {"Nicht geprüft", "Not checked"},
	"format":        {"Format", "Format"},
	"checked-at":    {"Geprüft", "Checked"},
	"duration":      {"Dauer", "Duration"},
	"fatal":         {"Fehler", "Errors"},
	"warning":       {"Warnungen", "Warnings"},
	"info":          {"Hinweise", "Notes"},
	"fatal-one":     {"Fehler", "Error"},
	"warning-one":   {"Warnung", "Warning"},
	"info-one":      {"Hinweis", "Note"},
	"no-findings":   {"Keine Befunde.", "No findings."},
	"source":        {"Quelle", "Source"},
	"location":      {"Fundstelle", "Location"},
	"show-value":    {"Zum Wert", "Show value"},
	"back":          {"Zum Befund", "Back to finding"},
	"src-input":     {"Eingabe", "Input"},
	"src-syntax":    {"Syntaxprüfung", "Syntax check"},
	"src-mapping":   {"Mapping", "Mapping"},
	"src-schema":    {"Struktur", "Structure"},
	"src-en16931":   {"EN 16931", "EN 16931"},
	"src-rules":     {"invocheck-Regeln", "invocheck rules"},
	"src-cius":      {"CIUS", "CIUS"},
	"cius":          {"CIUS", "CIUS"},
	"valid-from":    {"gültig ab %s", "valid from %s"},
	"valid-from-to": {"gültig vom %s bis %s", "valid from %s to %s"},
	"billing-not-accepted": {
		"Das ist ein BillingDocument, das Format der Ansicht von invocheck. Geprüft werden nur E-Rechnungen in UBL 2.1 oder UN/CEFACT CII D16B, weil EN 16931 mit den Prüfregeln von CEN geprüft wird, die nur diese Syntaxen kennen.",
		"This is a BillingDocument, the format of the view of invocheck. Only e-invoices in UBL 2.1 or UN/CEFACT CII D16B are checked, as EN 16931 is checked with the rules of CEN, which know only these syntaxes.",
	},
	"en16931-before": {
		"Das Rechnungsdatum %[1]s liegt vor allen enthaltenen Prüfregeln von CEN. Geprüft wird mit der ältesten Fassung, %[2]s, die ab %[3]s gilt; ältere Codelisten können abweichen.",
		"The issue date %[1]s is before all rules of CEN that invocheck has. It is checked with the oldest, %[2]s, which applies from %[3]s; older code lists may differ.",
	},
	"en16931failed": {
		"Die Prüfregeln %s konnten nicht ausgeführt werden: %v",
		"The rules %s could not be run: %v",
	},
	"cius-syntax": {
		"Geprüft wird nur gegen EN 16931, nicht gegen die Regeln von %[1]s: Sie gelten nur für eine andere Syntax als %[2]s.",
		"Only EN 16931 is checked, not the rules of %[1]s: they apply to another syntax than %[2]s only.",
	},
	"cius-out-of-time": {
		"Geprüft wird nur gegen EN 16931, nicht gegen die Regeln von %[1]s: Die Rechnung nennt zwar %[1]s (BT-24), aber diese CIUS ist %[2]s, und das Rechnungsdatum (BT-2) %[3]s liegt außerhalb. Prüfen Sie Rechnungsdatum und Spezifikationskennung.",
		"Only EN 16931 is checked, not the rules of %[1]s: the invoice names %[1]s (BT-24), but this CIUS is %[2]s, and the issue date (BT-2) %[3]s is outside. Check the issue date and the specification identifier.",
	},
	"ciusfailed": {
		"Die Regeln der CIUS %s konnten nicht ausgeführt werden: %s",
		"The rules of the CIUS %s could not be run: %s",
	},
	"no-invoice":   {"Die Rechnung kann nicht angezeigt werden, weil sie nicht gelesen werden konnte.", "The invoice cannot be shown because it could not be read."},
	"line":         {"Zeile", "line"},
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

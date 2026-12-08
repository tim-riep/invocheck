package panel

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/profiles"
	"github.com/tim-riep/invocheck/server/store"
)

// ciusChoice is a CIUS a profile can name.
type ciusChoice struct{ Spec, Name string }

// ciusChoices are the CIUS of the library by identifier, named by their
// latest release; those with the identifier of EN 16931 are left out.
func ciusChoices() []ciusChoice {
	by := map[string]invocheck.CIUS{}
	for _, c := range invocheck.KnownCIUS() {
		if c.Shared {
			continue
		}
		if prev, ok := by[c.Specification]; !ok || c.ValidFrom.After(prev.ValidFrom) {
			by[c.Specification] = c
		}
	}
	var out []ciusChoice
	for spec, c := range by {
		out = append(out, ciusChoice{Spec: spec, Name: c.Name})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

type profileForm struct {
	Choices    []ciusChoice
	CIUS       string
	Force      bool
	Severities string // one "RULE severity" a line
	RulesName  string
	Rules      bool
	UpdatedAt  *time.Time
	UpdatedBy  string
}

func severitiesText(m map[string]string) string {
	rules := make([]string, 0, len(m))
	for r := range m {
		rules = append(rules, r)
	}
	sort.Strings(rules)
	var b strings.Builder
	for _, r := range rules {
		fmt.Fprintf(&b, "%s %s\n", r, m[r])
	}
	return b.String()
}

// parseSeverities reads one "RULE severity" (or RULE=severity) a line.
func parseSeverities(s string) (map[string]string, error) {
	out := map[string]string{}
	for i, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(strings.NewReplacer("=", " ", ":", " ", ";", " ", ",", " ").Replace(line))
		if len(f) != 2 {
			return nil, fmt.Errorf("line %d: write the rule and the severity, for example BR-DE-15 warning", i+1)
		}
		sev, err := checker.ParseSeverity(f[1])
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		out[f[0]] = sev.String()
	}
	return out, nil
}

func (p *Panel) profilePage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.profileView(w, rq, http.StatusOK, "", "", nil)
}

func (p *Panel) profileView(w http.ResponseWriter, rq *request, status int, flash, errText string, f *profileForm) {
	cur, err := profiles.Current(rq.r.Context(), p.o.DB, rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if f == nil {
		f = &profileForm{CIUS: cur.CIUS, Force: cur.ForceCIUS, Severities: severitiesText(cur.Severities)}
	}
	f.Choices, f.RulesName, f.Rules = ciusChoices(), cur.RulesName, cur.Rules != ""
	if !cur.UpdatedAt.IsZero() {
		at := cur.UpdatedAt
		f.UpdatedAt, f.UpdatedBy = &at, cur.UpdatedBy
	}
	v := p.view(rq, "profile")
	v.Data, v.Flash, v.Error = f, flash, errText
	p.render(w, status, "profile", v)
}

// saveProfileWith stores the tenant's profile as change makes it and shows
// the page again.
func (p *Panel) saveProfileWith(w http.ResponseWriter, rq *request, f *profileForm, flash string, change func(*store.Profile) error) {
	ctx := rq.r.Context()
	old, err := profiles.Current(ctx, p.o.DB, rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	np := *old
	np.Severities = map[string]string{}
	for k, v := range old.Severities {
		np.Severities[k] = v
	}
	if err := change(&np); err != nil {
		p.profileView(w, rq, http.StatusBadRequest, "", err.Error(), f)
		return
	}
	np.TenantID, np.UpdatedBy = rq.tenant.ID, rq.session.User.Email
	if err := profiles.Save(ctx, p.o.DB, old, &np, np.UpdatedBy, clientIP(rq.r), false); err != nil {
		var pe *profiles.Error
		if errors.As(err, &pe) {
			p.profileView(w, rq, http.StatusBadRequest, "", pe.Error(), f)
			return
		}
		p.internal(w, rq, err)
		return
	}
	p.profileView(w, rq, http.StatusOK, text(rq.lang, flash), "", nil)
}

func (p *Panel) saveProfile(w http.ResponseWriter, r *http.Request, rq *request) {
	f := &profileForm{CIUS: strings.TrimSpace(r.FormValue("cius")), Force: r.FormValue("force") != "", Severities: r.FormValue("severities")}
	p.saveProfileWith(w, rq, f, "profile.saved", func(np *store.Profile) error {
		sev, err := parseSeverities(f.Severities)
		if err != nil {
			return err
		}
		np.CIUS, np.ForceCIUS, np.Severities = f.CIUS, f.Force && f.CIUS != "", sev
		return nil
	})
}

func (p *Panel) uploadRules(w http.ResponseWriter, r *http.Request, rq *request) {
	file, fh, err := r.FormFile("rules")
	if err != nil {
		p.profileView(w, rq, http.StatusBadRequest, "", text(rq.lang, "profile.no_file"), nil)
		return
	}
	defer file.Close()
	src, err := profiles.ReadRules(io.LimitReader(file, checker.MaxRules+1))
	if err != nil {
		p.profileView(w, rq, http.StatusBadRequest, "", err.Error(), nil)
		return
	}
	p.saveProfileWith(w, rq, nil, "profile.rules_saved", func(np *store.Profile) error {
		np.Rules, np.RulesName = src, profiles.RulesName(fh.Filename)
		return nil
	})
}

func (p *Panel) deleteRules(w http.ResponseWriter, r *http.Request, rq *request) {
	p.saveProfileWith(w, rq, nil, "profile.rules_deleted", func(np *store.Profile) error {
		np.Rules, np.RulesName = "", ""
		return nil
	})
}

func (p *Panel) rulesFile(w http.ResponseWriter, r *http.Request, rq *request) {
	cur, err := profiles.Current(r.Context(), p.o.DB, rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if cur.Rules == "" {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+profiles.SafeFileName(cur.RulesName)+`"`)
	io.WriteString(w, cur.Rules)
}

var profileTexts = map[string]map[string]string{
	"en": {
		"nav.profile":             "Rule profile",
		"profile.intro":           "How your invoices are judged, in every check (upload, API, batches, e-mail): a CIUS to check, other severities for selected rules, and rules of your own. The reports say what the profile changed; every change is in the audit log.",
		"profile.cius":            "CIUS",
		"profile.cius.none":       "The one the invoice names (BT-24), if any",
		"profile.force":           "Always this CIUS, even if the invoice names another",
		"profile.cius.help":       "Without the option, the CIUS is checked when the invoice names none (or only EN 16931).",
		"profile.severities":      "Severities",
		"profile.severities.help": "One rule a line with fatal, warning or info, for example BR-DE-15 warning. A severity raises any rule; it lowers only rules of a CIUS, of invocheck (BR-INVOCHECK-n) and your own rules, never one of EN 16931.",
		"profile.save":            "Save",
		"profile.saved":           "The profile is saved.",
		"profile.rules":           "Own rules",
		"profile.rules.help":      "An XSLT stylesheet that reads the BillingDocument and reports as SVRL, or an ISO Schematron schema (pattern, rule, assert, report, let, value-of, name), at most 1 MiB. The rules are compiled and tried on upload and run in a sandbox: no document(), doc(), imports or files, at most 5 seconds a check. Their errors make an invoice one to reject.",
		"profile.rules.current":   "Current rules",
		"profile.rules.none":      "No rules of your own.",
		"profile.rules.upload":    "Upload",
		"profile.rules.delete":    "Remove the rules",
		"profile.rules.download":  "Download",
		"profile.rules_saved":     "The rules are compiled and saved.",
		"profile.rules_deleted":   "The rules are removed.",
		"profile.no_file":         "Choose a file with the rules.",
		"profile.updated":         "Last changed",
		"profile.history":         "Changes in the audit log",
	},
	"de": {
		"nav.profile":             "Prüfprofil",
		"profile.intro":           "Wie Ihre Rechnungen beurteilt werden, bei jeder Prüfung (Hochladen, API, Stapel, E-Mail): eine CIUS, andere Schweregrade für ausgewählte Regeln und eigene Regeln. Die Berichte zeigen, was das Profil geändert hat; jede Änderung steht im Audit-Log.",
		"profile.cius":            "CIUS",
		"profile.cius.none":       "Die in der Rechnung genannte (BT-24), falls vorhanden",
		"profile.force":           "Immer diese CIUS, auch wenn die Rechnung eine andere nennt",
		"profile.cius.help":       "Ohne die Option wird die CIUS geprüft, wenn die Rechnung keine (oder nur EN 16931) nennt.",
		"profile.severities":      "Schweregrade",
		"profile.severities.help": "Eine Regel je Zeile mit fatal, warning oder info, zum Beispiel BR-DE-15 warning. Ein Schweregrad erhöht jede Regel; herabsetzen lassen sich nur Regeln einer CIUS, von invocheck (BR-INVOCHECK-n) und eigene Regeln, nie eine von EN 16931.",
		"profile.save":            "Speichern",
		"profile.saved":           "Das Profil ist gespeichert.",
		"profile.rules":           "Eigene Regeln",
		"profile.rules.help":      "Ein XSLT-Stylesheet, das das BillingDocument liest und SVRL ausgibt, oder ein ISO-Schematron-Schema (pattern, rule, assert, report, let, value-of, name), höchstens 1 MiB. Die Regeln werden beim Hochladen kompiliert und erprobt und laufen in einer Sandbox: kein document(), doc(), keine Importe oder Dateien, höchstens 5 Sekunden je Prüfung. Ihre Fehler machen eine Rechnung zu einer abzulehnenden.",
		"profile.rules.current":   "Aktuelle Regeln",
		"profile.rules.none":      "Keine eigenen Regeln.",
		"profile.rules.upload":    "Hochladen",
		"profile.rules.delete":    "Regeln entfernen",
		"profile.rules.download":  "Herunterladen",
		"profile.rules_saved":     "Die Regeln sind kompiliert und gespeichert.",
		"profile.rules_deleted":   "Die Regeln sind entfernt.",
		"profile.no_file":         "Wählen Sie eine Datei mit den Regeln.",
		"profile.updated":         "Zuletzt geändert",
		"profile.history":         "Änderungen im Audit-Log",
	},
}

func init() {
	for lang, m := range profileTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}

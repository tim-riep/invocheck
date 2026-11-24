package panel

import (
	"net/http"
	"strings"

	"github.com/tim-riep/invocheck/server/api"
)

var apiTexts = map[string]map[string]string{
	"en": {
		"nav.api":        "API",
		"api.intro":      "Programs check invoices with the JSON API below, with an API key of this tenant. This page is rendered from the OpenAPI description; generate clients from the file.",
		"api.base":       "Base URL",
		"api.spec":       "OpenAPI description",
		"api.auth":       "Authentication",
		"api.operations": "Operations",
		"api.overview":   "Overview: addressing, errors and limits",
	},
	"de": {
		"nav.api":        "API",
		"api.intro":      "Programme prüfen Rechnungen über die JSON-API unten, mit einem API-Schlüssel dieses Mandanten. Diese Seite wird aus der OpenAPI-Beschreibung erzeugt; Clients lassen sich aus der Datei generieren. Die Beschreibung ist englisch.",
		"api.base":       "Basis-URL",
		"api.spec":       "OpenAPI-Beschreibung",
		"api.auth":       "Anmeldung",
		"api.operations": "Operationen",
		"api.overview":   "Überblick: Adressierung, Fehler und Limits",
	},
}

func init() {
	for lang, m := range apiTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}

// apiDocs is the data of the API page.
type apiDocs struct {
	// APIBase is the tenant's API as clients reach it, SpecURL the
	// OpenAPI file (served at the root of every host).
	APIBase, SpecURL string
	Ref              *api.Reference
}

// apiPage is the reference of the public API, rendered on the server from
// the OpenAPI description.
func (p *Panel) apiPage(w http.ResponseWriter, r *http.Request, rq *request) {
	ref, err := api.LoadReference()
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	origin := p.origin(rq)
	v := p.view(rq, "api")
	v.Data = apiDocs{
		APIBase: origin + strings.TrimSuffix(rq.base, "/panel") + "/api/v1",
		SpecURL: origin + api.SpecPath,
		Ref:     ref,
	}
	p.render(w, http.StatusOK, "api", v)
}

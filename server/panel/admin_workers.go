package panel

import (
	"encoding/json"
	"net/http"

	"github.com/tim-riep/invocheck/server/proxy"
)

// WorkersStatus reports the workers of a gateway (a proxy.Pool).
type WorkersStatus interface {
	Status() []proxy.WorkerStatus
}

// SetWorkers gives the admin panel the worker pool for its workers page.
// Without, the page says that the checks run in this process.
func (a *Admin) SetWorkers(ws WorkersStatus) { a.workers = ws }

// workersTexts are merged into texts; kept apart from i18n.go.
var workersTexts = map[string]map[string]string{
	"en": {
		"admin.nav.workers":  "Workers",
		"workers.none":       "This process checks every invoice itself; it has no worker pool.",
		"workers.note":       "The gateway polls every worker's health; three failures in a row mark a worker down, one success up. A check goes to the healthy worker with the fewest checks in flight. Counts are of this process since its start.",
		"workers.name":       "Worker",
		"workers.state":      "State",
		"workers.up":         "up",
		"workers.down":       "down",
		"workers.in_flight":  "In flight",
		"workers.checks":     "Checks",
		"workers.failures":   "Failures",
		"workers.last_check": "Last health check",
		"workers.last_error": "Last error",
		"workers.local":      "this process",
	},
	"de": {
		"admin.nav.workers":  "Worker",
		"workers.none":       "Dieser Prozess prüft jede Rechnung selbst; er hat keinen Worker-Pool.",
		"workers.note":       "Das Gateway fragt den Zustand jedes Workers regelmäßig ab; drei Fehler in Folge markieren einen Worker als ausgefallen, ein Erfolg wieder als verfügbar. Eine Prüfung geht an den verfügbaren Worker mit den wenigsten laufenden Prüfungen. Die Zähler gelten für diesen Prozess seit seinem Start.",
		"workers.name":       "Worker",
		"workers.state":      "Zustand",
		"workers.up":         "verfügbar",
		"workers.down":       "ausgefallen",
		"workers.in_flight":  "Laufend",
		"workers.checks":     "Prüfungen",
		"workers.failures":   "Fehler",
		"workers.last_check": "Letzte Zustandsabfrage",
		"workers.last_error": "Letzter Fehler",
		"workers.local":      "dieser Prozess",
	},
}

func init() {
	for lang, m := range workersTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}

// workersPage shows the worker pool; with format=json the same as JSON.
func (a *Admin) workersPage(w http.ResponseWriter, r *http.Request, rq *request) {
	v := a.view(rq, "workers")
	if a.workers == nil {
		v.Error = v.T("workers.none")
		v.Data = map[string]any{"Available": false}
		a.render(w, http.StatusOK, "workers", v)
		return
	}
	st := a.workers.Status()
	if r.URL.Query().Get("format") == "json" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(st)
		return
	}
	v.Data = map[string]any{"Available": true, "Workers": st}
	a.render(w, http.StatusOK, "workers", v)
}

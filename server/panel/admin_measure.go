package panel

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/tim-riep/invocheck/server/measure/outbox"
)

// OutboxStatus reports the measurement outbox of this process.
type OutboxStatus interface {
	Status(ctx context.Context) (outbox.Status, error)
}

// SetOutbox gives the admin panel the measurement outbox for its
// measurement page. Without, the page says that there is none.
func (a *Admin) SetOutbox(ob OutboxStatus) { a.outbox = ob }

// measureTexts are merged into texts; kept apart from i18n.go.
var measureTexts = map[string]map[string]string{
	"en": {
		"admin.nav.measurement":   "Measurement",
		"measurement.none":        "This process has no measurement outbox.",
		"measurement.note":        "Every check appends an event to the outbox (outbox.db in the data directory) before it answers. Events are sent in batches; a batch that cannot be delivered is retried with growing delays and dropped after measurement.max_age; one the measurement server refuses for its content is dropped at once. Counts are of this process since its start, except the waiting events and batches.",
		"measurement.sink":        "Delivered to",
		"measurement.sink.local":  "the measurement database of this process",
		"measurement.sink.remote": "the measurement server",
		"measurement.events":      "Events waiting",
		"measurement.batches":     "Batches waiting to be sent",
		"measurement.oldest":      "Oldest waiting event",
		"measurement.last":        "Last delivery",
		"measurement.delivered":   "Batches delivered",
		"measurement.last_error":  "Last error",
		"measurement.dropped":     "Events dropped",
		"measurement.never":       "never",
		"measurement.unavailable": "The outbox could not be read.",
	},
	"de": {
		"admin.nav.measurement":   "Messung",
		"measurement.none":        "Dieser Prozess hat keinen Messungs-Ausgang.",
		"measurement.note":        "Jede Prüfung legt vor ihrer Antwort ein Ereignis im Ausgang ab (outbox.db im Datenverzeichnis). Ereignisse werden in Paketen gesendet; ein Paket, das nicht zugestellt werden kann, wird mit wachsenden Abständen erneut versucht und nach measurement.max_age verworfen; eines, das der Mess-Server wegen seines Inhalts ablehnt, sofort. Die Zähler gelten für diesen Prozess seit seinem Start, außer den wartenden Ereignissen und Paketen.",
		"measurement.sink":        "Zugestellt an",
		"measurement.sink.local":  "die Messdatenbank dieses Prozesses",
		"measurement.sink.remote": "den Mess-Server",
		"measurement.events":      "Wartende Ereignisse",
		"measurement.batches":     "Wartende Pakete",
		"measurement.oldest":      "Ältestes wartendes Ereignis",
		"measurement.last":        "Letzte Zustellung",
		"measurement.delivered":   "Zugestellte Pakete",
		"measurement.last_error":  "Letzter Fehler",
		"measurement.dropped":     "Verworfene Ereignisse",
		"measurement.never":       "nie",
		"measurement.unavailable": "Der Ausgang konnte nicht gelesen werden.",
	},
}

func init() {
	for lang, m := range measureTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}

// measurementPage shows the outbox; with format=json the same as JSON.
func (a *Admin) measurementPage(w http.ResponseWriter, r *http.Request, rq *request) {
	v := a.view(rq, "measurement")
	if a.outbox == nil {
		v.Error = v.T("measurement.none")
		v.Data = map[string]any{"Available": false}
		a.render(w, http.StatusOK, "measurement", v)
		return
	}
	st, err := a.outbox.Status(r.Context())
	if err != nil {
		if a.p.clientGone(w, r, err) {
			return
		}
		a.p.o.Log.Error("admin measurement", "error", err.Error())
		a.fail(w, rq, http.StatusInternalServerError, "measurement.unavailable")
		return
	}
	if r.URL.Query().Get("format") == "json" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(st)
		return
	}
	v.Data = map[string]any{"Available": true, "Status": st}
	a.render(w, http.StatusOK, "measurement", v)
}

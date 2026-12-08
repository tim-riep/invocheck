package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/profiles"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// keyActor names the API key of the request in the audit log.
func keyActor(r *http.Request) string {
	if k := auth.KeyFromContext(r.Context()); k != nil {
		return "api key " + k.Name
	}
	return "api"
}

func (o Options) getProfile(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	p, err := o.Profiles.Profile(r.Context(), t.ID)
	if errors.Is(err, store.ErrNotFound) {
		p, err = nil, nil
	}
	if err != nil {
		o.internal(w, r, err, "reading a profile", "the profile could not be read", "tenant_id", t.ID)
		return
	}
	httpx.JSON(w, http.StatusOK, profiles.ToJSON(p))
}

// update changes the tenant's profile with f and stores it.
func (o Options) updateProfile(w http.ResponseWriter, r *http.Request, f func(p *store.Profile) error) {
	t := tenancy.FromContext(r.Context())
	old, err := profiles.Current(r.Context(), o.Profiles, t.ID)
	if err != nil {
		o.internal(w, r, err, "reading a profile", "the profile could not be read", "tenant_id", t.ID)
		return
	}
	p := *old
	p.Severities = map[string]string{}
	for k, v := range old.Severities {
		p.Severities[k] = v
	}
	if err := f(&p); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_profile", err.Error())
		return
	}
	p.TenantID, p.UpdatedBy = t.ID, keyActor(r)
	if err := profiles.Save(r.Context(), o.Profiles, old, &p, p.UpdatedBy, httpx.ClientAddr(r), false); err != nil {
		var pe *profiles.Error
		if errors.As(err, &pe) {
			httpx.Error(w, http.StatusBadRequest, "bad_profile", pe.Error())
			return
		}
		o.internal(w, r, err, "saving a profile", "the profile could not be saved", "tenant_id", t.ID)
		return
	}
	saved, err := o.Profiles.Profile(r.Context(), t.ID)
	if errors.Is(err, store.ErrNotFound) {
		saved, err = nil, nil
	}
	if err != nil {
		o.internal(w, r, err, "reading a profile", "the profile could not be read", "tenant_id", t.ID)
		return
	}
	httpx.JSON(w, http.StatusOK, profiles.ToJSON(saved))
}

func (o Options) putProfile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CIUS       string            `json:"cius"`
		ForceCIUS  bool              `json:"force_cius"`
		Severities map[string]string `json:"severities"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_body", "the body is no profile as JSON: "+err.Error())
		return
	}
	o.updateProfile(w, r, func(p *store.Profile) error {
		p.CIUS, p.ForceCIUS = strings.TrimSpace(in.CIUS), in.ForceCIUS
		p.Severities = map[string]string{}
		for rule, s := range in.Severities {
			sev, err := checker.ParseSeverity(s)
			if err != nil {
				return fmt.Errorf("rule %s: %w", rule, err)
			}
			p.Severities[strings.TrimSpace(rule)] = sev.String()
		}
		return nil
	})
}

func (o Options) deleteProfile(w http.ResponseWriter, r *http.Request) {
	o.updateProfile(w, r, func(p *store.Profile) error {
		*p = store.Profile{}
		return nil
	})
}

func (o Options) getRules(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	p, err := o.Profiles.Profile(r.Context(), t.ID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && p.Rules == "") {
		httpx.Error(w, http.StatusNotFound, "not_found", "the profile has no rules")
		return
	}
	if err != nil {
		o.internal(w, r, err, "reading a profile", "the profile could not be read", "tenant_id", t.ID)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+profiles.SafeFileName(p.RulesName)+`"`)
	io.WriteString(w, p.Rules)
}

func (o Options) putRules(w http.ResponseWriter, r *http.Request) {
	src, err := profiles.ReadRules(r.Body)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_rules", err.Error())
		return
	}
	o.updateProfile(w, r, func(p *store.Profile) error {
		p.Rules, p.RulesName = src, profiles.RulesName(r.URL.Query().Get("name"))
		return nil
	})
}

func (o Options) deleteRules(w http.ResponseWriter, r *http.Request) {
	o.updateProfile(w, r, func(p *store.Profile) error {
		p.Rules, p.RulesName = "", ""
		return nil
	})
}

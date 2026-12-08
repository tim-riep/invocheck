// Package profiles keeps the tenants' rule profiles: how their invoices
// are judged (the CIUS, severities of rules, rules of their own), shared by
// the API and the tenant panel.
package profiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/store"
)

// Store keeps the tenants' rule profiles and the audit log of their
// changes (store.DB).
type Store interface {
	Profile(ctx context.Context, tenantID int64) (*store.Profile, error)
	SetProfile(ctx context.Context, p *store.Profile) error
	DeleteProfile(ctx context.Context, tenantID int64) error
	AddAudit(ctx context.Context, e *store.AuditEvent) error
}

// JSON is the JSON of a tenant's rule profile.
type JSON struct {
	CIUS       string            `json:"cius"`
	ForceCIUS  bool              `json:"force_cius"`
	Severities map[string]string `json:"severities"`
	RulesName  string            `json:"rules_name,omitempty"`
	Rules      bool              `json:"rules"`
	UpdatedAt  *time.Time        `json:"updated_at,omitempty"`
	UpdatedBy  string            `json:"updated_by,omitempty"`
}

// ToJSON is the JSON of p (nil: none).
func ToJSON(p *store.Profile) JSON {
	j := JSON{Severities: map[string]string{}}
	if p == nil {
		return j
	}
	j.CIUS, j.ForceCIUS, j.RulesName, j.Rules, j.UpdatedBy = p.CIUS, p.ForceCIUS, p.RulesName, p.Rules != "", p.UpdatedBy
	if p.Severities != nil {
		j.Severities = p.Severities
	}
	at := p.UpdatedAt
	j.UpdatedAt = &at
	return j
}

// ToChecker is the profile as it travels with a check; nil if it changes
// nothing.
func ToChecker(p *store.Profile, name string) *checker.Profile {
	if p.Empty() {
		return nil
	}
	return &checker.Profile{Name: name, CIUS: p.CIUS, ForceCIUS: p.ForceCIUS, Severities: p.Severities, RulesName: p.RulesName, Rules: []byte(p.Rules)}
}

// Source looks the tenants' profiles up in ps, for
// checker.WithProfiles.
func Source(ps interface {
	Profile(ctx context.Context, tenantID int64) (*store.Profile, error)
}) checker.ProfileSource {
	return func(ctx context.Context, tenantID int64) (*checker.Profile, error) {
		p, err := ps.Profile(ctx, tenantID)
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return ToChecker(p, ""), nil
	}
}

// Save validates p (compiling its rules) and stores it, with an
// entry in the audit log of every change against old (nil: none); the
// error for the tenant is a *Error.
func Save(ctx context.Context, ps Store, old, p *store.Profile, actor, ip string, byAdmin bool) error {
	cp := ToChecker(p, "")
	check := cp
	if check == nil {
		check = &checker.Profile{ForceCIUS: p.ForceCIUS}
	}
	if err := check.Validate(); err != nil {
		return &Error{err}
	}
	if cp == nil {
		if err := ps.DeleteProfile(ctx, p.TenantID); err != nil {
			return err
		}
	} else if err := ps.SetProfile(ctx, p); err != nil {
		return err
	}
	for _, e := range profileChanges(old, p) {
		e.TenantID, e.Actor, e.IP, e.ByAdmin = p.TenantID, actor, ip, byAdmin
		if err := ps.AddAudit(context.WithoutCancel(ctx), e); err != nil {
			return err
		}
	}
	return nil
}

// Error is a profile the tenant has to correct.
type Error struct{ Err error }

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// profileChanges are the audit events of the change from old to p.
func profileChanges(old, p *store.Profile) []*store.AuditEvent {
	if old == nil {
		old = &store.Profile{}
	}
	var out []*store.AuditEvent
	if old.CIUS != p.CIUS || old.ForceCIUS != p.ForceCIUS {
		d := "none"
		if p.CIUS != "" {
			d = p.CIUS
			if p.ForceCIUS {
				d += " (always)"
			} else {
				d += " (if the invoice names none)"
			}
		}
		out = append(out, &store.AuditEvent{Action: "profile.cius", Target: "cius", Detail: d})
	}
	rules := map[string]bool{}
	for r := range old.Severities {
		rules[r] = true
	}
	for r := range p.Severities {
		rules[r] = true
	}
	var names []string
	for r := range rules {
		if old.Severities[r] != p.Severities[r] {
			names = append(names, r)
		}
	}
	sort.Strings(names)
	for _, r := range names {
		from, to := old.Severities[r], p.Severities[r]
		if from == "" {
			from = "default"
		}
		if to == "" {
			to = "default"
		}
		out = append(out, &store.AuditEvent{Action: "profile.severity", Target: r, Detail: from + " → " + to})
	}
	if old.Rules != p.Rules || old.RulesName != p.RulesName {
		if p.Rules == "" {
			out = append(out, &store.AuditEvent{Action: "profile.rules", Target: old.RulesName, Detail: "removed"})
		} else {
			out = append(out, &store.AuditEvent{Action: "profile.rules", Target: p.RulesName, Detail: fmt.Sprintf("uploaded, %d bytes", len(p.Rules))})
		}
	}
	return out
}

// Current returns the tenant's profile, an empty one if it has none.
func Current(ctx context.Context, ps Store, tenantID int64) (*store.Profile, error) {
	p, err := ps.Profile(ctx, tenantID)
	if errors.Is(err, store.ErrNotFound) {
		return &store.Profile{TenantID: tenantID, Severities: map[string]string{}}, nil
	}
	return p, err
}

// SafeFileName keeps letters, digits and . _ - of a name.
func SafeFileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '.' || r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, s)
	if s == "" {
		return "rules.xml"
	}
	return s
}

// ReadRules reads the source of a profile's rules, at most
// checker.MaxRules bytes of UTF-8.
func ReadRules(rd io.Reader) (string, error) {
	b, err := io.ReadAll(io.LimitReader(rd, checker.MaxRules+1))
	if err != nil {
		return "", err
	}
	if len(b) > checker.MaxRules {
		return "", fmt.Errorf("the rules are larger than %d bytes", checker.MaxRules)
	}
	if len(b) == 0 {
		return "", errors.New("the rules are empty")
	}
	if !utf8.Valid(b) {
		return "", errors.New("the rules are not UTF-8")
	}
	return string(b), nil
}

// RulesName cleans the name of a rules file.
func RulesName(s string) string {
	s = cleanBase(s)
	if s == "" {
		return "rules.xml"
	}
	return s
}

func cleanBase(s string) string {
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	if len(s) > 100 {
		s = s[:100]
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

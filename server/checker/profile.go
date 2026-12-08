package checker

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/tim-riep/invocheck"
)

// Profile is a tenant's rule profile as it travels with a Request (to a
// remote worker too): the settings of an invocheck.Profile with the
// source of its rules, compiled where the check runs.
type Profile struct {
	Name       string            `json:"name,omitempty"`
	CIUS       string            `json:"cius,omitempty"`
	ForceCIUS  bool              `json:"force_cius,omitempty"`
	Severities map[string]string `json:"severities,omitempty"`
	RulesName  string            `json:"rules_name,omitempty"`
	Rules      []byte            `json:"rules,omitempty"`
}

// Limits of a profile.
const (
	// MaxSeverities is the most rules a profile sets the severity of.
	MaxSeverities = 500
	// MaxRules is the largest source of a profile's own rules.
	MaxRules = invocheck.MaxRuleSize
)

// ruleID is the form of a rule identifier in a profile.
var ruleID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,79}$`)

// ParseSeverity reads "fatal" (or "error"), "warning" or "info".
func ParseSeverity(s string) (invocheck.Severity, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "fatal", "error":
		return invocheck.Fatal, nil
	case "warning":
		return invocheck.Warning, nil
	case "info":
		return invocheck.Info, nil
	}
	return 0, fmt.Errorf("unknown severity %q: use fatal, warning or info", s)
}

// ruleLimits bound a run of a profile's rules.
var ruleLimits = invocheck.RuleLimits{Timeout: 5 * time.Second}

// SetRuleRunner makes the profiles' rules compile and run with r (the
// server: in a child process bounded in memory, see rulebox); nil: in
// this process. It is set once at the start, before any check.
func SetRuleRunner(r invocheck.RuleRunner) { ruleLimits.Runner = r }

// Validate checks a profile's settings and compiles its rules; the error
// says what is wrong, for the tenant.
func (p *Profile) Validate() error {
	if p.CIUS != "" && !invocheck.ValidCIUS(p.CIUS) {
		return fmt.Errorf("unknown CIUS %q", p.CIUS)
	}
	if p.ForceCIUS && p.CIUS == "" {
		return errors.New("force_cius needs a CIUS")
	}
	if len(p.Severities) > MaxSeverities {
		return fmt.Errorf("more than %d severities", MaxSeverities)
	}
	for rule, s := range p.Severities {
		if !ruleID.MatchString(rule) {
			return fmt.Errorf("bad rule identifier %q", rule)
		}
		if _, err := ParseSeverity(s); err != nil {
			return fmt.Errorf("rule %s: %w", rule, err)
		}
	}
	if len(p.Rules) > 0 {
		if _, err := invocheck.CompileRules(p.RulesName, p.Rules, ruleLimits); err != nil {
			return err
		}
	}
	return nil
}

// ruleCache holds compiled rules by the hash of their source and name.
type ruleCache struct {
	mu sync.Mutex
	m  map[[32]byte]*invocheck.RuleSet
}

const ruleCacheSize = 256

func (c *ruleCache) get(name string, src []byte) (*invocheck.RuleSet, error) {
	h := sha256.New()
	h.Write([]byte(name))
	h.Write([]byte{0})
	h.Write(src)
	var k [32]byte
	copy(k[:], h.Sum(nil))
	c.mu.Lock()
	rs, ok := c.m[k]
	c.mu.Unlock()
	if ok {
		return rs, nil
	}
	rs, err := invocheck.CompileRules(name, src, ruleLimits)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.m == nil || len(c.m) >= ruleCacheSize {
		c.m = map[[32]byte]*invocheck.RuleSet{}
	}
	c.m[k] = rs
	c.mu.Unlock()
	return rs, nil
}

// library is the invocheck.Profile of p, its rules compiled through c.
func (p *Profile) library(c *ruleCache) (*invocheck.Profile, error) {
	if p == nil {
		return nil, nil
	}
	lp := &invocheck.Profile{Name: p.Name, CIUS: p.CIUS, ForceCIUS: p.ForceCIUS}
	if len(p.Severities) > 0 {
		lp.Severities = make(map[string]invocheck.Severity, len(p.Severities))
		for rule, s := range p.Severities {
			sev, err := ParseSeverity(s)
			if err != nil {
				return nil, err
			}
			lp.Severities[rule] = sev
		}
	}
	if len(p.Rules) > 0 {
		rs, err := c.get(p.RulesName, p.Rules)
		if err != nil {
			return nil, fmt.Errorf("the rules of the profile: %w", err)
		}
		lp.Rules = rs
	}
	return lp, nil
}

// ProfileSource looks up the profile of a tenant: nil if it has none.
type ProfileSource func(ctx context.Context, tenantID int64) (*Profile, error)

// WithProfiles returns a Worker that gives every request of a tenant
// without a profile the tenant's profile from src before w checks it.
// Profiles are cached for ttl (a change reaches the checks of every
// gateway within it).
func WithProfiles(w Worker, src ProfileSource, ttl time.Duration) Worker {
	return &profiled{w: w, src: src, ttl: ttl, m: map[int64]cachedProfile{}}
}

type cachedProfile struct {
	p  *Profile
	at time.Time
}

type profiled struct {
	w   Worker
	src ProfileSource
	ttl time.Duration

	mu sync.Mutex
	m  map[int64]cachedProfile
}

func (pw *profiled) Check(ctx context.Context, req Request) (*invocheck.Report, error) {
	if req.TenantID > 0 && req.Profile == nil {
		p, err := pw.profile(ctx, req.TenantID)
		if err != nil {
			return nil, fmt.Errorf("checker: the profile of tenant %d: %w", req.TenantID, err)
		}
		req.Profile = p
	}
	return pw.w.Check(ctx, req)
}

func (pw *profiled) profile(ctx context.Context, tenant int64) (*Profile, error) {
	now := time.Now()
	pw.mu.Lock()
	c, ok := pw.m[tenant]
	pw.mu.Unlock()
	if ok && now.Sub(c.at) < pw.ttl {
		return c.p, nil
	}
	p, err := pw.src(ctx, tenant)
	if err != nil {
		return nil, err
	}
	pw.mu.Lock()
	if len(pw.m) > 10000 {
		pw.m = map[int64]cachedProfile{}
	}
	pw.m[tenant] = cachedProfile{p: p, at: now}
	pw.mu.Unlock()
	return p, nil
}

// Unwrap returns the wrapped Worker.
func (pw *profiled) Unwrap() Worker { return pw.w }

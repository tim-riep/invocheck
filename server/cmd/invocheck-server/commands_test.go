package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/store"
)

// cli runs the program with a configuration file whose data_dir is dir.
func cli(t *testing.T, dir, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	p := filepath.Join(dir, "server.yaml")
	if _, err := os.Stat(p); err != nil {
		os.WriteFile(p, []byte("data_dir: "+filepath.Join(dir, "data")+"\n"), 0o600)
	}
	var out, errb bytes.Buffer
	old := os.Stdin
	r, w, _ := os.Pipe()
	w.WriteString(stdin)
	w.Close()
	os.Stdin = r
	defer func() { os.Stdin = old; r.Close() }()
	code = run(append([]string{"-config", p}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

func TestCommandsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	mustOK := func(stdin string, args ...string) string {
		t.Helper()
		code, out, errs := cli(t, dir, stdin, args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs)
		}
		return out
	}
	out := mustOK("", "tenant", "create", "-name", "Acme GmbH", "acme")
	if !regexp.MustCompile(`tenant acme created \(id 1, API key prefix ick_[a-z0-9]{8}_\)`).MatchString(out) {
		t.Errorf("%q", out)
	}
	mustOK("", "tenant", "create", "beta")
	out = mustOK("", "tenant", "list")
	if !strings.Contains(out, "Acme GmbH") || !strings.Contains(out, "beta") {
		t.Errorf("%s", out)
	}
	mustOK("", "tenant", "disable", "beta")
	if out := mustOK("", "tenant", "list"); !regexp.MustCompile(`beta\s+beta\s+false`).MatchString(out) {
		t.Errorf("not disabled: %s", out)
	}
	mustOK("", "tenant", "enable", "beta")
	mustOK("", "tenant", "set-buffer-ttl", "beta", "48h")
	if out := mustOK("", "tenant", "list"); !regexp.MustCompile(`beta\s+beta\s+true\s+ick_[a-z0-9]{8}_\s+48h0m0s`).MatchString(out) {
		t.Errorf("buffer TTL not set: %s", out)
	}
	if code, _, _ := cli(t, dir, "", "tenant", "set-buffer-ttl", "beta", "soon"); code != 2 {
		t.Errorf("set-buffer-ttl with a bad duration: exit %d", code)
	}
	if code, _, _ := cli(t, dir, "", "tenant", "set-buffer-ttl", "beta", "30s"); code != 2 {
		t.Errorf("set-buffer-ttl below a minute: exit %d", code)
	}
	// Longer than buffer.max_ttl (30 days by default): refused, the
	// stored TTL stays.
	if code, _, errs := cli(t, dir, "", "tenant", "set-buffer-ttl", "beta", "721h"); code != 1 || !strings.Contains(errs, "cap of 720h0m0s") {
		t.Errorf("set-buffer-ttl over buffer.max_ttl: exit %d, %q", code, errs)
	}
	if out := mustOK("", "tenant", "list"); !regexp.MustCompile(`beta\s+beta\s+true\s+ick_[a-z0-9]{8}_\s+48h0m0s`).MatchString(out) {
		t.Errorf("buffer TTL changed by a refused command: %s", out)
	}
	mustOK("", "tenant", "set-buffer-ttl", "beta", "720h")
	mustOK("", "tenant", "set-buffer-ttl", "beta", "48h")

	// Callback secret: generated and printed alone, or from standard input.
	code, out, errs := cli(t, dir, "", "tenant", "set-callback-secret", "beta")
	if code != 0 || !regexp.MustCompile(`^[0-9A-Za-z]{43}\n$`).MatchString(out) || !strings.Contains(errs, "shown only now") {
		t.Errorf("set-callback-secret: exit %d, %q, %q", code, out, errs)
	}
	if code, _, _ := cli(t, dir, "too short\n", "tenant", "set-callback-secret", "-stdin", "beta"); code != 1 {
		t.Errorf("a short secret: exit %d", code)
	}
	mustOK(strings.Repeat("k", 40)+"\n", "tenant", "set-callback-secret", "-stdin", "beta")
	mustOK("", "tenant", "set-callback-secret", "-clear", "beta")
	if out := mustOK("", "tenant", "set-callback-hosts", "beta", "hooks.example.com, .corp.example"); !strings.Contains(out, "hooks.example.com, .corp.example") {
		t.Errorf("%q", out)
	}
	if code, _, _ := cli(t, dir, "", "tenant", "set-callback-hosts", "beta", "https://x"); code != 2 {
		t.Errorf("a URL as host: exit %d", code)
	}
	mustOK("", "tenant", "set-callback-hosts", "beta")

	// Limits: replaced as a whole; an option left out is no limit.
	if out := mustOK("", "tenant", "set-limits", "-concurrent", "2", "-max-upload", "5MiB", "-daily-quota", "100", "beta"); out != "tenant beta: 2 checks at once, uploads up to 5MiB, 100 checks a day\n" {
		t.Errorf("set-limits: %q", out)
	}
	for _, bad := range [][]string{{"-concurrent", "-1"}, {"-max-upload", "12"}, {"-max-upload", "big"}, {"-per-minute", "x"}} {
		if code, _, _ := cli(t, dir, "", append(append([]string{"tenant", "set-limits"}, bad...), "beta")...); code != 2 {
			t.Errorf("set-limits %v: exit %d", bad, code)
		}
	}
	if out := mustOK("", "tenant", "set-limits", "beta"); out != "tenant beta: no limits of its own (the defaults of tenant_limits apply)\n" {
		t.Errorf("set-limits without options: %q", out)
	}

	// Users: a generated password, and one from standard input.
	out = mustOK("", "admin", "create-admin", "root@example.com")
	m := regexp.MustCompile(`password: ([0-9A-Za-z]{20})`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no generated password: %q", out)
	}
	mustOK("a long password\n", "user", "create", "-role", "member", "-password-stdin", "acme", "bob@example.com")
	// The address is stored as the login looks it up; one the panels
	// refuse, which could never log in, is refused here too (AA1).
	if out := mustOK("", "user", "create", "acme", "  Carol@Example.COM "); !strings.HasPrefix(out, "user carol@example.com created") {
		t.Errorf("user create with spaces and capitals: %q", out)
	}
	for _, bad := range []string{"no-at-sign", strings.Repeat("a", 250) + "@example.com"} {
		if code, _, errs := cli(t, dir, "", "user", "create", "acme", bad); code != 1 || !strings.Contains(errs, "not an e-mail address") {
			t.Errorf("user create %.20q: exit %d, %q", bad, code, errs)
		}
	}

	// A second factor lost with its recovery codes is reset here.
	if out := mustOK("", "user", "reset-2fa", "acme", "Bob@example.com"); !strings.HasPrefix(out, "two-factor login of bob@example.com (tenant acme) reset") {
		t.Errorf("user reset-2fa: %q", out)
	}
	mustOK("", "user", "reset-2fa", "-", "root@example.com")
	if code, _, errs := cli(t, dir, "", "user", "reset-2fa", "acme", "nobody@example.com"); code != 1 || !strings.Contains(errs, "has no user") {
		t.Errorf("user reset-2fa of nobody: exit %d, %q", code, errs)
	}

	key := strings.TrimSpace(mustOK("", "apikey", "create", "-name", "ci", "-expires", "720h", "acme"))
	if _, ok := auth.ParseAPIKey(key); !ok {
		t.Fatalf("key %q", key)
	}
	out = mustOK("", "apikey", "list", "acme")
	if !strings.Contains(out, "ci") || !strings.Contains(out, key[len(key)-4:]) || strings.Contains(out, key) {
		t.Errorf("list: %s", out)
	}
	mustOK("", "apikey", "revoke", "acme", "1")

	// The database holds what the commands said.
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(dir, "data", "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	adm, err := db.UserByEmail(ctx, store.Platform, "root@example.com")
	if err != nil || adm.Role != store.RoleAdmin {
		t.Fatalf("%+v %v", adm, err)
	}
	if ok, _, _ := auth.VerifyPassword(m[1], adm.PasswordHash, auth.DefaultParams); !ok {
		t.Error("generated password does not verify")
	}
	acme, _ := db.TenantBySlug(ctx, "acme")
	bob, err := db.UserByEmail(ctx, acme.ID, "bob@example.com")
	if err != nil || bob.Role != store.RoleMember {
		t.Fatalf("%+v %v", bob, err)
	}
	if ok, _, _ := auth.VerifyPassword("a long password", bob.PasswordHash, auth.DefaultParams); !ok {
		t.Error("stdin password does not verify")
	}
	k, err := db.APIKeyByHash(ctx, acme.ID, auth.HashAPIKey(key))
	if err != nil || k.RevokedAt == nil || k.ExpiresAt == nil || k.Name != "ci" {
		t.Errorf("%+v %v", k, err)
	}
}

func TestCommandErrors(t *testing.T) {
	dir := t.TempDir()
	cli(t, dir, "", "tenant", "create", "acme")
	for _, tc := range []struct {
		code  int
		want  string
		stdin string
		args  []string
	}{
		{2, "unknown command", "", []string{"tenant", "remove", "acme"}},
		{2, "-confirm acme", "", []string{"tenant", "delete", "acme"}},
		{2, "missing subcommand", "", []string{"tenant"}},
		{2, "want SLUG", "", []string{"tenant", "create"}},
		{1, "reserved", "", []string{"tenant", "create", "admin"}},
		{1, "lower case", "", []string{"tenant", "create", "Acme"}},
		{1, "already exists", "", []string{"tenant", "create", "acme"}},
		{1, `no tenant "gamma"`, "", []string{"tenant", "disable", "gamma"}},
		{1, `no tenant "gamma"`, "", []string{"apikey", "create", "gamma"}},
		{2, "-role", "", []string{"user", "create", "-role", "admin", "acme", "x@example.com"}},
		{1, "12 characters", "short\n", []string{"user", "create", "-password-stdin", "acme", "x@example.com"}},
		{1, "not an e-mail", "", []string{"user", "create", "acme", "x"}},
		{1, "has no API key 7", "", []string{"apikey", "revoke", "acme", "7"}},
		{2, "not a number", "", []string{"apikey", "revoke", "acme", "x"}},
	} {
		code, _, errs := cli(t, dir, tc.stdin, tc.args...)
		if code != tc.code || !strings.Contains(errs, tc.want) {
			t.Errorf("%v: exit %d: %s", tc.args, code, errs)
		}
	}
	if code, out, _ := cli(t, dir, "", "help"); code != 0 || !strings.Contains(out, "apikey create") {
		t.Errorf("help: %d %s", code, out)
	}
}

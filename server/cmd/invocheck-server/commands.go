package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/store"
)

const commandsUsage = `
commands (they work on data_dir/main.db of the configuration):
  admin create-admin [-password-stdin] EMAIL
  tenant create [-name NAME] SLUG
  tenant disable SLUG | tenant enable SLUG | tenant list
  tenant set-buffer-ttl SLUG DURATION   (0: the configured buffer.ttl;
                    at most buffer.max_ttl or the tenant's cap)
  tenant set-callback-secret [-stdin | -clear] SLUG
  tenant set-callback-hosts SLUG [HOST,...]   (none: any public host)
  tenant set-limits [-concurrent N] [-per-minute N] [-max-upload SIZE]
                    [-daily-quota N] SLUG   (an option left out: the default
                    of tenant_limits, if configured, else no limit)
  user create [-role owner|member] [-password-stdin] SLUG EMAIL
  user reset-2fa SLUG|- EMAIL   (turns the user's two-factor login off and
                    ends its sessions; -: a platform administrator)
  apikey create [-name NAME] [-expires DURATION] SLUG
  apikey list SLUG
  apikey revoke SLUG ID
  tenant export SLUG FILE   (all data of the tenant as a ZIP file: rows,
                    buffer and archive; no secrets)
  tenant delete -confirm SLUG SLUG   (the tenant and all its data, in
                    the database, the buffer and every storage provider)
  audit list [-tenant SLUG|-] [-action ACTION] [-n N]
  db backup [-db main|measure|outbox] FILE   (a consistent copy of
                    main.db, or measure.db or outbox.db, while the server runs)
  db restore [-yes] FILE   (replaces main.db by a backup; stop the server
                    first; the old one is kept beside it)
  db copy [-db main|measure] [-from FILE]   (copies a stopped single
                    node's main.db, or measure.db, into the empty
                    PostgreSQL of database.dsn, or measurement.database.dsn;
                    checked by row counts)
  retention reconcile [-grace DURATION]   (records the archives the
                    storage providers hold without a record, as after a
                    restore; deletes a second copy of an archived job;
                    -grace: how old they must be, 10m; less only while
                    the server is stopped)
  retention encrypt   (seals the archives written before encryption at
                    rest was turned on; can run while the server runs)
  keys generate   (prints a new random master key)
  keys status   (master keys, the data keys they wrap, encrypted archives)
  keys rotate [-data-keys]   (rewraps every data key with the active
                    master key; -data-keys: new data keys for new archives)
  notify test ADDRESS   (sends a test mail by the SMTP server of notify)
  notify pending   (each tenant's current events of the notifications,
                    sent or not yet, and their recipients)
  loadtest [-url URL -key KEY] [-c N] [-n N] [-async SHARE] ...
                    (concurrent checks and their latencies; without -url
                    against a server in this process: loadtest -h)

Without -password-stdin a random password is generated and printed once.
An API key is printed once and only its hash is stored. A generated
callback secret is printed once.
`

// openDB opens the main database: main.db in the data directory
// (creating the directory), or PostgreSQL with database.driver postgres.
func openDB(ctx context.Context, cfg config.Config) (*store.DB, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	if cfg.Database.Driver == config.DatabasePostgres {
		dsn, err := config.Secret(cfg.Database.DSN, cfg.Database.DSNFile)
		if err != nil {
			return nil, fmt.Errorf("database.dsn: %w", err)
		}
		return store.OpenPostgres(ctx, dsn)
	}
	return store.Open(ctx, filepath.Join(cfg.DataDir, "main.db"))
}

// backupOfOther reports whether the arguments of db backup name another
// database than main.db with -db.
func backupOfOther(args []string) bool {
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	which := fs.String("db", "main", "")
	if fs.Parse(args) != nil {
		return false
	}
	return *which == "measure" || *which == "outbox"
}

// usageError is a wrong command line: exit code 2.
type usageError string

func (e usageError) Error() string { return string(e) }

// command runs a subcommand and returns the exit code.
func command(cfg config.Config, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if args[0] == "help" {
		fmt.Fprint(stdout, strings.TrimPrefix(commandsUsage, "\n"))
		return 0
	}
	if args[0] == "loadtest" {
		return loadtestCmd(cfg, args[1:], stdout, stderr)
	}
	ctx := context.Background()
	if len(args) > 1 && args[0] == "db" && args[1] == "copy" {
		// The source is the SQLite file, the destination PostgreSQL.
		return exitCode(dbCopy(ctx, cfg, args[2:], stdout, stderr), stderr)
	}
	if len(args) > 1 && args[0] == "db" && args[1] == "restore" {
		// Without the database open: it is replaced.
		return exitCode(dbRestore(ctx, cfg, args[2:], stdout, stderr), stderr)
	}
	if len(args) > 1 && args[0] == "db" && args[1] == "backup" && backupOfOther(args[2:]) {
		// measure.db or outbox.db, on a measurement server or a worker:
		// without opening (and so creating) a main.db there.
		c := &cmd{cfg: &cfg, stdin: stdin, out: stdout, err: stderr}
		return exitCode(c.dbBackup(ctx, args[2:]), stderr)
	}
	db, err := openDB(ctx, cfg)
	if err != nil {
		fmt.Fprintln(stderr, "invocheck-server:", err)
		return 1
	}
	defer db.Close()
	c := &cmd{db: db, cfg: &cfg, maxTTL: cfg.Buffer.MaxTTL.D(), stdin: stdin, out: stdout, err: stderr}
	return exitCode(c.run(ctx, args), stderr)
}

// exitCode prints err and returns the exit code: 0, 1, or 2 for a wrong
// command line.
func exitCode(err error, stderr io.Writer) int {
	if err == nil {
		return 0
	}
	fmt.Fprintln(stderr, "invocheck-server:", err)
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprint(stderr, commandsUsage)
		return 2
	}
	return 1
}

type cmd struct {
	db  *store.DB
	cfg *config.Config
	// maxTTL is buffer.max_ttl: the longest buffer TTL a tenant may
	// have (0: no cap).
	maxTTL time.Duration
	stdin  io.Reader
	out    io.Writer
	err    io.Writer
}

func (c *cmd) run(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return usageError(fmt.Sprintf("%q: missing subcommand", strings.Join(args, " ")))
	}
	name, rest := args[0]+" "+args[1], args[2:]
	switch name {
	case "admin create-admin":
		return c.createUser(ctx, name, rest, true)
	case "tenant create":
		return c.tenantCreate(ctx, rest)
	case "tenant disable", "tenant enable":
		return c.tenantEnable(ctx, name, rest, args[1] == "enable")
	case "tenant list":
		return c.tenantList(ctx, rest)
	case "tenant set-buffer-ttl":
		return c.tenantBufferTTL(ctx, rest)
	case "tenant set-callback-secret":
		return c.tenantCallbackSecret(ctx, rest)
	case "tenant set-callback-hosts":
		return c.tenantCallbackHosts(ctx, rest)
	case "tenant set-limits":
		return c.tenantLimits(ctx, rest)
	case "user create":
		return c.createUser(ctx, name, rest, false)
	case "user reset-2fa":
		return c.userReset2FA(ctx, rest)
	case "apikey create":
		return c.keyCreate(ctx, rest)
	case "apikey list":
		return c.keyList(ctx, rest)
	case "apikey revoke":
		return c.keyRevoke(ctx, rest)
	case "tenant export":
		return c.tenantExport(ctx, rest)
	case "tenant delete":
		return c.tenantDelete(ctx, rest)
	case "audit list":
		return c.auditList(ctx, rest)
	case "db backup":
		return c.dbBackup(ctx, rest)
	case "retention reconcile":
		return c.retentionReconcile(ctx, rest)
	case "retention encrypt":
		return c.retentionEncrypt(ctx, rest)
	case "keys generate":
		return c.keysGenerate(ctx, rest)
	case "keys status":
		return c.keysStatus(ctx, rest)
	case "keys rotate":
		return c.keysRotate(ctx, rest)
	case "notify test":
		return c.notifyTest(ctx, rest)
	case "notify pending":
		return c.notifyPending(ctx, rest)
	}
	return usageError(fmt.Sprintf("unknown command %q", name))
}

func (c *cmd) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(c.err)
	return fs
}

func parse(fs *flag.FlagSet, args []string, nargs int, names string) ([]string, error) {
	if err := fs.Parse(args); err != nil {
		return nil, usageError(fs.Name() + ": " + err.Error())
	}
	if fs.NArg() != nargs {
		return nil, usageError(fmt.Sprintf("%s: want %s", fs.Name(), names))
	}
	return fs.Args(), nil
}

func (c *cmd) tenant(ctx context.Context, slug string) (*store.Tenant, error) {
	t, err := c.db.TenantBySlug(ctx, slug)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no tenant %q", slug)
	}
	return t, err
}

func (c *cmd) tenantCreate(ctx context.Context, args []string) error {
	fs := c.flags("tenant create")
	name := fs.String("name", "", "display name (default: the slug)")
	a, err := parse(fs, args, 1, "SLUG")
	if err != nil {
		return err
	}
	if err := config.ValidSlug(a[0]); err != nil {
		return err
	}
	t, err := c.db.CreateTenant(ctx, a[0], *name)
	if err != nil {
		return err
	}
	c.audit(ctx, t.ID, store.AuditTenantCreate, t.Slug, "")
	fmt.Fprintf(c.out, "tenant %s created (id %d, API key prefix ick_%s_)\n", t.Slug, t.ID, t.KeyPrefix)
	return nil
}

func (c *cmd) tenantEnable(ctx context.Context, name string, args []string, enable bool) error {
	a, err := parse(c.flags(name), args, 1, "SLUG")
	if err != nil {
		return err
	}
	t, err := c.tenant(ctx, a[0])
	if err != nil {
		return err
	}
	if err := c.db.SetTenantEnabled(ctx, t.ID, enable); err != nil {
		return err
	}
	c.audit(ctx, t.ID, store.AuditTenantChange, t.Slug, strings.TrimPrefix(name, "tenant "))
	fmt.Fprintf(c.out, "tenant %s %sd\n", t.Slug, strings.TrimPrefix(name, "tenant "))
	return nil
}

func (c *cmd) tenantBufferTTL(ctx context.Context, args []string) error {
	a, err := parse(c.flags("tenant set-buffer-ttl"), args, 2, "SLUG DURATION")
	if err != nil {
		return err
	}
	d, err := time.ParseDuration(a[1])
	// At least a minute, as the panel asks: a shorter TTL ends a job
	// before an asynchronous client can fetch it.
	if err != nil || d < 0 || (d > 0 && d < time.Minute) {
		return usageError(fmt.Sprintf("tenant set-buffer-ttl: %q is no duration like 48h (0 or at least 1m)", a[1]))
	}
	t, err := c.tenant(ctx, a[0])
	if err != nil {
		return err
	}
	// The cap the panel applies (buffer.max_ttl, or the tenant's own cap
	// set by an administrator if lower): the jobs would cut a longer TTL
	// down to it, so the command refuses it instead of storing a value
	// that does not apply.
	m := c.maxTTL
	if t.Settings.BufferTTLMax > 0 && (m <= 0 || t.Settings.BufferTTLMax < m) {
		m = t.Settings.BufferTTLMax
	}
	if m > 0 && d > m {
		return fmt.Errorf("tenant set-buffer-ttl: %s is longer than the tenant's cap of %s (buffer.max_ttl or the administrator's cap)", d, m)
	}
	if err := c.db.SetTenantBufferTTL(ctx, t.ID, d); err != nil {
		return err
	}
	c.audit(ctx, t.ID, store.AuditSettings, t.Slug, "buffer_ttl="+d.String())
	if d == 0 {
		fmt.Fprintf(c.out, "tenant %s uses the configured buffer TTL\n", t.Slug)
	} else {
		fmt.Fprintf(c.out, "tenant %s keeps jobs for %s\n", t.Slug, d)
	}
	return nil
}

// tenantCallbackSecret generates (or reads, or clears) the tenant's
// callback secret; a generated one is printed once, alone on standard
// output.
func (c *cmd) tenantCallbackSecret(ctx context.Context, args []string) error {
	fs := c.flags("tenant set-callback-secret")
	stdin := fs.Bool("stdin", false, "read the secret from the first line of standard input")
	clear := fs.Bool("clear", false, "remove the secret (callback jobs are refused then)")
	a, err := parse(fs, args, 1, "SLUG")
	if err != nil {
		return err
	}
	if *stdin && *clear {
		return usageError("tenant set-callback-secret: -stdin or -clear, not both")
	}
	t, err := c.tenant(ctx, a[0])
	if err != nil {
		return err
	}
	secret := ""
	switch {
	case *clear:
	case *stdin:
		line, err := bufio.NewReader(c.stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if secret = strings.TrimRight(line, "\r\n"); len(secret) < 32 {
			return errors.New("the callback secret must have at least 32 characters")
		}
	default:
		secret = store.RandomString(43, store.Base62) // about 256 bits
	}
	if err := c.db.SetTenantCallbackSecret(ctx, t.ID, secret); err != nil {
		return err
	}
	detail := "replaced"
	if secret == "" {
		detail = "cleared"
	}
	c.audit(ctx, t.ID, store.AuditCallbackSecret, t.Slug, detail)
	switch {
	case *clear:
		fmt.Fprintf(c.out, "tenant %s has no callback secret now\n", t.Slug)
	case *stdin:
		fmt.Fprintf(c.out, "tenant %s has a new callback secret\n", t.Slug)
	default:
		fmt.Fprintln(c.out, secret)
		fmt.Fprintf(c.err, "tenant %s has a new callback secret; it is shown only now\n", t.Slug)
	}
	return nil
}

// tenantCallbackHosts sets the hosts the tenant's callback URLs may name.
func (c *cmd) tenantCallbackHosts(ctx context.Context, args []string) error {
	fs := c.flags("tenant set-callback-hosts")
	if err := fs.Parse(args); err != nil {
		return usageError(fs.Name() + ": " + err.Error())
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		return usageError("tenant set-callback-hosts: want SLUG [HOST,...]")
	}
	t, err := c.tenant(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	var hosts []string
	for _, h := range strings.Split(fs.Arg(1), ",") {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "" {
			continue
		}
		if strings.ContainsAny(h, "/:@ ") {
			return usageError(fmt.Sprintf("tenant set-callback-hosts: %q is not a host name (use example.com or .example.com)", h))
		}
		hosts = append(hosts, h)
	}
	if err := c.db.SetTenantCallbackHosts(ctx, t.ID, hosts); err != nil {
		return err
	}
	c.audit(ctx, t.ID, store.AuditSettings, t.Slug, "callback_hosts="+strings.Join(hosts, ","))
	if len(hosts) == 0 {
		fmt.Fprintf(c.out, "tenant %s may call back any public host\n", t.Slug)
	} else {
		fmt.Fprintf(c.out, "tenant %s may call back %s\n", t.Slug, strings.Join(hosts, ", "))
	}
	return nil
}

// tenantLimits replaces the tenant's limits; a running server applies
// them within limits.CacheFor.
func (c *cmd) tenantLimits(ctx context.Context, args []string) error {
	fs := c.flags("tenant set-limits")
	var l store.Limits
	var upload config.Size
	fs.IntVar(&l.Concurrent, "concurrent", 0, "most checks at once")
	fs.IntVar(&l.PerMinute, "per-minute", 0, "most API requests a minute")
	fs.Func("max-upload", "largest upload, e.g. 10MiB", func(v string) error { return upload.UnmarshalText([]byte(v)) })
	fs.IntVar(&l.DailyQuota, "daily-quota", 0, "most checks a day (UTC)")
	rest, err := parse(fs, args, 1, "SLUG")
	if err != nil {
		return err
	}
	l.MaxUpload = int64(upload)
	switch {
	case l.Concurrent < 0 || l.Concurrent > 10000:
		return usageError("tenant set-limits: -concurrent: a number from 0 to 10000")
	case l.PerMinute < 0 || l.PerMinute > 1000000:
		return usageError("tenant set-limits: -per-minute: a number from 0 to 1000000")
	case l.DailyQuota < 0 || l.DailyQuota > 1000000000:
		return usageError("tenant set-limits: -daily-quota: a number from 0 to 1000000000")
	case l.MaxUpload != 0 && l.MaxUpload < 1024:
		return usageError("tenant set-limits: -max-upload: at least 1KiB")
	}
	t, err := c.tenant(ctx, rest[0])
	if err != nil {
		return err
	}
	if err := c.db.SetTenantLimits(ctx, t.ID, l); err != nil {
		return err
	}
	c.audit(ctx, t.ID, store.AuditTenantChange, t.Slug, "limits: "+limitsText(l))
	fmt.Fprintf(c.out, "tenant %s: %s\n", t.Slug, limitsText(l))
	return nil
}

// limitsText describes the limits in one line.
func limitsText(l store.Limits) string {
	if l == (store.Limits{}) {
		return "no limits of its own (the defaults of tenant_limits apply)"
	}
	var parts []string
	if l.Concurrent > 0 {
		parts = append(parts, fmt.Sprintf("%d checks at once", l.Concurrent))
	}
	if l.PerMinute > 0 {
		parts = append(parts, fmt.Sprintf("%d requests a minute", l.PerMinute))
	}
	if l.MaxUpload > 0 {
		parts = append(parts, "uploads up to "+config.Size(l.MaxUpload).String())
	}
	if l.DailyQuota > 0 {
		parts = append(parts, fmt.Sprintf("%d checks a day", l.DailyQuota))
	}
	return strings.Join(parts, ", ")
}

func (c *cmd) tenantList(ctx context.Context, args []string) error {
	if _, err := parse(c.flags("tenant list"), args, 0, "no arguments"); err != nil {
		return err
	}
	ts, err := c.db.Tenants(ctx)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSLUG\tNAME\tENABLED\tKEY PREFIX\tBUFFER TTL\tCREATED")
	for _, t := range ts {
		ttl := "default"
		if t.Settings.BufferTTL > 0 {
			ttl = t.Settings.BufferTTL.String()
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%t\tick_%s_\t%s\t%s\n", t.ID, t.Slug, shown(t.Name), t.Enabled, t.KeyPrefix, ttl, t.CreatedAt.Format(time.RFC3339))
	}
	return tw.Flush()
}

// shown is s for a row of a listing on the terminal, its control
// characters as '?': a name a tenant's owner chose (an API key's) went to
// the administrator's terminal as it was, so an escape sequence in it
// could set the terminal's title or clear the screen, and a tab or a line
// break forged columns or rows of the listing (review BM3).
func shown(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}

// createUser is "user create" and, with admin, "admin create-admin".
func (c *cmd) createUser(ctx context.Context, name string, args []string, admin bool) error {
	fs := c.flags(name)
	stdin := fs.Bool("password-stdin", false, "read the password from the first line of standard input")
	role := store.RoleAdmin
	nargs, names := 1, "EMAIL"
	if !admin {
		fs.StringVar(&role, "role", store.RoleOwner, "owner or member")
		nargs, names = 2, "SLUG EMAIL"
	}
	a, err := parse(fs, args, nargs, names)
	if err != nil {
		return err
	}
	// The address as it is stored: one the panels would refuse (no @,
	// longer than store.MaxEmail) could never log in.
	tenantID, email := store.Platform, store.NormalizeEmail(a[len(a)-1])
	if !admin {
		if role != store.RoleOwner && role != store.RoleMember {
			return usageError(fmt.Sprintf("-role %q: use owner or member", role))
		}
		t, err := c.tenant(ctx, a[0])
		if err != nil {
			return err
		}
		tenantID = t.ID
	}
	if !store.ValidEmail(email) {
		return fmt.Errorf("%q is not an e-mail address of at most %d bytes", email, store.MaxEmail)
	}
	password, generated := "", false
	if *stdin {
		line, err := bufio.NewReader(c.stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		password = strings.TrimRight(line, "\r\n")
		if len(password) < 12 {
			return errors.New("the password must have at least 12 characters")
		}
	} else {
		password, generated = store.RandomString(20, store.Base62), true
	}
	u, err := c.db.CreateUser(ctx, tenantID, email, auth.HashPassword(password, auth.DefaultParams), role)
	if err != nil {
		return err
	}
	c.audit(ctx, tenantID, store.AuditUserCreate, u.Email, "role="+u.Role)
	fmt.Fprintf(c.out, "user %s created (id %d, role %s)\n", u.Email, u.ID, u.Role)
	if generated {
		fmt.Fprintf(c.out, "password: %s\n", password)
	}
	return nil
}

func (c *cmd) keyCreate(ctx context.Context, args []string) error {
	fs := c.flags("apikey create")
	name := fs.String("name", "", "what the key is for")
	expires := fs.Duration("expires", 0, "lifetime, e.g. 8760h (default: does not expire)")
	a, err := parse(fs, args, 1, "SLUG")
	if err != nil {
		return err
	}
	if *expires < 0 {
		return usageError("-expires must not be negative")
	}
	t, err := c.tenant(ctx, a[0])
	if err != nil {
		return err
	}
	var exp *time.Time
	if *expires > 0 {
		e := time.Now().Add(*expires)
		exp = &e
	}
	key, hash, hint := auth.NewAPIKey(t.KeyPrefix)
	k, err := c.db.CreateAPIKey(ctx, t.ID, *name, hash, hint, exp)
	if err != nil {
		return err
	}
	c.audit(ctx, t.ID, store.AuditAPIKeyCreate, *name, fmt.Sprintf("id=%d hint=%s", k.ID, hint))
	fmt.Fprintf(c.err, "API key %d of tenant %s created; it is shown only now:\n", k.ID, t.Slug)
	fmt.Fprintln(c.out, key)
	return nil
}

func (c *cmd) keyList(ctx context.Context, args []string) error {
	a, err := parse(c.flags("apikey list"), args, 1, "SLUG")
	if err != nil {
		return err
	}
	t, err := c.tenant(ctx, a[0])
	if err != nil {
		return err
	}
	ks, err := c.db.APIKeys(ctx, t.ID)
	if err != nil {
		return err
	}
	tf := func(p *time.Time) string {
		if p == nil {
			return "-"
		}
		return p.Format(time.RFC3339)
	}
	tw := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tKEY\tCREATED\tLAST USED\tEXPIRES\tREVOKED")
	for _, k := range ks {
		fmt.Fprintf(tw, "%d\t%s\tick_%s_...%s\t%s\t%s\t%s\t%s\n", k.ID, shown(k.Name), t.KeyPrefix, k.Hint, k.CreatedAt.Format(time.RFC3339), tf(k.LastUsedAt), tf(k.ExpiresAt), tf(k.RevokedAt))
	}
	return tw.Flush()
}

// userReset2FA is "user reset-2fa": for a user who lost the device of its
// second factor and its recovery codes (an administrator's: "-").
func (c *cmd) userReset2FA(ctx context.Context, args []string) error {
	a, err := parse(c.flags("user reset-2fa"), args, 2, "SLUG|- EMAIL")
	if err != nil {
		return err
	}
	tenantID, where := store.Platform, "the platform"
	if a[0] != "-" {
		t, err := c.tenant(ctx, a[0])
		if err != nil {
			return err
		}
		tenantID, where = t.ID, "tenant "+t.Slug
	}
	u, err := c.db.UserByEmail(ctx, tenantID, a[1])
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("%s has no user %s", where, store.NormalizeEmail(a[1]))
	} else if err != nil {
		return err
	}
	if err := c.db.ResetTOTP(ctx, tenantID, u.ID); err != nil {
		return err
	}
	c.audit(ctx, tenantID, store.AuditUserChange, u.Email, "two-factor reset")
	fmt.Fprintf(c.out, "two-factor login of %s (%s) reset; its sessions have ended\n", u.Email, where)
	return nil
}

func (c *cmd) keyRevoke(ctx context.Context, args []string) error {
	a, err := parse(c.flags("apikey revoke"), args, 2, "SLUG ID")
	if err != nil {
		return err
	}
	t, err := c.tenant(ctx, a[0])
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(a[1], 10, 64)
	if err != nil {
		return usageError(fmt.Sprintf("key id %q is not a number", a[1]))
	}
	if err := c.db.RevokeAPIKey(ctx, t.ID, id); errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("tenant %s has no API key %d", t.Slug, id)
	} else if err != nil {
		return err
	}
	c.audit(ctx, t.ID, store.AuditAPIKeyRevoke, "", fmt.Sprintf("id=%d", id))
	fmt.Fprintf(c.out, "API key %d of tenant %s revoked\n", id, t.Slug)
	return nil
}

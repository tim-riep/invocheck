// Package config loads the configuration of the invocheck server: defaults,
// then a YAML file, then environment variables INVOCHECK_<PATH>, where PATH
// is the key path in upper case joined by "_" (http.listen is
// INVOCHECK_HTTP_LISTEN). String values in the file may refer to
// environment variables as ${NAME}.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Roles a process can take.
const (
	RoleAllInOne    = "all-in-one"
	RoleGateway     = "gateway"
	RoleWorker      = "worker"
	RoleMeasurement = "measurement"
)

// Config is the whole configuration.
type Config struct {
	// Role of the process: all-in-one, gateway, worker or measurement.
	Role string `yaml:"role"`
	// DataDir holds the databases (main.db) and, later, buffers.
	DataDir string  `yaml:"data_dir"`
	HTTP    HTTP    `yaml:"http"`
	Tenancy Tenancy `yaml:"tenancy"`
	Jobs    Jobs    `yaml:"jobs"`
	// TenantLimits are the limits of a tenant that has none of its own
	// (set in the admin panel); 0 is no limit.
	TenantLimits TenantLimits `yaml:"tenant_limits"`
	Buffer       Buffer       `yaml:"buffer"`
	Callback     Callback     `yaml:"callback"`
	// Workers configures the gateway's worker pool and the worker role.
	Workers Workers `yaml:"workers"`
	// Measurement configures the counting of checks.
	Measurement Measurement `yaml:"measurement"`
	// Blob configures the storage providers of the archive (retention).
	Blob Blob `yaml:"blob"`
	OIDC OIDC `yaml:"oidc"`
	// Mail configures the e-mail ingestion of the tenants.
	Mail Mail `yaml:"mail"`
	// Notify configures the e-mail notifications of the tenants.
	Notify Notify `yaml:"notify"`
	Log    Log    `yaml:"log"`
	// Metrics configures the Prometheus metrics of the process.
	Metrics Metrics `yaml:"metrics"`
	Audit   Audit   `yaml:"audit"`
	// Database selects the main database: SQLite in data_dir (the
	// default) or PostgreSQL.
	Database Database `yaml:"database"`
}

// Database drivers of the main database.
const (
	DatabaseSQLite   = "sqlite"
	DatabasePostgres = "postgres"
)

// Database configures the main database (tenants, users, sessions, keys,
// jobs, archives, audit) or, as measurement.database, the measurement
// database. The outbox stays an SQLite file in data_dir.
type Database struct {
	// Driver is "sqlite" (data_dir/main.db, the default) or "postgres".
	Driver string `yaml:"driver"`
	// DSN (or DSNFile) is the PostgreSQL connection string, a
	// postgres:// URL or key=value pairs; it may hold the password.
	DSN     string `yaml:"dsn,omitempty" secret:"true"`
	DSNFile string `yaml:"dsn_file,omitempty"`
}

// Audit configures the audit log of the panels (logins, changes to
// users, keys and settings).
type Audit struct {
	// Retention is how long an entry is kept (0: for ever).
	Retention Duration `yaml:"retention"`
}

// Metrics configures the metrics endpoint: GET /metrics in the Prometheus
// text format on a listener of its own, apart from the API.
type Metrics struct {
	// Listen is the address of the metrics listener (":9100"); empty
	// turns the metrics off.
	Listen string `yaml:"listen"`
	// Token, if set, is required as Authorization: Bearer {token}; at
	// least 16 characters. Without one, keep the listener on an internal
	// network.
	Token     string `yaml:"token" secret:"true"`
	TokenFile string `yaml:"token_file"`
	// MaxTenants is how many tenants get a label value of their own in
	// the request metrics; the others share "_other" (0: none).
	MaxTenants int `yaml:"max_tenants"`
}

// Blob configures the storage providers.
type Blob struct {
	// Default names the provider of a tenant without one.
	Default string `yaml:"default"`
	// Providers by name. Without any, there is one provider "default"
	// of type fs in data_dir/archive.
	Providers map[string]BlobProvider `yaml:"providers"`
	// Encryption seals the archive's objects at rest; off without master
	// keys.
	Encryption BlobEncryption `yaml:"encryption"`
}

// BlobEncryption configures the encryption at rest of the archive: each
// tenant's objects are sealed with its data key, which the database keeps
// wrapped by a master key from here.
type BlobEncryption struct {
	// Active names the master key that wraps new data keys and those
	// rewrapped by "keys rotate"; required with master keys.
	Active string `yaml:"active,omitempty"`
	// MasterKeys by id; the others than the active one only unwrap.
	MasterKeys map[string]MasterKey `yaml:"master_keys,omitempty"`
}

// MasterKey is a master key: 32 bytes in base64 (or 64 hex digits),
// inline (or as a ${NAME} reference) or in a file (Docker secrets).
type MasterKey struct {
	Key     string `yaml:"key,omitempty" secret:"true"`
	KeyFile string `yaml:"key_file,omitempty"`
}

// On reports whether the archive is encrypted.
func (e BlobEncryption) On() bool { return len(e.MasterKeys) > 0 }

// BlobProvider is one storage provider. Which fields apply depends on the
// type; every credential can be given inline (or as a ${NAME} reference)
// or as a *_file key naming a file that holds it (Docker secrets).
type BlobProvider struct {
	// Type is fs, sftp or s3.
	Type string `yaml:"type"`
	// Root is the directory of an fs provider (default
	// data_dir/archive) or the remote directory of an sftp provider
	// (default: the login directory).
	Root string `yaml:"root,omitempty"`

	// Host is the sftp server, host:port (port 22 if missing).
	Host string `yaml:"host,omitempty"`
	// User is the sftp login.
	User string `yaml:"user,omitempty"`
	// Password and PasswordFile: sftp password authentication.
	Password     string `yaml:"password,omitempty" secret:"true"`
	PasswordFile string `yaml:"password_file,omitempty"`
	// Key and KeyFile: the sftp private key (PEM or OpenSSH format,
	// unencrypted), used before the password if both are set.
	Key     string `yaml:"key,omitempty" secret:"true"`
	KeyFile string `yaml:"key_file,omitempty"`
	// HostKey pins the sftp server's host key: its public key as in
	// authorized_keys ("ssh-ed25519 AAAA...") or its SHA256 fingerprint
	// ("SHA256:..."). Required; any other key is refused.
	HostKey string `yaml:"host_key,omitempty"`
	// Timeout of the sftp connection (default 15s); for s3 the longest
	// a connection may make no progress (default 1m).
	Timeout Duration `yaml:"timeout,omitempty"`

	// Endpoint is the s3 host[:port], without a scheme.
	Endpoint string `yaml:"endpoint,omitempty"`
	// Region of the s3 bucket (default: asked from the server).
	Region string `yaml:"region,omitempty"`
	// Bucket is the s3 bucket; it must exist.
	Bucket string `yaml:"bucket,omitempty"`
	// Prefix is put in front of every s3 object key ("invocheck/").
	Prefix string `yaml:"prefix,omitempty"`
	// AccessKey and SecretKey (or their files) are the s3 credentials.
	AccessKey     string `yaml:"access_key,omitempty" secret:"true"`
	AccessKeyFile string `yaml:"access_key_file,omitempty"`
	SecretKey     string `yaml:"secret_key,omitempty" secret:"true"`
	SecretKeyFile string `yaml:"secret_key_file,omitempty"`
	// PathStyle addresses the bucket in the path (MinIO) rather than
	// as a subdomain.
	PathStyle bool `yaml:"path_style,omitempty"`
	// Secure uses HTTPS (default true).
	Secure *bool `yaml:"secure,omitempty"`
}

// Secret returns the inline value or, if file is set, the trimmed content
// of the file. Both set is an error.
func Secret(inline, file string) (string, error) {
	if file == "" {
		return inline, nil
	}
	if inline != "" {
		return "", errors.New("both the value and its _file are set")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// DefaultBlobProvider is the name of the provider used when blob.providers
// is empty.
const DefaultBlobProvider = "default"

// Measurement configures where the events of the checks go and the
// measurement role.
type Measurement struct {
	// URL is the measurement server's base URL; empty keeps the
	// measurement database (data_dir/measure.db) in this process.
	URL string `yaml:"url"`
	// SharedSecret is the bearer secret of the measurement API: required
	// by the measurement role and to talk to a measurement server.
	SharedSecret string `yaml:"shared_secret" secret:"true"`
	// Listen is the address of the measurement role.
	Listen string `yaml:"listen"`
	// BatchSize closes a batch of the outbox (data_dir/outbox.db) at this
	// many events, BatchInterval this long after its first event.
	BatchSize     int      `yaml:"batch_size"`
	BatchInterval Duration `yaml:"batch_interval"`
	// MaxAge drops an undelivered batch older than this, with a warning.
	MaxAge Duration `yaml:"max_age"`
	// MaxEvents caps the outbox; beyond, the oldest batches are dropped.
	MaxEvents int `yaml:"max_events"`
	// KeepEvents is how long the measurement database keeps the event of
	// each check and each batch id; the daily statistics and the distinct
	// documents are kept for good. 0 keeps the events for good too. It
	// must exceed max_age by a day, so a resent batch is still known.
	KeepEvents Duration `yaml:"keep_events"`
	// Database is the measurement database of the measurement role and
	// of a process without measurement.url: SQLite (data_dir/measure.db,
	// the default) or PostgreSQL, which several measurement servers may
	// share behind a balancer (HA milestone H7). Give it a database (or a
	// search_path) of its own, apart from the main database.
	Database Database `yaml:"database"`
}

// HTTP configures the public listener.
type HTTP struct {
	Listen            string   `yaml:"listen"`
	ReadHeaderTimeout Duration `yaml:"read_header_timeout"`
	ReadTimeout       Duration `yaml:"read_timeout"`
	WriteTimeout      Duration `yaml:"write_timeout"`
	IdleTimeout       Duration `yaml:"idle_timeout"`
	ShutdownTimeout   Duration `yaml:"shutdown_timeout"`
	// MaxBody is the largest request body, and the MaxInputSize of the
	// library.
	MaxBody Size `yaml:"max_body"`
	// MaxNodes is the most nodes (elements, attributes, texts) of an
	// invoice, the MaxNodes of the library; 0 is the library's default
	// (4,000,000), negative no limit. A check
	// holds its input as a tree of some hundred bytes per node, so this
	// bounds the memory of one check, which max_body does not: 64 MiB of
	// empty elements are 16 million nodes.
	MaxNodes    int      `yaml:"max_nodes"`
	SyncTimeout Duration `yaml:"sync_timeout"`
	// TrustProxy lists the networks (CIDRs) of reverse proxies whose
	// X-Forwarded-Host (tenant resolution) and X-Forwarded-For (the
	// client address of the login limits and sessions) are believed.
	TrustProxy []string `yaml:"trust_proxy"`
	// InsecureCookies drops Secure and the __Host- prefix of the panel's
	// cookies, for development over plain HTTP; the log warns on start.
	InsecureCookies bool `yaml:"insecure_cookies"`
	// PublicURL is the scheme, host and port the server is reached at
	// from browsers (https://invocheck.example.com), used for the OIDC
	// redirect URI. In subdomain mode only its scheme and port are used.
	// Empty: taken from the request (https unless insecure_cookies).
	PublicURL string `yaml:"public_url"`
	// RatePerKey is the most API requests per minute of one API key, with
	// a burst of as many at once; beyond it the API answers 429. 0 is
	// off.
	RatePerKey int `yaml:"rate_per_key"`
	// MaxUploads is the most requests with a large body (an invoice) the
	// process serves at once; beyond, 503 "busy" at once. It bounds the
	// memory of the bodies to about MaxUploads times MaxBody. 0 is off.
	MaxUploads int `yaml:"max_uploads"`
}

// Tenancy configures how a request finds its tenant.
type Tenancy struct {
	// Addressing is "path" (/{slug}/...) or "subdomain" ({slug}.{base}).
	Addressing string `yaml:"addressing"`
	BaseDomain string `yaml:"base_domain"`
}

// TenantLimits are the default limits of the tenants (README "Tenant
// limits and fair scheduling"); a tenant's own limit replaces each.
type TenantLimits struct {
	Concurrent int  `yaml:"concurrent"`
	PerMinute  int  `yaml:"per_minute"`
	MaxUpload  Size `yaml:"max_upload"`
	DailyQuota int  `yaml:"daily_quota"`
}

// Jobs configures the checks.
type Jobs struct {
	// Workers is the number of checks that run at once in this process;
	// 0 is DefaultSlots.
	Workers int `yaml:"workers"`
	// Queue is the most asynchronous jobs that wait for a worker; a POST
	// beyond it is answered 429.
	Queue int `yaml:"queue"`
	// TenantQueue is the most of those jobs of one tenant (0: queue), so
	// one tenant cannot fill the queue for all; beyond it a POST is
	// answered 429 too.
	TenantQueue int `yaml:"tenant_queue"`
	// CheckTimeout bounds the check of one asynchronous job.
	CheckTimeout Duration `yaml:"check_timeout"`
	// MaxAttempts is how often a job is started before it fails; a job
	// that was running when the server stopped is started again, and a
	// job whose workers broke the connection waits for another one.
	MaxAttempts int `yaml:"max_attempts"`
	// NoWorkerWait is how long after its submission an asynchronous job
	// waits for a healthy worker (a gateway whose workers are all down)
	// before it fails; it is tried again every few seconds meanwhile. 0
	// fails it at once.
	NoWorkerWait Duration `yaml:"no_worker_wait"`
	// BatchMaxFiles is the most files of one batch (POST /batches); 0
	// turns batches off. A batch must also fit into the queue.
	BatchMaxFiles int `yaml:"batch_max_files"`
	// BatchMaxBytes is the most bytes of the files of one batch,
	// uncompressed; a ZIP itself is bounded by http.max_body.
	BatchMaxBytes Size `yaml:"batch_max_bytes"`
}

// Workers configures where the checks run: in this process (local) and on
// worker processes (remote), and the worker role.
type Workers struct {
	// Local runs a worker in this process next to the remote ones
	// (gateway); all-in-one always has one.
	Local bool `yaml:"local"`
	// Remote are the base URLs of the workers of a gateway
	// (http://worker1:8081).
	Remote []string `yaml:"remote"`
	// SharedSecret is the bearer secret between gateway and workers.
	SharedSecret string `yaml:"shared_secret" secret:"true"`
	// Listen is the address of the worker role.
	Listen string `yaml:"listen"`
	// Slots is the number of checks a worker runs at once; 0 is
	// DefaultSlots.
	Slots int `yaml:"slots"`
	// HealthInterval is how often the gateway polls each worker.
	HealthInterval Duration `yaml:"health_interval"`
	// Attempts is how many workers a check is tried on when a worker
	// cannot be reached.
	Attempts int `yaml:"attempts"`
	// CheckTimeout bounds one check on a remote worker; a check that
	// runs out of it is not retried.
	CheckTimeout Duration `yaml:"check_timeout"`
}

// Buffer configures how long jobs, their input and their reports are kept.
type Buffer struct {
	// TTL is the time a finished job is kept; a tenant may override it.
	TTL Duration `yaml:"ttl"`
	// Sweep is the interval of the expiry sweeper.
	Sweep Duration `yaml:"sweep"`
	// KeepExpired is how long the row of an expired job is kept after its
	// files are gone, so that a GET answers 410 instead of 404.
	KeepExpired Duration `yaml:"keep_expired"`
	// MaxTTL caps the buffer TTL a tenant may choose in its panel; an
	// administrator may set a lower cap per tenant.
	MaxTTL Duration `yaml:"max_ttl"`
	// Provider keeps the files of the jobs (HA milestone H3). Without a
	// type, they are in data_dir/buffer; several gateways share one
	// buffer in an s3 or sftp provider (or an fs provider on a shared
	// volume). It takes the fields of a blob provider and must be a place
	// of its own, apart from every provider of blob.providers. With
	// blob.encryption on, the files of a provider are sealed like the
	// archive's objects (those in data_dir/buffer stay in the clear, as
	// before).
	Provider BlobProvider `yaml:"provider"`
}

// Callback configures the delivery of callback jobs.
type Callback struct {
	// Schedule are the waits before the retries of a delivery: one
	// attempt at once, one after each wait, then the delivery has failed.
	Schedule []Duration `yaml:"schedule"`
	// Timeout bounds one attempt.
	Timeout Duration `yaml:"timeout"`
	// Concurrency is the most attempts at once.
	Concurrency int `yaml:"concurrency"`
	// AllowPrivate allows callback hosts with loopback, private,
	// link-local and other non-public addresses.
	AllowPrivate bool `yaml:"allow_private"`
	// AllowInsecure allows http callback URLs.
	AllowInsecure bool `yaml:"allow_insecure"`
	// AllowNetworks are networks (CIDRs) a callback may reach although
	// they are not public (a receiver in the internal network), without
	// allowing every private address as AllowPrivate does.
	AllowNetworks []string `yaml:"allow_networks"`
	// DenyNetworks are networks a callback never reaches, also with
	// AllowPrivate or AllowNetworks (the server's own public addresses).
	DenyNetworks []string `yaml:"deny_networks"`
}

// OIDC configures the requests to the tenants' OIDC providers.
type OIDC struct {
	// AllowPrivate allows providers on loopback, private, link-local and
	// other non-public addresses (an IdP in the internal network).
	AllowPrivate bool `yaml:"allow_private"`
	// AllowInsecure allows http issuers (development only).
	AllowInsecure bool `yaml:"allow_insecure"`
	// Timeout bounds one request to a provider.
	Timeout Duration `yaml:"timeout"`
}

// Mail configures the e-mail ingestion: tenants' IMAP mailboxes polled
// by the gateway (one under a lease on PostgreSQL), and the replies by
// SMTP.
type Mail struct {
	// Enabled offers the mail page in the tenant panel and runs the
	// poller.
	Enabled bool `yaml:"enabled"`
	// Tick is how often due mailboxes are looked for; MinInterval the
	// shortest poll interval a tenant may set; Timeout bounds a
	// connection.
	Tick        Duration `yaml:"tick"`
	MinInterval Duration `yaml:"min_interval"`
	Timeout     Duration `yaml:"timeout"`
	// MaxMessage is the largest mail taken (a larger one is moved and
	// answered as not checked), MaxFiles the most invoices of a mail,
	// MaxMails the most mails of one poll.
	MaxMessage Size `yaml:"max_message"`
	MaxFiles   int  `yaml:"max_files"`
	MaxMails   int  `yaml:"max_mails"`
	// AllowPrivate allows mail servers on loopback, private, link-local
	// and other non-public addresses; AllowNetworks such networks one by
	// one, DenyNetworks never (as callback.*).
	AllowPrivate  bool     `yaml:"allow_private"`
	AllowNetworks []string `yaml:"allow_networks"`
	DenyNetworks  []string `yaml:"deny_networks"`
	// AllowInsecure allows connections without TLS (development only).
	AllowInsecure bool `yaml:"allow_insecure"`
	// OAuth are the operator's OAuth2 applications by provider
	// (microsoft, google): a tenant owner connects a mailbox of the
	// provider in the panel by signing in there. The redirect URI to
	// register is the shared entry point's /mail/oauth.
	OAuth map[string]MailOAuth `yaml:"oauth,omitempty"`
}

// MailOAuth is the operator's OAuth2 application at a mail provider.
type MailOAuth struct {
	ClientID         string `yaml:"client_id"`
	ClientSecret     string `yaml:"client_secret,omitempty" secret:"true"`
	ClientSecretFile string `yaml:"client_secret_file,omitempty"`
	// Tenant is Microsoft's directory: common (default: any account),
	// organizations, or the directory's id or domain.
	Tenant string `yaml:"tenant,omitempty"`
	// AuthURL and TokenURL replace the provider's endpoints (another
	// cloud).
	AuthURL  string `yaml:"auth_url,omitempty"`
	TokenURL string `yaml:"token_url,omitempty"`
}

// Notify configures the e-mail notifications of the tenants (a callback
// that failed for good, an API key about to expire, a failing mailbox,
// the daily quota used up), sent by the platform's own SMTP server. Off
// while SMTPHost is empty.
type Notify struct {
	// SMTPHost and SMTPPort are the SMTP server (port 587 by default);
	// Security is starttls (default), tls or plain (only on loopback or
	// for development).
	SMTPHost string `yaml:"smtp_host"`
	SMTPPort int    `yaml:"smtp_port"`
	Security string `yaml:"security"`
	// Username and Password (or PasswordFile) log in, if the server
	// offers AUTH; empty: no login.
	Username     string `yaml:"username"`
	Password     string `yaml:"password" secret:"true"`
	PasswordFile string `yaml:"password_file"`
	// From is the sender address (required).
	From string `yaml:"from"`
	// Interval is how often the events are looked for; KeyWarning how
	// long before its expiry an API key is notified.
	Interval   Duration `yaml:"interval"`
	KeyWarning Duration `yaml:"key_warning"`
	// PanelURL is the address of the panels as users reach them
	// ("https://invocheck.example"), for the links in the mails; empty:
	// no links.
	PanelURL string `yaml:"panel_url"`
	// Timeout bounds the connection to the SMTP server.
	Timeout Duration `yaml:"timeout"`
}

// Enabled reports whether notifications are sent.
func (n Notify) Enabled() bool { return n.SMTPHost != "" }

// Log configures the structured log.
type Log struct {
	Level  string `yaml:"level"`  // debug, info, warn, error
	Format string `yaml:"format"` // json, text
}

// DefaultSlots is the default of jobs.workers and workers.slots: the
// CPUs the process may use (GOMAXPROCS, which follows a cgroup's CPU
// limit), at least 2 and at most 4. A check is bound by the CPU, so fewer
// slots than CPUs leave CPUs idle under load (invocheck-server loadtest on
// 4 CPUs: 2 slots 17 checks a second, 4 slots 33 to 45), and more only
// add latency and memory; the cap of 4 keeps the memory of a few large
// invoices at once within the 2 GB the deployment files give the process.
func DefaultSlots() int {
	return min(max(runtime.GOMAXPROCS(0), 2), 4)
}

// Default returns the configuration without a file or environment.
func Default() Config {
	return Config{
		Role:     RoleAllInOne,
		DataDir:  "/var/lib/invocheck",
		Database: Database{Driver: DatabaseSQLite},
		HTTP: HTTP{
			Listen:            ":8080",
			ReadHeaderTimeout: Duration(10 * time.Second),
			ReadTimeout:       Duration(60 * time.Second),
			WriteTimeout:      Duration(180 * time.Second),
			IdleTimeout:       Duration(120 * time.Second),
			ShutdownTimeout:   Duration(70 * time.Second),
			MaxBody:           64 << 20,
			MaxNodes:          1_000_000,
			SyncTimeout:       Duration(60 * time.Second),
			MaxUploads:        8,
		},
		Tenancy: Tenancy{Addressing: "path"},
		Jobs: Jobs{Workers: DefaultSlots(), Queue: 1000, CheckTimeout: Duration(120 * time.Second), MaxAttempts: 3, NoWorkerWait: Duration(10 * time.Minute),
			BatchMaxFiles: 500, BatchMaxBytes: 512 << 20},
		Buffer: Buffer{TTL: Duration(24 * time.Hour), Sweep: Duration(5 * time.Minute), KeepExpired: Duration(7 * 24 * time.Hour), MaxTTL: Duration(30 * 24 * time.Hour)},
		Callback: Callback{
			Schedule: []Duration{
				Duration(30 * time.Second), Duration(2 * time.Minute), Duration(10 * time.Minute), Duration(30 * time.Minute),
				Duration(2 * time.Hour), Duration(6 * time.Hour), Duration(12 * time.Hour), Duration(24 * time.Hour),
			},
			Timeout: Duration(10 * time.Second), Concurrency: 4,
		},
		Workers: Workers{
			Local: false, Listen: ":8081", Slots: DefaultSlots(), HealthInterval: Duration(5 * time.Second),
			Attempts: 3, CheckTimeout: Duration(120 * time.Second),
		},
		Measurement: Measurement{
			Listen: ":8082", BatchSize: 500, BatchInterval: Duration(10 * time.Second),
			MaxAge: Duration(7 * 24 * time.Hour), MaxEvents: 1_000_000, KeepEvents: Duration(90 * 24 * time.Hour),
			Database: Database{Driver: DatabaseSQLite},
		},
		Blob: Blob{Default: DefaultBlobProvider, Providers: map[string]BlobProvider{DefaultBlobProvider: {Type: "fs"}}},
		OIDC: OIDC{Timeout: Duration(10 * time.Second)},
		Mail: Mail{Enabled: true, Tick: Duration(15 * time.Second), MinInterval: Duration(time.Minute), Timeout: Duration(60 * time.Second),
			MaxMessage: 25 << 20, MaxFiles: 20, MaxMails: 50},
		Notify: Notify{SMTPPort: 587, Security: "starttls", Interval: Duration(15 * time.Minute),
			KeyWarning: Duration(7 * 24 * time.Hour), Timeout: Duration(30 * time.Second)},
		Log:     Log{Level: "info", Format: "json"},
		Metrics: Metrics{MaxTenants: 100},
		Audit:   Audit{Retention: Duration(365 * 24 * time.Hour)},
	}
}

// EnvPrefix starts every environment variable of the configuration.
const EnvPrefix = "INVOCHECK_"

// Load returns the defaults, overridden by the file at path (if path is not
// empty) and then by the environment as lookup reports it (os.LookupEnv if
// nil). The result is validated.
func Load(path string, lookup func(string) (string, bool)) (Config, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}
	c := Default()
	if path != "" {
		// The file's providers replace the default provider rather than
		// join it; Validate puts it back if the file names none.
		c.Blob.Providers = nil
		b, err := os.ReadFile(path)
		if err != nil {
			return c, fmt.Errorf("config: %w", err)
		}
		dec := yaml.NewDecoder(bytes.NewReader(b))
		dec.KnownFields(true)
		if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) { // io.EOF: an empty file
			return c, fmt.Errorf("config: %s: %w", path, err)
		}
		if err := expand(reflect.ValueOf(&c).Elem(), lookup); err != nil {
			return c, fmt.Errorf("config: %s: %w", path, err)
		}
	}
	if err := fromEnv(reflect.ValueOf(&c).Elem(), lookup); err != nil {
		return c, fmt.Errorf("config: %w", err)
	}
	if err := c.Validate(); err != nil {
		return c, err
	}
	return c, nil
}

var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expand replaces ${NAME} in the string values of v.
func expand(v reflect.Value, lookup func(string) (string, bool)) error {
	var err error
	walk(v, "", func(f reflect.Value, key string) {
		if f.Kind() == reflect.Map && f.Type().Elem().Kind() == reflect.Struct && err == nil {
			// A map of structs (blob.providers): expand each value.
			for _, k := range f.MapKeys() {
				e := reflect.New(f.Type().Elem()).Elem()
				e.Set(f.MapIndex(k))
				if err = expand(e, lookup); err != nil {
					err = fmt.Errorf("%s.%v: %w", key, k, err)
					return
				}
				f.SetMapIndex(k, e)
			}
			return
		}
		if f.Kind() != reflect.String || err != nil {
			return
		}
		f.SetString(envRef.ReplaceAllStringFunc(f.String(), func(ref string) string {
			name := envRef.FindStringSubmatch(ref)[1]
			val, ok := lookup(name)
			if !ok {
				err = fmt.Errorf("%s: environment variable %s is not set", key, name)
			}
			return val
		}))
	})
	return err
}

// walk calls fn for every leaf of the struct v with its key path ("http.listen").
func walk(v reflect.Value, prefix string, fn func(f reflect.Value, key string)) {
	t := v.Type()
	for i := range t.NumField() {
		sf := t.Field(i)
		name, _, _ := strings.Cut(sf.Tag.Get("yaml"), ",")
		if name == "" || name == "-" {
			continue
		}
		key := name
		if prefix != "" {
			key = prefix + "." + name
		}
		f := v.Field(i)
		if f.Kind() == reflect.Struct {
			walk(f, key, fn)
			continue
		}
		fn(f, key)
	}
}

// EnvName is the environment variable of a key path.
func EnvName(key string) string {
	return EnvPrefix + strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(key))
}

func fromEnv(v reflect.Value, lookup func(string) (string, bool)) error {
	var errs []error
	walk(v, "", func(f reflect.Value, key string) {
		s, ok := lookup(EnvName(key))
		if !ok {
			return
		}
		if err := setString(f, s); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", EnvName(key), err))
		}
	})
	return errors.Join(errs...)
}

// setString sets a leaf from the text of an environment variable. A list is
// separated by commas.
func setString(f reflect.Value, s string) error {
	if u, ok := f.Addr().Interface().(interface{ UnmarshalText([]byte) error }); ok {
		return u.UnmarshalText([]byte(s))
	}
	switch f.Kind() {
	case reflect.Pointer:
		// An optional value (blob provider's secure).
		v := reflect.New(f.Type().Elem())
		if err := setString(v.Elem(), s); err != nil {
			return err
		}
		f.Set(v)
	case reflect.String:
		f.SetString(s)
	case reflect.Bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return err
		}
		f.SetBool(b)
	case reflect.Int, reflect.Int64:
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return err
		}
		f.SetInt(n)
	case reflect.Slice:
		l := reflect.MakeSlice(f.Type(), 0, 0)
		for _, p := range strings.Split(s, ",") {
			if p = strings.TrimSpace(p); p == "" {
				continue
			}
			e := reflect.New(f.Type().Elem()).Elem()
			if e.Kind() != reflect.String && !e.Addr().Type().Implements(reflect.TypeFor[interface{ UnmarshalText([]byte) error }]()) {
				return fmt.Errorf("cannot be set from the environment")
			}
			if err := setString(e, p); err != nil {
				return err
			}
			l = reflect.Append(l, e)
		}
		f.Set(l)
	default:
		return fmt.Errorf("cannot be set from the environment")
	}
	return nil
}

// slug is a DNS label.
var slug = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Reserved are the first path segments (and subdomain labels) that are no
// tenant.
var Reserved = []string{"admin", "shared", "healthz", "readyz", "internal", "measure", "static"}

// ValidSlug reports why s cannot be the slug of a tenant, or nil.
func ValidSlug(s string) error {
	if !slug.MatchString(s) {
		return fmt.Errorf("tenant slug %q: use lower case letters, digits and hyphens, 1 to 63 characters, no hyphen at either end", s)
	}
	for _, r := range Reserved {
		if s == r {
			return fmt.Errorf("tenant slug %q is reserved", s)
		}
	}
	return nil
}

// Validate checks the configuration.
func (c *Config) Validate() error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	checkDatabase("database", c.Database, add)
	checkDatabase("measurement.database", c.Measurement.Database, add)
	switch c.Role {
	case RoleAllInOne:
	case RoleMeasurement:
		if c.Measurement.Listen == "" {
			add("measurement.listen is empty")
		}
		if c.Measurement.URL != "" {
			add("measurement.url is for the processes that report, not for the measurement role")
		}
	case RoleGateway:
		if len(c.Workers.Remote) == 0 && !c.Workers.Local {
			add("role gateway needs workers.remote or workers.local")
		}
		if len(c.Workers.Remote) > 0 && c.Measurement.URL == "" {
			add("role gateway with workers.remote needs measurement.url: the workers report there")
		}
	case RoleWorker:
		if c.Workers.Listen == "" {
			add("workers.listen is empty")
		}
		if c.Measurement.URL == "" {
			add("role worker needs measurement.url: the worker reports its checks there")
		}
	default:
		add("role %q: use %s, %s, %s or %s", c.Role, RoleAllInOne, RoleGateway, RoleWorker, RoleMeasurement)
	}
	if (c.Role == RoleMeasurement || c.Measurement.URL != "") && len(c.Measurement.SharedSecret) < 16 {
		add("measurement.shared_secret must have at least 16 characters")
	}
	if (c.Role == RoleWorker || (c.Role == RoleGateway && len(c.Workers.Remote) > 0)) && len(c.Workers.SharedSecret) < 16 {
		add("workers.shared_secret must have at least 16 characters")
	}
	for _, w := range c.Workers.Remote {
		if u, err := url.Parse(w); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
			strings.Trim(u.Path, "/") != "" || !appendable(w, u) {
			add("workers.remote %q: use http(s)://host[:port]", w)
		}
	}
	if c.Workers.Slots == 0 {
		c.Workers.Slots = DefaultSlots()
	}
	if c.Workers.Slots < 1 || c.Workers.Attempts < 1 {
		add("workers.slots and workers.attempts must be at least 1")
	}
	if c.Workers.HealthInterval.D() < 100*time.Millisecond || c.Workers.CheckTimeout <= 0 {
		add("workers.health_interval must be at least 100ms and workers.check_timeout positive")
	}
	if c.Measurement.URL != "" {
		// The client appends its paths to the URL: a query or a fragment
		// would take them in, and every batch would go to the wrong place
		// until measurement.max_age dropped it. A path prefix (a proxy
		// in front) works.
		if u, err := url.Parse(c.Measurement.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			u.User != nil || !appendable(c.Measurement.URL, u) {
			add("measurement.url %q: use http(s)://host[:port]", c.Measurement.URL)
		}
	}
	if c.Measurement.BatchSize < 1 || c.Measurement.BatchSize > 10000 {
		add("measurement.batch_size %d: use 1 to 10000", c.Measurement.BatchSize)
	}
	if c.Measurement.BatchInterval.D() < 100*time.Millisecond || c.Measurement.MaxAge.D() < time.Minute {
		add("measurement.batch_interval must be at least 100ms and measurement.max_age at least 1m")
	}
	if c.Measurement.MaxEvents < c.Measurement.BatchSize {
		add("measurement.max_events must be at least measurement.batch_size")
	}
	if k := c.Measurement.KeepEvents.D(); k != 0 && k < c.Measurement.MaxAge.D()+24*time.Hour {
		add("measurement.keep_events must be 0 (for good) or at least measurement.max_age plus 24h")
	}
	if c.HTTP.Listen == "" {
		add("http.listen is empty")
	}
	if r := c.Audit.Retention.D(); r < 0 || (r > 0 && r < 24*time.Hour) {
		add("audit.retention must be 0 (for ever) or at least 24h")
	}
	if c.Metrics.MaxTenants < 0 || c.Metrics.MaxTenants > 10000 {
		add("metrics.max_tenants %d: use 0 to 10000", c.Metrics.MaxTenants)
	}
	if c.Metrics.Token != "" && c.Metrics.TokenFile != "" {
		add("metrics: both token and token_file are set")
	} else if c.Metrics.Token != "" && len(c.Metrics.Token) < 16 {
		add("metrics.token must have at least 16 characters")
	}
	if c.Metrics.Listen != "" {
		key, addr := "http.listen", c.HTTP.Listen
		switch c.Role {
		case RoleWorker:
			key, addr = "workers.listen", c.Workers.Listen
		case RoleMeasurement:
			key, addr = "measurement.listen", c.Measurement.Listen
		}
		if addr == c.Metrics.Listen {
			add("metrics.listen %q is the address of %s", c.Metrics.Listen, key)
		}
	}
	for key, d := range map[string]Duration{
		"http.read_header_timeout": c.HTTP.ReadHeaderTimeout, "http.read_timeout": c.HTTP.ReadTimeout,
		"http.write_timeout": c.HTTP.WriteTimeout, "http.idle_timeout": c.HTTP.IdleTimeout,
		"http.shutdown_timeout": c.HTTP.ShutdownTimeout, "http.sync_timeout": c.HTTP.SyncTimeout,
		"jobs.check_timeout": c.Jobs.CheckTimeout, "buffer.ttl": c.Buffer.TTL, "buffer.sweep": c.Buffer.Sweep,
		"buffer.max_ttl": c.Buffer.MaxTTL, "oidc.timeout": c.OIDC.Timeout,
	} {
		if d <= 0 {
			add("%s must be positive", key)
		}
	}
	// The default TTL is shown in the tenant panel as the server's
	// default, at most buffer.max_ttl; one longer than the cap would keep
	// the invoices longer than the panel says.
	if c.Buffer.MaxTTL > 0 && c.Buffer.TTL > c.Buffer.MaxTTL {
		add("buffer.ttl must not be longer than buffer.max_ttl")
	}
	// The answer of a check is written after it: a write timeout that
	// ends first cuts the answer off (the sync API and the panel's upload
	// wait up to sync_timeout, a worker up to workers.check_timeout, and
	// a worker cut off looks unreachable to the gateway, which tries
	// another and counts the check twice).
	if w := c.HTTP.WriteTimeout; w > 0 {
		if c.Role == RoleWorker && w <= c.Workers.CheckTimeout {
			add("http.write_timeout must be longer than workers.check_timeout")
		}
		if (c.Role == RoleAllInOne || c.Role == RoleGateway) && w <= c.HTTP.SyncTimeout {
			add("http.write_timeout must be longer than http.sync_timeout")
		}
	}
	if c.HTTP.MaxBody <= 0 {
		add("http.max_body must be positive")
	}
	if c.HTTP.MaxUploads < 0 {
		add("http.max_uploads must not be negative (0 is off)")
	}
	if c.HTTP.RatePerKey < 0 {
		add("http.rate_per_key must not be negative (0 is off)")
	}
	for _, n := range c.HTTP.TrustProxy {
		if err := checkNetwork(n); err != nil {
			add("http.trust_proxy: %v", err)
		}
	}
	if c.HTTP.PublicURL != "" {
		u, err := url.Parse(c.HTTP.PublicURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
			strings.Trim(u.Path, "/") != "" || !appendable(c.HTTP.PublicURL, u) {
			add("http.public_url %q: use scheme://host[:port] without a path", c.HTTP.PublicURL)
		} else {
			// Browsers leave the default port out of their origin: kept,
			// ":443" would go into every tenant link and the OIDC
			// redirect URI, which the identity provider compares as a
			// string to the registered one.
			host := strings.ToLower(u.Hostname())
			if p := u.Port(); p != "" && !(u.Scheme == "https" && p == "443") && !(u.Scheme == "http" && p == "80") {
				host = net.JoinHostPort(host, p)
			} else if strings.Contains(host, ":") {
				host = "[" + host + "]"
			}
			c.HTTP.PublicURL = u.Scheme + "://" + host
			// Over plain HTTP a browser drops the Secure session cookie
			// (except for localhost), so no one could log in. In
			// subdomain mode browsers reach the base domain's hosts.
			reached := u.Hostname()
			if c.Tenancy.Addressing == "subdomain" {
				reached = strings.Trim(c.Tenancy.BaseDomain, ".")
			}
			if u.Scheme == "http" && !c.HTTP.InsecureCookies && !loopbackHost(reached) {
				add("http.public_url %q: browsers drop the panel's Secure cookies over http; use https, or http.insecure_cookies for development", c.HTTP.PublicURL)
			}
		}
	}
	switch c.Tenancy.Addressing {
	case "path":
	case "subdomain":
		if c.Tenancy.BaseDomain == "" {
			add("tenancy.base_domain is required with tenancy.addressing subdomain")
		}
	default:
		add("tenancy.addressing %q: use path or subdomain", c.Tenancy.Addressing)
	}
	c.Tenancy.BaseDomain = strings.ToLower(strings.Trim(c.Tenancy.BaseDomain, "."))
	if c.Tenancy.Addressing == "subdomain" && c.Tenancy.BaseDomain != "" && !hostName(c.Tenancy.BaseDomain) {
		// The resolver compares the request's host without its port to
		// it: with a scheme, a port or a path no request reached a
		// tenant. The port of the tenants' links comes from
		// http.public_url.
		add("tenancy.base_domain %q: a host name only, without scheme, port or path (a port goes into http.public_url)", c.Tenancy.BaseDomain)
	}
	if c.Jobs.Workers == 0 {
		c.Jobs.Workers = DefaultSlots()
	}
	if c.Jobs.Workers < 1 {
		add("jobs.workers must be at least 1 (0: the default)")
	}
	if c.Jobs.Queue < 1 {
		add("jobs.queue must be at least 1")
	}
	if c.Jobs.TenantQueue < 0 {
		add("jobs.tenant_queue must not be negative (0: jobs.queue)")
	}
	if c.Jobs.BatchMaxFiles < 0 || c.Jobs.BatchMaxBytes < 0 {
		add("jobs.batch_max_files and jobs.batch_max_bytes must not be negative")
	}
	// The same bounds as the admin form and tenant set-limits.
	switch l := c.TenantLimits; {
	case l.Concurrent < 0 || l.PerMinute < 0 || l.DailyQuota < 0 || l.MaxUpload < 0:
		add("tenant_limits must not be negative (0: no limit)")
	case l.Concurrent > 10000:
		add("tenant_limits.concurrent %d: at most 10000", l.Concurrent)
	case l.PerMinute > 1000000:
		add("tenant_limits.per_minute %d: at most 1000000", l.PerMinute)
	case l.DailyQuota > 1000000000:
		add("tenant_limits.daily_quota %d: at most 1000000000", l.DailyQuota)
	case l.MaxUpload > 0 && l.MaxUpload < 1024:
		add("tenant_limits.max_upload %s: at least 1KiB (0: no limit)", l.MaxUpload)
	}
	if c.Jobs.NoWorkerWait < 0 {
		add("jobs.no_worker_wait must not be negative (0 fails at once)")
	}
	if c.Jobs.MaxAttempts < 1 {
		add("jobs.max_attempts must be at least 1")
	}
	if len(c.Callback.Schedule) == 0 {
		add("callback.schedule needs at least one wait")
	}
	for _, d := range c.Callback.Schedule {
		if d <= 0 {
			add("callback.schedule: every wait must be positive")
			break
		}
	}
	if c.Callback.Timeout <= 0 {
		add("callback.timeout must be positive")
	}
	if c.Callback.Concurrency < 1 {
		add("callback.concurrency must be at least 1")
	}
	for _, l := range []struct {
		name string
		nets []string
	}{{"callback.allow_networks", c.Callback.AllowNetworks}, {"callback.deny_networks", c.Callback.DenyNetworks},
		{"mail.allow_networks", c.Mail.AllowNetworks}, {"mail.deny_networks", c.Mail.DenyNetworks}} {
		for _, n := range l.nets {
			if err := checkNetwork(n); err != nil {
				add("%s: %v", l.name, err)
			}
		}
	}
	if c.Mail.Enabled {
		if c.Mail.Tick <= 0 || c.Mail.MinInterval <= 0 || c.Mail.Timeout <= 0 {
			add("mail.tick, mail.min_interval and mail.timeout must be positive")
		}
		if c.Mail.MaxMessage <= 0 || c.Mail.MaxFiles < 1 || c.Mail.MaxMails < 1 {
			add("mail.max_message, mail.max_files and mail.max_mails must be positive")
		}
	}
	if c.Notify.Enabled() {
		if c.Notify.From == "" || !strings.Contains(c.Notify.From, "@") {
			add("notify.from must be an e-mail address")
		}
		switch c.Notify.Security {
		case "tls", "starttls", "plain":
		default:
			add("notify.security must be tls, starttls or plain")
		}
		if c.Notify.SMTPPort < 1 || c.Notify.SMTPPort > 65535 {
			add("notify.smtp_port must be a port")
		}
		if c.Notify.Interval < Duration(time.Minute) || c.Notify.Timeout <= 0 || c.Notify.KeyWarning <= 0 {
			add("notify.interval must be at least 1m, notify.timeout and notify.key_warning positive")
		}
		if c.Notify.Password != "" && c.Notify.PasswordFile != "" {
			add("notify: both password and password_file are set")
		}
		if u := c.Notify.PanelURL; u != "" && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			add("notify.panel_url must be an http(s) URL")
		}
	}
	for name, o := range c.Mail.OAuth {
		key := "mail.oauth." + name
		switch name {
		case "microsoft", "google":
		default:
			add("%s: the providers are microsoft and google", key)
			continue
		}
		if o.ClientID == "" {
			add("%s.client_id is required", key)
		}
		if o.ClientSecret != "" && o.ClientSecretFile != "" {
			add("%s: set client_secret or client_secret_file, not both", key)
		}
		for _, u := range []struct{ field, v string }{{"auth_url", o.AuthURL}, {"token_url", o.TokenURL}} {
			if pu, err := url.Parse(u.v); u.v != "" && (err != nil || pu.Scheme != "https" || pu.Host == "") {
				add("%s.%s %q: use an https URL", key, u.field, u.v)
			}
		}
		if o.Tenant != "" && strings.ContainsAny(o.Tenant, "/?#% ") {
			add("%s.tenant %q is not a directory id or domain", key, o.Tenant)
		}
	}
	if c.Buffer.KeepExpired < 0 {
		add("buffer.keep_expired must not be negative")
	}
	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		add("log.level %q: use debug, info, warn or error", c.Log.Level)
	}
	switch c.Log.Format {
	case "json", "text":
	default:
		add("log.format %q: use json or text", c.Log.Format)
	}
	if len(c.Blob.Providers) == 0 {
		c.Blob.Providers = map[string]BlobProvider{DefaultBlobProvider: {Type: "fs"}}
	}
	if c.Blob.Default == "" {
		c.Blob.Default = DefaultBlobProvider
	}
	if _, ok := c.Blob.Providers[c.Blob.Default]; !ok {
		add("blob.default %q is not one of blob.providers", c.Blob.Default)
	}
	if e := c.Blob.Encryption; e.On() {
		if _, ok := e.MasterKeys[e.Active]; !ok {
			add("blob.encryption.active %q is not one of blob.encryption.master_keys", e.Active)
		}
		for id, k := range e.MasterKeys {
			if !blobName.MatchString(id) {
				add("blob.encryption.master_keys: id %q: use 1 to 32 letters, digits, hyphens or underscores", id)
			}
			if (k.Key == "") == (k.KeyFile == "") {
				add("blob.encryption.master_keys.%s: set key or key_file", id)
			}
		}
	} else if e.Active != "" {
		add("blob.encryption.active is set, but there are no blob.encryption.master_keys")
	}
	for name, p := range c.Blob.Providers {
		if !blobName.MatchString(name) {
			add("blob.providers: name %q: use 1 to 32 letters, digits, hyphens or underscores", name)
		}
		checkBlobProvider("blob.providers."+name, p, add)
	}
	if c.Buffer.Provider.Type != "" {
		checkBlobProvider("buffer.provider", c.Buffer.Provider, add)
	}
	if len(errs) > 0 {
		return fmt.Errorf("config: %w", errors.Join(errs...))
	}
	return nil
}

var blobName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// Masked is shown instead of a secret.
const Masked = "*****"

// Print writes the configuration as YAML, with every field tagged
// `secret:"true"` that is not empty replaced by Masked.
func (c Config) Print() ([]byte, error) {
	mask(reflect.ValueOf(&c).Elem())
	return yaml.Marshal(c)
}

// mask replaces the non-empty string fields tagged secret in v, a struct.
func mask(v reflect.Value) {
	t := v.Type()
	for i := range t.NumField() {
		f := v.Field(i)
		switch {
		case f.Kind() == reflect.Struct:
			mask(f)
		case f.Kind() == reflect.Map && f.Type().Elem().Kind() == reflect.Struct:
			// Copy the map, so that masking does not change the caller's.
			m := reflect.MakeMap(f.Type())
			for _, k := range f.MapKeys() {
				e := reflect.New(f.Type().Elem()).Elem()
				e.Set(f.MapIndex(k))
				mask(e)
				m.SetMapIndex(k, e)
			}
			f.Set(m)
		case t.Field(i).Tag.Get("secret") == "true" && f.Kind() == reflect.String && f.String() != "":
			f.SetString(Masked)
		}
	}
}

// cleanPrefix checks an s3 prefix: relative, slash-separated, without
// empty, "." or ".." segments; a trailing slash is allowed.
func cleanPrefix(p string) (string, error) {
	t := strings.TrimSuffix(p, "/")
	if t == "" || strings.HasPrefix(t, "/") {
		return "", errors.New("use a relative path like invocheck/")
	}
	for seg := range strings.SplitSeq(t, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "\\") {
			return "", errors.New("empty, \".\" or \"..\" segment or a backslash")
		}
	}
	return p, nil
}

// checkNetwork validates a CIDR of http.trust_proxy or the callback
// networks as the server parses it (netip.ParsePrefix): net.ParseCIDR
// accepted "10.0.0.0/08", which the server then left out, so a proxy
// was silently not trusted. An IPv4-mapped network must be at least /96
// long: the server unmaps it to its IPv4 network, and a shorter one
// would hold no IPv4 address it checks.
func checkNetwork(s string) error {
	p, err := netip.ParsePrefix(s)
	if err != nil {
		return err
	}
	if p.Addr().Is4In6() && p.Bits() < 96 {
		return fmt.Errorf("%q: an IPv4-mapped network needs a prefix of at least 96 bits (or write the IPv4 network)", s)
	}
	return nil
}

// appendable reports whether the paths of an internal API can be
// appended to the base URL raw (parsed as u): no query, no fragment, not
// even an empty one, and no opaque part.
func appendable(raw string, u *url.URL) bool {
	return u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.Opaque == "" && !strings.Contains(raw, "#")
}

// hostName reports whether s (lower case) is a DNS name: labels of
// letters, digits and hyphens, not starting or ending with a hyphen.
func hostName(s string) bool {
	if len(s) > 253 {
		return false
	}
	for _, l := range strings.Split(s, ".") {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, r := range l {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

// loopbackHost reports whether browsers treat host as a secure context
// over plain http: localhost (and below it) or a loopback address.
func loopbackHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.Unmap().IsLoopback()
}

// checkBlobProvider checks the fields of the provider at name (as the
// configuration names it, "blob.providers.x" or "buffer.provider").
func checkBlobProvider(name string, p BlobProvider, add func(string, ...any)) {
	both := func(field, inline, file string) {
		if inline != "" && file != "" {
			add("%s: set %s or %s_file, not both", name, field, field)
		}
	}
	switch p.Type {
	case "fs":
	case "sftp":
		if p.Host == "" || p.User == "" {
			add("%s: an sftp provider needs host and user", name)
		}
		if p.HostKey == "" {
			add("%s: an sftp provider needs host_key (the server's public key or its SHA256 fingerprint)", name)
		}
		if p.Password == "" && p.PasswordFile == "" && p.Key == "" && p.KeyFile == "" {
			add("%s: an sftp provider needs a password or a key", name)
		}
		both("password", p.Password, p.PasswordFile)
		both("key", p.Key, p.KeyFile)
		if p.Timeout < 0 {
			add("%s: timeout must not be negative", name)
		}
	case "s3":
		if p.Endpoint == "" || p.Bucket == "" {
			add("%s: an s3 provider needs endpoint and bucket", name)
		}
		if strings.Contains(p.Endpoint, "://") {
			add("%s: endpoint %q: give host[:port] without a scheme (secure: false for http)", name, p.Endpoint)
		}
		if (p.AccessKey == "" && p.AccessKeyFile == "") || (p.SecretKey == "" && p.SecretKeyFile == "") {
			add("%s: an s3 provider needs access_key and secret_key", name)
		}
		both("access_key", p.AccessKey, p.AccessKeyFile)
		both("secret_key", p.SecretKey, p.SecretKeyFile)
		if p.Timeout < 0 {
			add("%s: timeout must not be negative", name)
		}
		if p.Prefix != "" {
			if _, err := cleanPrefix(p.Prefix); err != nil {
				add("%s: prefix %q: %v", name, p.Prefix, err)
			}
		}
	default:
		add("%s: type %q: use fs, sftp or s3", name, p.Type)
	}
}

// checkDatabase checks the database settings at key ("database",
// "measurement.database").
func checkDatabase(key string, d Database, add func(string, ...any)) {
	switch d.Driver {
	case "", DatabaseSQLite:
		if d.DSN != "" || d.DSNFile != "" {
			add("%s.dsn is only used with %s.driver postgres", key, key)
		}
	case DatabasePostgres:
		if d.DSN == "" && d.DSNFile == "" {
			add("%s.dsn (or %s.dsn_file) is required with %s.driver postgres", key, key, key)
		}
		if d.DSN != "" && d.DSNFile != "" {
			add("%s.dsn and %s.dsn_file are both set", key, key)
		}
	default:
		add("%s.driver must be sqlite or postgres, not %q", key, d.Driver)
	}
}

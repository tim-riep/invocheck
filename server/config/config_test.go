package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func write(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDefaults(t *testing.T) {
	c, err := Load("", env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c, Default()) {
		t.Errorf("Load without file and environment:\n%+v\nwant\n%+v", c, Default())
	}
	// The bodies held at once by default leave room for the checks in
	// the 2 GiB of the systemd unit (deploy/linux/invocheck-server.service).
	if b := int64(c.HTTP.MaxUploads) * int64(c.HTTP.MaxBody); b > 512<<20 {
		t.Errorf("max_uploads x max_body is %d MiB by default", b>>20)
	}
	// And so do the trees of the checks: some hundred bytes per node.
	if n := c.HTTP.MaxNodes; n <= 0 || n > 1_000_000 {
		t.Errorf("http.max_nodes is %d by default", n)
	}
	c, err = Load("", env(map[string]string{"INVOCHECK_HTTP_MAX_NODES": "-1"}))
	if err != nil || c.HTTP.MaxNodes != -1 {
		t.Errorf("INVOCHECK_HTTP_MAX_NODES: %d %v", c.HTTP.MaxNodes, err)
	}
}

// The file overrides the defaults, the environment overrides the file.
func TestPrecedence(t *testing.T) {
	p := write(t, `
http:
  listen: ":9000"
  max_body: 10MiB
  sync_timeout: 5s
jobs:
  workers: 3
log: {format: text}
`)
	c, err := Load(p, env(map[string]string{
		"INVOCHECK_HTTP_LISTEN":              ":9100",
		"INVOCHECK_JOBS_WORKERS":             "7",
		"INVOCHECK_TENANCY_ADDRESSING":       "subdomain",
		"INVOCHECK_TENANCY_BASE_DOMAIN":      "Example.COM.",
		"INVOCHECK_TENANT_LIMITS_MAX_UPLOAD": "2MiB",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.TenantLimits.MaxUpload != 2<<20 {
		t.Errorf("tenant_limits.max_upload from the environment: %d", c.TenantLimits.MaxUpload)
	}
	if c.HTTP.Listen != ":9100" || c.Jobs.Workers != 7 {
		t.Errorf("environment does not override the file: listen %q, workers %d", c.HTTP.Listen, c.Jobs.Workers)
	}
	if c.HTTP.MaxBody != 10<<20 || c.HTTP.SyncTimeout.D() != 5*time.Second || c.Log.Format != "text" {
		t.Errorf("file does not override the defaults: %+v", c.HTTP)
	}
	if c.HTTP.ReadHeaderTimeout.D() != 10*time.Second || c.Log.Level != "info" {
		t.Errorf("defaults lost: %+v", c)
	}
	if c.Tenancy.Addressing != "subdomain" || c.Tenancy.BaseDomain != "example.com" {
		t.Errorf("tenancy %+v", c.Tenancy)
	}
}

func TestEnvReference(t *testing.T) {
	p := write(t, "data_dir: ${DATA}/x\n")
	c, err := Load(p, env(map[string]string{"DATA": "/srv"}))
	if err != nil || c.DataDir != "/srv/x" {
		t.Errorf("data_dir %q, %v", c.DataDir, err)
	}
	if _, err := Load(p, env(nil)); err == nil || !strings.Contains(err.Error(), "DATA") {
		t.Errorf("unset variable: %v", err)
	}
}

func TestInvalid(t *testing.T) {
	for _, tc := range []struct{ file, want string }{
		{"role: worker\n", "measurement.url"},
		{"role: worker\nmeasurement: {url: 'http://m:8082', shared_secret: 0123456789abcdef}\n", "workers.shared_secret"},
		{"role: gateway\n", "workers.remote or workers.local"},
		{"role: gateway\nworkers: {remote: ['http://w:8081'], shared_secret: 0123456789abcdef}\n", "measurement.url"},
		{"role: gateway\nworkers: {remote: ['w:8081'], shared_secret: 0123456789abcdef}\nmeasurement: {url: 'http://m:8082', shared_secret: 0123456789abcdef}\n", "workers.remote"},
		{"workers: {slots: -1}\n", "workers.slots"},
		{"role: boss\n", "role"},
		{"database: {driver: mysql}\n", "database.driver"},
		{"database: {driver: postgres}\n", "database.dsn"},
		{"database: {dsn: 'postgres://h/db'}\n", "only used with database.driver postgres"},
		{"database: {driver: postgres, dsn: 'postgres://h/db', dsn_file: /run/dsn}\n", "both set"},
		{"measurement: {database: {driver: mysql}}\n", "measurement.database.driver"},
		{"measurement: {database: {driver: postgres}}\n", "measurement.database.dsn"},
		{"measurement: {database: {dsn: x}}\n", "only used with measurement.database.driver postgres"},
		{"tenancy: {addressing: subdomain}\n", "base_domain"},
		{"tenancy: {addressing: subdomain, base_domain: 'example.com:8443'}\n", "tenancy.base_domain"},
		{"tenancy: {addressing: subdomain, base_domain: 'https://example.com'}\n", "tenancy.base_domain"},
		{"tenancy: {addressing: subdomain, base_domain: 'example.com/invocheck'}\n", "tenancy.base_domain"},
		{"tenants: [acme]\n", "tenants"}, // tenants live in the database since M2
		{"http: {max_body: lots}\n", "size"},
		{"http: {sync_timeout: 0s}\n", "sync_timeout"},
		{"http: {sync_timeout: 5m}\n", "write_timeout must be longer than http.sync_timeout"},
		{"role: worker\nworkers: {shared_secret: 0123456789abcdef, check_timeout: 3m}\nmeasurement: {url: 'http://m:8082', shared_secret: 0123456789abcdef}\n", "write_timeout must be longer than workers.check_timeout"},
		{"http: {rate_per_key: -1}\n", "rate_per_key"},
		{"http: {max_uploads: -1}\n", "max_uploads"},
		{"jobs: {no_worker_wait: -1s}\n", "no_worker_wait"},
		{"http: {trust_proxy: [10.0.0.0]}\n", "trust_proxy"},
		// Accepted by net.ParseCIDR, left out by the server (netip).
		{"http: {trust_proxy: [10.0.0.0/08]}\n", "trust_proxy"},
		{"http: {trust_proxy: ['::ffff:10.0.0.0/80']}\n", "at least 96 bits"},
		{"callback: {deny_networks: ['::ffff:10.0.0.0/64']}\n", "callback.deny_networks"},
		{"callback: {allow_networks: [10.0.0.1]}\n", "callback.allow_networks"},
		{"callback: {deny_networks: [nonsense]}\n", "callback.deny_networks"},
		{"jobs: {workers: -1}\n", "jobs.workers"},
		{"jobs: {queue: 0}\n", "jobs.queue"},
		{"jobs: {tenant_queue: -1}\n", "jobs.tenant_queue"},
		{"tenant_limits: {concurrent: -1}\n", "tenant_limits"},
		{"tenant_limits: {concurrent: 10001}\n", "tenant_limits.concurrent"},
		{"tenant_limits: {per_minute: 100000000000}\n", "tenant_limits.per_minute"},
		{"tenant_limits: {daily_quota: 2000000000}\n", "tenant_limits.daily_quota"},
		{"tenant_limits: {max_upload: 10}\n", "tenant_limits.max_upload"},
		{"buffer: {ttl: 0s}\n", "buffer.ttl"},
		{"buffer: {ttl: 72h, max_ttl: 48h}\n", "buffer.ttl must not be longer than buffer.max_ttl"},
		{"jobs: {max_attempts: 0}\n", "jobs.max_attempts"},
		{"htp: {}\n", "htp"},
		{"http: {public_url: 'https://invocheck.example.com/x'}\n", "http.public_url"},
		{"http: {public_url: 'https://invocheck.example.com#'}\n", "http.public_url"},
		// Over plain http browsers drop the Secure session cookie.
		{"http: {public_url: 'http://invocheck.example.com'}\n", "Secure cookies"},
		{"http: {public_url: 'http://localhost:8080'}\ntenancy: {addressing: subdomain, base_domain: example.com}\n", "Secure cookies"},
		{"log: {level: loud}\n", "log.level"},
		{"role: measurement\n", "measurement.shared_secret"},
		{"role: measurement\nmeasurement: {shared_secret: 0123456789abcdef, url: 'http://m:8082'}\n", "measurement.url"},
		{"measurement: {url: 'ftp://m', shared_secret: 0123456789abcdef}\n", "measurement.url"},
		// Its paths are appended: a query or a fragment would take them.
		{"measurement: {url: 'http://m:8082?x=1', shared_secret: 0123456789abcdef}\n", "measurement.url"},
		{"measurement: {url: 'http://m:8082?', shared_secret: 0123456789abcdef}\n", "measurement.url"},
		{"measurement: {url: 'http://m:8082#', shared_secret: 0123456789abcdef}\n", "measurement.url"},
		{"measurement: {url: 'http://u:p@m:8082', shared_secret: 0123456789abcdef}\n", "measurement.url"},
		{"role: gateway\nworkers: {remote: ['http://w:8081#a'], shared_secret: 0123456789abcdef}\nmeasurement: {url: 'http://m:8082', shared_secret: 0123456789abcdef}\n", "workers.remote"},
		{"role: gateway\nworkers: {remote: ['http://w:8081?'], shared_secret: 0123456789abcdef}\nmeasurement: {url: 'http://m:8082', shared_secret: 0123456789abcdef}\n", "workers.remote"},
		{"measurement: {url: 'http://m:8082', shared_secret: short}\n", "measurement.shared_secret"},
		{"metrics: {listen: ':9100', token: short}\n", "metrics.token"},
		{"metrics: {token: 0123456789abcdef, token_file: /run/secrets/t}\n", "token_file"},
		{"metrics: {max_tenants: -1}\n", "metrics.max_tenants"},
		{"metrics: {listen: ':8080'}\n", "address of http.listen"},
		{"role: worker\nworkers: {shared_secret: 0123456789abcdef}\nmeasurement: {url: 'http://m:8082', shared_secret: 0123456789abcdef}\nmetrics: {listen: ':8081'}\n", "address of workers.listen"},
		{"role: measurement\nmeasurement: {shared_secret: 0123456789abcdef}\nmetrics: {listen: ':8082'}\n", "address of measurement.listen"},
	} {
		if _, err := Load(write(t, tc.file), env(nil)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: error %v, want one about %q", tc.file, err, tc.want)
		}
	}
	if _, err := Load("", env(map[string]string{"INVOCHECK_JOBS_WORKERS": "many"})); err == nil {
		t.Error("INVOCHECK_JOBS_WORKERS=many accepted")
	}
}

func TestWorkerRoles(t *testing.T) {
	m := "measurement: {url: 'http://m:8082', shared_secret: 0123456789abcdef}\n"
	c, err := Load(write(t, "role: gateway\nworkers: {remote: ['http://w1:8081', 'http://w2:8081/'], shared_secret: 0123456789abcdef}\n"+m), env(nil))
	if err != nil || len(c.Workers.Remote) != 2 || c.Workers.Attempts != 3 || c.Workers.HealthInterval.D() != 5*time.Second {
		t.Errorf("gateway: %+v %v", c.Workers, err)
	}
	if _, err := Load(write(t, "role: gateway\nworkers: {local: true}\n"), env(nil)); err != nil {
		t.Errorf("gateway with a local worker only: %v", err)
	}
	c, err = Load(write(t, "role: worker\n"+m), env(map[string]string{"INVOCHECK_WORKERS_SHARED_SECRET": "0123456789abcdef"}))
	if err != nil || c.Workers.Listen != ":8081" || c.Workers.Slots != DefaultSlots() {
		t.Errorf("worker: %+v %v", c.Workers, err)
	}
}

func TestValidSlug(t *testing.T) {
	for _, ok := range []string{"acme", "a", "a-1", "0x", strings.Repeat("a", 63)} {
		if err := ValidSlug(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for bad, want := range map[string]string{"admin": "reserved", "shared": "reserved", "Acme": "lower case", "-a": "lower case",
		"a-": "lower case", "": "lower case", "a.b": "lower case", strings.Repeat("a", 64): "lower case"} {
		if err := ValidSlug(bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want one about %q", bad, err, want)
		}
	}
}

func TestSize(t *testing.T) {
	for in, want := range map[string]Size{"1024": 1024, "512KiB": 512 << 10, "64MiB": 64 << 20, "2GiB": 2 << 30, "10MB": 10e6, "3 B": 3} {
		var s Size
		if err := s.UnmarshalText([]byte(in)); err != nil || s != want {
			t.Errorf("%q: %d, %v", in, s, err)
		}
	}
	if Size(64<<20).String() != "64MiB" || Size(1000).String() != "1000" {
		t.Error(Size(64<<20).String(), Size(1000).String())
	}
}

func TestPrintMasksSecrets(t *testing.T) {
	type inner struct {
		Secret string `yaml:"secret" secret:"true"`
		Empty  string `yaml:"empty" secret:"true"`
		Plain  string `yaml:"plain"`
	}
	v := struct {
		In inner `yaml:"in"`
	}{inner{Secret: "hunter2", Plain: "visible"}}
	mask(reflect.ValueOf(&v).Elem())
	if v.In.Secret != Masked || v.In.Empty != "" || v.In.Plain != "visible" {
		t.Errorf("%+v", v)
	}
	b, err := Default().Print()
	if err != nil || !strings.Contains(string(b), "max_body: 64MiB") || !strings.Contains(string(b), "sync_timeout: 1m0s") {
		t.Errorf("%s %v", b, err)
	}
	// What Print writes loads again.
	c, err := Load(write(t, string(b)), env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if b2, _ := c.Print(); string(b2) != string(b) {
		t.Errorf("printed configuration loads as\n%s\nnot\n%s", b2, b)
	}
}

// The example of deploy/ stays loadable.
func TestExample(t *testing.T) {
	c, err := Load("../../deploy/server.example.yaml", env(nil))
	if err != nil {
		t.Fatal(err)
	}
	d := Default()
	b1, _ := c.Print()
	b2, _ := d.Print()
	if string(b1) != string(b2) {
		t.Errorf("the example differs from the defaults:\n%s\nwant\n%s", b1, b2)
	}
}

func TestCallbackConfig(t *testing.T) {
	c, err := Load("", env(map[string]string{"INVOCHECK_CALLBACK_SCHEDULE": "1s, 1m", "INVOCHECK_CALLBACK_ALLOW_PRIVATE": "true"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Callback.Schedule) != 2 || c.Callback.Schedule[1].D() != time.Minute || !c.Callback.AllowPrivate || c.Callback.AllowInsecure {
		t.Errorf("%+v", c.Callback)
	}
	if d := Default(); len(d.Callback.Schedule) != 8 || d.Callback.Schedule[7].D() != 24*time.Hour {
		t.Errorf("default schedule %v", d.Callback.Schedule)
	}
	for _, s := range []string{"1s,soon", "1s,-1s"} {
		if _, err := Load("", env(map[string]string{"INVOCHECK_CALLBACK_SCHEDULE": s})); err == nil {
			t.Errorf("schedule %q accepted", s)
		}
	}
	c, err = Load(write(t, "callback:\n  schedule: [5s, 10s]\n  allow_insecure: true\n"), env(nil))
	if err != nil || len(c.Callback.Schedule) != 2 || !c.Callback.AllowInsecure {
		t.Errorf("%+v %v", c.Callback, err)
	}
}

func TestMeasurementConfig(t *testing.T) {
	c, err := Load(write(t, "role: measurement\nmeasurement: {listen: ':9000'}\n"),
		env(map[string]string{"INVOCHECK_MEASUREMENT_SHARED_SECRET": "0123456789abcdef"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Role != RoleMeasurement || c.Measurement.Listen != ":9000" || c.Measurement.SharedSecret != "0123456789abcdef" {
		t.Errorf("%+v", c.Measurement)
	}
	if b, _ := c.Print(); strings.Contains(string(b), "0123456789abcdef") {
		t.Error("the shared secret is printed")
	}
	m := c.Measurement
	if m.BatchSize != 500 || m.BatchInterval.D() != 10*time.Second || m.MaxAge.D() != 7*24*time.Hour || m.MaxEvents != 1_000_000 || m.KeepEvents.D() != 90*24*time.Hour {
		t.Errorf("outbox defaults %+v", m)
	}
	for _, text := range []string{"measurement: {keep_events: 0s}\n", "measurement: {keep_events: 192h}\n"} {
		if _, err := Load(write(t, text), env(nil)); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
	c, err = Load(write(t, "measurement: {batch_size: 50, batch_interval: 2s, max_age: 24h}\n"),
		env(map[string]string{"INVOCHECK_MEASUREMENT_MAX_EVENTS": "1000"}))
	if err != nil {
		t.Fatal(err)
	}
	if m := c.Measurement; m.BatchSize != 50 || m.BatchInterval.D() != 2*time.Second || m.MaxAge.D() != 24*time.Hour || m.MaxEvents != 1000 {
		t.Errorf("outbox settings %+v", m)
	}
	for _, text := range []string{
		"measurement: {batch_size: 0}\n", "measurement: {batch_size: 20000}\n", "measurement: {batch_interval: 1ms}\n",
		"measurement: {max_age: 1s}\n", "measurement: {batch_size: 100, max_events: 10}\n",
		"measurement: {keep_events: 168h}\n", "measurement: {max_age: 720h, keep_events: 720h}\n",
	} {
		if _, err := Load(write(t, text), env(nil)); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestBlobRemoteProviders(t *testing.T) {
	text := `blob:
  default: minio
  providers:
    minio: {type: s3, endpoint: "minio:9000", bucket: invocheck, access_key: "${AK}", secret_key_file: /run/secrets/s3, path_style: true, secure: false}
    sftp: {type: sftp, host: "sftp:22", user: invocheck, password: "${PW}", host_key: "ssh-ed25519 AAAA", root: /upload}
`
	c, err := Load(write(t, text), env(map[string]string{"AK": "access-1", "PW": "pass-word-1"}))
	if err != nil {
		t.Fatal(err)
	}
	m := c.Blob.Providers["minio"]
	if m.AccessKey != "access-1" || m.SecretKeyFile != "/run/secrets/s3" || !m.PathStyle || m.Secure == nil || *m.Secure {
		t.Errorf("%+v", m)
	}
	b, err := c.Print()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "access-1") || strings.Contains(string(b), "pass-word-1") || !strings.Contains(string(b), "/run/secrets/s3") {
		t.Errorf("printed:\n%s", b)
	}
	f := filepath.Join(t.TempDir(), "s")
	os.WriteFile(f, []byte("secret\n"), 0o600)
	if v, err := Secret("", f); err != nil || v != "secret" {
		t.Errorf("Secret file: %q %v", v, err)
	}
	if _, err := Secret("x", f); err == nil {
		t.Error("Secret with both accepted")
	}
}

func TestBlobConfig(t *testing.T) {
	c, err := Load("", env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Blob.Default != "default" || c.Blob.Providers["default"].Type != "fs" {
		t.Errorf("%+v", c.Blob)
	}
	c, err = Load(write(t, "blob:\n  default: arch\n  providers:\n    arch: {type: fs, root: \"${ARCH}\"}\n"), env(map[string]string{"ARCH": "/srv/arch"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Blob.Providers) != 1 || c.Blob.Providers["arch"].Root != "/srv/arch" {
		t.Errorf("%+v", c.Blob)
	}
	for _, text := range []string{
		"blob:\n  default: nope\n",
		"blob:\n  providers:\n    default: {type: ftp}\n",
		"blob:\n  default: 'a b'\n  providers:\n    'a b': {type: fs}\n",
		// sftp without a host key, without credentials, with both forms.
		"blob:\n  providers:\n    default: {type: sftp, host: h, user: u, password: p}\n",
		"blob:\n  providers:\n    default: {type: sftp, host: h, user: u, host_key: k}\n",
		"blob:\n  providers:\n    default: {type: sftp, host: h, user: u, host_key: k, password: p, password_file: /f}\n",
		// s3 without a bucket, without a secret, with a scheme, with a bad prefix.
		"blob:\n  providers:\n    default: {type: s3, endpoint: e, access_key: a, secret_key: s}\n",
		"blob:\n  providers:\n    default: {type: s3, endpoint: e, bucket: b, access_key: a}\n",
		"blob:\n  providers:\n    default: {type: s3, endpoint: 'http://e', bucket: b, access_key: a, secret_key: s}\n",
		"blob:\n  providers:\n    default: {type: s3, endpoint: e, bucket: b, access_key: a, secret_key: s, prefix: ../x}\n",
		// The buffer's provider is checked the same way.
		"buffer:\n  provider: {type: s3, endpoint: e, bucket: b}\n",
		"buffer:\n  provider: {type: ftp}\n",
	} {
		if _, err := Load(write(t, text), env(nil)); err == nil {
			t.Errorf("accepted:\n%s", text)
		}
	}
}

// The gateway's file of deploy/docker-compose.yml stays loadable.
func TestComposeServerFile(t *testing.T) {
	c, err := Load("../../deploy/compose-server.yaml", env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Blob.Providers["minio"].Type != "s3" || c.Blob.Providers["sftp"].Type != "sftp" || c.Blob.Providers["default"].Type != "fs" {
		t.Errorf("%+v", c.Blob.Providers)
	}
}

func TestMetricsConfig(t *testing.T) {
	c, err := Load("", env(map[string]string{"INVOCHECK_METRICS_LISTEN": ":9100", "INVOCHECK_METRICS_TOKEN": "0123456789abcdef"}))
	if err != nil || c.Metrics.Listen != ":9100" || c.Metrics.Token != "0123456789abcdef" || c.Metrics.MaxTenants != 100 {
		t.Errorf("%+v %v", c.Metrics, err)
	}
	if b, _ := c.Print(); strings.Contains(string(b), "0123456789abcdef") {
		t.Errorf("the metrics token is printed:\n%s", b)
	}
	// A worker may serve its metrics on the gateway's default port.
	if _, err := Load("", env(map[string]string{"INVOCHECK_ROLE": "worker", "INVOCHECK_WORKERS_SHARED_SECRET": "0123456789abcdef",
		"INVOCHECK_MEASUREMENT_URL": "http://m:8082", "INVOCHECK_MEASUREMENT_SHARED_SECRET": "0123456789abcdef", "INVOCHECK_METRICS_LISTEN": ":8080"})); err != nil {
		t.Error(err)
	}
}

// jobs.workers and workers.slots of 0 are the default, the CPUs of the
// process from 2 to 4.
func TestDefaultSlots(t *testing.T) {
	if n := DefaultSlots(); n < 2 || n > 4 || n != min(max(runtime.GOMAXPROCS(0), 2), 4) {
		t.Errorf("DefaultSlots %d", n)
	}
	c, err := Load(write(t, "jobs: {workers: 0}\nworkers: {slots: 0}\n"), env(nil))
	if err != nil || c.Jobs.Workers != DefaultSlots() || c.Workers.Slots != DefaultSlots() {
		t.Errorf("workers %d, slots %d, %v", c.Jobs.Workers, c.Workers.Slots, err)
	}
	if c, err = Load(write(t, "jobs: {workers: 7}\nworkers: {slots: 9}\n"), env(nil)); err != nil || c.Jobs.Workers != 7 || c.Workers.Slots != 9 {
		t.Errorf("explicit: workers %d, slots %d, %v", c.Jobs.Workers, c.Workers.Slots, err)
	}
}

// A measurement URL with a path prefix is accepted, and the networks the
// server parses (netip), an IPv4-mapped one of at least 96 bits too.
func TestURLsAndNetworksAccepted(t *testing.T) {
	// A base domain is a host name; a trailing dot and upper case are
	// normalised.
	c, err := Load(write(t, "tenancy: {addressing: subdomain, base_domain: Invoices.Example-1.COM.}\n"), env(nil))
	if err != nil || c.Tenancy.BaseDomain != "invoices.example-1.com" {
		t.Fatalf("base domain: %q, %v", c.Tenancy.BaseDomain, err)
	}
	// A measurement server behind a proxy under a path works.
	if _, err := Load(write(t, "measurement: {url: 'https://m.internal/measure/', shared_secret: 0123456789abcdef}\n"), env(nil)); err != nil {
		t.Fatal(err)
	}
	// The default port is left out as browsers do, the host is lower
	// case; plain http works for localhost or with insecure cookies.
	for in, want := range map[string]string{
		"http: {public_url: 'HTTPS://Invocheck.Example.com:443/'}\n":                                              "https://invocheck.example.com",
		"http: {public_url: 'https://invocheck.example.com:8443'}\n":                                              "https://invocheck.example.com:8443",
		"http: {public_url: 'https://[2001:db8::1]:443'}\n":                                                       "https://[2001:db8::1]",
		"http: {public_url: 'http://localhost:80'}\n":                                                             "http://localhost",
		"http: {public_url: 'http://127.0.0.1:8080'}\n":                                                           "http://127.0.0.1:8080",
		"http: {public_url: 'http://invocheck.lan:8080', insecure_cookies: true}\n":                               "http://invocheck.lan:8080",
		"http: {public_url: 'http://localhost:8080'}\ntenancy: {addressing: subdomain, base_domain: localhost}\n": "http://localhost:8080",
	} {
		c, err := Load(write(t, in), env(nil))
		if err != nil || c.HTTP.PublicURL != want {
			t.Errorf("%q: public_url %q, %v; want %q", in, c.HTTP.PublicURL, err, want)
		}
	}
	f := "http: {trust_proxy: ['10.0.0.0/8', '::ffff:10.0.0.0/104', 'fd00::/8']}\ncallback: {allow_networks: ['::ffff:192.168.0.0/112'], deny_networks: ['169.254.0.0/16']}\n"
	if _, err := Load(write(t, f), env(nil)); err != nil {
		t.Fatal(err)
	}
}

func TestBlobEncryption(t *testing.T) {
	p := write(t, "blob:\n  encryption:\n    active: k1\n    master_keys:\n      k1: {key: '${MK}'}\n      old: {key_file: /run/secrets/old}\n")
	c, err := Load(p, env(map[string]string{"MK": "secret-key"}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Blob.Encryption.On() || c.Blob.Encryption.MasterKeys["k1"].Key != "secret-key" {
		t.Fatalf("%+v", c.Blob.Encryption)
	}
	if out, _ := c.Print(); strings.Contains(string(out), "secret-key") {
		t.Errorf("the master key is printed: %s", out)
	}
	for _, tc := range []struct{ file, want string }{
		{"blob: {encryption: {active: k2, master_keys: {k1: {key: x}}}}\n", "blob.encryption.active"},
		{"blob: {encryption: {active: k1, master_keys: {k1: {}}}}\n", "set key or key_file"},
		{"blob: {encryption: {active: k1, master_keys: {k1: {key: x, key_file: y}}}}\n", "set key or key_file"},
		{"blob: {encryption: {active: 'a b', master_keys: {'a b': {key: x}}}}\n", "id \"a b\""},
		{"blob: {encryption: {active: k1}}\n", "no blob.encryption.master_keys"},
	} {
		if _, err := Load(write(t, tc.file), env(nil)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v, want %q", tc.file, err, tc.want)
		}
	}
}

func TestDatabase(t *testing.T) {
	c, err := Load(write(t, "database: {driver: postgres, dsn: 'postgres://u:hunter2@db/invocheck'}\n"), env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.Driver != DatabasePostgres {
		t.Errorf("driver %q", c.Database.Driver)
	}
	b, err := c.Print()
	if err != nil || strings.Contains(string(b), "hunter2") {
		t.Errorf("the DSN is not masked:\n%s %v", b, err)
	}
	if d := Default().Database.Driver; d != DatabaseSQLite {
		t.Errorf("default driver %q", d)
	}
}

// buffer.provider from the environment, as deploy/ha sets it, with the
// optional secure.
func TestBufferProviderFromEnv(t *testing.T) {
	c, err := Load("", env(map[string]string{
		"INVOCHECK_BUFFER_PROVIDER_TYPE": "s3", "INVOCHECK_BUFFER_PROVIDER_ENDPOINT": "minio:9000",
		"INVOCHECK_BUFFER_PROVIDER_BUCKET": "buffer", "INVOCHECK_BUFFER_PROVIDER_ACCESS_KEY": "a",
		"INVOCHECK_BUFFER_PROVIDER_SECRET_KEY": "s", "INVOCHECK_BUFFER_PROVIDER_SECURE": "false",
		"INVOCHECK_BUFFER_PROVIDER_PATH_STYLE": "true",
	}))
	if err != nil {
		t.Fatal(err)
	}
	p := c.Buffer.Provider
	if p.Type != "s3" || p.Endpoint != "minio:9000" || p.Bucket != "buffer" || !p.PathStyle || p.Secure == nil || *p.Secure {
		t.Errorf("%+v", p)
	}
	if c, err := Load("", env(nil)); err != nil || c.Buffer.Provider.Type != "" {
		t.Errorf("default: %+v, %v", c.Buffer.Provider, err)
	}
	if _, err := Load("", env(map[string]string{"INVOCHECK_BUFFER_PROVIDER_SECURE": "maybe"})); err == nil {
		t.Error("secure: maybe: no error")
	}
}

// An INVOCHECK_ variable that is no key is reported, so the server can
// warn of a typo that Load ignores; keys, the programs' own variables,
// the docs' and the tests' and ${} references of the file are not.
func TestUnknownEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(path, []byte("blob:\n  encryption:\n    master_keys:\n      k1: ${INVOCHECK_MASTER_KEY}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=/bin", "INVOCHECK_HTTP_LISTEN=:1", "INVOCHECK_DATABASE_DNS=x", "INVOCHECK_CONFIG=" + path,
		"INVOCHECK_TEST_PG=x", "INVOCHECK_MASTER_KEY=k", "INVOCHECK_BUFFER_PROVIDER_BUCKET=b", "INVOCHECK_JOBS_WOKRERS=2",
		"INVOCHECK_JOBS_WOKRERS=3", "INVOCHECK_DATABASE_DSN=x", "INVOCHECK_KEY=ick_x", "INVOCHECK_STDNUM_VAT=/x"}
	got := UnknownEnv(path, env)
	if want := []string{"INVOCHECK_DATABASE_DNS", "INVOCHECK_JOBS_WOKRERS"}; !slices.Equal(got, want) {
		t.Errorf("UnknownEnv = %q, want %q", got, want)
	}
	if got := UnknownEnv("", env); !slices.Contains(got, "INVOCHECK_MASTER_KEY") {
		t.Errorf("without the file, INVOCHECK_MASTER_KEY is not reported: %q", got)
	}
}

// TestMailOAuthConfig: the mail providers are microsoft and google, each
// with a client id, one way to give its secret and https endpoints.
func TestMailOAuthConfig(t *testing.T) {
	for name, c := range map[string]struct {
		oauth map[string]MailOAuth
		want  string
	}{
		"ok":         {map[string]MailOAuth{"microsoft": {ClientID: "id", ClientSecret: "s", Tenant: "contoso.example"}, "google": {ClientID: "g", ClientSecretFile: "/run/secrets/g"}}, ""},
		"unknown":    {map[string]MailOAuth{"yahoo": {ClientID: "id"}}, "mail.oauth.yahoo: the providers are microsoft and google"},
		"no client":  {map[string]MailOAuth{"google": {}}, "mail.oauth.google.client_id is required"},
		"both":       {map[string]MailOAuth{"google": {ClientID: "id", ClientSecret: "s", ClientSecretFile: "f"}}, "client_secret or client_secret_file"},
		"http token": {map[string]MailOAuth{"microsoft": {ClientID: "id", TokenURL: "http://login.example/token"}}, "token_url"},
		"bad tenant": {map[string]MailOAuth{"microsoft": {ClientID: "id", Tenant: "a/b"}}, "tenant"},
	} {
		cfg := Default()
		cfg.Mail.OAuth = c.oauth
		err := cfg.Validate()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	cfg := Default()
	cfg.Mail.OAuth = map[string]MailOAuth{"google": {ClientID: "id", ClientSecret: "very-secret"}}
	out, err := cfg.Print()
	if err != nil || strings.Contains(string(out), "very-secret") {
		t.Errorf("printed configuration shows the client secret: %v\n%s", err, out)
	}
}

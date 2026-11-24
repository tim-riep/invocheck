# invocheck server: design

This document is the design of the invocheck server: an HTTP service that
checks e-invoices with the invocheck library for several tenants, in three
processing modes, with web panels, measurements and pluggable storage. It
records the requirements, the architecture, the decisions taken where the
requirements leave room, and the order in which the server is built.

Status: M1 (server skeleton and synchronous API), M2 (persistence,
tenants, users, API keys), M3 (asynchronous jobs with polling), M4
(asynchronous jobs with callback), M5 (panel foundation and tenant
panel), M6 (admin panel), M7 (OIDC per tenant), M8 (shared mode), M9
(measurement store and statistics), M10 (workers and the gateway), M11
(durable outbox), M12 (retention, filesystem provider), M13 (SFTP and
S3 providers) and M14 (hardening and release) are done. A review after
M14 fixed the findings R1 to R6, a second review S1 to S6, a third
T1 to T3, a fourth U1 to U4 and a second lane beside it V1 to V6, a
fifth W1 to W6, a sixth X1 to X5 with a second lane Y1 to Y5, a
seventh Z1 to Z5, an eighth Q1 to Q5, a ninth P1 to P4 and a tenth
O1 and on (all at the end of section 5). Prometheus metrics for every
role are done as well (2.14; "Metrics" in section 5), fair scheduling
of the jobs between tenants with limits per tenant ("Tenant fairness and
limits" in section 5), and .deb and .rpm packages with a system user and
socket activation ("Linux packages" in section 5).
Milestones are listed at the end with their status; each milestone
updates this document where it changes a decision, and section 5 records
where the build deviates from the design.

## 1. Requirements

The product owner's wish list, translated from German (the German original
is authoritative; section 1.2 sums it up in German):

1. **Processing modes.** (a) synchronous: POST an invoice, the result is the
   response; (b) asynchronous with polling: POST returns a job id, the
   client fetches status and result later; (c) asynchronous with callback:
   POST with a callback URL, the server POSTs the result there when done,
   with retries and backoff, an HMAC signature header and a per-tenant
   secret.
2. **Multi-tenancy.** Each tenant is addressed, configurable per
   deployment, either by a URI path prefix (`/tenantabc/...`) or by a
   subdomain (`tenantabc.example.com`).
3. **Buffering.** Calls and results are kept on the server for a
   configurable time so asynchronous clients can fetch them; expired
   entries are purged.
4. **Authentication per tenant.** Username and password (local users,
   strong hashing), API keys for machine clients, and per tenant optionally
   OIDC (authorization code with PKCE, discovery, configurable issuer,
   client id and secret, scopes and claim mapping).
5. **Tenant panel.** A web panel for the tenant's settings: users, API
   keys, OIDC configuration, callback secret, defaults, retention view.
6. **Admin panel.** A web panel to manage tenants: create, edit, disable,
   addressing, authentication settings, retention.
7. **Shared mode.** A shared entry point where the tenant is determined
   from the user's e-mail domain; the admin manages the mapping domain to
   tenant.
8. **Statistics.** In the admin panel, per processing mode (sync,
   async-poll, async-callback), per tenant and over time: the number of
   documents checked. A document is counted by the key seller identifier
   (VAT identifier BT-31, or else the tax registration number BT-32) plus
   invoice number (BT-1). The same key uploaded twice counts once. If the
   fields are missing the document is "not countable" and is shown as such
   separately. Also count by verdict where cheap.
9. **Multi-backend.** Several worker instances do the validation; a main
   instance acts as reverse proxy and load balancer in front of them
   (health checks, failover). Roles per process: all-in-one, gateway (proxy,
   panels, API), worker, measurement. The measurement server can run
   standalone.
10. **Batched measurements.** Workers report measurements asynchronously to
    the measurement server in batches. Delivery is best effort, but unsent
    batches are kept in a durable local queue on disk and retried, in case
    it is really a network problem; idempotent batch ids so retries do not
    double count.
11. **Retention.** An admin can switch on, per tenant, that invoices and
    reports are kept for X days. The storage used is shown in the admin
    panel, per tenant and in total.
12. **Storage providers.** Pluggable: filesystem, SFTP and S3 (S3
    compatible, such as MinIO) to start with.

Earlier asks: runs on Linux (systemd unit, static binary) and in Docker
(hardened multi-stage Dockerfile, non-root, docker-compose example with
gateway, two workers, measurement, MinIO and an SFTP server); `/healthz`;
request size limits; timeouts; graceful shutdown; XML security (no entity
expansion, bounded memory); structured logging; configuration by file and
environment.

Technical guidance: cgo stays off. Well-known Go dependencies are allowed
where they save work and risk. The panels are server-rendered
`html/template` with embedded static assets, no JavaScript build step. The
server lives in its own package tree so the core library stays light. The
licences tool keeps `THIRD_PARTY_NOTICES.md` complete. Security: CSRF
protection, secure cookies, tenant isolation tests, no secrets in logs,
SSRF safeguards for callback URLs.

### 1.2 Die Wünsche auf Deutsch, zusammengefasst

Der Server prüft Rechnungen synchron (Antwort in der Response), asynchron
mit Abholen (Job-ID, Status und Ergebnis später abrufen) und asynchron mit
Rückruf (Callback-URL, signierte Zustellung mit Wiederholung). Er ist
mandantenfähig; der Mandant steht je nach Installation im Pfad oder in der
Subdomain. Aufrufe und Ergebnisse werden eine einstellbare Zeit
vorgehalten und danach gelöscht. Je Mandant gibt es Benutzer mit Passwort,
API-Schlüssel für Maschinen und wahlweise OIDC. Ein Mandantenportal
verwaltet die Einstellungen des Mandanten, ein Adminportal die Mandanten.
Im geteilten Modus bestimmt die E-Mail-Domäne den Mandanten. Das
Adminportal zeigt Statistiken je Verarbeitungsart, Mandant und Zeitraum:
gezählt wird je Dokument (USt-IdNr. oder Steuernummer des Verkäufers plus
Rechnungsnummer, Dopplungen zählen einmal; ohne diese Felder "nicht
zählbar"). Mehrere Worker prüfen, ein Hauptserver verteilt (Reverse Proxy,
Health-Checks, Failover); die Rollen sind je Prozess wählbar, der
Messserver auch allein. Worker melden Messungen gebündelt und asynchron;
Verluste sind hinnehmbar, aber nicht gesendete Pakete bleiben lokal auf
Platte und werden wiederholt, mit idempotenten Paket-IDs. Ein Admin kann je
Mandant einschalten, dass Rechnungen und Berichte X Tage aufbewahrt werden;
der belegte Speicher wird je Mandant und gesamt angezeigt. Speicher sind
austauschbar: Dateisystem, SFTP, S3.

## 2. Architecture

### 2.1 Roles

One binary, `invocheck-server`, with the role chosen by configuration
(`role:` or `INVOCHECK_ROLE`):

| Role | Serves | Holds |
|---|---|---|
| `all-in-one` | API, panels, checks in-process, measurement in-process | the main database, the job buffer, the measurement database |
| `gateway` | API, panels, reverse proxy to workers | the main database, the job buffer, a measurement outbox |
| `worker` | the internal check endpoint only | a measurement outbox |
| `measurement` | the measurement ingest API and nothing else | the measurement database |

`all-in-one` is `gateway` with one in-process worker and an in-process
measurement store: the same code paths, wired without HTTP. It is the
default and what a single `docker run` or a single systemd unit gives.
A gateway with an in-process worker and remote workers is allowed too
(`workers.local: true` next to `workers.remote: [...]`), for small setups
that grow.

```
                 clients (API keys)          browsers (panels, OIDC)
                        \                        /
                   TLS reverse proxy (http.trust_proxy)
                                   |
        +--------------------------v---------------------------+
        | gateway / all-in-one  :8080                          |
        |  httpx: request id, log, body limit, real client     |
        |  tenancy: path or subdomain -> tenant | admin | shared|
        |  auth: API key (+ rate_per_key) | session + CSRF      |
        |  api, panel, admin, shared;  jobs (queue in memory)  |
        |  main.db, buffer/, retention -> blob providers       |
        +-----+----------------------------+-------------------+
              | in process or              | outbox.db, batches
              | POST /internal/v1/check    | POST /measure/v1/batches
        +-----v------+  +------------+   +-v------------------+
        | worker :8081|  | worker ... |   | measurement :8082  |
        | outbox.db   |  |            |-->| measure.db         |
        +-------------+  +------------+   +--------------------+
```

In the all-in-one role the worker and the measurement store are in the
same process; the outbox is used whenever `measurement.url` is set.

### 2.2 Module and packages

The server is a Go module of its own, `server/`, module path
`github.com/tim-riep/invocheck/server`, with a `replace` to `..` like the
desktop app. The root module keeps only go-xslt and x/text; `go get
github.com/tim-riep/invocheck` pulls none of SQLite, OIDC, SFTP or S3.
`go test ./...` at the root keeps testing the library; the server is tested
with `cd server && go test ./...`, and the release pipeline runs both.

```
server/
  cmd/invocheck-server/   main: flags, config, role wiring, subcommands
  config/                 configuration: file (YAML) + environment, validation, defaults
  httpx/                  shared HTTP plumbing: server with timeouts, middleware
                          (request id, logging, size limit, recover), /healthz
  tenancy/                tenant resolution (path, subdomain, shared), context helpers
  store/                  SQLite (modernc.org/sqlite), embedded migrations, repositories
  auth/                   password hashing (argon2id), sessions, API keys, CSRF,
                          OIDC (go-oidc + oauth2), authorisation (roles)
  api/                    the public JSON API: sync check, jobs, reports
  jobs/                   job lifecycle, in-process queue, buffer, expiry sweeper
  callback/               delivery of results to callback URLs: HMAC, retries, SSRF guard
  checker/                the check itself: library call, document key extraction,
                          the Worker interface with local and remote implementations
  proxy/                  gateway side: worker pool, health checks, load balancing
  workerapi/              worker side: the internal HTTP endpoint
  measure/                measurement model, key hashing, batches,
                          outbox (durable queue), client, ingest server, stats queries
  blob/                   the Store interface and providers: fs, sftp, s3
  retention/              archiving of invoices and reports, purge, usage
  panel/                  html/template panels (tenant, admin, shared), embedded
                          templates and static assets
  deploy/                 Dockerfile, docker-compose.yml, example config
  deploy/linux/           systemd unit and socket, sysusers/tmpfiles, nfpm
                          config and package.sh (.deb, .rpm, tarball)
```

### 2.3 Data model

All server state lives in SQLite (modernc.org/sqlite, pure Go, WAL mode,
one writer). The gateway holds `main.db`, the measurement server
`measure.db`, each worker and gateway an `outbox.db`. Migrations are SQL
files embedded in `store/migrations`, applied in order on start and
recorded in `schema_version`.

Main database (`main.db`):

- `tenants(id, slug UNIQUE, name, enabled, language, key_prefix UNIQUE, created_at,
  retention_days, blob_provider, callback_secret, settings_json)`. The
  callback secret is stored as is, since the server must use it to sign
  (decision D7); the database file is protected by its permissions.
- `tenant_domains(domain PK, tenant_id, created_at)`: the mapping of shared mode.
- `users(id, tenant_id NULL for platform admins, email UNIQUE per tenant,
  password_hash, role: owner|member|admin, enabled, oidc_subject,
  created_at, last_login_at)`.
- `sessions(id, user_id, tenant_id, csrf_token, created_at, expires_at,
  last_seen_at, ip, user_agent)`.
- `api_keys(id, tenant_id, name, key_hash UNIQUE, hint, created_at,
  last_used_at, expires_at, revoked_at)`; the key prefix is the tenant's
  (`tenants.key_prefix`), `hint` the last four characters of the key.
- `oidc_configs(tenant_id PK, enabled, issuer, client_id, client_secret,
  scopes, email_claim, name_claim, groups_claim, allowed_groups,
  auto_provision)`.
- `jobs(id, tenant_id, mode: sync|poll|callback, state, language,
  input_size, input_name, created_at, started_at, finished_at,
  expires_at, verdict, valid, format, en16931, cius, duration_ms,
  error, callback_url, result_path)`.
- `callback_deliveries(id, tenant_id, job_id UNIQUE, state:
  pending|delivered|failed, attempts, next_at, last_at, last_status,
  last_error, created_at, done_at)`.
- `archives(id, tenant_id, job_id, provider, key_prefix, files, objects,
  size_bytes, mode, input_name, verdict, created_at, expires_at,
  UNIQUE (tenant_id, job_id))` and `usage(tenant_id PK, bytes, objects,
  updated_at)`.
- `tenant_daily(tenant_id, day, checks, PRIMARY KEY (tenant_id, day))`:
  the checks of each tenant per UTC day, for the daily quota and the
  usage in the panels (the limits themselves are in `settings_json`).

Measurement database (`measure.db`):

- `batches(id PK, source, received_at, events)`: every batch id seen; a
  second batch with the same id is acknowledged and ignored.
- `events(id, batch_id, tenant_id, mode, at, key_hash NULL, countable,
  verdict, format, worker, check_id NULL)`: one row per check; `check_id`
  (the job id, unique per tenant, version 2 of the schema) makes a check
  reported twice count once (review P2). Events and batch ids older than
  `measurement.keep_events` (90 days; 0 keeps them) are deleted hourly;
  `documents` and `daily` stay, so the statistics and the "counts once"
  of a key are not affected (review T3).
- `documents(tenant_id, key_hash, first_at, PRIMARY KEY (tenant_id,
  key_hash))`: the distinct documents; inserted with `ON CONFLICT DO
  NOTHING`, so a repeated key counts once.
- `daily(tenant_id, day, mode, verdict, checks, documents, uncountable)`:
  a rolled-up table maintained on ingest, the source of the statistics
  pages. Documents are counted the day the key is first seen.

Outbox database (`outbox.db` in the data directory of the reporting
process): `outbox_events(id, batch_id NULL, created_at, payload_json)` and
`outbox_batches(id PK, created_at, attempts, next_at, last_error)`.

### 2.4 Tenant resolution

`config.tenancy.addressing` is `path` (default) or `subdomain`:

- `path`: the first path segment is the tenant slug:
  `/{slug}/api/v1/...`, `/{slug}/panel/...`. The first segments `admin`,
  `shared`, `healthz`, `internal`, `measure` and `static` are reserved and
  no slug may use them.
- `subdomain`: `config.tenancy.base_domain` is required; the slug is the
  label before it (`{slug}.example.com`). `admin.example.com` is the admin
  panel and the bare base domain the shared entry point. The paths below
  the host are the same as in path mode without the slug. Behind a proxy,
  the `Host` header is used; `X-Forwarded-Host` only when
  `http.trust_proxy` names the proxy's network.

A slug is a DNS label, `^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`, unique,
immutable once created (the admin can rename the tenant, not the slug;
decision D2). Resolution puts the tenant into the request context; every
repository method takes the tenant id and every query is scoped by it.
A disabled tenant answers 404 to everything but the admin panel.
Before the resolution, a path with dot segments or doubled slashes is
redirected (308, the query kept) to its clean form, so `..` cannot step
from one tenant's prefix into another's and the inner routers never
redirect without the prefix (review R3).

The admin panel is `/admin/...` (path mode) or `admin.{base}` (subdomain
mode); the shared entry point `/shared/...` or the base domain.

### 2.5 Public API

All under the tenant prefix. Requests carry an API key (`Authorization:
Bearer ick_...`) or a panel session (for the panel's upload form).

| Method and path | Mode | Effect |
|---|---|---|
| `POST /api/v1/check` | sync | body: the invoice XML (`application/xml`, or `multipart/form-data` with field `invoice`). Query or header: `lang=de|en`, `html=1`. Response 200 with the JSON report (`invocheck.Report` plus `id`, `verdict`, `explanation`; with `html=1` the HTML is in `html`, or `Accept: text/html` returns the page) |
| `POST /api/v1/jobs` | poll | same body; 202 with `{id, status: "queued", url}`. `callback_url` (query, form field, or header `X-Callback-Url`) makes it a callback job |
| `GET /api/v1/jobs/{id}` | poll | the job: state, timestamps, and the report when done |
| `GET /api/v1/jobs/{id}/report.html` | poll | the HTML report |
| `GET /api/v1/jobs/{id}/invoice.xml` | poll | the input, while buffered |
| `DELETE /api/v1/jobs/{id}` | poll | drops the job and its buffer |
| `GET /api/v1/jobs` | poll | the tenant's jobs, newest first, paged |

Sync checks are also recorded as jobs (state `done`, mode `sync`) so the
buffer and the retention view include them; the response does not wait for
anything but the check. A sync request that would exceed
`http.sync_timeout` (default 60 s) answers 503 with a hint to use a job.

Errors are JSON `{error: {code, message}}` with the HTTP status; 413 for a
body over the limit, 415 for a content type that is not XML, 401/403 for
auth, 404 for a job of another tenant (never 403: existence is not leaked).

### 2.6 Job lifecycle

```
          POST /jobs                   worker picks it          check done
client ───────────────▶ queued ───────────────────▶ running ──────────────▶ done
                           │                            │                     │
                           │ worker unreachable, retried│ check error         │ callback mode:
                           │ (the check is idempotent)  ▼                     ▼
                           │                          failed            delivering ──▶ delivered
                           │                                                  │
                           │ expires_at passed while queued ──▶ failed (callback: delivering)
                           │
                           └── expires_at passed, done or failed ──▶ expired ──┴──▶ purged (rows deleted,
                                                                                        buffer files removed)
```

- The gateway keeps an in-memory queue fed from the `jobs` table (on start
  it re-queues every `queued` and `running` job, as a crash may have lost
  them; checks are pure so a repeat is harmless). Concurrency is bounded:
  `jobs.workers` in-process slots in all-in-one, and the number of healthy
  remote workers times `workers.slots_per_worker` with a gateway.
- The buffer: input and results are files under `data_dir/buffer/{tenant}/
  {job}/` (`invoice.xml`, `report.json`, `report.html`), the row in `jobs`.
  `expires_at = finished_at + buffer.ttl` (default 24 h; per-tenant
  override `settings.buffer_ttl`). A sweeper runs every `buffer.sweep`
  (default 5 min) and deletes expired rows and files; a GET of an expired
  job is 410.
- Job ids are 128-bit random, base32 without padding (26 chars). They are
  unguessable; the tenant scope is checked anyway.
- `failed` means the server could not check (the library returned an error:
  only a cancelled context, or no worker answered within
  `jobs.max_attempts`), or that the job was still queued at its expiry
  (U4 in section 5). An invalid invoice is `done` with verdict
  `invalid`, like the CLI.

### 2.7 Callbacks

A callback job, when done or failed, gets a `callback_deliveries` row,
inserted in the transaction that ends the job (so a crash cannot lose
it). The delivery loop (package `callback`) POSTs the JSON of `GET
/jobs/{id}` (with the report, without HTML and without the `callback`
state; the HTML can be fetched while buffered) to the callback URL with:

```
Content-Type: application/json
X-Invocheck-Job: <job id>
X-Invocheck-Attempt: <n>
X-Invocheck-Timestamp: <unix seconds>
X-Invocheck-Signature: v1=<hex HMAC-SHA256 of "<timestamp>.<body>" with the tenant's callback secret>
```

A 2xx within `callback.timeout` (10 s) is delivered. Anything else (a
redirect included) is retried: the first attempt is made at once, one
more after each wait of `callback.schedule` (30 s, 2 min, 10 min, 30 min,
2 h, 6 h, 12 h, 24 h: 9 attempts over about 45 hours), then the delivery
is `failed`; the row keeps the last status and error, visible via GET
(`callback` in the job's JSON) and later in the panel. Retries survive a
restart (they are rows; the loop polls the table every second and is
woken when a callback job ends). At most `callback.concurrency` (4)
attempts run at once. Each tenant first gets up to half of them (at
least one); deliveries beyond a tenant's half take only slots that are
free (V5). So a tenant alone uses every slot, and a tenant whose receiver
hangs until the timeout makes another tenant's delivery wait at most for
one attempt to end, not for its whole backlog. The tenant's secret is set with `tenant
set-callback-secret` (generated, shown once, replaceable; the tenant panel
in M5); without a secret, callback jobs are refused with 400.

SSRF guard (`callback.allow_private`, default false): the URL must be
`https` (`http` only with `callback.allow_insecure`), at most 2048 bytes,
without user information or fragment; the host is resolved before every
attempt and every address must be public (not loopback, link-local (the
metadata services), private, unique-local, multicast, unspecified,
CGNAT, benchmarking, documentation, reserved, or the IPv6 prefixes that
embed IPv4 addresses: NAT64, 6to4, Teredo, the IPv4-compatible and
SIIT forms in `::/8`, and the old site-local `fec0::/10`); one non-public address
refuses the host. `callback.allow_networks` (CIDRs) allows single
internal networks without `allow_private`, and `callback.deny_networks`
refuses networks also with either; a deny wins. The client dials the resolved addresses (in order), so
DNS cannot change between check and connect, with TLS verified against
the URL's host; no proxy from the environment; no keep-alive (every
attempt resolves afresh); redirects are not followed; the response body
is read up to 64 KiB and discarded. A per-tenant allow list of hosts
(`settings.callback_hosts`; `.example.com` allows subdomains) restricts
further; it is set with `tenant set-callback-hosts` until the admin panel
exists. The URL is checked at submission (scheme, form, allowed hosts, IP
literals) and again, with resolution, at every attempt.

### 2.8 Authentication and authorisation

- **Passwords:** argon2id (`golang.org/x/crypto/argon2`), 64 MiB, 3
  passes, parallelism 2, 16-byte salt, encoded as the PHC string, with
  parameters in the hash so they can be raised later. Login is rate limited
  per user and per IP (token bucket, in memory). At most four argon2id
  computations run at once (`auth.HashSlots`, 256 MiB at the defaults);
  more wait, so a burst of logins from many addresses cannot exhaust the
  memory. A login for an unknown user, or for one without a password
  (signed up by OIDC), still spends one verification.
- **Sessions:** cookie `__Host-invocheck_session` (`Secure`, `HttpOnly`,
  `SameSite=Lax`, `Path=/`), value a 256-bit random id; the row holds the
  user, the tenant and a CSRF token. Idle timeout 12 h, absolute 7 days.
  Behind plain HTTP in development, `http.insecure_cookies: true` drops
  `Secure` and the `__Host-` prefix, and the log warns on every start.
- **CSRF:** every form carries the session's CSRF token in a hidden field
  and every state-changing panel request must send it (synchroniser
  token). API requests with an API key are not cookie-authenticated and
  need no token; the API ignores cookies.
- **API keys:** `ick_<8 char tenant prefix>_<32 random base62>`; shown once
  at creation; stored as SHA-256; looked up by the hash; `last_used_at`
  updated at most once a minute. Keys belong to one tenant and can expire
  and be revoked.
- **Roles:** per tenant `owner` (manages users, keys, OIDC, secret) and
  `member` (uploads, reads jobs). Platform `admin` users (tenant NULL) use
  the admin panel only; they are created with `invocheck-server admin
  create-admin` and can impersonate no tenant (they see settings and
  statistics, not invoices; decision D9).
- **OIDC:** per tenant, `coreos/go-oidc/v3` + `golang.org/x/oauth2`.
  Discovery from the issuer, authorization code with PKCE (S256) and a
  state and nonce in a short-lived cookie; redirect URI `{tenant prefix}/
  panel/oidc/callback`. The ID token's `email_claim` (default `email`) must
  be present and verified (`email_verified` if present); the user is found
  by `(tenant, email)` or `(tenant, oidc_subject)`; with `auto_provision`
  a missing user is created as `member`; `allowed_groups` against
  `groups_claim` can restrict. Passwords stay possible next to OIDC unless
  the tenant sets `password_login: false`.
- **Shared mode:** `/shared/login` asks for the e-mail address, looks the
  domain up in `tenant_domains`, and redirects to that tenant's login with
  the address prefilled (OIDC start if the tenant has OIDC, else the
  password form). An unknown domain gets the same neutral message as a
  wrong password. `/shared/api/v1/...` accepts API keys: the key names the
  tenant, so machine clients that do not know the tenant slug can use one
  URL.

### 2.9 Panels

`html/template` with templates and CSS embedded (`embed.FS`), one
stylesheet, no JavaScript needed; a little progressive enhancement is
allowed as plain embedded JS without a build step. Pages, all under the
tenant prefix `/panel/`:

- Tenant: dashboard (recent jobs, verdicts), upload (sync check in the
  browser with the HTML report), jobs (the buffer and the retention view,
  with download of invoice and report while kept), users, API keys, OIDC,
  callback secret, defaults (language, buffer TTL within the admin's cap).
- Admin `/admin/`: tenants (create, edit name, enable/disable, retention
  days and storage provider, auth settings: password login, OIDC allowed,
  buffer TTL cap), domain mappings, statistics (per mode, per tenant, per
  day/week/month, countable and not countable, by verdict), storage usage
  (per tenant and total), workers (health, in-flight), measurement
  (outbox depth, last delivery).

The language of the panels follows the tenant default and the user's
`Accept-Language`, German and English, with texts in a map like the CLI.

### 2.10 Gateway, workers, internal protocol

The gateway forwards a check to a worker over HTTP:

```
POST {worker}/internal/v1/check
Authorization: Bearer <workers.shared_secret>
X-Invocheck-Tenant: <tenant id>      (for the measurement)
X-Invocheck-Mode: sync|poll|callback (for the measurement)
X-Invocheck-Check: <job id>          (the measurement counts it once)
X-Invocheck-Lang: de|en
X-Invocheck-HTML: 1|0
Content-Type: application/xml
<invoice>
```

The worker answers 200 with a JSON envelope `{report: <invocheck.Report
JSON>, html: <base64 or absent>, key: {countable, hash}}` or 5xx. Workers
have `GET /internal/v1/healthz` (200 when the checker is compiled and
in-flight checks are below the slot limit) and `GET /internal/v1/stats`.

The pool (`proxy`): the gateway polls every worker's healthz every
`workers.health_interval` (5 s); three failures mark it down, one success
up. A check goes to the healthy worker with the fewest in-flight requests
(ties: round robin). A connection error, a 502/503, or an answer cut off
by a broken connection (review P4) is retried on another worker, up to `workers.attempts` (3); a timeout
(`workers.check_timeout`, default 120 s, so the gateway bounds a 4000-line
invoice) is not retried and the job fails. The shared secret is required
in the worker's configuration; the worker listens on a separate port and
should not be exposed. Workers hold no tenant data, only the outbox.

Measurement happens on the worker (requirement 10): the worker extracts
the document key from `Report.BillingDocument` after the check and appends
an event to its outbox, with tenant and mode from the headers. In
all-in-one and in a gateway with a local worker, the local worker does the
same; its outbox client talks to the in-process measurement store without
HTTP.

### 2.11 Measurements: key, batches, durable queue

**Key.** From the BillingDocument (the XML the mapping writes, see
`schema/`): `/BillingDocument/Seller/VATIdentifier` (BT-31), or else
`/BillingDocument/Seller/TaxRegistrationIdentifier` (BT-32), and
`/BillingDocument/DocumentNumber` (BT-1). Values are trimmed, upper-cased,
and spaces, dots and hyphens are removed from the identifier (the library's
VAT check accepts them, so `DE 123` and `DE123` are the same seller). The
key is `sha256(tenant_id + "\x00" + "VAT:" | "TAX:" + identifier + "\x00" +
number)`, hex. Only the hash leaves the worker: the measurement database
holds no seller identifier or invoice number. An invoice without both
identifiers, without a number, or that could not be mapped (no
BillingDocument, `Format` unknown) is `countable: false`.

Fixtures for the key: the valid documents of `tests/scenarios` in the
library (see README) have a key of BT-31 (most), of BT-32 only
(`small-business`) or none (`not-countable`); the UBL and the CII of one
scenario share a key and are the duplicates that must count once.
`tests/scenarios/keys.txt` lists them (document, VAT or TAX, identifier,
number, tab-separated; `-` for none) for the measurement tests.
`handwritten-prefixes` writes the VAT identifier as `DE 314 159 262`: after
normalisation it is the seller of `reverse-charge` (`DE314159262`), with
another number. `resend-duplicate` is `foreign-currency-vat` sent again with
`DE 987 654 328` and the number in lower case: after normalisation it has
the same key, and `TestKeysOfScenarios` records all valid scenario checks
in a store and expects one document per normalised key. `self-billing`
is a second document counted by BT-32 only. `resend-tax-number` does the
same for a key of BT-32: the credit note of
`xrechnung-collective-credit-note` sent again with the tax number
`25 / 200 / 12345` instead of `25/200/12345` and the number in lower case
counts once (normalisation drops the spaces, but keeps the slashes). `debit-note-interest` shows a
limit of the key: a debit note not subject to VAT (O) must not carry the
seller's VAT identifier (BR-O-02), so its key is built from the tax
number, while the seller's invoices are keyed by the VAT identifier. That
counts nothing twice (the debit note has a number of its own), but the
key does not identify a seller across documents; the server never groups
by seller, so the key stays as specified (BT-31, else BT-32).

**Events** carry: tenant id, mode, time (UTC, truncated to the minute),
countable, key hash (if countable), verdict, format, worker id. As JSON
(`measure.Event`): `{"tenant", "mode", "at" (Unix seconds), "countable",
"key" (64 lower-case hex digits, only if countable), "verdict", "format",
"worker"}`; `at` lies between 2000 and the end of 9999, else the event
is refused (Z5). The tenant id enters the hash as its decimal digits, the
parts are separated by NUL bytes; the number keeps its inner characters
(`2026-041` and `2026041` may be two invoices), only the identifier loses
spaces, dots and hyphens.

**Outbox** (`measure/outbox`): an SQLite file `outbox.db` in the data
directory of the process that checks (a worker, or all-in-one, where the
sink is the measurement store of the same process). `Append` inserts the event in its own transaction (durable
before the check's response is sent, see decision D11). A batcher closes a
batch when it holds `measure.batch_size` (500) events or
`measure.batch_interval` (10 s) has passed since the first event: it
assigns a batch id (UUID v4) to those events and inserts the batch row.
The sender posts open batches in order: `POST {measurement}/measure/v1/
batches` with `Authorization: Bearer <measure.shared_secret>` and body
`{id, source, events: [...]}`. 200 or 409 (already seen) deletes the batch
and its events. 400, 413 or 422 (the server refuses the content, for
example after a version skew) drops the batch at once with an error in the
log and in the dropped count: a retry cannot succeed, and keeping it would
hold every later batch back for `max_age` (review R1). Any other outcome
(a network error, 401, 5xx) schedules a retry with exponential
backoff from 5 s to 10 min, with jitter, forever while the batch is younger
than `measure.max_age` (7 days); older batches are dropped with a warning,
which is the "best effort". The outbox is capped at `measure.max_events`
(1 million); beyond it the oldest batches are dropped first. Nothing about
the outbox blocks a check.

**Ingest** (`measure/server`): checks the bearer, inserts the batch id
(`INSERT OR IGNORE`); if it was known, answers 409 and does nothing; else
inserts the events, upserts `documents` and updates `daily` in one
transaction and answers 200. So a retry of a batch counts nothing twice,
and a crash between insert and commit counts nothing at all.

**Statistics** come from `daily`, with the measurement store queried by
the admin panel: in all-in-one directly, with a standalone measurement
server through `GET /measure/v1/stats?from=&to=&group=mode|tenant|day`
with the same bearer. Tenant names come from the main database; the
measurement database knows ids only.

### 2.12 Retention and storage

`blob.Store` is the interface:

```go
type Store interface {
    Put(ctx context.Context, key string, r io.Reader, size int64) error
    Get(ctx context.Context, key string) (io.ReadCloser, int64, error)
    Delete(ctx context.Context, key string) error
    List(ctx context.Context, prefix string) iter.Seq2[Object, error] // key, size, modified
    Close() error
}
```

Providers: `fs` (a root directory; keys are cleaned and must not escape
it), `sftp` (`github.com/pkg/sftp` over `golang.org/x/crypto/ssh`, password
or key auth, the host key pinned in the configuration, a root directory),
`s3` (`github.com/minio/minio-go/v7`: endpoint, region, bucket, access
key, secret, path style for MinIO). Providers are named in the
configuration (`blob.providers: {name: {type, ...}}`); the admin picks one
per tenant (`default` if none). Credentials are in the configuration or
the environment, never in the database or the panels.

Retention: when `retention_days > 0` for a tenant, a finished job's
`invoice.xml`, `report.json` and `report.html` are copied from the buffer
to the provider under `{tenant slug}/{yyyy}/{mm}/{dd}/{job id}/...` and an
`archives` row records the sizes. The retention sweeper (hourly) deletes
archives past `created_at + retention_days` and updates `usage`. The
tenant panel lists archives and serves downloads through the gateway; the
admin panel shows `usage` per tenant and the total, and a "recount" button
that lists the provider (`List`) to reconcile. When retention is switched
off, existing archives stay until their date (decision D13).

### 2.13 Configuration

One YAML file (`-config /etc/invocheck/server.yaml`,
`gopkg.in/yaml.v3`), every key overridable by an environment variable
`INVOCHECK_` + the path in upper case with `_` (`http.listen` →
`INVOCHECK_HTTP_LISTEN`). Secrets may be given as `${ENV}` references in
the file or as `*_file` keys pointing to files (for Docker secrets). The
server prints the effective configuration on `-print-config` with secrets
masked. Main keys:

```yaml
role: all-in-one            # gateway | worker | measurement
data_dir: /var/lib/invocheck
http:
  listen: :8080
  read_header_timeout: 10s
  read_timeout: 60s          # body of the largest allowed upload
  write_timeout: 180s
  idle_timeout: 120s
  max_body: 64MiB            # also Options.MaxInputSize of the library
  max_uploads: 8             # large bodies at once; beyond 503 busy (review R2, W4)
  sync_timeout: 60s
  trust_proxy: []            # CIDRs whose X-Forwarded-* are believed
  insecure_cookies: false
  public_url: https://invocheck.example.com
tenancy:
  addressing: path           # subdomain
  base_domain: ""
jobs: {workers: 2, queue: 1000, check_timeout: 120s, max_attempts: 3, no_worker_wait: 10m}
buffer: {ttl: 24h, sweep: 5m}
callback: {timeout: 10s, allow_private: false, allow_insecure: false,
           schedule: [30s, 2m, 10m, 30m, 2h, 6h, 12h, 24h]}
workers:
  local: true
  remote: []                 # ["http://worker1:8081", ...]
  shared_secret: ${INVOCHECK_WORKERS_SECRET}
  listen: :8081              # worker role
  slots: 4                   # worker role: concurrent checks
  health_interval: 5s
measurement:
  url: ""                    # empty: in-process (all-in-one)
  shared_secret: ${INVOCHECK_MEASURE_SECRET}
  listen: :8082              # measurement role
  batch_size: 500
  batch_interval: 10s
  max_age: 168h
  keep_events: 2160h         # events and batch ids in measure.db (review T3)
blob:
  providers:
    default: {type: fs, root: /var/lib/invocheck/archive}
    minio:   {type: s3, endpoint: minio:9000, bucket: invocheck, access_key: ..., secret_key: ..., path_style: true}
    sftp:    {type: sftp, host: sftp:22, user: invocheck, key_file: /run/secrets/sftp_key, host_key: "ssh-ed25519 AAAA...", root: /upload}
log: {level: info, format: json}   # text for development
```

### 2.14 Logging and observability

`log/slog`, JSON by default, with request id, tenant slug, job id, mode,
duration, status and bytes per request; no bodies, no headers, no keys,
no secrets, no e-mail addresses at `info` (user ids instead). Errors from
the callback target are logged with the status, not the body. `/healthz`
is 200 when the checker is compiled and the database answers; `/readyz`
additionally needs at least one healthy worker (gateway). `/internal/v1/
stats` and the admin panel show queue depth, in-flight checks, outbox
depth, worker health.

**Metrics** (after M14, see "Metrics" in section 5): with `metrics.listen`
each role serves `GET /metrics` in the Prometheus text format on a
listener of its own, optionally behind `metrics.token`. The metric names
and labels are in the README (Metrics). Label cardinality is bounded:
routes are a fixed set (the API's patterns, the panels, the internal
paths), tenants are labelled only after they are resolved and only the
first `metrics.max_tenants` (default 100) get their own value, the rest
`_other`; workers and providers come from the configuration. A gateway
with 100 tenants and the ~15 routes exports at most about 100 × 15 × 12
histogram series, a few MB at most per scrape; lower `max_tenants`
where that matters.

Example alerts, as Prometheus rules (no Grafana needed; adjust the
thresholds to the load):

```yaml
groups:
- name: invocheck
  rules:
  - alert: InvocheckDown            # a process does not answer the scrape
    expr: up{job="invocheck"} == 0
    for: 2m
  - alert: InvocheckWorkerDown      # the gateway skips a worker
    expr: invocheck_worker_up == 0
    for: 5m
  - alert: InvocheckNoWorker        # every worker down: checks fail or wait
    expr: sum without (worker) (invocheck_worker_up) == 0
    for: 1m
  - alert: InvocheckQueueFilling    # 80 % of jobs.queue: POST /jobs is 429 soon
    expr: invocheck_jobs_queue_depth / invocheck_jobs_queue_capacity > 0.8
    for: 5m
  - alert: InvocheckQueueStuck      # a job waits longer than its check may take
    expr: invocheck_jobs_oldest_queued_age_seconds > 600
    for: 5m
  - alert: InvocheckServerErrors    # more than 5 % 5xx over 10 minutes
    expr: |
      sum(rate(invocheck_http_requests_total{code="5xx"}[10m]))
        / sum(rate(invocheck_http_requests_total[10m])) > 0.05
    for: 10m
  - alert: InvocheckSlowChecks      # p95 of the API's synchronous check
    expr: |
      histogram_quantile(0.95, sum by (le) (
        rate(invocheck_http_request_duration_seconds_bucket{route="POST /api/v1/check"}[15m]))) > 30
    for: 15m
  - alert: InvocheckCallbacksFailing   # deliveries that gave up
    expr: increase(invocheck_callback_attempts_total{result="failed"}[1h]) > 0
  - alert: InvocheckCallbackBacklog    # a delivery pending for over 6 hours
    expr: invocheck_callback_oldest_pending_age_seconds > 21600
  - alert: InvocheckOutboxBacklog      # measurement server unreachable for 30 min
    expr: invocheck_outbox_oldest_age_seconds > 1800
    for: 5m
  - alert: InvocheckOutboxDropping     # measurement events lost (max_age or max_events)
    expr: increase(invocheck_outbox_dropped_events_total[1h]) > 0
  - alert: InvocheckArchiveGrowing     # archive in a provider over a quota of yours
    expr: invocheck_archive_bytes > 500e9
  - alert: InvocheckMetricsIncomplete  # a gauge read from a database failed
    expr: absent(invocheck_jobs_queue_depth) and on() up{job="invocheck",role="gateway"} == 1
```

The last rule assumes a `role` label set in the scrape configuration;
a gauge whose database query fails is left out of that scrape rather
than reported as 0.

### 2.15 Security summary

- The library already refuses any DTD (`<!DOCTYPE`, Y4) and entity
  references, reads no files and
  bounds the input (`MaxInputSize`), its nesting (10,000 levels), its
  nodes (`MaxNodes`, `http.max_nodes`: the tree a check holds) and the
  attributes of one element (10,000), and the namespace bindings the
  engine copies (8 million, Y5); the server adds `http.max_body`
  (`http.MaxBytesReader`), `http.max_uploads` (at most that many large
  bodies, over 64 KiB or chunked, are held at once; beyond, 503 `busy` at
  once without reading the body, so the bodies waiting for a check slot
  cannot exhaust the memory), the sync timeout and the check timeout, and
  never parses XML itself except with the library.
- Tenant isolation: every repository call is scoped by tenant id taken
  from the request context, not from the request body; job ids of another
  tenant are 404; a test suite creates two tenants and asserts every
  endpoint and panel page denies cross access.
- Cookies as in 2.8; `Content-Security-Policy: default-src 'self'`,
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`,
  `X-Frame-Options: DENY` on the panels. The HTML report is served with the
  CSP `default-src 'none'; style-src 'unsafe-inline'; img-src data:`
  (in the panel with `sandbox` and `frame-ancestors 'self'`); it is
  self-contained and needs nothing the CSP forbids, which a test checks
  on the served HTML (M14).
- Rate limits: login attempts (5 per user and minute; a burst of 20 per
  client address, one more every 6 s, IPv6 by /64); API requests per key
  (`http.rate_per_key`, requests per minute with a burst of as many,
  default off). The client address is the peer, or behind a proxy in
  `http.trust_proxy` the right-most address of `X-Forwarded-For` that is
  not a trusted proxy (D20).
- Verified by tests in `server/app`: the isolation walk over every
  registered route, the CSP of the served report and panel pages, and the
  info log of the whole test run grepped for keys, passwords, secrets and
  e-mail addresses (M14).
- Workers and the measurement server require bearer secrets and should be
  reachable only from the gateway's network.
- Docker: multi-stage build with `CGO_ENABLED=0`, `-trimpath`, static
  binary into a `scratch` (or distroless static) image, non-root user,
  read-only root filesystem, the data directory as a volume.

## 3. Decisions on ambiguous points

- **D1 Separate module.** `server/` is its own Go module. Pro: the library
  stays light; the app set the precedent; the licences tool already handles
  a second module. Con: two `go test` runs, a `replace`. Accepted.
- **D2 Slugs are immutable.** A tenant's address (slug) cannot change after
  creation; renaming would break clients' URLs and the archive layout. The
  display name can change. A migration of a tenant to a new slug is a
  create + export, out of scope.
- **D3 Sync checks are jobs too.** They are recorded with mode `sync`, so
  the buffer, the retention view, retention and measurements treat the
  three modes the same. Cheap: one row and the files.
- **D4 Buffer is local, archive is pluggable.** The job buffer (hours) is
  in `data_dir`; only retention (days) uses the storage providers. A
  gateway restart keeps the buffer; a second gateway is not supported (one
  gateway, N workers).
- **D5 Dedup of documents is per tenant and unbounded.** "Uploaded twice
  counts once" is read as: once per tenant, ever, within the life of the
  measurement database. The daily tables count checks and documents, so
  both numbers are visible. The measurement database is not purged by the
  buffer TTL.
- **D6 Hash only.** Seller identifier and invoice number never reach the
  measurement database; the hash is keyed by tenant so tenants cannot be
  correlated.
- **D7 Callback secret stored in clear in the database.** The server must
  use it to sign; encrypting it at rest with a key from the configuration
  only moves the problem. `main.db` is mode 0600. Can be revisited when a
  KMS is wanted.
- **D8 One shared secret per link.** Gateway to workers and reporter to
  measurement each use one static bearer secret from the configuration,
  not mTLS, for now; TLS between instances is the deployment's job
  (compose example on a private network).
- **D9 Admins do not see invoices.** Platform admins manage tenants, see
  statistics and usage, and do not open invoices or reports of a tenant;
  that is the tenant's data.
- **D10 Shared entry for the API too.** An API key identifies the tenant,
  so `/shared/api/v1/...` works with a key; it is the same handler with the
  tenant taken from the key and checked against the key's tenant.
- **D11 Measurement before response.** The outbox append happens before
  the worker answers, so a check is never done without its event; the
  append is a local SQLite insert, far cheaper than the check.
- **D12 Worker measures, not the gateway.** Requirement 10 says workers
  report; and the worker has the BillingDocument in hand. The gateway
  passes tenant and mode as headers. A gateway with a local worker reports
  the same way.
- **D13 Retention off keeps existing archives until their date.** Switching
  retention off stops new archives; deletion at the recorded expiry avoids
  surprise data loss. Setting days to a smaller value shortens existing
  expiries at the next sweep.
- **D14 YAML configuration.** `gopkg.in/yaml.v3`, with environment
  overrides; JSON would need no dependency but is hostile to comments.
- **D15 In-memory job queue over the table.** No message broker; the
  gateway's queue is in memory and rebuilt from `jobs` at start. Enough
  for one gateway; a broker can come with a second gateway.
- **D16 Languages.** API and panels in German and English, like the
  library; the tenant has a default, a request may override.
- **D17 Timeouts fail, errors retry.** A worker that does not answer in
  `check_timeout` is not retried (the invoice may be huge; another worker
  would time out too), a connection failure is.
- **D18 Measurement server stands alone or in-process.** With
  `measurement.url` empty, the store is used in-process; otherwise through
  HTTP. The `measurement` role runs only the ingest and stats API.
- **D19 Rate limit per API key in memory.** `http.rate_per_key` is a token
  bucket per key id in the memory of the process that authenticates the
  key, not in the database: one gateway (D4) makes that exact, and a
  restart forgives. Requests per minute with a burst of as many, so a
  client may send a minute's worth at once; 429 `rate_limited` with
  `Retry-After`. Off by default, since the job queue already bounds the
  load and the panel uploads are behind logins.
- **D20 The client address behind a proxy.** The login limits per address
  would put every client behind a reverse proxy into one bucket. The
  networks of `http.trust_proxy` (already trusted for
  `X-Forwarded-Host`) are trusted for `X-Forwarded-For` too, read from the
  right, skipping trusted hops; a malformed hop stops the walk. IPv6
  clients are limited by /64. The address also goes into the sessions'
  record and the request log (`client`).
- **D21 CI and release.** `ci.yml` runs on every push: library vet and
  tests, server gofmt, vet and `go test -race`, the licences. The release
  adds `govulncheck` (pinned) on both modules, static Linux amd64 and
  arm64 tarballs of the server, and a multi-arch image pushed to GHCR on
  tags only.

## 4. Milestones

Each milestone is about one engineer-hour, leaves `go vet`, `go test` at
the root and in `server/`, and `go run ./tools/licenses -check` green,
updates `README.md` (section "Server") and this document where needed, and
adds its dependencies to `THIRD_PARTY_NOTICES.md` with the licences tool.
Commits are small; nothing merges red.

**M1 Server skeleton and synchronous API.** *Done.* Create the module `server/`
with `cmd/invocheck-server`; `config` (YAML + env, defaults, validation,
`-print-config` with masked secrets); `httpx` (server with the timeouts,
request id, slog request log, recover, `MaxBytesReader`, `/healthz`,
graceful shutdown on SIGTERM); `tenancy` resolver for path and subdomain
with tenants from a `tenants:` list in the configuration (slug only, no
auth yet; replaced in M2); `api` with `POST /{slug}/api/v1/check` (XML or
multipart, `lang`, `html`, JSON report, `Accept: text/html`); `checker`
with the local worker (one `invocheck.Checker`, bounded by `jobs.workers`).
`deploy/Dockerfile` (multi-stage, static, non-root, scratch),
`deploy/invocheck-server.service`, `deploy/server.example.yaml`. Extend
`tools/licenses` with the server program on `linux/amd64` and
`linux/arm64`. Tests: config precedence file < env, path and subdomain
resolution, sync check of a valid and an invalid case from `tests/`, 413
over the limit, 415 wrong type, 404 unknown tenant, 503 on sync timeout
(a tiny timeout), graceful shutdown finishes an in-flight check. Docs:
README section "Server" (run, config, API), this document's status line.

**M2 Persistence, tenants, users, API keys.** *Done.* `store` with
modernc.org/sqlite, WAL, embedded migrations for tenants, users, sessions,
api_keys; repositories scoped by tenant. `auth`: argon2id, API key
generation and lookup, bearer middleware for the API. Subcommands
`invocheck-server admin create-admin`, `tenant create|disable|list`,
`apikey create|revoke`, `user create` (so the server is usable before the
panels). Remove the configuration tenant list. Tests: migrations apply
twice idempotently, hash verify and parameter upgrade, key shown once and
not stored, API 401 without key, 403 with a revoked key, cross-tenant key
is 404 on the other tenant's prefix, disabled tenant 404. Docs: README
(bootstrap, keys), licences.

**M3 Asynchronous jobs with polling.** *Done.* `jobs`: table, in-memory queue
rebuilt at start, buffer files, states, expiry sweeper, `DELETE`. API:
`POST /jobs` 202, `GET /jobs/{id}`, `/report.html`, `/invoice.xml`, list
with paging; sync checks recorded as jobs (D3). Tests: lifecycle queued →
done with a real check, 410 after expiry (short TTL), sweeper removes
files, restart re-queues a queued job, list is tenant-scoped, ids of
another tenant 404, queue full gives 429. Docs: README API table.

**M4 Asynchronous jobs with callback.** *Done.* `callback`: delivery rows, HMAC
signature, schedule with backoff, delivery loop, SSRF guard with resolved
dial, no redirects, body cap; tenant callback secret (CLI `tenant
set-callback-secret` for now). API: `callback_url` on `POST /jobs`, 400
without a secret, delivery state in `GET /jobs/{id}`. Tests with an
`httptest` receiver: signature verifies, 500 then 200 is delivered on the
second attempt with the schedule compressed, 8 failures end `failed`, a
private or loopback URL is refused (and allowed with `allow_private`), a
redirect is not followed, restart continues pending deliveries. Docs:
README (verifying a signature, with a snippet), this document 2.7.

**M5 Panel foundation and tenant panel.** *Done.* `panel`: embedded templates and
CSS, layout, German and English, sessions with secure cookies, login and
logout with the rate limit, CSRF tokens on every form, security headers.
Tenant pages: dashboard, upload (sync check with the HTML report shown),
jobs (buffer list, download, delete), users (owner: create, disable, reset
password), API keys (create shows once, revoke), callback secret (generate,
show once). Tests: login flow with a cookie jar, CSRF missing → 403, member
cannot open users page, a session of tenant A on tenant B's prefix is
treated as logged out, every page with a tenant id in the URL denies the
other tenant, cookie flags. Docs: README (panels).

**M6 Admin panel.** *Done.* Admin login (tenant NULL users), pages: tenants list,
create with slug validation and reserved names, edit name and enable,
auth settings (password login, OIDC allowed), buffer TTL cap, retention
days and provider (fields ready, retention itself in M12), domain mappings
(for M8), server status (queue, workers placeholder). Tests: admin cannot
open a tenant panel and a tenant owner cannot open `/admin`, slug rules,
disable takes effect immediately on the API, mapping CRUD. Docs: README.

**M7 OIDC per tenant.** *Done.* `auth/oidc` with go-oidc and oauth2: discovery
cached, PKCE, state and nonce cookie, callback, claim mapping, groups
restriction, auto provisioning, the tenant panel's OIDC page (owner),
login page shows the button when enabled. Tests with a fake provider in
`httptest` (discovery, JWKS with a generated RSA key, authorize that
redirects, token endpoint that checks the verifier and issues a signed ID
token): happy path creates the user, wrong nonce fails, unverified e-mail
fails, group not allowed fails, discovery failure shows an error and does
not break password login. Docs: README (OIDC setup with an example for a
generic provider), licences.

**M8 Shared mode.** *Done.* `/shared/login` with the e-mail domain lookup and
redirect, neutral errors, subdomain mode on the base domain,
`/shared/api/v1/...` with the tenant from the API key (D10), admin page
for mappings done in M6 gets validation (lower case, one tenant per
domain). Tests: known domain redirects to the tenant's login (password and
OIDC variants), unknown domain neutral, API through the shared prefix
with a key, tenant mismatch between key and explicit slug is 404. Docs.

**M9 Measurement store and statistics.** *Done.* `measure`: event model, key
extraction from the BillingDocument with normalisation (unit tests with
cases from `tests/cases` for BT-31, BT-32 only, neither, missing BT-1,
unmapped input), hashing, the store (`measure.db`, batches, events,
documents, daily), ingest API `POST /measure/v1/batches` with bearer and
409 on a known id, stats query and `GET /measure/v1/stats`; the
`measurement` role; in all-in-one the local worker calls the store in
process (direct, synchronous, no outbox yet). Admin statistics page: by
mode, tenant, day/week/month, countable vs not, by verdict, CSV export.
Tests: same key twice → 2 checks, 1 document; a second batch with the same
id changes nothing; daily rollups; stats grouped per mode. Docs.

**M10 Workers and the gateway proxy.** *Done.* `workerapi` (internal check and
healthz with the bearer, slots), the `worker` role, `proxy` pool (health
polling, up/down, least in-flight, failover on connection errors, no
retry on timeout, D17), the `gateway` role with `workers.remote`, admin
page "workers". Tests with `httptest` workers: distribution across two
workers, a down worker is skipped and comes back, failover after a
connection reset, timeout fails the job once, wrong secret 401, readiness
with no healthy worker. Docs: README (roles, ports, secrets), compose
example without measurement yet.

**M11 Durable outbox and batched reporting.** *Done* (the remote
worker reports since M10). `measure/outbox` (SQLite in
`data_dir`, append before response, batcher by size and interval, sender
with backoff, max age, cap), the worker and the local worker report
through the outbox; the client to a remote measurement server; admin page
"measurement" with outbox depth. `deploy/docker-compose.yml` with gateway,
two workers and measurement. Tests: events survive a process restart of
the outbox (open, append, close, reopen, send), a batch sent twice counts
once end to end (outbox → ingest), an unreachable server keeps batches and
delivers them when it returns (fake server flips), max age drops with a
warning, the check's response does not wait for the send. Docs.

**M12 Retention with the filesystem provider.** *Done.* `blob` interface and `fs`
provider (path safety), `retention`: archive on job completion when
enabled, sweeper, `archives` and `usage`, tenant panel "retention" list
with downloads, admin usage page with totals and recount. Admin fields
from M6 become live. Tests: archive written with the expected keys,
expiry deletes and usage drops, switching off keeps archives (D13),
shorter days shortens, path traversal in a key is refused, a tenant cannot
download another's archive. Docs.

**M13 SFTP and S3 providers, compose with MinIO and SFTP.** *Done.* `sftp`
provider (pkg/sftp over x/crypto/ssh, host key pinning, key or password)
and `s3` provider (minio-go, path style); provider configuration and
selection per tenant in the admin panel; `docker-compose.yml` gains MinIO
and an SFTP server with example secrets. Tests: a conformance test run
against every provider; `fs` always, `sftp` against an in-process SFTP
server built on `pkg/sftp`'s server handlers over an in-memory `ssh`
listener in the test, `s3` only when `INVOCHECK_TEST_S3_ENDPOINT` is set
(MinIO from the compose file); wrong host key is refused. Docs: README
(providers), licences.

**M14 Hardening and release.** *Done* (the compose services of M13 got
what hardening their images allow, see M13 in section 5). Security headers and CSP verified against
the HTML report, rate limit per API key, login rate limit review, secret
redaction test on the logger (no key, password, secret or e-mail in
`info` lines across a full test run), the tenant isolation suite collected
in one test that walks every route with two tenants, `-race` run in CI,
`go vet`, `govulncheck` in the release workflow, Linux amd64 and arm64
static builds of `invocheck-server` in `release.yml` and a Docker image
build, `deploy/` final review (read-only root filesystem, volumes,
healthcheck), `docs/server-design.md` brought in line with what was built,
README "Server" complete with a "Known limits" paragraph.

**Reviews after M14.** Twelve review rounds so far (R, S, T, U/V, W, X/Y,
Z, Q, P, O, N, L), each recorded in section 5 with its findings; every finding was
fixed with a test or is listed there as reviewed and left as it is.

## 5. Deviations and additions, by milestone

### M1

- **Per-check HTML in the library.** `invocheck.Checker.CheckWith` takes
  the language and `SkipHTML` per check, so the server compiles one
  Checker and builds the HTML only when a request asks for it (`html=1`
  or `Accept: text/html`). The alternative, two Checkers, would have
  doubled memory and start time.
- **Package `app`.** The wiring of resolver, API and middleware into one
  handler is the package `server/app`, so that the whole stack is tested
  with `httptest` without `main`.
- **`http.shutdown_timeout`** (default 70 s, longer than
  `http.sync_timeout`) bounds the graceful shutdown; the systemd unit's
  `TimeoutStopSec` is 90 s.
- **`tenants:`** is a list of slugs (`[acme, beta]`, or
  `INVOCHECK_TENANTS=acme,beta`); it goes away in M2.
- **Configuration.** Unknown keys in the file are errors. `${NAME}`
  references are expanded in string values of the file only (not in the
  environment), and an unset variable is an error. `*_file` keys for
  secrets are not built yet: M1 has no secret; they come with the first
  one (M2/M4). Masking in `-print-config` is by the struct tag
  `secret:"true"`. Sizes are written `64MiB` (also `kB`, `MB`, `GB` and
  plain bytes).
- **Roles.** Only `all-in-one` runs; the other roles are rejected by the
  validation with "not implemented yet" until M9 and M10.
- **Response details.** The JSON is `invocheck.Report` (with `findings`
  always a list) plus `id` and `explanation`, and `html` with `html=1`;
  the headers `X-Invocheck-Id` and `X-Invocheck-Verdict` repeat id and
  verdict. Parameters `lang` and `html` come from the query, else from
  form fields of a multipart request. `Accept: text/html` (as the first of
  `text/html` and `application/json`) returns the HTML report with
  `Content-Security-Policy: default-src 'none'; style-src
  'unsafe-inline'; img-src data:` (the report has no scripts and no
  external resources). The sync timeout includes the wait for a free slot;
  the 503 carries `Retry-After: 60`. A client that goes away is logged as
  499. The check id is not stored anywhere yet (jobs come in M3).
- **Request ids.** An incoming `X-Request-Id` of 1 to 64 characters of
  `[A-Za-z0-9._-]` is kept, anything else replaced; the id is echoed in the
  response.
- **Subdomain mode.** The bare base domain is the shared entry point and
  `admin.{base}` the admin panel (since M6 and M8); every other
  reserved label, `shared.{base}` included, is 404. The path prefix of a
  tenant means nothing in subdomain mode. `/healthz` answers on every host.
- **Container.** The image is `scratch` with the CA certificates, user
  65532, `/var/lib/invocheck` as a volume and `/tmp` writable (the Checker
  unpacks its stylesheets there at start; with `--read-only` mount a
  tmpfs). There is no shell for a health check, so the binary has
  `-healthcheck URL`. The build context is the repository root (the
  server module replaces the library with `..`); `.dockerignore` keeps
  the build context small.
- **`deploy/`** is at the root of the repository, not in `server/`, next to
  the `.dockerignore` of the build context.
- **CI.** The test job of `release.yml` also vets and tests `server/`.

### M2

- **Key prefix per tenant.** The 8 characters of `ick_<prefix>_...` are
  a random `[a-z0-9]` string per tenant (`tenants.key_prefix`, unique),
  not derived from the slug (slugs are longer and not unique when cut).
  The middleware compares the key's prefix with the tenant of the URL
  before any lookup: a key of another tenant is 404 without a database
  query, and the shared API (D10) can find the tenant from the key alone.
  `api_keys` therefore has no `prefix` column, but a `hint` (the last four
  characters) to tell keys apart in lists.
- **Status codes of the API key middleware.** No key, a malformed key and
  an unknown key of the right tenant are 401 with `WWW-Authenticate:
  Bearer`; a revoked or expired key is 403 (`key_unusable`); a key of
  another tenant 404. `Authorization: Bearer` wins over `X-API-Key`; the
  scheme is case-insensitive; cookies are ignored. `last_used_at` is
  written when the stored value is older than a minute, so the throttle
  holds across processes.
- **Store.** One `*store.DB` with methods per table (no separate
  repository types); every method on tenant data takes the tenant id and
  has it in its `WHERE`. Platform administrators have `tenant_id` NULL;
  the methods take `store.Platform` (0) for them, and the unique index is
  on `(ifnull(tenant_id, 0), email)`. E-mail addresses are stored in lower
  case. Times are Unix seconds. The DSN sets `busy_timeout(10000)`,
  `journal_mode(WAL)`, `foreign_keys(1)`, `synchronous(NORMAL)` and
  `_txlock=immediate`; at most 8 connections. Migrations are
  `store/migrations/NNNN_name.sql`, each applied in a transaction with its
  row in `schema_version`. Of the tables of 2.3, M2 creates `tenants`,
  `users`, `sessions` and `api_keys`; `sessions` has no repository methods
  until the panels (M4/M5) use it.
- **Password login.** `auth.PasswordLogin` verifies, rehashes when the
  stored parameters differ from the current ones (also weaker ones, so
  lowering the parameters is possible too), records the login, and spends
  one verification for an unknown user. The argon2id parameters are not
  configurable yet (`auth.DefaultParams`); a hash that asks for more than
  4 GiB or 64 passes is rejected as malformed.
- **Subcommands.** `invocheck-server [-config FILE] COMMAND ...` with the
  commands of section 4 plus `tenant enable` and `apikey list`. Passwords
  come from the first line of standard input with `-password-stdin`
  (at least 12 characters), else a random 20-character password is
  printed once. `apikey create` writes the key alone to standard output
  and the notice to standard error, so it can be captured. Usage errors
  exit 2, other errors 1.
- **Configuration.** `tenants:` is gone (an old file with it fails as an
  unknown key). `data_dir` is created with mode 0700 and holds `main.db`.
  `/healthz` pings the database.
- **Tenant language.** A check without `lang` uses the tenant's
  `language` (default `de`); there is no way to change it before the
  panels.
- **Dependencies.** modernc.org/sqlite v1.58.0 and golang.org/x/crypto
  v0.53.0: the newest versions that still build with Go 1.25, the Go
  version of the module (newer ones require Go 1.26).

### M3

- **Expired rows are kept a while.** The diagram of 2.6 deletes the row
  of an expired job together with its files; then a GET could only answer
  404, not the 410 the milestone asks for. The sweeper therefore marks the
  row `expired` and deletes the files, and deletes the row after
  `buffer.keep_expired` (default 7 days; 0 deletes it at the next sweep).
  A GET of a job past `expires_at` is 410 even before the sweeper ran.
- **Expiry of unfinished jobs.** A job gets `expires_at = created_at +
  TTL` when it is queued, replaced by `finished_at + TTL` when it ends, so
  a job that never ends still leaves the buffer. The runner moves a job
  to `running` and back to `done` or `failed` only from the state it
  expects; a job deleted or expired meanwhile is dropped with its files.
- **Attempts.** `jobs.attempts` counts the starts of a job. A restart
  re-queues `queued` and `running` jobs; a job started
  `jobs.max_attempts` times (an invoice that kills the process, say) fails
  with "gave up after N attempts" instead of looping. With the in-process
  worker a check error other than the timeout cannot happen; the retry of
  unreachable remote workers (D17) comes with M9.
- **Queue.** The in-memory queue was a FIFO across tenants; it is now
  one FIFO per tenant taken in turn (see "Tenant fairness and limits" at
  the end of section 5). Since the
  fourth review (V4) `jobs.tenant_queue` caps the places of one tenant
  (queued, being submitted and waiting for a worker); beyond it `POST
  /jobs` answers 429 `tenant_queue_full`. It is 0 (= `jobs.queue`, no
  separate cap) by default, so a single-tenant deployment keeps the whole
  queue; a shared deployment sets it to a share such as a quarter. The limit `jobs.queue` applies to API submissions;
  the rebuild at start takes every pending job even beyond it. Asynchronous
  jobs run on `jobs.workers` runners and share the worker's
  `jobs.workers` slots with synchronous checks.
- **Shutdown.** The runners take no new job once SIGTERM arrives; checks
  in flight get `http.shutdown_timeout` after the HTTP shutdown and are
  then cancelled. A cancelled job stays `running` and is re-queued at the
  next start.
- **Buffer layout.** `data_dir/buffer/{tenant slug}/{job id}/` with
  directories 0700 and files 0600. Slugs are validated on creation and job
  ids from URLs must match `^[a-z2-7]{26}$` before they reach the file
  system. `report.json` is the JSON answer of `/check` (`jobs.Result`);
  `report.html` exists only when the HTML was built.
- **HTML by default for jobs.** A poll job builds the HTML report unless
  `html=0` (the endpoint `report.html` exists for it); a sync check keeps
  its behaviour (HTML only with `html=1` or `Accept: text/html`) and its
  job has a `report.html` only then.
- **Sync checks as jobs (D3).** The row and the files are written after
  the check and before the answer; if that fails, the failure is logged
  and the check is still answered. The id in `X-Invocheck-Id` is the job
  id.
- **API details.** `url` and `Location` are paths (`/acme/api/v1/jobs/...`
  in path mode, `/api/v1/jobs/...` in subdomain mode), not absolute URLs.
  The list is paged by `before=<id of the last job of the page>` (the
  answer's `next`), ordered by `created_at` (seconds) and id; filters
  `mode` and `state`. `invoice.xml` is served as a download with
  `Content-Disposition: attachment` and a sandboxing CSP. `name=` or the
  multipart file name is stored as `input_name` (base name, at most 200
  bytes, only shown). A `callback_url` answers 501 until M4.
- **Per-tenant TTL.** `settings_json.buffer_ttl` (a Go duration), set with
  `invocheck-server tenant set-buffer-ttl SLUG DURATION` until the panels
  exist; `tenant list` shows it. The admin's cap on it comes with the
  admin panel.
- **Schema.** Migration `0002_jobs.sql`. `jobs` has `html` and
  `attempts` beyond 2.3 and no `result_path` (the path follows from slug
  and id).

### M4

- **Number of attempts.** 2.7 said "8 attempts" for a schedule of eight
  waits. The schedule lists the waits *between* attempts, so there are
  `len(callback.schedule) + 1` attempts (9 by default): the first at once,
  the last 24 hours after the eighth. The tests compress the schedule by
  moving the database clock.
- **The job stays while its delivery is pending.** The default schedule
  (about 45 hours) is longer than the default buffer TTL (24 hours). The
  sweeper therefore does not expire a job with a pending delivery; its
  files stay until the delivery is delivered or failed, then the job
  expires at the next sweep. The API still answers 410 once `expires_at`
  has passed (the client polls nothing for a callback job anyway).
- **Body.** The JSON of `GET /jobs/{id}` (links as paths below the
  tenant's prefix, which the deliverer computes from
  `tenancy.addressing`), with the report and without the `callback`
  state, so the body is the same at every attempt; the timestamp and the
  attempt are headers.
- **Submission.** `callback_url` from the query, a form field, or the
  header `X-Callback-Url` (2.5 said "header or query"). The URL is stored
  as given. Errors: 400 `no_callback_secret`, 400 `bad_callback_url`
  (with the reason; the reason names only the URL's own host).
- **Delivery state in the API.** `callback: {url, state, attempts,
  max_attempts, next_at, last_at, last_status, last_error, done_at}`;
  `state` is `waiting` before the job has ended (no row yet).
- **What makes an attempt fail without a request.** A disabled tenant, a
  removed secret, a URL no longer allowed by the tenant's hosts, or a
  host that resolves to a non-public address count as failed attempts
  (with the reason in `last_error`) and are retried on the schedule, so
  fixing the setting in time still delivers.
- **Secret.** 43 random characters of `[0-9A-Za-z]` (about 256 bits)
  when generated; at least 32 characters with `-stdin`. It is stored as
  is (D7) and never logged.
- **Shutdown.** Attempts in flight finish (bounded by `callback.timeout`);
  the loop takes no new delivery once SIGTERM arrives.
- **Schema.** Migration `0003_callbacks.sql` (`callback_deliveries` as in
  2.3 with `tenant_id`, `created_at` and `last_at`).

### M5

- **Session ids are stored hashed.** 2.8 said the cookie value is a
  256-bit random id; the `sessions.id` column holds its SHA-256 (hex),
  so a copy of `main.db` holds no usable session. The CSRF token is
  stored as is (it is useless without the cookie).
- **One session cookie per host.** In path mode all tenants share the
  host, and `__Host-` cookies have `Path=/`, so a browser holds one panel
  session at a time: logging in to tenant B ends the browser's session
  of tenant A (its row is deleted on the new login). A session of A on
  B's prefix is treated as logged out (GET redirects to B's login, POST
  is 403).
- **Login CSRF.** The login form has no session yet; it carries a
  double-submit token in a second cookie, `__Host-invocheck_login`
  (same flags, no expiry set, so it lives as long as the browser
  session). It is kept after a login, so a login form opened in another
  tab still works; the session's own token protects everything else.
- **Rate limit.** Token buckets in memory: per tenant and e-mail address
  5 attempts and one more per minute (reset on success), per client
  address 20 and one more every 6 seconds; both are charged on every
  attempt. The client address is the TCP peer: behind a reverse proxy
  all clients share the proxy's bucket. Using `X-Forwarded-For` from
  `http.trust_proxy` networks is left for the gateway milestone.
- **Roles.** Owners see every page; members see the overview, the upload
  and the jobs (and may delete jobs). Owner-only pages answer 403 to
  members. An owner cannot disable themselves. Disabling a user or
  setting a new password ends the user's sessions (of an owner who resets
  their own password, all but the session that did it; fifth review, W2).
- **Passwords from the panel.** At least 12 characters, or empty to
  generate 20 random letters and digits, shown once. "Reset password"
  generates a new one and shows it once; there is no e-mail.
- **Upload.** The upload is a sync check with HTML, recorded as a sync
  job (D3), then the browser is redirected to the job's page (no resubmit
  on reload). The language is chosen in the form or the tenant default.
- **HTML report under the CSP.** The library's report is self-contained
  but uses inline styles, which `default-src 'self'` forbids. It is
  therefore served at `/panel/jobs/{id}/report.html` with
  `sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src
  data:; frame-ancestors 'self'` and `X-Frame-Options: SAMEORIGIN`, and
  shown in an `<iframe sandbox>` on the job page. A test asserts the
  report has no scripts and loads nothing from outside.
- **Buffer TTL cap.** New key `buffer.max_ttl` (default 30 days) caps
  what an owner may set; the tenant settings take an optional lower cap
  `buffer_ttl_max` that the admin panel (M6) will set. TTLs accept Go
  durations and whole days (`7d`).
- **Language.** The panel uses the first of de and en in
  `Accept-Language`, else the tenant's default report language.
- **Session sweep.** Expired and idle sessions are removed hourly.
- **Not yet in the panel.** The OIDC page (M7) and the retention view
  (M11); the jobs page shows the buffer TTL and each job's expiry.

### M6

- **One package for both panels.** The admin panel is `panel.Admin`,
  built from the tenant panel (`Panel.Admin`), so it shares the session
  store, cookies, login limits, texts, stylesheet and security headers;
  its pages are `templates/admin/*.html` with their own layout (the login
  and error pages are the tenant panel's content in the admin layout).
  An administrator's session is a session with tenant `NULL` of a user
  with role `admin`; the tenant panel compares the session's tenant with
  the tenant of the URL, the admin panel requires the platform, so neither
  session is valid on the other panel.
- **Admin settings in `settings_json`.** Password login on/off and OIDC
  allowed are `password_login_off` and `oidc_allowed` in
  `tenants.settings_json` (default: password login on, OIDC not allowed);
  the buffer TTL cap is `buffer_ttl_max` as planned in M5. Retention days
  and the storage provider use the columns `retention_days` and
  `blob_provider` that M2 created; the provider is one of `fs`, `sftp`,
  `s3` or empty (the configured default) and nothing reads it before M12.
- **Password login off.** The tenant panel's login page shows a notice
  instead of the form and the login POST is 403. Nothing else changes:
  sessions that exist go on until they end, API keys keep working. With
  no OIDC set up for the tenant, turning it off locks the panel; that is the
  administrator's choice.
- **The TTL cap is a cap.** The jobs manager applies `buffer_ttl_max`
  to the effective TTL, so lowering the cap also shortens a TTL the owner
  chose before and the configured default. The admin form refuses a cap
  above `buffer.max_ttl`.
- **Disable.** Disabling (from the list or the edit form) also deletes
  the sessions of the tenant's users; enabling again needs a new login.
  API and panel answer 404 from the next request, since the directory
  reads the database on every request (no cache).
- **Domains.** Stored lower case without a leading `@` or a trailing dot;
  at least two DNS labels, the last starting with a letter (so no IP
  addresses). The domain is the primary key, so one domain belongs to one
  tenant (409 on a second mapping). `store.TenantByDomain` is ready for M8.
- **Owners from the admin panel.** The tenant page adds an owner with a
  random password shown once (the first owner of a new tenant, or a new
  one when the owners are locked out). Otherwise the admin panel does not
  manage a tenant's users; the owners do. It shows the tenant's address
  (`/{slug}/` or `{slug}.{base_domain}`).
- **Status page.** The role, queue depth and size, checks in flight and
  places of the local worker, tenant counts; the workers tile is a
  placeholder until M10.

### M7

- **Where the pieces live.** `auth/oidc` knows providers, flows and
  claims (no users, no sessions); `panel/oidc.go` keeps the flow in the
  cookie, maps the identity to a user and starts the session.
  `auth/oidc/oidctest` is the fake provider of the tests (discovery,
  JWKS with a generated RSA key, authorize that redirects at once, token
  endpoint that checks the client secret, the redirect URI and the PKCE
  verifier and signs an RS256 ID token).
- **When OIDC is usable.** A tenant's OIDC login is on when an
  administrator allows OIDC (`oidc_allowed`) and an owner enabled a
  configuration with an issuer and a client ID. The owner's page is in
  the tenant panel's navigation for owners and explains when OIDC is not
  allowed; saving is 403 then. Withdrawing the permission keeps the
  configuration but turns the login off.
- **Redirect URI.** New key `http.public_url` (optional): path mode uses
  its origin, subdomain mode `{slug}.{base_domain}` with its scheme and
  port. Without it, https (http with `insecure_cookies`) and the request's
  `Host`. The owner's page shows the URI to register.
- **The flow cookie.** `__Host-invocheck_oidc` holds `v1.{tenant
  id}.{unix time}.{state}.{nonce}.{verifier}` (32 random bytes each,
  base64url; the verifier from `oauth2.GenerateVerifier`), `HttpOnly`,
  `Secure`, `SameSite=Lax` (the provider's redirect is a top-level GET,
  which Lax allows), `Max-Age` 10 minutes; the callback deletes it before
  anything else, so a flow is used once. The tenant id in the cookie must
  be the tenant of the callback's URL and the time at most 10 minutes
  old. The cookie is not signed: all of it is random or checked, and with
  the `__Host-` prefix a sibling host cannot plant one.
- **Discovery cache.** One provider (discovery document and key set) per
  tenant, for an hour or until the issuer changes, the owner saves, or a
  login fails in the exchange or the token verification (then the next
  login discovers again: "refresh on failure"). A failed discovery is not
  cached. The login page then shows an error with status 502 and the
  password form.
- **Claims.** The e-mail claim (default `email`) is required; it must be
  in the ID token (the userinfo endpoint is not asked). `email_verified`
  is honoured where present (false or anything but `true`/`"true"`
  refuses); providers that omit it are trusted for their addresses. The
  groups claim may be a list of strings or one string; with allowed
  groups but no groups claim configured the form refuses to save.
- **Users.** Lookup by `(tenant, oidc_subject)` first, then by `(tenant,
  email)`; a user found by address is linked to the subject (a unique
  index on `(tenant_id, oidc_subject)` keeps a subject to one user). A
  user linked to another subject is refused ("this address belongs to
  another single sign-on account"): an address can move between accounts
  at the provider, and the owner decides with "Unlink single sign-on" on
  the users page (the next login links the new subject). A user found by subject
  logs in even when the address at the provider changed (the stored
  address stays). Saving another issuer or client id removes the links of
  all the tenant's users in the same transaction (fourth review, V3): a
  subject is unique only at its issuer, and differs per client with
  pairwise subjects. Auto-provisioned users are members with an empty
  password hash (no password login until an owner sets one). Platform
  administrators never log in with OIDC.
- **Limits and logs.** The callback is charged to the per-address login
  bucket. The log has the tenant, the user id and `method=oidc` of a
  login, the reason of a refusal, the provider's short `error` code and
  the status of a failed token request, never the client secret, code,
  tokens, nonce, verifier or the provider's error description.
- **SSRF.** Requests to providers go through a client whose dialer checks
  every address it connects to (after DNS) with the callback package's
  `Public`, unless `oidc.allow_private`; issuers must be https unless
  `oidc.allow_insecure`. No proxy from the environment is used. An
  answer is read up to 1 MiB (`oidc.MaxResponse`; go-oidc reads it whole),
  so a tenant owner cannot point the server at an issuer that fills its
  memory (review round 2).
- **Admin panel.** The tenant page shows the OIDC state (not set up, set
  up and off, on) and the issuer; never the client secret.
- **Client secret** stored as is in `oidc_configs` (like the callback
  secret, D7), write-only in the form: empty keeps it, a tick box clears
  it (a public client then relies on PKCE alone).

### M8

- **Exact domains.** The e-mail domain is the part after the last `@`,
  normalised like the admin page's mappings (lower case, no trailing
  dot, the same syntax check). Only the exact domain is looked up;
  `sub.acme.example` does not fall back to `acme.example` (an
  administrator maps each domain that is meant).
- **Neutral answer.** An unknown domain, a disabled tenant and an address
  without a valid domain get 401 with the tenant login's "wrong e-mail
  address or password" text, and every submitted address (known or not)
  takes at least a fixed 300 ms (`panel.DefaultSharedDelay`), longer than
  the lookup, so the time of the answer does not tell the cases apart. A
  known domain still redirects, which by design reveals that the domain is
  mapped. The login limit per client IP applies; there is no per-address
  bucket, since no password is checked here. The address is not logged.
- **Redirect target.** Path mode: `/{slug}/panel/login?email=...` (or
  `/panel/oidc/start?email=...` when the tenant's OIDC login is usable:
  allowed by the administrator, enabled and configured); subdomain mode:
  the tenant's origin (`app.Origin`, so `http.public_url`'s scheme and
  port) plus the same path. A tenant whose password login is off and
  that has no OIDC login gets the password form, which says so.
- **Shared pages.** Their own small layout (no navigation) at `/shared/`
  or on the base domain: `/` redirects to `/login`, `/static/` serves the
  panel's stylesheet, everything else is 404. The login token is the
  double-submit cookie of the tenant login.
- **Shared API.** `auth.SharedAPIKey` takes the tenant from the key's
  prefix (`store.TenantByKeyPrefix`, through `tenancy.KeyDirectory`,
  enabled tenants only) and then runs the normal `RequireAPIKey`, so the
  status codes are those of the tenant API, except that a prefix of no
  (enabled) tenant is 401 like an unknown key: there is no tenant in the
  URL whose existence could leak. An explicit slug (`X-Invocheck-Tenant`
  header or `tenant` query; both must agree) that is not the key's
  tenant is 404. The base of the job links is the shared prefix
  (`/shared/api/v1/jobs/{id}`, or `/api/v1/...` on the base domain), so
  pollers stay on the URL they used.
- **Admin page.** The mapping validation (lower case, domain syntax, one
  tenant per domain by primary key) was already done in M6; M8 adds
  nothing there.

### M9

- **Where the event is made.** `checker.Request` carries the tenant id
  and the mode; `checker.LocalWorker.Measure` gives the worker a
  `measure.Recorder`, and the worker records an event after every check
  that has both (D12). The API's sync check, the panel's upload (mode
  `sync`, D3) and the job runners fill them in. A job that is started a
  second time after a crash was measured twice until the ninth review
  after M14 (P2) gave every event the id of its check.
  A failure to record is logged and does not fail the check.
- **In process.** With `measurement.url` empty the recorder is the
  measurement store itself (`Store.Record`): one transaction per event,
  without a batch row (`events.batch_id` is NULL). The admin panel reads
  the same store.
- **Remote without outbox (stand-in until M11).** With `measurement.url`
  set, `measure.Sender` posts each event as a batch of its own (random
  id) in the background, at most 16 at once; an event that finds no place
  or whose send fails is logged and lost. The admin panel then reads the
  statistics with `measure.Client` from `GET /measure/v1/stats`. M11
  replaces the sender with the durable outbox.
- **Schema.** `measure.db` is created by idempotent `CREATE ... IF NOT
  EXISTS` statements and `PRAGMA user_version = 1`, not with the
  migration list of `main.db`; later changes check `user_version`
  (version 2 adds `events.check_id`, P2).
  `events` also has `worker`; `daily` has the primary key `(tenant_id,
  day, mode, verdict)`. Events are kept for good like the documents (D5);
  only `daily` is read by the statistics.
- **Validation.** A batch is refused whole (400, nothing stored, its id
  stays free) if its id is not 8 to 128 characters `[A-Za-z0-9_.:-]`, it
  has more than 10000 events or 16 MiB, or an event has a tenant id below
  1, a mode other than sync, poll or callback, no time, a countable event
  without a 64-hex key or an uncountable one with a key. Unknown JSON
  fields are refused too.
- **Statistics query.** `group` is a comma-separated list (`tenant`,
  `mode`, `verdict`, and at most one of `day`, `week`, `month`), wider
  than the `mode|tenant|day` of the plan, and `tenant` filters by id. The
  daily rows of the range are summed in Go, so week (ISO 8601) and month
  need no SQL date functions. Every row has `checks`, `countable`,
  `uncountable` and `documents`; summing the documents of the groups
  gives the distinct documents, since each is counted in the group of its
  first check only.
- **Measurement role.** `role: measurement` is implemented: it needs
  `measurement.shared_secret` (16 characters or more), listens on
  `measurement.listen` (`:8082`), opens `data_dir/measure.db` and serves
  `/healthz` and `/measure/v1/...` only; everything else is 404. The
  bearer is compared in constant time; an empty secret refuses all.
- **Admin page "Statistics"** (`/admin/stats`): from, to (default the
  last 30 days, UTC), period (whole range, day, week, month), tenant (all
  or one), group by tenant, mode and verdict (default: by day and mode); a
  table by processing mode with totals and the detail table; CSV export
  of the detail table (`format=csv`, cells that a spreadsheet would read
  as a formula are prefixed with `'`). Tenant names come from `main.db`;
  an id without a tenant is shown as unknown. Without a measurement
  source the page says so. Its texts live in `panel/admin_stats.go`.

### M10

- **Packages.** `workerapi` (the worker's internal API: `Handler`,
  `Envelope`, `Key`, `Stats`, the header names) and `proxy` (`Pool`,
  `RemoteWorker`, `Local`, `WorkerStatus`). The `Pool` is itself a
  `checker.Worker`, so the API, the job runners and the panel's upload do
  not know whether they check locally or remotely. `checker.ErrNoWorker`
  is the error of a pool without a healthy worker; the sync API answers
  it with 503 `no_worker` and `Retry-After: 30`. An asynchronous job that
  gets it goes back to `queued` without being charged an attempt and is
  tried again every 5 s, until `jobs.no_worker_wait` (10 min) after its
  submission has passed; then it fails (review R4; before, it failed at
  once).
- **Report on the wire.** The library's `Format`, `Severity`, `Source`
  and `Verdict` got `UnmarshalText`, so a `Report` read back from its JSON
  equals the original (`BillingDocument` and `HTML` are `json:"-"`; the
  HTML travels base64 in the envelope's `html`). The `BillingDocument` is
  not sent back: the worker computes the key and records the event
  itself (D12); the gateway does not need it.
- **Health semantics (deviation).** The plan said the worker's healthz is
  200 only while in-flight checks are below the slots. A busy worker is
  not a sick one: with that rule a worker saturated for three polls would
  be marked down and get no checks, and with all workers busy the gateway
  would turn itself unready under load. Healthz is 200 whenever the
  process serves and reports `in_flight` and `slots`; the gateway balances
  by its own in-flight count per worker, and a worker queues checks
  beyond its slots until the gateway's timeout.
- **Auth on healthz.** All three internal endpoints need the bearer, the
  pool's health poll sends it; so a worker with a wrong secret is down,
  not up-and-401. Container health checks use the worker's plain
  `/healthz`, which is outside `/internal/`.
- **Up and down.** A remote worker starts down and is up after its first
  successful poll (the first poll runs at start). The local worker is
  always up. A connection error or 502/503 during a check counts as a
  health failure too; three in a row mark the worker down before the next
  poll would. The health request is bounded by min(interval, 5 s).
- **Balancing.** Least in flight, counted by the gateway; ties are broken
  by a rotating start index. Each attempt goes to a worker not yet tried
  for this check; with fewer healthy workers than `workers.attempts` the
  check fails after the last one with `ErrNoWorker` wrapping the last
  error.
- **Timeout (D17).** `workers.check_timeout` bounds the whole check on the
  gateway, across attempts. When it runs out the error is the context's
  deadline, not `ErrUnavailable`, so the pool returns it at once; the job
  runner turns it into "did not finish within" and the sync API into 503
  `sync_timeout`. A non-2xx answer other than 502/503 (400, 401, 413, 500)
  is not retried either. The transport has no proxy (`HTTPS_PROXY` is
  ignored for workers), a 5 s dial timeout and keeps idle connections.
- **Async jobs with no worker** fail with "the check could not be done"
  like any check error; they are not re-queued. Holding them until a
  worker returns would be nicer (open point).
- **Configuration.** `workers.{local, remote, shared_secret, listen,
  slots, health_interval, attempts, check_timeout}`. The worker role and
  a gateway with remote workers need `workers.shared_secret` (16+
  characters) and `measurement.url` (the workers report there, and the
  gateway reads the statistics from there). A gateway needs
  `workers.remote` or `workers.local`. `readyz` joins the reserved slugs.
  A local worker in a gateway runs `jobs.workers` slots; a worker process
  `workers.slots`.
- **Worker role.** Listens on `workers.listen`: `/healthz` (no auth) and
  `/internal/...`, everything else 404; no database, only `outbox.db`.
- **`/readyz`** on the gateway and all-in-one: `/healthz`'s check (the
  database) plus, on a gateway, the pool's `Ready` (a worker up).
- **Admin page "Workers"** (`/admin/workers`, `?format=json`): name (URL,
  or "this process" for the local one), up or down, in flight, checks and
  failures since start, last health check and error. Without a pool the
  page says that this process checks itself. `app.NewAdmin` sets it when
  the worker is a pool.
- **Tests.** `proxy`: distribution (sequential round robin, concurrent
  least in flight), down after three failed polls and back after one,
  failover after a connection reset (hijacked and closed with linger 0)
  and on 503, all broken gives `ErrNoWorker`, the timeout gives one check
  and no retry and leaves the worker up, the wrong secret is down and
  its 401 not retryable, the headers and the HTML arrive, readiness with
  no worker up. `workerapi`: headers, envelope with key, 401 for a missing
  or wrong bearer and an empty configured secret, bad headers 400, body
  limit 413, stats. `app`: sync and poll checks through a gateway over two
  real workers, `/readyz` 200 then 503 after the workers stop, 503
  `no_worker`; the admin workers page. `cmd`: a measurement server, a
  worker and a gateway in one test, a check through the gateway counted at
  the measurement server.
- **Compose.** Gateway, two workers (`WORKERS_SECRET`, not published,
  own volume each for the outbox) and the measurement server.

### M11

- **Remote workers since M10.** At first only the local worker
  (all-in-one) reported through the outbox; since M10 the worker role
  uses the same `measurement()` wiring with a `measure.Client` sink.
- **In process too.** Without `measurement.url` the outbox's sink is the
  measurement store of the process (`Store.Ingest`), so all-in-one has
  the same path, batch ids and idempotence as a worker; the statistics
  lag behind by up to `batch_interval`. `measure.Sender` (the M9 stand-in)
  is gone; `Store.Record` stays for tests.
- **Schema.** As planned, with `created_at` in Unix milliseconds,
  `outbox_batches.next_at` (milliseconds) and `last_error`, and an index
  on `outbox_events (batch_id, id)`; the order of batches is their rowid
  (creation order), the order of events their id. `PRAGMA user_version =
  1`, `synchronous = FULL` (an appended event survives a power loss, D11).
- **Sending.** One loop per process: every second (or on an append) it
  closes batches, prunes, then sends the oldest batch while it is due;
  a failure (anything but 200 or 409, or a timeout of 30 s) stops the
  round, so later batches wait behind it and the order holds. Backoff
  `5 s · 2^(attempts-1)`, at most 10 min, ±20 % jitter, kept in the batch
  row so a restart honours it. Attempts are not counted when the process
  is stopping.
- **Shutdown.** `Close` stops the loop, closes the open events into a
  batch and tries to send what is due within 10 s; what is not sent stays
  for the next start. It runs after the HTTP server and the job runners
  have stopped, so no check of this run is left out.
- **Cap.** Over `max_events` whole batches are dropped oldest first; if
  only open events are left, the oldest of them. Dropped events are
  counted (since start) and logged as warnings with the batch id.
- **Configuration.** `measurement.batch_size` (1 to 10000, the ingest's
  limit), `batch_interval` (at least 100 ms), `max_age` (at least 1 min),
  `max_events` (at least `batch_size`).
- **Admin page "Measurement"** (`/admin/measurement`, `?format=json` for
  the same as JSON): whether the sink is this process or the measurement
  server, events and batches waiting, the oldest waiting event, the last
  delivery, batches delivered, the last error and its time (cleared by a
  delivery), events dropped. The last delivery, error and counters are
  of the running process, kept in memory.

### M12

- **Packages.** `blob` (the `Store` interface as planned, `CleanKey`, the
  `fs` provider and a `Registry` of the configured providers by name) and
  `retention` (`Manager`: archive, sweep, open, recount). Migration
  `0006_archives.sql` creates `archives` and `usage`.
- **Keys.** A key is refused (not repaired) if it is empty, longer than
  1024 bytes, not UTF-8, absolute, or has an empty, `.`, `..` or
  dot-prefixed segment, a backslash, a colon or a control character. The
  `fs` provider also opens every path through an `os.Root`, so a symbolic
  link below the root does not lead out of it either. Its temporary files
  start with `.tmp-` and are never listed.
- **Configuration.** `blob.default` (default `default`) and
  `blob.providers` (a map of name → `{type, root}`; names are 1 to 32
  letters, digits, `-`, `_`). Without providers, `default` is an `fs`
  provider in `data_dir/archive`; the providers of a file replace that
  default rather than join it. `${NAME}` references are expanded in the
  map's values and secret fields are masked by `-print-config`, ready for
  M13's credentials. Environment variables cannot set the map.
- **Provider names, not types.** The admin form's provider list is now
  the configured names (M6 offered the types `fs`, `sftp`, `s3`); a
  stored name that is no longer configured makes archiving fail with a
  logged error, and the form refuses it.
- **What is archived.** Done jobs of every mode (sync, poll, callback and
  panel uploads), not failed ones: `invoice.xml`, `report.json` and
  `report.html` when it was built. The date in the key is the day the job
  finished (UTC), so the background copy and the sweep write the same
  keys; the expiry is counted from the archiving. The archive row also
  keeps the mode, file name and verdict for the list, so the archive page
  does not depend on the buffer.
- **When.** `jobs.Options.Done` is called for a done job; the retention
  manager queues it (1000 places, two copies at once) and copies in the
  background, so neither the sync response nor the job runners wait for
  the provider. A full queue, a stop or a failed provider leave the job
  to the hourly sweep, which archives every done job of a tenant with
  retention on that has no archive and finished less than the retention
  ago; that includes jobs still in the buffer when retention is switched
  on. A failed copy deletes the objects it wrote.
- **Sweep (hourly, and at start).** Archives missed jobs, shortens the
  expiry of each tenant with retention on to `created_at + days` (D13: a
  tenant with retention off keeps its expiries), deletes due archives
  (the listed files, then whatever else the provider lists under the
  prefix, then the row) and lowers the usage in the same transaction as
  the row.
- **Usage.** Maintained incrementally on archive and delete. Recount
  lists every configured provider (each store once, even under two
  names) under `{slug}/` and sets bytes and objects per tenant; objects
  the database does not know (left by a crash) are counted, not deleted.
- **Pages.** Tenant panel "Archive" (`/panel/retention`, every user of
  the tenant, since members see the checks anyway): retention on/off and
  days, the archives with paging, downloads at
  `/panel/retention/{archive id}/{file}` through the server (the archive
  is looked up with the session's tenant, so another tenant's id is 404;
  the file must be one of the archive's files). Admin panel "Storage"
  (`/admin/usage`): per tenant and total, with a recount button (POST,
  CSRF). There is no JSON API for usage yet.

### M13

- **Dependencies.** `github.com/pkg/sftp` v1.13 and
  `github.com/minio/minio-go/v7` v7.3 (the newest minor release that
  builds with the Go 1.25 of `go.mod`; v7.4 needs Go 1.26), with their
  indirect modules (klauspost, minio md5-simd and crc64nvme, xxhash,
  msgp, xid, ini); `golang.org/x/crypto`, `x/net` and `x/text` moved up a
  few minor versions for them. The library's own `go.mod` is unchanged,
  so the server's `x/text` is newer than the CLI's; the licences tool
  lists both versions.
- **Configuration.** `blob.providers.{name}` gained the keys of the two
  types (`host`, `user`, `password`, `key`, `host_key`, `timeout`;
  `endpoint`, `region`, `bucket`, `prefix`, `access_key`, `secret_key`,
  `path_style`, `secure`). Every credential also has a `*_file` key (read
  when the provider opens, trimmed; a value and its file together are
  refused): the general `*_file` mechanism of section 2.13 exists for
  these keys only so far. `secure` defaults to true; an endpoint with a
  scheme is refused so that `secure: false` is the only way to plain
  HTTP.
- **Host key pinning (sftp).** `host_key` is required (there is no
  "accept any key" switch): an `authorized_keys` line, compared byte for
  byte and offered to the server as the only host key algorithm (RSA:
  the three RSA algorithms), or a `SHA256:` fingerprint compared in
  constant time. A mismatch fails the handshake before authentication
  with `blob.ErrHostKey`. Encrypted private keys are not supported (the
  key comes from a secret file anyway).
- **Connections.** No provider connects when it is opened, so the server
  starts while MinIO or the SFTP server is down; the archives wait for
  the sweep. sftp keeps one SSH connection (pkg/sftp multiplexes
  requests over it), forgets it when it breaks and dials on the next
  call; idempotent calls (get, delete, list) are retried once on a
  broken connection, a put is not (its reader is consumed).
- **Writes.** sftp writes `.tmp-{pid}-{n}` next to the object and renames
  it (`posix-rename@openssh.com` where offered, else remove and rename,
  which leaves a short gap without the object). s3 puts the object in one
  request (or multipart for an unknown size); a reader that ends early
  fails the put; S3 replaces atomically. An unknown size uploads in
  16 MiB parts (minio-go would otherwise buffer 512 MiB per upload).
- **s3 specifics.** The bucket is not created (an operator decision:
  policies, versioning, encryption); the compose file's `minio-init`
  makes it. `prefix` puts all keys of the provider below a path in the
  bucket; keys listed under the prefix that are not clean keys are
  skipped.
- **Admin panel.** The tenant form offers the configured provider names
  since M12, and the save refuses any other; M13 adds each one's type to
  its label ("minio (s3)"). Credentials never reach the panel or the database.
- **Tests.** `blob` runs one conformance suite (put, replace, get,
  missing key, list by prefix in key order, delete twice, a short reader
  leaves nothing, bad keys refused by every method) plus a size suite
  (0, 1, 32 KiB + 7 and 1 MiB + 3 bytes with an unknown size, nested
  keys) against `fs` always, `sftp` always (an in-process server,
  `blob/sftptest`: `pkg/sftp`'s server over `x/crypto/ssh` on a loopback
  port rather than an in-memory listener, which needs no extra code and
  tests the dialer too; password and key login), and `s3` when
  `INVOCHECK_TEST_S3_ENDPOINT` is set (with `INVOCHECK_TEST_S3_BUCKET`,
  `_ACCESS_KEY`, `_SECRET_KEY`, `_SECURE`; MinIO of the compose file
  works). The s3 provider also runs the suites against an in-process
  fake of the S3 calls it makes (`blob/s3fake_test.go`: object PUT, GET,
  HEAD, DELETE, ListObjectsV2 and multipart uploads, path style, with
  minio-go's aws-chunked bodies decoded), with a key prefix, so its
  code is exercised on every run; the fake does not check signatures,
  so only a real server proves the authentication. Further: a wrong host key (as key and as fingerprint) is
  refused and nothing is written, a wrong password fails without the
  password in the error, a dropped connection is dialled again,
  `blob.Open` with `*_file` credentials, and `app.TestRetentionSFTP`
  (retention end to end over sftp: archive, download through the panel,
  another tenant gets 404, recount, expiry removes the files and their
  directories on the server, usage back to zero).
- **Compose.** `deploy/docker-compose.yml` adds `minio`, `minio-init`
  (makes the bucket, then exits; the gateway waits for it) and `sftp`
  (`atmoz/sftp`, user `invocheck` locked into its home with `upload/`).
  The gateway reads `deploy/compose-server.yaml`, since only a file can
  set the provider map. The example credentials, SSH keys included, are
  committed in `deploy/example-secrets/` and are public by design; its
  README says how to replace them. The SFTP server's pinned host key is
  installed by `deploy/sftp/hostkey.sh` (an `/etc/sftp.d` hook of the
  image) because Compose mounts secrets with the repository's file
  modes, which sshd refuses for a host key. MinIO and `minio-init` get no
  capabilities and `no-new-privileges`; the SFTP server needs root for
  sshd and only gets `no-new-privileges`. The images of MinIO, mc and
  atmoz/sftp are not pinned to a release in the example (the comment
  says to pin them). The compose file was checked with
  `docker compose config`; it was not started in the build environment,
  which cannot pull images.

### M14

- **Rate limit per key** (`auth.LimitPerKey`, D19) sits behind
  `RequireAPIKey`, so the shared API (`/shared/api/...`) is limited by
  the same key buckets. The panel's upload is not limited by it (it is a
  session, not a key).
- **Login limiter review.** The limits stay as built in M5 (5 per user
  and minute, 20 per address with one every 6 s, charged both, the user
  bucket reset on success). Changed: the address is the real client
  behind a trusted proxy (`httpx.RealClient`, D20) and IPv6 is keyed by
  /64. The buckets live in memory and full ones are forgotten every 1024
  attempts; an attacker with many addresses grows the map by one small
  entry per address, which is accepted.
- **Routes are listed.** `api.Routes`, `panel.Panel.Routes` and
  `panel.Admin.Routes` return the registered patterns; the isolation test
  fills each wildcard with the other tenant's ids and fails on a wildcard
  it does not know, so a new route cannot slip past it. The test logs
  beta out only at acme's address (its own logout would end the walk).
- **CSP check** is a set of string rules on the served HTML (no scripts,
  handlers, `javascript:`, frames in the report, external sources, CSS
  imports or fonts, and in the panels no inline styles), not a browser;
  the XSLT's `<meta http-equiv="Content-Type">` is allowed. The panels'
  job page frames the report from its own origin, which `default-src
  'self'` allows.
- **Log redaction test.** All servers of `server/app`'s tests log their
  info lines into one buffer (and `slog.Default` too); `TestMain` greps
  it after the run for the test secrets, `ick_` keys, e-mail addresses,
  `Bearer ` and attributes named like secrets. A run that logged no
  request at all fails too, so the check cannot pass by seeing nothing.
- **Deploy.** Compose: `pids_limit`, `stop_grace_period: 80s` (Docker's
  10 s default would cut `http.shutdown_timeout`), memory and CPU limits
  per service. systemd: `MemoryMax=2G`, `TasksMax=512`,
  `SystemCallErrorNumber=EPERM` (a filtered call fails instead of
  killing the service). The Dockerfile's example no longer uses the
  tenants variable of M1. The image build could not be run in this
  environment (registry rate limit); the static builds for amd64 and
  arm64 and `docker compose config` were checked.
- **govulncheck** could not reach its database here; it is pinned to
  v1.5.0 (the newest that runs on Go 1.25 without switching toolchains)
  and runs in the release workflow only.

### Review after M14

A review of the commits since the start of the server, M8 to M14 in
particular, against this document and the requirements. Found and fixed:

- **R1 A rejected batch blocked the outbox.** The sender retried every
  failure, also a 400 or 413 of the measurement server (a version skew,
  a batch the server cannot read). Since batches are sent in order, such
  a batch held back every later one for `measurement.max_age` (7 days).
  Now 400, 413 and 422 (`measure.ErrRejected`, also returned by the
  in-process store for a batch that does not validate) drop the batch at
  once with an error in the log and in the dropped count; a batch with no
  readable event is not sent at all.
- **R2 No bound on the bodies held at once.** Each upload is read into
  memory before it waits for a check slot, so many concurrent uploads of
  up to `http.max_body` (64 MiB) had no memory bound. `http.max_uploads`
  (32; 8 since the fifth review, W4) bounds the requests with a body over 64 KiB or without a
  Content-Length served at once; beyond, 503 `busy` with `Retry-After` at
  once, without reading the body. The slots are shared by the API and the
  panel's upload and taken after the API key or the session is checked,
  so clients without credentials cannot hold them; the forms read before
  any credential (the logins of the panels and the shared entry) are
  capped at 64 KiB (`panel.MaxAnonymousBody`). The worker role has the same limit; the
  gateway tries another worker on its 503 `busy` but, unlike other 502 and
  503 answers, does not count it towards marking the worker down
  (`proxy.ErrBusy`), so a load peak does not take healthy workers out.
- **R3 Unclean paths lost the tenant's prefix.** A path with `..` or `//`
  went past the resolution to the inner routers, which redirected to the
  clean path *without* the tenant's prefix (and `/acme/../beta/...` was
  first resolved as `acme`). No data crossed tenants, since the key and
  session checks ran on the resolved tenant, but the redirect was wrong.
  The root now redirects such paths to their clean form (308).
- **R4 A job failed at once when no worker was up.** Requirement 9 asks
  for failover; a gateway whose workers were all down for a moment failed
  every asynchronous job taken from the queue meanwhile. Such a job now
  goes back to `queued` without being charged an attempt and is tried
  again every 5 s, for at most `jobs.no_worker_wait` (10 min) after its
  submission. Such a job keeps its place in `jobs.queue`, so a long
  outage of the workers still ends in 429 `queue_full`, not in an
  unbounded buffer.

- **R5 A provider that is down stalled the retention sweep.** The sweep
  archives up to 1000 missed jobs one after the other; with their
  provider down, each waited for the provider's timeout, and the
  deletions of expired archives waited behind all of them. A failure of
  the provider (`retention.ProviderError`, as opposed to a problem with
  the job's files) now skips the provider's other jobs for the rest of
  the sweep; other providers go on.
- **R6 The outbox counted its backlog on every event.** Each recorded
  event wakes the outbox loop, and each round counted all events for
  `measurement.max_events`; with a large backlog (the measurement server
  down) and steady checks that kept a core busy. The loop checks the cap
  at most once a tick now.

Reviewed and left as they are, with the reason:

- **Failover after the worker did the check.** If the connection to a
  worker breaks after the worker has checked and recorded the invoice but
  before the gateway read the answer, the gateway tries another worker,
  which records the check again: `checks` counts two, `documents` still
  one (the key is the same). Rare (a reset in the last milliseconds of a
  check), and the statistics are an overview (README, known limits).
  Fixed in the ninth review after M14 (P2) with a check id.
- **Late batches and the day of a document.** A document is counted on
  the day, and under the mode and verdict, of the first event that
  *reaches* the measurement store. A batch held back by a network problem
  that carries an earlier check of the same key does not move it. The
  totals per tenant are exact; only the split by day or mode can differ
  for such keys. Moving the count would need the mode and verdict of the
  first check in `documents`, a migration for little gain.
- Security spots that held: the callback guard (resolved dial, every
  address public, no proxy, no redirects, body cap), the OIDC flow
  (state, nonce, PKCE, the flow bound to the tenant, `email_verified`),
  session fixation and cookie flags, CSRF on every panel form (one check
  in the router of each panel), the CSV export against formulas, the
  `os.Root` of the filesystem provider, constant-time bearer checks of
  the internal and measurement APIs, `-print-config` masking.

### Second review after M14

A second pass over the same ground, run beside the first one (whose
findings are R1 to R6 above), with the security paths in particular.
Found and fixed (S for this pass, so the numbers do not clash):

- **S1 A newer worker's batch was refused by an older measurement
  server.** The ingest API refused unknown JSON fields with 400, and
  since R1 the outbox drops a refused batch: a rolling upgrade that
  updated the workers first would have lost their measurements. Unknown
  fields are now ignored; the batch is validated as before.
- **S2 The callback guard let some IPv6 forms of internal addresses
  through.** IPv4-compatible (`::127.0.0.1`) and SIIT
  (`::ffff:0:10.0.0.1`) addresses and the deprecated site-local
  `fec0::/10` counted as public. `::/8` (the IPv4-mapped form is unmapped
  before the check) and `fec0::/10` are non-public now; the OIDC client's
  dial guard uses the same check.
- **S3 A refused callback host named its internal address.** The
  delivery error, which the tenant reads in `GET /jobs/{id}`, said which
  non-public address the host resolved to, a probe into the server's
  internal DNS. It now only says that the host resolves to a non-public
  address (an IP literal the tenant gave is still named).
- **S4 Answers of an OIDC provider had no size bound.** go-oidc and
  oauth2 read the discovery document, the key set and the token answer
  whole; an issuer set by a tenant owner could make the server hold an
  answer of any size until the timeout. The transport fails a body over
  1 MiB.
- **S5 Password hashing had no memory bound.** Every verification takes
  64 MiB; the login limits are per address, so a burst from many
  addresses could take any amount of memory. At most four argon2id
  computations run at once (`auth.HashSlots`), the others wait.
- **S6 A user without a password answered a password login at once.**
  Users signed up by OIDC have no password hash; a password login for
  them returned without a verification, so its time told such accounts
  from the others. It now spends one verification, as for an unknown
  user.
- Found here too and fixed by the first pass at the same time: jobs
  waiting for a worker kept no place in the queue (R4 above).

Reviewed and left as they are:

- **The busy answer of the sync API.** When every worker is at its
  upload limit, a sync check answers 503 `no_worker` (with
  `Retry-After`), not `busy`: the gateway cannot tell the client more
  than that no worker took the check.
- **Account linking by e-mail.** An OIDC login with a verified address
  that matches a password user links that user to the subject. That is
  the documented behaviour (M7 in this section): the provider vouches for the address,
  and a tenant that does not trust its provider for that leaves OIDC off.
- **OIDC sign-up without a domain restriction.** Auto provisioning is
  off by default and can be bound to groups; a restriction by e-mail
  domain would be an addition, not a fix.
- Held: path and subdomain resolution (reserved names, trusted
  `X-Forwarded-Host` only), the shared API's tenant from the key with
  an explicit slug cross-checked, the session check against the tenant
  of the address, the order of the shutdown (jobs in flight finish and
  record before the outbox's last batch), the batch id making a resend
  count once (`INSERT OR IGNORE` in the same transaction as the events),
  the XML input (DTDs refused by the library, tested at the root and in
  `workerapi`), and `go test -race ./...` in `server/`.

### Third review after M14

A third pass over the commits since the second review (the review fixes
themselves) and the paths the first two touched least: the worker role,
the panel's upload in the gateway role and the measurement database over
time. Found and fixed:

- **T1 The worker's upload slots were taken before its secret.** The
  worker role wrapped its whole internal API in `http.max_uploads`, so a
  client that could reach the worker port without the secret could hold
  every slot with slow bodies, and the gateway then saw the worker as
  busy. The slots now wrap only `POST /internal/v1/check`, behind the
  bearer check, as the gateway's are since the second review.
- **T2 A panel upload without a worker was an internal error.** In the
  gateway role, with every worker down or busy, the tenant panel's upload
  showed the internal error page (500). It now answers 503 with
  `Retry-After` and a message that no checking instance is available, as
  the API's `no_worker`.
- **T3 `measure.db` grew without bound.** It kept one `events` row per
  check and every batch id for good, though the statistics read only
  `daily` and `documents`. Events and batch ids older than
  `measurement.keep_events` (90 days; 0 keeps them) are deleted hourly by
  the process that holds `measure.db`. `documents` and `daily` stay, so
  the counts and the counting once of a key do not change. `keep_events`
  must be at least `max_age` plus a day, so a batch a reporter may still
  resend is still known; a measurement server takes this from its own
  configuration, so it should be set above the workers' `max_age` there
  too.

Reviewed and left as they are:

- **Callback jobs and the buffer TTL.** The retry schedule (about 45 h)
  outlasts the default TTL (24 h); a pending delivery holds the job's
  expiry (tested), so a late retry still carries the report.
- **One cookie name for every panel of a host.** In path mode the admin
  panel and every tenant's panel share `__Host-invocheck_session`, so a
  browser is logged into one of them at a time. The session is checked
  against the tenant of the address, so this is a matter of convenience,
  not isolation; per-tenant cookie paths would split it but complicate
  the shared entry's redirects.
- **A rejected batch is dropped whole.** One event that does not validate
  refuses the batch (R1 drops it). The outbox validates each event when it
  is recorded, with the same rules, so a batch of a reporter of the same
  version cannot hold one; S1 covers newer reporters' extra fields.

### Fourth review after M14

A fourth pass, over the whole server again with the storage providers,
retention and the job lifecycle in particular. Found and fixed:

- **U1 A hanging SFTP server held its callers for good.** pkg/sftp's
  requests take no context and wait for the server's answer without a
  bound, and the connection's deadline was cleared before the SFTP
  subsystem had even answered (with the provider's lock held). A server
  that accepted the connection and then stopped answering (or a
  connection that died silently behind a firewall) blocked the retention
  sweep, and with its lock the admin's recount, and every archive
  download, for good; R5 only helps when the provider fails. Every
  request now runs under a watchdog that drops the connection when there
  is no progress for the provider's `timeout` (a transfer touches it with
  every read; reads and the close of a download are bounded the same
  way), and the deadline covers the start of the SFTP subsystem. Tested
  with a test server that stops answering.
- **U2 The background archiver and the sweep could archive one job at
  once.** A job that finished while a sweep ran was taken by both; the
  keys are the same, and the one that failed deleted the objects it had
  written, which could be the objects of the archive the other had just
  recorded. A job is now archived by one goroutine at a time; the other
  leaves it (the sweep counts it as not archived; the next sweep finds the
  archive or archives it).
- **U3 A new OIDC issuer got the stored client secret.** The secret is
  kept when the field is left empty; an owner who changed the issuer
  without entering a secret had the stored one sent to the new issuer's
  token endpoint at the next login. A change of the issuer now asks for
  the secret again (or to clear it).
- **U4 A job still queued at its expiry ended without an answer.** The
  sweeper expired a job in any state; a job that waited for a worker (up
  to `jobs.no_worker_wait`) or behind a long queue longer than a short
  tenant TTL (the minimum is a minute) became `expired`: the poller got
  410, and a callback job never called back, against requirement 1c. Such
  a job is now failed with an error that says so and a new expiry, and a
  callback job gets its delivery. Running jobs are not expired (they end
  within the check timeout and get their expiry then; a restart queues
  them again).

Reviewed and left as they are:

- **S3 reads after the answer's headers** (fixed in the fifth review,
  W5). minio-go bounds the dial, the
  TLS handshake and the wait for the headers (one minute) and retries; a
  body that stalls mid-way has no bound but the caller's context. Unlike
  U1 this needs a server that answers the headers and then stops sending
  while it keeps the connection open (a dead peer is found by the TCP
  keep-alive of minio-go's dialer); a download of an archive and a
  listing (the recount) read such bodies.
- **A document key with BT-31 once and BT-32 once.** The key carries its
  scheme (VAT or TAX), so the same invoice sent once with the VAT
  identifier and once with only the tax number counts as two documents.
  Requirement 8 names the VAT identifier first and the tax number only
  as the fallback; a document is expected to carry the same fields when
  it is sent again.
- **The recount beside an archiving.** The admin's recount lists the
  providers and sets each tenant's usage to what it found; an archive
  written while the listing ran may be listed and then added again when
  it is recorded. The usage is then too high by that archive until the
  next recount; the recount is a repair tool, and serialising it with
  every archiving is not worth it. (Revised in the eleventh review, N1:
  the other order lost an archive from the usage, so they are serialised
  per tenant now.)
- Held: the callback guard (IPv6 forms since S2, user information and
  fragments refused, the resolved addresses dialled), the API key and
  session checks against the tenant of the address, the measurement
  batch ids with `keep_events` (since T3), the outbox's order and drops,
  the login limits per tenant and address, and `go test -race ./...` in
  `server/`.


### Fourth review after M14, second lane

A pass run beside the fourth review above (whose findings are U1 to U4;
V for this one), over the logins, the OIDC links, the panels and the
queue. U2 was found here too; the first lane's fix was kept. Found and
fixed:

- **V1 A login refused for its address still charged the user's
  bucket.** Both login buckets were charged on every attempt. A client
  over its address's limit could thus drain any user's attempts at any
  rate (locking the user out), and made a bucket for every address it
  named, keyed by the address as sent (up to the 64 KiB of the form) and
  kept for about a minute, so memory grew with the rate of such
  requests. The user's bucket is now charged only when the address has
  attempts left, and an e-mail address longer than 254 bytes is no
  user's (`panel.MaxEmail`).
- **V2 The panel named the buffer TTL without the administrator's cap.**
  The jobs page and the default on the settings page showed the
  configured or the tenant's TTL, while the jobs get it capped by
  `buffer_ttl_max` of the tenant (M6). Both show the TTL as it applies
  (`jobs.Manager.TTL`).
- **V3 A new OIDC issuer logged its users in as the old issuer's.**
  Users were found by their stored OIDC subject alone, but a subject is
  only unique at its issuer: after the owners switched providers, an
  account at the new one with a subject linked at the old one (small
  numbers are common) logged in as that user, an owner too. Saving
  another issuer now removes the links of all the tenant's users in the
  same transaction (`store.SetOIDCConfig`); each user links again at the
  next login with a verified address, and the page says so. Another
  client id does the same: a provider with pairwise subjects gives a new
  client other subjects, and every linked user would be refused as
  "linked to another account" until an owner unlinked each. Tested end to
  end with two fake providers.
- **V4 One tenant could fill the queue for all.** `jobs.queue` was one
  pool; a tenant submitting in bulk got every other tenant 429 until its
  jobs ran. `jobs.tenant_queue` caps the places of one tenant (queued,
  being submitted, waiting for a worker), 429 `tenant_queue_full` beyond.
  The default 0 keeps the old behaviour (a single tenant may use the
  whole queue); a shared deployment should set a share.
- **V5 One tenant's slow receiver held every callback slot.** The
  delivery loop took the due deliveries oldest first into
  `callback.concurrency` (4) slots; a tenant with a backlog of callbacks
  to a receiver that does not answer took all of them for the
  `callback.timeout` of each attempt, and every other tenant's callback
  waited behind it. Each tenant now gets up to half the slots (at least
  one) first, and only free slots beyond that, so a tenant alone still
  uses all of them; the due deliveries are read with at most
  `callback.concurrency` per tenant, so the others' are seen.
- **V6 The prune of `measure.db` ran in one transaction.** The first
  prune after an upgrade to T3 deletes up to 90 days of events at once,
  holding the write lock, and with it every ingest, for all of them
  (the reporters retry, so nothing was lost, but the measurements
  stalled). It now deletes in chunks of 5000 rows, each its own
  transaction.

Reviewed and left as they are:

- **The OIDC redirect URI without `http.public_url`.** In path mode it
  is built from the request's `Host`; a forged `Host` only produces a
  redirect URI the provider does not have registered. Deployments behind
  a proxy should set `http.public_url` (README).
- **The document key is a plain hash.** It is keyed by the tenant id but
  not by a secret, so whoever holds `measure.db` can test a guessed seller
  and invoice number (README, known limits). A secret pepper would have to
  be shared by every worker, and changing it would split the counts.
- **A disabled tenant's queued jobs run** and its callbacks fail with
  "the tenant is disabled": the jobs were accepted while it was enabled, and
  the delivery state tells the tenant why once it is enabled again.

### Fifth review after M14

A fifth pass (W for its findings), run beside the second lane above,
over the whole server with the paths the earlier passes named as left
as they are, the deployment files and the limits of the input. Found
and fixed:

- **W1 A failed callback lookup named the server's DNS server.** The
  delivery error, which the tenant reads in `GET /jobs/{id}`, carried the
  text of `net.DNSError` ("lookup hook.example on 10.0.0.2:53: ..."),
  the internal address of the resolver, as S3 did for the resolved
  addresses. It now says only that the host was not found, did not
  answer in time, or the resolver's short reason.
- **W2 An owner's own new password kept their other sessions.** Setting
  a new password ends the user's sessions, but for an owner who set
  their own, none ended, so a session elsewhere (a forgotten browser, a
  stolen cookie) stayed valid. All but the session that set it end now
  (`store.DeleteOtherSessions`).
- **W3 Deeply nested input took many times its size in memory.** The
  XSLT engine stops beyond 10,000 levels, but the library's detection of
  the format read the whole document with `encoding/xml` first, which
  keeps a record of every open element: 14 MB of nothing but start tags
  took about 375 MB before the engine refused them, a 64 MiB body over
  1.5 GB. The detection now refuses more than 10,000 levels itself
  (`maxNesting`, a finding of the input like a document that is not
  well-formed), with a test that counts the allocations.
- **W4 The default upload limit did not fit the memory limits.**
  `http.max_uploads` (32) times `http.max_body` (64 MiB) is 2 GiB of
  bodies, the whole `MemoryMax` of the systemd unit before any check, and
  four times the gateway's `mem_limit` in the compose file. The default
  is 8 now (512 MiB; a test keeps the product of the defaults at most
  that), and the compose file sets 3 on the gateway and 4 on each worker.
- **W5 An S3 answer that stalled after its headers held its reader for
  good** (left as it was in the fourth review). The s3 provider's
  connections now drop after `timeout` (default 1m, minio-go's wait for
  headers) without progress in either direction; an upload's writes
  move the deadline, so a long transfer is not cut. Tested with a server
  that sends the headers and ten bytes, then nothing.
- **W6 A write timeout shorter than the check cut its answer off.**
  `http.write_timeout` counts from the request's headers; set below
  `http.sync_timeout` a slow sync check was recorded as done while the
  client got a broken connection, and on a worker below
  `workers.check_timeout` the gateway saw the worker as unreachable, tried
  another and counted the check twice. The configuration refuses both.

Reviewed and left as they are:

- **Wide documents take long.** 14 MB of empty elements in one note of an
  invoice ran for more than five minutes in the engine (the check timeout
  ends it: `http.sync_timeout`, `jobs.check_timeout`). Real invoices of
  thousands of lines take seconds; making the engine's cost of such input
  linear is a matter of the library's dependency, not of the server.
- Held: the callback guard and its errors (beyond W1), session checks
  against the tenant of the address and of the user, the CSRF check of
  every form (multipart ones within the upload slots), the shared entry's
  neutral answers and delay, the tenant scoping of every store query that
  takes an id, the measurement batch ids, the gateway's validation of
  `measurement.url`, and `go test -race ./...` in `server/`.

### Sixth review after M14

A sixth pass (X for its findings) over the whole server with the input
limits, the downloads of the panels and the statistics export in
focus. Found and fixed:

- **X1 The memory of a check had no bound but the bytes.** The engine
  holds the whole input as a tree: measured about 250 bytes per node of
  an empty element and up to about 1 KB per node of a real invoice while
  its rules run (a 1000-line invoice of 3.4 MB, 200,000 nodes, took
  180 MB). `http.max_body` bounds the bytes, not the nodes: 64 MiB of
  `<x/>` are 16 million nodes, about 4 GB, twice the `MemoryMax` of the
  unit, from one authenticated request. The library's detection, which
  reads every token anyway, now counts the nodes (elements, attributes,
  texts, comments, processing instructions; not end tags) and refuses
  more than `Options.MaxNodes` (default 4,000,000) as a finding of the
  input; the server passes `http.max_nodes` (default 1,000,000, about
  5000 invoice lines with all details; 0 the library's default,
  negative no limit), so a check of nothing but empty elements stays
  near 250 MB. The default is a compromise: real invoices of more lines
  take more than a second per thousand lines anyway and belong in an
  asynchronous job, and an operator with more memory raises it.
- **X2 One start tag of millions of attributes was read whole.**
  `encoding/xml` returns a start tag with all its attributes at once
  (about a hundred bytes each), so counting nodes after the token could
  not stop it: 8 MB of ` a=""` took some hundred MB before the first
  token. A scan of the raw bytes before the decoder (no allocation;
  comments, CDATA, processing instructions and quoted values skipped,
  and a declaration up to its end as `encoding/xml` finds it, with the
  quotes, nested declarations and comments of an internal subset, so a
  `>` in an entity value cannot end it early and let a comment hide the
  root) refuses a start tag of more than 10,000 attributes.
  Input in UTF-16 or UTF-32 is not scanned (its bytes are no
  characters); the node limit still holds for it after the tag.
- **X3 The panels' downloads ran under the panel's policy.** The input
  and the JSON report (from the buffer and from the archives) were served
  with `default-src 'self'` like a page of the panel, while the API sends
  them with `default-src 'none'; sandbox`; with `Content-Disposition:
  attachment` and `nosniff` no browser rendered them, but the client's
  own XML should never be a page of the panel's origin. The panels send
  the API's policy now.
- **X4 The statistics CSV guarded only the tenant's name** against
  formulas; the mode and the verdict come from the reporting workers and
  the measurement server checks only their length. All three are guarded
  now.
- **X5 A TTL in days wrapped around.** The panels read "7d" as days times
  24 hours in a `time.Duration`, which holds some 106,000 days: an
  administrator's cap of "213504d", meant as for good, came out as 25
  minutes. More than 36,500 days are refused now (the buffer TTL of the
  tenant panel and the cap of the admin panel).

Reviewed and left as they are:

- **The node limit refuses, it does not queue.** An invoice over
  `http.max_nodes` gets a fatal finding of the input (verdict `unchecked`,
  counted as not countable), in every mode alike; its client learns the
  limit from the message and can ask the operator to raise it.
- Held: the measurement path (outbox order, batch ids kept longer than
  `measurement.max_age`, rollups and first-seen documents), the jobs'
  queue accounting with deletes, expiry and the no-worker wait, the
  retention claims and the recount, the OIDC flow cookie and its tenant,
  the API key and shared API checks, the callback guard, and
  `go test -race ./...` in `server/`.


### Sixth review after M14, second lane

A second pass over the input limits of the sixth review (Y for its
findings, as the first lane numbers on with X), and over what the XSLT
engine does with an input after the detection counted it. Found and
fixed:

- **Y1 The attribute scan read every encoding as ASCII.** A document
  declared in an encoding that is not ASCII compatible (EBCDIC,
  `encoding="IBM037"`, which `ianaindex` decodes: `<` is the byte 0x4C)
  shows the raw scan no start tag, so 200,000 attributes in one tag
  passed X2 and were read whole. The detection now wraps the reader its
  `CharsetReader` returns in a streaming scan of the decoded characters
  (the same rules as the raw scan, its state kept across reads), which
  fails the decoder at the 10,001st attribute; the decoder reads behind
  the scan by at most its buffer, so it never holds more than about
  `maxAttrs` attributes. UTF-8 and a declared UTF-8 have no charset
  reader and keep the raw scan alone.
- **Y2 A quote right after `<!` desynchronised the raw scan.**
  `encoding/xml` takes the first byte of a declaration as it is, so in
  `<!'x>` the quote opens nothing and the declaration ends at the `>`;
  the scan took it as an open quote, found no end, gave up as "not
  well-formed" and let the decoder read a root of 20,000 attributes
  after it. Both scans skip that byte now, as the decoder does.
- **Y4 A DTD multiplied the nodes past the count.** The XSLT engine
  reads a DTD by the text, after the detection counted the nodes, and
  finds a DOCTYPE anywhere in the raw input, in a comment or a CDATA
  section of the body too. It applies the `<!ATTLIST` defaults of an
  internal subset to every element they name: 200 defaults on 20,000
  empty elements, an input of 80 KB, ran for minutes and took 1.5 GB
  before it was stopped. And it splices an entity whose value holds
  markup into the text wherever it finds the reference, in a CDATA
  section too, where `encoding/xml` sees no reference at all: an entity
  of `]]>` and 2000 empty elements, referenced 1900 times in one CDATA
  section, made 14 KB into 4 million elements (within the engine's
  expansion budget of 16 MB), took 19 GB of allocations and outlived a
  60-second deadline, with `MaxNodes` at 1000. A first fix refused only
  `<!ATTLIST`; the detection now refuses any `<!DOCTYPE` in the raw bytes
  as a fatal finding of the input (outside markup a `<` is always
  escaped, so no invoice text is hit). No e-invoice has a DTD; the tests
  of file reads and entity expansion through a DTD hold as before.
- **Y5 Namespace declarations made the engine copy quadratically.** The
  engine copies the namespace bindings in scope for every element that
  declares one: 9000 prefixes on the root and 20,000 children with one
  more each, 460 KB and 50,000 nodes, were 180 million copies, 48 GB of
  allocations, and outlived a 60-second deadline. The detection counts
  those copies (the distinct prefixes in scope, for each element that
  declares one) and refuses more than 8 million; at the limit a check
  takes about two seconds. An invoice that declares its ten prefixes
  again on each of 200,000 elements copies 2 million and passes.
- **Y3 The hanging-SFTP test missed a handshake under load.** After the
  read timeout the store connects anew with the test's 300 ms timeout,
  which `go test -race ./...` on a loaded machine missed now and then;
  the test tries the reconnect a few times (what it tests, the bound on
  a hanging server, is unchanged).

Reviewed and left as they are:

- **Rules quadratic in repeated elements.** The engine's matching of
  the CEN patterns grows with the square of repeated elements: 2000
  notes take half a second, 8000 four seconds, 2000 tax subtotals twelve
  (go-xslt 0.4.3 leaves the notes as they were and makes the subtotals
  and a 4000-line invoice about a fifth faster; see "go-xslt 0.4.3").
  This is the engine, not the detection; the deadline of the check
  (`http.sync_timeout`, `jobs.check_timeout`) stops it within
  milliseconds while the rules run (measured: 20.04 s for a deadline of
  20 s), so one such input holds one slot for at most that long. The
  parse before the rules, where the deadline is not looked at, is linear
  in the input since Y4 and Y5. README "Known limits" says so.
- **The scans mirror the decoder, they do not parse.** Where the scan
  and `encoding/xml` could still disagree, the input is not well-formed
  for the decoder too, which then refuses it before the tag: an end tag
  with more than a name, a `<!-` or `<![` that starts neither a comment
  nor CDATA.

### Seventh review after M14

A seventh pass (Z for its findings) with the retention sweep, the buffer
and their failure modes in focus; the input limits were looked at again
in parallel with the second lane of the sixth review (Y2 there is the
same finding; only its further test cases are from here). Found and
fixed:

- **Z1 Expired archives behind a failing provider were never deleted.**
  The sweep deleted the due archives 100 at a time, oldest expiry first,
  and stopped when none of a page could go: 100 expired archives of a
  provider that was down kept every later expired archive of every other
  provider past its date (invoices kept longer than the administrator
  set), and each of the 100 waited for the provider's timeout. The sweep
  pages on past what it could not delete (`DueArchivesAfter`, a cursor of
  expiry and id) and tries a provider that failed (a `ProviderError` from
  its list or delete) once per sweep. A provider that failed to take the
  new archives of the same sweep is still asked to delete: a full quota
  refuses writes, not deletes.
- **Z2 Missed jobs behind a failing provider were never archived.** The
  same with the archiving half: the sweep read the first 1000 unarchived
  jobs, oldest first, and a provider down long enough to hold 1000 of
  them kept every missed job of the other providers (a full background
  queue, a stop) from its archive until the buffer expired it. The sweep
  pages on (`UnarchivedJobsAfter`) and returns the first 20 errors with a
  count of the rest, so a sweep over thousands of jobs whose files are
  gone does not log one line of all of them.
- **Z3 The buffer expired jobs that were not archived yet.** The jobs'
  sweeper removed the files of a done job at its buffer TTL whether or not
  the retention had copied them: with the provider down for longer than
  the TTL (24 h by default, as short as a minute per tenant), or the job
  left to the hourly retention sweep by a full queue with a TTL under an
  hour, the invoice was gone before it was archived, and retention was on.
  `ExpireJobs` now keeps a done job of a tenant with retention on and
  without an archive, as it keeps one with a pending callback, until it
  is archived or its retention days have passed (after which its archive
  would be due anyway). Its URLs answer 410 by its date all the same; the
  buffer grows while the provider is down, which is the price of keeping
  what the administrator asked to keep.

Reviewed and left as they are:

- **The API serves the HTML report without `sandbox`.** The panel frames
  it sandboxed; the API's report (sync with `Accept: text/html`, and
  `report.html` of a job) has `default-src 'none'`, so no script runs in
  the origin it shares with the panels in path mode, and without
  `sandbox` the download links of the invoice's attachments (BT-125,
  `data:` URLs with `download`) keep working there. In the panel's
  sandboxed frame those downloads are blocked; the API's report or the
  invoice itself has them.
- Held: the gateway pool's failover and health accounting, the worker
  API's secret and limits, the measurement ingest and its rollups, the
  panels' CSRF wrapping and role checks, the session and login limits,
  the OIDC user mapping (subject first, a different subject refused), the
  callback guard and its pinned dial, the API key check, the jobs' paging
  by tenant, and `go test -race ./...` in `server/`.

Later in the same round:

- **Z4 Callback networks to allow and to deny.** The requirement asks
  for a configurable allow and deny of private ranges, which
  `callback.allow_private` met only as all or nothing. `callback.allow_networks`
  lets callbacks reach single internal networks (a receiver in the
  company network) without opening every private address, and
  `callback.deny_networks` closes networks also with `allow_private` or
  an allowed network (the server's own public addresses, a metadata
  address). Both are CIDRs, checked by the configuration, applied to IP
  literals at submission and to every resolved address at each attempt;
  a deny wins over an allow.
- **Z5 One event time out of range broke the statistics.** `at` had to
  be positive only: an event of milliseconds sent as seconds (or a clock
  gone wrong) became a day like `+58808-...` or `10000-01-01` in `daily`,
  and every statistics query that took it in failed when it grouped by
  week (the day did not parse) or showed a garbled month. Events are now
  refused outside 2000-01-01 to 9999-12-31 (at the outbox's `Record` and
  at the ingest, as any invalid event).

### Eighth review after M14

An eighth pass (Q for its findings: the alphabet ended with Z) over the
commits since the seventh review, with the callback networks of Z4, the
retention and the measurement ingest in focus. `go test -race ./...` in
`server/` passed before the changes. Found and fixed:

- **Q1 A network written IPv4-mapped never matched.** The addresses are
  unmapped before they are checked, and an IPv6 prefix contains no IPv4
  address, so `deny_networks: ["::ffff:169.254.169.254/128"]` closed
  nothing. `ParseNetworks` turns an IPv4-mapped network of at least 96
  bits into its IPv4 network.
- **Q2 An IPv6 address with a zone passed every deny.**
  `https://[fe80::1%25eth0]/` is a valid callback URL, and
  `netip.Prefix.Contains` is false for an address with a zone, so with
  `allow_private` on no deny matched it. An address with a zone is never
  allowed (a callback has no use for one), at submission and for
  resolved addresses.
- **Q3 An archive past its date was served.** The tenant panel served an
  archive until the hourly sweep had deleted it, and for as long as its
  provider refused the delete. `retention.Manager.Open` answers not
  found from the archive's expiry on, as the jobs' URLs answer 410 from
  theirs, and the archive page no longer lists it.
- **Q4 The ingest decoded a whole batch before counting it.** 16 MiB of
  `{},` are about five million events, half a gigabyte of memory, from
  one request of a reporter (or of anyone with the measurement secret)
  before `Validate` refused more than 10,000. The batch is now read event
  by event and refused (400) at the first event beyond the limit;
  unknown fields are still skipped.
- **Q5 0.0.0.0 and :: passed a deny of the loopback.** With
  `allow_private` on and `deny_networks: [127.0.0.0/8, ::1/128]` (private
  networks yes, the server itself no), `https://0.0.0.0:8080/` passed:
  Linux dials an unspecified address as the loopback. An unspecified
  address and all of `0.0.0.0/8` are never allowed.

Reviewed and left as they are:

- **A failover after the request reached a worker may measure a check
  twice** (fixed in the ninth review, P2). The gateway tries the next worker when a worker cannot be
  reached or its connection breaks; if it broke after the worker had
  checked the invoice, both workers record the check. The documents are
  counted once anyway (their key), the checks and the uncountable ones
  twice. Telling the two apart would need a check id the measurement
  store deduplicates, for a rare case; as with the job started again
  after a crash (M9), it is accepted.
- **A provider removed from the configuration holds the buffer.** Since
  Z3 a done job waits in the buffer for its archive; a tenant whose
  stored provider is no longer configured never gets one, so its checks
  stay until its retention days have passed (each sweep logs the
  provider as not configured). The store does not know the configured
  providers, and dropping the hold for them would lose invoices the
  administrator asked to keep; README says to move the tenants first.
- **Deleting a check does not touch its archive.** `DELETE /jobs/{id}`
  and the panel's delete remove the check from the buffer; an archive
  already made stays until its date, and a check deleted before the
  background copy ran is not archived. Retention keeps what the tenant
  sent for the tenant (it could as well not send it), not against it;
  README says so.
- Held: the shared entry point's neutral answers and delay, the panels'
  CSRF wrapping and the login double-submit cookie, the OIDC flow's
  binding to the tenant and its guarded client with a body limit, the
  API key's tenant check, the disabled tenant's directory lookups, the
  multipart reading of the API, the request log without query strings,
  the retention sweep's paging (Z1, Z2) and the buffer's hold for
  unarchived jobs (Z3).

### Ninth review after M14

A ninth pass (P for its findings) over the commits since the eighth
review, with the measurement path from the check to `measure.db` and the
archive pages in focus. `go test -race ./...` in `server/` passed before
the changes. Found and fixed:

- **P1 A page of the archive list could be empty.** Q3 dropped the
  archives past their date from the page after the query, so behind 50
  expired archives that the sweep could not delete yet (their provider
  refused) the page was empty, with a link to the next one.
  `store.DB.Archives` leaves them out in the query now.
- **P2 A check reported twice counted twice.** A failover after the
  worker had checked the invoice (its answer was lost) and a job checked
  again after a crash both recorded a second event, counted as a second
  check (the eighth review left this as accepted). Every check now
  carries an id, the job id: `checker.Request.ID`, sent to a worker as
  `X-Invocheck-Check`, recorded as the event's `check`. `measure.db`
  (schema version 2, migrated on open) has `events.check_id` with a
  unique index per tenant; an event whose id is known changes nothing
  (`ON CONFLICT DO NOTHING`, then no rollup). Events without the id
  (older workers) count as before; ids are forgotten with the events
  after `measurement.keep_events`.
- **P3 The list showed jobs as done that answered 410.** A finished job
  past its expiry is not served (`jobs.Manager.Get`), but until the
  sweep expired it, and for as long as Z3 holds it for its archive (up to
  the retention days behind a failing provider) or a pending callback,
  `GET /jobs` and the panel listed it as `done` with links that answered
  410, the state filter `done` found it, and the dashboard counted it as
  buffered. `store.DB.Jobs` lists it as `expired` (the filter `expired`
  finds it, `done` and `failed` do not), and `JobCounts` leaves it out.
- **P4 An answer cut off by a dying worker was not failed over.** The
  gateway tried another worker when a worker could not be reached or its
  connection broke before the headers, but a connection that broke in
  the middle of the answer (the worker died after it had begun to send)
  failed the check, and an asynchronous job with it. Now that a check
  counts once (P2), such a broken answer (an I/O error, not a syntax
  error, below the envelope limit) is `ErrUnavailable` too: another
  worker is tried and the failure counts towards marking the worker down.

### Tenth review after M14

A tenth pass (O for its findings) over the commits since the ninth
review, with the failover of P4 and what a job does when its workers
fail in focus. `go test -race ./...` in `server/` passed before the
changes. Found and fixed:

- **O1 An invoice that kills its workers was sent to them for ten
  minutes.** A job whose check finds no healthy worker waits for one
  (`jobs.no_worker_wait`) and its start does not count as an attempt.
  But the pool answered `ErrNoWorker` also when every worker it tried
  broke the connection after the check was sent (a reset, or since P4 an
  answer cut off), so an invoice that crashes a worker (out of memory)
  was sent to up to `workers.attempts` workers every 5 s until the wait
  ended, taking them down again and again. Such an error now also wraps
  `checker.ErrWorkersFailed` (the pool sets it when a connection broke
  after it was made, `errBroken` of the `RemoteWorker`), and the job
  counts that start towards `jobs.max_attempts`, so it fails after three.
  A connection that could not be made, a 502 or 503 and busy workers
  did not begin the check: the job still waits without counting. (A
  proxy between gateway and worker that answers 502 for a worker that
  died in a check hides the break; the workers are meant to be reached
  directly.)

### Eleventh review after M14

An eleventh pass (N for its findings) over the commits since the tenth
review and over the paths where background work meets an administrator's
action. `go test -race ./...` in `server/` passed before the changes.
Found and fixed:

- **N1 A recount could lose an archive from the usage.** The fourth
  review left the recount beside a background archiving as accepted,
  thinking only of the archive listed and then added again (too high).
  The other order is worse: the recount lists a tenant's objects, an
  archiver puts an archive and adds it to `usage`, and then the recount
  sets the usage to its older listing, so the archive is missing from the
  usage (shown in the admin portal, requirement 11) until the next
  recount, and its later deletion subtracts it below the truth. Archivings
  and deletions of archives now hold a shared lock (`retention.Manager`
  `countMu`) from their first object to the change of the usage; the
  recount holds it exclusively per tenant, from the listing to
  `SetUsage`, so an archiver waits at most for the listing of one tenant.
- **N2 The limiter's clean-up let an attempt go free.** Every 1024th
  attempt `auth.Limiter` forgets the buckets that are full (the login
  limits per address and per user, the API key rate). It ran after the
  bucket of that attempt was taken, so a key whose bucket was full (its
  first attempt, or one after a pause) lost it from the map and the
  attempt was charged to a bucket no longer kept. The clean-up now runs
  before the bucket is taken; `TestLimiterForget` covers it.
- **N3 A lower `buffer.max_ttl` did not shorten the TTLs chosen before.**
  The panel refuses an owner's buffer TTL above `buffer.max_ttl`, but
  the jobs used the stored choice as it was: an operator who lowered the
  cap (from 30 days to 7, say) kept the invoices of tenants that had
  chosen 30 days for 30 days, unlike the administrator's per-tenant cap,
  which applies to earlier choices too. `jobs.Options.MaxTTL` now caps a
  tenant's own choice; the configured default `buffer.ttl` is the
  operator's and is left as it is.
- Held: the O1 and P4 failover paths, the callback guard and its dialer,
  the OIDC flow binding and guarded client, the API key and session
  checks against the tenant of the address, the shared entry point, the
  measurement key, ingest and outbox, the archive pages and downloads,
  and the TTL and retention validation of both panels. `go test -race
  ./...` in `server/` passed on the final state, and the server tests
  passed twice in shuffled order (before N2 and N3).

### Twelfth review after M14

A twelfth pass over the commits since the eleventh review, mostly N3 (the
lowered `buffer.max_ttl`) and what it touches. Its findings are named L,
skipping M so they are not taken for milestones. `go test -race ./...`
in `server/` passed before the changes. Found and fixed:

- **L1 The settings forms refused themselves after N3.** Both panels
  showed a TTL as stored: the owner's choice in the tenant panel, the
  per-tenant cap in the admin panel. Stored before `buffer.max_ttl` was
  lowered, it is above the cap, so saving the form as shown was refused
  as too long; an owner could not change the report language, and an
  administrator could not even disable the tenant, without shortening the
  TTL first. Both forms now show the value capped, as it applies
  (`TestPanelSecretAndSettings`, `TestAdminTenantSettings`).
- **L2 `buffer.ttl` above `buffer.max_ttl`.** The tenant panel shows the
  server's default capped by `buffer.max_ttl`, while the jobs use
  `buffer.ttl` as configured, so a default above the cap kept invoices
  longer than the panel said. The configuration now refuses it.
- **L3 The CLI's `tenant set-buffer-ttl`** took any positive duration;
  it now asks for at least a minute, as the panel does. It does not know
  the configuration, so it does not refuse a TTL above `buffer.max_ttl`;
  the jobs cap it (N3) and the README says so.
- Held: the TTL caps in the jobs (N3), the recount lock (N1), the
  limiter (N2). `go test -race ./...` in `server/` passed on the final
  state; gofmt and `go vet` are clean. No dependencies were added.

### go-xslt 0.4.3

go-xslt went from 0.4.1 to 0.4.3 in all three modules (root, `server/`,
`cmd/invocheck-app`). Both releases are performance work on the engine
with no change to its API and, by their release notes, byte-identical
output; invocheck needed no code change, and every test and golden file
passed unchanged. `go mod tidy` in `server/` also moved minio-go and
sftp, which the server imports, from indirect to direct requirements.

Measured on the same machine, old and new alternating (a shared,
noisy machine, so times are rounded; allocations are exact):

- A small check allocates 15 % fewer bytes and 21 % fewer objects, with
  the HTML report 15 % and 19 % fewer; with the HTML report it is about
  15 % faster, without about 5 %. `New` allocates 4 % fewer bytes and
  14 % fewer objects; its time did not change measurably.
- An invoice with 4000 lines: 21 % faster. 2000 tax subtotals: 17 %
  faster. 2000 and 8000 notes: unchanged. The growth with the square of
  repeated elements remains; it lies in the engine's matching of the
  CEN patterns, which these releases did not touch.
- Neither release adds an API that invocheck could use: validating
  against a compiled schema is still not possible, so every check still
  compiles the schema of the structure.

### End-to-end test of the compose stack

`deploy/e2e/run.sh` builds the image, brings up `deploy/docker-compose.yml`
(gateway, two workers, measurement, MinIO, SFTP) with the overrides of
`deploy/e2e/compose.e2e.yml`, runs the S3 conformance test of
`server/blob` against its MinIO and the test `server/e2e` (build tag
`e2e`), and tears the stack down; README, Tests, says what it covers.
The test is a Go test rather than a shell script: it reuses
`callback.Verify` for the signature and `blob.NewS3` to list MinIO, and
keeps a cookie jar for the admin panel. It drives the stack only from
outside (HTTP, the CLI through `docker compose exec`, `docker compose
kill`), so it tests the image as shipped. Its first runs found two
faults of the deployment, not of the code:

- **Workers did not start in the image.** `COPY /out/tmp /tmp` copies the
  directory's contents and creates `/tmp` with mode 0755 owned by root;
  a tmpfs mounted there (`--tmpfs /tmp`, compose `tmpfs:`) takes that
  mode, so user 65532 could not create the checker's temporary directory
  and every worker (and an all-in-one container) stopped with
  `temporary directory: permission denied`. The gateway, which checks
  nothing, came up, so the compose stack looked healthy until the first
  check (503). The Dockerfile now copies a prepared tree (`/tmp` 1777,
  `/var/lib/invocheck` 0700 owned by 65532) to `/`.
- **SFTP retention failed with permission denied.** The volume mounted at
  `/home/invocheck/upload` makes the directory exist, owned by root, and
  atmoz/sftp sets the owner only of directories it creates.
  `deploy/sftp/upload-dir.sh` (run before sshd like `hostkey.sh`) gives
  it to the user.

Docker Hub no longer serves `minio/minio` and `minio/mc` here ("pull
access denied"; MinIO stopped publishing community images). The compose
file keeps them as the documented default; `run.sh` falls back to
`bitnamilegacy/minio` (server and `mc` in one, unmaintained, for tests
only) through `deploy/e2e/compose.minio-legacy.yml`. The Dockerfile takes
an optional build secret `build_ca` for builds behind a TLS-intercepting
proxy; it is used for `go mod download` only and is not in any layer.

### Metrics

Prometheus metrics for every role (2.14, README "Metrics").

- **Hand-written exporter, not prometheus/client_golang.** The server
  needs about thirty metrics of three kinds (counters, histograms, gauges
  read at the scrape); `server/metrics` writes the text format 0.0.4 in
  about 400 lines. The client library would bring its dependency tree
  (protobuf, procfs, client_model, common) into a module that keeps its
  dependencies few and into the licences listing; OpenMetrics, exemplars
  and native histograms are not needed. The process metrics are reduced
  to `process_start_time_seconds`, `go_goroutines` and
  `go_memstats_heap_alloc_bytes`. A test checks the exposition byte for
  byte (escaping, sorting, cumulative buckets) and every line against
  the format.
- **Separate listener, not a path of the API.** `metrics.listen` (off by
  default) with an optional bearer `metrics.token` (or `token_file`).
  A path below the API would share the tenant routing and the reserved
  names and be reachable from wherever the API is; a listener of its own
  stays on the internal network like the workers. It also serves
  `/healthz`. Validation refuses the role's own address.
- **Labels.** Route: the API's ServeMux pattern (set by `api.Handler`),
  else a fixed name set in `app.New` (`panel`, `admin`, `shared`,
  `shared_api_other`, `api_other`, `healthz`, `readyz`, `redirect`,
  `unknown`), and on workers and the measurement server by path
  (`internal_check`, `internal_other`, `measure`, `healthz`). Tenant: the
  resolved slug, bounded by `metrics.max_tenants` (first come, first
  labelled, per process; the rest `_other`); on the shared entry point's
  API the key check sets it once the key has named the tenant. Status as
  class (`2xx`), not code, to keep the
  series few.
- **Gauges read at the scrape.** The queue depth, worker state and outbox
  status come from memory or the outbox database; the oldest queued job,
  the pending callback deliveries and the archive bytes per provider are
  one indexed or aggregate query of `main.db` each per scrape (10 s
  timeout). The archive sum scans the `archives` table; with millions of
  archives, scrape less often.
- **Check duration** is measured where the check runs (worker, or the
  all-in-one process), without the wait for a slot; the gateway's view
  including the network is `invocheck_http_request_duration_seconds` of
  the API route.
- **Compose.** Every invocheck service sets `INVOCHECK_METRICS_LISTEN=:9100`
  (exposed on the compose network only; the gateway's also on
  `127.0.0.1:9100` of the host); no Prometheus container. The end-to-end
  test scrapes the gateway's metrics (`E2E_METRICS_URL`).
- **Not done:** per-tenant check durations on the workers (the workers
  know only tenant ids; the gateway's request metrics carry the tenant),
  metrics of the measurement store itself beyond its requests (the admin
  panel's statistics cover the counts), and a ready-made Prometheus
  scrape configuration.
- **Verified** by tests of the exposition (`server/metrics`), of each
  instrumented part, of the labels through `app.New` (unknown tenants and
  tenants beyond the limit get no label value of their own), of all three
  roles in one process (`TestServeGatewayWorker`), and by
  `deploy/e2e/run.sh`, which scrapes the compose gateway's metrics.

### Tenant fairness and limits

Fair scheduling between tenants and limits per tenant set in the admin
panel (README "Tenant limits and fair scheduling").

- **Round robin, not weighted fair queuing.** The jobs manager keeps one
  FIFO queue per tenant and a ring of the tenants with waiting jobs; a
  runner takes the first job of the next tenant in turn. A tenant new to
  the ring gets its turn after the tenants already waiting. Weights per
  tenant were left out: no requirement names priorities, and an
  administrator who wants to hold a tenant back has its limit of checks
  at once. `jobs.queue` and `jobs.tenant_queue` stay as they were.
- **One limit of checks at once for sync and async.** `limits.Guard`
  counts the tenant's checks running: synchronous checks of the API and
  the panel upload take a slot or are refused with 429
  `too_many_checks` (`Retry-After: 1`), and a runner passes over a
  tenant without a free slot (`jobs.Options.Slots`) and takes another
  tenant's job; a released slot wakes a runner, also one released by a
  sync check (`Guard.OnRelease` calls `Manager.Wake`), and an idle runner
  with jobs passed over looks again every second as a fallback. Sync checks are refused
  rather than queued, because their client waits on the connection and
  `http.sync_timeout` bounds the wait already. A tenant whose limit is
  taken by its own jobs therefore gets 429 for a sync check; that is the
  meaning of "checks at once".
- **Requests a minute** are a token bucket per tenant (burst = the
  limit), after the API key check (an unauthenticated request does not
  use up a tenant's budget) and after `http.rate_per_key`; the
  Retry-After is the time to the next token.
- **Largest upload** bounds the request body of the tenant's API
  requests (`http.MaxBytesReader`, 413 at once for a larger
  `Content-Length`) and the invoice of a panel upload; `http.max_body`
  still caps everything. With multipart, the form's overhead counts.
- **Daily quota** in `main.db` (migration 0007, `tenant_daily(tenant_id,
  day, checks)`), so a restart does not reset it: an accepted check is
  counted by one `INSERT … ON CONFLICT DO UPDATE … WHERE checks < quota`,
  which is atomic, and taken back when the server could not do the check
  (no worker, full queue, internal error; not after a sync timeout, which
  did use a slot). The day is UTC; 429 `daily_quota` with Retry-After to
  midnight UTC. Every check is counted, with or without a quota, so the
  panels show the checks of the day; the jobs sweeper deletes counts
  older than 62 days.
- **Defaults.** `tenant_limits` in the configuration gives each limit a
  default for the tenants that have not set it (0 everywhere by default:
  no limits unless configured). A tenant cannot be exempted from a
  default other than by a higher limit of its own. The admin page shows
  the defaults beside the form; the usage shows the limits in force.
- **Where the limits live.** In `settings_json.limits` of the tenant (no
  schema change), set by the admin form or `tenant set-limits` (which
  replaces all four) through `SetTenantLimits`. The guard caches a tenant's limits for 5 s; the admin
  panel's process puts a saved change into its cache at once. Running
  counts and buckets are in memory of the gateway or all-in-one process,
  which is the only process serving the API (workers do not see
  tenants' limits).
- **Usage in the panels.** The tenant overview and the admin's tenant page
  show each limit with its usage: checks running and jobs waiting, checks
  today, requests left now, the upload limit.
- **Not done:** a limit per API key other than `http.rate_per_key`,
  limits that the tenant's owners see as a history (only today).
- **Metrics.** `invocheck_tenant_limit_refusals_total{limit}` counts the
  refusals by limit, without a tenant label (the request metrics count
  the 429s and 413s by tenant and route).
- **Verified** by tests of the round robin and of the slots in the jobs
  manager (`TestFairBetweenTenants`: a quiet tenant's jobs submitted
  after twenty of a noisy tenant's are checked second and fourth, not
  after the backlog; `TestTenantSlots`), of the guard (buckets, quota,
  refunds, cache, middleware), and through `app.New`: 429 with
  Retry-After for each limit while another tenant is served
  (`TestTenantRateLimit`, `TestTenantDailyQuota`, `TestTenantMaxUpload`,
  `TestTenantConcurrentSync`), a noisy tenant's twenty jobs do not delay
  another tenant's job (`TestNoisyTenantDoesNotStarve`), and the admin
  form, the usage in both panels and the refused panel upload
  (`TestPanelLimits`).

### Linux packages

- **Packages.** `deploy/linux/package.sh VERSION ARCH [OUTDIR]` builds
  the static binary and, from it, the tarball and with nfpm
  (`deploy/linux/nfpm.yaml`, pinned v2.43.0) a .deb and an .rpm. The
  release workflow runs it for amd64 and arm64 and publishes all three
  (and their checksums); it also checks the binary path and the conffile
  of the .deb. One package per architecture for every distribution: the
  binary has no shared libraries. A prerelease version `0.1.0-rc.1`
  becomes `0.1.0~rc.1` in both formats (sorts before `0.1.0`). Install
  guide: `docs/install-linux.md`.
- **A system user, not `DynamicUser=`.** The unit (now
  `deploy/linux/invocheck-server.service`, `/usr/bin`) ran as a dynamic
  user, which made the admin subcommands awkward (`systemd-run -p
  DynamicUser=yes ...`) and the owner of `/var/lib/invocheck` a changing
  uid. It now runs as `invocheck`, created by `sysusers.d` (fallback:
  `useradd` in the post-install script); `sudo -u invocheck
  invocheck-server ...` runs the subcommands. `tmpfiles.d` makes
  `/etc/invocheck` 0750 root:invocheck and `/var/lib/invocheck` 0700.
  `ConfigurationDirectory=` is gone (the package owns the directory).
- **Hardening** as before plus `PrivateUsers=` and `RemoveIPC=`;
  `systemd-analyze security --offline=true` rates the unit 1.1 ("OK");
  what is left is network access (`PrivateNetwork=`, `IPAddressDeny=`),
  which the service needs.
- **Configuration** `/etc/invocheck/server.yaml` is a conffile
  (`config|noreplace`), packaged as root:root 0640 and given to the group
  `invocheck` by the post-install script (the user does not exist when
  the archive is unpacked). Secrets stay in the optional
  `/etc/invocheck/server.env` (root 0600, read by systemd).
- **Lifecycle.** A fresh install is not enabled or started (it needs
  tenants and keys first; Fedora's preset default is the same). An
  upgrade restarts a running service (`try-restart`). Removal stops and
  disables service and socket; the state in `/var/lib/invocheck` and the
  user stay, also on purge, because the database holds tenants, keys and
  buffered invoices: the guide says how to remove them.
- **Socket activation** (`invocheck-server.socket`, not enabled): the
  server takes one stream socket of `LISTEN_FDS` (checked against
  `LISTEN_PID`; the variables are unset) as the role's main listener
  (`http.listen`, `workers.listen` or `measurement.listen`); more than one
  socket, or a datagram socket, is an error; the metrics listener always
  listens itself. Cheap (no dependency, about 50 lines) and it lets the
  service without capabilities serve port 443.
- **Logs** go to the journal (stderr); no logrotate configuration.
- **Reproducible**: `package.sh` sets `SOURCE_DATE_EPOCH` to the time of
  the last commit (nfpm and the tarball use it); two builds of a commit
  are byte for byte the same.
- **Smoke test under systemd.** No systemd container could run in the
  environment the packages were built in, so `deploy/linux/smoke-test.sh`
  does it on a GitHub runner: the CI job `linux-package` (every push)
  and the release job (amd64) install the .deb, check user and modes,
  create a tenant and key as `invocheck`, check a valid invoice through
  the API under the full sandbox, require an exposure of at most 2.0,
  start the service through the socket on another port and remove the
  package.
- **Not done:** an apt/dnf repository (the packages are release assets),
  package signatures (nfpm can sign with a GPG key once there is one),
  an SELinux policy module (the service runs as `unconfined_service_t`),
  and a run of the .rpm under systemd (the runners are Ubuntu).
- **Verified** by `activation_test.go` (a passed TCP socket serves HTTP;
  other process, zero, several and datagram sockets), by the packaged
  binary under `systemd-socket-activate` (serves on the passed socket,
  not on `http.listen`), and by building the
  packages locally and installing them in Debian 12 and Fedora 41
  containers: user, modes, a subcommand as `invocheck`, conffile kept on
  reinstall, removal keeps the state. The unit passes `systemd-analyze
  verify` and `security --offline=true`; its start under systemd is the
  smoke test's.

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
seventh Z1 to Z5, an eighth Q1 to Q5, a ninth P1 to P4, a tenth
O1, an eleventh N1 to N3, a twelfth L1 to L3, a thirteenth K1 to K2 and a fourteenth J1 and
on (summarised in section 5, in detail in
[server-history.md](server-history.md)). Prometheus metrics for every
role are done as well (2.14; "Metrics" in server-history.md), fair scheduling
of the jobs between tenants with limits per tenant ("Tenant fairness and
limits" in server-history.md), and .deb and .rpm packages with a system user and
socket activation ("Linux packages" in server-history.md), and an
OpenAPI 3.1 description of the public API with a reference page in the
tenant panel and a client guide (2.5, [api.md](api.md)). The API and the
panel also take a PDF of ZUGFeRD / Factur-X (2.5; the library reads the
embedded XML); the PDF scenarios of the library (`internal/pdfscenarios`:
each profile, XMP levels, AFRelationship, several XMLs, no XML, broken
cross-reference, incremental updates, encryption, a very large file) give
the same exact findings through `POST /api/v1/check` and as a job
(`TestPDFScenariosAPI`).
Batch checks are done (2.6: a ZIP or a form of invoices, each file a
job, with a summary as JSON, CSV and HTML, polling or one callback,
and pages in the tenant panel). E-mail ingestion is done (2.6: a
tenant's IMAP mailbox polled, each XML/PDF attachment a job counted as
the mode "mail", answers by SMTP with the HTML reports, and the valid
invoices, or all with their reports, forwarded to the tenant's own
address such as its accounts payable inbox). Tenant rule
profiles are done (section 5, "API, jobs and callbacks": a CIUS to
enforce, severity overrides with an audit trail, own XSLT/Schematron
rules in a sandbox; panel page and `/api/v1/profile`).
Two-factor login (TOTP with recovery codes, the key as a QR code) and an account page with
the user's own password are done for both panels (section 5, "Panels and
logins").
Invoice facts and search are done (section 5, "API, jobs and
callbacks": number, date, parties and amount of each checked invoice in
the API, the panel and batch summaries; `q` searches them).
Connecting a mailbox by signing in at Microsoft 365 or Google is done
(2.6, `mail.oauth`: one redirect URI at the shared entry point, the
refresh token kept and its rotations stored).
Redelivery of callbacks is done (section 5, "API, jobs and callbacks":
`POST /jobs/{id}/callback` and `/batches/{id}/callback`, a Callbacks page
in the tenant panel and the callback on the job and batch pages).
A test delivery checks a callback receiver before the first job
(`POST /api/v1/callbacks/test` and a form on the Callbacks page), and
each delivery keeps the history of its attempts (`GET
/api/v1/jobs/{id}/callback`, the job and batch pages).
E-mail notifications of the tenants are done (section 5, "API, jobs and
callbacks": failed callbacks, expiring API keys, a failing mailbox, the
daily quota, by the platform's SMTP server `notify.*`), and a weekly
summary of the checks if the owners turn it on (also `GET
/api/v1/summary`).
Share links of reports are done (section 5, "API, jobs and callbacks":
`{tenant}/share/{token}` shows a job's HTML report without an account;
`/jobs/{id}/shares` and the job's page in the panel make and revoke them).
A Sellers page and `GET /api/v1/sellers` are done (section 5, "API,
jobs and callbacks": the checked invoices in the buffer by seller, by
verdict, the worst first; `seller=` filters the checks).
Submission links are done (section 5, "API, jobs and callbacks": an
owner gives a supplier a link at `{tenant}/submit/{token}` to upload
invoices without an account; the supplier sees the verdict and the report
at once, the tenant the checks with origin `link`; the API manages them
at `/api/v1/submit-links`). A link can forward the valid invoices
uploaded through it to an address of the tenant, such as its accounts
payable inbox (section 5, "API, jobs and callbacks").
Reports can be mailed to the supplier from a check's page (section 5,
"API, jobs and callbacks": the seller's address from the invoice
proposed, the errors in the text, the HTML report attached, by the
platform's SMTP server `notify.*` with `Reply-To` the user; also by
`POST /api/v1/jobs/{id}/mail`).
Owners can have them mailed automatically for each invalid check sent
by the API or the panel (section 5, "API, jobs and callbacks").
Seller contacts keep the tenant's own address of a seller for these
mails and can leave a seller out of the automatic ones (section 5);
they import from and export to a CSV file, such as an ERP's vendor list.
Checks can be marked as handled with a note, and the open ones listed
(section 5, "API, jobs and callbacks"; panel and `PUT
/api/v1/jobs/{id}/handled`).
A valid check of an invoice marks the open invalid checks of the same
invoice as handled (corrected by the supplier; owners can turn it off).
Checks can be assigned to a user of the tenant, and each user lists its
own open ones (section 5; panel and `PUT /api/v1/jobs/{id}/assignee`).
Several checks are marked, reopened, assigned, unassigned, commented or deleted at once
(section 5; tick boxes in the panel's list, `POST /api/v1/jobs/bulk`).
A seller contact can name the user responsible for the seller; the
seller's checks that end invalid or rejected are then assigned to that
user (section 5).
Each user can have a reminder of its open checks mailed each weekday
morning, optionally with the open invalid or rejected checks assigned to nobody
(section 5; the account page).
Owners hand a user's open checks and sellers over to another user or
to nobody, such as when the user leaves (section 5; the users page).
Each check has a history of what happened to it, for every user of the
tenant (section 5; its page and `GET /api/v1/jobs/{id}/history`), and
users and API keys comment on it there (`/api/v1/jobs/{id}/comments`;
the assignee gets the comments by mail) and delete their comments
(owners any; the deletion stays in the history).
Repeated invoices are recognised (section 5, "API, jobs and callbacks":
a check of an invoice the tenant checked before names the first check,
`repeat=` and `same_as=` filter the checks, and the forward of the
e-mail ingestion sends the same invoice file only once).
A German user handbook for operators and tenants is
[handbuch.md](handbuch.md); its commands were run against the server,
and its screenshots (`docs/handbuch/`) come from those runs.
Optional encryption at rest of the archive is done too (2.12,
`blob.encryption`: per-tenant data keys under configured master keys,
`keys rotate`, `retention encrypt` for older archives).
High availability is designed as milestones H1 to H9 (section 4); H1 is
done: the main database can be PostgreSQL (`database.driver`), with the
tests of the store and the packages on it run there in CI. H2 is done:
the jobs table is the queue, claimed under leases. H4 is done for
PostgreSQL: the per-tenant, per-key and login rate limits count in a
shared table. H3 is done: the job buffer can be a blob provider
(`buffer.provider`, sealed with `blob.encryption`), so every gateway
serves every job. H7 is done: the measurement database can be
PostgreSQL (`measurement.database`), shared by several measurement
servers. H9 is done: `db copy` moves a single node's databases to
PostgreSQL. H6 is done: the sweepers run under leader leases and
callback deliveries are claimed. H5 is done. H8 is done:
`deploy/ha/` runs two gateways behind Caddy on one PostgreSQL with the
buffer in MinIO and one measurement database, and kills one mid-run.
The limit of checks at once per tenant is counted across the gateways
on PostgreSQL too (`check_slots`, after the HA review). A load test of
several tenants (`loadtest -profile tenants`, `deploy/ha/load.sh`)
measured both setups; it led to fair turns per tenant in the check
slots (section 5, "Fairness and limits"; numbers in the README,
"Capacity and sizing").
Milestones are listed at the end with their status; each milestone
updates this document where it changes a decision, and section 5 (with
server-history.md in detail) records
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
        |  api, panel, admin, shared;  jobs (queue in table)   |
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
  loadtest/               load generator of `invocheck-server loadtest`: concurrent
                          sync checks, polled and callback jobs, several tenants
                          with bursts, latency and queue-wait percentiles per tenant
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
- `audit_log(id, at, tenant_id NULL for the platform, actor, action,
  target, detail, ip)`: the audit log of the panels and the subcommands;
  a tenant's entries are deleted with it, entries older than
  `audit.retention` hourly.
- `deleted_tenants(id PK, slug, deleted_at)`: the ids of deleted tenants,
  never given again (the measurement counts by tenant id).
- `notices(tenant_id, notice_key, created_at, PK (tenant_id, notice_key))`:
  the events of the e-mail notifications already mailed (section 5).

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
- `documents(tenant_id, key_hash, first_at, mode NULL, verdict NULL,
  PRIMARY KEY (tenant_id, key_hash))`: the distinct documents with the
  time and group of their first check; inserted with `ON CONFLICT DO
  NOTHING`, so a repeated key counts once. A check of the key that
  happened earlier but arrives later (batches of two workers need not
  arrive in order) takes the document over: one document less in the
  group of `first_at`, one more in its own (review E1; `mode` and
  `verdict` are version 3 of the schema, filled from the events when
  migrated; a document without them stays where it was counted).
- `daily(tenant_id, day, mode, verdict, checks, documents, uncountable)`:
  a rolled-up table maintained on ingest, the source of the statistics
  pages. Documents are counted on the day of their first check.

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
  `http.trust_proxy` names the proxy's network, and of several values the
  last, which the proxy wrote (one that appends leaves the client's own
  before it, BL2).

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
| `POST /api/v1/check` | sync | body: the invoice XML (`application/xml`), a PDF with the XML embedded (`application/pdf`, ZUGFeRD / Factur-X; recognised by content, also in a form), or `multipart/form-data` with field `invoice`. Query or header: `lang=de|en`, `html=1`. Response 200 with the JSON report (`invocheck.Report` plus `id`, `verdict`, `explanation`; with `html=1` the HTML is in `html`, or `Accept: text/html` returns the page) |
| `POST /api/v1/jobs` | poll | same body; 202 with `{id, status: "queued", url}`. `callback_url` (query, form field, or header `X-Callback-Url`) makes it a callback job |
| `GET /api/v1/jobs/{id}` | poll | the job: state, timestamps, and the report when done |
| `GET /api/v1/jobs/{id}/report.html` | poll | the HTML report |
| `GET /api/v1/jobs/{id}/invoice.xml` | poll | the input, while buffered |
| `DELETE /api/v1/jobs/{id}` | poll | drops the job and its buffer |
| `POST`, `GET /api/v1/jobs/{id}/shares`, `DELETE .../shares/{share}` | poll | share links of the job's HTML report (section 5) |
| `GET /api/v1/jobs` | poll | the tenant's jobs, newest first, paged; filters `mode`, `state`, `verdict`, `q`, `seller` |
| `GET /api/v1/sellers` | poll | the done jobs in the buffer grouped by seller, by verdict (section 5) |

Sync checks are also recorded as jobs (state `done`, mode `sync`) so the
buffer and the retention view include them; the response does not wait for
anything but the check. A sync request that would exceed
`http.sync_timeout` (default 60 s) answers 503 with a hint to use a job.

Errors are JSON `{error: {code, message}}` with the HTTP status; 413 for a
body over the limit, 415 for a content type that is not XML, 401/403 for
auth, 404 for a job of another tenant (never 403: existence is not leaked).

The API is described in OpenAPI 3.1 in `server/api/openapi.yaml`,
embedded in the binary (`api.OpenAPI`) and served at `/openapi.yaml` on
every host, before the tenant resolution and without a key (no slug can
contain a dot, so the path cannot shadow a tenant; it holds nothing of a
tenant). Its paths are below the tenant prefix, with the path,
subdomain and shared addressing as three `servers`; the callback is an
OpenAPI `callback` of `createJob` with the signature headers. A test
(`api.TestOpenAPIRoutes`) fails when a route of the router is not in
the description or the description has one the router does not serve;
another checks that every `$ref` resolves, operation ids are unique and
path parameters are declared; `TestOpenAPISchemas` that the schemas
name exactly the JSON fields of the Go types the API writes, and
`TestOpenAPIErrorCodes` that every error code of the API, the key
check and the limits is named. The tenant panel's page **API**
(`/panel/api`, every member) renders the same file on the server with
`html/template` (no script, no build step): the tenant's base URL,
authentication, every operation with parameters, body, responses and
callback. The texts of the description are English in both panel
languages. [api.md](api.md) has client examples and the signature
check in Go, Python and Node.js.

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

- The gateway's runners claim the queued rows of the `jobs` table under
  a lease (H2; before, an in-memory queue fed from the table). On SQLite
  a start queues every `running` job again, as a crash may have cut it
  off; on PostgreSQL a job whose lease ran out is queued again; checks
  are pure so a repeat is harmless. Concurrency is bounded:
  `jobs.workers` runners per gateway (in-process slots in all-in-one),
  and each remote worker runs at most `workers.slots` checks at once
  (more are answered busy and tried on another worker).
- The buffer: input and results are files under `data_dir/buffer/{tenant}/
  {job}/` (`invoice.xml`, `report.json`, `report.html`), the row in `jobs`.
  `expires_at = finished_at + buffer.ttl` (default 24 h; per-tenant
  override `settings.buffer_ttl`). A sweeper runs every `buffer.sweep`
  (default 5 min) and deletes expired rows and files; a GET of an expired
  job is 410. A job is marked expired only once its files are removed,
  so files the buffer could not remove (a shared provider out of reach)
  are tried again by the next sweep, not left until the next start
  (BD1); a sweep stopped by 20 failed removals marks where it stopped,
  and the next starts after the mark and wraps round, so jobs whose
  files cannot be removed for good do not hold up the later ones (BE1).
  A job whose input cannot be read from the buffer, or whose
  report cannot be stored, for an error that may pass (a shared buffer's
  provider out of reach) is queued again after 5 s, counted towards
  `jobs.max_attempts`, and fails (refunded) only after them; a missing
  input or a sealed file that cannot be opened fails it at once, and a
  stop that cuts the read off leaves it as a check cut off (BA1).
- Job ids are 128-bit random, base32 without padding (26 chars). They are
  unguessable; the tenant scope is checked anyway.
- `failed` means the server could not check (the library returned an error:
  only a cancelled context, or no worker answered within
  `jobs.max_attempts`, or its input could not be read from the buffer or
  its report stored in it, BA1), or that the job was still queued at its expiry
  (U4 in server-history.md). An invalid invoice is `done` with verdict
  `invalid`, like the CLI.
- Batches (`POST /batches`, package `batches`): a ZIP or a multipart
  form becomes a row of `batches` and one ordinary job (mode `poll`,
  `jobs.batch_id`, `batch_pos`) per `.xml`/`.pdf` entry. Decision: the
  files are jobs, not one job with many inputs, so the fair queue, the
  limits of checks at once, retries, expiry, the per-file reports and
  the statistics (one event per file) need nothing new. The batch is
  queued whole or not at all: room for all its files in the queue, the
  daily quota counted per file (refunded if the batch is refused), and
  a failure while its files are written removes what was written. Its
  state is computed from its jobs (`running` while one is queued or
  running, `expired` when all are); its row goes with the sweep once its
  jobs are gone. A finished job keeps the hash of its document key
  (`count_key`, as the measurements hash it), so the summary tells
  distinct, duplicate and not countable documents without the reports;
  the findings by rule (summary.json, CSV, HTML) read the reports.
  Upload limits: `jobs.batch_max_files`, `jobs.batch_max_bytes`
  uncompressed, each file at most `http.max_body`, entries compressed
  more than 200:1 (above 1 MiB) refused as ZIP bombs, entries read no
  further than their header says, at most 4 × max files entries; unsafe
  entry names (absolute, `..`, control characters) refuse the archive;
  nested ZIPs, encrypted entries and other extensions are skipped and
  listed. A batch with a callback URL gets one delivery (a row of
  `callback_deliveries` with `batch_id`) in the transaction that ends
  its last file (done, failed in the queue, or deleted), the batch's
  row locked first, so two last files ending at once on PostgreSQL
  cannot both miss the end; a batch whose files all ended before they
  were all written ends when they are.
- E-mail ingestion (package `mail`, tables `mail_accounts` and
  `mail_messages`): an owner configures an IMAP mailbox in the panel;
  one process polls the due mailboxes (the leader lease `mail.poll`;
  every gateway on SQLite is the only one), and each XML/PDF attachment
  becomes an ordinary job of mode `poll` with `jobs.origin = 'mail'`.
  Decision: `origin` instead of a fourth job mode, because the CHECK of
  `jobs.mode` cannot be changed in SQLite without making the table anew
  (and its dependants with it); the job is counted by the measurements
  in the mode `mail` (`Job.MeasureMode`), so the statistics show it as
  its own mode while the queue, limits and API treat it as a poll job.
  A mail is recorded under the SHA-256 of its Message-ID (else of its
  content) before it is moved, so a crash between the two does not check
  it twice; a mail whose invoices find no room in the queue or the daily
  quota stays in the folder. The answer is sent by the poller once all
  the mail's jobs have ended (state in `mail_messages`, up to five
  attempts), never to an automatic
  mail's sender (also a bounce: `multipart/report`, the null return
  path, a mailer daemon; review BV1); a fixed address gets those of
  automatic mails, not of answers, bounces and the answers' own address
  (BV2). A mail's body is read as it arrives and refused beyond
  `mail.max_message`, whatever size the server announced (BV3). Secrets are sealed with the
  tenant's data key (`seal.SealSecret`, "s:" prefix) when
  `blob.encryption` is on, else stored in the clear ("p:"), as the OIDC
  client secret; a new server host asks for the secret again. Servers,
  and the OAuth2 token URL (no proxy, no redirects; review BT1), are
  dialled under the callback guard's address policy
  (`mail.allow_private`, `mail.allow_networks`); TLS or STARTTLS unless
  `mail.allow_insecure`. Libraries: emersion/go-imap v2, go-message,
  go-smtp, go-sasl (MIT). Tests: an in-memory IMAP server
  (go-imap's imapmemserver) and a go-smtp server in process; the
  compose E2E with `E2E_MAIL=1` runs it against GreenMail (profile
  `mail`). A relay that offers no SMTP AUTH gets no credentials.
  Forwarding (`mail_accounts.forward`: none, valid, all;
  `forward_address`): the mail records its forward address and mode
  when it is taken, and the poller sends the forward like the answer,
  once all its jobs have ended (`forward_state`, five attempts, `skipped`
  when no invoice qualifies). Decision: the invoices are sent as new
  attachments of a mail of the server (not the original mail as a
  `message/rfc822` attachment), because the inboxes of accounts payable
  and ERP systems read invoice attachments at the top level; `Reply-To`
  is the original sender. Not forwarded: answers, bounces and mails from
  the replies' own address; the panel refuses the mailbox's own address
  as the target, so forwards cannot loop. In the mode valid an invoice
  file that was forwarded before (`jobs.forwarded_hash`, the SHA-256 of
  the file, set once a forward is sent; `ForwardedBefore`) is not
  forwarded again; in the mode all it is, marked as a repeat. Decision
  (review BX1): not by the counting key (seller and number) and not by
  an earlier valid check alone: a correction under the same number, or a
  forgery that came first, must reach accounts payable, and an invoice
  received while forwarding was off or failed was never passed on.
- Connecting a mailbox by signing in (`mail.oauth`, decision): the
  operator registers one OAuth2 application per provider (Microsoft
  365, Google) with one redirect URI for all tenants, the shared entry
  point's `/mail/oauth` (per-tenant URIs would have to be registered
  one by one, and in subdomain mode cannot be). The owner's
  `GET /panel/mail/oauth/start` sets a flow cookie (tenant, user, time,
  nonce, PKCE verifier, provider; ten minutes) and sends the browser to
  the provider with the state `{slug}.{nonce}`; the shared entry point
  sends the answer on to `/{slug}/panel/mail/oauth`, which takes it only
  with the cookie of this browser, this owner and a matching state, so
  a sign-in cannot be completed into another tenant. The code is
  exchanged with the operator's client (through the environment's
  proxy, not the tenants' address policy: the endpoints are the
  operator's), the address taken from the ID token (straight from the
  token endpoint over TLS, so unsigned is enough; it is only the user
  name), the mailbox set to the provider's IMAP and SMTP servers with
  `mail_accounts.oauth_provider`; polls take the client and token URL
  from the configuration by that name. A save by hand keeps the
  provider while host, token URL, client id and the token stay; else
  the mailbox is one set up by hand. A refresh token rotated by the
  provider (or by a tenant's own token URL) replaces the stored one,
  only if that is still the one used (`ReplaceMailSecret`).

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
  A session that cannot be read (the database out of reach) is answered
  503 with `Retry-After`, not as one logged out (BA2).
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

- Tenant: dashboard (recent jobs, verdicts, the checks of the last 14
  days as a chart), upload (sync check in the
  browser with the HTML report), jobs (the buffer and the retention view,
  with download of invoice and report while kept; filters by mode, state
  and verdict), the tenant's own statistics, users, API keys, OIDC,
  callback secret, defaults (language, buffer TTL within the admin's cap).
- Admin `/admin/`: tenants (create, edit name, enable/disable, retention
  days and storage provider, auth settings: password login, OIDC allowed,
  buffer TTL cap), domain mappings, statistics (per mode, per tenant, per
  day/week/month, countable and not countable, new documents and
  duplicates, by verdict; tables, the tenants side by side, a stacked
  bar chart per mode over time and CSV), storage usage (per tenant and total, and per provider),
  workers (health, in-flight), measurement (outbox depth, last delivery).

Charts are inline SVG laid out on the server (`panel/charts.go`): no
script and no inline style (the panel's CSP allows neither), colours
from classes in the stylesheet, a `<title>` per bar as its tooltip, the
same numbers in the tables. The charts of the modes share one scale. A
range of more than 400 periods shows a note instead of a chart.

The language of the panels follows the tenant default and the user's
`Accept-Language`, German and English, with texts in a map like the CLI.

Accessibility and layout: a skip link, a named main navigation, a
visible focus ring, labels for every control; each chart is `role="img"`
with a name, a `<title>` per bar and a folded table of its numbers in
its figure. The stylesheet's colours are custom properties with a dark
set under `prefers-color-scheme: dark` (text pairs at WCAG AA in both);
at phone width the navigation wraps below the brand and tables scroll.
`server/app/a11y_test.go` checks the rules on every rendered page in
both languages (no browser); the screenshots in `docs/` come from
`tools/panelshots` (Playwright) against the test server
`TestPanelDemoServer` with sample data.

### 2.10 Gateway, workers, internal protocol

The gateway forwards a check to a worker over HTTP:

```
POST {worker}/internal/v1/check
Authorization: Bearer <workers.shared_secret>
X-Invocheck-Tenant: <tenant id>      (for the measurement)
X-Invocheck-Mode: sync|poll|callback|mail (for the measurement)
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
counts once (normalisation drops the spaces, but keeps the slashes).
`resend-lab-supplies` is `xrechnung-university-lab-supplies` sent again as
a plain EN 16931 invoice with the VAT identifier `DE-135.724.680`: hyphen
and dots are dropped, so it counts once too. `resend-car-repair` is
`car-repair-fleet-deposit` sent again with a tax number added besides the
VAT identifier and the number in lower case: the VAT identifier wins, so
it counts once. Sent again with the tax number only, it is keyed by
BT-32 and counts twice: `resend-scaffolding-tax-number-only` is
`scaffolding-hire-387-direct-debit` without its VAT identifier. (The
converse has a fixture too:
`resend-pottery-vat-id` is the credit note of
`small-business-pottery-credit-note`, keyed by its tax number, sent again
with a VAT identifier added, so it is keyed by BT-31 and counts as a
second document, as specified.)
`resend-lithuanian-medical` is `lithuanian-medical-wholesale-base-quantity`
sent again with `LT 215-438-711` and the number `kmd 2026 nr. 018442` in
lower case between spaces: it counts once. `lithuanian-medical-number-compacted`
is the same invoice with the number written `KMD2026Nr.018442`: the inner
characters of a number are kept, so it counts as a second document.
`resend-norwegian-seafood` is `norwegian-seafood-nok-three-rates` sent
again with `NO 914.778.271 MVA` (a VAT identifier outside the EU with its
suffix) and the number in lower case: it counts once.
`resend-caterer-tax-number-federal-format` shows a limit of the
normalisation: the invoice of `caterer-food-7-drinks-19-tax-number-card`
sent again with the tax number in the 13-digit federal format of ELSTER
(`2243011204718`) instead of the format of Hamburg (`43/112/04718`) is the
same tax number, but the server does not convert between the formats of
the states and the federal one, so it counts twice. Converting would need
the table of every state's format and is left out; a seller who switches
format within a few days is rare, and one with a VAT identifier is keyed
by it anyway.
`swiss-watchmaker-tax-representative-card` carries only the VAT
identifier of the seller's tax representative (BT-63), which is not the
seller's, so it is not counted; `resend-swiss-watchmaker-own-vat-id` is
the same invoice with the seller's own VAT identifier added and is counted
by it.
`resend-forestry-self-billed-spaced` is the self-billed invoice (389) of
`xrechnung-2026-forestry-self-billed-389` sent again with its number in
lower case and the contractor's tax number written `151 / 208 / 12345`:
spaces are dropped from a tax number as from a VAT identifier (the
slashes are kept), so it counts once. A self-billed invoice is keyed like
any other, by the seller's identifier (the contractor's, not that of the
buyer who issues it) and BT-1.
`resend-steel-stockholder-spaced` is the invoice of
`steel-stockholder-tonnes-alloy-surcharge` sent again with the VAT
identifier written `DE 284 573 913` and the number in lower case: it
counts once.
`resend-belgian-caterer-dotted` is the invoice of
`belgian-caterer-event-12-21-6-direct-debit` sent again with the VAT
identifier in the usual Belgian notation `BE 0471.832.546`: the space and
the dots are dropped, so it counts once.
`debit-note-interest` shows a
limit of the key: a debit note not subject to VAT (O) must not carry the
seller's VAT identifier (BR-O-02), so its key is built from the tax
number, while the seller's invoices are keyed by the VAT identifier. That
counts nothing twice (the debit note has a number of its own), but the
key does not identify a seller across documents; the server never groups
by seller, so the key stays as specified (BT-31, else BT-32).
`pharmacy-wholesale-cancellation-same-number` shows another: a credit note
(381) that cancels `pharmacy-wholesale-payment-date-vat` under the
invoice's own number has the invoice's key, since the key does not hold
the type code (BT-3), so invoice and cancellation count as one document.
Sellers number their credit notes apart almost always, and a cancellation
under the same number is the same business case, so the key stays without
BT-3.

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
batch when it holds `measurement.batch_size` (500) events or
`measurement.batch_interval` (10 s) has passed since the first event: it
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
than `measurement.max_age` (7 days); older batches are dropped with a warning,
which is the "best effort". The outbox is capped at `measurement.max_events`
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

Encryption at rest (optional, `blob.encryption`; package `seal`):
envelope encryption above the providers, in the retention manager, so
every provider gets it alike. Master keys (id, 32 bytes) come from the
configuration (inline, `${NAME}` or `*_file`); `data_keys` in `main.db`
holds each tenant's data keys (id, tenant, master key id, the key
wrapped with AES-256-GCM, its id and tenant as additional data); the
newest is the current one. An object is a header (magic `\0ICS`,
version, data key id, 32-byte salt, 7-byte nonce prefix) and AES-256-GCM
chunks of 64 KiB under the object's own key, HKDF-SHA256 of the data key
and the salt (as Tink's AES-GCM-HKDF streaming AEAD; version 1, still
read, sealed with the data key itself and had no salt, AY2); the nonce
is the prefix, the chunk counter and a last-chunk flag,
and each chunk authenticates the header and the object key (STREAM
construction: truncation, reordering, extension and moving to another
key fail). `archives.encrypted` marks an archive written sealed; a plain
object in its place is refused. Reads take plain and sealed objects
(migration: `retention encrypt` re-puts plain archives sealed). Rotation
(`keys rotate`) rewraps the data keys only; `-data-keys` starts new data
keys for new objects. The usage and `size_bytes` count stored bytes.

### 2.13 Configuration

One YAML file (`-config /etc/invocheck/server.yaml`,
`gopkg.in/yaml.v3`), every key overridable by an environment variable
`INVOCHECK_` + the path in upper case with `_` (`http.listen` →
`INVOCHECK_HTTP_LISTEN`). Secrets may be given as `${ENV}` references in
the file or as `*_file` keys pointing to files (for Docker secrets). The
server prints the effective configuration on `-print-config` with secrets
masked, and warns at its start of a variable `INVOCHECK_...` that is no key
(the file refuses an unknown key; the environment cannot, it is shared). Main keys:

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
jobs: {workers: 0, queue: 1000, check_timeout: 120s, max_attempts: 3, no_worker_wait: 10m}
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

**Metrics** (after M14, see "Metrics" in server-history.md): with `metrics.listen`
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
  not a trusted proxy, or the right-most if all are (D20).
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
  for one gateway; a broker can come with a second gateway. *Replaced by
  H2:* the table itself is the queue, claimed with `SKIP LOCKED` on
  PostgreSQL, still without a broker.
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
  right, skipping trusted hops; a malformed hop (no address, or one
  with an IPv6 zone, AW1) stops the walk. If no hop is untrusted
  (clients in a trusted network themselves), the right-most hop is the
  client, not the proxy (BK1): the address the trusted peer saw, not the
  left-most, which the client wrote itself and could change with every
  attempt, past the login limits and into the audit log (BL1). Behind
  two trusted proxies in a row such clients share the outer proxy's
  bucket. IPv6
  clients are limited by /64. The address also goes into the sessions'
  record and the request log (`client`).
- **D21 CI and release.** `ci.yml` runs on every push: library, app
  (its Windows build) and server gofmt and vet, library tests, server
  `go test -race`, the store's packages again on PostgreSQL 13 (store,
  jobs and measure with `-race`), the licences. The release adds `govulncheck` (pinned) on all three modules
  (the app's for Windows), static Linux amd64 and arm64 tarballs and
  .deb/.rpm packages of the server, and a multi-arch image pushed to GHCR
  on tags only. Both workflows build with the latest patch release of a
  supported Go minor version (`1.27.x`), not the exact `go` line of
  go.mod; the
  image's build stage cross-compiles on the builder's platform (no QEMU).
  A local dry run of the release (1 December 2026) is in README.md,
  "Release dry run", with what it cannot check.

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
what hardening their images allow, see M13 in server-history.md). Security headers and CSP verified against
the HTML report, rate limit per API key, login rate limit review, secret
redaction test on the logger (no key, password, secret or e-mail in
`info` lines across a full test run), the tenant isolation suite collected
in one test that walks every route with two tenants, `-race` run in CI,
`go vet`, `govulncheck` in the release workflow, Linux amd64 and arm64
static builds of `invocheck-server` in `release.yml` and a Docker image
build, `deploy/` final review (read-only root filesystem, volumes,
healthcheck), `docs/server-design.md` brought in line with what was built,
README "Server" complete with a "Known limits" paragraph.

**Reviews after M14.** The review rounds so far (R, S, T, U/V, W, X/Y,
Z, Q, P, O, N, L, K, J, I, H, G, F, E, C, B, A, AA to AZ, BA to BO), each
recorded in server-history.md with its findings; every finding was
fixed with a test or is listed there as reviewed and left as it is.

### High availability (H1 to H9)

Until now the server has one main instance (`gateway` or `all-in-one`)
with SQLite, an in-process queue, in-process rate limits and job buffers
in its `data_dir`; workers are already stateless and scale out. The HA
design lets several gateways run behind a load balancer on a shared
PostgreSQL. SQLite stays the default and the only store a single node
needs; every HA piece below also works on SQLite (with one gateway), so
there is one code path, not two.

**Shape.** Load balancer (any HTTP balancer, no sticky sessions) → N
gateways (identical, each may also run in-process workers) → PostgreSQL
(main database) + a shared blob provider (S3, SFTP or a shared `fs`
volume) for job buffers and archives; remote workers as today; one or
more measurement servers on PostgreSQL. A gateway holds no state that
another gateway needs: every request can land anywhere.

Decisions (the owner was not available; these are the defaults taken):

- **Store, not ORM.** `store.DB` stays one concrete type; a small
  dialect (placeholders `?` → `$n`, unique-violation detection, the few
  SQL differences) sits under it, with one migration directory per
  driver (`migrations/` for SQLite, `migrations/postgres/` for
  PostgreSQL) carrying the same version numbers. Driver: pgx through
  `database/sql` (`github.com/jackc/pgx/v5/stdlib`, pure Go, MIT).
  Times stay Unix seconds in `BIGINT`, so the Go code is the same.
- **Job queue in the database.** The `jobs` table becomes the queue:
  a claim is `SELECT … FOR UPDATE SKIP LOCKED` on PostgreSQL (one
  `UPDATE … RETURNING` in an immediate transaction on SQLite) that sets
  `lease_owner` and `lease_until`; the holder renews the lease while the
  check runs; a sweeper re-queues expired leases (the attempt counts, as
  failover does today). Fairness keeps its rule (round robin over tenants
  by the oldest last-served tenant with queued jobs) inside the claim
  query. Wake-ups: `LISTEN/NOTIFY` on PostgreSQL, the in-process signal on
  SQLite, and a poll every second as a floor.
- **Buffers in shared storage.** Job inputs and reports move from
  `data_dir` into a blob provider (`buffer.provider`; `fs` in `data_dir`
  stays the default), so `GET /jobs/{id}/report.html` works on any
  gateway. The buffer sweeper deletes by the job rows.
- **Rate limits across gateways.** Daily quotas already count in the
  database (`tenant_daily`). Per-key and login rate limits become fixed
  window counters in a table (`rate_counters(key, window, n)`, one
  UPSERT per request with `n < limit` in the `WHERE`), with a short local
  pre-check so an abusive client is refused without a database round
  trip. Drift is bounded by one window edge (up to 2× the limit across a
  window boundary), which is accepted and documented. On SQLite the same
  table is used; the in-process limiter stays only as the pre-check.
- **Sessions in the database** already (M5); H5 checks that no panel,
  OIDC or CSRF state is kept in a gateway's memory (OIDC state and nonce
  live in cookies) and that session touches do not write on every
  request (at most once a minute).
- **One sweeper at a time.** Sweepers (buffer expiry, retention, audit,
  callback scheduling, lease recovery) run under a lease row in a
  `leader_leases(name, holder, fence, until)` table instead of
  PostgreSQL advisory locks: advisory locks are tied to one connection of
  the pool and are lost silently when the pool recycles it, while a lease
  row works on both drivers, can be seen in the admin panel, and gives a
  fencing number. Every sweeper is idempotent anyway, so two running at
  once costs work, not data.
- **Callbacks** are claimed like jobs (lease on the delivery row), so a
  gateway dying mid-delivery hands the delivery to another.
- **Measurement on PostgreSQL** with the same store layer; ingest is
  idempotent by batch id already, so two measurement servers behind a
  balancer are safe. Outboxes stay SQLite (local to each process by
  design).
- **Backup and restore** of the main database stay SQLite features
  (`VACUUM INTO`); on PostgreSQL the operator uses `pg_dump`/PITR and
  `admin backup` says so. Tenant export works on both.

State a gateway keeps in its own memory today (inventory taken with
H1; each item names the milestone that moves it):

| State | Where | Moves with |
|---|---|---|
| Queue of waiting jobs, per-tenant round robin | the `jobs` table (`jobs.Manager` keeps only the places of submissions being written) | done (H2) |
| Running checks per tenant (limit `concurrent`) | `limits.Guard.running` in front, a row per gateway and tenant in `check_slots` on PostgreSQL | done (after H8, see below) |
| Requests per minute per tenant, per API key | `limits.Guard.buckets`, `auth.LimitPerKey` in front, `rate_counters` on PostgreSQL | done (H4) |
| Login attempts per address and account | `auth.Limiter` in front, `rate_counters` on PostgreSQL | done (H4) |
| Job inputs and reports | `buffer.Buffer` over a blob provider (`buffer.provider`; default `data_dir/buffer`) | done (H3) |
| Callback attempts in flight | `callback.Deliverer.inflight` in front, a claim on the delivery row (`ClaimDelivery`) | done (H6) |
| One export per tenant at a time | `retention.Manager.exporting` in front, the lease row `export:{tenant id}` | done (H6); `MaxExports` stays per gateway (its disk) |
| Limits of a tenant (5 s), OIDC discovery | caches | stay: a short cache is fine on each gateway |
| Sessions, CSRF tokens | `sessions` table; `last_seen_at` written at most once a minute | already shared (H5 only adds the test) |

The sweepers run under leases on PostgreSQL: the panel sweep
(sessions, audit log), the job lease recovery, and since the buffer is
shared (H3) the buffer's expiry sweep and the retention sweep.

Milestones (each about one engineer-hour):

**H1 Store abstraction and the PostgreSQL driver.** *Done.* Dialect layer
in `store`, `database.driver` (`sqlite`, default; `postgres`) and
`database.dsn` in the configuration, the PostgreSQL schema as migrations
with the same numbers, the whole store test suite runs on PostgreSQL when
`INVOCHECK_TEST_PG` is set (a DSN; each test gets its own schema) and in
CI against a PostgreSQL service container. SQLite-only features
(backup, restore, integrity check) refuse on PostgreSQL with a clear
error and their tests stay on SQLite.
As built: the repositories keep one SQL text for both drivers; a
`conn`/`dbTx` wrapper around `database/sql` rewrites `?` to `$n` and Go
booleans to 0/1 on PostgreSQL (flags stay integers on both, so scanning
is unchanged). The few SQLite-only constructs were replaced by portable
ones (`coalesce` for `ifnull`, `CASE` for the scalar `max`, `RETURNING id`
for `LastInsertId`, `ON CONFLICT` for `INSERT OR REPLACE/IGNORE`, casts on
the placeholders of `INSERT … SELECT ?`, the upserts' columns qualified);
the JSON edits of `settings_json` are built per driver (`json_set` or
`jsonb_set`). The PostgreSQL migrations were translated from the SQLite
ones (`INTEGER` → `BIGINT`, identity keys, `BYTEA`; `data_keys` gets an
explicit `rowid` column, which SQLite has implicitly) and a test checks
the two lists match by name. Migrations take a transaction-scoped
advisory lock, so gateways starting together apply each once. A smoke
run of the binary on PostgreSQL (tenant and key by the CLI, a
synchronous check and a polled job) passed. The tests of the packages
on the main database (app with the API and panels, auth, blob, callback,
jobs, limits, panel, retention, seal) open it through
`internal/storetest`, so they run on PostgreSQL too with
`INVOCHECK_TEST_PG` (a schema per test and path; a reopen at the same
path is a restart on the same schema) and pass there; only the
command-line tests (`cmd/invocheck-server`, which open `data_dir`
through the configuration) stay on SQLite.

**H2 Job queue in the database.** *Done.* Lease columns, claim with
`SKIP LOCKED`, lease renewal and recovery, fairness in the query; the
in-memory queue is gone. As built: migration 0013 (`lease_owner`,
`lease_until`) and 0015 (`turn`); `ClaimJob` takes the oldest queued job
of the tenant whose turn came longest ago, `FOR UPDATE OF j SKIP LOCKED`
on PostgreSQL, the immediate transaction on SQLite. A tenant's turn is
the later of its last claim and its oldest queued job (`turn` holds the
Unix nanoseconds of a job's queueing and then of its claim), which is the
ring of the old in-memory queue: a tenant whose queue ran empty waits
behind the tenants already waiting, and the fairness tests pass
unchanged. The claim asks the tenant's check slot (`limits.Guard`) for
the job it is about to take and passes the tenant over if it is full.
Each runner renews its job's lease (`jobs.Options.Lease`, 30 s) every
third of it; a renewal that finds the lease lost (the job deleted, or
its lease ran out and another gateway took it) cancels the check and
drops its result. A job waiting for a healthy worker is queued with
`lease_until` as the time before which it may not be claimed (another
gateway may take it after `jobs.no_worker_wait`'s retry, rounded up to
the second); its own gateway lets it go earlier (`ReadyJob`). Queue
depth, `Room` and the tenant's queue are counted in the table, so the
queue limits hold across gateways (two gateways admitting at once may
overshoot by the submissions being written). `jobs.Options.Shared`
(set on PostgreSQL) chooses the recovery: without it, the start queues
every running job again at once, as before (a SQLite database has only
this process); with it, one gateway under the leader lease `jobs.leases`
queues again the jobs whose lease ran out, every third of a lease, and a
gateway that stops queues its cut-off checks again at once. Runners are
woken in process by a submission or a freed slot and poll the table
every second for the rest (jobs submitted on another gateway).
The end of a job is fenced by its lease: `FinishJob` and `RequeueJob`
take the runner's lease owner and match only a job still running under
it (`store.ErrLeaseLost` otherwise), and the runner renews the lease once
more before it writes the report; so a gateway that stalled past its
lease while another took the job records no second end, no second
callback and no refund, and leaves the other gateway's files alone (it
used to remove them when the other had finished the job first; found in
the HA review after H8).
Deviations: no `LISTEN/NOTIFY` (a job submitted on another gateway
waits up to a second for an idle runner here; the poll is one indexed
query per idle runner a second); the concurrent-checks limit was per
gateway until the review after H8 (see "Checks at once across
gateways" below). Tests: two gateways over 40 jobs check
each once and both work; a dead gateway's job is checked again after its
lease with the attempt counted; a stopping gateway hands its job over;
the store tests cover pass-over, not-before and the round robin; all on
SQLite and PostgreSQL.

**H3 Buffers in a blob provider.** `buffer.provider`, inputs and reports
through `blob`, sweeper by rows; encryption at rest applies as for
archives. Tests: a job created on gateway A is read on gateway B.
*Done.* As built: package `buffer` keeps a job's files as the objects
`{slug}/{job id}/{file}` of a `blob.Store`; the jobs manager writes and
removes them, the API, the panels, the callbacks and the retention
(archive, export, tenant deletion) read them through the same
`buffer.Buffer` (`Open` returns a reader and the plaintext size; the
API sniffs a PDF input from a 1 KiB read-ahead instead of `ReadAt`;
`buffer.ErrNotFound` matches `fs.ErrNotExist`, so the 410 path is
unchanged). `buffer.provider` takes the fields of a blob provider (fs,
sftp, s3; validated like `blob.providers`); without a type the buffer
is `data_dir/buffer` as before, an fs provider without a sync of each
file (`blob.FS.NoSync`; the archive keeps its syncs). A configured
provider must be a place of its own: `blob.OpenBuffer` refuses a place
that is, holds or lies inside one of `blob.providers` (the retention
lists and reconciles those by slug and would take the buffer's files
for archives); the default buffer is not refused, as before (Open warns
of an archive around the data directory). With `blob.encryption` on,
the files of a configured provider are sealed with the tenant's data
key like archives; those in `data_dir/buffer` stay in the clear (they
sit next to `main.db` on the server's disk; decision: no change for
single nodes), and files written in the clear before are read as they
are. `SweepOrphans` walks the provider's listing (a job's time is its
newest file's) and removes old temporary files of fs and sftp
providers; the expiry sweep deletes by the rows, as before. The
retention's exports are written to `data_dir` (`retention.Options.TempDir`).
Tests: the buffer over an fs provider, a provider without a directory
and sealed; `TestJobAcrossGateways` (two gateways, one database, one
sealed buffer: submitted on A, served by both, deleted on B); the
overlap refusals of `OpenBuffer`; all on SQLite and PostgreSQL.
`deploy/ha` keeps the buffer in MinIO (H8) and `run.sh` passes with it.
The expiry sweep runs under a lease since (H6); the orphan sweep runs
once at each gateway's start, and every six hours by the gateway that
holds the sweep's lease (BD2).
*Plan, as found after H2:* the jobs manager is the one writer; give it a
`blob.Store` for the buffer (`blob.NewFS(data_dir/buffer)` by default,
which keeps today's layout `{slug}/{job id}/{file}`, so its tests and
the files on disk stay as they are) and route `writeFiles`, the input's
`os.ReadFile`, the `os.RemoveAll`s (finish, Delete, SweepNow) and
`Open` through it; `Open` then returns an `io.ReadCloser` with its size
instead of an `*os.File` (the API's `ReadAt` sniffing of a PDF reads the
first KiB and chains it, as the panel's `sniffInput` does), and
`blob.ErrNotFound` replaces `os.ErrNotExist` in the API's 410 path.
`SweepOrphans` lists the store by prefix instead of reading directories.
Retention reads a job's files for its archive and deletes a tenant's
buffer through the same store (`retention.Options.BufferDir` becomes a
store). Then `buffer.provider` names a provider of `blob.providers`
(sealed like archives when `blob.encryption` is on) and
`deploy/ha/compose.ha.yml` drops its shared volume for MinIO. Mind that
`blob.FS.Put` syncs every file to the disk (right for archives): the
buffer's default should skip that (an option of `blob.FS`), or every
sync check pays three syncs it does not pay today. Until
then, several gateways need `data_dir/buffer` on a shared volume, as
the HA compose file has it.

**H4 Shared rate limits and quotas.** *Done.* `rate_counters`, per-key
and login limits through the database with the local pre-check; tests
with two guards on one database. As built: migration 0014
(`rate_counters` with the window start in `win`, as `window` is reserved
in PostgreSQL) and `TakeRate` (one upsert that counts only below the
limit and says how long until the window ends). On PostgreSQL
(`database.driver`) the tenant's requests a minute (`limits.Guard.Share`,
key `tenant:{id}`, window a minute), the per-key rate
(`auth.LimitPerKeyShared`, `key:{id}`) and the panel's login limits
(`auth.Limiter.Shared`: `login.user:` and `login.ip:`, Burst attempts in
a window of Burst × Every) count in the table after the bucket in memory
allowed the request, so a refused client costs no round trip. A
database error or a count slower than 2 s lets the request through (the
local bucket still holds): a limit is not worth an outage. A successful
login resets only the local bucket; the shared window ends by itself.
On SQLite, one process, only the buckets count (a write per request
would only cost). The panel's hourly sweep (under `panel.sweep`) purges
the counters of windows over an hour old. Daily quotas counted in the
database already. Tests: two guards with `Share` allow the limit once
between them (SQLite and PostgreSQL), limiters and the per-key
middleware of two gateways over one store, a failing store.

**H5 Sessions and panel state audit.** No per-gateway state left in the
panels and OIDC; touch throttling; a test that logs in on one panel
instance and continues on another. *Done:* the inventory above
found no session, CSRF or OIDC state in a gateway's memory (OIDC state
and nonce are in cookies), `last_seen_at` is written at most once a
minute already, and `TestPanelSessionAcrossGateways` logs in on one
gateway, uses the session and a CSRF token of the first on a second
gateway over the same database, logs out there and finds the session
gone on the first. The login limiter is shared since H4.
`TestOIDCLoginAcrossGateways` starts an OIDC login on one gateway and
lets the provider's redirect land on another under the same address
(as behind a balancer): the second finishes it from the flow cookie and
the session works on both.

**H6 Leader leases for sweepers and callback claims.** `leader_leases`,
the sweepers under it, deliveries claimed with a lease; tests with two
holders and a clock. *Started:* the table (migration 0012 on both
drivers), `HoldLease`/`ReleaseLease`/`Leases` and `Lead` with a holder
name per process (host, pid, random part), tested with a clock and with
eight holders racing; the panel's hourly sweep (sessions, audit log)
runs only under the lease `panel.sweep` (lease of three intervals), and
the job lease recovery of H2 under `jobs.leases`. Callback deliveries
are claimed before each attempt (`ClaimDelivery`: the due row's
`next_at` moves three attempt timeouts ahead where it still has the
attempts the process read, so no other gateway finds it due; the
attempt's record sets it again; the attempt reads the report within
`callback.timeout` too (since the review after H8; a stalled blob
provider held it past its claim before); a gateway that died mid-attempt leaves
it due after the claim ran out, so the receiver may get that attempt
twice, as callbacks are at least once anyway); tested with two
deliverers over one database and a dead claimer. The leases are on the
admin status page. The job lease recovery and the panel sweep give
their lease up when they stop, so another gateway takes over at its next
tick. A tenant's export slot is also the lease `export:{tenant id}`
(two minutes, renewed while the export is written and downloaded, given
up with the slot), so another gateway refuses that tenant's export
meanwhile; tested with two retention managers and a dead holder. Since H3 the
buffer is shared, so on PostgreSQL (`Shared`) the buffer's expiry sweep
runs under the lease `jobs.sweep` and the retention sweep under
`retention.sweep` (each three sweep intervals, given up at the stop; an
error of the lease lets the idempotent sweep run rather than skip);
tested with another holder keeping the lease and then giving it up.
The retention sweep of a shared database leaves the jobs that finished
less than `SweepGrace` (10 minutes) ago to the gateway that ran them,
which archives them at once, and an archiving that fails midway deletes
nothing once an archive of the job is recorded (AT2). The
orphan sweep at a start still runs on each gateway (once a start, by
the rows). *Done* with that.

**H7 Measurement server on PostgreSQL.** The measure store on the same
dialect and migrations for both drivers; two ingest servers on one
database. *Done.* As built: the `?` rewriting and the 0/1 flags moved from
`store` into `internal/sqldialect` (`Rebind`, `IntBools`, and a `DB`/`Tx`
wrapper that the measure store uses; the main store keeps its own
`conn`, calling the same functions). `measure.OpenPostgres` creates the
schema of SQLite's version 3 in one transaction under an advisory lock
(`measure_version` records the version for later steps; SQLite keeps
`user_version` and its migrations). The queries are shared: `INSERT OR
IGNORE` became `ON CONFLICT DO NOTHING`, the daily upsert qualifies its
columns, and on PostgreSQL the document row of a key is read `FOR
UPDATE`, as two servers may count checks of one key at once (SQLite's
transactions are immediate). A batch takes its locks in one order (its
events and documents sorted by tenant, key and time, then each daily
row once with the batch's sum, sorted), so concurrent batches do not
deadlock (AT4). Configuration: `measurement.database`
(`driver`, `dsn`, `dsn_file`, checked like `database`); its own setting
rather than the main database's, so a measurement server needs no access
to the tenants' data, and the measurement tables (`daily`, `events`)
stay apart from the main schema. `db backup -db measure` refuses on
PostgreSQL. Tests: the measure store's suite runs on PostgreSQL with
`INVOCHECK_TEST_PG` (`storetest.DSN` gives a schema per test), including
`TestTwoServersOneDatabase` (two stores ingesting the same 40 batches at
once count each batch and document once); `TestServeMeasurementPostgres`
runs two measurement servers on one schema.

**H8 HA deployment and end-to-end test.** Compose file with PostgreSQL,
two gateways behind a small balancer, MinIO for buffers; the e2e script
stops one gateway mid-run and expects no lost job; README "High
availability"; metrics per gateway with the queue depth from the
database. *Started:* `deploy/ha/compose.ha.yml` runs
PostgreSQL, two all-in-one gateways and Caddy as the balancer (round
robin, `/readyz` health checks, a refused connection tried on the other
gateway) and MinIO as the job buffer of both (`buffer.provider` from
the environment; the bucket made by `mc` of the same image). `deploy/ha/run.sh` submits jobs through the balancer,
kills a gateway with SIGKILL and expects every job done by the other
after the leases ran out, then stops the other gateway gracefully (it
hands its checks back at once) and expects the jobs submitted meanwhile
done too. The queue depth in the metrics is counted in the database
since H2. Both gateways count their checks in one measurement database
on the same PostgreSQL (`measurement.database`, a database of its own
made by `deploy/ha/measure-db.sql` at the first start), and `run.sh`
expects every job and the sync check counted there once the outboxes
sent their batches. README has a section "High availability". *Done.*
The load test across the gateways came after the review: a third round
of `run.sh` sets the tenant's limit of checks at once to two and runs
`invocheck-server loadtest` (12 clients, 240 checks, half jobs) through
the balancer, sampling `check_slots` meanwhile; it passed with at most
two slots counted, 68 sync checks refused with 429 `too_many_checks`,
no other failure and every job done (10 checks a second on 4 shared
CPUs).

**Checks at once across gateways (after H8).** *Done.* The last state
of the inventory: the limit `concurrent` of a tenant counted only the
checks of one gateway, so N gateways ran up to N times it. Decision: a
row per gateway and tenant (`check_slots(tenant_id, holder, n, until)`,
migration 0016) rather than counting the running rows of the jobs
table, since synchronous checks have no row while they run. As built:
`TakeSlot` counts the tenant's live rows (`until` not passed) and adds
one to the holder's row if they are below the limit, serialised per
tenant by locking its row of `tenants` (PostgreSQL) or the immediate
transaction (SQLite); `GiveSlot` takes one off; `HoldSlots` sets the
holder's rows to what it holds and renews them. `limits.Guard` with
`Share` (PostgreSQL) takes the slot in memory first (a refused tenant
costs no round trip), then in the table (`ShareSlot`; a database error
or 2 s let the check through, as for the shared rates); `Release`
gives back what it holds there beyond what it runs; `KeepSlots` renews
the rows every 10 s (`SlotTTL` 30 s, so a dead gateway's slots are free
after at most 30 s) and gives them up after the jobs stopped. The jobs
runner asks the table after its claim's transaction (the claim's
`accept` stays in memory: a round trip inside it could exhaust the pool
with many runners); a tenant without a free slot gets the job back in
the queue, the attempt not counted, for any gateway after `SlotPoll`.
Bounds: a renewal racing a take or give can be off by one until the
next renewal; clocks of the gateways should agree within seconds (as
for every lease). Tests: the store's slots with two holders, a dead one
and eight racing takers (SQLite and PostgreSQL); two guards admitting
sync checks; two job managers sharing a limit of one.

**One clock for the gateways (after H8).** *Done.* Every lease (jobs,
leader leases, callback claims, check slots) is a time one gateway
writes and another compares with its own clock, so a gateway whose
clock ran ahead took the others' leases early (no data is lost since
the job ends are fenced, but checks were cut off and done twice). On
PostgreSQL `store.DB.Now` is now the process's clock corrected by its
offset from the server's (`clock_timestamp()`, measured at the open and
every minute, a measurement with a round trip over a second skipped);
the server warns at the start about an offset over 2 s. SQLite keeps
the process's clock. Test: `TestPostgresClock`.

**H9 Moving from SQLite to PostgreSQL.** `invocheck-server db copy`
copies a stopped single node's `main.db` (and `measure.db`) into an
empty PostgreSQL, checked by row counts; documented upgrade path. *Done.* As built: `sqldialect.Copy` takes the tables of the
destination's schema (without the version table), requires the same set
in SQLite and every destination table empty, orders the tables by their
foreign keys (from `pg_constraint`), selects in SQLite the columns
PostgreSQL has (so `data_keys.rowid` reads SQLite's implicit rowid) and
inserts them in batches of 200 rows with `OVERRIDING SYSTEM VALUE`, all
in one transaction; text and blobs are converted to the column's type;
identity sequences are set after the largest copied id; then every
table is counted on both sides. `store.DB.CopyTo` also requires the
same schema version (the source is opened, and so migrated, by this
version); `measure.Store.CopyTo` copies the measurement database.
`invocheck-server db copy [-db main|measure] [-from FILE]` copies into
the PostgreSQL of the configuration (`database` or
`measurement.database`, which must say `postgres`), so the operator
switches the configuration first and the same file then starts the
server. The buffer stays where it is (files are not moved between
providers). Tests: the copy of a main database with tenants, a user, a
key, a data key with binary bytes, a job and an audit entry (the reads
on PostgreSQL, a new tenant after the copy, a second copy refused); of a
measurement database (statistics equal, a copied batch still known);
the command for both and its refusals.

A second opinion on this design from another reviewer was asked for in the
task but could not be obtained in this run (no subagent tool was
available); the points above that most deserve one are the lease table
instead of advisory locks and the fixed-window drift of H4.

## 5. Deviations and additions: summary

What the build does differently from sections 1 to 4, and what came on
top of the milestones, in short. The reasons, milestone by milestone and
review finding by finding, are in [server-history.md](server-history.md);
the letters in brackets (R1, AU1, ...) are its finding numbers.

### Code and dependencies

- One `invocheck.Checker` serves every check; report language and HTML
  are chosen per check. `server/app` wires resolver, API, panels and
  middleware, so the whole stack is tested with `httptest`. One package
  per concern (`store`, `jobs`, `callback`, `panel`, `auth/oidc`,
  `measure`, `workerapi`, `proxy`, `blob`, `retention`, `limits`, ...).
  Every tenant query of `store` has the tenant id in its `WHERE`.
- `main.db` is SQLite (WAL, immediate transactions) with numbered
  migrations; PostgreSQL has the same versions. No web framework, no
  Prometheus client. The server module needs Go 1.26, the library Go 1.25.
- The OpenAPI description is written by hand; tests keep its routes,
  fields and error codes in step with the code.

### API, jobs and callbacks

- API keys carry a random 8-character prefix per tenant; another
  tenant's key is 404 before any query; no or an unknown key is 401, a
  revoked or expired one 403; a key that cannot be looked up (the
  database out of reach) 503 `unavailable` with `Retry-After` (AZ1, BA3).
- Sync checks are recorded as jobs; the check id is the job id and
  travels to the worker and into the measurement (D3, P2).
- `jobs.max_attempts` counts starts, so an input that kills its process
  fails after a few tries (O1); a panicking check is an error of that
  check (AA2); a job without a healthy worker waits
  `jobs.no_worker_wait` without counting (R4).
- Expiry: a job expires from its creation while it waits and from its
  end afterwards; its row stays `buffer.keep_expired` so a GET answers
  410; a job still queued at its expiry fails with its callback (U4). A
  job is held while its callback is pending or its archive is due (Z3).
- The job list pages by a cursor of id and creation time (C1).
- Batches are jobs of one upload with a summary and one callback for
  the whole batch (2.6).
- Invoice facts and search: a finished job keeps what its
  BillingDocument says of the invoice (number, issue date, type,
  currency, seller, buyer, amount due; columns `inv_*` of `jobs`,
  migration 0021), taken on the gateway from the report's
  `Report.Document`, which the library reads from the BillingDocument
  and which travels in the report's JSON: a remote worker sends no
  BillingDocument, so before that the jobs its checks had no facts
  (workers older than this still give none). The API's job has
  `invoice`, the list `q`; the panel's checks list shows and searches
  them and gives the filtered list as CSV (at most 10,000 rows), a
  batch summary has them per file. Decisions: they are buffer data like the invoice
  itself and are cleared when the job expires (the measurements keep
  only the hash of the key, as before); the search is a substring
  match, ignoring case, in a lower-cased column of number, seller and
  buyer (lowered in Go, so beyond ASCII on SQLite too) and in the file
  name, without an index: it runs over one tenant's buffered jobs.
- Tenant rule profiles (`tenant_profiles`, package `profiles`): a CIUS
  to check when the invoice names none or always, severity overrides
  and the tenant's own rules (XSLT/SVRL or a Schematron subset). The
  library does the judging (`invocheck.Profile`), so the CLI and the
  server judge alike. Decisions: an override may raise any rule but
  lower only rules of a CIUS, of invocheck and of the profile, since
  EN 16931 conformance (§ 14 UStG) is no tenant setting; errors of the
  own rules make an invoice `reject`, not `invalid`; the rules are
  stored as source and compiled where the check runs (cached by hash),
  so they travel to remote workers in the check (a JSON body,
  `workerapi.ProfiledType`) and need no shared state; a gateway caches
  a tenant's profile 5 s; the sandbox refuses loading constructs
  statically and gives the engine no files or network, with time,
  step, depth and output bounds. The engine does not bound memory, so
  every compile and run of a tenant's rules happens in a child process
  of the server's binary (package `rulebox`: `INVOCHECK_RULES_CHILD`,
  no other environment, a 1 GiB data segment limit on Linux, killed at
  the time limit, at most one per CPU); a child spawns in about 10 ms
  (review BT2). Changes go to the audit log with the
  old and the new value.
- Callbacks: 9 attempts with the same body; the guard resolves and dials
  each address itself and refuses every non-public address in every
  form, with `callback.allow_networks`/`deny_networks` as exceptions
  (S2, Q1, Q2, Q5, Z4); no redirects; each tenant gets at most half of
  the delivery slots while others wait (V5).
- Redelivery: an ended delivery (delivered or failed) of a job or batch
  can be started anew by the API (`POST /jobs/{id}/callback`,
  `/batches/{id}/callback`, 202 with the new state; 409 `no_callback`,
  `not_done`, `delivery_pending`; 410 `expired`) and the panel (a
  Callbacks page of the tenant's deliveries filtered by state, and the
  callback on the job and batch pages; any user; both in the audit log
  as `callback.redeliver`, so in the job's history). Decisions: the same row goes back to pending,
  due now, with its attempts at 0 (a full schedule; the attempt header
  starts at 1 again), the last outcome kept until the next attempt; only
  while the job or batch is before its expiry, so its files are in the
  buffer (the expiry sweep takes only jobs past it, and the pending
  delivery holds the job from then on); the body is rendered anew and
  signed with the current secret. A delivery
  whose job or batch is past its expiry is marked expired in the list,
  without the button, and the overview counts only failed deliveries
  that can still be made again (review BU1).
- Callback history: each recorded attempt is a row of
  `callback_attempts` (migration 0039): number, time, HTTP status, error,
  duration and the state after it, written in the transaction of the
  attempt's record, so a record that lost its claim adds none. `GET
  /jobs/{id}/callback` and `/batches/{id}/callback` answer the state with
  the `history`, newest first, and the job and batch pages show it.
  Decisions: the newest 50 attempts of a delivery are kept (a delivery
  redelivered again and again stays bounded); a redelivery keeps the
  earlier attempts, its numbers start at 1 again as in the attempt
  header; the rows go with the delivery (foreign key), so with the job
  or batch; no request or answer bodies are stored (the body is the
  report, the answer the receiver's).
- Callback test: `POST /callbacks/test` (`{"url"}`) and the Callbacks
  page (any member, audit log `callback.test` with the URL without its
  query) send one signed delivery at once and answer with the receiver's
  status, error, time and what was sent (body, timestamp, signature).
  Decisions: the same checks as a job's URL (secret, guard, the tenant's
  hosts) and the same request (`post` of package callback) with
  `X-Invocheck-Test` in place of `X-Invocheck-Job`, so a receiver that
  passes the test takes the jobs; a fixed small body with `"event":"test"`
  rather than a fake job, so a receiver cannot book it as one; no row, no
  retry, the request waits for the answer (at most `callback.timeout`);
  a refusal is a 200 result, not an error; 5 tests at once and one a
  minute per tenant (the platform's connection to a host the tenant
  chooses), counted in `rate_limits` on PostgreSQL; the answer's body is
  not shown.
- Share links: `{tenant}/share/{token}` serves a job's HTML report to
  whoever has the link, for a supplier who is to correct an invoice;
  made and revoked by any member in the panel (job page) or by the API
  (`POST`/`GET /jobs/{id}/shares`, `DELETE /jobs/{id}/shares/{share}`;
  409 `not_done`, `no_html`, `too_many_shares`). Decisions: the token
  (`ics_` and 256 random bits) is shown once and stored as its SHA-256,
  like API keys, so a database read gives no links; the link lives below
  the tenant's address (the tenant's origin, not a global one) and is
  resolved with the tenant, so it is never valid for another; 1 to 365
  days (30 by default), never past the job's expiry, rows deleted with
  the job (foreign key) and by the buffer sweep once expired; at most 20
  live links a job; the page is the stored report with the API's report
  policy plus no-referrer and noindex; unknown, revoked and expired
  links answer the same 404 page, a job whose files are gone 410; views
  are counted (count and last time) but do not spend the tenant's API
  limits, a client address gets 60 views at once and one a second;
  audit log `share.create`, `share.revoke`. Migration 0025.
- Submission links: an owner makes a link for a supplier on the panel's
  page "Submission links"; whoever has it uploads an invoice (XML or
  PDF) at `{tenant}/submit/{token}` without an account and sees at once
  the verdict and, by a share link made for it ("submission link:
  NAME"), the HTML report. Decisions: a check through a link is a sync
  check recorded as a job of the tenant with origin `link` (counted in
  the measurements as sync, under the tenant's daily quota, upload size
  and upload slots, which are taken only after the token is known), so
  the tenant sees it with the others and its sellers, repeats and
  exports; the token (`icu_` and 256 random bits) is shown once and
  kept as its SHA-256, and the request log cuts it like a share token;
  1 to 730 days (90 by default), at most 100 links a tenant (expired
  ones count until deleted: the list keeps them, with uploads and last
  upload); a client address gets 60 requests at once and one a second,
  a link 30 uploads at once and one a minute; the page is the panel's
  layout without its navigation, `no-referrer`, `noindex`, no caching;
  the links are managed in the panel and by the API
  (`/api/v1/submit-links`: create, list, delete; served only where the
  links' public pages are, with the key named in the audit log), and only where
  share links are on; the checks list (panel and API) filters by origin
  (`origin=direct|mail|link`) and the API's job has `origin`. Audit log
  `submit_link.create`, `submit_link.delete`. Migration 0031.
- Forwarding of submissions: a link may name an address (`forward_to`;
  panel, `POST` and `PATCH /api/v1/submit-links/{id}`) to which each
  valid invoice uploaded through it is mailed as submitted. Decisions: by
  the platform's SMTP server (`notify.*`; without it no field, and the
  API refuses an address), not the tenant's mailbox of the e-mail
  ingestion, so a tenant needs no mailbox for it; only valid invoices
  (the link is the way in, the invalid ones go back to the supplier with
  the report); the same file forwarded before by a link or the e-mail
  ingestion (`forwarded_hash`) is recorded as skipped, not sent; one
  row per check (`submit_forwards`, deleted with the job) tried once
  while the uploader waits (at most 15 s) and then by a sweep every
  minute under the lease `panel.forwards` after 1, 5, 15 min, 1 h and
  4 h, claimed per row so two processes do not send it twice; a check
  that left the buffer fails, and one failed for good in the last 7 days
  is an event of the tenant's e-mail notifications. A new address
  readdresses the link's pending forwards, none skips them (a typo in
  the address is not retried for hours); a disabled tenant's due
  forwards fail without a mail. Audit log `submit_link.forward`.
  Migration 0033.
- Report mails: any member mails a check's result to the supplier from
  the job's page (`POST /panel/jobs/{id}/mail`). Decisions: by the
  platform's SMTP server (`notify.*`; without it no form), not the
  tenant's mailbox of the e-mail ingestion, so it works for every
  tenant; From `notify.from` named "TENANT via invocheck", `Reply-To` the
  user, so answers reach the tenant; the address proposed is the seller's
  from the invoice, a new library fact `document.seller_email` (BT-43,
  else BT-34 of scheme `EM`) read from the stored JSON report when the
  page is shown, so no column and no migration of the jobs; one
  recipient a mail, text in German or English with the invoice, verdict
  and up to 20 fatal findings, the user's message (2,000 characters, no
  control characters), the HTML report attached (not a share link, so no
  token travels by mail); a row per mail (`report_mails`, deleted with
  the job) written before the mail is sent, so the bounds (50 a tenant in
  24 hours, 10 a job, failed ones too) hold for mails at once, and the
  SMTP error kept; the day's bound counts `report_mail_sends` (tenant
  and time only), which outlive a deleted job (review BZ1, migration
  0034); audit `report.mail`. The API has the same
  (`POST /jobs/{id}/mail`, `GET /jobs/{id}/mails`; 409 `not_done`,
  `no_html`, 429 `too_many_mails`, 502 with the mail); the sending is
  shared (`api.MailReport`, the text in `notify.ReportOf`). Migration
  0032.
  An owner (or an API key, `submit_link`) may add a new submission
  link for the corrected invoice to the text: a token by mail after
  all, but one the tenant chose to hand out, which is what the link is
  for (the panel also says to send it), opt-in and only for owners as
  links are; made before the mail and deleted if it is not sent, named
  by the invoice's seller, 90 days; `report.mail` records `link=ID`.
- Automatic report mails: owners turn them on in Settings
  (`settings_json` `auto_mail`: `since`, `submit_link`, `reply_to`).
  Decisions: a sweep each minute under the lease `panel.automail`, not a
  hook in the job's finish, so the workers and the synchronous path stay
  as they are and a down SMTP server delays nothing; only checks of the
  API and panel uploads (the e-mail ingestion answers the sender, a
  submission link shows the supplier the result), invalid ones (not
  rejected: no invoice, no address), made since the setting was turned
  on and at most a day back (no flood of old checks after an outage),
  not repeats (the same invoice is not mailed twice, also when its first
  check came before the setting), not marked as handled (a user dealt
  with it, or a valid check of the corrected invoice came first: the
  supplier gets no report of an invoice already settled; opened again,
  it is due again within the day); the mail is `api.MailReport` with the
  same bounds, sent by `automatic`; a check without an HTML report goes
  without the attachment (`MailRequest.TextOnly`), as the API's default
  is `html=0`; the mails (and the forwards of submission links) carry
  `Auto-Submitted: auto-generated` (`notify.Report.Automatic`). A sweep
  stopped by a shutdown hands an unsent check back. The outcome is a column of the job (`auto_mail`,
  migration 0036: claimed as `pending`, then `sent`, `failed`,
  `no_address`, `repeat`, `limit`, `unreadable`); a refused mail goes
  back to '' and is tried by the next sweeps, three attempts in all
  (counted in `report_mails`). The submission link needs the link's
  address without a request (`http.public_url` or subdomain mode); the
  box is not offered otherwise. The API: `GET`/`PUT /api/v1/auto-mail`
  (audited as `settings.change`) and `auto_mail` of `GET /jobs/{id}`.
  Not done: a choice of channels.
- Seller contacts: the tenant's own address of a seller for its report
  mails, and whether the automatic report mails leave it out (table
  `seller_contacts`, migration 0037; Sellers page, `/api/v1/seller-contacts`,
  `contact` in `GET /sellers`). Decisions: keyed by the seller's name
  (BT-27) folded by `store.SellerKey` (trimmed, spaces collapsed, lower
  case), not by its VAT id, because the Sellers page, `seller=` and the
  jobs' facts all go by the name and a tenant sets the contact from
  there; the contact's address goes before the invoice's (the tenant
  knows where its suppliers' accounts receivable are, the invoice often
  gives none or the sales office's); members set them like they mail
  reports (audited); offered with or without `notify.*` since they also
  name the responsible user (the panel then hides the mail fields and
  posts their stored values back, so they survive a time without SMTP); at most 2,000 a tenant, the bound and the key held under
  the tenant row's lock on PostgreSQL. `POST /jobs/{id}/mail` takes no
  `to` and then mails the contact's, else the invoice's address (400
  `no_address`). A left-out seller's check gets `auto_mail` `left_out`.
  A CSV file of contacts imports them at once (Sellers page,
  `POST /api/v1/seller-contacts/import`; the export is
  `sellers/contacts.csv` and `GET /seller-contacts?format=csv`, which
  imports back). Decisions: all or none in one transaction (a tenant
  fixes its file and sends it again, rather than finding out which half
  went in), the bad lines named (at most 20); it adds and replaces but
  never deletes contacts missing from the file (a partial vendor list
  must not wipe the rest); the header row names the columns (English or
  German, any order, others ignored) and the separator is guessed from
  it (comma, semicolon as a German spreadsheet writes, tab), so an ERP
  export needs no editing; a later row of a seller wins; 1 MiB; audited
  once as `seller_contact.import` with the counts.
- Sellers: the panel's Sellers page, `sellers.csv` and `GET
  /api/v1/sellers` group the tenant's done jobs in the buffer by
  `inv_seller` with counts by verdict, the last check and the three
  rules broken most (a job keeps the distinct rules of its fatal
  findings in `fatal_rules`, at most 10, cleared with its facts when it
  expires); `seller=` on
  the checks list (panel and API) matches the name exactly. Decisions:
  grouped by the name as written (no normalisation: the name is what
  the tenant sees, and the seller's VAT identifier is not among the
  stored facts), over the buffer only (the archive keeps no facts, the
  measurement no names); the database groups (index `jobs_tenant_seller`,
  migration 0026), the search and the order run in Go, so the search
  ignores case beyond ASCII on SQLite too; the page shows 200 sellers,
  the CSV all, the API up to 1000.
- Repeats (duplicate invoices): a job whose counting key (`count_key`,
  the hash of seller identifier BT-31 or BT-32 and number BT-1 that the
  statistics count by) an earlier job of the tenant has is a repeat of
  the first such job: `repeat_of` in the API, callbacks and CSV, a mark
  in the panel's list with a link to the first check, and "n checks of
  this invoice" on the job's page; `repeat=true|false` and
  `same_as=<job>` filter the list (panel and API). Decisions: computed
  when read (a correlated subquery over the index `jobs_tenant_key`,
  migration 0029), not stored, so deleting the first check makes the
  next the first and nothing goes stale; the key, not the facts, so it
  holds after a job expired (the row keeps its key until it is purged)
  and seller names spelled differently are the same seller; ordered by
  creation second, then id (two checks in one second are ordered by
  id). The forward of the e-mail ingestion leaves out, in the mode
  valid, an invoice the mailbox had already received valid: the
  accounts payable inbox gets each invoice once (a supplier that sends
  a corrected invoice after an invalid one gets it forwarded).
- Handled checks: a user (panel, any role) or an API key (`PUT`,
  `DELETE /jobs/{id}/handled`) marks a finished check as dealt with, with
  an optional note; `handled=` filters the list (panel and API), the
  panel links the open invalid checks as a work list, the CSV and the
  job's JSON carry the mark. Decisions: three columns of the job
  (migration 0038), not a table of their own, so the mark goes with
  the row (deleted or purged together) and the list filters without a
  join; one mark, not a history (the audit log, `job.handled` and
  `job.reopen`, keeps who did what); only done or failed checks (409
  `not_done`); marking again replaces the mark.
- Handled by correction: a check that ends valid (`FinishJob`, or a
  synchronous one created done) marks the tenant's open (`handled_at`
  0) done checks with the verdict invalid or reject, the same counting
  key and an earlier creation as handled by `check <id>`, in the same
  transaction (the index of the repeats serves it). Decisions: on by
  default, as the counting key (seller identifier and invoice number)
  names one invoice, and a valid one of it means the supplier
  corrected it; the tenant's owners turn it off (`settings_json`
  `no_auto_handle`), so a tenant for whom "handled" means more (a
  credit note booked, say) keeps marking by hand. A user's mark is
  never replaced, a reopened check is only marked again by a later
  valid check, the by-text marks the source (`Handled.CorrectedBy`, the
  API's `corrected_by`) instead of a column of its own, and no audit
  event is written (the mark names the check; the audit log keeps
  people's actions). A new invoice number for the correction is not
  linked: nothing ties it to the invalid one.
- Assigned checks: a user (panel, any role) or an API key (`PUT`,
  `DELETE /jobs/{id}/assignee`) assigns a check in any state to an
  enabled user of the tenant; `assignee=` filters the list (a user's
  address, `none`, `any`; the panel also `me`), the panel links "My
  open checks" (`assignee=me&handled=no`), the CSV, the data export and
  the job's JSON carry the assignee. Decisions: three columns of the
  job (migration 0040: the user's id, when, by whom), like the handled
  mark, so the assignment goes with the row; the user's id, not the
  address, so the address shown is the user's current one (read by a
  subquery in the job's columns); only enabled users of the tenant,
  checked again in the update; a user disabled later keeps its checks
  (a filter by its address finds them to reassign) rather than losing
  them silently; one assignee, no history (the audit log keeps
  `job.assign` and `job.unassign`). With `notify.*` the assignee gets a
  short mail (the invoice's facts, a link with `notify.panel_url`) when
  someone else assigns it a check it did not have, sent at once with a
  bound of 15 s and only logged on failure: a hint, not a guaranteed
  delivery.
- Bulk changes of checks: the panel's list ticks checks (form fields
  `id` tied to one form by the `form` attribute, `select=all` ticks the
  page's: no JavaScript under the panel's CSP; `all=1` takes every
  check of the list's filters instead, refused above 200) and `POST
  /api/v1/jobs/bulk` takes up to 200 ids; both run `api.Bulk`, which
  calls the store's single-check functions per check, so tenant scoping,
  the checks of the user and the audit events are those of one check.
  Decisions: not one transaction (each check is its own row; a partial
  change after a database error is answered as an error, the checks
  changed so far stay); a result per check instead of failing on the
  first missing or running one (a list ages while a user ticks it); a
  bad note or user refuses the whole change before the first check is
  changed (the store refuses them before its update); assigning a check
  to the user it has is `unchanged`, mails nothing and keeps who
assigned it and when (the store keeps them for the same user, so a
seller contact's assignment stays in the history); handling a check
handled already is `unchanged` and keeps its mark (the single `PUT`
still replaces the note); one mail per
  assignee for all its new checks (`notify.AssignedMany`, a link to its
  open checks). The panel answers by redirect to the list with its
  filters (the field `back`, parsed again by the list's filter) and
  `done`/`of` or `bulk_error`. Bulk delete runs `jobs.Manager.Delete`
  per check (any state, also expired; `done` or `not_found`) and audits
  `job.delete` for the API key too. Decision: the panel asks for a
  second tick box (`confirm=delete`, else `bulk_error=confirm`) rather
  than a confirmation page or JavaScript, since nothing can bring a
  deleted check back.
  Bulk comment (`comment`, the field `note` as the text, checked by
  `store.ValidComment` before any check) adds one comment per check
  (`job.comment` audited; a full check gives `too_many_comments`).
  Decision: it mails no assignee, since one mail per check would flood
  a user with up to 200 mails of the same text; the comment is in each
  check's history.
- Responsible user of a seller: a seller contact may name an enabled
  user (`seller_contacts.assignee_id`, migration 0041; the contact's
  form, `assignee` of `PUT /seller-contacts`, the CSV column `assignee`).
  A check that ends done with the verdict invalid or reject and is
  nobody's is assigned to that user by `seller contact <name>`, in the
  transaction that ends it (`FinishJob`, and `CreateJob` of a check done
  at once), after the marks of handled by correction. Decisions: by the
  seller's name like the contacts, not a rule engine (the contact is
  where a tenant already keeps per-supplier settings, and the CSV import
  sets hundreds at once); only invalid and rejected checks (the work
  list; valid ones need nobody); at the end in the store, not by a
  sweep, so the check is the user's before any callback or list shows
  it; a disabled user gets no checks but stays named (the contact's form
  offers it, marked as disabled), and naming the same user again (an
  export imported back) keeps it; the data export names it; a user not
  enabled cannot be named (400 `no_such_user`, the import all or none);
  `assignee` absent from `PUT` and a CSV file without the column keep
  the contact's user, so an ERP's vendor list does not wipe them; no
  mail for these assignments (one per invalid invoice would be noise;
  "My open checks" is the list).
- History of a check: its page ("History") and `GET
  /jobs/{id}/history` list, oldest first, its own steps (received with
  the mode or origin, started unless synchronous, finished with the
  verdict or failed with the error), the tenant's audit events whose
  target is its id and whose action is one of the job's (`job.handled`,
  `job.reopen`, `job.assign`, `job.unassign`, `report.mail`,
  `share.create`, `share.revoke`, `callback.redeliver`; the newest 200),
  and the marks the server sets without an audit event (handled by a
  correction, assigned by the seller contact). Decisions: read, not a
  table of its own: the audit log already records every action on a
  check with its id as target, and the job's columns its steps, so no
  write path changes and the history cannot disagree with either; an
  index `audit_log (tenant_id, target, id)` (migration 0042) serves it;
  the action list keeps a user or key named like a job id out; the
  server's own marks are read from the job's current mark, so a later
  mark replaces them (as on the page); any user sees it, but without IP
  addresses and without the name of a platform administrator (owners
  see both in the audit log); the audit log's retention bounds it.
- Comments on a check (`job_comments`, migration 0044; its page under
  "History", `GET`/`POST /jobs/{id}/comments`). Decisions: a table of
  its own, not audit events: comments are content of the check, so
  they go with it by the foreign key (deleted, archived, tenant deleted)
  and into the data export (`comments.json`), and the audit log's
  retention does not shorten them; the audit log records `job.comment`
  with the comment's id only, so the text is not kept twice. `n`
  numbers a check's comments (unique per check, taken under a lock of
  the job's row on PostgreSQL), so comments of the same second keep
  their order with random ids; the bounds (2000 bytes, 100 a check) keep
  a client from filling the table. Text only, no editing. Deleting
  (`DELETE /jobs/{id}/comments/{comment}`, the panel's button at the
  comment): a mistyped comment or one with personal data must be able
  to go, but the history stays a record, so the deletion is the audit
  event `job.comment_delete` (who, when, the comment's id) and shows in
  the history; only the text is gone. Its author deletes its own, an
  owner any (also of users who left and of API keys); an API key only
  its own (403 `not_author`), so an integration cannot wipe the users'
  notes. With `notify.*` the job's assignee gets a
  mail per comment of someone else (quoted line by line, so no header
  can be injected); no mail when nobody is assigned or the assignee is
  disabled (it may have left; its checks wait for a hand-over). Any user of the
  tenant comments (members too, like marking handled).
- Reminder of open checks (`users.reminder`, migration 0043, set by
  each user on its account page): the notify sweep mails each enabled
  user who wants it, on weekdays from 06:00 UTC, once a day (notice key
  `reminder:<user id>:<day>`, kept that day), its checks assigned and
  not handled that are not past their expiry, the 25 oldest named and
  all counted; nothing without open checks (the key is still recorded,
  so a check assigned later that day waits for the next morning); a
  failed send is tried at the next sweep. Decisions: one digest a day
  rather than a mail per assignment, which also covers the assignments
  by a seller contact (deliberately not mailed one by one); the user's
  own choice, so it goes even with the tenant's notifications set to
  nobody (those are the owners' operational events), off by default;
  only in the panel (an API key has no user); a fixed hour in UTC like
  the weekly summary (tenants have no time zone); weekdays only.
  `users.reminder` 2 (no migration: the column was an integer) adds the
  tenant's open invalid or rejected checks assigned to nobody
  (`OpenUnassigned`: done, verdict invalid or reject, not handled, not
  past their expiry; the same as the panel list
  `assignee=none&handled=no&verdict=problem`); the mail
  then goes with no checks of the user's own as well. Decisions: opt-in
  per user rather than to all owners, since a tenant decides who sorts
  out unowned checks; rejected checks (EN 16931 but not the CIUS they
  declare, rejecting recommended) are work like invalid ones, as for
  the seller contacts, so they are in (review CH1; the job filter
  `verdict=problem`, `store.VerdictProblem`, means invalid or reject in
  the panel and the API); every user
  who chooses it gets the same list (no rota).
- Hand-over of a user's work (users page, owners): `HandOverWork`
  moves, in one transaction, the user's assigned checks that are not
  handled (in any state, also expired, like the list
  `assignee=<user>&handled=no`) and its seller contacts' `assignee_id`
  to another enabled user of the tenant (locked on PostgreSQL, so a
  disable at once waits; assigned now, by the owner) or to nobody;
  `UsersWork` counts both per user for the page. Each check is audited
  as `job.assign`/`job.unassign` (so its history shows it), the
  hand-over as `user.change`; one `AssignedMany` mail to the new user
  (the first 200 checks listed). Decisions: an explicit action rather
  than an automatic release on disable, since a disable may be brief
  (holiday, a suspected takeover) and the owner should choose who takes
  over; it works for enabled users too (holiday cover); disabling a
  user with work says so rather than asking first; the hand-over form
  of another enabled user has "and disable the user" for someone who
  leaves (hand over, disable, then hand over again what reached the user
  in between: the second pass is cheap and closes the gap); panel only (an API
  key manages no users). No migration.
- Weekly summary (`settings_json` `digest`, set by the owners): the
  notify sweep mails it on Monday from 06:00 UTC for the ISO week before,
  once (notice key `digest:2026-W49`, kept while that week is the one
  due), to the notifications' recipients; nothing for an empty week or
  with the notifications off. Decisions: the checks are tallied as they
  finish, in the transaction of `FinishJob`, `FailQueuedJob` and
  `CreateJob` of a check done at once (synchronous), into `weekly_tally`
  (tenant, week, kind verdict/channel/seller/rule; migration 0035), not
  read from the jobs table, whose rows lose seller and rules on expiry
  (buffer TTL 24 h by default). Eight weeks are kept (purged by the jobs
  sweep). A deleted job stays counted. `GET /api/v1/summary?week=`
  serves the same as JSON.
- E-mail notifications (`notify.*`): a sweep every `notify.interval`
  under the leader lease `notify.sweep` mails each enabled tenant its new
  events in one message: a callback failed for good (last 7 days), an
  API key expiring within `notify.key_warning`, the mailbox of the e-mail
  ingestion failing, the daily quota used up. Recipients: the enabled
  owners, the addresses the owners set (at most 10) or nobody
  (`settings_json` `notify`, `notify_to`; audit `settings.change`).
  Decisions: the platform's own SMTP server, not the tenant's (most
  tenants have no mail account here, and a failing tenant mailbox is one
  of the events); each event has a key (kind, what, when: a redelivered
  callback that fails again is a new event) kept in `notices` (migration
  0024) after the mail was sent, and removed once the event is no longer
  current, so it is sent once and again only if it comes back; a mail
  that fails records nothing and is tried at the next sweep; no
  notifications for administrators (worker or outbox trouble is the
  metrics' job). A failing mailbox is one event while it fails, whatever
its error says (review BW2). The panel's Settings send a test mail
(three, then one every ten minutes per tenant), the CLI has
  `notify test` and `notify pending`.

### Fairness and limits

- The queue is the jobs table, taken round robin by tenant, with
  `jobs.tenant_queue` places per tenant (V4, B1).
- The check slots of a process (`jobs.workers`, `workers.slots`) are
  handed out round robin by tenant too while all are taken: sync checks
  and job runners used to wait on one channel, first come first
  served, so a tenant with many sync checks waiting delayed every other
  tenant by all of them (found with `loadtest -profile tenants`; the
  quiet tenants' sync p50 fell from about 1 s to 0.25 s in one process,
  also on PostgreSQL; in the HA stack with the CPUs saturated it stayed
  at 1 to 2 s, which is open; see "Capacity and sizing" in the README).
  The decision: fair turns in the slots
  rather than a separate pool for sync checks, which would leave slots
  idle when one kind is missing.
- Per tenant (admin panel, `tenant set-limits`, defaults in
  `tenant_limits`): checks at once (sync 429, jobs wait), API requests a
  minute, largest upload, and a daily quota counted at acceptance and
  taken back when the server failed the check (K1, J1, H1, AB2), also
  for a panel upload whose check could not be recorded (BJ1); a
  tenant whose limits cannot be read keeps those read last, and a read
  waits at most 2 s (BF2, BG1); a job's claim takes the limits read last
  and reads them again in the background, so its transaction never waits
  for that read (BH2); a tenant never read is passed over for that claim
  until the read in the background is done, which wakes the runners
  (BI1).
- On PostgreSQL the requests a minute, the checks at once and the login
  limits are also counted in the database (`rate_counters`,
  `check_slots`), so they hold across gateways; a database error lets
  the request through and the gateway's own limit still holds (H4, AS1).

### Panels and logins

- Session ids are stored hashed, in one `__Host-` cookie per host; the
  login form uses a double-submit cookie. A new password, an unlinked
  single sign-on account, or disabling a user or tenant ends the
  sessions concerned, in the transaction of the change (W2, AB1, A1,
  BN3); a login that upgrades a password's hash writes it only over the
  hash it verified, never over a new password, and a session is made
  only if the password hash and the single sign-on link the login read
  are still the user's, and the user and its tenant are still enabled
  (BN4, BN5, BQ1). An owner's change of the tenant's users, keys and
  single sign-on (disable, new password, unlink, new user, new key,
  callback secret, OIDC settings) holds only while the owner is still
  enabled and logged in, checked in its transaction with the users'
  rows locked: two owners
  changing each other at once leave one who can log in, and an owner
  disabled while its request ran keeps no way in (BR1).
- Two-factor login: a TOTP (RFC 6238) per user with a password, set up
  on the account page (confirmed by a first code; ten recovery codes
  shown once, stored as SHA-256), for tenants' users and administrators.
  A right password makes a pending login on the user's row (the hash of
  a `__Host-` cookie, 5 minutes) instead of a session; the code passes
  it in one transaction that records the step (each code once) or uses
  up the recovery code, and the session is made as after a password.
  The code's attempts charge the user's login bucket, reset only when it
  passes. Decided: a QR code of the `otpauth://` URI beside the
  key and the link, drawn as inline SVG by a small encoder of our own
  (`server/qr`: byte mode, level M, else L, versions 1 to 10; no
  JavaScript and no new dependency; tested by reading the codewords
  back, a golden symbol and, where installed, `zbarimg`); an owner can require it
  (`settings_json.require_2fa`, read with the session), which holds a
  user with a password and none at the account page; single sign-on
  logins exempt (the provider's own MFA), the
  key not sealed (main.db holds the password hashes and session ids too).
  Turning it on, an owner's reset and a password change of one's own end
  the user's other sessions; a new password, a disable and turning the
  tenant's password login off end a pending login (BS1, BS2);
  `user reset-2fa` for a locked-out owner or administrator.
- Login limits per address (IPv6 by /64, the real client behind a
  trusted proxy, also one in a trusted network itself) and per user; at most four password hashes at once, and
  an unknown user costs a hash too (V1, S5, S6, AU5, BK1, BL1).
- OIDC: the flow (state, nonce, PKCE verifier) lives in a `__Host-`
  cookie bound to the tenant and used once, so any gateway finishes it
  (H5); providers are reached only on public addresses, answers capped
  at 1 MiB (S4). Users are found by subject, then by verified address; a
  new issuer or client id unlinks every user and asks for the secret
  again (V3, U3); a login links its subject only while the issuer and
  client id it used are still the tenant's, and finds a user by subject
  only then, so one racing such a change links and finds nobody (BP1,
  BP2); two first logins of one address at once both find the user one
  of them created (BP3).
- Shared entry: exact e-mail domains, a neutral 401 and a fixed delay
  for every address; the shared API takes the tenant from the key.
- A panel request whose browser has left (an upload during its check,
  an export while it is written) is answered 499 and logged at INFO, not
  as an internal error; so is an API request whose database query ended
  with the client (BN1, BN2), and a request that left while its tenant,
  API key, session, shared domain or statistics were looked up, which
  was answered 503, 502 or 500 (BO1).
- Statistics on the tenant panel too, counts of the own tenant only;
  the overview's chart waits at most 3 s for the measurement (F2).
- The HTML report is shown in a sandboxed frame with its own CSP;
  downloads carry the API's sandboxing policy; the statistics CSV guards
  cells against formulas (X3, X4).
- TTLs: `buffer.max_ttl` and the per-tenant cap bound every choice, also
  older ones and the CLI's; the forms show the value that applies (N3,
  L1, L2, X5, G1).
- Accessibility beyond 2.9 (skip link, focus ring, labels, chart data as
  tables, dark scheme, phone layout), checked on every page by
  `a11y_test.go`.

### Gateway, workers and input limits

- A busy worker's healthz is still 200; the gateway balances by its own
  in-flight count and marks a worker down after three failures. It fails
  over on refused connections, 502/503 and cut-off answers; a worker's
  `busy` does not count against it (P4, R2, O1).
- `workers.check_timeout` bounds a check across attempts; write timeouts
  shorter than it are refused (W6).
- `http.max_uploads` bounds the large bodies held at once, after the
  credentials (R2, W4, T1); one tenant holds at most all but a quarter
  of them, at least one left to the others (BH1). The format detection refuses deep nesting,
  too many nodes or attributes, any DOCTYPE and namespace blow-ups (W3,
  X1, X2, Y1 to Y5), so a check's memory is bounded by its input; rules
  quadratic in repeated elements remain, bounded by the timeouts.

### Measurement

- Every process reports through the durable outbox (all-in-one too),
  with batch ids and idempotence; a batch the server refuses is dropped
  instead of blocking the order (R1, AU6); unknown fields are ignored so
  newer workers can report to an older server (S1).
- The check id makes a failover or restart count once (P2); a document
  counts in the group of its earliest check, whatever the arrival order
  (E1). Events are pruned after `measurement.keep_events` in chunks;
  `daily` and `documents` stay (T3, V6).
- On PostgreSQL several measurement servers share one database:
  batches lock rows in one order, and a server leaves an existing schema
  alone at its start, so they do not deadlock (AT4, AV4).

### Retention and storage

- Providers are configured by name (`blob.providers`); names of the
  same place share one provider, nested places are warned of, keys are
  refused rather than repaired, `fs` opens everything through an
  `os.Root` (AK1, AL1, AL3, AM2, AN2).
- The buffer's expiry sweep marks a job expired only after its files
  are gone, so a removal that failed is tried again, and jobs whose
  files cannot be removed for good do not hold up the later ones
  (BD1, BE1); files
  without their job go every six hours, not only at a start (BD2); a
  deleted job whose files could not be removed is deleted all the same,
  and its files go with them (BF3).
- Done jobs are archived right after they end and by an hourly sweep;
  a failing provider is skipped without holding the others (U2, R5, Z1,
  Z2). On a shared database the sweep leaves jobs younger than ten
  minutes to the gateway that ran them (AT2). Expired archives are not
  served (Q3, P1).
- SFTP pins the host key; SFTP and S3 time out without progress (U1,
  W5). Listings walk in key order a page at a time (AE3, AI2); leftovers
  of interrupted writes go with their archive (AO2). The S3 bucket is not
  created by the server; stale multipart uploads need a lifecycle rule
  (MinIO: `MINIO_API_STALE_UPLOADS_EXPIRY`, set in the compose file).
- Archivings and recounts of a tenant's usage are serialised in a
  process (N1).
- Optional envelope encryption of the archive and of a buffer provider
  (2.12, added): per-tenant data keys under configured master keys,
  rotation without re-encryption, a migration command. `main.db` and the
  default buffer are not encrypted (D7). Each object has a key of its own
  (HKDF of the data key and a random salt), as random nonces alone would
  repeat among a busy tenant's objects (AY2); a plain object that starts
  like a sealed one (a client's input) is stored behind a 4-byte escape
  that every read strips (AY3).

### Operations

- PostgreSQL is an optional main database (H1) with the same
  repositories; `db backup`/`db restore` refuse there (use pg_dump or
  PITR). Sweepers that must run once take a lease row
  (`leader_leases`, H6), not an advisory lock. Text PostgreSQL cannot
  hold (NUL, not UTF-8) from clients, callback receivers or OIDC
  providers is refused, cleaned or treated as not found before it
  reaches the database, so both drivers answer alike (AU1 to AU4, AV1 to
  AV3, AW2).
- Jobs are claimed from the table under leases (H2) with the turn and
  the leases on the database server's clock (AT1); idle runners poll
  every second. PostgreSQL 13 or later.
- The job buffer can be a blob provider shared by the gateways (H3);
  the measurement database can be PostgreSQL (H7); `db copy` moves a
  stopped single node's databases to PostgreSQL (H9, AU2).
- The server warns at its start of an `INVOCHECK_` variable that is no
  configuration key (AX1).
- While the database cannot be read (a fail-over), a tenant's paths and
  the shared API answer 503 `unavailable` with `Retry-After`, not 404 or
  401, which clients may take as final (AZ1).
- Audit log in `main.db` (`audit.retention`, 365 days) of logins and
  every change by panels and CLI, never a secret; owners see their
  tenant's, administrators all (AC5).
- Backup: `db backup` with `VACUUM INTO`, owner-readable (AC2).
  Restore: offline only (`db restore -yes`); it checks integrity and
  version, puts in place a copy as the check read it (a WAL beside the
  file included), keeps the replaced file with its WAL (also a WAL
  without its file), ends every session, and keeps from
  the replaced database what was revoked, disabled, deleted or unlinked
  since (share and submission links too), the ids it gave and the data
  keys it made (AD4, AE1, AF1, AK2, AM1, AN1, AY4, BM1, BM2, BY1). Then
  `retention reconcile` records the archives made after the backup,
  leaving recent and foreign-looking objects alone (AH1, AI1, AJ1, AN3,
  AO1).
- Tenant export (CLI and panels): one ZIP of all rows and files without
  secrets, page by page, one at a time per tenant (AD1, AC1, AE2).
  Tenant deletion disables the tenant, then removes objects, buffer and
  rows, and objects once more; a failing provider leaves it disabled for
  a second run; a failure past the rows still runs both passes and
  every provider, is audited and names the leftovers (BE2, BF1); its id is never given again
  (AC3, AF2).
- Metrics on `metrics.listen` with optional bearer and bounded tenant
  labels.
- Deployment: a `scratch` image; the compose stack and the HA stack are
  tested end to end (`deploy/e2e/run.sh`, `deploy/ha/run.sh`); Linux
  packages run under a hardened systemd unit and are installed in CI.
  `invocheck-server loadtest` led to `jobs.workers` and `workers.slots`
  defaulting to the CPUs (2 to 4).

### Left as they are (the main ones)

- The document key is a hash without a secret (README, known limits).
- A deleted check keeps its archive until its date; a provider removed
  from the configuration keeps its tenants' checks in the buffer until
  their retention passes.
- The API serves the HTML report without `sandbox` (it has
  `default-src 'none'`), so its attachment downloads work.
- A disabled tenant's queued jobs still run; their callbacks fail and
  say why.
- Across gateways the queue caps can be passed by a few jobs, a recount
  of the archive usage is not kept apart from another gateway's
  archiving, and changed tenant limits reach other gateways within
  five seconds.
- A PDF input is stored as `invoice.xml`; the API and the panel serve
  it as `application/pdf`.
- A restore on a new host without the replaced database can give a
  tenant created after the backup an id again (AD4).
- E-mail ingestion: no IMAP IDLE (polling only); sign-in only at
  Microsoft 365 and Google (other providers: a token pasted by hand).
- Not done: queue weights per tenant, a history of the limits' usage,
  package repositories and signatures, per-tenant check durations on
  the workers.

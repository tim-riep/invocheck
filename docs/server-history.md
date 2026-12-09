# invocheck server: build log

The full record of where the build of the server deviates from its
design ([server-design.md](server-design.md)) and of every review round
after M14, finding by finding, with the reasons for what was left as it
is. Section 5 of the design summarises it; this file keeps the details
(the "section 5" that other notes in it refer to is this file). Newer
entries are at the end.

## M1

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

## M2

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

## M3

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

## M4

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

## M5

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

## M6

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

## M7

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

## M8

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

## M9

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

## M10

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

## M11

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

## M12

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

## M13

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

## M14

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

## Review after M14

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
  first check in `documents`, a migration for little gain. Done in the
  nineteenth review after M14 (E1), since a document's month can matter
  to a tenant's bill.
- Security spots that held: the callback guard (resolved dial, every
  address public, no proxy, no redirects, body cap), the OIDC flow
  (state, nonce, PKCE, the flow bound to the tenant, `email_verified`),
  session fixation and cookie flags, CSRF on every panel form (one check
  in the router of each panel), the CSV export against formulas, the
  `os.Root` of the filesystem provider, constant-time bearer checks of
  the internal and measurement APIs, `-print-config` masking.

## Second review after M14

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

## Third review after M14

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

## Fourth review after M14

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


## Fourth review after M14, second lane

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

## Fifth review after M14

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

## Sixth review after M14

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


## Sixth review after M14, second lane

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

## Seventh review after M14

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

## Eighth review after M14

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

## Ninth review after M14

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

## Tenth review after M14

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

## Eleventh review after M14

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

## Twelfth review after M14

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

## go-xslt 0.4.3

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

## End-to-end test of the compose stack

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

## Metrics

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

## Tenant fairness and limits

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
  did use a slot). An asynchronous job is counted when it is accepted;
  if it fails later by the server's fault (the check could not be done,
  the input or report could not be read or stored, still queued at its
  expiry) the jobs manager takes the count back from the day the job was
  accepted (`jobs.Options.Refund`, `Guard.RefundJob`), not from today; a
  job that ran into `jobs.check_timeout` or broke its workers
  `max_attempts` times stays counted. The day is UTC; 429 `daily_quota` with Retry-After to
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

## Linux packages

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
  socket, or a datagram socket, is an error (a Unix socket too since I3);
  the metrics listener always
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
  verify` and `security --offline=true`; under systemd the smoke test
  passed on its first CI run (Ubuntu runner): a valid invoice checked
  under the full sandbox, exposure 1.1, socket activation, removal.

## Thirteenth review after M14

A thirteenth pass (K for its findings, going back through the alphabet
from L) over the commits of the night since the twelfth review: the
end-to-end test of the compose stack, the metrics, the tenant limits
and fair queue, socket activation and the Linux packages.
`go test -race ./...` in `server/` passed before the changes. Found and
fixed:

- **K1 A job the server failed stayed on the daily quota.** A sync check
  that the server could not do is taken back from the tenant's daily
  count, but an asynchronous job is counted when it is accepted and
  stayed counted when it failed later by the server's fault (no worker
  after `jobs.no_worker_wait`, the input or report could not be read or
  stored, still queued at its expiry), against what the README promised.
  The jobs manager now calls `Options.Refund` for those
  (`limits.Guard.RefundJob`), which takes the count back from the day
  the job was accepted (`store.RefundDailyCheckOn`): a job accepted
  before midnight and failed after it does not lower today's count.
  `TestRefundFailedJobs`, `TestDailyQuota`.
- **K2 `tenant_limits` took any size.** The admin form and `tenant
  set-limits` bound each limit (10000 checks at once, 1000000 requests a
  minute, 1000000000 checks a day, uploads of at least 1KiB), but the
  configuration's defaults only had to be non-negative: a `per_minute`
  above 60 billion made the bucket's interval zero, and a `max_upload` of
  a few bytes refused every request of every tenant without a limit of
  its own. The configuration now applies the same bounds.

Reviewed and left as they are:

- **The guard reads a tenant's limits under the queue's lock.** A runner
  takes a tenant's slot while it holds the jobs manager's mutex, and a
  cache miss (every 5 s per tenant) reads the tenant from `main.db`
  there. A slow database thus delays submissions for that read; it is
  one indexed row and SQLite's busy timeout is the bound. Moving the read
  out would need a second pass over the ring.
- Held: the round robin and its ring indices, the slot release and wake
  after sync checks, the token bucket and its Retry-After, the atomic
  quota update, the limits kept in their own JSON key (other settings
  writes do not touch them), the bounded tenant label of the metrics
  and the constant-time metrics token, the socket activation's
  `LISTEN_PID` check, the unit's hardening, and `go test -race ./...` in
  `server/` on the final state.

## Fourteenth review after M14

A fourteenth pass (J for its findings) over the commits of the night,
with a look at the limits, the fair queue, the metrics and the server
as a whole again. `go test -race ./...` in `server/` passed before the
changes. Found and fixed:

- **J1 A sync check failed after midnight was taken back from the new
  day.** K1 refunds an asynchronous job on the day it was accepted, but a
  synchronous check (API or panel upload) that the server could not do
  was taken back from the day it ended: one accepted at 23:59:59 and
  failed after midnight left yesterday's count one too high and lowered
  today's. `limits.Guard.Admit` now keeps the time it counted the check
  (`store.TakeDailyCheckOn`) and refunds that day. `TestAdmitRefundAcrossMidnight`.

Reviewed and left as they are:

- **A job that gives up after `jobs.max_attempts` stays counted.** Its
  attempts may have been cut off by restarts (the server's doing) or by
  workers that broke on the invoice (perhaps the invoice's); the two are
  not told apart, and refunding the latter would let an invoice that
  kills workers be retried for free. The README's "could not do" list
  does not name it.
- **A sync check that waits past `http.sync_timeout` for a free slot is
  counted** though it never ran, as the README says for every check that
  ran into the timeout: the client asked for a check the server was busy
  with, and a refund there would make the quota a function of the load.
- Held: tenant scoping of every job and archive query, the callback and
  OIDC dialers' address checks after resolution, the worker and
  measurement secrets compared in constant time, the metrics' label
  values (fixed sets, resolved tenant slugs bounded by
  `metrics.max_tenants`, worker URLs without user info), the batch
  decoder's event bound, the round robin's ring indices when a tenant is
  passed over or leaves the ring, the overdue sweep and a runner never
  refunding the same job twice, the packaging scripts, and
  `go test -race ./...` in `server/` on the final state.

## Fifteenth review after M14

A fifteenth pass (I for its findings) over the server as a whole, with
the limits, the jobs and the panels again. `go test -race ./...` in
`server/` passed before the changes. Found and fixed:

- **I1 A check refused for want of a slot wrote to the database twice.**
  `limits.Guard.Admit` counted the check against the daily quota first
  and took it back when the tenant had `Limits.Concurrent` checks
  running. A tenant at that limit that kept asking (within its requests
  a minute) cost two writes to `main.db` per refused request, SQLite's
  single writer shared by every tenant, and a check of the tenant could
  be refused for the quota by a count taken back a moment later. The
  slot, in memory, is now taken first; a check refused for the quota or
  for a database error gives it back. `TestAdmitSlotFirst`.
- **I2 `tenant set-limits` said "no limits"** for a tenant without
  limits of its own, though the defaults of `tenant_limits` apply to it;
  its help and the README said the same. They name the defaults now.
- **I3 Socket activation took a Unix socket.** The server tells its
  clients apart by their address: the login limits per address,
  `http.trust_proxy` (only a peer address in a trusted network may name
  the client in `X-Forwarded-For`) and the logs. The peers of a Unix
  socket have none, so with `ListenStream=/run/...` every client, behind
  a reverse proxy too, shared one login limit per address: one client
  failing logins would have locked out every other. `http.listen` is TCP
  only, so the activated socket is now TCP only too.
  `TestActivationRejectsUnix`.
- **I4 The admin form refused 0 as the largest upload.** The README
  says "empty or 0: none" for every limit of the tenant's admin page,
  and `tenant set-limits` and `tenant_limits` take 0, but the form
  refused 0 as smaller than 1KiB. It is no limit now, as empty; the
  message says so. `TestPanelLimits`.

Reviewed and left as they are:

- **The panel's upload refused over the tenant's upload limit is not in
  `invocheck_tenant_limit_refusals_total`.** The panel reads the form
  before it knows the size of the file and answers with its page; the
  metric's help names the API's refusals by `Content-Length`. A tenant
  that uploads too much through the panel is one person at a browser.
- **The OpenAPI description and the panel's API page** (added during
  this round by the other lane) were read for tenant data and headers:
  the description holds none and is served alike on every host.
- Held: the order of the API key, the per-key and the per-tenant rate
  limits (a request without a valid key takes no token of the tenant),
  the callback URL policy and its checks after resolution, the bounds of
  every body read from a client, a worker, an OIDC provider or the
  measurement sink, the dedup of measurement events by check id across
  retries, the shutdown order of jobs, callbacks and archive, the links
  and anchors of the Markdown docs, every configuration key and metric
  in the README, and `go test -race ./...` in `server/` on the final
  state.

## Sixteenth review after M14

A sixteenth pass (H for its findings) over the commits of the night and
the server as a whole. `go test -race ./...` in `server/` passed before
the changes. Found and fixed:

- **H1 A job accepted just before midnight could be refunded from the
  next day.** The API counted a job against the daily quota at the
  time it admitted it, but the job's `CreatedAt`, the time its refund
  takes the count back from (K1), was set later by `store.CreateJob`,
  after the TTL was read and the input written. A job admitted at
  23:59:59.9 and stored at 00:00:00.1 that the server then failed left
  yesterday's count one too high and lowered today's. The API now takes
  the time once (`limits.Guard.Now`), admits the job at it
  (`Guard.AdmitAt`) and creates the job with it
  (`jobs.Submission.Accepted`; `CreateJob` keeps a `CreatedAt` that is
  set). `TestRefundDayOfAcceptance`, `TestAdmitAtAcceptedTime`.

## Seventeenth review after M14

A seventeenth pass (G for its findings) over the commits of the night
not reviewed yet (tenant statistics page, charts, job list filters, the
admin's storage per provider and tenants side by side, the overview's
links, the API's verdict filter) and the client guide. `go test -race
./...` in `server/` passed before and after the changes. Found and fixed:

- **G1 The CLI's `tenant set-buffer-ttl` stored a TTL above the cap.**
  The panel refuses a TTL above `buffer.max_ttl` or the administrator's
  per-tenant cap; the CLI stored it, and the jobs silently cut it down.
  The CLI now refuses it (exit 1) and names the cap. Test in
  `TestCommandsRoundTrip`.
- **G3 The callback checks of the client guide failed on a forged
  header.** Python's `hmac.compare_digest` raises `TypeError` for a str
  with non-ASCII characters, and Node's `crypto.timingSafeEqual` a
  `RangeError` for buffers of unequal byte length (the length check
  compared UTF-16 units): a receiver answered 500 instead of 401. Both
  compare bytes now; the Go, Python and Node examples were run against a
  signature made as `callback.Sign` makes it. The Go client example
  retried a 429 only for requests with a body, so a rate-limited poll
  ended the program.
- **G4 503 `busy` was not described.** `http.max_uploads` answers a large
  POST beyond it with 503 `busy` before the body is read, also on
  `POST /jobs`, which listed no 503. The OpenAPI description and the
  guide name it, and `TestOpenAPIErrorCodes` checks it. The guide also
  says that a check that ran out of time counts against the daily quota.
- A test that every text the templates name literally exists
  (`TestTemplateTexts`).

G2 (the API's verdict filter) was done at the same time by the other
lane (e4d5535); only the guide's example was kept from it.

Reviewed and left as they are: the tenant's statistics page fixes the
tenant and drops the tenant grouping, also in its CSV; chart periods are
bounded (400 bars) before any loop over a long range; the job list's
cursor and filters stay within the tenant; the overview's counts and the
filtered list agree on jobs past their expiry. English texts missing in
German (`app`, `col.id`) are the same in both languages on purpose.

## Eighteenth review after M14

An eighteenth pass (F for its findings) over the commits of the night
since the seventeenth (the overview's chart of the last 14 days, the
chart scales, the admin's link to a tenant's statistics, the template
texts test) and the panels as a whole. `go test -race ./...` in
`server/` passed before the changes. Found and fixed:

- **F1 The admin's tenant page showed raw text keys.** It lists the
  tenant's buffered checks by state from `JobCounts`, which also holds
  the done ones by verdict (`verdict:valid`); the page showed them as
  `state.verdict:valid 1`. Only the states are listed now. Test
  `TestAdminTenantJobCountsAreStates`.
- **F2 The overview waited up to 30 seconds for its chart.** A
  measurement server that does not answer held the tenant's overview for
  the measurement client's own timeout before it was shown without the
  chart. The query has its own deadline of 3 seconds now. Test
  `TestRecentChartTimeout` with a measurement that never answers.
- **F3 The archive named the processing mode as stored** (`sync`, `poll`,
  `callback`) where every other page says synchronous, asynchronous
  (polling) and asynchronous (callback), in German too. Tested in
  `TestRetentionPanelAndUsage`.

Reviewed and left as they are: the chart scale (a step of 1, 2, 2.5 or 5
times a power of ten is always at least a quarter of the largest bar, so
there are at most four steps); the overview's chart and the statistics
page query the tenant of the session only; the admin's tenants side by
side link to a tenant's page with the range and period, not the
grouping; the job slots are taken under the queue's lock, and a
tenant's limits may be read from the database there once in
`limits.CacheFor`, which holds the queue for that read only.

## Nineteenth review after M14

A nineteenth pass (E for its findings) over the commits of the night not
reviewed yet (the scenarios of the solar installer, the laboratory
supplies and their resend) and the measurement as a whole. `go test
-race ./...` in `server/` passed before the changes. Found and fixed:

- **E1 A document was counted in the group of the check that arrived
  first, not of the check that happened first.** The README promises the
  day, mode and verdict of a document's first check. Batches of two
  workers (or a worker whose outbox was held back) need not arrive in the
  order of their checks: the document of an invoice checked on 31 October
  by one worker and again on 1 November by another counted in November if
  the second report arrived first, and the first check as a duplicate.
  `documents` keeps the mode and verdict of the first check now (version 3
  of `measure.db`, filled from the events when migrated); a check before
  `first_at` takes the document over, one document less in the old
  group, one more in its own. The total of documents does not change. A
  document counted before version 3 whose events are pruned already
  stays where it is. Tests `TestFirstCheckArrivesLate` and
  `TestMigrateVersion2`. The second review after M14 had left this as it
  was ("a migration for little gain"); the README promised otherwise, and
  the month of a document is what a bill per month counts.

## Twentieth review after M14

A twentieth pass (C for its findings) over the commits of the night not
reviewed yet (E1, the late scenarios) and the server as a whole. `go
test -race ./...` in `server/` passed before the changes. Found and
fixed:

- **C1 The job list's next page failed when the last job of a page was
  gone.** `next` was the id of the page's last job, and the next request
  looked its creation time up: a client that fetches a page and deletes
  its jobs (the usual way to drain the buffer), or a page whose oldest job
  left the buffer meanwhile, got 400 "no such job" for the next page.
  `next` is a cursor of the job's id and creation time now
  (`<id>.<seconds>`, `store.JobCursor`), in the API and in the panel's
  link; a bare id is still taken. The cursor names no tenant: below
  another tenant it pages that tenant's own jobs. Tests
  `TestJobListCursorAfterDelete` and `TestPanelJobFilters`.
- A test that `Deliverer.Notify` (the jobs manager's `Ended`) delivers a
  callback at once and not at the next poll: nothing covered it.

Reviewed and left as they are: E1's move of a document (the old group
loses it only if it still holds one, the migration takes the group of the
event that inserted the document, so old counts stay consistent); the
tenant's statistics page and CSV query the session's tenant only, also
with `tenant=` or `by=tenant` in the address; the chart's list of periods
stops after 400, so a range of centuries costs no memory; the API's rate
and upload limits apply after the key is checked, so an anonymous client
cannot use up a tenant's requests; a job failed for being still queued at
its expiry is refunded from the day it was accepted.

## Twenty-first review after M14

A twenty-first pass (B for its findings) over the commits of the night
not reviewed yet (C1, the callback test, the late scenarios) and the
server as a whole. `go test -race ./...` in `server/` passed before the
changes. Found and fixed:

- **B1 A deleted or overdue queued job kept its place in the queue.** A
  job deleted while queued (`DELETE /jobs/{id}`, the panel), or failed by
  the sweeper for being still queued at its expiry, stayed in its
  tenant's in-memory queue until a runner took it and found it gone. With
  the runners busy on long checks it still counted against `jobs.queue`
  and `jobs.tenant_queue`: a tenant that deleted its queued jobs got 429
  `tenant_queue_full` for new ones. Such a job leaves the queue at once
  now (`Manager.drop`, which keeps the round robin's turn). Tests
  `TestDeleteQueuedGivesPlaceBack` and `TestOverdueQueuedJobFails`.

Reviewed and left as they are: C1's cursor (creation times are stored in
seconds, as the cursor holds them; job ids have no dot, so the cursor
splits unambiguously; a page size of at least 1 keeps the index in
range); a job waiting for a healthy worker that is deleted holds its
place until its retry (5 s), then leaves; the callback guard, the API key
and worker secrets compared in constant time, the login rate limiter
forgetting full buckets, and `X-Forwarded-For` read only from trusted
proxies.

## Twenty-second review after M14

A twenty-second pass (A for its findings) over the commits of the night
not reviewed yet (B1, the late scenarios) and the server as a whole.
`go test -race ./...` in `server/` passed before the changes. Found and
fixed:

- **A1 `tenant disable` on the command line left the tenant's sessions.**
  Only the admin panel ended the sessions of a tenant it disabled; the
  CLI changed the flag alone. The panel answers 404 for a disabled
  tenant, but `tenant enable` brought every session of before back to
  life, also one an operator meant to cut off by disabling the tenant.
  The store ends the sessions now, in the transaction that disables the
  tenant (`SetTenantEnabled`, `UpdateTenantAdmin`), as it did for a
  disabled user already; the panel's own step is gone. Test
  `TestDisablingTenantEndsSessions`.

## Twenty-third review after M14

A twenty-third pass (AA for its findings: the alphabet is used up, double
letters from here) over the commits of the night not reviewed yet (A1,
the late scenarios) and the server as a whole. `go test -race ./...` in
`server/` and the Docker end-to-end test (`deploy/e2e/run.sh`: S3
conformance against MinIO, the stack's sync, poll, callback, retention,
statistics, measurement outage, failover and metrics) passed before the
changes. Found and fixed:

- **AA1 The command line created users who could never log in.** `admin
  create-admin` and `user create` checked the raw argument for an `@`
  only: an address longer than 254 bytes was stored, although every
  login (password, shared entry, single sign-on hint) refuses such an
  address before the lookup. The address is normalised first (lower
  case, no surrounding spaces, as the store keeps it) and checked with
  `store.ValidEmail`, the rule the panels' forms now share with it (and
  the single sign-on login with its ID token's address). Test in
  `TestCommands`.
- **AA2 A check that panicked leaked the tenant's slot or ended the
  process.** A panic of the library in an in-process check
  (`checker.LocalWorker`: all-in-one, or a gateway with
  `workers.local`) was recovered only by the HTTP server's middleware:
  a sync check or a panel upload answered 500 without calling the
  admission's `done`, so the tenant's check slot of `limits.Guard`
  stayed taken (a tenant with a limit of checks at once was refused
  with 429 `too_many_checks` after that many such invoices, until a
  restart) and the daily count was not refunded. A job's runner had no
  recovery at all: the process ended, every tenant's checks with it,
  and the job ran again at the next start, up to `jobs.max_attempts`
  crashes. `LocalWorker` turns a panic into `checker.ErrPanic` (logged
  with its stack; its slot is given back, no measurement recorded), and
  the jobs manager recovers a panic of any worker: the job fails as the
  server's fault and is refunded. A remote worker's panic was an answer
  500 already, which fails the job too. Tests `TestCheckPanic` and
  `TestCheckPanicFailsJob`.

Reviewed and left as they are: A1's ending of sessions (the platform's
own sessions have no tenant id, so disabling a tenant ends none of
them); a job deleted while it runs, whose report is written after the
delete (`finish` removes the files when the row is gone); the cleaned
path's 308 redirect (a backslash is escaped, so no `//host` reaches a
browser); the callback client (no redirects, no proxy from the
environment, dials only the checked addresses); the outbox order and
the measurement store's dedupe by check id, which `keep_events` at least
`max_age` plus a day keeps in force; the worker's and the gateway's
reads of bodies and answers, all bounded. Left as an idea: when every
`X-Forwarded-For` hop is a trusted proxy, the client is the peer (the
proxy itself), so clients inside a network listed in `http.trust_proxy`
share one login bucket; narrowing `trust_proxy` to the proxies avoids
it.

## Twenty-fourth review after M14

A twenty-fourth pass (AB for its findings) over the server as a whole,
run beside the twenty-third; it takes up AB1, a fix a stopped agent had
left uncommitted. `go test -race ./...` in `server/` passed before the
changes. Found and fixed:

- **AB1 Unlinking single sign-on left the user's sessions.** An owner
  unlinks a user's OIDC subject when the provider gave the address to
  someone else; a session that subject had opened stayed valid until its
  timeout. `ClearOIDCSubject` ends the user's sessions in the same
  write, all but the session of the request when owners unlink
  themselves. Test `TestOIDCLinksExistingUser`.
- **AB2 A job refused for a full queue was counted for a moment.** The
  API counted a job against the daily quota before `Submit` found the
  queue (or the tenant's share) full, and took the count back after: a
  write and its refund for every refusal of a tenant that keeps sending
  to its full share, and a tenant whose quota was used up by its queued
  jobs got `daily_quota` instead of `tenant_queue_full`, as K1 had found
  for the check slots. The API asks the queue first now
  (`Manager.Room`); `Submit` checks again. Test
  `TestQueueFullCountsNothing`.

Reviewed and left as they are: the tenant statistics page (the tenant
id is set after the query is parsed, so neither `tenant=` nor
`by=tenant` reaches another tenant; the periods of a chart stop at 400);
the encoded queries the templates take as `template.URL` (keys and
values are escaped, so no scheme can be injected); the 308 redirect of
an unclean path (a backslash is escaped, so no `/\host` leaves the
site); the outbox's drop and retry paths; the guard's limits read under
the jobs manager's lock (a read of the tenant every 5 seconds, no
connection held while waiting for the lock).

## Audit log, backup and tenant data (after M14)

An operations addition, not a milestone of the plan.

- **Audit log.** `audit_log` in `main.db` (migration 8). The panels
  record logins and failed logins (password and OIDC; the address tried
  is the actor of a failed one), logouts, users, API keys, the callback
  secret, OIDC, settings and deleted jobs; the admin panel tenants,
  retention days and provider, owners and domain mappings; the
  subcommands what they change, as actor `cli`. A tenant's owners see
  their tenant's entries at `/panel/audit` (an administrator's changes to
  the tenant are entered under the tenant, so they see those too), the
  administrators everything at `/admin/audit` (filter by tenant, `-` for
  the platform, and by action or its prefix), the CLI with `audit list`.
  Decided: refusals of the login limits are not recorded, so a flood
  cannot grow the table faster than the limits let it try; texts are cut
  to bounded lengths; a failure to write an entry is logged and does not
  fail the request, whose action is done by then. `audit.retention`
  (default 8760h) is purged by the panel's hourly sweep. Tests
  `TestAudit`, `TestAuditLog`, `TestSweepPurgesTheAuditLog`.
- **Backup and restore.** `db backup FILE` uses `VACUUM INTO` (a
  consistent snapshot with the WAL, while the server runs) and checks
  the copy with `PRAGMA integrity_check`; `-db measure|outbox` copies the
  other databases. `db restore -yes FILE` runs with the server stopped:
  it checks the file and its schema version (not newer than the binary),
  keeps the replaced database with its WAL beside it, renames the copy
  in place and migrates it. Decided against an online restore (caches,
  open connections, running jobs) and against guessing whether a server
  holds the file. The buffer is not backed up; the providers' archives
  are, with each provider's own means (README).
- **Export and deletion of a tenant.** `retention.Manager.Export` writes
  one ZIP of the tenant's rows and files (buffer and archive), never a
  password hash, key hash, callback or client secret;
  `DeleteTenant` disables the tenant, deletes the objects below
  `{slug}/` in every provider and the buffer directory, then the rows by
  the foreign keys. `deleted_tenants` (migration 9) keeps a deleted id
  from being given again: SQLite would reuse the highest id, and the
  measurement counts by tenant id. CLI `tenant export`, `tenant delete
  -confirm SLUG`, the admin panel's tenant page (delete: type the slug)
  and the owners' "Data export" page. Tests `TestExportAndDeleteTenant`,
  `TestAdminExportAndDeleteTenant`, `TestBackupRestoreExportDelete`.

## Twenty-fifth review after M14

A twenty-fifth pass (AC for its findings) over the night's commits not
reviewed yet (the audit log, backup and tenant data; the PDF input; the
load test and the slot defaults) and the server as a whole.
`go test -race ./...` in `server/` passed before the changes; the PDF
reader's fuzz test ran three minutes without a finding. Found and fixed:

- **AC1 Exports without a bound and cut off by the write timeout.**
  Each press of the export button wrote a copy of the tenant's whole
  archive to the data directory, as many at once as were pressed; and
  `http.write_timeout` (180 s) cut off the export of a large tenant,
  whose writing counted against it. `Manager.Export` writes one export
  of a tenant at a time and `MaxExports` (2) at most, else
  `ErrExportBusy` (409 "try again in a few minutes"); the panels give
  the writing and the download `ExportTime` (an hour) with
  `http.ResponseController`. Tests `TestExportOneAtATime`,
  `TestAdminExportAndDeleteTenant`.
- **AC2 A backup of the database was world-readable.** `VACUUM INTO`
  created the copy by the umask (0644 as a rule), with the password and
  key hashes and the callback and OIDC client secrets in it. `Backup`
  creates the file empty with 0600 and `O_EXCL` first. Test
  `TestBackupAndDeleteTenant`.
- **AC3 Files of a check recorded during a deletion stayed.** A check
  whose request was authorised before the tenant was disabled could
  write its files after the buffer was removed and its row before the
  rows were; the row went with the tenant, the files stayed for good,
  and a new tenant given the slug exported them. `DeleteTenant` removes
  the buffer first and once more after the rows; a check later than
  that removes its files itself when its row is gone. Test
  `TestDeleteTenantRemovesLateBufferFiles`.
- **AC4 Escape sequences in the audit log.** The address of a failed
  login is the client's text; `audit list` printed it to the operator's
  terminal. Control characters are stored as `?`. Test
  `TestAuditControlCharacters`.
- **AC5 Owners saw the administrator's address.** An administrator's
  change to a tenant is in the tenant's log with the administrator's
  client address, which the owners saw on their page and in their
  export. Migration 10 marks the entries (`by_admin`); the tenant's view
  and export leave the address out. Tests `TestAuditLog`,
  `TestExportAndDeleteTenant`.

Reviewed and left as they are: the panels' export and delete forms (POST
with the CSRF token, owners and administrators only; the export of one
tenant holds nothing of another); the audit pages (the tenant is the
session's, the admin filter resolves a slug; the action filter is
escaped for LIKE; the next-page link is query-escaped); the restore
(offline, keeps the old file); a PDF input (its stream limits derive
from `max_body`, a stored PDF is served as an attachment with a sandbox
CSP); the slot defaults. Left: a backup restored from before a tenant
was created lets a new tenant take that tenant's id again (the
measurement's counts of the two add up); a provider removed from the
configuration keeps a deleted tenant's objects; an export interrupted by
a crash leaves its `export-*.zip.tmp` in the data directory; a
deletion from the admin panel stops when the administrator's request is
cancelled (the tenant stays disabled; run it again).

## Twenty-sixth review after M14

A twenty-sixth pass (AD for its findings) over the server as a whole,
with the tenant data, the restore and the load test in focus; the
night's commits were reviewed by AC up to then. `go test -race ./...`
in `server/` passed before the changes. Found and fixed:

- **AD1 An export held all of a tenant's rows in memory.** The jobs,
  archives and audit entries were read in full and kept twice (rows
  and JSON values) before they were written; a tenant with years of
  archived checks needed hundreds of MiB per export, two at a time.
  The export reads 500 rows at a time and writes the JSON arrays
  element by element; `missing.txt` lists the first 1,000 files and
  counts the rest. Test `TestExportPages`.
- **AD2 The removal of a domain was not in the tenant's log.** Its
  mapping was recorded in the tenant's log, its removal only on the
  platform's. `DeleteTenantDomain` returns the tenant. Test
  `TestAdminDomains`.
- **AD3 Leftovers of exports.** An export cut off by a crash left its
  `export-*.zip.tmp` (a tenant's invoices) in the data directory for
  good (left as it was in AC). The retention manager's start removes
  them. Test `TestStartRemovesStaleExports`.
- **AD4 A restore gave the ids of newer tenants again.** A backup made
  before a tenant was created lacks it; the next new tenant took its
  id, and the measurement added the counts of the two up (left in AC).
  The restore reads the tenants of the database it replaces (present
  and deleted) and records those the backup lacks in
  `deleted_tenants`, and names them: their files in the buffer and the
  providers stay (the kept database still refers to them) until removed
  by hand. Left: a restore on a new host without the old database cannot
  know them. Test `TestBackupRestoreExportDelete`.
- **AD6 An export took the files of a directory, not of the jobs.** The
  buffer's files were taken from the tenant's directory; after a
  restore, a new tenant given the slug of a tenant created after the
  backup exported that tenant's checks left in it. The export copies the
  files of the tenant's job rows. Test `TestExportPages`.
- **AD5 The load test reached out of its process.** Run with a
  gateway's configuration (`-config` of production), the in-process
  server sent its checks to the configured workers, reported them to
  the measurement server as checks of tenant id 1 (its tenant "load"),
  counted on the real tenant with that id, and opened the configured
  providers and metrics listener. It runs all-in-one with a local
  measurement, the default `fs` provider in its temporary `data_dir`
  and no metrics listener. Test `TestLoadtestStaysInProcess`.

Reviewed and left as they are: an archiving that waits for a tenant's
deletion finds its buffer gone and writes nothing; the in-memory queue,
limits and metrics of a deleted tenant are keyed by an id never given
again; the shared login's failed logins are not recorded (no tenant is
known for an unknown domain).

## Twenty-seventh review after M14

A twenty-seventh pass (AE for its findings) over the server as a whole,
with the backup and restore, the tenant export and deletion in focus;
the night's commits since AD were test scenarios only. `go test -race
./...` in `server/` passed before the changes. Found and fixed:

- **AE1 A restore brought ended sessions back.** The backup's sessions
  include those ended after it was written: a logout, a new password
  (W2), a disabled user or tenant (A1), an unlinked single sign-on
  account (AB1). A cookie stolen and ended in between worked again.
  The restore deletes every session of the panels; everyone logs in
  again. Left: API keys revoked after the backup are valid again (the
  README says to revoke them once more). Test
  `TestBackupRestoreExportDelete`.
- **AE2 The export slot ended before the download.** One export of a
  tenant at a time (AC1) held only while the ZIP was written to the
  data directory; its download, up to an hour, ran outside the slot.
  An owner who started export after export and read each slowly had a
  copy of the tenant's whole archive on the disk for each. The panels
  take the slot (`retention.Manager.BeginExport`) before writing and
  give it back after the download and the removal of the file. Test
  `TestExportSlotHeldDuringTheDownload`.
- **AE3 A deletion read all keys of a tenant first.** `DeleteTenant`
  collected every key below the tenant's slug of a provider before it
  deleted one: with S3, which lists page by page, memory grew with the
  tenant's whole archive. Each object is deleted as it is listed. Test
  `TestDeleteBelowAsListed`.

- **AE4 A path with `?`, `#` or `%` opened another database.** The
  SQLite URIs were `"file:" + path + "?" + query`: a backup named
  `main#1.db` was written by `VACUUM INTO` (which takes the name as it
  is) but checked as `main`, so `db backup` failed, and `db restore`
  checked another file than the one it put in place; a data directory
  with such a character opened databases elsewhere. The paths are
  escaped (`internal/sqliteuri`). Tests `TestDSNOpensTheNamedFile`,
  `TestBackupRestoreExportDelete`.

Also: `TestTenantSlots` failed now and then under `-race`: a runner
gives the slot back after it recorded the job's end, and the test read
the slots at once; it waits for them now.

Reviewed and left as they are: the fs and SFTP providers list their
whole walk before the first object (memory by the objects below the
prefix, as before); failed logins write an entry each, bounded by the
login limits per address and user; an archiving that runs when a
deletion starts finishes first (the count lock) and its objects are
deleted with the rest.

## Twenty-eighth review after M14

A twenty-eighth pass (AF for its findings) over the server as a whole;
the night's commits since AE were test scenarios only. Found and fixed:

- **AF1 A restore made revoked keys valid again.** The backup's API
  keys include those revoked after it was written, its users and
  tenants those disabled since: a key revoked because it leaked worked
  again, a user removed from a tenant by disabling logged in again. The
  restore reads the replaced database and keeps its restrictions, in
  that direction only (`store.ReadRestrictions`, `KeepRestrictions`):
  keys revoked (by hash), users disabled (by id, tenant and address) and
  tenants disabled or deleted (by id and slug) stay so; a tenant deleted
  since comes back disabled, so the restore can still undo a deletion
  (`tenant enable`) but no deleted tenant's keys and logins work again
  on their own. Tests `TestKeepRestrictions`, `TestBackupRestoreExportDelete`.
  Left: passwords, callback and OIDC secrets changed since the backup
  are the backup's again (carrying them over is not in the safe
  direction: after a break-in, the intruder's would stay); the README
  says to change them once more.
- **AF2 A deletion next to an archiving left objects.** `tenant delete`
  in the CLI runs next to the server and shares none of its locks. An
  archiving of one of the tenant's jobs that put its objects after the
  deletion listed the provider kept them: its row failed (the tenant
  was gone) or went with the tenant, and the objects stayed below the
  slug, counted in the usage of the slug's next tenant. An archiving
  whose row cannot be recorded deletes its objects, and the deletion
  deletes the tenant's objects once more after its rows. Tests
  `TestArchiveNotRecordedLeavesNoObjects`,
  `TestDeleteTenantDeletesLateObjects`.
- **AF3 The admin panel's deletion ended with its request.** It ran
  with the request's context: an administrator who left the page cut
  it off, and past the tenant's rows (with AF2's second pass) a
  deletion cannot be run again, so objects stayed. It runs to its end.
  Test `TestAdminDeleteOutlivesTheRequest`.
- **AF4 A job without its files was a server error.** After a restore
  of `main.db` (the buffer is not backed up), a done job whose files
  had left the buffer since answered `GET /jobs/{id}` with 500, its
  files with 404, though the README promised 410 as for an expired job.
  Both are 410 `expired` now. Test `TestJobWithoutFilesIsGone`.

## Twenty-eighth review after M14, second pass (AG)

A second reviewer worked beside AF in another checkout; its findings
are AG.

- **AG1 The measurement client took a proxy from the environment.**
  Workers and gateways send their batches with `measure.Client`, whose
  default HTTP client used `http.DefaultTransport`: with `HTTP_PROXY`
  or `HTTPS_PROXY` set for the outbound traffic, the batches and the
  shared secret (in clear text with an `http://` URL) went through that
  proxy, unlike the worker pool, callbacks and OIDC, which take none.
  The client has a transport without proxy now. Test
  `TestClientUsesNoEnvironmentProxy`.
- **AG2 A restore brought deleted tenants back without a word.** Since
  AF1 a tenant deleted after the backup comes back disabled, but the
  restore only counted it among the disabled ones: its users, addresses
  and audit log were back although its deletion may have been an
  erasure (art. 17). The restore names those tenants
  (`Restrictions.DeletedTenants`, `DB.TenantsBack`) and says to delete
  them again or enable them. Tests `TestTenantsBack`,
  `TestBackupRestoreExportDelete`.
- **AG3 The buffer sweep expired every due job in one transaction.**
  `ExpireJobs` read all finished jobs past their expiry into memory and
  updated them in one immediate transaction, and `PurgeExpiredJobs`
  deleted all old rows in one statement: after days of downtime, or
  when a storage provider that held the jobs back for their archive came
  back, that was every job of those days at once, in memory, with the
  write lock (and so every check and login) held for all of it. Both
  work in batches of `jobs.SweepBatch` (1000), oldest expiry first,
  each its own transaction. Tests `TestExpireAndPurgeInBatches`,
  `TestSweepInBatches`.

## Twenty-ninth review after M14 (AH)

A twenty-ninth pass (AH) over the commits of AF and AG and the server as
a whole.

- **AH1 After a restore, the archives made since the backup were kept
  for good.** A restore of `main.db` loses the rows of the archives
  recorded after the backup, while their objects stay in the providers:
  they were not listed, served or exported, and the sweep, which deletes
  by row, never deleted them at their date, so a tenant's invoices
  outlived its retention days (only "Recount" counted them). The jobs
  whose rows came back done but whose buffer files had gone failed their
  archiving at every sweep until their retention passed. New
  `retention.Manager.Reconcile` and the command `retention reconcile`
  list each tenant's objects and record every archive without a row by
  its key (`{slug}/{yyyy}/{mm}/{dd}/{job id}/`): created on that day,
  expiring the tenant's retention days later, mode, name and verdict from
  the job's row if any. A copy of a job that has an archive under another
  key (checked again after the restore) is deleted if the archive's own
  objects are found (not when its row names a provider since renamed); archives of a tenant
  with retention off are left (their expiry is unknown) and logged, and
  so are those whose job has no row below a slug another tenant had
  before (deleted, or forgotten by the restore: `DB.SlugTakenBefore`),
  which may be that tenant's; other keys are left alone. The providers list in key order, so one archive
  is held at a time. The restore says to run it. Decided against
  running it inside the restore, which runs without the providers'
  network and must not fail on them. Tests
  `TestReconcileAdoptsArchivesWithoutRows`,
  `TestReconcileLeavesArchivesOfAFormerTenant`, `TestReconcileKeepsTheOnlyCopy`,
  `TestBackupRestoreExportDelete`.
- **AH2 After a restore, the buffer kept the files of newer jobs for
  good.** The buffer sweep goes by the rows: a restore of `main.db`
  left the directories of the jobs made after the backup, invoices
  included, in `data_dir/buffer/{slug}/` with no row to expire them, and
  so did a crash between a submission's files and its row. The jobs
  manager removes, once a start, every job directory older than
  `jobs.OrphanGrace` (10 minutes) whose job has no row or is expired
  (`SweepOrphans`), reading the directories in chunks; a slug without a
  tenant (one a restore forgot, AD4) is left as before. Test
  `TestSweepOrphans`.

## Thirtieth review after M14 (AI)

Reviewed the AH commits (reconcile, the buffer's orphans) and the server
as a whole.

- **AI1 `retention reconcile` could record an archive a running server
  was still writing.** The README has the command run with the server
  running or stopped, but the CLI's locks are its own process's: the
  server's archiving puts the objects first and records the row after
  them, so a reconcile that listed the prefix in between recorded the
  archive with the files put so far (report.html or report.json
  missing, the size short, the day's midnight as its creation). The
  server's own row was then refused as a conflict and taken for "archived
  at the same time", and the job left the buffer with the files not in
  the row never served; an archiving that failed after a put deleted its
  objects (undo) under a row reconcile had just written. Reconcile now
  leaves an archive without a row whose newest object is younger than
  `retention.ReconcileGrace` (10 minutes, by the providers' clocks) for
  a later run, counted as `Recent` and printed with the advice to run it
  again; that holds for a second copy too. Old incomplete leftovers (a
  failed undo) are still recorded, so they are deleted at their date.
  Test `TestReconcileLeavesRecentArchives`.
- **AI2 The fs and SFTP providers read every key before listing one.**
  `List` walked the whole prefix into a slice and sorted it before it
  yielded the first object, so AE3's deletion "as listed", the recount
  and reconcile held every key of a tenant's archive in memory with the
  default provider (some hundred bytes an object: a few hundred MiB for
  a tenant with years of archives). Both now read one directory at a
  time and yield as they walk; the entries of a directory are sorted
  with a slash after the names of directories, so the walk keeps S3's
  key order ("a-b" before "a/x" before "a0"). A directory removed
  meanwhile, as a deletion during the listing empties them, is skipped;
  with SFTP each directory is a request of its own, tried again once on
  a lost connection. Tests `TestFSListsAsItWalks` and the providers'
  conformance (key order, deleting while listing, stopping early).

## Thirty-first review after M14 (AJ)

Reviewed the AI commits (reconcile's grace, the providers' listing as
they walk) and the server as a whole.

- **AJ1 `retention reconcile` took any name in a key's job place for a
  job id.** A key of the form `{slug}/{yyyy}/{mm}/{dd}/{x}/invoice.xml`
  was recorded as an archive of job `x` whatever `x` was: an object put
  into a bucket or directory by someone else (a sync tool, a person)
  became a row whose job id, with spaces or quotes, went into the
  panel's `Content-Disposition` file name, the tenant export and the
  archive list, and could never be found by the API, whose job ids are
  checked. Only the server's ids (26 characters of lower case base32,
  now `httpx.ValidID`, which the job manager uses too) are taken; other
  keys count as unknown objects and are left alone. Test
  `TestReconcileTakesOnlyTheServersJobIDs`.
- **AJ2 The fs and SFTP providers failed a listing below an object.**
  A prefix whose directory is an object (a file `acme` at the root, or
  `other/x` listed as `other/x/`) is an empty listing with S3, but with
  `fs` (since AI2's own walk; `fs.WalkDir` had taken it) and with SFTP
  (always) reading it as a directory failed with "not a directory", so
  one stray file named like a tenant's slug stopped that tenant's
  deletion, recount and reconcile for good. Both now take it as nothing
  below the prefix: `fs` by `ENOTDIR`, SFTP, whose servers only say
  "failure", by a look at the path when the read fails. Test: the
  providers' conformance lists below an object.
- **AJ3 A file no key can name stopped a tenant's deletion with `fs` and
  SFTP.** S3's listing leaves out the keys `CleanKey` refuses ("not one
  of ours"); the fs and SFTP walks yielded every regular file, so a file
  put into the provider's directory by hand or by a sync tool with a
  backslash, a control character or a name that is not UTF-8 below a
  tenant's slug was listed, and its `Delete` refused the key: the
  deletion of that tenant (which deletes as it lists) failed at it on
  every run, and the recount counted it. Both walks now skip names no
  key can have, files and directories, as S3 does. Tests
  `TestFSStrays`, `TestSFTPStrays`.

## Thirty-second review after M14 (AK)

Reviewed the AJ commits (reconcile's job ids, the fs and SFTP listings
below an object and of stray names) and the server as a whole.

- **AK1 Two provider names of one place: `retention reconcile` deleted
  the only copy of archives.** Every configured name opened a provider
  of its own, so the "two names for one provider count once" of the
  recount and reconcile never held: two fs providers without a `root`
  (both `data_dir/archive`), a provider renamed with the old name kept
  for the archives that name it, or one SFTP directory with two logins
  (as `TestOpenProviders` configures) listed the same objects twice.
  Reconcile, listing the place under the name the archive's row does not
  name, found the row's objects under the other, took its own listing
  for a second copy and deleted it: the archive's only copy. The recount
  counted every object twice. `blob.Open` now gives the names of one
  place one provider, the first by name: fs roots that are the same
  directory (`os.SameFile`, so a symbolic link or a trailing slash does
  not tell them apart), SFTP providers of one server and directory (the
  login too for a directory relative to its home), s3 providers of one
  endpoint, bucket and prefix; the registry closes a shared provider
  once. Places that only overlap (one root inside another, prefixes
  `""` and `x/`) are not detected; README says to keep providers apart.
  Tests `TestReconcileKeepsAnArchiveOfTwoNames`, `TestOpenSharesAPlace`,
  `TestOpenProviders`.
- **AK2 A restore linked users to the single sign-on accounts removed
  since the backup.** An owner removes a user's link when the account at
  the provider was taken over or passed on to someone else (AB1); the
  restore kept revoked keys and disabled users and tenants (AF1) but
  brought such a link back with the backup, so the account's new holder
  could log in as the user again. `store.ReadRestrictions` now also
  reads the tenants' users without a link, and `KeepRestrictions`
  removes the backup's link of each of them (by id, tenant and e-mail
  address), ending their sessions; the user links again at the next
  login by the verified address. Test `TestKeepRestrictions`.

## Thirty-third review after M14 (AL)

Reviewed AK1 (names of one place share one provider) and the server as a
whole.

- **AL1 Two SFTP logins of one absolute directory became one provider.**
  AK1 left the login out of an SFTP place when its `root` was absolute,
  so `/archive` of login `a` and `/archive` of login `b` shared `a`'s
  connection. A server that confines each login to its own directory
  (OpenSSH `ChrootDirectory`, a common way to host SFTP storage) has a
  `/archive` per login: the archives whose rows name `b` were looked for
  in `a`'s directory and not found, new archives of `b`'s tenants went
  to `a`'s, and `b`'s objects were no longer counted. The login is now
  always part of an SFTP place. Also: the second name of a place was
  never opened, so its missing password or key file passed unnoticed,
  and `TestOpenProviders` no longer tested logging in by key (its
  `sftpkey` shared `sftp`'s password login). Every name is opened now
  (nothing is dialled) and a duplicate closed again; the key login is
  tested on its own. Test `TestOpenProviders`.
- **AL2 An archive written while another of the same day was deleted
  could fail.** The fs and SFTP providers remove the directories a
  Delete empties, up to the root; a Put made its directory first and
  its temporary file after, so a Delete of the last object of a sibling
  (an expired archive of the same tenant and day, or of the same month)
  could remove the parent between the two, and the Put failed with "no
  such file or directory" (the job was archived again at a later sweep).
  Both providers now make the directory again and retry, a few times,
  when it is gone before the temporary file is in it; once the file is
  in it, the directory is not empty and stays. Tests
  `TestFSPutWhileDeleting`, `TestSFTPPutWhileDeleting`.
- **AL3 Places one inside another were not detected.** AK1 noted that
  overlapping providers are only documented. They are worse than counted
  twice: the outer provider lists the inner one's objects below the slug
  named like the inner directory, so deleting the tenant of that slug
  (from the admin panel or `tenant delete`) deleted the inner
  provider's objects of every tenant: the default `data_dir/archive`
  and a provider at `data_dir/archive/eu`, with a tenant whose slug is
  `eu`, for example. Refusing them
  would stop servers that run with such a configuration from starting,
  so `blob.Open` now names them (fs roots after symbolic links, SFTP
  directories of one login, s3 prefixes of one bucket, by path
  segments) and the server logs a warning for each at its start. Test
  `TestOpenOverlaps`.

## Thirty-fourth review after M14 (AM)

Reviewed AK2 (single sign-on links removed since the backup), AL1 and
the server as a whole.

- **AM1 A restore brought back a single sign-on link replaced since the
  backup.** AK2 kept only the users the replaced database had without a
  link. An owner who removes the link of an account taken over and the
  user who then links another account leave the user linked, to a new
  subject: the restore set the old subject again, so the account's new
  holder could log in as the user. `ReadRestrictions` now reads every
  tenant user's link, and `KeepRestrictions` removes the backup's link
  of each user whose link in the replaced database is missing or
  another. A replaced link is then set again where no other user of
  the tenant has it: left without a link, the user would be linked by
  the next login with the address, the old account's too, while the
  replaced database refused that account. Tests `TestKeepRestrictions`
  (eve), `TestKeepRestrictionsTakenSubject`.
- **Noted, not changed:** removing a link does not keep its account
  out: the next login of that account with the user's verified address
  links it again. To keep an account taken over out, disable the user
  (README says so).
- **AM2 Deleting a tenant could delete another provider's objects of
  every tenant.** With one provider's place inside another's (AL3, only
  warned of), the outer provider lists all of the inner one's objects
  below the slug named like the inner directory, and the deletion of a
  tenant of that slug deleted them. `blob.Registry.Shadowed` names, per
  slug, the inner places below it; `retention.DeleteTenant` refuses such
  a tenant before changing anything (`ErrShadowed`), the CLI prints why
  and the admin panel answers 409 with the reason. The same holds for
  an fs root that holds `data_dir` or is it, which nothing detected:
  the tenant named like the directory `data_dir` is in deleted the
  database, and the tenant `buffer` every tenant's buffer; a root
  inside `data_dir/buffer/{slug}` went with that tenant's buffer. All
  are warned of at the start now and the deletions refused. Creating such a tenant is
  still allowed: it only miscounts (warned of). Tests
  `TestDeleteTenantRefusedOverAnInnerPlace`,
  `TestDeleteTenantRefusedOverTheBuffer`, `TestAdminDeleteShadowed`,
  `TestOpenOverlaps`, `TestOpenDataDirInAPlace`.

## Thirty-fifth review after M14 (AN)

Reviewed AM1, AM2 and AL3, and the server as a whole.

- **AN1 A restore could link a user to an account of another issuer.**
  AM1 sets a link replaced since the backup again. When the tenant had
  moved to another issuer (or client id) since the backup, the replaced
  link is a subject of the new issuer, while the restored tenant signs
  on at the backup's old one, where the same subject may be another
  person's account: the one rule `SetOIDCConfig` keeps (V3) was broken
  by the restore. `ReadRestrictions` now reads the issuer and client id
  each link was made under, and `KeepRestrictions` sets a replaced link
  again only where the restored tenant has the same ones; else the user
  is left without a link, as a change of the issuer leaves them. Test
  `TestKeepRestrictionsReplacedIssuer`.
- **AN2 Two names of one S3 endpoint, one with the scheme's port, were
  two providers.** AK1 shares one provider among the names of one
  place, but took `s3.example.com` and `s3.example.com:443` for two
  places (and `[::1]` would not match `[::1]:80`). Then `retention
  reconcile` found each job's archive under the other name too, not
  covered by its row, and deleted it as a second copy: the only one.
  The endpoint of a place is now in lower case with its port, 443 or,
  with `secure: false`, 80 when none is given, as SFTP's has 22. Two
  names of one server by different host names or addresses are still
  two places; README says to give each provider a place of its own.
  Test `TestOpenSharesAPlace` (s5 to s9). An SFTP host given as an
  IPv6 address in brackets without a port (`[::1]`) was dialled as
  `[[::1]]:22` and failed, and was not one place with `[::1]:22`; the
  brackets are taken off before the port goes on (f1 to f4).
- **AN3 `retention reconcile` deleted the only copy of every archive
  of a place configured under two names Open cannot tell apart** (one
  server by two host names, or an IP address and a name). The archive
  is listed under the second name too, not covered by its row, and was
  deleted as a second copy, the archive's own objects being found
  through the first name: the same files. A copy under the archive's
  own key whose files have the same sizes and modification times as
  the archive's is now left and warned of (counted as left); a real
  second copy is written at another time. Test
  `TestReconcileKeepsAnArchiveOfAnUntoldSecondName`.

## Thirty-sixth review after M14 (AO)

Reviewed AN1, AN2 and AN3, and the server as a whole.

- **AO1 `retention reconcile` still deleted the only copy of an
  archive whose place an `fs` and an `sftp` provider both name.** AN3
  leaves a "second copy" with the archive's key whose files have the
  sizes and times of the archive's own, but compared the times exactly.
  The providers report them in different precision: `fs` to the
  nanosecond, S3 to the millisecond, SFTP to the second. An `fs`
  provider and an `sftp` provider of one directory (an SFTP server on
  the same host, as when moving from one to the other with the old
  name kept), which Open cannot tell apart, listed one file at
  12:00:00.7 and at 12:00:00, and the archive was deleted as its own
  second copy. Times within a second are the same now; a real second
  copy is written minutes or more after the archive (its row was lost
  by a restore). Test
  `TestReconcileKeepsAnArchiveOfAnUntoldSecondNameOfOtherPrecision`.
- **AO2 Parts of invoices outlived their archive and their tenant.**
  The `fs` and `sftp` providers write an object to a `.tmp-` file and
  rename it in place; a failed Put removes the file, but not after a
  crash, and over SFTP not when the connection was lost, the most
  likely failure. The file, with part of an invoice or report in it,
  stayed below the job's directory, where List does not show it: the
  archive's deletion at its date and the deletion of its tenant only
  delete what List names, and left it and its directories for good.
  The two providers implement `blob.TempRemover` now: `RemoveTemps`
  removes the temporary files below a prefix written before a time,
  and the directories they leave empty. The sweep calls it for an
  archive at its date, the deletion of a tenant for its slug, and
  `retention reconcile` for each tenant's slug with the files older
  than `ReconcileGrace` (ten minutes; a file being written is newer),
  which takes those of jobs whose archiving failed for good and that
  no archive names (counted as `Temps`). Tests `TestFSRemoveTemps`,
  `TestSFTPRemoveTemps`, `TestTemporaryFilesGo`.

## Thirty-seventh review after M14 (AP)

Reviewed AO1 and AO2 (and the follow-ups to AN3), and the server as a
whole. AO1 and AO2 are correct.

- **AP1 A trusted proxy written as an IPv4-mapped network was not
  trusted.** The configuration takes `http.trust_proxy` with
  `net.ParseCIDR`, which accepts `::ffff:10.0.0.0/104`; the client
  address (`httpx.RealClient`) and the tenant of a subdomain
  (`tenancy.Resolver`) unmap the peer's address before they check it,
  and the mapped network holds no unmapped address. The proxy was not
  believed: every client behind it was the proxy, so one client's
  failed logins locked out all others, and in subdomain mode its
  `X-Forwarded-Host` was ignored. `httpx.TrustedNetworks` parses the
  networks for both now and turns a mapped one into its IPv4 network, as
  `callback.ParseNetworks` does for the callback networks (Q1). Tests
  in `TestRealClient`, `TestSubdomainMappedTrust`.
- **AP2 A Put failed on a temporary file a crashed process left.** The
  `fs` and `sftp` providers named the temporary file of a Put
  `.tmp-<process id>-<sequence>` and created it exclusively. A server
  in a container is its first process, with the same id after a
  restart, and counts from 1 again; two gateways writing to one SFTP
  server may have the same id too. The `.tmp-` file a crash or a lost
  connection left (AO2 removes it only with the archive, the tenant or
  a reconcile) took the name of a later Put into the same directory,
  as the archiving of the same job again after the restart, which
  failed with "file exists" until the sequence went past it. The name
  has a random part now. Tests `TestFSPutBesideStaleTemps`,
  `TestSFTPPutBesideStaleTemps`.

## Thirty-eighth review after M14 (AQ)

Reviewed AP1 and AP2, the scenario commits since (the resend of the
Kaunas invoice and its compacted number in the key test), and the
server as a whole. AP1 and AP2 are correct.

- **AQ1 A CIDR the configuration accepted was left out by the
  server.** `http.trust_proxy` was validated with `net.ParseCIDR` but
  parsed with `netip.ParsePrefix`, which refuses a prefix length with a
  leading zero (`10.0.0.0/08`): the server started, left the network
  out, and the proxy was silently not trusted (one client's failed
  logins locked out all behind it). An IPv4-mapped network shorter than
  /96 (`::ffff:10.0.0.0/80`) was accepted for `http.trust_proxy` and the
  callback networks and held no address the server checks, since the
  addresses are unmapped first. The configuration checks every such
  CIDR as the server parses it now and refuses a mapped one shorter
  than /96. Tests in `TestInvalid`, `TestURLsAndNetworksAccepted`.
- **AQ2 A measurement URL with a query or a fragment lost every
  batch.** `measurement.url` was only checked for its scheme and host.
  The client appends `/internal/v1/batches` to it, so with `?x=1`,
  an empty `?` or a `#` the path went into the query or the fragment:
  every batch was posted to the wrong place, retried, and dropped
  after `measurement.max_age`, and the statistics of the admin panel
  failed. `workers.remote` refused a query but not a fragment or an
  empty `?`, with which every check and health probe went to `/`.
  Both are refused at the start now, and user information in
  `measurement.url` too (the bearer header is sent, the URL's
  credentials never were). A path prefix stays allowed for the
  measurement server. Tests in `TestInvalid`,
  `TestURLsAndNetworksAccepted`.
- **AQ3 A base domain with a port reached no tenant.**
  `tenancy.base_domain` was only checked for being set. The resolver
  compares the request's host without its port to it, so
  `example.com:8443` (or one with a scheme or a path) started a server
  on which no request reached a tenant, the admin panel or the shared
  space. It must be a host name now; the port of the links comes from
  `http.public_url` as before. Tests in `TestInvalid`,
  `TestURLsAndNetworksAccepted`.

## Thirty-ninth review after M14 (AR)

Reviewed AQ1 to AQ3 and the scenario commits since; they are correct.
One finding, in the same class as AQ: a `http.public_url` the server
accepted but browsers used differently.

- **AR1 A public URL with the default port or over plain http.**
  `http.public_url` was kept as written. With the default port
  (`https://invocheck.example.com:443`) the port went into every tenant
  link and into the OIDC redirect URI, which the identity provider
  compares as a string to the registered one, so the login failed
  against a URI registered as browsers write it. With `http://` on a
  host other than localhost and `http.insecure_cookies` off, browsers
  dropped the panel's `Secure` session and login cookies, and no one
  could log in. The configuration now normalises the public URL
  (default port left out, host in lower case) and refuses plain http
  unless the host browsers reach (the base domain in subdomain mode)
  is localhost or a loopback address, or insecure cookies are on; an
  empty `?` or `#` is refused like for `measurement.url`. Tests in
  `TestInvalid`, `TestURLsAndNetworksAccepted`.

## Fortieth review after M14 (AS)

Reviewed the high-availability work (H1 to H9) and the commits of the
night since `0bcf3c7`: the job queue and its leases, the shared check
slots and rate counters, the leader leases, the buffer in a blob store,
the callback claims, the shared measurement database and `db copy`.
Three findings.

- **AS1 A renewal of the shared check slots overwrote a take or a
  give-back.** On PostgreSQL each gateway renews its check slots every
  ten seconds by setting its rows to a snapshot of the slots it holds.
  A check admitted between the snapshot and the write was counted in
  the database and then overwritten by the older count, so the gateways
  together could run one check over the tenant's limit until the next
  renewal; a give-back in that gap counted one check too few likewise.
  The renewal now holds a lock that every take and give-back of a slot
  holds shared, so it runs entirely before or after them. Test
  `TestRenewSlotsOrdered`.
- **AS2 A claim read every finished job of a tenant for each queued
  job.** The round robin's order took a tenant's last claim as one max
  of `turn` over every state but `queued`, which neither database reads
  from the index `(tenant_id, state, turn)` in a lookup; as a correlated
  subquery it ran for each queued job. With 40 000 jobs kept for their
  buffer TTL and 200 queued, a claim took about a second on SQLite,
  holding the write lock meanwhile, so the queue's throughput fell as
  the jobs kept grew. The order now takes the max of each state apart
  (and the min of the queued ones), each an index lookup: ten claims
  take some 50 ms there. Same order as before. Test
  `TestClaimJobManyFinished`.
- **AS3 A released export's lease came back, and every tenant's stayed.**
  The lease `export:{tenant id}` of a tenant's export (H6) was released
  while its renewal might still be under way, which then took it again
  for two minutes, so another gateway refused the tenant's next export
  as busy meanwhile; and its row stayed for good, one for each tenant
  ever exported, listed on the admin status page. The release now waits
  for the renewal to end and deletes the row (`DropLease`). Tests in
  `TestLeaderLeases`, `TestExportSlotAcrossGateways`.

## Forty-first review after M14 (AT)

Reviewed the night's commits since `0bcf3c7` once more, against several
gateways on one database and against the PostgreSQL versions the
README names. Four findings.

- **AT1 The turns of the round robin were taken on each gateway's
  clock.** The queue orders the tenants by their `turn`, written by
  whichever gateway claimed or submitted a job, but taken on that
  process's own clock while the leases already keep the database
  server's time (`ClockOffset`). A gateway whose clock ran a minute
  ahead put the tenants it served last behind every other tenant for
  that minute. `turnNow` adds the offset now. Test
  `TestTurnOnDatabaseClock`.
- **AT2 The retention sweep and the archiving of a job's gateway could
  undo each other.** The gateway that finishes a job archives it at
  once, and the sweep of the gateway that holds `retention.sweep`
  archives every job not archived yet, the fresh ones too. Both put the
  same keys; the one whose provider failed midway deleted what it had
  put, which were then the objects of the other's recorded archive, so
  an archived invoice could lose its objects. In one process the jobs
  being archived keep the two apart (U2); across gateways nothing did.
  The sweep of a shared database leaves jobs that finished less than
  `SweepGrace` (10 minutes) ago, and an undo deletes nothing once an
  archive of the job is recorded. Tests `TestSharedSweepLeavesFreshJobs`,
  `TestUndoLeavesRecordedArchive`.
- **AT3 No callback was delivered on PostgreSQL 13 to 15.** The due
  deliveries were read from a subquery in FROM without an alias, which
  PostgreSQL takes only from 16; CI ran on 17 only. The subquery has an
  alias; the server suite passes on 13 and 15, and CI's PostgreSQL is
  13, the oldest version the README names.
- **AT4 Concurrent batches deadlocked on a PostgreSQL measurement
  database.** A batch changed its rows in the order of its events: the
  event, its document, the daily row of its group, and for a document
  taken over from a later check that check's daily row. Two batches
  whose events met the same groups in another order (two measurement
  servers on one database, or one server taking the batches of several
  reporters at once) locked each other's rows; PostgreSQL aborted one of
  them a second later. In a test of 200 batches from two servers 189
  failed so and took three minutes; the outboxes send them again, so no
  check was lost, but the measurement fell behind under load. A batch
  now takes its locks in one order: its events and documents sorted by
  tenant, key and time (events of one key in the same minute keep the
  batch's order, so the first of them stays the document's first
  check), then each daily row once, with the batch's sum, sorted by its
  key (a group with only documents taken back is updated, never made,
  and never counts below zero). Tests `TestConcurrentBatchesInAnyOrder`
  (60 batches in opposite orders over two stores; it failed on
  PostgreSQL before), `TestSameMinuteKeepsBatchOrder`.

## Forty-second review after M14 (AU)

Reviewed the server against what PostgreSQL refuses and SQLite takes:
text with a NUL byte or bytes that are not UTF-8, from clients, forms,
headers and reporters. Six findings.

- **AU1 On PostgreSQL the login limit per user counted nothing across
  the gateways, and text a client chose could fail a request.**
  PostgreSQL refuses a NUL byte and bytes that are not UTF-8 in text;
  SQLite stores both. The key of the shared login limit per user is
  `login.user:` plus the tenant's slug, a NUL and the address, so every
  attempt's count failed and the limiter let it through (it fails
  open): across N gateways a user's password could be tried N times as
  often as meant, and no test saw it, since the shared limiter's tests
  use a fake store. Likewise a login with a NUL in the address, a
  browser whose user agent was cut at 200 bytes inside a character (or
  sent Latin-1), a file name or a callback URL with such bytes, and a
  job id with `%00` in the path or the list's cursor were internal
  errors there. Now the rate counters store such a key by its SHA-256
  (`store.Storable`), a user, a job or a page of jobs looked up by such
  text is not found without a query (as a tenant by a slug from the path),
  `ValidEmail` refuses such addresses (also from an OIDC provider), the session's user agent is
  bounded on a character and made UTF-8, a job's file name loses its
  control characters, and a callback URL that is not UTF-8 is refused
  as `bad_callback_url`. Tests `TestTextPostgreSQLCannotHold` (fails
  on PostgreSQL without the fix), `TestCleanName`, `TestCheckURL`.
- **AU2 `db copy` failed on such text in the SQLite database.** A file
  name with a NUL or a user agent cut inside a character, stored by an
  earlier version, ended the copy into PostgreSQL with "invalid byte
  sequence" and no hint which row. The copy now drops NULs from text and
  replaces bytes that are not UTF-8 by U+FFFD; blobs are copied as they
  are. Test `TestCopyToPostgres`.
- **AU3 Two more lookups by a client's text.** The shared API's tenant
  lookup by the key's prefix, from the `Authorization` header (whose
  bytes need not be UTF-8), logged an error on PostgreSQL for each such
  request of an anonymous client, and the audit log's action filter
  from the query string was an internal error there. Both find nothing
  now without a query. Test `TestTextPostgreSQLCannotHold`.
- **AU4 Names from the panels' forms.** An API key's name and a
  tenant's name with a NUL or bytes that are not UTF-8 were internal
  errors on PostgreSQL; they are refused as a bad name now. Test
  `TestPanelTextPostgreSQLCannotHold` (also the login with a NUL in the
  address of AU1).
- **AU5 On PostgreSQL a user who logged in five times in five minutes
  was refused the sixth.** A successful login fills the user's bucket
  of the login limit again, but only the bucket in memory: the shared
  count (H4) kept every attempt, the successful ones too, for its
  window of five minutes, so a sixth login within it was refused as too
  many attempts on every gateway, where a single node let the user in.
  A reset now also deletes the key's shared counts
  (`store.DB.ResetRate`). Tests `TestLimiterSharedReset`,
  `TestTakeRate`, and `TestLoginLimitAcrossGateways` (two gateways on
  one database; it fails on PostgreSQL without AU1, and anywhere
  without AU5).
- **AU6 A measurement batch with such text held back its reporter's
  later batches.** With the measurement database on PostgreSQL (H7), a
  batch whose verdict, format, worker or source held a NUL (JSON's
  `\u0000`) or bytes that are not UTF-8 failed its ingest with a 500;
  the outbox sends such a batch again and again, in order, so none of
  the reporter's later checks were counted. Such a batch is refused as
  invalid now (400), which the outbox drops at once (R1). Test
  `TestSameCheckTwice`.

## Forty-third review after M14 (AV)

Reviewed the night's commits since `0bcf3c7` not reviewed yet (the
measurement's lock order and its fix) and the server for text from
outside the server that reaches the database: the answers of callback
receivers and OIDC providers, and the panels' remaining forms; a full
run on PostgreSQL found the fourth. Four findings, three of the class
of AU.

- **AV1 An OIDC subject PostgreSQL cannot hold failed the login with an
  internal error.** AU made `ValidEmail` refuse an address with a NUL or
  bytes that are not UTF-8 from a provider, but the subject (`sub`), kept
  as the user's link in the indexed `users.oidc_subject`, went to the
  database as the provider sent it, without a bound. A subject longer
  than OIDC allows (255 ASCII characters) or not storable is now
  refused as the provider's fault (`ErrProvider`, 502 `oidc.failed`).
  Test `TestMapClaims`.
- **AV2 On PostgreSQL a receiver's reason phrase could keep a callback
  being tried without end.** The error of an attempt is `answered ` and
  the receiver's status line, whose text the receiver chooses. A NUL or
  bytes that are not UTF-8 in it made PostgreSQL refuse the attempt's
  record: the attempt was not counted, and the delivery was due again
  after its claim (three timeouts), for good, never reaching `failed`.
  A long phrase was kept whole (kilobytes per delivery). The error is
  now bounded to 300 bytes and made valid text in
  `store.DB.RecordAttempt`. Test `TestReasonPhraseRecorded` (it fails
  on PostgreSQL and on SQLite without the fix).
- **AV3 OIDC settings with such text were an internal error on
  PostgreSQL.** The issuer, client id, secret, scopes, claim names and
  groups of the tenant's OIDC page are refused as `oidc.bad_text` (400)
  when they hold a NUL or bytes that are not UTF-8. Test
  `TestOIDCSettingsPage`.

- **AV4 A measurement server starting next to one taking batches could
  fail to start on PostgreSQL.** Every start ran the schema's statements
  (`CREATE TABLE` and `CREATE INDEX ... IF NOT EXISTS`) under the schema
  lock. On tables that exist they still lock them, one after another
  (an index a share lock), while another server's ingest locks the same
  tables in its own order: the two deadlocked and the starting server
  ended with "deadlock detected" (seen as `TestServeMeasurementPostgres`
  failing now and then in a full PostgreSQL run). The schema is now
  made only when `measure_version` does not record it yet. Test
  `TestOpenPostgresBesideIngest` (it timed out without the fix); the
  test of two servers now also reports a server's error when it fails.

Reviewed and left as they are: the measurement's sort by tenant, key and
time (`fbbc0aa`) keeps the batch's order within a key's minute and the
daily rows are changed in one order after the documents, so two batches
cannot wait on each other's rows; an IPv6 zone in `X-Forwarded-For`
reaches the session's address only if the client's address is itself
in `http.trust_proxy`.

## Forty-fourth review after M14 (AW)

Reviewed the server as a whole once more (tenant isolation of the API,
the panels and the archive, sessions and CSRF, the outbound guards, the
job queue and its leases, the shared check slots, the measurement's
ingest, the export and deletion of a tenant) and the documents. The
full server suite passed with `-race` on SQLite and on PostgreSQL 17
before the changes. Two small findings and two errors of the design
document.

- **AW1 An IPv6 zone in `X-Forwarded-For` could become the client's
  address.** AV left it, as only a client whose own address is in
  `http.trust_proxy` can put one there. The zone is any text (a NUL,
  bytes that are not UTF-8), and the client's address goes into the
  session's row, which PostgreSQL refuses for such text, and into the
  log. A hop with a zone is now malformed, like one that is no address:
  the search ends there and the proxy is the client. Test
  `TestRealClient`.
- **AW2 Removing a domain PostgreSQL cannot hold was an internal
  error.** The admin panel's `POST /admin/domains/{domain}/delete` takes
  the domain from the path; with bytes that are not UTF-8 PostgreSQL
  refused the query (500). `store.DB.DeleteTenantDomain` finds no
  mapping for such text now (404), as the other lookups by a client's
  text do since AU. Test `TestTextPostgreSQLCannotHold` (it fails on
  PostgreSQL without the fix).
- **Documents.** The design named the outbox's settings
  `measure.batch_size`, `measure.batch_interval`, `measure.max_age` and
  `measure.max_events`; they are `measurement.*`. It bounded a gateway's
  checks by "healthy workers times `workers.slots_per_worker`", a key
  that does not exist: a gateway runs `jobs.workers` runners, and each
  worker at most `workers.slots` checks at once (more are answered busy
  and tried on another worker).
- **A missing test.** `config.Load` ignores an `INVOCHECK_` variable
  that is no key without a word, so a typo in a compose file would
  leave its setting at the default. `TestDeployEnvironmentKnown` checks
  every such variable of the deployment files (compose files, the e2e
  script, the Dockerfile, the systemd unit, the example configuration).

Reviewed and left as they are: the shared entry point's login refuses
by the address limit only (it logs in no one); a tenant's owner may
reset another owner's password (owners are equals); the expiry of an
API key is read on the gateway's clock, not the database's (a minute of
skew moves the end of a key by a minute).

## Forty-fifth review after M14 (AX)

Reviewed the night's commits not looked at yet (the AW fixes, the test
of the deployment files' variables) and the server once more: the OIDC
flow across gateways, the shared rate counters and check slots, the
job claim with its slots, the leader leases, the measurement's ingest
and its schema start on PostgreSQL, the outbox's batch ids, the
callback claims, the orphan sweep of the buffer, the shared retention
sweep, `db copy`, the tenant statistics' isolation and the size bounds
of bodies and answers. The full server suite passed with `-race` on
SQLite and on PostgreSQL 17 before the changes. One finding, one error
of the README, and section 5 of the design condensed.

- **AX1 An `INVOCHECK_` variable that is no key was ignored without a
  word.** AW tested the deployment files for it, but an operator's own
  compose file, unit or shell has the same trap: a typo
  (`INVOCHECK_DATABASE_DNS`) left the setting at its default, for a
  gateway its database on SQLite instead of the shared PostgreSQL. The
  YAML file refuses an unknown key; the environment cannot (it holds
  the variables of other programs too), so the server warns instead:
  `config.UnknownEnv` names every variable with the prefix that is no
  key, none of the programs' own (`INVOCHECK_CONFIG`,
  `INVOCHECK_LOADTEST_KEY`, `INVOCHECK_TEST_*`) and not referred to as
  `${NAME}` in the configuration file; the server logs a warning for
  each at its start, a command prints it on stderr. Tests
  `TestUnknownEnv`, `TestUnknownEnvironmentWarned`.
- **README.** It said the shared rate limits keep "a counter a minute"
  in the database; the login limits count in windows of five minutes
  (per user) and two (per address), the bucket's refill span, and a
  client can get up to twice a limit across the edge of two windows.
- **Section 5 of the design** is now a summary by topic of about half
  its former length; the details stay here.

Reviewed and left as they are: the retention sweep of a shared database
and a gateway whose own archiving of a job takes longer than ten
minutes may archive the same job at once; the keys are the same, the
second record is a conflict and leaves the objects (sealed anew, both
readable), and an undo leaves a recorded archive's objects (AT2). A
job's report written after the job was deleted meanwhile is removed by
the runner's own finish (the job is not found), not only by the orphan
sweep at the next start.

## Forty-sixth review after M14 (AY)

(AX is the other review lane's round of the same night.) Reviewed the
night's commits not reviewed yet (AV1 to AV4, the measurement schema at
a start, the new scenarios) and the server again, this time the
encryption at rest (`seal`) and the objects it reads closely. The
server suite passed with `-race` on SQLite before the changes.

- **AY1 OIDC settings with two halves of a character in two fields were
  stored.** AV3 checked the fields joined: a client id ending in the
  first byte of a character and a client secret starting with its
  second were valid UTF-8 together, but each is stored alone, and
  PostgreSQL refused them with an internal error. Each field is now
  checked on its own. Test `TestOIDCSettingsPage`.
- **AY2 Sealed objects could repeat a GCM nonce under one data key.**
  Version 1 of the sealed format sealed every object of a tenant with
  the tenant's data key itself, and kept the objects' nonces apart only
  by 7 random bytes of nonce prefix (56 bits; the rest is the chunk
  counter). With a sealed buffer and archive every job puts several
  objects, and data keys change only by hand (`keys rotate
  -data-keys`), so a busy tenant reaches the birthday bound: at 100,000
  checks a day, a chance of several per cent a year that two objects
  share key and nonce, which in GCM gives away the authentication key
  (objects could then be forged) and the XOR of the two plaintexts.
  Version 2 seals each object under a key of its own, HKDF-SHA256 of
  the data key and a random 32-byte salt in the header, the
  construction of Tink's AES-GCM-HKDF streaming AEAD; the nonce stays
  prefix, counter and last-chunk flag. Version 1 objects are still read
  (their sizes, plain and stored, by their own header); new objects are
  always version 2, 32 bytes longer. Tests `TestVersion1StillOpens`,
  `TestObjectsHaveKeysOfTheirOwn`.
- **AY3 An input starting like a sealed object broke its job.** Readers
  tell a sealed object from a plain one by its first four bytes,
  `\0ICS`. A client's input starting with them (no invoice does, but
  anyone may send it) was stored as it is in a buffer in the clear (the
  default), then read as sealed: without keys the runner failed the job
  ("the input is missing from the buffer"), its input could not be
  downloaded, and with retention on it could never be archived, so the
  job was kept in the buffer for good and every sweep failed on it
  again. Plain objects that start like a sealed one, or like the escape
  itself (`\0ICP`), are now stored behind the 4-byte escape `\0ICP`,
  which every read strips (`seal.PutPlain`, used by the buffer and by
  plain archives); the archive's usage counts the stored bytes as ever.
  Inputs of that kind stored before stay unreadable. Tests
  `TestJobInputLikeASealedObject`, `TestPlainBufferKeepsSealLookingInput`,
  `TestPutPlainEscapes`.
- **AY4 A restore lost the data keys made after the backup.** A
  tenant's data key is made with its first sealed object, and `keys
  rotate -data-keys` makes new ones; `db restore` put the backup's
  `data_keys` in place, so every object sealed after the backup with a
  key newer than it (in the archive, and in a sealed buffer) could no
  longer be read, and the tenant's next object got yet another key. The
  restore keeps from the replaced database, as it keeps revoked keys
  (AF1), the data keys the backup lacks, of the tenants it has
  (`store.DB.KeepDataKeys`); the newest is the current key again. Tests
  `TestKeepDataKeys`, `TestBackupRestoreExportDelete`.

Reviewed and left as they are: section 5 of the design was condensed by
the other lane in the same night (`04ba9b2`); a data key the backup has
keeps the backup's wrapping, so a master key retired after a rotation
since the backup is still needed (or `keys rotate` once more), as the
README says.

## Forty-seventh review after M14 (AZ)

A second review lane of the same round as AY, on what AY did not take:
the night's newest commits (AX1, the scenarios), the worker protocol
and the gateway's proxy, the job runner with its leases and slots, the
shared check slots and rate counters, the callbacks' dialler, the OIDC
flow cookie, tenant resolution and the shared login, the panels' role
and CSRF wrapper, file downloads and the export slot, the audit filter,
the outbox and the measurement's prune. The full server suite ran with
`-race` on SQLite, and store, jobs, limits, measure, callback,
retention, auth, panel and app with `-race` on PostgreSQL 17 (own
container, removed afterwards). One finding, one flaky test and one
noisy warning.

- **AZ1 A database out of reach made every tenant unknown.** The
  tenant directory (`app.DBDirectory`) answered a database error like
  an unknown or disabled tenant, so while the main database could not be
  read (a PostgreSQL fail-over takes seconds, a pool may be exhausted)
  every path of a tenant was 404 `not_found` and every request to the
  shared API 401 "the API key is not valid". A client that takes 404 or
  401 as final (a wrong URL, a revoked key) dropped its invoice or
  stopped sending. The directories now return an error
  (`tenancy.ErrNotFound` for none), the resolver gives the new kind
  `Unavailable` for a lookup that failed, and the server answers it, as
  the shared API's key lookup, 503 `unavailable` with `Retry-After: 5`
  (README, OpenAPI). An unknown or disabled tenant is 404 as before.
  Tests `TestTenantLookupUnavailable` (fails without the fix),
  `TestDBDirectoryErrors`, `TestDirectoryUnavailable`.

- **A flaky test of the shared queue.** `TestSharedQueueTwoGateways`
  failed once in the full `-race` run on a loaded machine: a job was
  checked twice, with two attempts. Its two gateways held their jobs
  under a lease of one second, renewed every third of it and once more
  before the job's end; on a machine under load the lease ran out, the
  other gateway took the job back, as it should, and the first one
  dropped its result (the measurement counts the check once by its id).
  No gateway dies in that test, so its gateways now hold a lease of a
  minute; the tests of a dead or stalled gateway keep their short
  leases. Production leases are 30 seconds.
- **The warning of AX1 named variables of the repository itself.**
  `INVOCHECK_KEY` is the API key of the client examples in
  `docs/api.md`, `INVOCHECK_STDNUM_VAT` the input of a test of the
  library; a shell that holds them and starts the server warned of them
  at every start. Both are in `config.OtherEnv` now (README too);
  `TestUnknownEnv` covers them.

Reviewed and left as they are: a job's report written to a slow shared
buffer provider (H3) after the lease's last renewal can outlast the
lease (30 s), and another gateway checks the job again; the first one's
end is fenced (ErrLeaseLost), so only the work is done twice. The
measurement's `keep_events` and the reporters' `max_age` are set in
different processes, so only the measurement server's own configuration
checks that the first exceeds the second by a day.

## Forty-eighth review after M14 (BA)

A review of the night's newest commits (AY2 to AY4 of the seal and the
restore, AZ1 of the tenant directory) and of the server once more: the
job runner's use of the buffer, the outbox and the measurement's
ingest, the panels' sessions and CSRF, the worker protocol and the
gateway's pool, the callbacks' and OIDC's dialers, the check slots. The
full server suite ran with `-race` on SQLite before the changes.

- **BA1 A buffer out of reach failed jobs for good.** A runner that
  could not read a job's input from the buffer, for any error but a
  missing file, failed the job ("the input is missing from the
  buffer"), and one that could not store its report failed it too. With
  a shared buffer in a provider (H3: S3, SFTP) a moment out of reach,
  or the data keys' database for a sealed buffer, failed the clients'
  invoices; a stop whose grace ran out while a runner read an input
  failed that job instead of leaving it for the next start (or the
  other gateways), as a check cut off is. Now an error that may pass
  queues the job again for after 5 s (`NoWorkerRetry`), counted towards
  `jobs.max_attempts`, and fails it (refunded) only after them; a
  missing input, no buffer, or a sealed file that cannot be opened
  (no master keys, damaged, an unknown version) fail it at once as
  before; a read or write cut off by the stop leaves the job as a check
  cut off does. A check done again after its report could not be
  stored counts once in the measurement (by the job's id). Tests
  `TestBufferErrorRetried` (input and report), `TestBufferErrorGivesUp`,
  `TestBufferPermanentErrorFails`, `TestBufferReadCutOffByStop`.
- **BA2 A session that could not be read logged the user out.** The
  panels took a database error while reading a session for no session:
  a page sent the browser to the login (where a login failed as well),
  and a form sent (an upload, a new key, a tenant's settings) was
  refused as one of a user logged out, its input lost. As for the
  tenants' directory (AZ1), the tenant and admin panels now answer 503
  with `Retry-After: 5` and a page that asks to try again in a few
  seconds. Test `TestPanelSessionUnavailable` (fails without the fix).
- **BA3 A key that could not be checked was a silent 500.** The API's
  key check answered a database error with 500 `internal` and logged
  nothing, while the tenant's lookup just before it (AZ1) answers 503
  `unavailable` with `Retry-After`. It is logged now and answered as
  AZ1 does (README, API guide, OpenAPI). Test
  `TestAPIKeyLookupUnavailable` (fails without the fix).

Reviewed and left as they are: a callback attempt whose job or tenant
cannot be read for a database error counts as an attempt (the schedule
spans hours, a fail-over seconds); the panel answers a job's file that
cannot be opened for any reason 404; a backup restored next to a
database whose tenant ids it does not share could take a data key of
another tenant by id (`KeepDataKeys` checks the id only; ids are never
given twice within one database, and the README says a restore without
the replaced database is not covered).

## Forty-ninth review after M14 (BB)

(BA is the other review lane's round of the same night; its BA3, the
API key that cannot be checked, was found here too and is kept as BA3.)
Reviewed the night's newest commits (BA1 of the job runner, the new
scenarios and resend fixtures) and the server once more, away from the
areas of BA: the API's handlers and job listing cursor, the tenancy
resolver and the shared API's key lookup, the per-tenant limits and the
login limiters, the archive (archiving, reconcile, recount, export and
deletion of a tenant, the panel's archive downloads), the data keys of
a restore, the S3 and SFTP providers' keys and listings, the metrics'
labels and the statistics' date ranges. The full server suite ran with
`-race` on SQLite before the changes.

- **BB1 A deleted job's report files could stay in the buffer.** BA1
  queues a job again when its report cannot be stored. A job deleted
  by its client while it ran (`DELETE /jobs/{id}`) has no row to queue
  again; its report is stored file by file in no set order, so one
  stored before the write that failed stayed in the buffer without its
  job, with the client's data, until the next start's sweep of orphans.
  As a finish does for a deleted job, the retry now removes the job's
  files when its row is gone. Test `TestBufferErrorDeletedJob` (fails
  without the fix).

Reviewed and left as they are: a job cut off by the stop while it
stored its report and deleted meanwhile leaves its files to the next
start's sweep of orphans (which runs then); the tenant statistics page
relies on the tenant of its address (never the platform's id 0, which
would mean every tenant); the admin's statistics bound their periods by
`chartMaxBars`.

## Fiftieth review after M14 (BC)

(BB is the other review lane's round of the same night.) Reviewed the
night's newest commits (BA1–BA3, BB1, the new scenarios and resend
fixtures) and the server once more: the worker protocol and the
gateway's pool, the measurement ingest, outbox and its counting by check
id (a job checked again after its report could not be stored counts
once), the sealing format (chunk order, truncation, the escape of AY3),
the tenancy resolver, the panels' sessions, CSRF, OIDC flow and login
limits, the shared login's redirect, the admin's statistics ranges, the
export and deletion of a tenant, the callback guard and dispatch, the
rate counters and the request log. The full server suite ran with
`-race` on SQLite and on PostgreSQL 17 (all 26 packages green).

- **BC1 A job's file that could not be opened was "not found".** The
  tenant panel answered every error of opening a job's file (input,
  JSON or HTML report) with 404 and logged nothing: a shared buffer's
  provider out of reach, or a sealed file that could not be opened (no
  master keys, damaged), looked like a job without the file, and an
  operator saw nothing of it. BA had left this as it was; it is changed
  since the error was silent. Only a file the buffer does not have is
  404 now; any other error is the panel's internal error page (500),
  logged with the path, as the API (500 `internal`) and the panel's
  archive downloads already did. Test `TestPanelJobFileBufferError`
  (fails without the fix).

Reviewed and left as they are: the API answers a job or file it cannot
read for a database or buffer error 500 `internal`, not 503 like the
tenant, session and key lookups (a client retries a 500 too); in path
mode the panels and the admin panel share one session cookie, so a login
to one ends the session of another (documented by the path mode's one
origin); the outbox drops a whole batch the measurement server refuses
(400), which only events of a different server version could cause,
since the outbox validates each event as it is recorded.

## Fifty-first review after M14 (BD)

Reviewed the night's newest commits (BC1 and the flake fix of the
deleted job's files) and the server once more, with an eye on what
stays behind in the buffer and the daily quota: the jobs manager's
runner, retries, finish and sweeps, the store's queue, expiry and
purge, the worker protocol and the gateway's pool, the callback guard,
dialer and dispatch, the tenant limits and shared check slots, the API's
sync and job handlers, the panels' uploads, job files, sessions, logins,
OIDC flow and shared login, the measurement ingest and outbox, the
sealing and its escape, the retention archive and sweep, the tenancy
resolver and the path cleaning's redirect. The full server suite ran
with `-race` on SQLite and once more on PostgreSQL 17 (all 26 packages
green); the store and jobs packages also with `-race` on PostgreSQL.

- **BD1 A job whose files could not be removed at its expiry kept them
  until the next start.** The buffer's expiry sweep marked a batch of
  jobs expired and then removed their files; a removal that failed (a
  shared provider out of reach for the moment) was logged, but the job
  was expired already, and no later sweep looked at it again: the
  client's invoice and report stayed in the buffer past its TTL until
  the next start's sweep of orphans, which may be months away. The
  sweep now removes the files first and marks only the jobs whose files
  are gone (`store.DB.ExpiringJobs`, paging past the failures, and
  `MarkExpired`); the others stay finished past their expiry (answered
  410 as expired all the same) and the next sweep tries again. After 20
  failed removals a sweep leaves the rest to the next one, as each
  would wait for the provider's timeout. Tests `TestSweepRemoveRetried`
  (fails without the fix) and `TestExpiringJobsAndMarkExpired`.
- **BD2 Files without their job were removed only at a start.** A job
  deleted by its client while the buffer could not remove its files
  (the row goes first, so the runner's finish and the deletion agree)
  left them, with the client's data, until the next start. The gateway
  that sweeps now also removes the files without their job every six
  hours (`jobs.OrphanSweep`). Test `TestSweepOrphansPeriodically`
  (fails without it).
- **Docs:** the API guide and the README say that a job given up after
  `jobs.max_attempts` starts and a sync check whose client went away
  stay counted against the daily quota, as the code does (and
  `TestBrokenWorkersCountAttempts` now checks it).

Reviewed and left as they are: a job failed after its report was
partly stored keeps the stored report file until its expiry (the
panel's links and the API serve a report of a done job only); the panel's
uploads are bounded by the checks at once and the daily quota, not by
the requests a minute of the API; a callback attempt that cannot read
its job, tenant or report (a database or buffer out of reach) counts as
an attempt, as the schedule spans hours.

## Fifty-second review after M14 (BE)

Reviewed the night's newest commits (BD1, BD2: the expiry sweep that
removes a job's files before it marks the job expired, and the orphan
sweep every six hours) and the server once more: the jobs manager's
sweeps and retries, the store's expiry and job list, the measurement
ingest and its dedup by check id, the callback guard, the rate
limiters, the panel's sessions, the tenant statistics and the tenant
deletion. The full server suite ran with `-race` on SQLite; staticcheck
found nothing outside the tests.

- **BE1 Jobs whose files could not be removed for good stopped every
  expiry sweep.** Since BD1 a sweep stops after 20 failed removals, as
  a provider that is down would make each wait for its timeout. The
  sweep starts at the job that expired first, so 20 jobs whose files
  cannot be removed for good (a directory the server may not write, an
  object the provider refuses to delete) stopped every sweep before any
  later job: no job expired again, and every client's invoice stayed in
  the buffer past its TTL. A sweep stopped by failures now marks where
  it stopped; the next starts after the mark, goes on at the first job
  when it gets to the last, up to the mark, and then starts at the first
  again. Test `TestSweepRemoveStuck` (fails without the fix).
- **BE2 A tenant's deletion that failed past its rows was neither
  finished nor recorded.** After the rows the deletion removes the
  buffer directory and the objects once more; a failure of the buffer's
  pass returned before the objects' pass, and either failure reached
  the panel as an internal error and the CLI as a failed command, both
  without the audit entry, though the tenant was gone and the deletion
  could not be run again. Both passes now run, their error wraps
  `retention.ErrLeftovers`, and the panel and the CLI record the
  deletion and name what is left below the slug to remove by hand.
  Tests `TestDeleteTenantLeftovers` and `TestAdminDeleteLeftovers` (fail
  without it).

Reviewed and left as they are: a buffer directory of a slug without a
tenant stays (AD4: a restore's forgotten tenant cannot be told apart
from a deleted one by `deleted_tenants`); a callback resend does not
exist, so a done job past its expiry gets no new pending delivery
between the sweep's removal of its files and their mark; the job ids
are lower-case base32, so the sweep's order in Go and in PostgreSQL's
collation agree.

## Fifty-third review after M14 (BF)

Reviewed the night's newest commits (BE1: the expiry sweep's mark where
it stopped and its wrap round; BE2: a tenant's deletion failing past its
rows) and the server once more: the jobs manager's deletion and orphan
sweep, the per-tenant limits and the check slots shared by the gateways,
the retention sweeps, the measurement ingest, the callback deliverer and
the body limits of the API and the panels. The full server suite ran
with `-race` on SQLite.

- **BF1 A provider failing in a tenant's deletion kept the providers
  after it from being cleared.** The pass over the providers returned
  at the first that failed. Before the rows that only meant a second
  run; past them (BE2) the deletion cannot be run again, and the objects
  a late archiving left in the providers after the failing one stayed.
  Each provider is now cleared, and their errors are joined. Test
  `TestDeleteTenantLeftoversOtherProviders` (fails without the fix).
- **BF2 A tenant whose limits could not be read had the platform's
  defaults.** A database error while the limits were read again (every
  5 s) cached no limits of the tenant's own for the next 5 s: a tenant
  with tighter limits than the defaults could run more checks, one
  with wider limits was refused. It now keeps the limits read last; a
  tenant never read, or one not found, has the defaults as before. Test
  `TestLimitsKeptOnError`.
- **BF3 A job deleted whose files could not be removed was answered as
  not deleted.** `jobs.Manager.Delete` deleted the row and then returned
  the buffer's error: the API answered 500 and a retry 404, the panel
  showed an internal error and wrote no audit entry, though the job was
  gone. The error is now logged and the deletion done; the files go with
  the sweep of files without their job (BD2). Test
  `TestDeleteRemoveFails`.

Reviewed and left as they are: the expiry sweep's mark (BE1) includes
the job it stopped at when it wraps round, and is reset by a sweep that
ends without stopping; a check slot taken in the database by one check
while another of the tenant is released stays held until the later
release or the next renewal, which sets it to the checks running; a
callback attempt for a disabled tenant counts as a failed attempt.

## Fifty-fourth review after M14 (BG)

Reviewed in a second checkout next to BF: the night's HA code once more
(the job queue's claim with its slot check, the check slots and rate
counters shared by the gateways, the leader leases and the export lease,
the callback claim, `db copy`), the encryption at rest (per-object keys,
version 1 objects), the measurement ingest and the outbox, the OIDC
client's address guard, the panels' sessions, login limits and content
policies, and the buffer's orphan sweep. The full server suite ran on
PostgreSQL 17 (`INVOCHECK_TEST_PG`, all packages green) and with `-race`
on SQLite.

- **BG1 A read of a tenant's limits had no time limit.** `limits.Guard`
  reads a tenant's limits again every 5 s with `context.Background()`;
  every API request of the tenant and every claim of its jobs waits for
  it. A database that does not answer (a failover, a partition without a
  reset) held them until the connection gave up, minutes on PostgreSQL,
  while every other read of the guard is bounded (2 s for the shared
  counts). The read now waits at most 2 s, and the limits read last stay
  (BF2). Test `TestLimitsReadBounded` (PostgreSQL only, where a table
  lock holds the read up; it times out without the fix).
- `store.DB.PendingJobs` removed: unused since the jobs table became the
  queue (H2).

Reviewed and left as they are: `db copy` makes text that PostgreSQL
refuses valid and checks the counts after its commit, so it must run
with the server stopped, as README says; a tenant's limits set in the
admin panel can be overwritten in another request's cache by a read
that began before the change, for at most 5 s.

## Fifty-fifth review after M14 (BH)

Reviewed the night's newest commits (BG1: the read of a tenant's limits
bounded to 2 s; the scenarios of the second lane) and the server once
more: the tenant isolation of the API keys, the shared API and the
panels' sessions and OIDC flow, the job queue's claim and its slot
check, the expiry and orphan sweeps, the callback guard and deliverer,
the measurement ingest and outbox, the export and deletion of a tenant,
the encryption's escape of plain objects and the request limits. The
full server suite ran with `-race` on SQLite and on PostgreSQL 17
(`INVOCHECK_TEST_PG`), both green, before the changes; the changed
packages again after them.

- **BH1 One tenant could hold every upload slot.** `http.max_uploads`
  (8) large bodies are read at once, for all tenants together. A tenant
  sending large or chunked invoices slowly (each held up to
  `http.read_timeout`) took every slot, and every other tenant's upload,
  API or panel, was answered 503 `busy` meanwhile. A tenant now holds at
  most all but a quarter of the slots (`httpx.UploadShare`: 6 of 8, 1 of
  2; one slot is all of it), so at least one stays for the others.
  Tests `TestLimitUploadsShare` and `TestUploadSlotsShare` (fail
  without the fix).
- **BH2 A job's claim read the tenant's limits inside its
  transaction.** `jobs.Slots.Acquire` is documented as not using the
  database, as it runs inside the claim's transaction; `limits.Guard`'s
  read the tenant's limits there whenever they were older than 5 s. On
  SQLite every writer waits for that transaction while holding a
  connection, and with the pool's 8 connections all waiting the read
  had none: the claim stalled until the read gave up (2 s since BG1,
  before until the writers' busy timeout of 10 s failed them). The
  manager now gets `Guard.Claims()`, whose `Acquire` takes the limits
  read last and reads them again in the background; only a tenant never
  read is read at once. Test `TestClaimSlotsReadInBackground` (fails
  without the fix).

Reviewed and left as they are: the sync checks of a tenant without a
limit of checks at once can fill a worker's slots while other tenants'
checks wait for one (`tenant_limits.concurrent` bounds it; a share per
tenant in the worker would also slow the runners of a single tenant);
`Manager.Submit` counts the queue under the manager's lock, so a slow
database serialises the submissions (it keeps the reservation exact);
in path mode the tenants and the admin panel share the one session
cookie of the host, so a login to one ends the session of another (no
access across tenants: a session is checked against the tenant of the
address).

## Fifty-sixth review after M14 (BI)

Reviewed the night's newest commits (BH1: a tenant's share of the
upload slots; BH2: the limits of a job's claim read in the background)
and the server once more: the callback guard and deliverer's fairness,
the shared queue's claim, the expiry sweep's mark (BE1), the deletion of
a job past a failing buffer (BF3), the outbox's batches and drops, the
sealing of objects, the panels' sessions and CSRF checks, the job API's
tenant scoping and cursor, and the bounds of the bodies read. The full
server suite ran with `-race` on SQLite before the changes (green);
after them the changed packages and those using them (limits, jobs,
app, cmd) with `-race` on SQLite and on PostgreSQL 17
(`INVOCHECK_TEST_PG`), green; `staticcheck` found nothing outside the
tests.

- **BI1 The first claim of a tenant still read its limits inside the
  claim's transaction.** BH2 left one case: a tenant whose limits were
  never read (its first job after a start, a queue restored from the
  last run) was read at once, inside the transaction, with the stall
  BH2 describes (on SQLite the write lock held up to 2 s) and, if the
  pool had no connection left, the platform's defaults cached for the
  tenant in place of its own limits. `ClaimSlots.Acquire` now passes
  such a tenant over for this claim and reads its limits in the
  background; the read wakes the runners (`Guard.OnRelease`, the jobs
  manager's `Wake`), so its job is claimed right after. Test
  `TestClaimSlotsFirstReadInBackground` (fails without the fix).
- README: the note "on a worker, after the workers' secret" of
  `http.max_uploads` was moved back to the sentence it belongs to; a
  worker has no share per tenant. The design's count of the review
  rounds named them only up to AR.

## Fifty-seventh review after M14 (BJ)

Reviewed the night's newest commits (BI1: the first claim of a tenant
passed over while its limits are read in the background; the
scenarios of the second lane) and the server once more: the claim's
slots and their release inside the claim's transaction, the shared
check slots, the panels' upload, sessions, CSRF checks, OIDC flow and
user actions, the admin panel's tenant actions, the shared API key's
tenant, the callback guard and deliverer, the worker protocol and the
gateway's pool, the measurement ingest, outbox and dedup by check id,
the tenant export, the archiving and its undo, and the buffer. The full
server suite ran with `-race` on SQLite before the changes (green), and
the root module's tests; `TestClaimSlots*` ran 20 times with `-race`
(green). After the change panel, app, limits and jobs ran with `-race`
on SQLite and on PostgreSQL 17 (`INVOCHECK_TEST_PG`), green.

- **BJ1 A panel upload whose check could not be recorded stayed
  counted.** The panel checks the upload, then records it as a sync job
  (`jobs.Manager.RecordSync`, the buffer's files and the row) and shows
  the job's page. If the record failed (the buffer or the database out
  of reach), the user got an internal error and no report, but the
  check stayed counted against the tenant's daily quota: a user who
  tried again paid twice for one report. The API, which answers the
  report whatever happens to its record, keeps the count; the panel now
  takes it back from the day it was accepted (`limits.Guard.RefundJob`).
  Test `TestPanelUploadNotRecordedIsRefunded` (fails without the fix).

Reviewed and left as they are: turning a tenant's password login off,
or its OIDC login, keeps the sessions begun with it until their idle or
absolute timeout (sessions do not record how they began; disabling the
users or the tenant ends them); every request of a tenant whose cached
limits are older than 5 s reads them, also several at once (each read
is one indexed row, bounded by 2 s).

## Fifty-eighth review after M14 (BK)

Reviewed the night's newest commits (BJ1: a panel upload whose check
could not be recorded taken back from the quota; BI1 and BH2: the
claims' slots; BH1: the upload slots per tenant; the scenarios of the
second lane) and the server once more: the tenant limits and their
cache, the shared check slots and their renewal, the job claim, runner,
retries and refunds, the API's check and job submission, the panels'
sessions, CSRF checks, login limits, OIDC callback, user actions and
downloads, the admin panel's wrapper, tenant resolution and the paths'
cleaning, API keys and the shared API, the callback guard and
deliverer, the worker protocol and the gateway's remote worker, the
measurement outbox, ingest and dedup by check id, the archives' paths
and downloads, and the buffer's orphan sweep. The full server suite ran
with `-race` on SQLite before the change (green); `staticcheck` found
nothing outside the tests.

- **BK1 Clients in a trusted network shared the proxy's login limits.**
  Behind a proxy in `http.trust_proxy`, `X-Forwarded-For` is read from
  the right, skipping trusted hops, and the first other address is the
  client. If every hop was trusted (an internal installation whose
  `trust_proxy` covers the clients' network too, such as `10.0.0.0/8`),
  the client was the proxy itself: every user behind it shared one
  bucket of the login limit per address (a burst of 20, one more every
  6 s), so a busy morning or one user's failed attempts refused the
  logins of everyone, which D20 set out to avoid. The left-most hop,
  the address the first proxy saw, is the client now; a header that
  ends at a malformed hop still leaves the proxy, as before. Tests: new
  cases in `TestRealClient` and `TestLoginLimitBehindProxy` (fail
  without the fix).

Reviewed and left as they are: a database error while a check is
counted against the daily quota is answered 500 `internal`, not 503
`unavailable` (the tenant and the key were read a moment before; the
503 of AZ1/BA3 is for lookups a client could take as final); the panel
is not under the tenant's limit of API requests a minute (README names
it a limit of the API; panel uploads have the checks at once, the
daily quota and the upload slots).

## Fifty-ninth review after M14 (BL)

Reviewed the night's newest commits (BK1: the client address when every
hop of `X-Forwarded-For` is trusted; the scenarios of the second lane)
and the server once more: the client address and the tenant's host
behind a proxy, the panels' sessions, login, CSRF and OIDC flow, the
admin panel's wrapper, the API's keys, sync check and job submission
with their quota counts and refunds, the job runner, its retries, lease
and claims with the tenants' slots, the upload slots per tenant, the
worker protocol and the gateway's remote worker, the measurement outbox,
the ingest with its dedup by check id and the pruning of events, the
statistics pages and their CSV, the callback guard, the archives'
downloads, recount and reconcile, the data keys, the tenant export and
the backups. The full server suite ran green before the change with
`-race` on SQLite and without it on PostgreSQL 16 (`INVOCHECK_TEST_PG`);
`staticcheck` found nothing outside the tests.

- **BL1 A client in a trusted network chose its own address (BK1).**
  If every hop of `X-Forwarded-For` was trusted, BK1 took the left-most
  hop as the client. Behind a proxy that appends the address it saw (as
  proxies do), every hop left of the right-most one is what the client
  sent itself: a client in a trusted network (`trust_proxy` covering
  `10.0.0.0/8`) sending `X-Forwarded-For: 10.66.0.N` with a new N for
  every attempt was a new client each time, past the login limit per
  address (only the 5 a minute per user held), could spend another
  client's bucket by naming its address, and wrote any address of the
  trusted network into the sessions and the audit log. The client is
  now the right-most hop when no hop is untrusted: the address the
  trusted peer saw connecting, which BK1's case (an office behind one
  proxy) needs, and which no client can choose. Behind two trusted
  proxies in a row such clients share the outer proxy's bucket again
  (README and D20 say so); a trusted hop right of a malformed one is now
  the client too, as the proxy wrote it. Tests: new cases in
  `TestRealClient` and `TestLoginLimitBehindProxy` (fail without the
  fix).

- **BL2 A client chose the host behind a proxy that appends
  `X-Forwarded-Host`.** In subdomain mode the tenant (or the admin panel)
  is the host of the request, from `X-Forwarded-Host` if the peer is a
  trusted proxy; of several values the first was taken. A proxy that
  appends the host it saw to the header the client sent (Apache's
  `mod_proxy` does) leaves the client's own values first: a client of
  `acme.example.com` sending `X-Forwarded-Host: admin.example.com`
  reached the admin panel past a proxy that keeps `admin.example.com`
  to the office's network. The last value, the one the trusted proxy
  wrote, is taken now; a proxy that sets the header, as nginx and Caddy
  do, gives one value and is not changed. Tests: new cases in
  `TestSubdomain` (fail without the fix).

Reviewed and left as they are: a trusted network that holds clients
which reach the server directly lets them set `X-Forwarded-For` and
`X-Forwarded-Host` at will, as any trusted proxy may (README: list the
proxies, not more).

## Sixtieth review after M14 (BM)

Reviewed beside BL (the other lane's round), on what the last rounds had
not looked at: the command line's backup, restore, copy, export and
deletion of the data, the keys commands, the tenant commands, the admin
panel's tenant settings, the panels' OIDC configuration and callback,
the measurement store's ingest and the outbox's batches and pruning, the
buffer, the job queue's claim and the jobs' retries, finish and orphan
sweep, the export slots and the tenant deletion. The full server suite
ran green with `-race` on SQLite before the changes; `staticcheck` found
nothing outside the tests.

- **BM1 A restore took the WAL of another database.** `db restore`
  moved `main.db` aside with its `-wal` and `-shm`, but only if
  `main.db` existed. With `main.db` moved away by hand (or lost) and its
  `-wal` left behind, the backup was put in place beside that WAL, and
  SQLite replayed the other database's pages into it at the first open:
  the restored database was the old one (its integrity check passed),
  not the backup. A `-wal` or `-shm` is moved aside now with or without
  its `main.db`, and the restore says so. Test:
  `TestRestoreMovesAStrayWALAside` (fails without the fix).
- **BM2 A restore lost the changes in the WAL beside the file.** The
  restore checked FILE (integrity, schema version) through SQLite, which
  reads a `FILE-wal` beside it, but then copied the file alone. The
  database a restore keeps as `main.db.before-restore-{time}` takes its
  `-wal` with it, which after a crash holds the latest changes: a
  restore of that file (undoing a restore) put an older state in place,
  or an empty database if nothing had been checkpointed. The restore now
  writes its copy with `VACUUM INTO` from a read-only connection to FILE
  (`store.RestoreCopy`), as the check read it, synced to the disk. Test:
  `TestRestoreReadsTheWALBesideTheFile` (fails without the fix). README:
  `measure.db` and `outbox.db`, restored by putting the file in place,
  need their `-wal` and `-shm` moved aside first.
- **BM3 A tenant's owner wrote to the administrator's terminal.**
  `apikey list` printed the keys' names as they were stored, and a
  tenant's owner names its keys in the panel with any text but a NUL:
  an escape sequence in a name reached the terminal of the administrator
  who listed the tenant's keys (setting its title, clearing the screen,
  on some terminals more), and a tab or a line break forged columns or
  rows of the listing. `apikey list`, `tenant list` and `audit list` now
  show control characters as `?` (the audit log's fields were cleaned
  when written already). Test: `TestListingsShowNoControlCharacters`
  (fails without the fix).

Reviewed and left as they are: the jobs manager counts the queue
(`jobs.queue`, `jobs.tenant_queue`) in the database under its mutex, so
under a slow database the async submissions of one gateway wait for
each other (each count is bounded by 5 s; outside the mutex two
submissions could both take the last place); an API key's name and a
user's address may hold control characters (the panels escape them,
the command line now shows them as `?`); `db backup -db measure` and
`-db outbox` have no restore command (README: move the `-wal` and `-shm`
aside when putting the file in place).

## Sixty-first review after M14 (BN)

Reviewed what the rounds of this night had not looked at again: the
fixes of BL and BM (the client address and host behind a trusted proxy,
the restore's WAL handling, the listings of the command line), the
internal protocol of the workers, the callbacks' dialler and the record
of their attempts, the OIDC flow and the mapping of identities, the
shared entry, the measurement server's ingest and its documents, the
daily quota and its refunds, the upload slots, the panels' downloads,
statistics and CSV, and the tenant export. The full server suite ran
green with `-race` on SQLite before the changes, and the packages with
the most concurrency (jobs, limits, callback, panel, httpx, tenancy,
outbox, proxy, checker) four times in a row.

- **BN1 A browser that left a panel upload was an internal error.** The
  panel checks an upload synchronously; when the browser left during
  the check (the tab closed, the upload given up), the check ended with
  the request's `context canceled`, which the panel answered as an
  internal error: logged at level ERROR and answered 500, so it counted
  among the server's 5xx answers that alerts watch. The API answered
  such a request 499 already. The panel now answers 499
  (`panel.StatusClientClosed`) without an error log; the check stays
  counted against the daily quota, as in the API. Test:
  `TestPanelUploadBrowserLeaves` (fails without the fix). The same held
  for every other page whose work ended with the request (an owner or
  administrator who left an export of a large archive while it was
  written): both panels' internal errors that are the cancellation of a
  request whose client has left are now answered 499 and logged at level
  INFO. Work that goes on without the request's context (a tenant's
  deletion, the record of a check) still fails as an internal error.
  Test:
  `TestExportOfAClientThatLeft` (fails without the fix).
- **BN2 An API client that left was the server's error too.** The
  API answered a sync check whose client left 499, but every other
  handler answered a database query that ended with its request's
  context (a client that hung up while its job was read, listed,
  deleted or stored, or its check admitted) as an internal error: logged
  at level ERROR and answered 500. They now answer 499 cancelled and log
  at level INFO (`api.Options.internal`); an error that is not that
  cancellation is still a 500. The API's description says so. Test:
  `TestClientThatLeftIsNoServerError` (fails without the fix; also on
  PostgreSQL).
- **BN3 A new password could leave the sessions it was to end.** An
  owner's "new password" for a user set the password hash and then, in
  a second write, ended the user's sessions (W2). A database error
  between the two, or the owner's request cancelled between them, left
  the new password set (the owner saw an error, not the password) and
  the user's sessions alive, a stolen one too, which the reset was to
  end. Disabling a user or tenant and unlinking single sign-on did both
  in one transaction already. The password and the end of the sessions
  are now one transaction too (`store.DB.ResetPassword`, keeping only
  the session of an owner's own request); `DeleteUserSessions` and
  `DeleteOtherSessions`, unused since, are removed. Test:
  `TestResetPasswordEndsSessions`; the panel's tests of W2 pass as they
  were.
- **BN4 A login with the old password could undo a new one.** A
  password login whose stored hash was made with older argon2id
  parameters writes the password's hash again with the current ones.
  It read the user, verified the password and then wrote the new hash
  unconditionally: an owner's new password for the user (BN3), set
  between the read and the write, was overwritten with a hash of the
  old password, so the old password (perhaps the stolen one the reset
  was for) worked again for good, and its login went through. The
  upgrade now replaces only the hash it verified
  (`store.DB.UpgradePasswordHash`, in place of `SetPasswordHash`), and
  a login that finds the hash changed meanwhile fails as a wrong
  password. Test: `TestPasswordUpgradeKeepsANewPassword` (fails
  without the fix).
- **BN5 A login could start its session after a new password.** A
  password login that verified the old password just before an owner
  set a new one (which ends the user's sessions, BN3) made its session
  just after, so the old password got one more session past the reset.
  The same held for an OIDC login that read the user just before an
  owner unlinked it from single sign-on (which ends its sessions too).
  `CreateSession` now makes the session only if the user still has the
  password hash and the single sign-on link the login read, else
  `ErrNotFound`, which the tenant's and the admin's login answer as a
  wrong password (an OIDC login as a failed one). Tests:
  `TestSessionNotAfterANewPassword`, `TestSessionNotAfterAnUnlink`.

The full server suite also ran green on a local PostgreSQL 16
(`INVOCHECK_TEST_PG`) after BN1.

Reviewed and left as they are: the API's internal errors for a database
out of reach stay 500 (the session and key lookups answer 503 with
Retry-After, BA2, AZ1; a job's read can be retried as it is); a
successful login resets the user's bucket of the login limit, so a user
logging in gives an attacker of that account a fresh burst (the address
limit still holds); the panels' and the shared entry's login pages take
the client's `Host` for the OIDC redirect URI without
`http.public_url` (the provider accepts only the registered URI).

## Sixty-second review after M14 (BO)

Reviewed in parallel to BN, from the other side: the auth and session
fixes of BN3 to BN5 (the same race of a login and a new password was
found here too and left to BN5), the jobs manager's claims and runs,
the queue's room, the callbacks' policy and dialler, the measurement
server's ingest, documents and statistics, the outbox, the workers'
protocol and the pool, the buffer, the seal's sizes, the retention's
downloads and the tenant export, tenancy, the panels' routes and roles,
the OIDC client, and the API's reads. The full server suite ran green
with `-race` on SQLite and without it on a local PostgreSQL 16
(`INVOCHECK_TEST_PG`) before the changes; jobs, limits, callback,
outbox, proxy, httpx and buffer ran four times in a row with `-race`.

- **BO1 A client that left during a lookup was an outage.** BN1 and
  BN2 answer 499 to a request whose client left while its work ran; the
  lookups in front of that work still answered such a request as the
  server's failure: the tenant's lookup (503 `unavailable`), the API
  key's and, on the shared API, the key prefix's (503), the session of
  both panels (503), the shared entry's lookup of a domain (500, logged
  as an error), the statistics pages of both panels (502, logged as an
  error) and the measurement server's ingest and statistics (500,
  logged as an error). Each of these lookups ends with the request's
  context, so every browser or client that gave up while the database
  or the measurement server was slow counted among the 5xx answers
  that alerts watch, and some were logged as errors. They are answered
  499 now (`httpx.StatusClientClosed`, which the API's and the panels'
  constants name; `httpx.ClientLeft` for the lookups whose only reader
  is the client) and logged at level INFO or not at all; a lookup that
  fails while the client is still there stays 503 or 500 as before.
  Tests: `TestLookupsOfAClientThatLeft` (app),
  `TestStatsOfAClientThatLeft` (panel), `TestHTTPClientThatLeft`
  (measure), all failing without the fix.

- **BO2 A sync check that failed for the server left no word why.**
  `POST /api/v1/check` answers a check that failed for a reason of the
  server (no timeout, no client gone, a worker there) with 500
  `check_failed`, and logged nothing but the request's line: a worker's
  answer the gateway could not read (cut off, not JSON, without a
  report) or refused for the worker's own `http.max_body` (413) reached
  no log on any process, while the panel's upload and a job's check
  log the same errors. The API logs it now at level ERROR with the
  check's id. Test: `TestSyncCheckFailureIsLogged` (fails without the
  fix).

Reviewed and left as they are (besides those of BN): the size of an
archived or buffered file is set as `Content-Length` by the panels
without the API's check for an unknown size, as every provider reports
the size of what it serves; a refresh of a tenant's limits in the
background may put the limits read just before an administrator's
change back into the cache, for at most `CacheFor` (five seconds), as
across gateways; two owners who disable each other at once leave a
tenant without an enabled owner (an administrator adds one).

## Sixty-third review after M14 (BP)

Review of the night's commits since `0bcf3c7` and of the server overall,
with `go test -race ./...` on SQLite and `go test ./...` on a local
PostgreSQL 16 (`INVOCHECK_TEST_PG`), both green after the fixes.

- **BP1 An OIDC login racing an issuer change linked the old issuer's
  subject.** A change of a tenant's issuer or client id removes every
  user's link to an OIDC subject, as the new provider's subject "42"
  may be another person (V3). A login that read the old configuration
  and waited for its token while an owner made that change linked the
  user afterwards to the old issuer's subject without looking again; the
  new issuer's account with the same subject then logged in as that
  user. The link is now made by `store.LinkOIDCSubject`, in one
  transaction that locks the configuration's row on PostgreSQL, only
  while the configuration is still enabled with the issuer and client
  id the login used and the user has no link yet; otherwise the login
  is refused (`oidc.failed`, or `oidc.subject` for a user linked to
  another subject meanwhile) and starts no session. Tests:
  `TestLinkOIDCSubjectUnderItsConfiguration` (store),
  `TestOIDCLoginRacingAnIssuerChangeLinksNobody` (app, fails without
  the fix; the fake provider's `OnToken` makes the change while the
  login waits for its token).

- **BP2 A login at a replaced issuer found the new issuer's link.** The
  same race from the other side: a login at the old issuer that got its
  token after the owner's change, and after a user had linked the new
  issuer's subject of the same value, found that user by the subject
  (or by the address, linked to "this" subject) and started a session
  as that user, as the check of BN5 compares only the subject. The
  subject is now looked up by `store.UserByOIDCLogin`, only while the
  configuration is enabled with the issuer and client id the login
  used, and a user found by the address whose link is this subject is
  refused, as such a link is not of the login's configuration. Tests:
  `TestUserByOIDCLoginUnderItsConfiguration` (store),
  `TestOIDCLoginAtAReplacedIssuerFindsNoLinkOfTheNewOne` (app, fails
  without the fix).

- **BP3 Two first logins of one address at once failed one of them.**
  With auto provisioning, two OIDC logins of a new address at once (two
  tabs, a restored browser session) both found no user and both created
  it; the second creation's conflict was answered 500 and logged as an
  internal error. The same pair, where one linked the subject between
  the other's two lookups, would have been refused by BP2's check of the
  address path. The lookup now looks again, at most twice, when another
  login created or linked the user meanwhile (each happens once), and
  finds that user. Test: `TestOIDCFirstLoginsAtOnce` (app; the fake
  provider holds both logins at its token endpoint until both are
  there; fails without the fix, with a 500, and with only BP2's check,
  with a 403).

Reviewed and left as they are (besides those of BO): sessions opened
through the old issuer outlive a change of issuer or client id (they
were made for the right person at the time; an owner who distrusts the
old provider disables or unlinks the users concerned, which ends their
sessions); an OIDC login under way while an administrator disallows OIDC
for the tenant, or an owner switches auto provisioning off or changes
the allowed groups, still finishes under the settings it read when it
began its callback (seconds, and no identity is confused, unlike BP1);
the warning of an API key's last use that could not be recorded is also
written for a client that left meanwhile.

## Sixty-fourth review after M14 (BQ)

Review of the night's commits since `0bcf3c7` and of the server overall,
with `go test -race ./...` on SQLite (green before the fix), `go test`
of store, panel, auth, app and the server command after it, and the
tests of store, panel and auth on a local PostgreSQL 16
(`INVOCHECK_TEST_PG`).

- **BQ1 A login racing a disable left a session that came back.**
  Disabling a user (`SetUserEnabled`) or a tenant (`SetTenantEnabled`)
  ends the sessions concerned in its transaction, so that none comes
  back when the user or tenant is enabled again. A login that read the
  user (password verified, or OIDC identity found) just before the
  disable still made its session just after it: hidden while the user
  or tenant was disabled, it came back to life when an owner or an
  administrator enabled it again within the idle timeout (12 hours),
  the case the deletion was there for, and the login was recorded as a
  successful one. `store.CreateSession` now makes a session only while
  the user is enabled and, for a tenant's user, the tenant is enabled,
  as it checks the password hash and the single sign-on link since
  BN5; the login is refused as for a changed password. Tests:
  `TestSessionNotForADisabledUser`, `TestSessionNotInADisabledTenant`
  (store, both failing without the fix).

Reviewed and left as they are (besides those of BP): a key the owner
creates, a user added or a callback secret replaced by a request that
passed its session check just before the owner was disabled is still
made (the change was asked for while the session was valid; unlike a
session, it brings back no access that was ended); a delivery attempt
whose job or tenant cannot be read counts as an attempt; the shared
check slots' renewal (`HoldSlots`) may deadlock on PostgreSQL with
another gateway's `TakeSlot` only over a slot row an hour stale, and
PostgreSQL ends one of them, whose check then passes as on any error of
the shared count.

## Sixty-fifth review after M14 (BR)

Review of the night's commits since `0bcf3c7` and of the server overall,
with `go test -race ./...` on SQLite and the store's tests on a local
PostgreSQL 16 (`INVOCHECK_TEST_PG`).

- **BR1 An owner's change raced its own end.** The panel checks an
  owner's session when a request arrives, and the change it asks for is
  written later, with nothing tying the two together. Two owners who
  disabled each other at once both passed the check (a live session,
  not oneself) and were both disabled; so was an owner who disabled
  another while that one set the first one's password, whose new
  password only the disabled owner had seen. Either way the tenant was
  left without an owner who could log in, and only an administrator
  could help. Likewise an owner disabled while its request ran still
  added a user with a password of its choosing, an API key, a callback
  secret it was shown, or single sign-on settings with a provider of its
  own, and so kept a way in. The review BQ had left these last ones as
  they are, reasoning that they bring back no access that was ended; a
  new owner's password, a key or a provider of one's own is exactly
  such access, so this decision is revised. The store's changes on
  behalf of a user (`DisableUserBy`, `ResetPasswordBy`,
  `ClearOIDCSubjectBy`, `CreateUserBy`, `CreateAPIKeyBy`,
  `SetTenantCallbackSecretBy`, `SetOIDCConfigBy`, with a `store.Actor`
  of the request's user and session) lock the rows of the acting and the
  changed user (in the order of their ids on PostgreSQL; SQLite's
  transactions are immediate) and go ahead only while the actor is
  enabled and its session is alive (`ErrActorGone`, answered 403 as
  logged out). Every change that ends a user's sessions writes the
  user's row, so of two such changes of each other one waits for the
  other and then finds its own session ended. The single sign-on
  settings check the actor after writing the configuration's row, the
  lock order of a login's link, so the two cannot deadlock. Tests:
  `TestChangesByAnActorNeedItsSession`,
  `TestChangesByActorsOfEachOtherAtOnce` (fails on PostgreSQL without
  the row locks), `TestCreationsByAnActorNeedItsSession` (store).

Left as they are: an administrator's disable of a tenant is not ordered
against an owner's change in the same way (it locks no user rows); the
tenant is disabled as a whole, and its sessions end with it. The
revocation of a key, a job's deletion, the tenant's settings and an
export by a request that passed its session check just before the
owner was disabled still go ahead: they give the owner no way back in.

Test runs of the review BR: the full server `go test -race -count=1
./...` on SQLite, before the changes and after them, and `go test
-count=1` of store, panel, app and auth on a local PostgreSQL 16, all
green.

## Sixty-sixth review after M14 (BS)

Review of the feature commits since `7c59d66` (batches, e-mail
ingestion, tenant rule profiles, invoice facts and search with the CSV
export, two-factor login), on tenant isolation, security and tests, with
`go test -race ./...` on SQLite and the store on a local PostgreSQL 16.

- **BS1 A pending two-factor login outlived a new password.** A right
  password records a login waiting for the code on the user's row; the
  code then makes a session with the user's password as it is then. An
  owner who set a new password for a user whose password was stolen,
  or disabled and enabled it again, left a login the thief had started
  with the old password pending for its five minutes: with a code (a
  phished one) it still became a session. Setting a password and
  disabling a user now end the pending login in the same statement.
  Tests: `TestChallengeEndsWithPasswordOrDisable` (store),
  `TestPanelPendingLoginEnds` (app).
- **BS2 The code passed a login the tenant no longer allows.** An
  administrator who turned a tenant's password login off while a login
  waited for its code did not stop it: the code step did not look at the
  setting. It now refuses (403) and drops the pending login's cookie.
  Test: `TestPanelPendingLoginEnds`.

Reviewed and left as they are: the batches, the mail account and the
profile pages and APIs read and change only the request's tenant (each
store call is keyed by it); the CSV exports guard every client-written
cell against formulas; expired jobs list and find no invoice facts, and
the sweep clears them; the e-mail ingestion dials only through the
callback address policy. The code step's attempts share the user's login
bucket (5 a minute per process), which bounds guessing a code; an
owner may reset another owner's second factor, as it may set that
owner's password. The file name search lowers with SQL's `LOWER`, which
on SQLite folds ASCII only (the invoice facts are lowered in Go).

Test runs of the review BS: the full server `go test -race -count=1
./...` on SQLite before the changes, store, panel and app with `-race`
after them, and `go test -count=1 ./store` on PostgreSQL 16, all green.

## Sixty-seventh review after M14 (BT)

A second review of the features since `7c59d66` (the review BS covered
the same commits), on what reaches out of the process: the e-mail
ingestion's connections and the tenants' own rules.

- **BT1 The OAuth2 token URL reached any address.** An owner's mailbox
  with OAuth2 and a token URL had the poller fetch that URL with the
  default HTTP client: any address (`https://10.0.0.5/`, a metadata
  service), through a proxy of the environment, following redirects,
  and the answer's body came back in the poll error the owner reads.
  The mail servers themselves were dialled under the callback policy,
  the token URL not. It is now dialled the same way (`mail.allow_private`,
  `mail.allow_networks`), through no proxy, and a redirect is not
  followed. Test: `TestTokenURLUnderPolicy` (mail).
- **BT2 A tenant's own rules could take all memory.** The XSLT engine
  bounds a run's steps, depth, time and output, not its memory, and
  checks the time only every 1024 steps: a function that doubles a
  string forty times takes a few steps per doubling and a terabyte. An
  owner (or an API key) saving such rules ended the gateway with the
  trial run of the save, and every worker that checked one of the
  tenant's invoices (and again with each retry), for every tenant. The library gets
  `RuleLimits.Runner` (compile and run elsewhere) and `RunRules`; the
  server runs every compile and run of a tenant's rules in a child
  process of its own binary (package `rulebox`): no environment but its
  own, a data segment of at most 1 GiB on Linux (the Go runtime ends a
  child beyond it; the run is a failed run of the profile, a fatal
  finding, and a save is refused), killed at the time limit, at most one
  per CPU at once, the time limit counted from the start of the child.
  A child starts in about 10 ms. Tests: `TestProfileRulesRunner`
  (library), `TestRules`, `TestMemoryBomb`, `TestTimeout` (rulebox).

Reviewed and left as they are: the sandbox of the rules holds also for
function references (`doc#1(...)`, `unparsed-text#1`) that its pattern
does not see, since the engine has no file and no network access
(`environment-variable` answers empty); the mail answers' subject and
file names from a sender are encoded, not written raw into headers; the
two-factor pages, the reset by an owner and the mandatory setup keep to
the request's tenant. The tenant's data export still lists the invoice
facts of a job past its expiry until the sweep expires it (minutes); it
is the tenant's own data. Outside Linux a child's memory is bounded only
softly (`debug.SetMemoryLimit`).

## Sixty-eighth review after M14 (BU)

A review of the features after the review BT: callback redelivery (API,
Callbacks page) and the QR code of the two-factor setup.

- **BU1 A failed callback of an expired job stayed on the overview.**
  The overview's note "Callbacks that failed for good: n" counted every
  failed delivery, also those whose job or batch is past its expiry. An
  expired job's row (and with it its delivery) is kept a week
  (`buffer.keep_expired`), so one failed callback left the note for days,
  and the list offered "Deliver again" for it, which only answered 410.
  The note now counts only failed deliveries that can still be made
  again, and the list marks the others expired, without the button
  (`DeliveryItem.Gone`, the condition of the redelivery). Tests:
  `TestRedeliverJob`, `TestRedeliverBatch` (store, also on PostgreSQL),
  `TestPanelCallbacks` (app).

Reviewed and left as they are: a redelivery and the list keep to the
request's tenant (the store's queries carry the tenant, another tenant's
job answers 404); the redelivery rereads the job, the tenant, its secret
and its callback hosts at the attempt, so a URL no longer allowed fails
as before; the expiry sweep cannot take a job whose redelivery is
accepted (it takes only jobs past their expiry, the redelivery only
those before it); a batch's body comes from the database, not from the
buffer. The panel's redelivery does not wake the deliverer, which looks
every second. The QR code holds only what the page shows already (the
otpauth URI), its title is escaped, a URI too long for version 10 shows
no code; the symbols are checked with zbar in the tests.

Test runs of the review BU: store with `-race` on SQLite and the
delivery tests on PostgreSQL 16, panel with `-race`, app with `-race`,
all green.

## Sixty-ninth review after M14 (BV)

A third review of the features since `7c59d66`, on what an e-mail
ingestion meets from outside: other mail systems and the tenant's own
IMAP server.

- **BV1 Bounces were answered.** A mail without `Auto-Submitted`,
  `List-Id` or `Precedence` was answered to its sender, also a delivery
  report (many mail systems set none of them on a bounce). A bounce of
  an answer came back to the mailbox and was answered again, and so on.
  A mail is now automatic also as a report (`multipart/report`), with
  the null return path, from `MAILER-DAEMON` or `postmaster`, or with
  `X-Autoreply` or `X-Autorespond` (`X-Auto-Response-Suppress` only
  keeps the answer from the sender). Test:
  `TestParse` (mail).
- **BV2 The fixed answer address answered everything.** With answers to
  a fixed address, every mail got one: also the server's own answers and
  bounces. An address that forwards to the mailbox (or bounces) made a
  loop without end, one mail per poll. The fixed address now gets no
  answer of an answer (`auto-replied`), a bounce or a mail from the
  answers' own address; it still gets those of automatic mails (an ERP's
  auto-generated invoices), which are not answered to their sender.
  Test: `TestReplyTo` (mail).
- **BV3 A tenant's IMAP server could fill the memory.** The poller asked
  the mail's size first and then fetched the body with `Collect`, which
  holds all the server sends: a server that announced a small mail and
  sent gigabytes took the gateway's memory. The body is now read as it
  arrives and refused beyond `mail.max_message` (the poll ends with an
  error, the connection is closed). Test: `TestFetchBodyBounded` (mail).

Reviewed and left as they are: a mail answered to its sender (`Reply-To`
or `From`, both written by the sender) may go to a forged address, with
the sender's subject; that is what answering the sender means, and the
answers are sent at most once per mail through the tenant's own SMTP
server. The profiles' rules also run in a bounded child process on
remote workers (the same binary). The TOTP step of a code is recorded in
the same statement that ends the pending login, so two requests with
one code make one session.

Test runs of the review BV: mail with `-race`, app with `-race` and the
store on PostgreSQL 16, all green.

## Seventieth review after M14 (BW)

A review of the features since `8d64024`: e-mail notifications, share
links, the Sellers page, mailbox sign-in at the providers and the
forwarding of mailed invoices.

- **BW1 The tokens of share links were logged.** The request log holds
  the path, and a share link's token is part of it: whoever read the log
  had working links, although the store keeps only their hashes. The log
  now cuts a token to its hint (`httpx.LogPath`), and the log check of
  the app tests looks for tokens. Tests: `TestLogPath` (httpx),
  `TestShareTokenPrefixLogged`, `TestLogLeaks` (app).
- **BW2 A failing mailbox was notified again and again.** Its event was
  keyed by a hash of the error text, which changes from poll to poll (a
  client port, the server's words): each change mailed the owners again.
  The mailbox is now one event while it fails. Test: `TestNotify`.
- **BW3 Test mails without bound.** An owner could send any number of
  test mails to up to ten addresses of their choice through the
  platform's SMTP server. Three go at once, then one every ten minutes
  per tenant (429 beyond). Test: `TestPanelNotifySettings` (app).
- **BW4 The overview read the rules of every seller.** For the three
  sellers it shows, the rules of all checks in the buffer were read; they
  are now read for the sellers asked for, by name (up to 100). Test:
  `TestSellers` (store).

Reviewed and left as they are: share links keep to the tenant of the
address (a disabled tenant is not resolved), the token is checked by its
hash, the report is served with the report's CSP; links of a deleted job
or tenant go with it. The sign-in at a provider checks the flow cookie
against tenant, owner and state, and a manual change of the mailbox's
server or token endpoint ends the provider's connection. Forwards are
not forwarded again (they come from the replies' address), carry
`Auto-Submitted` and go to the address the mail was taken with.

Test runs of the review BW: httpx, notify, panel and app with `-race`,
the store on SQLite and PostgreSQL 16, all green.

## Seventy-first review after M14 (BX)

A review of the repeated invoices (the commits after the review BW:
`repeat_of`, the filters, the forward of the e-mail ingestion leaving
repeats out), and a second look at the mailbox sign-in.

- **BX1 The forward dropped invoices that never went out, or that
  differed.** In the mode "valid invoices" an invoice was left out when
  the mailbox had once received a valid invoice with the same counting
  key (seller identifier and number). That key says nothing of the
  content, nor of a forward: a correction sent under the same number,
  an invoice received while forwarding was off or its forward failed,
  never reached accounts payable; and a forgery with a supplier's
  identifier and next number, mailed first, kept the genuine invoice
  from coming after it (the duplicate with another IBAN, a warning sign,
  was hidden). A forward now records the SHA-256 of each file it sent
  (`jobs.forwarded_hash`, migration 0030), and only the same file is
  left out (also a second attachment of the same mail); a repeat with
  other content goes, marked as a repeat. Tests: `TestForwardedBefore`
  (store, also on PostgreSQL), `TestForwardOnlyWhatWentOut` (mail).
- **BX2 Signing in at a provider bypassed the forward's checks.**
  Connecting another mailbox kept the sender address of the one set up
  before, which the provider's SMTP server refuses (answers and forwards
  failed); and a forward to the connected mailbox's own address, which
  the form refuses, was kept. The old sender address now goes when the
  mailbox changes, and such a forward is turned off (noted in the audit
  log). Test: `TestMailOAuthOtherMailbox` (app).

Reviewed and left as they are: `repeat_of`, `same_as` and the repeat
filters keep to the tenant (the counting key is a per-tenant hash, and
every subquery carries the tenant); the forwarded hashes outlive a
check's expiry with its row (a week), a deleted check forgets its
forward. The pending forwards are taken oldest first, 100 per poll: a
tenant with many mails still being checked delays the others' forwards
until its checks end (as with the answers). The submission links
(pushed during the review) were read too: a token opens only its
tenant's link, by its hash, and is cut to its hint in the log; an upload
takes an upload slot, the tenant's admission and daily quota, at most
30 and then one a minute per link and 60 requests then one a second per
address; the body is bounded by `http.max_body`. A link's holder can
still keep up to 30 slow uploads at once in the tenant's share of the
upload slots; the link is given to a known supplier and can be deleted.

Test runs of the review BX: store, mail, app, panel and api with
`-race`, the store on PostgreSQL 16, all green.

## Seventy-second review after M14 (BY)

A review of the submission links and the filter of the checks by
origin (`fe7eb80` to `957e9b2`), the commits after the review BX.

- **BY1 A restore brought back deleted share and submission links.** A
  link is deleted, not marked, so the restore's restrictions (revoked
  keys, disabled users and tenants) had nothing to keep: a submission
  link deleted because it leaked took uploads into the tenant's checks
  and quota again, a share link deleted because it went to the wrong
  person showed the report again. `ReadRestrictions` now reads the token
  hashes of both tables of the replaced database, and `KeepLinks`
  deletes those of the restored database it lacks (a table the replaced
  database lacks is left alone); `db restore` reports how many. Tests:
  `TestKeepLinks` (store), `TestBackupRestoreExportDelete` (CLI).
- **BY2 The audit log named a deleted submission link by its id.** Its
  creation is recorded under the link's name (the id only in the
  detail), so a filter by the supplier's name found the creation but not
  the deletion, and the id meant nothing once the link was gone.
  `DeleteSubmitLink` returns the name (`RETURNING`), the deletion's
  target. Tests: `TestSubmitLinks` (store, app).

Reviewed and left as they are: a token opens only a live link of the
tenant in the path, by its hash, also on PostgreSQL; the links pages
are for owners, the public page has no navigation and sends
`no-referrer`; the uploader's share link expires with the check and is
listed on the check's page (deleting the submission link leaves the
shares of its uploads, the reports of the uploader's own invoices); the
filter by origin takes only `direct`, `mail` and `link` in the API (400
otherwise) and the panel (ignored otherwise). A disabled tenant's links
answer 404 (the directory resolves only enabled tenants). Two checks of
one invoice in the same second are ordered by their random ids, so the
later one can be named the first; `TestSubmitLinks` (app) failed on
that now and then and checks the rows instead of every link.

Test runs of the review BY: store, panel, app and the CLI with `-race`,
the store on PostgreSQL 16, all green.

## Seventy-third review after M14 (BZ)

A review of the report mails, the submission links by the API and the
submission link in a report mail (`588dfe8` to `c00fb7a`), the commits
after the review BY.

- **BZ1 Deleting a job lifted the day's bound of report mails.** The
  bound of 50 mails a tenant in 24 hours counted `report_mails`, whose
  rows go with their job: a member mailed 50 reports, deleted the
  checks and mailed 50 more, to any address with a message of their
  own, by the platform's SMTP server. The bound counts
  `report_mail_sends` now (tenant and time, no address; migration 0034,
  filled from `report_mails`), which `AddReportMail` keeps for a day.
  Test: `TestReportMails` (store, also on PostgreSQL).
- **BZ2 A job not done yet with `submit_link` was 409 `no_html`.** The
  API's mail answered a queued or running job as if it had no HTML
  report, without `Retry-After`. A job that cannot be mailed now gets
  no link and `MailReport` answers (409 `not_done`). Test:
  `TestReportMailSubmitLink` (app), which also no longer depends on the
  order of two links made in the same second.

Reviewed and left as they are: the mail's headers are built by
go-message from validated addresses and one-line names and subject;
the attachment's name is cut to ASCII; the seller's address from the
invoice is only proposed, the user sends; only owners (or API keys) add
a submission link, which is deleted when the mail fails; the links
API works only on the key's tenant (404 for another's id) and its
links are kept deleted by a restore like the panel's (BY1).

Test runs of the review BZ: store, api, panel and app with `-race`, the
store on PostgreSQL 16, all green.

## Seventy-fourth review after M14 (CA)

A second review of the report mails and the submission links by the
API, made beside BZ, and the first of the forwarding of submissions
(`588dfe8` to `300de03`).

- **CA1 The bounds of report mails did not hold on PostgreSQL.**
  `AddReportMail` counts the tenant's and the job's mails and inserts in
  one transaction, which under READ COMMITTED lets mails at once all see
  the same count: 32 mails at once of one job recorded up to 32, not 10,
  so the bound on mails from the platform's SMTP server to addresses a
  tenant chooses could be passed by parallel API calls. The transaction
  now locks the tenant's row first (as `TakeSlot`). Test:
  `TestReportMailsConcurrent` (store; failed on PostgreSQL before).
- **CA2 A disabled tenant's forwards were still sent.** The sweep read
  the tenant without looking at `enabled`, so a tenant disabled for
  abuse kept mailing its pending forwards by the platform's SMTP server.
  They now fail for good without a mail ("the tenant is disabled").
  Test: `TestSubmitForwardDisabledTenant` (app; failed before).
- **CA3 Pending forwards kept the old address.** A forward that failed
  once was retried for up to about 5 hours to the address recorded at
  the upload, also after the owner corrected a mistyped address or
  turned forwarding off. `SetSubmitLinkForward` now readdresses the
  link's pending forwards or, with no address, skips them; a failure
  recorded after that leaves a skipped forward skipped. Tests:
  `TestSubmitForwards` (store), `TestSubmitForwardCleared` (app).

Reviewed and left as they are: every new route and store call is
scoped by the tenant (`getJob`, the store's `tenant_id` conditions, the
other tenant's 404 for mails, links and patches); forward and report
addresses are one plain address (no header injection), the subject and
text single-lined, the attachment's name cut to a printable last path
element; the link made with a report mail is deleted when the mail is
not sent; the panel's mail form adds a link only for an owner. A
forward's `Reply-To` is the seller's address from the uploaded invoice,
said in the mail's text. Not bounded per day: forwards, which go to the
tenant's own address at most one a minute per link plus a burst and
within the check quota, like the e-mail ingestion's forwards. A restore
can bring back a forward as pending that was sent after the backup
(rare; accepted, like the e-mail ingestion's forwards).

Test runs of the review CA: store, panel, app, api and notify with
`-race`; store, app and panel on PostgreSQL 16, all green.

## Seventy-fifth review after M14 (CB)

A review of the weekly summary (`aa39fc6` to `a61be2a`) and the
automatic report mails (`8f24635` to `af03501`).

- **CB1 A mail without the report said it was attached.** An automatic
  mail of a check made with `html=0` (the API's default) has no
  attachment, but its text read "The full report is attached
  (report-....html)". `notify.ReportOf` now writes that line only when
  the report is attached. Tests: `TestReportOf` (notify),
  `TestAutoMail` (app; both failed before).
- **CB2 Automatic mails looked like a person's.** The automatic report
  mails and the forwards of submission links had no `Auto-Submitted`,
  so a supplier's absence notice or ticket robot answered each one (to
  the tenant's `Reply-To` or the platform's address), and a robot that
  answers could start a loop. They now carry `Auto-Submitted:
  auto-generated` (RFC 3834, as the e-mail ingestion's forwards);
  report mails a user sends do not. Tests: `TestReportAutoSubmitted`
  (notify), `TestAutoMail` (app).
- **CB3 A shutdown during the sweep lost automatic mails.** The sweep
  recorded the outcome of the cancelled attempt: a report read under a
  cancelled context became `unreadable` for good, a mail cut on its last
  attempt `failed`. A sweep stopped while mailing now hands the check
  back (a sent one stays sent). Test: `TestAutoMail` (app; failed
  before).

Reviewed and left as they are: the weekly tallies, `GET /summary`,
`/auto-mail` and the due checks are scoped by the tenant; the summary's
seller names are single-lined and bounded, rule names cleaned when
stored; the digest skips disabled tenants and a tenant with
notifications off; the automatic mails skip disabled tenants, use the
same bounds as a user's and only an owner (or an API key) turns them
on. Accepted: a process killed (not stopped) between the claim and the
outcome leaves the check `pending` (being sent) and unmailed; the
tallies keep sellers' names eight weeks after the jobs left the buffer
(as documented in migration 0035); `GET /summary` takes its default
week from the wall clock.

## Seventy-sixth review after M14 (CC)

A review of the seller contacts (`a576758` to `0938577`), with the
submission links and report mails they build on.

- **CC1 The tenant export left out the new tenant data.** The export
  (GDPR, art. 15 and 20) said it held everything the server keeps of a
  tenant, but had none of its report mails (suppliers' addresses), its
  submission links (with their forward addresses) or its seller
  contacts. It now writes `report_mails.json` (a page at a time,
  `store.ReportMailsAfter`), `submit_links.json` (no tokens or hashes)
  and `seller_contacts.json`; another tenant's rows stay out. Tests:
  `TestExportAndDeleteTenant` (retention; failed before),
  `TestReportMailsAfter` (store).
- **CC2 Ids PostgreSQL cannot hold were internal errors.** `DELETE
  /seller-contacts/%00`, `/submit-links/%FF` (DELETE, PATCH), the
  panel's delete of a contact or link and the forward of a link, and
  the delete of a share link sent the path's id to PostgreSQL, which
  refused the query (500, logged as an error). The store now answers
  such an id as not found, as it does for job ids. Test:
  `TestIDsPostgreSQLCannotHold` (store, on PostgreSQL; failed before).

Reviewed and left as they are: every contact route and query is scoped
by the tenant (the isolation test covers them); a contact's name is
compared as the jobs' facts are cleaned (spaces collapsed, at most 200
bytes), its address checked as one plain address; the panel's forms
carry the CSRF token and escape the name in links. Members may set
contacts, as they may mail any check's report; whether automatic mails
are sent at all stays the owners'. `PUT /seller-contacts` replaces the
contact, so an absent `auto_mail` turns the automatic mails back on
(documented). Accepted: a restore brings back a contact deleted after
the backup.

Test runs of the review CC: store, retention, api, panel and app with
`-race`; store and retention on PostgreSQL 16, all green.

## Seventy-seventh review after M14 (CD)

A review of the features since the review CC (`2963234` to `d85f3ad`):
the test delivery of callbacks, handled checks and their marking by a
corrected invoice, the CSV import and export of seller contacts, and
the history of callback deliveries.

- **CD1 The automatic report mails mailed checks marked as handled.**
  The sweep mailed every invalid check not mailed yet, also one a user
  had marked as handled or a later valid check of the same invoice had
  marked (the supplier already sent it corrected): the supplier got a
  report of an invoice settled. With the day's bound of report mails a
  check can wait for the sweep for hours. `AutoMailDue` and
  `ClaimAutoMail` now leave out checks marked as handled; opened again
  (within the sweep's day) a check is due again. Test: `TestAutoMail`
  (store; failed before). The isolation walk now also asserts that
  beta's requests leave acme's job open (`TestTenantIsolation`).

Reviewed and left as they are: the new routes (`PUT`/`DELETE
/jobs/{id}/handled`, `GET /jobs/{id}/callback`, `GET
/batches/{id}/callback`, `POST /callbacks/test`, `POST
/seller-contacts/import`) and their store queries are scoped by the
tenant, the panel's forms (the import's multipart one too) carry the
CSRF token; the test delivery passes the same URL policy, tenant hosts
and dialler as a job's, is bounded per tenant (shared on PostgreSQL)
and signs a body the server chose, so it is no signing oracle; the
receiver's reason phrase is cleaned where it is stored (`field`, an
earlier review), escaped in the panel and the JSON; the handled note is
bounded and `csvSafe` in the CSV; the contacts' CSV is bounded (1 MiB,
2,000 rows) and imported all or none, the export formula-safe and read
back as it was; the attempts' history is bounded to 50 per delivery and
deleted with it. Accepted: anyone who can send the tenant an invoice
(its mailbox, a submission link) can mark an open invalid check of the
same seller identifier and invoice number as handled with a valid one;
the mark names and links the correcting check, a user can open it
again, and owners can turn the marking off. The API's test delivery and
redelivery are not audited (the panel's are), as before.

## Seventy-eighth review after M14 (DA)

A review of the features since the review CD (`01632e6` to `6d79db0`):
assigned checks; of the user responsible for a seller (`c1c4099`, pushed
meanwhile) only its store queries. The new scenarios of the same span are tests, not
features.

- **DA1 Assigning a check to the same user again mailed it again.** A
  `PUT /jobs/{id}/assignee` repeated by an ERP (PUT is idempotent, a
  retry is normal) or a second click in the panel sent the assignee a
  new mail each time. `MailAssignee` now mails only when the check was
  not assigned to that user before. Test: `TestAssigneeMail` (app;
  failed before).
- **DA2 The assignee's address was read without the tenant.** The
  job's query, and the seller contact's (the user responsible for a
  seller, `c1c4099`), looked the user up by id alone; no path writes
  another tenant's user, but the address now comes only from a user of
  the same tenant (hardening). Test: `TestAssignJob` (store). The
  isolation walk now asserts that beta's requests leave acme's
  assignee as it was (`TestTenantIsolation`).

Reviewed and left as they are: both routes read the job of the tenant
first (another tenant's is 404 whatever the body), the store assigns
only an enabled user of the job's tenant, checked again in the update;
the filter's user is looked up within the tenant, `me` is the session's
user; the panel's forms carry the CSRF token, the address is escaped
in the list, the page and `csvSafe` in the CSV; the mail's subject and
lines are single lines, the export names the assignee. Accepted: an
API key learns whether an address is an enabled user of its tenant
(400 `no_such_user`); the assignee's address is in the job's JSON for
the same keys anyway.

## Seventy-ninth review after M14 (CE)

A review of the responsible user of a seller (`c1c4099` to `e75d4be`,
with seller contacts kept without the platform's SMTP server); the
assigned checks were the review DA.

- **CE1 Saving a seller contact dropped a responsible user disabled
  since.** The form's select listed only enabled users, so the browser
  posted "nobody" and the contact lost its user, though the design keeps
  a disabled user named (it gets no checks until enabled again). The
  form now offers such a user, selected and marked as disabled; the
  store keeps the same user named again. Test:
  `TestSellerAssigneeDisabledForm` (app; failed before).
- **CE2 The tenant's data export left out the responsible user of its
  seller contacts.** `seller_contacts.json` now has `assignee`. Test:
  `TestExportAndDeleteTenant`.

Reviewed and left as they are: the automatic assignment joins the user
on the contact's tenant and its enabled flag, in the transaction that
ends the check, and assigns only a check that is nobody's; `PUT
/seller-contacts` and the CSV import look the user up within the
tenant (another tenant's is 400 `no_such_user`, the import all or
none), absent keeps it; the address is escaped on the pages and
`csvSafe` in the export, which the import reads back; without SMTP the
panel keeps the hidden mail fields as they were, and the API's routes
and the audit no longer depend on the report mails' store.

## Eightieth review after M14 (CF)

A review of the history of a check (`a09a13a`), the bulk changes of
checks (`b926147` to `5197a62`) and the reminder of open checks
(`fadc5d0`).

- **CF1 A bulk "handle" replaced the mark of checks handled already.**
  Ticking all the checks of a seller, or `all=1` on a filter with
  handled ones, overwrote who handled each, when, its note and the mark
  of a correcting check (`corrected_by`), and audited it as handled
  again. A check handled already is now `unchanged` and keeps its mark;
  the note is checked once before the first check, so a bad note is
  refused also when all are handled (`store.ValidHandledNote`). Test:
  `TestBulkKeepsMarks` (app; failed before).
- **CF2 Assigning a check to the user it had replaced who assigned it
  and when.** The bulk change answered `unchanged` and audited nothing,
  but the store set the new actor and time: a seller contact's
  assignment vanished from the check's history, and the reminder's
  "since" moved. `AssignJob` now keeps who and when for the same user
  (also for the single `PUT`, whose audit event still records the
  call). Tests: `TestAssignJob` (store), `TestBulkKeepsMarks`.

- **CF3 Redeliveries by the API were not in the audit log**, only the
  panel's, so a job's history missed them. `POST /jobs/{id}/callback`
  and `/batches/{id}/callback` now record `callback.redeliver` with the
  key as actor. Test: `TestCallbackRedeliver` (app; failed before).

Reviewed and left as they are: the history reads the audit log by
tenant and target (the new index), hides a platform administrator's
address and every IP, escapes all its text on the page; bulk changes
read each check by `Jobs.Get` of the tenant (another tenant's id is
`not_found`), audit each change and mail an assignee once; the panel's
`all=1` lists with the page's own filter (`assignee=me` resolved to the
user); the reminder lists only enabled users of an enabled tenant who
turned it on themselves, their own unhandled checks of the tenant, once
a weekday by its notice key.

## Eighty-first review after M14 (CG)

A review of the reminder of checks assigned to nobody (`d880aa1`),
bulk delete (`0547f36`), comments on checks (`700ec68`) and the
hand-over of a user's work (`6654cc6`).

- **CG1 A comment mailed a disabled assignee.** A disabled user keeps
  its checks until handed over, so every comment on them went by mail
  to someone who may have left the company, with the comment and the
  invoice's facts. `api.MailCommented` now reads the assignee and mails
  only an enabled one (panel and API). Test: `TestCommentsApp` (app;
  failed before).

Reviewed and left as they are: comments are read and added only by the
check's tenant (another tenant's key gets `not_found`), not on shared
pages, deleted with the check (`ON DELETE CASCADE`), escaped on the
page, quoted line by line in the mail; bulk delete needs the ticked
confirmation in the panel, goes through `Jobs.Delete` of the tenant and
is audited per check; the hand-over is for owners only, takes only an
enabled user of the tenant other than the user itself, and mails only
the checks still in the buffer (an expired check is handed over but
left out of the mail; `TestPanelHandOver` now covers it); the reminder
of checks assigned to nobody lists only the tenant's open invalid
checks still in the buffer.

## Eighty-second review after M14 (CH)

A review of the commits since the eighty-first review (the scenarios
`85a7562`, the test `b5c6f67`) and a second look at the reminder of
checks assigned to nobody (`d880aa1`), comments and the hand-over.

- **CH1 Rejected checks were nobody's work.** The reminder of checks
  assigned to nobody and the panel's work list "Open invalid checks"
  took only the verdict invalid, on the reading that a rejected check
  is an invoice that could not be read. A rejected invoice conforms to
  EN 16931 but breaks the CIUS it declares (such as XRechnung), so
  rejecting it is recommended: it is work as much as an invalid one,
  and the seller contacts already assign both. A rejected check with
  no responsible user lay unnoticed. The job filter has the verdict
  `problem` (invalid or reject; panel, CSV and API), the panel's work
  lists and the reminder's link use it, and `OpenUnassigned` lists both.
  Tests: `TestOpenUnassigned` (store; failed before),
  `TestHandledByCorrection` (app), `TestReminder*` (notify).

Reviewed and left as they are: the new scenarios check exact rule ids
per syntax; a hand-over does not re-check that the acting owner is still
enabled in its transaction (unlike a disable, BR1): the owner was
authorised for the request, and the work only moves between the
tenant's users.

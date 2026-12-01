# Nachtbericht: Branch `claude/fervent-goodall-7iuywc`

Stand: 4. November 2026. Umfang: alle Commits seit `ea75519` ("EN 16931
with the validation artefacts of CEN"), 241 Commits, rund 645 geänderte
Dateien (davon gut 70 % neue Testszenarien unter `tests/scenarios/`).

## Was auf dem Branch passiert ist

- **Server `invocheck-server`** (eigenes Go-Modul `server/`), gebaut nach
  [server-design.md](server-design.md) in den Meilensteinen M1 bis M14:
  synchrone Prüfung und asynchrone Jobs (Polling und signierte Callbacks),
  Mandanten mit Benutzern, API-Schlüsseln und OIDC, Mandanten- und
  Admin-Panel (deutsch/englisch), Shared Mode, Gateway mit Workern,
  Messdaten über eine dauerhafte Outbox an einen Measurement-Server,
  Retention mit den Providern fs, SFTP und S3, Härtung und Release-Builds.
- **Zwölf Review-Runden nach M14** (in Abschnitt 5 des Designs jeweils mit
  Befunden): u. a. SSRF-Schutz der Callbacks (0.0.0.0/::, IPv6-Zonen,
  IPv4-mapped, Allow-/Deny-Netze), Failover bei abgebrochenen Antworten
  der Worker, ein Check mit Job-ID zählt in der Statistik nur einmal,
  Retention-Sweeper bei ausgefallenem Provider, Recount-Lock, abgelaufene
  Archive werden nicht mehr ausgeliefert, CSV-Export gegen
  Formel-Injection, Sitzungen enden nach eigenem Passwortwechsel,
  `buffer.max_ttl` begrenzt auch früher gewählte TTLs (N3, L1 bis L3).
- **Bibliothek:** Eingabegrenzen gegen bösartiges XML (DTD und
  `<!ATTLIST` abgelehnt, Grenzen für Knoten, Attribute,
  Verschachtelungstiefe und Namespace-Deklarationen), Stylesheets und
  Validierungen brechen bei abgelaufenem Kontext ab, go-xslt v0.4.1,
  eine Mapping-Korrektur (Konto ohne IBAN in CII).
- **Testszenarien:** 47 Szenarien unter `tests/scenarios/` (u. a.
  XRechnung, ZUGFeRD BASIC, Gutschriften, Reverse Charge, Split Payment,
  Österreich, Belgien, Niederlande, Schweiz, Pfund), jeweils in CII und UBL.
- **Konfiguration/Deploy:** Dockerfile (scratch, non-root), systemd-Unit,
  `deploy/docker-compose.yml` mit Gateway, zwei Workern, Measurement,
  MinIO und SFTP; Speichergrenzen und `http.max_uploads` aufeinander
  abgestimmt.

Die zweite Arbeitsspur (Worktree `invocheck-laneb`) hatte keine offenen
Änderungen und keine eigenen Commits über den Remote-Stand hinaus; es
musste nichts verworfen werden. Der Worktree wurde entfernt.

## Stand der Meilensteine (docs/server-design.md)

| Meilenstein | Inhalt | Stand |
|---|---|---|
| M1 | Server-Gerüst, synchrone API, Dockerfile, systemd | erledigt |
| M2 | SQLite, Mandanten, Benutzer, API-Schlüssel, CLI | erledigt |
| M3 | Asynchrone Jobs mit Polling, Puffer, Ablauf | erledigt |
| M4 | Callbacks mit HMAC, Backoff, SSRF-Schutz | erledigt |
| M5 | Panel-Grundlage und Mandanten-Panel | erledigt |
| M6 | Admin-Panel | erledigt |
| M7 | OIDC je Mandant | erledigt |
| M8 | Shared Mode | erledigt |
| M9 | Messdaten-Store und Statistik | erledigt |
| M10 | Worker und Gateway-Proxy | erledigt |
| M11 | Dauerhafte Outbox, Batches an Measurement | erledigt |
| M12 | Retention mit fs-Provider | erledigt |
| M13 | SFTP- und S3-Provider, Compose mit MinIO/SFTP | erledigt |
| M14 | Härtung und Release | erledigt |
| Reviews | zwölf Runden nach M14 | Befunde behoben oder begründet belassen |

## Server lokal starten

```bash
cd server
go run ./cmd/invocheck-server -config ../deploy/server.example.yaml
# Admin und ersten Mandanten anlegen (in einem zweiten Terminal):
go run ./cmd/invocheck-server -config ../deploy/server.example.yaml admin create-admin root@example.com
go run ./cmd/invocheck-server -config ../deploy/server.example.yaml tenant create acme
go run ./cmd/invocheck-server -config ../deploy/server.example.yaml apikey create acme
# Prüfen:
curl -H "Authorization: Bearer <key>" -H "Content-Type: application/xml" \
  --data-binary @rechnung.xml http://localhost:8080/acme/api/v1/check
```

Tests: `go test ./...` im Wurzelverzeichnis und in `server/`
(`go test -race ./...` in `server/` für die Nebenläufigkeit).

## Mit Docker Compose

```bash
export MEASUREMENT_SECRET=$(openssl rand -hex 24)
export WORKERS_SECRET=$(openssl rand -hex 24)
docker compose -f deploy/docker-compose.yml up -d --build
docker compose -f deploy/docker-compose.yml exec server /invocheck-server admin create-admin root@example.com
```

Das startet Gateway (`server`, Port 8080, einziger veröffentlichter
Port), zwei Worker, den Measurement-Server, MinIO mit Bucket `invocheck`
und einen SFTP-Server. Die Zugangsdaten in `deploy/example-secrets/` sind
öffentliche Beispiele und müssen vor ernsthaftem Einsatz ersetzt werden
(siehe README dort).

## Bekannte Lücken

- Nur eine Hauptinstanz (Gateway/All-in-one): Datenbank, Warteschlange
  und Rate-Limits liegen in einem Prozess; kein zweites Gateway hinter
  einem Load Balancer.
- Ohne gesunden Worker scheitern asynchrone Jobs nach
  `jobs.no_worker_wait` (10 Minuten).
- Mandanten teilen sich Prüfslots, Warteschlange und Callback-Slots; keine
  Gewichtung je Mandant.
- Messdaten sind best effort (Batches über `measurement.max_age` oder
  `max_events` werden verworfen) und nicht für die Abrechnung gedacht.
- Manche CEN-Regeln sind quadratisch in der Zahl wiederholter Elemente;
  Zeitlimits begrenzen das, große Rechnungen bleiben langsam (4000 Zeilen
  etwa 6 s, mit go-xslt 0.4.3 etwa 5 s).
- Retention ohne Replikation und ohne eigene Verschlüsselung at rest.
- Der S3-Konformitätstest läuft nur mit `INVOCHECK_TEST_S3_ENDPOINT`
  (MinIO aus der Compose-Datei); die Compose-Umgebung selbst wurde in
  dieser Umgebung nicht mit Docker gestartet.
- BR-49 in CII folgt CEN 1:1 (CEN-Issue #539), siehe
  [deviations.md](deviations.md).

## Empfohlene nächste Schritte

1. Compose-Setup einmal real hochfahren und einen End-to-End-Durchlauf
   machen (Upload, Job mit Callback, Retention nach MinIO und SFTP,
   Statistik im Admin-Panel); den S3-Test dabei gegen MinIO laufen lassen.
2. Release-Workflow (`release.yml`) mit einem Test-Tag auslösen und die
   Images für amd64/arm64 sowie `govulncheck` prüfen.
3. Gewichtung oder Fairness je Mandant in der Warteschlange, falls
   mehrere große Mandanten erwartet werden.
4. Hochverfügbarkeit des Gateways (gemeinsame Datenbank, verteilte
   Warteschlange) nur bei Bedarf angehen; heute bewusst ausgeschlossen.
5. Alarmregeln und ein Dashboard auf den Prometheus-Metriken (`metrics.listen`) einrichten.

## Zweite Nacht

Stand: 25. November 2026, 04:30 UTC. Umfang: 244 Commits seit `f072bc9`
(etwa 19:20 bis 04:30 UTC). Gegen 22:40 UTC wurde der Container neu
gestartet; die Arbeit lief danach auf demselben Branch weiter, ab etwa
00:00 UTC in zwei Spuren (zweite Spur im Worktree `invocheck-laneb`,
Branch `laneb`). Die zweite Spur war bei der Zusammenführung vollständig
gepusht und ohne offene Änderungen; es musste nichts verworfen werden.
Worktree und lokaler Branch `laneb` wurden entfernt. Es liefen keine
Compose-Stacks aus `deploy/` mehr.

### Was dazugekommen ist

- **Bibliothek:** ZUGFeRD/Factur-X als PDF: Paket `pdfattach` liest
  eingebettete Dateien und XMP mit Grenzen gegen bösartige PDFs (kaputte
  Xref-Offsets werden per Scan repariert), die Prüfung nimmt das
  eingebettete XML, Warnung wenn das XMP kein PDF/A-3 erklärt; CLI, App,
  API und Panel nehmen PDFs an; `tools/pdfgen` erzeugt Test-PDFs.
  go-xslt v0.4.3 in allen drei Modulen; Mapping: jeder Gutschrift-Code
  von CEN wird zur UBL-CreditNote.
- **Server, Betrieb:** Prometheus-Metriken auf `metrics.listen`;
  faire Warteschlange zwischen Mandanten (Round Robin, Prüfslots je
  Mandant) und Mandantenlimits (Anfragen/Minute, Uploadgröße,
  Tagesquote, gleichzeitige Prüfungen, 429 mit Retry-After,
  Standardwerte über `tenant_limits`); OpenAPI-3.1-Beschreibung unter
  `/openapi.yaml`, API-Referenz im Panel, Client-Leitfaden mit
  Beispielen (curl, Go, Python, Node.js); Statistikseiten mit
  SVG-Diagrammen und CSV in beiden Panels, Job-Filter; Socket-Activation
  durch systemd; .deb/.rpm-Pakete (reproduzierbar) mit Smoke-Test unter
  systemd in der CI; `invocheck-server loadtest`; `jobs.workers` und
  `workers.slots` richten sich nach den CPUs (2 bis 4).
- **Daten und Compliance:** Audit-Log (Logins, Benutzer, Schlüssel,
  Mandanten, OIDC, Retention, CLI), Online-Backup der Datenbanken
  (`VACUUM INTO`) und Restore, Export aller Daten eines Mandanten als
  ZIP (Admin- und Mandanten-Panel, CLI), Löschen eines Mandanten mit
  Archiv und Puffer, Reconcile verwaister Archive.
- **Reviews:** Runden C bis AR (zusammengefasst in
  `docs/server-design.md`, Verlauf in `docs/server-history.md`). Schwerpunkte:
  Restore lässt seither widerrufene Schlüssel, deaktivierte/gelöschte
  Benutzer und Mandanten sowie entfernte oder ersetzte SSO-Verknüpfungen
  so, wie sie sind; Reconcile und Mandantenlöschung löschen nichts, was
  unter einem zweiten Namen desselben Speicherorts liegt (fs/SFTP/S3,
  verschachtelte Orte, Puffer, Datenbank); temporäre Dateien
  abgebrochener Schreibvorgänge werden aufgeräumt; Konfigurationsprüfung
  von `trust_proxy`, Callback-Netzen, `tenancy.base_domain`,
  `measurement.url`, `workers.remote` und `http.public_url`; Panics in
  Prüfungen werden zu Fehlern statt Slot-Lecks.
- **Testszenarien:** von 49 auf 117 Verzeichnisse unter
  `tests/scenarios/`, u. a. Margenbesteuerung, IGIC/IPSI (Kanaren,
  Melilla), Fremdwährung mit MwSt in Landeswährung (DKK, HUF, BGN, RON,
  JPY, USD), Schweiz mit Rappenrundung, Abschlags- und Schlussrechnungen,
  Factoring, SEPA-Lastschrift, Leergut, negative Mengen, ZUGFeRD BASIC,
  XRechnung-Varianten sowie Wiederholungen für die Duplikaterkennung.

### Was verifiziert wurde

- Bei jedem Commit: `gofmt`, `go vet`, `go test` der berührten Module,
  `go test -race` für geänderte Serverpakete. Zum Abschluss in Wurzel
  und `server/`: `go build ./...` und `go vet ./...` grün, Arbeitsbaum
  sauber, alles gepusht.
- **Docker:** Der Compose-Stack lief in dieser Nacht real (Images
  `invocheck-server` gegen 22:30 und 23:30 UTC gebaut; MinIO über den
  Fallback `bitnamilegacy/minio`, da `minio/minio` nicht ladbar war).
  Der E2E-Test `deploy/e2e/run.sh` (S3-Konformität gegen MinIO,
  Bootstrap per CLI, Sync-Prüfung, Jobs mit Polling und Callback,
  Archive in MinIO und SFTP, Statistik, Failover bei gestopptem Worker,
  Ausfall des Measurement-Servers) wurde vor dem Neustart geschrieben
  und gegen den Stack ausgeführt; der Lasttest gegen den Stack
  (17 Prüfungen/s mit 8 Clients, keine Fehler) ebenfalls. **Nach den
  späteren Änderungen (Backup/Restore, Export, Löschung, Reconcile,
  Blob-Provider, Konfiguration; ab etwa 23:40 UTC) ist kein erneuter
  E2E-Lauf belegt.** Der Paket-Smoke-Test (.deb unter systemd) lief in
  der CI.

### Bekannte Lücken

- Kein E2E-Lauf nach den Änderungen an Restore, Retention und
  Blob-Providern; Backup/Restore und Mandantenlöschung sind nur durch
  Unit- und Integrationstests abgedeckt, nicht gegen MinIO/SFTP im Stack.
- Release-Workflow mit Test-Tag weiterhin nicht ausgelöst.
- Abgebrochene S3-Multipart-Uploads bleiben liegen, bis eine
  Lifecycle-Regel des Buckets sie entfernt (dokumentiert).
- Weiterhin: eine Hauptinstanz ohne HA, Messdaten best effort,
  quadratische CEN-Regeln bei sehr großen Rechnungen, keine eigene
  Verschlüsselung at rest.

### Empfohlene nächste Schritte

1. `deploy/e2e/run.sh` erneut laufen lassen und um Backup/Restore,
   Mandantenexport und -löschung mit MinIO und SFTP erweitern.
2. Release-Workflow mit einem Test-Tag auslösen (Images amd64/arm64,
   `govulncheck`, Pakete).
3. Lifecycle-Regel für abgebrochene Multipart-Uploads in die
   MinIO-Konfiguration der Compose-Datei aufnehmen.
4. Alarmregeln und Dashboard auf den Metriken einrichten; Mandantenlimits
   mit echten Lastprofilen kalibrieren.
5. Die Review-Runden abschließen: die Befunde der letzten Runden betrafen
   nur noch Randfälle; ein letzter Gesamtblick auf Restore und Reconcile
   genügt.

## Verifikationslauf 2026-12-01 (22:39–22:55 UTC)

Vollständige Prüfung des Stands `805404c` (alle HA-Meilensteine H1–H9
erledigt), ohne Codeänderungen nötig. Umgebung: Go 1.25.0, Docker 29.9.2,
Compose v5.6.1, 4 CPUs; MinIO über `bitnamilegacy/minio` (Fallback, da
`minio/minio` nicht ladbar war).

| Lauf | Ergebnis |
| --- | --- |
| `gofmt -l .`, `go vet ./...` in Wurzel, `server/`, `cmd/invocheck-app/` | sauber |
| `go test ./...` Wurzelmodul und `cmd/invocheck-app` | grün |
| `go test -race ./...` in `server/` (SQLite, 26 Pakete) | grün, 4 min 17 s |
| `INVOCHECK_TEST_PG=… go test -count=1 ./...` in `server/` (postgres:17-alpine) | grün, 26 Pakete |
| `INVOCHECK_TEST_PG=… go test -race -count=1` für die Store-Pakete der CI (store, app, auth, blob, buffer, callback, jobs, limits, panel, retention, seal, measure, cmd/invocheck-server) | grün |
| `deploy/e2e/run.sh` | PASS: `TestS3` gegen MinIO, `TestStack` mit allen 15 Teiltests (sync, async-poll, async-callback, retention, statistics, measurement-outage, failover, measurement-complete, metrics, minio-stale-uploads, pdf, limits, backup-restore-reconcile, export, delete) |
| `E2E_ENCRYPT=1 deploy/e2e/run.sh` (Archiv at rest verschlüsselt) | PASS, dieselben 15 Teiltests |
| `deploy/ha/run.sh` (PostgreSQL, Caddy, MinIO, zwei Gateways) | PASS: 200 Jobs fertig nach SIGKILL von gw1 (88 waren offen), 200 weitere nach geordnetem Stopp von gw2, 401 Prüfungen in der gemeinsamen Messdatenbank gezählt, Limit von 2 gleichzeitigen Prüfungen hielt unter Last über beide Gateways (169 Prüfungen mit Bericht, 71 synchrone mit 429 `too_many_checks` abgewiesen wie erwartet) |

Damit ist die Lücke „kein E2E-Lauf nach Restore, Retention und
Blob-Providern“ aus der zweiten Nacht geschlossen: Backup/Restore mit
Reconcile, Export und Löschung laufen jetzt im Stack gegen MinIO und
SFTP, auch mit Verschlüsselung. Nach dem Lauf kam nur ein Commit mit
Testszenarien hinzu (`c543289`); dafür wurden die Szenariotests des
Wurzelmoduls erneut ausgeführt.

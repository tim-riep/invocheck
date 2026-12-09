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

## Dritte Nacht

Stand: 2. Dezember 2026, 08:35 UTC. Umfang: 226 Commits seit `0bcf3c7`
(1. Dezember etwa 19:30 UTC bis 2. Dezember 08:33 UTC). Gegen 21:45 UTC
wurde der Container neu gestartet; die Arbeit lief danach auf demselben
Branch weiter. Ein weiterer Neustart ist nicht bekannt (die Commit-Historie
zeigt nur Pausen von 20 bis 30 Minuten, z. B. 05:12–05:35 und
07:00–07:26 UTC). Die Arbeit lief in zwei Spuren (zweite Spur im Worktree
`invocheck-laneb`, Branch `laneb`). Bei der Zusammenführung war die zweite
Spur vollständig gepusht und ohne offene Änderungen; es musste nichts
verworfen werden. Worktree und lokaler Branch `laneb` wurden entfernt. Es
liefen keine Compose-Stacks aus `deploy/`.

### Was dazugekommen ist

- **Hochverfügbarkeit (HA-Meilensteine H1–H9 erledigt):** PostgreSQL als
  zweiter Treiber der Hauptdatenbank (`database.driver`, `database.dsn`,
  Migrationen unter Advisory Lock), die Tabelle `jobs` als Warteschlange
  mit Leases (SKIP LOCKED, Round Robin über Mandanten), gemeinsame
  Rate-Limits und Login-Limits über Gateways, Leader-Leases für Sweeps,
  Export und Callback-Zustellung, Buffer in einem gemeinsamen Blob-Provider
  (`buffer.provider`), gemeinsame Messdatenbank auf PostgreSQL, OIDC-Login
  über Gateways hinweg, `db copy` von SQLite nach PostgreSQL, Compose-Setup
  `deploy/ha` mit zwei Gateways hinter Caddy und Failover-Test.
- **Reviews AS bis BR (40. bis 65. Review nach M14):** rund 100 Commits mit
  Korrekturen, u. a. Fencing von Job-Enden über die Lease, Zeit vom
  Datenbankserver, Lock-Reihenfolge der Messung (Deadlocks auf PostgreSQL),
  Text, den PostgreSQL nicht speichern kann (NUL, kein UTF-8), Mandanten-
  Limits bei Datenbankfehlern (letzte bekannte Werte, 2-s-Timeout, Lesen
  im Hintergrund statt im Claim), Upload-Slots pro Mandant begrenzt,
  X-Forwarded-For/-Host hinter vertrauenswürdigen Proxys, 503 statt 401/404
  bei Datenbankfehlern, 499 für abgebrochene Clients, Ablauf- und
  Lösch-Sweeps des Buffers bei nicht entfernbaren Dateien, `db restore`
  mit WAL (`VACUUM INTO`), Steuerzeichen in CLI-Ausgaben, sowie Rennen
  zwischen Login/Owner-Aktionen und Deaktivierung, Passwortwechsel oder
  SSO-Unlink (BN, BR).
- **Verschlüsselung at rest** (bereits vor dem Neustart begonnen): Paket
  `seal` mit eigenem Schlüssel je Objekt (HKDF), Escape für Klartext, der
  wie ein versiegeltes Objekt beginnt, Datenschlüssel bleiben nach Restore
  erhalten.
- **Konfiguration:** Warnung bei unbekannten `INVOCHECK_`-Variablen; Test,
  dass alle Variablen der Deploy-Dateien gültige Schlüssel sind.
- **Testszenarien:** etwa 50 Commits mit neuen Szenarien (u. a. Norwegen,
  Ungarn, Tschechien, Slowakei, Irland, Schweden, Schweiz, Italien,
  XRechnung-Releases 2.1.0–2.4.0, Rechnungsarten 384/387/393/394/395/575/
  780/876, IPSI/IGIC, Reverse Charge, Skonto, Lastschrift).
- **CI:** Store-Pakete zusätzlich auf PostgreSQL, auch auf der ältesten im
  README genannten Version (13); der Race-Lauf bleibt auf SQLite.

### Was geprüft wurde

- Docker-E2E **wirklich gelaufen, aber nur einmal**: Verifikationslauf
  22:39–22:55 UTC auf `805404c` (siehe Abschnitt oben): `deploy/e2e/run.sh`,
  `E2E_ENCRYPT=1 deploy/e2e/run.sh` und `deploy/ha/run.sh` alle PASS. Die
  rund 190 späteren Commits (Reviews AS–BR) wurden **nicht** mehr im
  Docker-Stack geprüft.
- Je Review: `go test -race -count=1 ./...` des Servers auf SQLite und die
  betroffenen Pakete auf einem lokalen PostgreSQL (in den Review-Abschnitten
  von `docs/server-history.md` vermerkt).
- Abschluss: `go build ./...` und `go vet ./...` in Wurzel und `server/`
  auf dem Endstand sauber; Arbeitsbaum sauber, alles gepusht.

### Bekannte Lücken

- Kein Docker-E2E- und kein HA-Compose-Lauf nach `805404c`.
- Der Race-Lauf in CI deckt PostgreSQL nicht ab; auf PostgreSQL laufen
  nur die Store-Pakete ohne `-race`.
- Punkte, die die Reviews bewusst so gelassen haben (z. B. Warteschlangen-
  Obergrenzen und Limit-Cache über Gateways, Neuberechnung der Messung
  über Gateways), stehen in `docs/server-history.md` und in der
  Zusammenfassung von `docs/server-design.md`.
- Peppol BIS Billing 3.0 fehlt weiterhin mangels Lizenz.

### Empfohlene nächste Schritte

1. Vollständigen Verifikationslauf wiederholen: `deploy/e2e/run.sh`, mit
   `E2E_ENCRYPT=1`, und `deploy/ha/run.sh` auf dem aktuellen Stand.
2. `go test -race` der Store-Pakete auf PostgreSQL in CI aufnehmen.
3. Lasttest der HA-Konfiguration mit mehreren Mandanten (Fairness der
   Warteschlange, Upload-Slots, Limit-Cache).
4. Reviews in größeren Abständen und stärker auf neue Funktionen statt auf
   Rennbedingungen am Rand ausrichten; die Szenarien-Sammlung konsolidieren.

## Verifikationslauf 2026-12-08 (20:22–21:05 UTC)

Vollständige Prüfung des Stands `0995a27` (dritte Nacht plus Batch-Prüfungen),
ohne Fehler und ohne Codeänderungen; ein erster Durchgang auf `7c59d66`
(vor den Batch-Commits) war ebenso grün. Umgebung: Go 1.25.0 (Wurzel) und
1.26.0 (Server, per `GOTOOLCHAIN`), Docker 29.9.3, Compose v5.7.1,
4 CPUs. Docker Hub antwortete auf den Image-Build mit 429; mit
`registry-mirrors: ["https://mirror.gcr.io"]` in `/etc/docker/daemon.json`
liefen alle Pulls. MinIO wieder über `bitnamilegacy/minio`.

| Lauf | Ergebnis |
| --- | --- |
| `gofmt -l .`, `go vet ./...` in Wurzel, `server/`, `cmd/invocheck-app/` (Windows) | sauber |
| `go test ./...` Wurzelmodul und `cmd/invocheck-app` | grün |
| `go test -race ./...` in `server/` (SQLite, 27 Pakete) | grün, 3 min 34 s |
| `INVOCHECK_TEST_PG=… go test ./...` in `server/` (postgres:17-alpine) | grün, 27 Pakete |
| `INVOCHECK_TEST_PG=… go test -race ./store ./jobs ./measure` (postgres:13-alpine und 17-alpine) | grün (measure ca. 3 min unter `-race`) |
| übrige CI-Pakete auf PostgreSQL 13 (app, auth, blob, buffer, callback, limits, panel, retention, seal, cmd/invocheck-server) | grün |
| `deploy/e2e/run.sh` | PASS: `TestS3`, `TestStack` mit allen 15 Teiltests |
| `E2E_ENCRYPT=1 deploy/e2e/run.sh` | PASS, dieselben 15 Teiltests |
| `deploy/ha/run.sh` | PASS: 200 Jobs fertig nach SIGKILL von gw1 (131 offen), 200 nach geordnetem Stopp von gw2, 401 Prüfungen in der Messdatenbank, Limit von 2 gleichzeitigen Prüfungen hielt unter Last (173 mit Bericht, 67 synchrone mit 429 abgewiesen) |

CI (`ci.yml`) führt jetzt store, jobs und measure auf PostgreSQL 13 mit
`-race` aus (die übrigen Store-Pakete dort weiter ohne). Damit sind die
Schritte 1 und 2 der Empfehlungen der dritten Nacht erledigt.

## HA-Lasttest mehrerer Mandanten 2026-12-08

`invocheck-server loadtest` kann jetzt mehrere Mandanten mit eigenen
Clients laden (`-profile tenants`: ein lauter, drei leise, ein Burst),
mit synchronen Prüfungen, gepollten und Callback-Jobs, PDF und großen
Rechnungen (`-large`), und misst Latenzen und Wartezeiten je Mandant und
Modus. `deploy/ha/load.sh` fährt das Profil gegen den HA-Stack und misst
die Verzögerung geänderter Limits je Gateway. Gefunden und behoben: die
Prüf-Slots eines Prozesses waren first come first served, ein Mandant mit
vielen synchronen Prüfungen hielt alle anderen auf; jetzt reihum je
Mandant (leise Mandanten: sync p50 von ca. 1 s auf 0,25 s). Offen: im
HA-Stack mit gesättigten CPUs blieben die wenigen synchronen Prüfungen
der leisen Mandanten bei der Flut bei 1 bis 2 s, obwohl derselbe Server
im Prozess auf derselben PostgreSQL fair misst. Zahlen und Empfehlungen
im README, „Capacity and sizing“.

## Handbuch (2026-12-08)

[handbuch.md](handbuch.md) ist das deutsche Benutzerhandbuch für Betreiber
und Mandanten. Seine Befehle liefen gegen den Stand `31d12d4`: ein
All-in-one-Server mit SQLite, Aufbewahrung und Verschlüsselung (alle
Unterbefehle der ersten Schritte, Sicherung, Export, `keys`, Metriken mit
Token, synchron, Abruf, Callback mit Prüfung der Signatur per `openssl`,
Stapel als ZIP und Formular, PDF), der E-Mail-Eingang gegen GreenMail
(Abholung, Verschieben, Antwort an den Absender), das Docker-Image
(`docker run`, `docker exec`), der Compose-Stack (mit
`compose.minio-legacy.yml`, Administrator, Mandant, Schlüssel, Prüfung über
die Worker) und das `.deb` aus `deploy/linux/package.sh` in `debian:12`
(Benutzer, Verzeichnisse, Unterbefehle als `invocheck`; systemd selbst
nicht, da im Container keins läuft). `deploy/ha/run.sh` lief nicht erneut,
weil die andere Spur den HA-Stack zur selben Zeit nutzte. Die
Bildschirmfotos in `docs/handbuch/` stammen aus diesen Läufen (Playwright,
Chromium, deutsch, 1280 px).

## Prüfprofile der Mandanten (2026-12-08)

Jeder Mandant kann festlegen, wie seine Rechnungen beurteilt werden, im
Panel (Seite „Prüfprofil“) und per API (`/api/v1/profile`,
`/api/v1/profile/rules`): eine CIUS, wenn die Rechnung keine nennt, oder
immer (z. B. immer XRechnung); andere Schweregrade für ausgewählte Regeln
(erhöhen beliebig, herabsetzen nur für CIUS-, invocheck- und eigene
Regeln, nie für EN 16931), mit Einträgen im Audit-Log; eigene Regeln als
XSLT (SVRL) oder Schematron-Teilmenge, beim Hochladen kompiliert und
erprobt, in einer Sandbox (keine ladenden Funktionen und Anweisungen,
keine Dateien und kein Netz, Grenzen für Zeit, Schritte, Tiefe und
Ausgabe). Die Bibliothek trägt das (`invocheck.Profile`,
`CompileRules`, `Report.Profile`, `Finding.Original`), die CLI auch
(`-cius`, `-severity`, `-rules`). Bericht und JSON zeigen, was das Profil
geändert hat. Remote-Worker bekommen das Profil mit jeder Prüfung; sie
müssen vor den Gateways aktualisiert werden.

## Eigene Testbeispiele 2026-12-08

`TestScenarios` kann ein Szenario jetzt auch als PDF schreiben: jedes
CII-Dokument zusätzlich als `*-cii.pdf` (ZUGFeRD / Factur-X über
`pdfgen`), das genau dieselben Befunde wie das XML liefern muss und keinen
Befund des Containers. Neu sind drei Szenarien: eine EXTENDED-Rechnung
eines Baustoffhändlers mit 312 Positionen (seltene Einheiten aus Rec 21,
Klassifikation HS, CG, IB, Objektrabatt 64), ein XRechnung-Profil als
`xrechnung.xml` im PDF mit 120 Positionen (Bibliotheksnachlass nach § 7
BuchPrG, E-Book-Lizenzen mit Zeitraum je Position) und eine
Telekommunikationsrechnung mit selten genutzten, gültigen Codes (BT-8 3,
GLN 0088, EAS 9930, QAN, SAN, E48, 105, SUR, 31), zusammen 17 ungültige
Varianten mit genauen Regel-IDs. Beobachtet: eine GTIN mit falscher
Prüfziffer meldet weder EN 16931 noch XRechnung; das Mapping nach CII
schreibt einen BT-8-Code außer 3, 35 und 432 nicht. Offen: Unterpositionen
(EXTENDED `ParentLineID`, UBL `SubInvoiceLine`) kann das BillingDocument
nicht abbilden; wie invocheck EXTENDED mit Gruppen- und Detailpositionen
prüft (BR-CO-10 über alle Positionen), bleibt zu klären.

## Rechnungsangaben und Suche (2026-12-08)

Jede geprüfte Rechnung behält ihre Eckdaten aus dem BillingDocument:
Nummer (BT-1), Datum (BT-2), Art (BT-3), Währung (BT-5), Verkäufer
(BT-27), Käufer (BT-44) und fälliger Betrag (BT-115). Die Liste der
Prüfungen im Panel zeigt Nummer, Verkäufer und Betrag und hat ein
Suchfeld (Rechnungsnummer, Verkäufer, Käufer, Dateiname, ohne Groß-/
Kleinschreibung) und gibt die gefilterte Liste als CSV aus; die Seite einer Prüfung zeigt alle Angaben. Die API
liefert sie als `invoice` am Job und sucht mit `GET /api/v1/jobs?q=`;
Stapel-Zusammenfassungen (JSON, CSV, HTML, Panel) und der Datenexport
nennen sie je Datei. Gewählt, weil Mandanten bisher eine bestimmte
Rechnung nur über Datum oder Dateiname wiederfanden. Die Angaben liegen
in der Tabelle `jobs` (Migration 0021) und werden geleert, sobald der
Job abläuft. Nachtrag: anfangs las der Gateway die Angaben aus dem
BillingDocument des Berichts, das ein entfernter Worker nicht mitschickt;
Prüfungen über Worker hatten so keine Angaben. Jetzt liest die Bibliothek
sie (`Report.Document`, `document` im JSON des Berichts, auch in der
CLI) und sie kommen mit dem Bericht vom Worker; Worker müssen dafür
aktualisiert werden (ältere liefern weiter keine Angaben).

## Zwei-Faktor-Anmeldung und Konto-Seite (2026-12-08)

Gewählt, weil ein Mandanten-Panel mit Rechnungen, API-Schlüsseln und
Callback-Geheimnis bisher nur am Passwort hing und ein Benutzer nicht
einmal sein eigenes Passwort ändern konnte. Neu in beiden Panels: die
Seite „Konto“ (eigenes Passwort ändern, die anderen Sitzungen enden) und
eine Zwei-Faktor-Anmeldung mit TOTP (RFC 6238) und zehn
Wiederherstellungscodes. Nach dem richtigen Passwort entsteht nur eine
wartende Anmeldung (Cookie `__Host-invocheck_mfa`, 5 Minuten); jeder Code
gilt einmal, Fehlversuche zählen gegen das Login-Limit des Benutzers.
Inhaber setzen sie unter „Benutzer“ zurück, auf dem Server
`user reset-2fa`. Audit-Log: `password+totp`, `password+recovery code`.
Inhaber können sie für alle Benutzer mit Passwort verlangen
(Einstellungen); wer keine hat, sieht dann nur die Konto-Seite.
Migration 0022 (Spalten an `users`). Nachtrag: die Seite zeigt den
Schlüssel jetzt auch als QR-Code (eigener kleiner Encoder `server/qr`, SVG
ohne JavaScript, mit `zbarimg` geprüft). Offen: keine Pflicht für Administratoren, Schlüssel unverschlüsselt in
`main.db`; Single Sign-on bleibt ohne zweiten Faktor von invocheck.

## Callbacks erneut zustellen (2026-12-08)

Gewählt, weil ein Callback, dessen Empfänger länger als die
Wiederholungen (etwa 45 Stunden) ausfiel, bisher endgültig verloren war:
der Mandant konnte ihn weder sehen noch erneut anstoßen, nur das Ergebnis
selbst abholen. Neu: `POST /api/v1/jobs/{id}/callback` und
`/batches/{id}/callback` stellen eine beendete Zustellung (zugestellt
oder fehlgeschlagen) erneut zu, mit allen Wiederholungen, solange die
Prüfung im Puffer liegt (202 mit dem neuen Zustand; 409 `no_callback`,
`not_done`, `delivery_pending`; 410 `expired`). Im Mandanten-Panel zeigt
die neue Seite „Callbacks“ alle Zustellungen nach Zustand mit Versuchen,
letztem HTTP-Status und Fehler und einem Knopf „Erneut zustellen“; die
Seiten einer Prüfung und eines Stapels zeigen ihren Callback ebenso, die Übersicht die Zahl der fehlgeschlagenen.
Audit-Log `callback.redeliver` (nur aus dem Panel). Migration 0023 legt
nur einen Index an. Offen: kein Verlauf der einzelnen Versuche (nur der
letzte), kein Test-Callback auf Knopfdruck, keine Benachrichtigung bei
fehlgeschlagenen Callbacks.

## Benachrichtigungen per E-Mail (2026-12-08)

Gewählt, weil ein Mandant bisher nur im Panel sah, was seine Aufmerksamkeit
braucht: ein endgültig fehlgeschlagener Callback (nach etwa 45 Stunden),
ein bald ablaufender API-Schlüssel (danach scheitert seine Anbindung), ein
Postfach des E-Mail-Eingangs, das nicht mehr abgeholt werden kann, und das
aufgebrauchte Tageskontingent. Neu: mit `notify.smtp_host` und
`notify.from` sendet der Server (alle `notify.interval`, unter der
Leader-Lease `notify.sweep`) jedem aktiven Mandanten die neuen Ereignisse
in einer Mail, an die aktiven Inhaber oder an bis zu zehn Adressen, die
die Inhaber unter „Einstellungen“ wählen (oder an niemanden), mit Knopf
für eine Testmail. Jedes Ereignis wird einmal gemeldet (Tabelle
`notices`, Migration 0024), endet es (Schlüssel abgelaufen, Postfach geht
wieder), wird sein Eintrag gelöscht. Eine Mail, die nicht ankam, wird
beim nächsten Durchlauf erneut versucht. CLI: `notify test ADRESSE`,
`notify pending`. Offen: keine Benachrichtigungen für Administratoren,
keine Auswahl einzelner Ereignisarten, keine HTML-Mail.

## Freigabe-Links für Berichte (2026-12-09)

Gewählt, weil Mandanten Rechnungen meist von Lieferanten bekommen und
dem Lieferanten zeigen müssen, was an seiner Rechnung falsch ist; bisher
ging das nur, indem sie den HTML-Bericht herunterluden und weiterleiteten
(nur der E-Mail-Eingang antwortet dem Absender selbst). Neu: ein
Freigabe-Link `{mandant}/share/{token}` zeigt den HTML-Bericht einer
Prüfung ohne Konto, bis er abläuft (1 bis 365 Tage, Vorgabe 30, nie über
den Ablauf der Prüfung hinaus) oder widerrufen wird. Erstellen und
widerrufen auf der Seite der Prüfung im Panel (jeder Benutzer) oder per
API (`POST`/`GET /api/v1/jobs/{id}/shares`,
`DELETE /api/v1/jobs/{id}/shares/{share}`); der Link wird einmal gezeigt,
gespeichert ist nur der SHA-256 des Tokens; Liste mit Ersteller, Ablauf
und Aufrufen; Audit-Log `share.create`, `share.revoke`. Migration 0025
(Tabelle `report_shares`, gelöscht mit dem Job). Offen: kein Teilen von
Stapel-Zusammenfassungen, kein Download der Rechnung über den Link, kein
Passwort am Link.

## Verkäufer-Übersicht (2026-12-09)

Gewählt, weil ein Mandant bisher jede Prüfung einzeln sah, aber nicht,
welche Lieferanten die fehlerhaften Rechnungen schicken; gerade das
braucht er, um die richtigen Lieferanten anzusprechen (mit den neuen
Freigabe-Links). Neu: die Seite „Verkäufer“ im Mandanten-Panel gruppiert
die fertigen Prüfungen im Puffer nach dem Verkäufer der Rechnung (BT-27)
mit Prüfungen, gültig, ungültig, abgewiesen, nicht geprüft, Anteil der
Probleme, den drei häufigsten verletzten Regeln (Spalte `fatal_rules`
je Prüfung) und letzter Prüfung, die schlechtesten zuerst (oder nach
Prüfungen, neuester Prüfung, Name), mit Suche und CSV; jeder Verkäufer
verweist auf seine Prüfungen; die Übersicht zeigt die drei Verkäufer mit
den meisten Problemen (`seller=`, exakt, auch in der CSV der
Prüfungen). API: `GET /api/v1/sellers` (`q`, `order`, `limit`) und
`GET /api/v1/jobs?seller=`. Migration 0026 (Spalte `fatal_rules`, Index). Offen:
Schreibweisen eines Verkäufers werden nicht zusammengeführt (die
USt-IdNr. ist nicht unter den gespeicherten Angaben), nur der Puffer
zählt (nicht das Archiv); Prüfungen vor dem Update haben keine Regeln.

## Postfach per Anmeldung verbinden (2026-12-09)

Microsoft 365 und Gmail nehmen über IMAP keine Passwörter mehr; bisher
musste ein Inhaber ein Refresh-Token selbst besorgen und einfügen, und
Microsofts Tokens liefen nach 90 Tagen ab, weil erneuerte Tokens nicht
gespeichert wurden. Jetzt:

- `mail.oauth.microsoft` / `mail.oauth.google`: die App des Betreibers,
  eine Weiterleitungs-URI für alle Mandanten am geteilten Einstieg
  (`/shared/mail/oauth`).
- Panel-Seite E-Mail: **Mit Microsoft 365 / Google verbinden**; Server,
  Benutzer und Refresh-Token werden gesetzt, der Ablauf ist an Browser,
  Inhaber und Mandant gebunden (Cookie mit State und PKCE).
- Erneuerte Refresh-Tokens werden bei jeder Abfrage gespeichert, auch
  bei einer selbst eingetragenen Token-URL.
- Tests: `TestMailOAuth` (ganzer Ablauf über den geteilten Einstieg,
  Wiederholung, falscher State, anderer Browser, Ablehnung), Mail-Paket
  (Austausch, Rotation, Voreinstellungen), Store und Konfiguration.

Offen: nicht gegen echte Microsoft- und Google-Konten getestet (keine
App-Registrierung in dieser Umgebung); andere Anbieter nur von Hand.

## Rechnungen aus dem E-Mail-Eingang weiterleiten (2026-12-09)

Gewählt, weil der E-Mail-Eingang bisher in einer Sackgasse endete: Die
Rechnungen wurden geprüft und dem Absender beantwortet, aber die gültigen
mussten von Hand in die Kreditorenbuchhaltung oder das ERP-System
gebracht werden. Jetzt kann invocheck als Torwächter vor diesem Eingang
stehen. Neu: auf der Seite E-Mail **Weiterleiten** von nichts, den
gültigen Rechnungen oder jeder geprüften Rechnung mit Bericht an eine
Adresse des Mandanten. Sind alle Prüfungen einer Mail fertig, sendet der
Server die Rechnungen unverändert als Anhänge einer eigenen Mail
(`Reply-To` der ursprüngliche Absender, `Auto-Submitted:
auto-generated`, eine Zeile je Rechnung), bis zu fünf Versuche; ohne
passende Rechnung „nichts weiterzuleiten“. Antworten,
Unzustellbarkeitsmeldungen und Mails der eigenen Antwortadresse werden
nicht weitergeleitet, die Postfachadresse selbst ist als Ziel verboten.
Migration 0028. Tests: `TestForward`, `TestForwardRetries`,
`TestForwardTo` (mail), `TestMailForward` (store, auch auf
PostgreSQL), `TestMailPage` (Panel). Offen: kein Weiterleiten an mehrere
Adressen, keine Regel nach Verkäufer.

## Eigene Testbeispiele 2026-12-09

Drei neue Szenarien unter `tests/scenarios/` mit 19 ungültigen
Varianten und genauen Regel-IDs: eine Gutschrift (381) im Profil EXTENDED
als PDF mit 160 Positionen (Saisonretouren eines Gartenmöbelherstellers:
GTIN, UNSPSC-Klasse TST, Ursprungsland BT-159, Einheiten XBE, XCR, XSA,
Abverkaufsrabatt 68, erstattete Abholung ADT, Verrechnung 97), eine
XRechnung-Gutschrift als `xrechnung.xml` im PDF mit 210 Positionen
(nachträglicher Flottenrabatt je Tankvorgang: Preis je 100 l als
Basismenge, Zeitraum, Kostenstelle und drei Artikelmerkmale je Position)
und eine dänische Dienstleistung an einen schwedischen Windpark in DKK
mit Reverse Charge und seltenen Registern (CVR 0184, Organisationsnummer
0007 als Registrierung und elektronische Adresse; E49, KT, XBA; 103,
ADR). Beobachtet: XRechnung prüft für die Basismenge auch
PEPPOL-EN16931-R130 (Einheit wie BT-130); bei Reverse Charge genügt die
Organisationsnummer des Käufers (BT-47) ohne USt-IdNr. für BR-AE-02;
`IN` (Versicherung) steht nicht in UNTDID 7161. Weiter offen: eine
EXTENDED-Rechnung mit Gruppen- und Detailpositionen (`ParentLineID`,
`LineStatusReasonCode` GROUP/DETAIL) meldet invocheck als ungültig
(BR-CO-10, BR-S-08), da CEN jede Position summiert; dafür bräuchte es die
EXTENDED-Regeln von FeRD.

## Doppelte Rechnungen erkennen (2026-12-09)

Gewählt, weil ein Lieferant dieselbe Rechnung oft zweimal schickt (per
Mail und Upload, oder nach einer Mahnung) und der E-Mail-Eingang mit
Weiterleitung sie sonst zweimal in die Kreditorenbuchhaltung bringt:
das Risiko, doppelt zu zahlen. Die Daten lagen schon vor (der
Zählschlüssel der Statistik, Kennung des Verkäufers BT-31/BT-32 plus
Nummer BT-1, je Prüfung als Hash). Neu: eine Prüfung einer Rechnung, die
der Mandant schon geprüft hat, ist eine **Wiederholung** der ersten
Prüfung: `repeat_of` in API, Callback und CSV, Markierung mit Link in
der Liste, „n Prüfungen dieser Rechnung“ auf der Seite der Prüfung,
Filter `repeat=true|false` und `same_as=<id>` (Panel und API). Die
Weiterleitung („nur gültige“) schickt eine Rechnung, die der
Posteingang schon einmal gültig erhalten hat, nicht noch einmal; „alle“
schickt sie mit dem Vermerk „Wiederholung“. Beim Lesen berechnet
(Migration 0029: nur ein Index), bleibt also beim Löschen richtig.
Tests: `TestRepeats` (Store, auch PostgreSQL), `TestAPIRepeats`,
`TestPanelRepeats`, `TestForwardRepeats`. Offen: keine Warnung im
Prüfbericht selbst; zwei Prüfungen in derselben Sekunde werden nach Id
geordnet.

## Einreichungs-Links für Lieferanten (2026-12-09)

Gewählt, weil ein Mandant bisher nur fertige Rechnungen prüfen konnte,
die schon bei ihm angekommen waren; die Fehler fand er erst danach und
musste den Lieferanten bitten, neu zu schicken. Lieferanten ohne
Peppol oder eigene Prüfung hatten keinen Weg, eine Rechnung vorher zu
prüfen. Neu: ein Inhaber erzeugt im Panel („Einreichungs-Links“) je
Lieferant einen Link `{mandant}/submit/{token}` (1 bis 730 Tage, Vorgabe
90, einmal angezeigt, nur der SHA-256 gespeichert, im Request-Log
gekürzt). Der Lieferant lädt dort ohne Konto XML oder PDF hoch, sieht
sofort das Ergebnis und über einen eigens erzeugten Freigabe-Link den
HTML-Bericht; beim Mandanten ist es eine Prüfung wie eine eigene
(Modus sync, Herkunft `link`, Tageskontingent, Upload-Grenzen), die
Liste zeigt Uploads und letzten Upload. Grenzen: 60 Anfragen je
Adresse auf einmal, dann eine je Sekunde; 30 Uploads je Link, dann einer
je Minute; höchstens 100 Links je Mandant. Audit-Log
`submit_link.create`, `submit_link.delete`. Migration 0031. Tests:
`TestSubmitLinks` (Store, auch PostgreSQL; App: ganzer Ablauf, fremder
Mandant, Mitglied, Ablauf, Löschen, Filter), `TestLogPath`. Dazu filtert
die Liste der Prüfungen (Panel und API `origin=direct|mail|link`) nach
dem Eingang, und die Prüfung der API nennt ihn (`origin`). Offen: keine
API für die Links, keine Weiterleitung der gültigen Einreichungen an die Adresse des
E-Mail-Eingangs.

## Berichte an Lieferanten mailen (2026-12-09)

Gewählt, weil nach einer fehlerhaften Rechnung der nächste Schritt fast
immer derselbe ist: der Lieferant muss korrigieren. Bisher musste der
Benutzer dafür einen Freigabe-Link erzeugen, die Adresse des Lieferanten
in der Rechnung suchen und selbst eine Mail schreiben. Neu: auf der Seite
einer fertigen Prüfung „Bericht per E-Mail senden“ mit der Adresse des
Verkäufers aus der Rechnung als Vorschlag (BT-43, sonst BT-34 mit Schema
EM; neu als `document.seller_email` im Bericht der Bibliothek), Sprache
und eigener Nachricht. Die Mail geht über den SMTP-Server der Plattform
(`notify.*`) als „MANDANT via invocheck“ mit `Reply-To` des Benutzers,
nennt Rechnung, Ergebnis und bis zu 20 Fehler und hängt den HTML-Bericht
an. Grenzen: 50 Mails je Mandant in 24 Stunden, 10 je Prüfung (auch
fehlgeschlagene). Die Seite listet die Mails mit Fehler, Audit-Log
`report.mail`. Migration 0032. Tests: `TestDocumentOf`,
`TestReportDocument` (Bibliothek), `TestReportMails` (Store, auch
PostgreSQL), `TestReportMail`, `TestReportMailGerman` (App, mit
SMTP-Server), `TestReportMailAPI`, `TestReportOf`. Per API:
`POST /api/v1/jobs/{id}/mail`, `GET /api/v1/jobs/{id}/mails`. Offen:
kein automatischer Versand bei ungültigen Rechnungen.

## Einreichungs-Links per API (2026-12-09)

Zuerst gebaut war eine Korrekturanforderung an Lieferanten per Mail;
die andere Spur hat zur selben Zeit „Berichte an Lieferanten mailen“
fertig gestellt (mit API und Adresse aus der Rechnung), daher verworfen
und nicht gepusht. Stattdessen die offene Lücke der Einreichungs-Links
geschlossen: `POST /api/v1/submit-links` (`name`, `days` 1 bis 730,
Vorgabe 90; die Antwort enthält den Link einmal), `GET` (alle Links mit
`expired`, `uploads`, `last_upload_at`) und `DELETE
/api/v1/submit-links/{id}`, mit denselben Grenzen und Audit-Einträgen
wie im Panel (Akteur: der API-Schlüssel), in OpenAPI beschrieben.
Bedient nur, wo die öffentlichen Seiten der Links laufen (Panel mit
Freigabe-Links). So kann ein ERP jedem neuen Lieferanten seinen Link
selbst zuschicken. Tests: `TestSubmitLinksAPI` (App: Anlegen, Upload,
Zählen, Panel, fremder Mandant, Löschen, Audit), die OpenAPI-Tests,
`TestTenantIsolation`.

Dazu trägt die Mail des Berichts an den Lieferanten auf Wunsch einen
neuen Einreichungs-Link für die korrigierte Rechnung (nur Inhaber, im
Panel bei ungültigen Prüfungen vorausgewählt; API `submit_link`), damit
der Lieferant sie vor dem erneuten Senden selbst prüft. Benannt nach dem
Verkäufer, 90 Tage, auditiert; geht die Mail nicht raus, wird der Link
gelöscht. Test: `TestReportMailSubmitLink` (Mitglied, Inhaber, Upload
über den Link, API, SMTP-Ausfall).

## Eigene Testbeispiele 2026-12-09 (zweiter Satz)

Drei weitere Szenarien unter `tests/scenarios/` mit 19 ungültigen
Varianten und genauen Regel-IDs: eine EXTENDED-Rechnung als PDF mit 420
Positionen in US-Dollar mit der Umsatzsteuer zusätzlich in Euro (BT-6,
BT-111; Basismengen 100 und 1000, Einheiten XPA und XRL, GTIN, HS,
Ursprungsland, Artikelnummer des Käufers BT-156, Reel-Service als
Zuschlag PC), eine XRechnung als PDF mit 364 Positionen für die
täglichen Lieferungen an eine Klinikküche (Lieferschein als
Positionshinweis BT-127, Liefertag als Positionszeitraum, Leergut mit
negativer Menge, Vertragsrabatt 102 je Steuersatz, Zuschlag SH zu 7 %,
Los der Ausschreibung BT-17, Wareneingang BT-15, Skonto mit
`BASISBETRAG`) und eine Delkredere-Rechnung (BT-3 390) mit dem
Einkaufsverband als Zahlungsempfänger, Handelsnamen BT-28 und 150
Positionen. Beobachtet: in CII meldet CEN ohne BT-111 neben BR-53 auch
BR-DEC-15; ein ungültiger Code als BT-6 bricht zusätzlich BR-CL-03
(Währung von BT-111); ohne IBAN schreibt das Mapping in UBL ein leeres
Element (PEPPOL-EN16931-R008). Weiter offen: Unterpositionen in CII
(`ParentLineID`) und die EXTENDED-Regeln von FeRD.

## Weiterleitung der Einreichungen (2026-12-09)

Gewählt, weil die offene Lücke der Einreichungs-Links („keine
Weiterleitung der gültigen Einreichungen“) sie vom Vorab-Check zum
Eingangskanal macht: Ein Lieferant ohne Peppol lädt hoch, und nur gültige
Rechnungen kommen in der Kreditorenbuchhaltung an. Neu: ein Link nennt
optional eine Adresse (`forward_to`; im Panel beim Anlegen und in der
Liste änderbar, per API beim `POST` und mit `PATCH
/api/v1/submit-links/{id}`), nur mit SMTP-Server der Plattform
(`notify.*`). Jede gültige Rechnung über den Link geht als Anhang, so wie
eingereicht, mit ihren Angaben im Text und `Reply-To` des Verkäufers aus
der Rechnung, in der Sprache des Mandanten. Ungültige nicht, dieselbe
Datei, die schon weitergeleitet wurde (auch vom E-Mail-Eingang), nicht
noch einmal (übersprungen). Der Lieferant sieht, ob seine Rechnung
weitergegeben wurde; die Seite der Prüfung und der Job der API
(`forward`) zeigen die Weiterleitung. Ein
Versuch sofort (höchstens 15 s), dann ein Sweep je Minute unter Lease
`panel.forwards` mit 1, 5, 15 min, 1 h, 4 h, danach fehlgeschlagen; je
Zeile geclaimt. Audit-Log `submit_link.forward`. Migration 0033. Tests:
`TestSubmitForwards` (Store, auch PostgreSQL), `TestSubmitForwardMail`
(Notify), `TestSubmitForward`, `TestSubmitForwardOff` (App: Panel,
Upload, Wiederholung, ungültig, SMTP-Ausfall und Sweep, API, Audit),
OpenAPI-Tests. Eine endgültig fehlgeschlagene Weiterleitung (letzte 7
Tage) ist ein Ereignis der E-Mail-Benachrichtigungen des Mandanten
(`TestNotifyForward`). Offen: ein Restore kann noch ausstehende
Weiterleitungen erneut senden.

## Wochenbericht der Mandanten (2026-12-09)

Gewählt, weil der Server Ereignisse meldet, aber niemand ohne Blick ins
Panel erfährt, wie die Woche lief: Die Kreditorenbuchhaltung will
wissen, welche Lieferanten ungültige Rechnungen schicken und welche
Regeln es trifft, ohne die Seiten zu öffnen. Neu: ein Wochenbericht, den
die Inhaber unter „Einstellungen“ einschalten (`settings_json`
`digest`, auditiert). Der Notify-Sweep schickt ihn montags ab 06:00 UTC
einmal für die ISO-Woche davor an die Empfänger der Benachrichtigungen,
deutsch oder englisch: die abgeschlossenen Prüfungen aller Kanäle mit der
Woche davor, nach Ergebnis und Kanal mit dem Anteil ungültiger, die fünf
Verkäufer mit den meisten Problemen, die fünf häufigsten Regeln, Links
auf Verkäufer und Statistik. Die Prüfungen werden beim Abschluss gezählt
(`FinishJob`, `FailQueuedJob`, `CreateJob` einer synchronen; Tabelle
`weekly_tally`, Migration 0035, acht Wochen), denn abgelaufene Jobs
verlieren Verkäufer und Regeln. Leere Woche: keine Mail. Sofort senden
über die Einstellungen; `GET /api/v1/summary?week=` liefert dasselbe als
JSON (OpenAPI). Tests: `TestWeek`, `TestWeeklyTally` (Store, auch
PostgreSQL), `TestDigest` (Notify: Zeitpunkt, einmal, Wiederholung nach
SMTP-Fehler, leere Woche, Deutsch, aus), `TestPanelDigestSettings`,
`TestAPISummary`. Offen: eine HTML-Fassung der Mail; Prüfungen vor der
Migration fehlen in ihrer Woche.

## Automatische Berichte an Lieferanten (2026-12-09)

Gewählt, weil die offene Lücke von „Berichte an Lieferanten mailen“
(„kein automatischer Versand bei ungültigen Rechnungen“) die meiste
Handarbeit lässt: Rechnungen, die das ERP per API prüft, landen
ungültig im Puffer, und jemand muss jede öffnen und den Bericht von Hand
an den Lieferanten senden. Neu: unter „Einstellungen“ schalten Inhaber
„Automatische Berichte an Lieferanten“ ein (nur mit `notify.*`), optional
mit Einreichungs-Link für die korrigierte Rechnung und einer Adresse für
die Antworten (`Reply-To`). Ein Sweep je Minute (Lease
`panel.automail`) sendet jede seither (höchstens einen Tag zurück)
fertige, ungültige Prüfung aus API oder Panel-Upload an die Adresse des
Verkäufers aus der Rechnung, wie von der Seite der Prüfung (gleiche
Grenzen, 50 am Tag); ohne HTML-Bericht (`html=0`, Vorgabe der API) ohne
Anhang. Nicht gesendet: E-Mail-Eingang, Einreichungs-Links,
Wiederholungen, Rechnungen ohne Adresse. Ein abgewiesener Versand wird
in den nächsten zwei Sweeps wiederholt. Die Seite der Prüfung nennt das
Ergebnis; Mails mit `sent_by` `automatic`, Audit-Akteur `automatic`.
Migration 0036 (Spalte `auto_mail` der Jobs). Tests: `TestAutoMail`
(Store, auch PostgreSQL; App: Einstellungen, Versand, Link, Reply-To,
ohne HTML, Wiederholung, ohne Adresse, fremder Mandant, Seite, API,
Audit, drei Versuche, aus), `TestAutoMailAPI`. Per API: `GET`/`PUT
/api/v1/auto-mail`, das Ergebnis als `auto_mail` im Job. Offen: keine
Auswahl der Kanäle, keine Regel je Verkäufer.

## Eigene Testbeispiele 2026-12-09 (dritter Satz)

Drei weitere Szenarien als PDF unter `tests/scenarios/` mit 20 ungültigen
Varianten und genauen Regel-IDs: eine Gutschrift im Gutschriftsverfahren
(BT-3 389) im Profil EXTENDED mit 214 Positionen, in der ein
Zeitungsverlag die Fotohonorare einer freien Fotografin abrechnet
(Archivnummer als Objektkennung BT-128 mit Schema AUN, Ausgabe als
Positionshinweis und Positionszeitraum, Ressort und Motiv als
Artikelattribute BG-32, Kilometer KMT zu 19 %); eine BASIC-Rechnung mit
266 Positionen eines Kfz-Teilehändlers (GTIN, Einheiten SET, PR, LTR, XCI,
XBG, Tauschteilrabatt je Position, Altteilpfand berechnet und für
zurückgegebene Altteile mit negativer Menge gutgeschrieben, Bonus 88,
Lastschrift); eine XRechnung mit 181 Positionen für Laborbedarf einer
Uniklinik (UNSPSC mit Listenversion, `listVersionID`, Verkäufer über
D-U-N-S, EAS 0060, dritte Adresszeilen und Regionen, Lieferort als GLN).
Beobachtet: CENs CII-Regel BR-CO-17 lässt beim Steuerbetrag BT-117 eine
Abweichung bis 1,00 zu, die UBL-Regel nicht (Variante `vat-amount` gegen
`vat-amount-beyond-tolerance`); ein Artikelattribut ohne Wert bricht in
CII zusätzlich CII-SR-072. Weiter offen: Unterpositionen in CII
(`ParentLineID`) und die EXTENDED-Regeln von FeRD.

## Kontakte der Verkäufer (2026-12-09)

Gewählt, weil die automatischen Berichte an Lieferanten an der Adresse
aus der Rechnung hängen: Viele Rechnungen nennen keine (BT-43 und BT-34
sind optional, Ergebnis `no_address`) oder die des Vertriebs, und es
gab keine Regel je Verkäufer (offener Punkt oben). Neu: Auf der Seite
„Verkäufer“ hinterlegen Mitglieder und Inhaber je Verkäufer (Name aus
BT-27, verglichen ohne Groß-/Kleinschreibung und mehrfache Leerzeichen)
eine eigene Adresse für die Berichte und können ihn von den
automatischen Berichten ausnehmen; ein Abschnitt listet, ändert und
löscht die Kontakte (höchstens 2.000, auditiert als
`seller_contact.set`/`.delete`). Das Mail-Formular einer Prüfung schlägt
die Adresse des Kontakts vor, die automatischen Berichte nutzen sie vor
der aus der Rechnung und lassen ausgenommene Verkäufer aus (Ergebnis
`left_out`). API: `GET`/`PUT /api/v1/seller-contacts`, `DELETE
/api/v1/seller-contacts/{id}`, `contact` in `GET /api/v1/sellers`, und
`POST /api/v1/jobs/{id}/mail` ohne `to` sendet an den Kontakt, sonst an
die Rechnung (400 `no_address`). Nur mit `notify.*`. Migration 0037.
Tests: `TestSellerContacts`, `TestSellerContactsBound` (Store, auch
PostgreSQL), `TestSellerContacts`, `TestSellerContactsAPI` (App),
Isolationstest der Mandanten, OpenAPI-Tests. Offen: Kontakte nach der
Kennung des Verkäufers (BT-29/BT-31) statt des Namens; kein Import als
CSV.

## Callback-Empfänger testen (2026-12-09)

Gewählt, weil eine offene Lücke der Callbacks („kein Test-Callback auf
Knopfdruck“) jede neue ERP-Anbindung trifft: Bisher sah ein Mandant erst
nach der ersten echten Prüfung, ob sein Empfänger erreichbar ist, die
Signatur richtig prüft und mit 2xx antwortet, und bei einem Fehler erst
nach den Wiederholungen. Neu: `POST /api/v1/callbacks/test` mit
`{"url"}` und ein Formular auf der Seite **Callbacks** (alle Benutzer)
senden sofort eine signierte Testzustellung mit `X-Invocheck-Test` und
einem kleinen Body (`"event":"test"`), ohne Job und ohne Wiederholung,
über denselben Schutz wie die Jobs (Secret, SSRF-Wächter, Hosts des
Mandanten), und zeigen Status, Dauer, Fehler und das Gesendete mit
Zeitstempel und Signatur zum Vergleich. 400 `bad_callback_url`, 409
`no_callback_secret`, 429 `too_many_tests` (5 auf einmal, dann einer je
Minute, auf PostgreSQL über die Gateways gezählt). Audit-Log
`callback.test` (URL ohne Query). Keine Migration. Tests:
`TestTestDelivery` (Callback: Signatur, Kopfzeilen, Ablehnung, keine
Antwort, Limit, Wächter, Hosts, ohne Secret, deaktivierter Mandant),
`TestCallbackTest` (App: Panel, API, Audit, Limit), OpenAPI-Tests.
Offen: kein Verlauf der einzelnen Versuche echter Zustellungen.

## Prüfungen als erledigt markieren (2026-12-09)

Gewählt, weil nach Prüfung, Verkäufer-Übersicht und Berichten an
Lieferanten die Arbeit der Kreditorenbuchhaltung nirgends festgehalten
wurde: Welche ungültigen Rechnungen sind schon zurückgeschickt, welche
offen? Im Team wusste das niemand ohne Absprache. Neu: Auf der Seite
einer fertigen Prüfung markiert jeder Benutzer sie unter „Bearbeitung“
als erledigt, optional mit Notiz (höchstens 1000 Bytes), und öffnet sie
wieder; die Seite zeigt wer und wann. Die Liste „Prüfungen“ filtert
„Bearbeitung“ (offen, erledigt), verlinkt „Offene ungültige Prüfungen“
als Arbeitsliste und kennzeichnet erledigte; die CSV hat `handled_at`,
`handled_by`, `handled_note`. Per API: `PUT
/api/v1/jobs/{id}/handled` mit optionalem `{"note"}` (409 `not_done`
vor dem Ende), `DELETE` öffnet wieder, `handled` im Job, `handled=` in
der Liste (OpenAPI). Audit-Log `job.handled`, `job.reopen`. Migration
0038 (drei Spalten der Jobs). Tests: `TestHandled` (Store, auch
PostgreSQL), `TestPanelHandled`, `TestHandledAPI` (App: Seite, Filter,
CSV, Notiz zu lang, fremder Mandant, Audit), Isolation und OpenAPI.
Offen: kein Verlauf je Prüfung (nur das Audit-Log), keine Zuweisung an
einen Benutzer, keine automatische Erledigung durch eine korrigierte
Rechnung.

## Kontakte der Verkäufer als CSV (2026-12-09)

Gewählt, weil die Kontakte der Verkäufer erst mit vielen Adressen
nützen (offener Punkt oben: „kein Import als CSV“): Ein Mandant hat
Hunderte Lieferanten und ihre Adressen schon in den
Kreditorenstammdaten des ERP, und bis zu 2.000 Kontakte einzeln
einzutippen macht die automatischen Berichte praktisch unbrauchbar.
Neu: Auf der Seite „Verkäufer“ importiert „Aus CSV-Datei importieren“
eine CSV-Datei (Kopfzeile mit `seller`/`name`/`Verkäufer`,
`email`/`E-Mail`/`Adresse`, `auto_mail`/`automatisch`, beliebige
Reihenfolge, andere Spalten egal; Komma, Semikolon oder Tabulator aus
der Kopfzeile erkannt; BOM egal; 1 MiB), alles oder nichts in einer
Transaktion; fehlerhafte Zeilen werden mit Nummer genannt (höchstens
20). Bestehende Kontakte derselben Verkäufer werden ersetzt, fehlende
bleiben. „Kontakte als CSV-Datei“ exportiert sie im selben Format (mit
Formelschutz, der beim Import wieder entfernt wird). API: `POST
/api/v1/seller-contacts/import` (Body `text/csv` oder Formularfeld
`file`; 400 `bad_csv` mit `lines`, 409 `too_many_contacts`), `GET
/api/v1/seller-contacts?format=csv` (OpenAPI). Audit
`seller_contact.import` mit den Zahlen. Tests:
`TestImportSellerContacts` (Store, auch PostgreSQL),
`TestParseSellerContactsCSV` (API), `TestSellerContactsImportAPI`,
`TestSellerContactsImportPanel` (App). Offen: Kontakte nach der Kennung
des Verkäufers (BT-29/BT-31) statt des Namens.

## Erledigung durch korrigierte Rechnungen (2026-12-09)

Gewählt, weil die Arbeitsliste „Offene ungültige Prüfungen“ sonst von
Hand geleert werden muss, auch wenn der Lieferant längst korrigiert hat
(offener Punkt oben). Neu: Endet eine Prüfung gültig, markiert sie die
offenen ungültigen und abgewiesenen Prüfungen derselben Rechnung
(Kennung des Verkäufers und Rechnungsnummer, wie bei Wiederholungen)
aus der Zeit davor als erledigt, von `check <id>`; in derselben
Transaktion wie das Ende der Prüfung (asynchron und synchron). Die Seite
der Prüfung verlinkt die gültige, die API nennt sie
(`handled.corrected_by`, OpenAPI). Markierungen von Benutzern bleiben;
eine wieder geöffnete Prüfung markiert erst die nächste gültige.
Inhaber schalten es unter „Einstellungen“ ab (`no_auto_handle`, im
Audit der Einstellungen). Keine Migration. Tests:
`TestHandledByCorrection` (Store, auch PostgreSQL: Reihenfolge,
Mandant, Benutzer-Markierung, synchron, abgeschaltet; App: API, Liste,
Seite, Einstellung). Offen: eine Korrektur mit neuer Rechnungsnummer
wird nicht erkannt.

## Verlauf der Callback-Zustellungen (2026-12-09)

Gewählt, weil bei einer neuen ERP-Anbindung die Frage „warum kam der
Callback nicht an?“ bisher nur mit dem letzten Versuch beantwortet wurde
(offener Punkt oben): ob der Empfänger erst nicht erreichbar war, dann
502 und zuletzt 401 sagte, oder wie lange er brauchte, sah niemand. Neu:
Jeder Versuch einer Zustellung wird in `callback_attempts` festgehalten
(Migration 0039): Nummer, Zeit, HTTP-Status oder keine Antwort, Fehler,
Dauer und der Zustand danach, in derselben Transaktion wie der Versuch;
die neuesten 50 je Zustellung, gelöscht mit Job oder Stapel. Eine erneute
Zustellung zählt wieder ab 1 und behält die früheren Versuche. Die Seiten
der Prüfung und des Stapels zeigen den Verlauf unter „Verlauf der
Versuche“; `GET /api/v1/jobs/{id}/callback` und
`/batches/{id}/callback` liefern den Zustand mit `history` (OpenAPI; 409
`no_callback`). Tests: `TestDeliveryAttempts` (Store, auch PostgreSQL:
Reihenfolge, verlorener Wettlauf, erneute Zustellung, Grenze, fremder
Mandant, Löschen mit dem Job), `TestRetryThenDelivered` (Callback, Dauer),
`TestPanelCallbacks` (App: Seite, API, nach erneuter Zustellung, Job ohne
Callback), OpenAPI-Tests. Offen: keine Bodies der Anfragen und Antworten.

## Eigene Testbeispiele 2026-12-09 (vierter Satz)

Drei weitere Szenarien im Profil EXTENDED als PDF unter
`tests/scenarios/` mit 15 ungültigen Varianten und genauen Regel-IDs.
Geschlossen ist damit die offene Lücke der Unterpositionen in CII:
`handwritten-zugferd-extended-pdf-shopfitting-group-sub-lines` (von Hand,
107 Positionen eines Ladenbauers für drei Filialen, je Filiale eine
Gruppenposition `LineStatusReasonCode` GROUP ohne Betrag und ihre
Unterpositionen DETAIL mit `ParentLineID`; CEN warnt nur, CII-SR-036 und
CII-SR-038). Ungültig: Gruppenpositionen mit ihren Zwischensummen, wie
FeRD sie in EXTENDED erlaubt, die EN 16931 doppelt zählt (BR-CO-10,
BR-S-08), und eine Gruppe ohne Artikelnamen (BR-25). `TestScenarios`
bettet dafür jetzt auch handgeschriebene CII-Dokumente in ein PDF ein.
Dazu zwei seltene Belegarten: eine Sammelrechnung (BT-3 385) eines
Textilservice an vier Hotels mit 224 Positionen (Lieferschein als
Positionshinweis, Woche als Positionszeitraum, Kostenstelle BT-133,
Einheiten KGM, XTY, XBG, Abzug 65 und Rahmenrabatt 104, Etiketten LA,
Expresszustellung AAT) und eine Sammelgutschrift für Waren (BT-3 262)
eines Buchgroßhändlers über Remissionen mit 150 Positionen (drei
vorausgehende Rechnungen, ISBN als GTIN, Listenpreis abzüglich
Buchhändlerrabatt BT-147/BT-148, Zahlungsart ZZZ). Nachgereicht: eine
XRechnung als PDF (Profil XRECHNUNG) eines belgischen Seminaranbieters an
ein Bundesamt im Reverse Charge, 182 Positionen je Teilnehmer und Seminar
in Tagen (DAY), dazu LH und MON, Verkäufer über die belgische
Unternehmensnummer als elektronische Adresse (EAS 0208), mit sechs
ungültigen Varianten (BR-CL-25, BR-CL-11, BR-INVOCHECK-2, BR-AE-02,
BR-DE-15, BR-CL-23). Beobachtet: ein Positionszeitraum über das Ende des
Abrechnungszeitraums (BG-14) hinaus bricht in XRechnung
PEPPOL-EN16931-R111. Weiter offen: die
EXTENDED-Regeln von FeRD; Zwischensummen in GROUP-Positionen bleiben
nach EN 16931 ein Fehler, solange invocheck EXTENDED nur gegen EN 16931
prüft.

## Eigene Testbeispiele 2026-12-09 (fünfter Satz)

Zwei weitere Szenarien als PDF unter `tests/scenarios/` mit 20
ungültigen Varianten und genauen Regel-IDs, für bisher fehlende Fälle:
`zugferd-extended-pdf-trade-fair-stands-basel-chf-not-subject-o-168-lines`
ist die erste große Rechnung nicht steuerbar (O): ein Messebauer an den
Schweizer Veranstalter, in CHF, Verkäufer nur mit Steuernummer (Schlüssel
TAX), Einheiten MTK, MTR, KWH, DAY, HUR, KMT, Gründe 64 und SH. Ungültig:
USt-ID von Verkäufer oder Käufer (BR-O-02 bis 04), Steuersatz an Position,
Abschlag oder Zuschlag (BR-O-05 bis 07), ohne Befreiungsgrund (BR-O-10),
eine Position zu 19 % (BR-O-08, BR-O-12, BR-S-01, in CII auch BR-O-11),
SFR (BR-CL-03, 04), KWHR, SHX, Zahlbetrag.
`xrechnung-2026-pdf-ev-fleet-charging-sessions-kwh-attributes-229-lines`:
229 Ladevorgänge einer kommunalen E-Flotte in KWH mit Tag als
Positionszeitraum, Ladepunkt und Kennzeichen als Artikelmerkmale (BG-32),
Kostenstelle, Gebühren in MON und MIN. Ungültig: Ladevorgang nach dem
Abrechnungszeitraum (PEPPOL-EN16931-R111), Zeitraum rückwärts (BR-30),
Merkmal ohne Wert (BR-54, in CII CII-SR-072), Positionsbetrag einen Cent
zu hoch (BR-CO-10; BR-S-08 nur in CII, UBL lässt unter 1,00 Abweichung
zu), MONTH, Grund 9, LWID, ohne Leitweg-ID. Weiter offen: die
EXTENDED-Regeln von FeRD.

## Prüfungen zuweisen (2026-12-09)

Gewählt, weil die Arbeitsliste der offenen ungültigen Prüfungen im Team
noch keinen Besitzer hatte (offener Punkt von „Prüfungen als erledigt
markieren“: „keine Zuweisung an einen Benutzer“): Bei mehreren
Sachbearbeitern wusste niemand ohne Absprache, wer welche Rechnung
klärt. Neu: Auf der Seite einer Prüfung weist jeder Benutzer sie unter
„Zuständig“ einem aktiven Benutzer des Mandanten zu (vorgewählt: sich
selbst) oder hebt die Zuweisung auf; die Seite zeigt wem, von wem und
wann. Die Liste „Prüfungen“ filtert „Zuständig“ (ich, niemand, jemand,
ein Benutzer), verlinkt „Meine offenen Prüfungen“ und nennt die
Zuständigen; CSV-Spalte `assigned_to`, Datenexport `assigned_to`. Mit
`notify.*` bekommt der Benutzer eine kurze E-Mail, wenn jemand anderes
ihm eine Prüfung zuweist (Angaben der Rechnung, Link mit
`notify.panel_url`). Per API: `PUT /api/v1/jobs/{id}/assignee` mit
`{"email"}` (400 `no_such_user`), `DELETE`, `assignee` im Job,
`assignee=<Adresse>|none|any` in der Liste (OpenAPI). Audit-Log
`job.assign`, `job.unassign`. Migration 0040 (drei Spalten der Jobs,
die Kennung des Benutzers statt der Adresse). Tests: `TestAssignJob`
(Store, auch PostgreSQL), `TestPanelAssignee`, `TestAssigneeAPI`,
`TestAssigneeMail` (App), `TestAssigned` (Mail), Datenexport. Offen:
deaktivierte Benutzer behalten ihre Prüfungen (kein automatisches
Freigeben), keine Zuweisung im Stapel oder nach Regeln (etwa je
Verkäufer).

## Zuständige je Verkäufer (2026-12-09)

Gewählt, weil die Zuweisung von Prüfungen noch Handarbeit war (offener
Punkt von „Prüfungen zuweisen“: „keine Zuweisung nach Regeln (etwa je
Verkäufer)“): In der Kreditorenbuchhaltung betreut meist jeder
Sachbearbeiter feste Lieferanten, und bisher musste jemand jede neue
ungültige Prüfung von Hand dem Richtigen geben. Neu: Ein Kontakt des
Verkäufers nennt unter „Zuständig“ einen aktiven Benutzer des Mandanten;
Prüfungen des Verkäufers, die ungültig oder abgewiesen enden und noch
niemandem gehören, werden ihm in derselben Transaktion wie ihr Ende
zugewiesen (asynchron und synchron, von `seller contact <Name>`) und
stehen damit unter „Meine offenen Prüfungen“. Die Seite „Verkäufer“
nennt den Zuständigen. Per API: `assignee` in `PUT`/`GET
/api/v1/seller-contacts` (fehlt es, bleibt der Zuständige; leer:
niemand; 400 `no_such_user`), Spalte `assignee` (auch `zuständig`) im
CSV-Import und -Export (ohne die Spalte bleiben die Zuständigen, damit
die Kreditorenliste des ERP sie nicht löscht). Ein deaktivierter
Benutzer bekommt keine Prüfungen mehr, bleibt aber genannt. Migration
0041 (`seller_contacts.assignee_id`). Tests: `TestSellerAssignee`
(Store, auch PostgreSQL), `TestSellerAssigneeApp` (Panel, API, CSV),
`TestParseSellerContactsCSV`, `TestSellerAssigneeNoMail`. Die Kontakte
gibt es dafür jetzt auch ohne `notify.*` (Panel und API); das Formular
zeigt dann nur „Zuständig“ und behält Adresse und Ausnahme. Offen: keine
E-Mail für diese Zuweisungen; keine Regeln jenseits des Verkäufers (etwa
nach Betrag).

## Verlauf einer Prüfung (2026-12-09)

Gewählt, weil eine Prüfung im Team durch viele Hände geht (zugewiesen,
Bericht gemailt, erledigt, wieder geöffnet, automatisch korrigiert),
die Seite aber nur den letzten Stand zeigte; wer wann was getan hatte,
sahen nur die Inhaber im Protokoll, und dort ohne Filter je Prüfung
(offener Punkt von „Prüfungen als erledigt markieren“: „kein Verlauf je
Prüfung“). Neu: Die Seite einer Prüfung zeigt unter „Verlauf“ das
Älteste zuerst: Eingang (Modus oder Herkunft), Beginn, Ergebnis oder
Fehler, die Ereignisse des Protokolls zu dieser Prüfung (`job.handled`
mit Notiz, `job.reopen`, `job.assign`, `job.unassign`, `report.mail`,
`share.create`, `share.revoke`, `callback.redeliver`; die neuesten 200)
und die Markierungen des Servers (korrigiert, dem Zuständigen des
Verkäufers zugewiesen). Für jeden Benutzer, ohne IP-Adressen und ohne
den Namen eines Administrators der Plattform. Per API: `GET
/api/v1/jobs/{id}/history` (OpenAPI). Gelesen aus Protokoll und Job,
keine neue Tabelle; Migration 0042 (Index `audit_log (tenant_id,
target, id)`). Tests: `TestJobHistory` (Store, auch PostgreSQL:
Reihenfolge, fremder Mandant, fremde Aktionen, Administrator,
Markierungen des Servers), `TestJobHistoryApp` (API, Seite auf Englisch
und Deutsch, fremder Schlüssel). Offen: die Markierungen des Servers
nur, solange sie gelten (ein späteres Erledigen ersetzt sie); die
Zustellversuche der Callbacks stehen weiter getrennt darunter.

## Mehrere Prüfungen auf einmal (2026-12-09)

Gewählt, weil die Arbeitsliste der offenen Prüfungen nur Prüfung für
Prüfung zu bearbeiten war (offener Punkt von „Prüfungen zuweisen“:
„keine Zuweisung im Stapel“): Nach einer Rücksendung an einen Lieferanten
oder beim Urlaub eines Sachbearbeiters musste jemand jede Prüfung
einzeln öffnen. Neu: Die Liste „Prüfungen“ hat je Zeile ein Kästchen
(„Alle auf dieser Seite auswählen“ ohne JavaScript über `select=all`)
und eine Aktion für die ausgewählten: als erledigt markieren (mit
Notiz), wieder öffnen, einem Benutzer zuweisen, Zuweisung aufheben. Die
Liste kommt mit ihren Filtern zurück und nennt „n von m geändert“; jede
Änderung steht im Protokoll wie auf der Seite der Prüfung; ein Benutzer
bekommt für alle ihm neu zugewiesenen Prüfungen eine E-Mail
(`notify.AssignedMany`). Per API: `POST /api/v1/jobs/bulk` mit
`{"action","ids","note","email"}` (bis 200), Ergebnis je Prüfung
(`done`, `unchanged`, `not_found`, `expired`, `not_done`); eine zu lange
Notiz oder ein unbekannter Benutzer (`no_such_user`) weist alles ab,
bevor sich etwas ändert (OpenAPI). Keine Migration. Tests:
`TestPanelBulk`, `TestBulkAPI` (App), `TestAssignedMany` (Mail),
OpenAPI-Tests. Statt der ausgewählten nimmt „Alle Prüfungen der Filter“
alle Treffer der Liste (höchstens 200, sonst ein Hinweis zum
Einschränken). Offen: mehr als 200 Treffer nur in Schritten (das
Löschen im Stapel kam später, siehe unten).

## Erinnerung an offene Prüfungen (2026-12-09)

Gewählt, weil die Arbeitsliste „Meine offenen Prüfungen“ nur hilft,
wenn jemand sie aufruft: Prüfungen, die der Zuständige eines Verkäufers
bekommt, werden bewusst nicht einzeln gemailt (offener Punkt von
„Zuständige je Verkäufer“: „keine E-Mail für diese Zuweisungen“), und
liegengebliebene ungültige Rechnungen kosten Skonto oder Mahnungen.
Neu: Jeder Benutzer eines Mandanten schaltet auf der Seite „Konto“ die
„Erinnerung an meine offenen Prüfungen“ ein (mit `notify.*`; Protokoll
`user.change`). Der Sweep der Benachrichtigungen mailt ihm dann an jedem
Werktag ab 06:00 UTC einmal die ihm zugewiesenen, nicht erledigten
Prüfungen im Puffer, die älteste zuerst (25 mit Rechnung, Verkäufer,
Betrag, Ergebnis, Tag der Zuweisung und Link, die übrigen gezählt), mit
dem Link auf „Meine offenen Prüfungen“; ohne offene Prüfungen nichts,
ein fehlgeschlagener Versand beim nächsten Sweep erneut. Migration 0043
(`users.reminder`). Tests: `TestReminders` (Store, auch PostgreSQL),
`TestReminderMail`, `TestReminderSweep` (Notify: Uhrzeit, Wochenende,
einmal am Tag, erledigt, deaktiviert, abgeschaltet, Fehlversand),
`TestReminderPanel` (App: Konto-Seite, ohne `notify.*`, Protokoll).
Offen: keine Zeitzone je Mandant (06:00 UTC fest); keine Erinnerung an
offene Prüfungen ohne Zuständigen (etwa an die Inhaber).

## Erinnerung an Prüfungen ohne Zuständigen (2026-12-09)

Gewählt, weil ungültige Prüfungen ohne Zuständigen (kein Zuständiger
beim Verkäufer, niemand hat sie zugewiesen) in keiner Erinnerung
auftauchten und so am leichtesten liegen blieben (offener Punkt von
„Erinnerung an offene Prüfungen“). Neu: Auf der Seite „Konto“ hat die
Erinnerung drei Stufen: keine, die eigenen offenen Prüfungen, diese und
die offenen ungültigen Prüfungen ohne Zuständigen (die 25 ältesten,
alle gezählt, Link auf die Liste
`jobs?assignee=none&handled=no&verdict=invalid`, die die Liste
„Prüfungen“ jetzt als „ohne Zuständigen“ verlinkt). Mit der dritten
Stufe kommt die Mail auch ohne eigene Prüfungen. Keine Migration
(`users.reminder` 2). Tests: `TestOpenUnassigned` (Store, auch
PostgreSQL), `TestReminderMailUnassigned`, `TestReminderSweepUnassigned`
(Notify), `TestReminderPanel` (App: drei Stufen, Protokoll, Link).
Offen: weiter keine Zeitzone je Mandant; abgewiesene Prüfungen sind
nicht dabei (wie in „Offene ungültige Prüfungen“).

## Löschen im Stapel (2026-12-09)

Geschlossen ist die offene Lücke von „Mehrere Prüfungen auf einmal“
(„kein Löschen im Stapel“): Wer Testrechnungen, doppelte Uploads oder
Prüfungen mit personenbezogenen Daten vor ihrem Ablauf loswerden musste,
löschte sie bisher einzeln. Neu: die Aktion „Löschen (mit ihren
Dateien)“ der Liste, im Panel nur mit dem zusätzlichen Häkchen „Ja,
löschen“ (sonst ein Hinweis, nichts gelöscht), mit „n von m ausgewählten
Prüfungen gelöscht“; per API `{"action":"delete"}` an `POST
/api/v1/jobs/bulk` (`done` oder `not_found`, in jedem Zustand wie
`DELETE /jobs/{id}`). Jede Löschung im Protokoll als `job.delete`.
Keine Migration. Tests: `TestBulkDelete` (App: Bestätigung, fremder
Mandant, Protokoll, API, auch PostgreSQL), `TestBulkMessage`,
OpenAPI-Tests.

## Kommentare zu Prüfungen (2026-12-09)

Gewählt, weil die Arbeit an einer ungültigen Rechnung im Team bisher
nur eine Notiz beim Erledigen kannte: Was zwischendurch geschah
(Lieferant angerufen, Gutschrift angefragt, Rückfrage beim Einkauf),
stand nirgends, und wer eine Prüfung übernahm, musste nachfragen. Neu:
Unter dem Verlauf einer Prüfung „Kommentieren“ (bis 2000 Bytes, 100 je
Prüfung); die Kommentare stehen im Verlauf mit Verfasser, bleiben bei
der Prüfung (Löschen, Archivieren und das Löschen des Mandanten nehmen
sie mit), stehen im Datenexport (`comments.json`) und im Protokoll
(`job.comment` mit der Id). Mit `notify.*` bekommt der Zuständige der
Prüfung jeden Kommentar eines anderen per E-Mail (zitiert, mit Link).
Per API: `POST /api/v1/jobs/{id}/comments` mit `{"body"}` (201, 400,
409 `too_many_comments`), `GET` liest sie (OpenAPI). Migration 0044
(`job_comments`, je Prüfung fortlaufend nummeriert). Tests:
`TestComments` (Store, auch PostgreSQL: Reihenfolge, Grenzen, fremder
Mandant, Verlauf, Export, Löschen mit der Prüfung), `TestCommentsApp`
(Panel, API, Mail an den Zuständigen, nicht an ihn selbst, Protokoll),
`TestCommented` (Mail), `TestExportAndDeleteTenant`. Offen: kein Bearbeiten oder
Löschen eines Kommentars; keine Erwähnung anderer Benutzer (@Name);
Kommentare im Stapel der Liste.

## Arbeit eines Benutzers übergeben (2026-12-09)

Gewählt, weil gesperrte Benutzer ihre Prüfungen und Verkäufer behielten
(offener Punkt von „Prüfungen zuweisen“: „deaktivierte Benutzer behalten
ihre Prüfungen“): Verließ ein Sachbearbeiter das Unternehmen, blieben
seine offenen Prüfungen bei ihm, neue ungültige Rechnungen seiner
Verkäufer wurden niemandem zugewiesen, und die Erinnerung ging an
niemanden. Neu: Die Seite „Benutzer“ zeigt je Benutzer die Spalte
„Arbeit“ (offene Prüfungen mit Link auf ihre Liste, Verkäufer) und
„Übergeben“ an einen anderen aktiven Benutzer oder an niemanden: die
nicht erledigten Prüfungen und die Zuständigkeit der Verkäufer in einer
Transaktion; erledigte bleiben. Jede Prüfung steht als Zuweisung im
Protokoll (also in ihrem Verlauf), die Übergabe als Änderung des
Benutzers; der neue Benutzer bekommt eine E-Mail mit allen Prüfungen.
Beim Sperren eines Benutzers mit Arbeit sagt die Seite das. Keine
Migration. Tests: `TestHandOverWork` (Store, auch PostgreSQL),
`TestPanelHandOver` (App). Offen: keine API; in der E-Mail höchstens 200 Prüfungen.

## Kommentare löschen (2026-12-09)

Gewählt, weil ein Kommentar mit Tippfehler, an der falschen Prüfung
oder mit personenbezogenen Daten bisher nicht mehr wegging (offener
Punkt von „Kommentare zu Prüfungen“). Neu: „Kommentar löschen“ neben
dem Kommentar im Verlauf; der Verfasser löscht seine eigenen, ein
Inhaber jeden (auch von API-Schlüsseln und ausgeschiedenen Benutzern).
Per API `DELETE /api/v1/jobs/{id}/comments/{comment}` (204, 403
`not_author` für fremde, 404): ein API-Schlüssel nur seine eigenen. Der
Text ist weg, der Verlauf bleibt Nachweis: die Löschung steht als
„Kommentar gelöscht“ im Verlauf und im Protokoll (`job.comment_delete`
mit der Id). Keine Migration. Tests: `TestDeleteComment` (Store, auch
PostgreSQL), `TestCommentDeleteApp` (Panel, Rechte, API, Verlauf,
Protokoll), OpenAPI-Tests. Offen: kein Bearbeiten; keine Erwähnungen.

## Übergeben und sperren in einem Schritt (2026-12-09)

Gewählt, weil es der offene Punkt der Übergabe war und der häufigste
Fall (jemand verlässt das Unternehmen) zwei Schritte brauchte, zwischen
denen neue Prüfungen beim Benutzer landen konnten. Neu: Im Formular
„Übergeben“ eines anderen aktiven Benutzers das Häkchen „und den
Benutzer sperren“: übergeben, sperren (Protokoll `user.change`
„disable“) und danach noch einmal übergeben, was dazwischen kam; die
Meldung nennt beides. Sich selbst sperrt ein Inhaber so nicht (400).
Keine Migration. Test: `TestPanelHandOver` (App). Offen: keine API.

## Kommentare im Stapel (2026-12-09)

Gewählt, weil ein Kommentar bisher nur an einer Prüfung ging (offener
Punkt von „Kommentare zu Prüfungen“): Betrafen zwanzig ungültige
Rechnungen eines Lieferanten dieselbe Rückfrage, musste man zwanzigmal
kommentieren. Neu: In der Stapelaktion der Liste „Kommentieren (die
Notiz als Kommentar)“ für die angehakten oder alle gefilterten
Prüfungen (höchstens 200); per API `{"action":"comment","note":...}` an
`POST /api/v1/jobs/bulk` (`done`, `not_found`, `too_many_comments`). Ein
leerer oder zu langer Text weist alles ab, bevor etwas geändert wird.
Jeder Kommentar im Verlauf und im Protokoll (`job.comment`); keine
E-Mail an Zuständige (sonst bis zu 200 gleiche Mails). Keine Migration.
Test: `TestBulkComment` (Panel, API, fremder Mandant, volle Prüfung,
Protokoll). Offen: keine Sammelmail an den Zuständigen.

## Vierte Nacht

Zeitraum: 2026-12-08 ca. 20:20 UTC bis 2026-12-09 08:45 UTC, 216 Commits
nach `7c59d66` (bis `1e886b4`), in zwei parallelen Spuren auf demselben
Branch. Der Container wurde zweimal neu gestartet (ca. 23:15 und ca.
04:00 UTC); laufende Tests, Docker-Daemon und Stacks gingen dabei verloren,
die Arbeit lief danach auf dem gepushten Stand weiter (sichtbar an
Lücken im Log und an den umnummerierten Migrationen 0031, 0034, 0038).

**Funktionen (Server, Migrationen bis 0044):**
- Batch-Prüfungen in API und Panel mit einem signierten Callback am Ende.
- E-Mail-Eingang: Postfach im Panel, Anmeldung bei Microsoft 365 und
  Google (OAuth2, rotierte Refresh-Tokens), Weiterleiten gültiger
  Rechnungen, Erkennung doppelter Rechnungen (`repeat_of`).
- Prüfprofile der Mandanten (CIUS erzwingen, Schweregrade, eigene Regeln
  in einem speicherbegrenzten Kindprozess), auch in der CLI.
- Rechnungsangaben im Bericht und Suche danach; Verkäufer-Seite mit den
  häufigsten Regelverstößen; Herkunftsfilter (direkt, Mail, Link).
- Zwei-Faktor-Anmeldung (TOTP, QR-Code, Wiederherstellungscodes),
  Pflicht je Mandant, Konto-Seite.
- Callbacks: erneut zustellen, Testzustellung, Verlauf jeder Zustellung.
- Benachrichtigungen per Mail, Wochenzusammenfassung (`GET /summary`).
- Freigabe-Links für Berichte, Einreichungs-Links für Lieferanten (Panel
  und API, mit Weiterleitung).
- Berichte an Lieferanten mailen, automatische Berichtsmails,
  Verkäuferkontakte (CSV-Import und -Export) mit verantwortlichem
  Benutzer.
- Arbeitslisten: Prüfungen als erledigt markieren (auch durch eine
  korrigierte Rechnung), zuweisen, Verlauf einer Prüfung, Massenaktionen
  (erledigen, zuweisen, löschen, kommentieren), Kommentare,
  Erinnerungsmail offener Prüfungen, Übergabe und Sperren eines
  Benutzers.
- Fairness: Prüf-Slots reihum je Mandant; Lasttest mehrerer Mandanten
  (`deploy/ha/load.sh`), Kapazität und Sizing im README.
- Deutsches Benutzerhandbuch (`docs/handbuch.md`) mit Bildschirmfotos.
- Viele neue eigene Testszenarien (auch als PDF: EXTENDED, XRechnung,
  BASIC, Gutschriften, Fremdwährung, bis 420 Zeilen).
- Reviews 66 bis 82 mit allen Befunden behoben.

**Verifiziert:**
- Verifikationslauf 2026-12-08 20:22–21:05 UTC auf `0995a27` (und vorher
  `7c59d66`): `deploy/e2e/run.sh`, `E2E_ENCRYPT=1 deploy/e2e/run.sh` und
  `deploy/ha/run.sh` alle PASS (Details oben).
- Handbuch-Läufe auf `31d12d4` (ca. 21:15 UTC): Docker-Image,
  Compose-Stack, GreenMail-E2E des Mail-Eingangs, `.deb` in debian:12,
  grün. `deploy/ha/load.sh` mit dem Mandanten-Profil auf dem HA-Stack.
- Jeder Commit: gofmt, go vet, go test (Server mit `-race`, store/jobs
  auch auf PostgreSQL). Abschluss auf `1e886b4`: `go build` und `go vet`
  in Wurzel und `server/` sauber, Szenariotests grün.

**Bekannte Lücken:**
- Nach ca. 21:15 UTC kein Docker-E2E- und kein HA-Compose-Lauf mehr; alle
  Funktionen ab Zwei-Faktor sind nur durch Go-Tests (SQLite und
  PostgreSQL) geprüft, nicht im Compose-Stack.
- OAuth2-Anmeldung bei Microsoft und Google nicht gegen echte Konten
  getestet.
- Leise Mandanten im gesättigten HA-Stack bei 1 bis 2 s synchron.
- Handbuch und Bildschirmfotos zeigen die neuen Arbeitslisten noch nicht.

**Nächste Schritte:**
1. Vollständigen Verifikationslauf wiederholen (`deploy/e2e/run.sh`, mit
   `E2E_ENCRYPT=1`, `deploy/ha/run.sh`) auf dem aktuellen Stand,
   die neuen Migrationen (bis 0044) auf PostgreSQL 13 und 17 im Stack.
2. E2E-Tests im Stack für Einreichungs-Links, Berichtsmails und
   Weiterleitungen (GreenMail).
3. Handbuch um Arbeitslisten, Kommentare und Verkäuferkontakte ergänzen.
4. OAuth2-Postfächer mit Testkonten prüfen.

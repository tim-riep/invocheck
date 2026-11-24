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
- `tenant set-buffer-ttl` in der CLI kennt `buffer.max_ttl` nicht; die
  Jobs kappen die TTL, die CLI lehnt sie aber nicht ab.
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
5. Metriken (z. B. Prometheus) für Warteschlange, Worker und Outbox.
6. Review der langen Design-Datei: Abschnitt 5 zu einer kürzeren
   Zusammenfassung verdichten.

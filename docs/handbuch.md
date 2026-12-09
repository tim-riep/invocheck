# invocheck-server: Handbuch

Dieses Handbuch richtet sich an zwei Gruppen:

- **Betreiber** installieren und betreiben den Server und legen die
  Mandanten an (Kapitel 1, 2, 5 bis 9).
- **Mandanten** (Inhaber und Mitglieder eines Mandanten) prüfen
  Rechnungen über das Panel, die API oder per E-Mail (Kapitel 3 und 4).

Der Server prüft elektronische Rechnungen (XML in UBL oder CII, PDF mit
eingebettetem XML nach ZUGFeRD oder Factur-X) gegen EN 16931 und die
jeweilige CIUS, für mehrere Mandanten. Die vollständige Referenz ist
die [README](../README.md#server) (Englisch); die API beschreibt
[docs/api.md](api.md) mit Beispielen in curl, Go und Python. Alle
Befehle dieses Handbuchs wurden gegen den aktuellen Stand ausgeführt; die
Bildschirmfotos stammen aus diesen Läufen.

In den Beispielen heißt der Mandant `acme`, der Server läuft unter
`http://localhost:8080` (Pfadmodus) und `S` steht für den Aufruf des
Programms mit seiner Konfiguration:

```bash
S="invocheck-server -config /etc/invocheck/server.yaml"
```

## Inhalt

1. [Installation](#1-installation)
2. [Erste Schritte](#2-erste-schritte)
3. [Rechnungen prüfen](#3-rechnungen-prüfen)
4. [Die Panels](#4-die-panels)
5. [Statistik und Zählregeln](#5-statistik-und-zählregeln)
6. [Aufbewahrung, Verschlüsselung und Sicherung](#6-aufbewahrung-verschlüsselung-und-sicherung)
7. [Limits](#7-limits)
8. [Metriken und Alarme](#8-metriken-und-alarme)
9. [Fehlersuche](#9-fehlersuche)

## 1. Installation

Es gibt ein Programm, `invocheck-server`, statisch gebaut (kein cgo,
keine Java-Laufzeit, kein Netzzugriff für die Prüfung). Es ist zugleich
der Server und das Verwaltungswerkzeug (Unterbefehle wie `tenant create`).
Vier Wege:

| Weg | Für | Datenbank |
|---|---|---|
| Docker (ein Container) | Test, kleine Installation | SQLite im Volume |
| Docker Compose | Gateway, zwei Worker, Messserver, MinIO, SFTP | SQLite |
| Linux-Pakete (`.deb`, `.rpm`, Tarball) | Server ohne Container, systemd | SQLite oder PostgreSQL |
| Hochverfügbar (HA) | mehrere Gateways hinter einem Load Balancer | PostgreSQL |

### 1.1 Docker

Aus dem Wurzelverzeichnis des Repositorys:

```bash
docker build -f deploy/Dockerfile -t invocheck-server .
docker volume create invocheck
docker run --rm -v invocheck:/var/lib/invocheck invocheck-server tenant create -name "Acme GmbH" acme
docker run --rm -v invocheck:/var/lib/invocheck invocheck-server apikey create acme
docker run -d --name invocheck -p 8080:8080 --read-only --tmpfs /tmp \
  -v invocheck:/var/lib/invocheck invocheck-server
curl -s http://localhost:8080/healthz          # {"status":"ok"}
```

Das Image ist `scratch` mit dem Programm unter `/invocheck-server`, es
läuft als Benutzer 65532 mit schreibgeschütztem Dateisystem. Unterbefehle
laufen auch neben dem laufenden Server:
`docker exec invocheck /invocheck-server tenant list`.

Die Konfiguration kommt aus Umgebungsvariablen (`INVOCHECK_` plus der
Schlüsselpfad in Großbuchstaben, z. B. `-e INVOCHECK_HTTP_MAX_BODY=16MiB`)
oder aus einer YAML-Datei (`-config`, eingebunden als Volume).
`deploy/server.example.yaml` listet alle Schlüssel mit ihren Vorgaben;
`invocheck-server -print-config` zeigt die wirksame Konfiguration mit
maskierten Geheimnissen.

### 1.2 Docker Compose

`deploy/docker-compose.yml` startet ein Gateway (`server`, API und Panels
auf Port 8080), zwei Worker, die die Prüfungen rechnen, einen Messserver
für die Statistik sowie MinIO und einen SFTP-Server als Speicher für die
Aufbewahrung. Nur das Gateway ist veröffentlicht, seine Metriken auf
`127.0.0.1:9100`.

```bash
export MEASUREMENT_SECRET=$(openssl rand -hex 24)
export WORKERS_SECRET=$(openssl rand -hex 24)
docker compose -f deploy/docker-compose.yml up -d --build
docker compose -f deploy/docker-compose.yml exec server /invocheck-server admin create-admin root@example.com
docker compose -f deploy/docker-compose.yml exec server /invocheck-server tenant create -name "Acme GmbH" acme
docker compose -f deploy/docker-compose.yml exec server /invocheck-server apikey create acme
```

Lässt sich `minio/minio` nicht laden (MinIO veröffentlicht keine
Community-Images mehr auf Docker Hub), ersetzt eine zweite Datei MinIO
durch `bitnamilegacy/minio` (nur für Tests):

```bash
docker compose -f deploy/docker-compose.yml -f deploy/e2e/compose.minio-legacy.yml up -d
```

Die Zugangsdaten von MinIO und SFTP sind die öffentlichen Beispiele in
`deploy/example-secrets/`; vor dem Echtbetrieb ersetzen (die README dort
erklärt, wie). Die Panels sind dann unter `http://localhost:8080/admin/`
und `http://localhost:8080/acme/panel/` erreichbar (über `localhost`
funktionieren die sicheren Cookies auch ohne TLS; sonst gehört ein
TLS-Proxy davor).

### 1.3 Linux-Pakete

Jedes Release enthält `.deb` (Debian 12+, Ubuntu 22.04+), `.rpm` (RHEL,
Rocky, Alma 9+, Fedora) und einen Tarball, für `amd64` und `arm64`.
Lokal baut `deploy/linux/package.sh 0.1.0 amd64` alle drei nach `dist/`
(braucht nur Go).

```bash
sudo apt install ./invocheck-server_0.1.0-1_amd64.deb      # oder: sudo dnf install ./invocheck-server-0.1.0-1.x86_64.rpm
sudo -u invocheck invocheck-server -config /etc/invocheck/server.yaml tenant create acme
sudo -u invocheck invocheck-server -config /etc/invocheck/server.yaml user create -role owner acme ann@example.com
sudo -u invocheck invocheck-server -config /etc/invocheck/server.yaml apikey create -name ci acme
sudo systemctl enable --now invocheck-server
curl -s http://127.0.0.1:8080/healthz
```

Das Paket legt den Systembenutzer `invocheck` an, die Konfiguration in
`/etc/invocheck/server.yaml` (bleibt bei Updates erhalten), die Daten in
`/var/lib/invocheck` und eine gehärtete systemd-Unit; Logs gehen ins
Journal (`journalctl -u invocheck-server -f`). Der Dienst wird nach der
Installation **nicht** gestartet, erst konfigurieren. Geheimnisse gehören
als `INVOCHECK_*`-Variablen in `/etc/invocheck/server.env` (0600, root).
Unterbefehle immer als Benutzer `invocheck` ausführen, damit die Datenbank
ihm gehört. Tarball, Socket-Aktivierung, Härtung, Update und Deinstallation:
[docs/install-linux.md](install-linux.md).

### 1.4 Hochverfügbarkeit

Mehrere Gateways (oder All-in-one-Prozesse) teilen sich:

| Was | Einstellung |
|---|---|
| Hauptdatenbank (Mandanten, Benutzer, Schlüssel, Warteschlange, Limits) | `database.driver: postgres`, `database.dsn` |
| Job-Puffer (Eingaben und Berichte) | `buffer.provider` (S3, SFTP oder gemeinsames Dateisystem) |
| Messdatenbank | `measurement.database` auf PostgreSQL |
| Archiv | `blob.providers` |

Ein Load Balancer ohne Sticky Sessions verteilt die Anfragen; seine
Gesundheitsprüfung fragt `/readyz`. Fällt ein Gateway aus, übernehmen die
anderen seine laufenden Jobs nach 30 Sekunden. Beispiel mit PostgreSQL,
MinIO, zwei Gateways und Caddy:

```bash
docker build -f deploy/Dockerfile -t invocheck-server .
docker compose -p invocheck-ha -f deploy/ha/compose.ha.yml up -d
deploy/ha/run.sh            # der Test dazu: tötet ein Gateway mitten im Lauf
```

Ein bestehender Einzelserver zieht mit `db copy` auf PostgreSQL um
(Server gestoppt, Datensicherung vorher):

```bash
$S db copy               # data_dir/main.db in die leere Datenbank von database.dsn
$S db copy -db measure   # data_dir/measure.db in measurement.database.dsn
```

### 1.5 Wichtige Einstellungen

| Schlüssel | Vorgabe | Bedeutung |
|---|---|---|
| `data_dir` | `/var/lib/invocheck` | Datenbanken, Puffer, Standard-Archiv |
| `http.listen` | `:8080` | Adresse des Servers |
| `http.public_url` | | z. B. `https://invocheck.example.com`; hinter einem Proxy setzen (OIDC-Rückleitung) |
| `http.trust_proxy` | | CIDRs der Reverse Proxies, deren `X-Forwarded-*` geglaubt werden |
| `tenancy.addressing` | `path` | `path`: `/acme/api/v1/...`; `subdomain`: `acme.{base_domain}/api/v1/...` |
| `role` | `all-in-one` | oder `gateway`, `worker`, `measurement` |
| `jobs.workers` | `0` | Prüfungen gleichzeitig; 0 = CPUs, 2 bis 4 |
| `buffer.ttl` | `24h` | wie lange fertige Prüfungen im Puffer bleiben |
| `http.insecure_cookies` | `false` | nur für Entwicklung über HTTP ohne `localhost` |
| `notify.smtp_host`, `notify.from` | | SMTP-Server und Absender der Benachrichtigungen per E-Mail (4.3); leer: keine |

## 2. Erste Schritte

### 2.1 Administrator und Mandant

Der erste Plattform-Administrator entsteht auf der Kommandozeile; das
Passwort wird einmal ausgegeben (oder mit `-password-stdin` gelesen):

```bash
$S admin create-admin root@example.com
```

Er meldet sich unter `/admin/login` an, legt unter **Mandanten** einen
Mandanten an (Kürzel: Kleinbuchstaben, Ziffern, Bindestrich; nicht
änderbar) und auf dessen Seite den ersten Inhaber (Passwort wird einmal
angezeigt). Dasselbe auf der Kommandozeile:

```bash
$S tenant create -name "Acme GmbH" acme
printf '%s\n' "$PASSWORT" | $S user create -password-stdin -role owner acme anna@acme.example
$S tenant list
```

![Admin-Panel: Mandantenseite](handbuch/admin-mandant.png)

### 2.2 Benutzer

Inhaber verwalten die weiteren Benutzer im Mandanten-Panel unter
**Benutzer**: anlegen (Inhaber oder Mitglied, ein Passwort wird erzeugt
und einmal angezeigt), sperren, entsperren, neues Passwort setzen.
Die Spalte **Arbeit** zählt je Benutzer die offenen Prüfungen und die
Verkäufer, für die er zuständig ist; **Übergeben** gibt beides an einen
anderen Benutzer (der eine E-Mail mit den Prüfungen bekommt) oder an
niemanden, etwa wenn jemand das Unternehmen verlässt oder im Urlaub ist.
Mit dem Häkchen **und den Benutzer sperren** wird der Benutzer in
demselben Schritt gesperrt. Ein gesperrter Benutzer behält seine Arbeit,
bis sie übergeben ist.
Mitglieder prüfen Rechnungen und sehen Prüfungen, Archiv und Statistik;
Inhaber verwalten zusätzlich Benutzer, Schlüssel, E-Mail, OIDC und
Einstellungen. Anmeldung unter `/acme/panel/login`; wer die Adresse seines
Mandanten nicht kennt, nutzt `/shared/login`, das den Mandanten aus der
Domäne der E-Mail-Adresse findet (Zuordnung im Admin-Panel unter
**Domänen**).

![Anmeldung am Mandanten-Panel](handbuch/anmeldung.png)

Jeder Benutzer mit Passwort, auch ein Administrator, ändert sein Passwort
und richtet die **Zwei-Faktor-Anmeldung** auf der Seite **Konto** ein (der
Link ist die eigene E-Mail-Adresse oben rechts): den angezeigten
QR-Code mit einer Authenticator-App (FreeOTP, Aegis, Google oder Microsoft
Authenticator) scannen oder den Schlüssel eintippen, den ersten Code
eingeben, die zehn
Wiederherstellungscodes sicher aufbewahren (sie werden nur einmal
angezeigt). Danach fragt die Anmeldung nach dem Passwort nach dem Code der
App oder einem Wiederherstellungscode. Ist beides verloren, setzt ein
Inhaber die Zwei-Faktor-Anmeldung unter **Benutzer** zurück; für Inhaber
und Administratoren geht es auf dem Server:

```bash
invocheck-server -config /etc/invocheck/server.yaml user reset-2fa acme anna@acme.example
invocheck-server -config /etc/invocheck/server.yaml user reset-2fa - root@example.com   # Administrator
```

Unter **Einstellungen** kann ein Inhaber die Zwei-Faktor-Anmeldung für
alle Benutzer mit Passwort verlangen: wer noch keine hat, sieht dann nur
noch die Seite **Konto**, bis sie eingerichtet ist. Wer sich per Single
Sign-on anmeldet, bekommt die zweite Abfrage von seinem
Identitätsanbieter, nicht von invocheck.

### 2.3 Single Sign-on (OIDC)

1. Der Administrator setzt auf der Mandantenseite **OIDC erlaubt**.
2. Beim Identity Provider (Keycloak, Entra ID, Okta, ...) einen
   vertraulichen Web-Client registrieren, mit der Rückleitungs-URI, die die
   Panel-Seite **OIDC-Anmeldung** anzeigt
   (`{public_url}/acme/panel/oidc/callback`), Ablauf „Authorization Code“,
   PKCE S256, Scopes `openid email profile`.
3. Der Inhaber trägt auf **OIDC-Anmeldung** den Issuer (die URL vor
   `/.well-known/openid-configuration`), Client-ID und -Secret ein,
   schaltet es an und speichert.

Die Anmeldeseite zeigt dann „Mit Single Sign-on anmelden“. Benutzer werden
über die E-Mail-Adresse zugeordnet; mit automatischer Anlage wird eine
unbekannte Adresse zum Mitglied; erlaubte Gruppen schränken ein. Der
Administrator kann die Passwort-Anmeldung des Mandanten abschalten.

![OIDC-Anmeldung im Mandanten-Panel](handbuch/panel-oidc.png)

### 2.4 API-Schlüssel

Inhaber legen Schlüssel unter **API-Schlüssel** an (optional mit
Gültigkeit in Tagen), oder:

```bash
$S apikey create -name erp -expires 8760h acme   # Schlüssel wird nur jetzt angezeigt
$S apikey list acme
$S apikey revoke acme 3
```

Ein Schlüssel sieht aus wie `ick_dys6htlf_vzpr…`; gespeichert wird nur
sein Hash. Ein verlorener Schlüssel lässt sich nicht wieder anzeigen:
widerrufen und neu anlegen. Jede Anfrage schickt ihn als
`Authorization: Bearer ick_...` (oder `X-API-Key: ick_...`).

![API-Schlüssel](handbuch/panel-api-schluessel.png)

## 3. Rechnungen prüfen

Jede Prüfung ist ein Job: ein Datensatz mit Eingabe, JSON- und
HTML-Bericht im Puffer, abrufbar bis zum Ablauf der Pufferzeit. Das
Ergebnis (`verdict`) ist eines von:

| Ergebnis | Bedeutung |
|---|---|
| `valid` | erfüllt EN 16931 und die CIUS, die die Rechnung nennt |
| `invalid` | erfüllt EN 16931 nicht; das ist eine erfolgreiche Prüfung (HTTP 200) |
| `reject` | erfüllt EN 16931, verletzt aber die selbst erklärte CIUS (BT-24, z. B. XRechnung): Zurückweisen empfohlen |
| `unchecked` | keine prüfbare E-Rechnung: kein XML, weder UBL noch CII, PDF ohne Rechnungs-XML |

```bash
KEY=ick_...
API=http://localhost:8080/acme/api/v1
```

### 3.1 Synchron

Die Antwort ist der Bericht:

```bash
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  --data-binary @rechnung.xml "$API/check?lang=de" | jq '{id, verdict, valid, explanation}'
```

```json
{"id": "kd6bgov35csz6zsdo6lukmjxhe", "verdict": "valid", "valid": true,
 "explanation": "Die Rechnung erfüllt EN 16931."}
```

Als HTML-Bericht, mit Upload als Formular (der Dateiname wird der Name
des Jobs), und ein PDF nach ZUGFeRD/Factur-X:

```bash
curl -sS -H "Authorization: Bearer $KEY" -H 'Accept: text/html' -F invoice=@rechnung.xml "$API/check" > bericht.html
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/pdf' \
  --data-binary @rechnung.pdf "$API/check" | jq '{verdict, container: .container.kind}'
```

Eine Prüfung, die länger als `http.sync_timeout` (60 s) dauert, endet mit
503 `sync_timeout`; für große Rechnungen den asynchronen Weg nehmen.

### 3.2 Asynchron mit Abruf

```bash
URL=$(curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  --data-binary @rechnung.xml "$API/jobs?name=rechnung.xml" | jq -r .url)
until s=$(curl -sS -H "Authorization: Bearer $KEY" "http://localhost:8080$URL" | jq -r .status);
      [ "$s" = done ] || [ "$s" = failed ]; do sleep 2; done
curl -sS -H "Authorization: Bearer $KEY" "http://localhost:8080$URL" | jq .report.verdict
curl -sS -H "Authorization: Bearer $KEY" "http://localhost:8080$URL/report.html" > bericht.html
```

`failed` heißt: der Server konnte nicht prüfen (z. B. Zeitüberschreitung
nach `jobs.check_timeout`); eine ungültige Rechnung ist `done` mit
`invalid`. Die Jobs eines Mandanten listet `GET $API/jobs` (Filter `mode`,
`state`, `verdict`, Blättern mit `before=`). `q=` sucht in Rechnungsnummer,
Verkäufer, Käufer und Dateiname (ohne Groß-/Kleinschreibung), z. B.
`"$API/jobs?q=RE-2026-0001"`; jeder geprüfte Job nennt unter `invoice`
Nummer, Datum, Art, Währung, Verkäufer, Käufer und fälligen Betrag der
Rechnung, bis er abläuft.

### 3.3 Asynchron mit Callback

Der Mandant braucht zuerst ein Callback-Geheimnis (Panel **Callback-Geheimnis**
oder `$S tenant set-callback-secret acme`). Wenn der Job fertig ist,
schickt der Server ihn per POST an die angegebene URL, signiert mit
HMAC-SHA256:

```bash
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  -H 'X-Callback-Url: https://erp.example.com/hooks/invocheck' \
  --data-binary @rechnung.xml "$API/jobs"
```

Die Anfrage trägt `X-Invocheck-Job`, `X-Invocheck-Attempt`,
`X-Invocheck-Timestamp` und `X-Invocheck-Signature: v1=<hex>`, die
HMAC-SHA256 über `"<timestamp>.<body>"`. Prüfen in der Shell (`body` ist
der rohe Body):

```bash
printf '%s.' "$TS" | cat - body | openssl dgst -sha256 -hmac "$SECRET"
```

Beispiele in Go, Python und Node.js: [docs/api.md](api.md#callbacks).
Der Empfänger antwortet schnell mit 2xx; sonst wiederholt der Server nach
30 s, 2 min, 10 min, 30 min, 2 h, 6 h, 12 h und 24 h (`callback.schedule`)
und gibt danach auf. Callback-Ziele müssen öffentliche `https`-Adressen
sein (Schutz vor Anfragen ins interne Netz); Ausnahmen regeln
`callback.allow_networks`, `callback.allow_private` und
`callback.allow_insecure`. `$S tenant set-callback-hosts acme hooks.acme.example`
beschränkt die Ziele eines Mandanten.

War der Empfänger länger weg als die Wiederholungen, stellt
`curl -X POST -H "Authorization: Bearer $KEY" $BASE/api/v1/jobs/$ID/callback`
(bei Stapeln `/batches/$ID/callback`) den Callback erneut zu, mit allen
Wiederholungen, solange die Prüfung im Puffer liegt; im Panel geht das
auf der Seite **Callbacks** (Liste nach Zustand) und auf der Seite der
Prüfung.

Warum ein Callback fehlschlug, zeigt die Seite der Prüfung (oder des
Stapels) unter „Verlauf der Versuche“: jeder Versuch mit Zeit, HTTP-Status
oder „keine Antwort“, Fehler, Dauer und was danach geschah, der neueste
zuerst (höchstens 50). Per API:
`curl -H "Authorization: Bearer $KEY" $BASE/api/v1/jobs/$ID/callback`
(bei Stapeln `/batches/$ID/callback`) liefert den Zustand mit `history`.

Vor dem ersten Callback-Job lässt sich der Empfänger testen: Auf der Seite
**Callbacks** unter „Empfänger testen“ die URL eingeben, oder
`curl -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{"url":"https://erp.example.com/hook"}' $BASE/api/v1/callbacks/test`.
Der Server sendet sofort eine signierte Testzustellung (Kopfzeile
`X-Invocheck-Test`, Body mit `"event":"test"`, keine Wiederholung) und
zeigt Status, Dauer, Fehler und das Gesendete mit Signatur. Fünf Tests
auf einmal, danach einer je Minute; Audit-Log `callback.test`.

### 3.4 Stapel (Batch)

Viele Rechnungen auf einmal, als ZIP oder Formular mit mehreren Dateien;
jede `.xml`- und `.pdf`-Datei wird ein eigener Job:

```bash
B=$(curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/zip' \
  --data-binary @maerz.zip "$API/batches?name=maerz.zip&lang=de" | jq -r .url)
until [ "$(curl -sS -H "Authorization: Bearer $KEY" "http://localhost:8080$B" | jq -r .status)" = done ]; do sleep 2; done
curl -sS -H "Authorization: Bearer $KEY" "http://localhost:8080$B" | jq -c .counts
curl -sS -H "Authorization: Bearer $KEY" "http://localhost:8080$B/results.csv" > maerz.csv
curl -sS -H "Authorization: Bearer $KEY" "http://localhost:8080$B/report.html" > maerz.html

curl -sS -H "Authorization: Bearer $KEY" -F files=@a.xml -F files=@b.pdf "$API/batches"   # als Formular
```

```json
{"files":35,"queued":0,"running":0,"done":35,"failed":0,"expired":0,"valid":7,"invalid":28,
 "verdicts":{"invalid":28,"valid":7},"countable":4,"duplicates":29,"not_countable":2}
```

`results.csv` hat eine Zeile je Datei (Name, Job, Ergebnis, Format,
Fehler, Warnungen, zählbar, Duplikat von), `summary.json` die Befunde nach
Regel, `report.html` eine Übersicht mit Links zu den Einzelberichten. Mit
`callback_url` kommt genau ein Callback, wenn die letzte Datei fertig ist
(Kopfzeile `X-Invocheck-Batch`). Grenzen: `jobs.batch_max_files` (500
Dateien), `jobs.batch_max_bytes` (512 MiB entpackt), jede Datei höchstens
`http.max_body`; der Stapel muss ganz in die Warteschlange und in das
restliche Tageskontingent passen. Im Panel: **Stapel**.

![Ergebnis eines Stapels im Panel](handbuch/panel-stapel-ergebnis.png)

### 3.5 E-Mail-Eingang

Der Server holt Rechnungen aus einem IMAP-Postfach des Mandanten. Ein
Inhaber richtet es auf der Panel-Seite **E-Mail** ein:

- **Postfach (IMAP):** Server, Port (993 mit TLS oder 143 mit STARTTLS),
  Benutzer, Passwort oder OAuth2 (Access-Token oder Refresh-Token mit
  Token-URL, Client-ID und -Secret), Ordner (`INBOX`), Ordner der
  erledigten Mails (`invocheck-done`, wird angelegt), Abfrageintervall in
  Minuten (mindestens `mail.min_interval`).
- **Antworten (SMTP):** an niemanden, an den Absender (`Reply-To`, sonst
  `From`) oder an eine feste Adresse; SMTP-Server (leer: der IMAP-Server
  mit derselben Anmeldung) und Absenderadresse.

Bei jeder Abfrage wird jeder Anhang `*.xml` oder `*.pdf` ein eigener Job;
die Mail wandert in den Ordner der erledigten Mails. Sind alle Prüfungen
einer Mail fertig, geht die Antwort hinaus: eine Zeile je Rechnung
(Ergebnis, Format, Prüfungs-ID) und die HTML-Berichte als Anhang.
Automatische Mails (`Auto-Submitted`, Listen, `Precedence: bulk`,
Unzustellbarkeitsmeldungen) werden dem Absender nicht beantwortet; an
eine feste Adresse geht die Antwort auch für automatische Mails, aber nie
für Antworten und Unzustellbarkeitsmeldungen. Ist die Warteschlange voll
oder das Tageskontingent verbraucht, bleibt die Mail für die nächste Abfrage liegen. Passwörter
und Tokens sind nur schreibbar und werden mit Verschlüsselung (Kapitel
6.2) versiegelt gespeichert. Mailserver müssen öffentlich und mit TLS
erreichbar sein, außer `mail.allow_private` / `mail.allow_insecure`
(nur Entwicklung); `mail.enabled: false` schaltet die Funktion ab.

**Weiterleiten:** Unter **Weiterleiten** wählt der Inhaber „die gültigen
Rechnungen“ oder „jede geprüfte Rechnung, mit ihrem Bericht“ und eine
Adresse, etwa den Eingang der Kreditorenbuchhaltung oder des
ERP-Systems. Sind alle Prüfungen einer Mail fertig, schickt der Server
die Rechnungsdateien unverändert dorthin, mit einer Zeile je Rechnung
(Ergebnis, Prüfungs-ID, angehängt oder nicht); `Reply-To` ist der
ursprüngliche Absender. Ohne passende Rechnung wird nichts gesendet
(„nichts weiterzuleiten“). Die Adresse des Postfachs selbst ist als Ziel
nicht erlaubt. Bei „die gültigen Rechnungen“ geht dieselbe
Rechnungsdatei nur einmal hinaus; eine Rechnung mit derselben Nummer,
aber anderem Inhalt (etwa eine Korrektur) wird weitergeleitet und als
Wiederholung markiert. Die Tabelle „Letzte Mails“ zeigt den Stand je Mail.

**Mit Microsoft 365 oder Google verbinden:** Hat der Betreiber unter
`mail.oauth` eine App bei Microsoft bzw. Google hinterlegt, zeigt die
Seite die Knöpfe **Mit Microsoft 365 verbinden** und **Mit Google
verbinden**. Der Inhaber meldet sich beim Anbieter an und erlaubt den
Zugriff; der Server speichert das Refresh-Token (versiegelt), trägt
IMAP- und SMTP-Server des Anbieters und die angemeldete Adresse als
Benutzer ein. Ordner, Intervall und Antworten bleiben; ein neues
Postfach ist danach noch aus: Ordner prüfen, **E-Mail-Eingang an**
setzen, speichern. Für ein freigegebenes Postfach den Benutzernamen
danach auf dessen Adresse ändern. Ein vom Anbieter erneuertes
Refresh-Token speichert der Server selbst.

Für den Betreiber: je Anbieter eine App registrieren, mit genau einer
Weiterleitungs-URI für alle Mandanten, `http.public_url` +
`/shared/mail/oauth` (Subdomain-Modus: `https://<base_domain>/mail/oauth`;
der Start schreibt sie ins Log). Microsoft (Entra ID, Plattform „Web“):
delegierte Berechtigungen `IMAP.AccessAsUser.All` und `SMTP.Send`
(Office 365 Exchange Online), `offline_access`, `openid`, `email`.
Google (OAuth-Client „Webanwendung“): Bereich
`https://mail.google.com/`.

```yaml
mail:
  oauth:
    microsoft:
      client_id: 00000000-0000-0000-0000-000000000000
      client_secret_file: /run/secrets/ms_client_secret
```

![E-Mail-Einstellungen](handbuch/panel-email.png)

Unter **Letzte Mails** stehen die abgeholten Mails mit ihren Prüfungen und
dem Stand der Antwort:

![Letzte Mails mit Prüfungen und Antwort](handbuch/panel-email-eingang.png)

### 3.6 Fehlercodes der API

Fehler sind JSON `{"error":{"code","message"}}`; Programme werten `code`
aus. Jede 429- und 503-Antwort hat `Retry-After` in Sekunden.

| Status | Code | Bedeutung |
|---|---|---|
| 401 | `unauthorized` | kein oder unbekannter Schlüssel |
| 403 | `key_unusable` | Schlüssel widerrufen oder abgelaufen |
| 404 | `not_found` | unbekannter Mandant, Job eines anderen Mandanten, Schlüssel eines anderen Mandanten |
| 410 | `expired` | Job ist aus dem Puffer gelaufen |
| 413 | `too_large`, `batch_too_large` | über `http.max_body`, dem Upload-Limit des Mandanten oder den Stapelgrenzen |
| 415 | `unsupported_media_type` | anderer Content-Type als XML, PDF, Formular (Stapel: ZIP) |
| 429 | `queue_full`, `tenant_queue_full`, `daily_quota`, `tenant_rate_limited`, `rate_limited`, `too_many_checks` | Warteschlange voll, Kontingent oder Rate erschöpft |
| 503 | `sync_timeout`, `busy`, `no_worker`, `unavailable` | Prüfung zu lang, zu viele Uploads gleichzeitig, kein Worker, Datenbank nicht erreichbar |

### 3.7 Prüfprofil

Ein Eigentümer legt im Panel unter **Prüfprofil** (oder per API mit
`GET`/`PUT`/`DELETE /api/v1/profile` und `/api/v1/profile/rules`) fest,
wie die Rechnungen des Mandanten beurteilt werden, bei jeder Prüfung
(Hochladen, API, Jobs, Stapel, E-Mail):

- **CIUS**: wird geprüft, wenn die Rechnung keine (oder nur EN 16931)
  nennt, mit „Immer diese CIUS“ auch statt der genannten, z. B. immer
  XRechnung. Eine Rechnung, die XRechnung nicht nennt, verstößt dann
  gegen BR-DE-21.
- **Schweregrade**: eine Regel je Zeile, z. B. `BR-DE-15 warning`.
  Erhöhen geht für jede Regel, herabsetzen nur für Regeln einer CIUS,
  von invocheck und eigene Regeln, nie für EN 16931.
- **Eigene Regeln**: eine XSLT-Datei, die das BillingDocument liest und
  SVRL ausgibt, oder ein ISO-Schematron (pattern, rule, assert, report,
  let, value-of, name), höchstens 1 MiB. Sie werden beim Hochladen
  kompiliert und erprobt und laufen in einer Sandbox (kein `document()`,
  `doc()`, keine Importe, Dateien oder Netz, höchstens 5 Sekunden). Ihre
  Fehler ergeben das Urteil „Ablehnung empfohlen“.

Jede Änderung steht im Audit-Log (`profile.*`, mit altem und neuem
Wert). Bericht und JSON (`profile`, `originalSeverity`) zeigen, welches
Profil galt und welche Schweregrade es geändert hat. Eine Änderung wirkt
nach spätestens 5 Sekunden auf allen Gateways.

## 4. Die Panels

Beide Panels sind auf Deutsch oder Englisch (nach der Browsersprache,
sonst der Sprache des Mandanten), funktionieren ohne JavaScript, auf dem
Telefon und im dunklen Farbschema.

### 4.1 Mandanten-Panel (`/acme/panel/`)

| Seite | Wer | Inhalt |
|---|---|---|
| Übersicht | alle | Prüfungen nach Status und Ergebnis, Verlauf der letzten 14 Tage, die letzten zehn Prüfungen, Limits und Verbrauch, die drei Verkäufer mit den meisten Problemen |
| Rechnung prüfen | alle | eine Datei hochladen; sie wird sofort geprüft und der Bericht angezeigt |
| Prüfungen | alle | der Puffer mit Suche (Rechnungsnummer, Verkäufer, Käufer, Dateiname) und Filtern (auch nach Eingang: API oder Panel, E-Mail, Einreichungs-Link; und „Wiederholungen“: Rechnungen mit derselben Kennung des Verkäufers und Nummer wie eine frühere Prüfung, mit Link auf die erste; „Bearbeitung“: offen oder erledigt; „Zuständig“), je Zeile Nummer, Verkäufer und fälliger Betrag; die gefilterte Liste als CSV (höchstens 10.000, neueste zuerst); je Prüfung die Angaben der Rechnung, Rechnung, JSON- und HTML-Bericht, Freigabe-Links und Bericht per E-Mail (4.1), löschen |
| Verkäufer | alle | die Verkäufer der geprüften Rechnungen im Puffer mit ihren Prüfungen nach Ergebnis und dem Anteil ungültiger oder abgewiesener, die schlechtesten zuerst; Suche, CSV; je Verkäufer ein Link auf seine Prüfungen; die Kontakte der Verkäufer mit dem Zuständigen (4.1, die Adressen nur mit `notify.*`) |
| Stapel | alle | ZIP oder mehrere Dateien hochladen; Ergebnis je Datei, CSV, JSON, Zusammenfassung |
| Archiv | alle | archivierte Prüfungen (siehe 6.1) mit Download |
| Statistik | alle | die eigenen Zahlen (Kapitel 5), CSV-Export |
| Callbacks | alle | die Callbacks der Prüfungen und Stapel nach Zustand (fehlgeschlagen, wird zugestellt, zugestellt) mit Versuchen und letztem Fehler; erneut zustellen, Empfänger testen (3.3) |
| API | alle | die API-Referenz mit der Basis-URL des Mandanten |
| Konto | alle | eigenes Passwort ändern, Zwei-Faktor-Anmeldung einrichten oder ausschalten, neue Wiederherstellungscodes (2.2), Erinnerung an die eigenen offenen Prüfungen (auf Wunsch mit den ungültigen ohne Zuständigen) |
| Benutzer, API-Schlüssel, Callback-Geheimnis | Inhaber | siehe Kapitel 2 und 3.3 |
| Einreichungs-Links | Inhaber | Links, über die Lieferanten ohne Konto Rechnungen einreichen (4.1) |
| E-Mail | Inhaber | E-Mail-Eingang (3.5) |
| OIDC-Anmeldung | Inhaber | Single Sign-on (2.3), wenn der Administrator es erlaubt |
| Einstellungen | Inhaber | Sprache der Berichte, Pufferzeit (`48h`, `7d`; höchstens `buffer.max_ttl`), Zwei-Faktor-Pflicht (2.2), Empfänger der Benachrichtigungen (4.3), Wochenbericht und Testmail, Erledigung durch korrigierte Rechnungen |
| Protokoll | Inhaber | das Audit-Log des Mandanten |
| Datenexport | Inhaber | alle Daten des Mandanten als ZIP (DSGVO) |

![Übersicht](handbuch/panel-uebersicht.png)

![Prüfungen](handbuch/panel-pruefungen.png)

Eine geprüfte Rechnung mit eingebettetem HTML-Bericht; jeder Befund nennt
Regel, Quelle, Fundstelle und Zeile:

![Prüfbericht im Panel](handbuch/panel-bericht.png)

![Stapel](handbuch/panel-stapel.png)

![Archiv](handbuch/panel-archiv.png)

**Verkäufer.** Die Seite „Verkäufer“ zeigt, welche Lieferanten die
fehlerhaften Rechnungen schicken: je Verkäufer (Name aus BT-27, so wie
geschrieben) die Prüfungen im Puffer, gültig, ungültig, abgewiesen, nicht
geprüft, den Anteil ungültiger oder abgewiesener, die drei am häufigsten
verletzten Regeln (etwa `BR-DE-15 (4)`) und die letzte Prüfung.
Ein Klick auf den Namen oder eine Zahl zeigt seine Prüfungen; von dort
lässt sich der Bericht mit einem Freigabe-Link an den Lieferanten
schicken. Per API: `GET /api/v1/sellers` und `GET /api/v1/jobs?seller=…`.

**Erledigt markieren.** Auf der Seite einer fertigen Prüfung markiert
jeder Benutzer sie unter „Bearbeitung“ als erledigt, optional mit einer
Notiz (etwa „an den Lieferanten zurückgeschickt“), und öffnet sie bei
Bedarf wieder; die Seite zeigt, wer sie wann markiert hat. Der Link
„Offene ungültige Prüfungen“ auf der Seite „Prüfungen“ ist die
Arbeitsliste der Kreditorenbuchhaltung; die CSV hat die Spalten
`handled_at`, `handled_by`, `handled_note`. Per API: `PUT
/api/v1/jobs/{id}/handled` mit `{"note":"…"}`, `DELETE` öffnet wieder,
`GET /api/v1/jobs?handled=false` listet die offenen. Beides steht im
Protokoll (`job.handled`, `job.reopen`).

**Korrigierte Rechnungen.** Schickt der Lieferant die Rechnung
korrigiert noch einmal (gleiche Kennung des Verkäufers und
Rechnungsnummer), markiert die gültige Prüfung die offenen ungültigen
Prüfungen dieser Rechnung als erledigt; die Seite der ungültigen
Prüfung verlinkt die gültige („korrigiert durch die gültige Prüfung“),
die API nennt sie in `handled.corrected_by`. Von Hand markierte
Prüfungen behalten ihre Markierung. Inhaber schalten das unter
„Einstellungen“ ab.

**Zuweisen.** Auf der Seite einer Prüfung weist jeder Benutzer sie unter
„Zuständig“ einem aktiven Benutzer des Mandanten zu (vorgewählt: sich
selbst) oder hebt die Zuweisung auf; die Seite zeigt, wer sie wem wann
zugewiesen hat. Die Seite „Prüfungen“ filtert „Zuständig“ (ich,
niemand, jemand oder ein Benutzer), verlinkt „Meine offenen Prüfungen“
(mir zugewiesen und nicht erledigt) und nennt die Zuständigen in der
Liste; die CSV hat die Spalte `assigned_to`. Per API: `PUT
/api/v1/jobs/{id}/assignee` mit `{"email":"…"}`, `DELETE` hebt auf,
`GET /api/v1/jobs?assignee=…` (Adresse, `none`, `any`) filtert. Beides
steht im Protokoll (`job.assign`, `job.unassign`). Mit `notify.*`
bekommt ein Benutzer, dem jemand anderes eine Prüfung zuweist, eine
kurze E-Mail mit den Angaben der Rechnung und dem Link. Ein deaktivierter
Benutzer behält seine Prüfungen, bis jemand sie neu zuweist.

**Erinnerung.** Mit `notify.*` schaltet jeder Benutzer auf der Seite
„Konto“ unter „Erinnerung an meine offenen Prüfungen“ eine E-Mail ein:
an jedem Werktag (Montag bis Freitag) ab 06:00 UTC einmal die ihm
zugewiesenen, noch nicht erledigten Prüfungen im Puffer, die älteste
zuerst (die 25 ältesten mit Rechnungsnummer, Verkäufer, Betrag,
Ergebnis, Tag der Zuweisung und Link, die übrigen gezählt), dazu der
Link auf „Meine offenen Prüfungen“. Ohne offene Prüfungen kommt nichts.
Die Einstellung ist die eigene des Benutzers (Protokoll `user.change`),
standardmäßig aus, und gilt auch, wenn die Benachrichtigungen des
Mandanten an niemanden gehen. Die dritte Wahl, „Diese und die offenen
ungültigen Prüfungen ohne Zuständigen“, nennt zusätzlich die ungültigen,
nicht erledigten Prüfungen, die niemandem zugewiesen sind (die 25
ältesten, alle gezählt, mit Link auf diese Liste), und kommt dann auch
ohne eigene Prüfungen. Dieselbe Liste verlinkt die Liste „Prüfungen“
als „ohne Zuständigen“.

**Verlauf.** Die Seite einer Prüfung zeigt unter „Verlauf“, was mit ihr
geschah, das Älteste zuerst: Eingang (und auf welchem Weg), Beginn,
Ergebnis oder Fehler, und was Benutzer und API-Schlüssel mit ihr taten
(erledigt mit Notiz, wieder geöffnet, zugewiesen, Zuweisung aufgehoben,
Bericht gemailt, Freigabe-Link erstellt oder widerrufen, Callback
erneut zugestellt), dazu die Markierungen des Servers selbst (korrigiert
durch die gültige Prüfung, dem Zuständigen des Verkäufers zugewiesen).
Ein Administrator der Plattform wird nicht namentlich genannt, IP-Adressen
fehlen. Per API: `GET /api/v1/jobs/{id}/history`.

**Kommentare.** Unter dem Verlauf hält „Kommentieren“ fest, was
geschah oder geschehen soll, etwa „Gutschrift beim Lieferanten
angefragt“ (bis 2000 Bytes, 100 je Prüfung). Kommentare stehen im
Verlauf mit Verfasser und Zeit, bleiben bei der Prüfung und gehen mit ihr
(gelöscht oder archiviert ohne Kommentare); der Datenexport enthält sie
(`comments.json`). Ist die Prüfung jemandem zugewiesen, bekommt dieser
mit `notify.*` jeden Kommentar eines anderen per E-Mail. Per API: `POST
/api/v1/jobs/{id}/comments` mit `{"body"}`, `GET` liest sie.
„Kommentar löschen“ neben einem Kommentar entfernt ihn: der Verfasser
seine eigenen, ein Inhaber jeden; ein API-Schlüssel löscht nur seine
eigenen (`DELETE /api/v1/jobs/{id}/comments/{comment}`). Der Text ist
dann weg, im Verlauf und im Protokoll steht „Kommentar gelöscht“.

**Mehrere Prüfungen auf einmal.** Die Liste „Prüfungen“ hat je Zeile
ein Kästchen („Alle auf dieser Seite auswählen“ hakt die Seite ab) und
darüber eine Aktion für die ausgewählten oder, angehakt, für alle
Prüfungen der Filter (höchstens 200): als erledigt markieren (mit
Notiz), wieder öffnen, einem Benutzer zuweisen, die Zuweisung
aufheben oder mit ihren Dateien löschen (nur mit dem zusätzlichen
Häkchen „Ja, löschen“; nicht rückgängig zu machen, im Protokoll als
`job.delete`). Danach steht die Liste mit denselben Filtern wieder da und
nennt, wie viele Prüfungen sich geändert haben; ein Benutzer bekommt für
alle ihm neu zugewiesenen Prüfungen eine einzige E-Mail. Per API: `POST
/api/v1/jobs/bulk` mit `{"action":"handle","ids":["…"],"note":"…"}`
(`reopen`, `assign` mit `email`, `unassign`, `delete`; bis 200 Prüfungen) nennt je
Prüfung das Ergebnis (`done`, `unchanged`, `not_found`, `expired`,
`not_done`).

**Bericht teilen.** Auf der Seite einer fertigen Prüfung erstellt jeder
Benutzer einen Freigabe-Link (gültig 1 bis 365 Tage, Vorgabe 30, nie
länger als die Prüfung aufbewahrt wird). Wer den Link hat, sieht den
HTML-Bericht samt Rechnung ohne Konto, etwa der Lieferant, der die
Rechnung korrigieren soll. Der Link wird nur einmal angezeigt; die Liste
zeigt seinen Anfang, wer ihn erstellt hat, Ablauf und Aufrufe, und
„Widerrufen“ beendet ihn sofort. Per API: `POST /api/v1/jobs/{id}/shares?days=14`.

**Bericht an den Lieferanten mailen.** Ist der SMTP-Server der
Plattform eingerichtet (`notify.*`), sendet jeder Benutzer auf der Seite
einer fertigen Prüfung unter „Bericht per E-Mail senden“ das Ergebnis an
den Lieferanten. Vorgeschlagen ist die Adresse aus dem Kontakt des
Verkäufers (siehe unten), sonst die E-Mail-Adresse des Verkäufers aus
der Rechnung; Sprache (Deutsch oder Englisch) und eine eigene Nachricht
sind wählbar. Die Mail nennt Rechnung, Ergebnis und die Fehler, hat den
HTML-Bericht im Anhang, und Antworten gehen an den Benutzer. Je Mandant
gehen höchstens 50 solche Mails am Tag, je Prüfung 10; die Seite der
Prüfung listet sie. Ein Inhaber kann der Mail einen neuen
Einreichungs-Link für die korrigierte Rechnung anfügen (90 Tage, bei
ungültigen Prüfungen vorausgewählt); geht die Mail nicht raus, wird der
Link wieder gelöscht. Per API: `POST /api/v1/jobs/{id}/mail` mit
`{"to":"…"}`, mit Link `{"to":"…","submit_link":true}`.

**Automatisch an den Lieferanten.** Unter „Einstellungen“ schalten
Inhaber „Automatische Berichte an Lieferanten“ ein: Dann geht der Bericht
jeder ungültigen Rechnung, die per API kommt oder im Panel hochgeladen
wird, innerhalb einer Minute an die Adresse des Verkäufers (aus seinem
Kontakt, sonst aus der Rechnung), wahlweise mit Einreichungs-Link und mit einer Adresse für die
Antworten der Lieferanten (etwa die der Kreditorenbuchhaltung). Nicht
gesendet werden Rechnungen des E-Mail-Eingangs und der
Einreichungs-Links, Wiederholungen, Rechnungen ohne Adresse und
Verkäufer, deren Kontakt sie ausnimmt; die Seite der Prüfung sagt, was
geschah. Die Mails zählen gegen dieselben 50 am Tag.

**Kontakte der Verkäufer.** Viele Rechnungen nennen keine Adresse des
Verkäufers oder nur die des Vertriebs. Auf der Seite „Verkäufer“ hat
deshalb jeder Verkäufer „Kontakt hinterlegen“: eine
eigene Adresse für die Berichte (leer: die aus der Rechnung) und
wahlweise „Von den automatischen Berichten ausnehmen“, dazu unter
„Zuständig“ ein aktiver Benutzer: Prüfungen des Verkäufers, die
ungültig oder abgewiesen enden, werden ihm sofort zugewiesen (von
„seller contact <Name>“, ohne E-Mail) und stehen unter „Meine offenen
Prüfungen“; schon zugewiesene Prüfungen und deaktivierte Benutzer
bleiben außen vor. Ohne `notify.*` zeigt das Formular nur „Zuständig“.
Der Verkäufer ist
der Name aus seinen Rechnungen (BT-27); Groß- und Kleinschreibung und
Leerzeichen zählen nicht. Der Abschnitt „Kontakte der Verkäufer“ unten
auf der Seite listet, ändert und löscht sie; Mitglieder und Inhaber
dürfen das, das Audit-Log hält es fest. Per API: `PUT
/api/v1/seller-contacts` mit
`{"seller":"Lieferant GmbH","email":"buchhaltung@lieferant.example"}`
(mit `"auto_mail":false` ausgenommen, mit `"assignee":"anna@firma.example"`
zuständig; ohne `assignee` bleibt der Zuständige, leer heißt niemand),
`GET` listet, `DELETE
/api/v1/seller-contacts/{id}` löscht; `POST /api/v1/jobs/{id}/mail` ohne
`to` sendet an den Kontakt, sonst an die Adresse aus der Rechnung.

Viele Kontakte auf einmal, etwa die Lieferanten aus den
Kreditorenstammdaten des ERP, kommen über „Aus CSV-Datei importieren“
im selben Abschnitt: eine CSV-Datei mit Kopfzeile, die die Spalten
`seller` (oder `name`, `Verkäufer`), `email` (oder `E-Mail`, `Adresse`),
`auto_mail` (oder `automatisch`; ja/nein, leer ja) und `assignee`
(oder `zuständig`: Adresse eines aktiven Benutzers, leer niemand; ohne
die Spalte bleiben die Zuständigen) nennt, getrennt
durch Komma, Semikolon oder Tabulator; andere Spalten zählen nicht.
Bestehende Kontakte derselben Verkäufer werden ersetzt, andere bleiben.
Lässt sich eine Zeile nicht lesen, wird nichts importiert, und die Seite
nennt die Zeilen. „Kontakte als CSV-Datei“ lädt sie im selben Format
herunter, zum Bearbeiten und erneuten Import. Per API: `POST
/api/v1/seller-contacts/import` mit der Datei (`text/csv`), `GET
/api/v1/seller-contacts?format=csv`.

**Einreichungs-Links.** Ein Inhaber erzeugt auf der Seite
„Einreichungs-Links“ je Lieferant einen Link (gültig 1 bis 730 Tage,
Vorgabe 90; er wird nur einmal angezeigt) und schickt ihn dem
Lieferanten. Unter `https://invocheck.example.com/acme/submit/icu_…`
lädt der Lieferant ohne Konto eine Rechnung (XML oder PDF) hoch und sieht
sofort das Ergebnis und einen Link auf den Prüfbericht (ein
Freigabe-Link, 30 Tage gültig). Die Prüfung erscheint beim Mandanten
unter „Prüfungen“ wie eine eigene (Eingang „über einen
Einreichungs-Link“) und zählt gegen sein Tageskontingent. Die Liste
zeigt je Link die Uploads und den letzten Upload; „Löschen“ beendet ihn
sofort Per API: `POST /api/v1/submit-links` mit
`{"name":"Bolt GmbH","days":90}` (die Antwort enthält den Link einmal),
`GET /api/v1/submit-links`, `DELETE /api/v1/submit-links/{id}`.

**Weiterleitung der Einreichungen.** Ist ein SMTP-Server der Plattform
eingerichtet (`notify.*`), nennt ein Link optional eine Adresse, etwa den
Posteingang der Kreditorenbuchhaltung („Gültige Rechnungen weiterleiten
an“, beim Anlegen oder später in der Liste; leer beendet sie). Jede
gültige Rechnung, die über den Link hochgeladen wird, geht so dorthin, wie
sie eingereicht wurde, mit Nummer, Datum, Verkäufer, Käufer und Betrag im
Text; `Reply-To` ist die Adresse des Verkäufers aus der Rechnung.
Ungültige Rechnungen gehen nicht weiter, und dieselbe Rechnungsdatei, die
schon einmal weitergeleitet wurde (auch vom E-Mail-Eingang), nicht noch
einmal. Der Lieferant sieht, ob seine Rechnung weitergegeben wurde; die
Seite der Prüfung zeigt die Weiterleitung. Scheitert der Versand, wird er
nach 1, 5, 15 Minuten, 1 und 4 Stunden erneut versucht. Per API:
`forward_to` beim Anlegen, `PATCH /api/v1/submit-links/{id}` mit
`{"forward_to":"…"}`. Audit-Log `submit_link.forward`.

### 4.2 Admin-Panel (`/admin/`)

| Seite | Inhalt |
|---|---|
| Server | Mandanten, Warteschlange, laufende Prüfungen, Datenbanktreiber, periodische Aufgaben |
| Mandanten | Liste, anlegen, sperren, entsperren |
| Mandant | Inhaber anlegen; Name, gesperrt, Passwort-Anmeldung, OIDC erlaubt, Obergrenze der Pufferzeit, Aufbewahrung (Tage, Speicher), Limits; Export und Löschen |
| Statistik | alle Mandanten, nach Tag, Woche, Monat; Diagramme, CSV |
| Messung | Ausgang (Outbox) der Messereignisse |
| Worker | die Worker eines Gateways: erreichbar, Last, Fehler |
| Speicher | Archivbelegung je Mandant und Speicher, verschlüsselt ja/nein, neu zählen |
| Domänen | E-Mail-Domäne → Mandant für den gemeinsamen Einstieg `/shared/` |
| Protokoll | Audit-Log der Plattform und aller Mandanten |

![Admin-Panel: Server](handbuch/admin-server.png)

![Admin-Panel: Mandanten](handbuch/admin-mandanten.png)

![Admin-Panel: Speicher](handbuch/admin-speicher.png)

Ein gesperrter Mandant ist sofort weg: API und Panel antworten 404,
seine Sitzungen enden. Weitere Befehle:

```bash
$S tenant disable acme
$S tenant enable acme
$S tenant set-buffer-ttl acme 72h
$S audit list -tenant acme -action login
```

### 4.3 Benachrichtigungen per E-Mail

Ist `notify.smtp_host` gesetzt (mit `notify.smtp_port`, `notify.security`
`starttls`/`tls`/`plain`, `notify.username`, `notify.password` und
`notify.from`), meldet der Server jedem Mandanten alle `notify.interval`
(15 Minuten) neue Ereignisse in einer Mail: endgültig fehlgeschlagene
Callbacks, API-Schlüssel, die innerhalb von `notify.key_warning` (7 Tage)
ablaufen, ein Postfach des E-Mail-Eingangs, das nicht abgeholt werden
kann, das aufgebrauchte Tageskontingent und eine Einreichung, die nicht
weitergeleitet werden konnte (4.1). Empfänger sind die aktiven
Inhaber oder die Adressen, die die Inhaber unter „Einstellungen“ angeben;
jedes Ereignis wird einmal gemeldet. `notify.panel_url`
(`https://invocheck.example.com/{tenant}/panel/`) fügt einen Link ins
Panel an.

Unter „Einstellungen“ schalten die Inhaber außerdem einen Wochenbericht
ein: jeden Montag ab 06:00 UTC an dieselben Empfänger die Prüfungen der
Vorwoche (alle Kanäle) im Vergleich zur Woche davor, nach Ergebnis und
Kanal, die fünf Verkäufer
mit den meisten ungültigen Rechnungen und die fünf am häufigsten
verletzten Regeln. Eine Woche ohne Prüfungen schickt nichts. Die
Schaltfläche „Bericht der Vorwoche jetzt senden“ schickt ihn sofort;
per API liefert `GET /api/v1/summary?week=2026-W49` dasselbe als JSON.

```bash
invocheck-server notify test ops@example.com   # Testmail über den SMTP-Server
invocheck-server notify pending                # Ereignisse je Mandant, gemeldet oder offen
```

## 5. Statistik und Zählregeln

Jede Prüfung wird gezählt, nach Mandant, Tag (UTC), Verarbeitungsart und
Ergebnis. Die Verarbeitungsarten:

| Art | Woher |
|---|---|
| synchron | `POST /check` und Uploads auf „Rechnung prüfen“ |
| asynchron (Abruf) | `POST /jobs` ohne Callback und jede Datei eines Stapels |
| asynchron (Callback) | `POST /jobs` mit `callback_url` |
| E-Mail | Anhänge aus dem E-Mail-Eingang |

Gezählt werden **Prüfungen** und **Dokumente**. Ein Dokument ist eine
Rechnung, erkannt an der Umsatzsteuer-ID des Verkäufers (BT-31, sonst die
Steuernummer BT-32) und der Rechnungsnummer (BT-1); die ID wird von
Leerzeichen, Punkten und Bindestrichen befreit und groß geschrieben
(`DE 314.159-262` = `DE314159262`).

- **Zählbar** ist eine Prüfung, deren Rechnung beides hat.
- **Neues Dokument**: die erste zählbare Prüfung eines Schlüssels beim
  Mandanten, für immer; sie zählt am Tag, in der Art und mit dem Ergebnis
  dieser ersten Prüfung.
- **Duplikat**: jede weitere zählbare Prüfung desselben Dokuments
  (zählbar = Dokumente + Duplikate). Wer dieselbe Rechnung korrigiert
  erneut prüft, erzeugt also kein neues Dokument.
- **Nicht zählbar**: Eingaben ohne erkennbare Rechnung oder ohne ID oder
  Nummer; sie stehen getrennt.

Im Beispiel oben hatte der Stapel 35 Dateien, aber nur 4 neue Dokumente
und 29 Duplikate, weil die Testfälle dieselben Rechnungen in Varianten
enthalten; die Prüfung mit Callback derselben Rechnung zählt als Duplikat
(0 Dokumente). Die Statistik dient der Übersicht, nicht der Abrechnung:
Ereignisse gehen über einen dauerhaften Ausgang an die Messdatenbank, die
jede Prüfung nur einmal zählt, verwirft aber Ereignisse, die älter als
`measurement.max_age` (7 Tage) nicht zugestellt werden konnten.
Gespeichert wird nur ein Hash von Mandant, ID und Nummer, nichts weiter
aus der Rechnung.

![Statistik im Admin-Panel](handbuch/admin-statistik.png)

Mandanten sehen ihre eigenen Zahlen unter **Statistik**:

![Statistik im Mandanten-Panel](handbuch/panel-statistik.png)

## 6. Aufbewahrung, Verschlüsselung und Sicherung

### 6.1 Puffer und Aufbewahrung

- **Puffer.** Jede Prüfung liegt mit Eingabe und Berichten
  `buffer.ttl` (24 h) im Puffer, je Mandant änderbar (Panel
  **Einstellungen**, `tenant set-buffer-ttl`), höchstens
  `buffer.max_ttl`. Danach antworten ihre URLs 410.
- **Aufbewahrung (Archiv).** Der Administrator schaltet sie je Mandant
  auf der Mandantenseite ein: Tage (1 bis 3650) und Speicher. Jede fertige
  Prüfung wird dann nach `{mandant}/{jjjj}/{mm}/{tt}/{job}/` kopiert und
  so viele Tage behalten; ein stündlicher Lauf holt Verpasstes nach und
  löscht Abgelaufenes. Mandanten sehen ihre Archive unter **Archiv**.

Speicher werden in der Konfigurationsdatei benannt:

```yaml
blob:
  default: default
  providers:
    default: {type: fs, root: /var/lib/invocheck/archive}
    archiv-s3:
      type: s3
      endpoint: s3.eu-central-1.amazonaws.com
      region: eu-central-1
      bucket: invocheck-archive                 # muss existieren
      access_key_file: /run/secrets/s3_access_key
      secret_key_file: /run/secrets/s3_secret_key
    archiv-sftp:
      type: sftp
      host: sftp.example.com:22
      user: invocheck
      key_file: /run/secrets/sftp_key
      host_key: "ssh-ed25519 AAAAC3Nz..."       # Pflicht: der Schlüssel des Servers
      root: /upload
```

Bei S3 eine Lifecycle-Regel setzen, die abgebrochene Multipart-Uploads
nach einem Tag entfernt (README, „Retention“).

### 6.2 Verschlüsselung

Mit Master-Schlüsseln verschlüsselt der Server jedes archivierte Objekt
(und einen Puffer in `buffer.provider`) mit AES-256-GCM, mit einem eigenen
Datenschlüssel je Mandant:

```bash
$S keys generate > /etc/invocheck/master.key    # 32 Zufallsbytes, base64
chmod 0640 /etc/invocheck/master.key; chgrp invocheck /etc/invocheck/master.key
```

```yaml
blob:
  encryption:
    active: "2026-12"
    master_keys:
      "2026-12": {key_file: /etc/invocheck/master.key}
```

```bash
$S keys status            # Master-Schlüssel, Datenschlüssel, verschlüsselte Archive je Mandant
$S retention encrypt      # Archive von vor dem Einschalten nachträglich verschlüsseln
$S keys rotate            # nach einem neuen aktiven Master-Schlüssel: Datenschlüssel neu verpacken
```

Die Master-Schlüssel getrennt von den Datenbanksicherungen aufbewahren
(Passwortmanager, KMS): ohne sie sind die Archive nicht lesbar, und genau
das ist der Zweck. Wer einen Master-Schlüssel verliert, verliert die
Archive, deren Datenschlüssel er verpackt. `main.db` und der Puffer in
`data_dir/buffer` werden nicht verschlüsselt; dafür die
Festplattenverschlüsselung des Hosts nutzen.

### 6.3 Sicherung und Wiederherstellung

```bash
$S db backup /var/backups/invocheck/main-$(date +%F).db             # im laufenden Betrieb
$S db backup -db measure /var/backups/invocheck/measure-$(date +%F).db
$S db restore -yes /var/backups/invocheck/main-2026-12-01.db         # Server gestoppt
$S retention reconcile                                                # danach: Archive seit der Sicherung erfassen
```

`main.db` nie mit `cp` im laufenden Betrieb kopieren (die WAL-Datei
daneben enthält die letzten Änderungen). Auf PostgreSQL `pg_dump` oder
Point-in-Time-Recovery nutzen. Der Puffer braucht keine Sicherung; das
Archiv sichert man mit den Mitteln des Speichers (Dateisystem: `rsync`,
`restic`, Snapshot; S3: Versionierung oder Replikation). Nach einem
Restore enden alle Panel-Sitzungen; widerrufene Schlüssel und gesperrte
Benutzer bleiben widerrufen bzw. gesperrt.

### 6.4 Export und Löschung (DSGVO)

```bash
$S tenant export acme /srv/acme.zip        # alle Daten als ZIP (ohne Geheimnisse)
$S tenant delete -confirm acme acme        # Mandant samt Puffer und Archiven, endgültig
```

Beides gibt es auch im Admin-Panel (Mandantenseite) und den Export für
Inhaber im Panel unter **Datenexport**. Alte Sicherungen enthalten die
Daten, bis sie ablaufen.

## 7. Limits

Der Administrator setzt je Mandant (Mandantenseite oder Befehl); leer
oder 0 heißt: Vorgabe aus `tenant_limits`, sonst unbegrenzt:

```bash
$S tenant set-limits -concurrent 4 -per-minute 600 -max-upload 10MiB -daily-quota 5000 acme
```

| Limit | Wirkung |
|---|---|
| Prüfungen gleichzeitig | synchron darüber: 429 `too_many_checks`; Jobs warten in der Warteschlange |
| API-Anfragen je Minute | aller Schlüssel des Mandanten: 429 `tenant_rate_limited` |
| Größter Upload | z. B. `10MiB`: 413 `too_large` |
| Prüfungen je Tag (UTC) | 429 `daily_quota` bis Mitternacht UTC; Prüfungen, die der Server nicht durchführen konnte, zählen nicht |

Serverweite Grenzen: `http.max_body` (64 MiB, auch die größte Rechnung),
`http.max_nodes` (Knoten einer Rechnung, begrenzt den Speicher),
`http.max_uploads` (große Uploads gleichzeitig, sonst 503 `busy`),
`http.rate_per_key` (Anfragen je Schlüssel), `jobs.queue` und
`jobs.tenant_queue` (wartende Jobs gesamt und je Mandant),
`http.sync_timeout`, `jobs.check_timeout`. Die Warteschlange bedient die
Mandanten reihum, ein Mandant mit tausend wartenden Jobs hält einen
anderen also höchstens um einen Job je Prüfplatz auf. Übersicht und
Mandantenseite zeigen Limits und Verbrauch.

## 8. Metriken und Alarme

Mit `metrics.listen` liefert jede Rolle Prometheus-Metriken auf einem
eigenen Port, auf Wunsch nur mit Token:

```yaml
metrics:
  listen: ":9100"
  token_file: /run/secrets/metrics_token      # mindestens 16 Zeichen
```

```bash
curl -s -H "Authorization: Bearer $TOKEN" http://127.0.0.1:9100/metrics | grep '^invocheck_jobs_queue'
```

Wichtige Metriken: `invocheck_http_requests_total` (nach Route, Mandant,
Statusklasse), `invocheck_check_duration_seconds`,
`invocheck_jobs_queue_depth` / `_capacity`,
`invocheck_jobs_oldest_queued_age_seconds`, `invocheck_worker_up`,
`invocheck_callback_attempts_total{result="failed"}`,
`invocheck_outbox_oldest_age_seconds`, `invocheck_tenant_limit_refusals_total`,
`invocheck_archive_bytes`. Beispiel-Alarme:

```yaml
groups:
- name: invocheck
  rules:
  - alert: InvocheckDown
    expr: up{job="invocheck"} == 0
    for: 2m
  - alert: InvocheckNoWorker
    expr: sum without (worker) (invocheck_worker_up) == 0
    for: 1m
  - alert: InvocheckQueueFilling
    expr: invocheck_jobs_queue_depth / invocheck_jobs_queue_capacity > 0.8
    for: 5m
  - alert: InvocheckCallbacksFailing
    expr: increase(invocheck_callback_attempts_total{result="failed"}[1h]) > 0
  - alert: InvocheckOutboxBacklog
    expr: invocheck_outbox_oldest_age_seconds > 1800
    for: 5m
```

Die vollständige Liste steht in [docs/server-design.md](server-design.md),
Abschnitt 2.14. Für Lastproben: `invocheck-server loadtest` (README,
„Load test“); Richtwerte für CPUs, Speicher und Prüfplätze stehen in der
README unter [„Capacity and sizing“](../README.md#capacity-and-sizing). Das Log hat eine JSON-Zeile je Anfrage (Request-ID, Pfad,
Status, Dauer, Mandant, Job, Ergebnis), nie Inhalte, Schlüssel oder
E-Mail-Adressen.

## 9. Fehlersuche

| Symptom | Ursache und Abhilfe |
|---|---|
| Server startet nicht: `field ... not found` | Tippfehler in der YAML-Datei (unbekannte Schlüssel sind Fehler); `-print-config` zeigt, was gilt. Eine unbekannte `INVOCHECK_*`-Variable wird nur gewarnt |
| Panel-Anmeldung klappt nicht, Cookie fehlt | Zugriff über HTTP ohne `localhost`: TLS-Proxy davor oder (nur Entwicklung) `http.insecure_cookies: true` |
| 429 bei der Anmeldung | Anmeldelimit (5 Versuche je Benutzer, 20 je Adresse); eine Minute warten. Hinter einem Proxy `http.trust_proxy` setzen, sonst teilen sich alle Clients die Adresse des Proxys |
| API antwortet 401 / 403 / 404 | 401: Schlüssel fehlt oder unbekannt; 403: widerrufen oder abgelaufen; 404: Schlüssel eines anderen Mandanten oder Mandant gesperrt |
| 503 `busy` | mehr als `http.max_uploads` große Uploads gleichzeitig; nach `Retry-After` erneut senden |
| 503 `no_worker`, `/readyz` 503 | Gateway erreicht keinen Worker: Admin-Panel **Worker**, gemeinsames Geheimnis `workers.shared_secret` prüfen |
| Jobs bleiben `queued` | Prüfplätze belegt, Limit „gleichzeitig“ des Mandanten erreicht oder kein Worker; Admin-Panel **Server** und `invocheck_jobs_oldest_queued_age_seconds` |
| 410 `expired` | Pufferzeit abgelaufen; Pufferzeit erhöhen oder Aufbewahrung einschalten |
| Callback kommt nicht an | Panel **Callbacks** oder `GET /jobs/{id}` zeigt unter `callback` Zustand, Versuche und letzten Fehler; „Empfänger testen“ zeigt die Antwort sofort; nach der Behebung erneut zustellen (3.3); häufig: Ziel nicht öffentlich oder nicht `https`, Empfänger antwortet nicht mit 2xx |
| 400 `no_callback_secret` | Callback-Geheimnis fehlt (3.3) |
| E-Mail wird nicht abgeholt | Panel **E-Mail**: letzte Abfrage und Fehler; Mailserver privat oder ohne TLS (siehe 3.5); `mail.enabled` |
| Statistik leer oder verzögert | Ereignisse kommen in Paketen alle 10 s; Admin-Panel **Messung** zeigt wartende Ereignisse und den letzten Zustellfehler zum Messserver |
| Archiv wächst nicht | Speicher nicht erreichbar: Log des stündlichen Laufs, Admin-Panel **Speicher** („Neu zählen“) |
| Archiv-Download schlägt fehl | Master-Schlüssel fehlt in der Konfiguration (`keys status` markiert ihn) |
| Rechnung `reject` | EN 16931 erfüllt, aber die in BT-24 erklärte CIUS (z. B. XRechnung) nicht; der Bericht führt deren Fehler als eigene Gruppe |
| Rechnung `unchecked` | keine UBL- oder CII-Rechnung erkannt (Wurzelelement, Namensraum) oder PDF ohne eingebettetes Rechnungs-XML |

Gesundheit: `GET /healthz` (Datenbank erreichbar) und `GET /readyz`
(zusätzlich ein Worker bereit). Das Image prüft sich selbst mit
`invocheck-server -healthcheck http://127.0.0.1:8080/healthz`. Unter
systemd: `journalctl -u invocheck-server -o cat --since today | jq 'select(.level=="ERROR")'`.

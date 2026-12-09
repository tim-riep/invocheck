# invocheck-server API: client guide

The API is described in OpenAPI 3.1 in
[server/api/openapi.yaml](../server/api/openapi.yaml). A running server
serves the same file at `/openapi.yaml` on every host (no API key needed),
and the tenant panel shows it as a page under **API**
(`{tenant}/panel/api`). This guide shows the API in use; the description
is the reference.

## Addresses and keys

| Addressing | Base URL of tenant `acme` |
|---|---|
| path (default) | `https://invocheck.example.com/acme/api/v1` |
| subdomain | `https://acme.invocheck.example.com/api/v1` |
| shared entry point | `https://invocheck.example.com/shared/api/v1` (subdomain mode: `https://invocheck.example.com/api/v1`): the tenant is the key's; `X-Invocheck-Tenant: acme` or `?tenant=acme` may name it as a safeguard (another slug is 404) |

Every request carries an API key of the tenant, created in the panel
(**API keys**, owners only) or with `invocheck-server apikey create acme`:
`Authorization: Bearer ick_...`, or `X-API-Key: ick_...` for clients that
cannot set `Authorization`. No key or an unknown one is 401, a revoked or
expired one 403, a key of another tenant 404.

## Errors and limits

Every error is JSON with the HTTP status:

```json
{"error": {"code": "daily_quota", "message": "the daily quota of 1000 checks of this tenant is used up; try again tomorrow (UTC)"}}
```

Programs branch on `code`; `message` is for people. The codes:

| Status | Codes |
|---|---|
| 400 | `bad_request`, `bad_callback_url`, `no_callback_secret`, `bad_batch` |
| 401, 403 | `unauthorized`, `key_unusable` |
| 404, 410 | `not_found`, `no_html`, `expired` |
| 409 | `not_done` (the HTML report of a job still running, or the redelivery of one), `no_callback`, `delivery_pending` (redelivery), `no_callback_secret` (callback test) |
| 413, 415 | `too_large`, `batch_too_large`, `unsupported_media_type` |
| 429 | `rate_limited` (per key), `tenant_rate_limited`, `daily_quota`, `too_many_checks` (sync checks at once), `queue_full`, `tenant_queue_full` |
| 500, 501, 503 | `internal`, `check_failed`, `not_implemented` (callbacks off), `sync_timeout`, `no_worker`, `busy` (too many uploads at once, of all tenants or of this one), `unavailable` (the tenant, the key's tenant or the key cannot be looked up now) |

Every 429 and 503 carries `Retry-After` in seconds: wait that long and
try again. A check the server failed (5xx, `failed` job) does not count
against the daily quota, except one that ran out of time (`sync_timeout`,
or a job past `jobs.check_timeout`), a job given up after
`jobs.max_attempts` starts (`gave up after N attempts`: its invoice may
be what broke the workers) and a synchronous check whose client went
away before the answer; an invalid invoice is a successful check with
verdict `invalid`.

## PDF (ZUGFeRD, Factur-X)

A PDF with the invoice XML embedded is checked like the XML: send it as
`application/pdf` (or in the form field `invoice`). The result has a
`container` (`kind`, `pdfVersion`, `file`, `afRelationship`,
`conformanceLevel`, `attachments`), and findings about the PDF have the
source `pdf`. A PDF without invoice XML is answered 200 with the verdict
`unchecked`.

```sh
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/pdf' \
  --data-binary @invoice.pdf "$API/check?lang=en" | jq '{verdict, container}'
```

## Batches

Many invoices at once: `POST /batches` with a ZIP (`application/zip`) or
a multipart form whose file parts are invoices or ZIPs. Every `.xml` and
`.pdf` entry becomes a job of its own: it takes its turn in the queue
like a single job (another tenant's job waits for at most one of them),
counts against the daily quota and in the statistics, and has its report
under `/jobs/{id}` (in the job list too, with its `batch_id`). Other entries are skipped and listed with the reason;
directories, `__MACOSX/` and hidden files are ignored.

```sh
B=$(curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/zip' \
  --data-binary @march.zip "$API/batches?name=march.zip&lang=en" | jq -r .url)
until [ "$(curl -sS -H "Authorization: Bearer $KEY" "https://invocheck.example.com$B" | jq -r .status)" = done ]; do sleep 5; done
curl -sS -H "Authorization: Bearer $KEY" "https://invocheck.example.com$B" | jq .counts
curl -sS -H "Authorization: Bearer $KEY" "https://invocheck.example.com$B/results.csv" > march.csv
curl -sS -H "Authorization: Bearer $KEY" "https://invocheck.example.com$B/report.html" > march.html

# Several files as a form.
curl -sS -H "Authorization: Bearer $KEY" -F files=@a.xml -F files=@b.pdf -F files=@more.zip "$API/batches"
```

`GET /batches/{id}` has the counts (files, queued, running, done,
failed, valid, invalid, verdicts, and `countable` distinct documents,
`duplicates`, `not_countable` by seller identifier and invoice number,
as the statistics count them) and every file with its job.
`summary.json` adds the findings by rule and each file's errors and
warnings, `results.csv` is a line per file and `report.html` one page
linking each file's HTML report. `DELETE /batches/{id}` removes the batch
with its jobs.

Limits (configured by the operator): `jobs.batch_max_files` files (500),
`jobs.batch_max_bytes` uncompressed in all (512 MiB), each file at most
`http.max_body`, which also bounds the upload; no entry compressed more
than 200:1, at most four times as many entries as files. Beyond one the
batch is refused whole (413 `batch_too_large`); an entry whose name is
absolute or contains `..` refuses the archive (400 `bad_batch`). The
batch must fit into the queue (429 `queue_full`, `tenant_queue_full`;
413 `batch_too_large` if it has more files than the queue holds) and
into what is left of the daily quota (429 `daily_quota`).

With `callback_url` (or `X-Callback-Url`, as for a job) the batch is
POSTed there once, when its last file has ended: the JSON of
`GET /batches/{id}`, signed like a job's delivery (see Callbacks), with
the header `X-Invocheck-Batch` instead of `X-Invocheck-Job`. The files'
jobs get no deliveries of their own.

## Rule profile

`/api/v1/profile` sets how the tenant's invoices are judged in every
check (see the README, "Profiles"): a CIUS when the invoice names none
or always, and other severities for selected rules; every change is in
the audit log. Each report then has `profile` (what applied) and, on a
changed finding, `originalSeverity`.

```bash
curl -X PUT -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"cius":"urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0","force_cius":true,"severities":{"BR-DE-15":"warning"}}' \
  https://invocheck.example.com/acme/api/v1/profile
# Rules of your own (XSLT reporting SVRL, or ISO Schematron), compiled on upload.
curl -X PUT -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  --data-binary @acme.sch 'https://invocheck.example.com/acme/api/v1/profile/rules?name=acme.sch'
```

A profile that is not valid (an unknown CIUS, a bad severity, rules that
do not compile or load documents) is 400 `bad_profile` with the reason.

## Share links

A share link lets someone without an account, such as the supplier of
an invoice, read a job's HTML report. The answer holds the link once;
afterwards only its first characters are listed.

```bash
curl -X POST -H "Authorization: Bearer $KEY" \
  'https://invocheck.example.com/acme/api/v1/jobs/{id}/shares?days=14'
# 201 {"id":"...","url":"https://invocheck.example.com/acme/share/ics_...","expires_at":"...",...}
curl -H "Authorization: Bearer $KEY" https://invocheck.example.com/acme/api/v1/jobs/{id}/shares
curl -X DELETE -H "Authorization: Bearer $KEY" https://invocheck.example.com/acme/api/v1/jobs/{id}/shares/{share}
```

A link is valid for 1 to 365 days (30 by default) but never past the
job's expiry; a job that failed or ran with `html=0` cannot be shared
(409 `no_html`), and a job has at most 20 live links (409
`too_many_shares`).

## Submission links

A submission link lets a supplier without an account upload invoices to
your checks (see the README, "Submission links"): it sees each verdict
and report at once, and each upload is a check of yours with origin
`link`. The answer holds the link once.

```bash
curl -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"name":"Bolt GmbH","days":90}' https://invocheck.example.com/acme/api/v1/submit-links
# 201 {"id":"...","name":"Bolt GmbH","url":"https://invocheck.example.com/acme/submit/icu_...","expires_at":"...",...}
curl -H "Authorization: Bearer $KEY" https://invocheck.example.com/acme/api/v1/submit-links
curl -X DELETE -H "Authorization: Bearer $KEY" https://invocheck.example.com/acme/api/v1/submit-links/{id}
```

`name` is 1 to 100 characters, `days` 1 to 730 (90 by default); a tenant
has at most 100 links, expired ones until deleted (409 `too_many_links`).
The list has every link with `expired`, `uploads` and `last_upload_at`.

`forward_to` (on POST, or later with `PATCH /api/v1/submit-links/{id}`
and `{"forward_to":"ap@acme.example"}`; `""` stops it, pending forwards
too, which are `skipped`; a new address takes the pending ones) mails each valid
invoice uploaded through the link to that address as submitted, such as
your accounts payable inbox. Invalid invoices are not forwarded, nor an
invoice file you forwarded before. Needs a server that mails
(`notify.smtp_host`), else 400. `GET /api/v1/jobs/{id}` of such an
upload has `forward` (`to`, `state` pending, sent, failed or skipped,
`attempts`, `error`, `sent_at`, `next_attempt_at`).
Served where the links' pages are (a server with the tenant panel and
share links).

## Report mails

Where the server has an SMTP server for notifications (`notify.*`), a
job's result and HTML report can be mailed to one address, for example
the supplier's, which the report gives as `document.seller_email`:

```bash
curl -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"to":"billing@supplier.example","language":"de","message":"Bitte korrigieren.","reply_to":"ap@acme.example"}' \
  https://invocheck.example.com/acme/api/v1/jobs/{id}/mail
# 201 {"id":"...","job_id":"...","to":"billing@supplier.example","sent_by":"api key ...","sent_at":"..."}
curl -H "Authorization: Bearer $KEY" https://invocheck.example.com/acme/api/v1/jobs/{id}/mails
```

The text names the invoice, the verdict and up to 20 errors; answers go
to `reply_to`. A tenant mails at most 50 reports in 24 hours and 10 a
job (429 `too_many_mails`); a job without an HTML report is 409
`no_html`; a mail the SMTP server refused is 502 with the mail and its
`error`.
With `"submit_link":true` the text also gives a new
[submission link](#submission-links) (90 days) for the corrected
invoice; it is deleted again if the mail is not sent.

To have the server mail every invalid check of the API (and of panel
uploads) to the seller's address in the invoice without asking each
time, turn on the automatic report mails:

```bash
curl -X PUT -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"enabled":true,"submit_link":true,"reply_to":"ap@acme.example"}' \
  https://invocheck.example.com/acme/api/v1/auto-mail
# 200 {"enabled":true,"submit_link":true,"reply_to":"ap@acme.example","since":"..."}
```

Within a minute of each invalid check made since, the mail goes out
(the same bounds; without the attachment for a job of `html=0`), and
`GET /jobs/{id}` tells the outcome as `auto_mail`: `sent`, `failed`,
`no_address`, `repeat` (an invoice checked before), `limit` or
`left_out`.

Where the invoices lack the seller's address, or give the wrong one,
keep your own as a seller contact; the automatic mails and `POST
/jobs/{id}/mail` without `to` then use it, and `"auto_mail":false`
leaves the seller out of the automatic mails. `"assignee"` names the
user responsible for the seller: its checks that end invalid or rejected
are assigned to that user (`assignee` of the job):

```bash
curl -X PUT -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"seller":"Supplier GmbH","email":"billing@supplier.example"}' \
  https://invocheck.example.com/acme/api/v1/seller-contacts
# 201 {"id":"...","seller":"Supplier GmbH","email":"billing@supplier.example","auto_mail":true,...}
```

Many at once, such as the vendor list of your ERP, go in as a CSV file
with a header row (`seller`, `email`, `auto_mail`, `assignee`; comma,
semicolon or tab); either all lines are imported or none (400 `bad_csv` names the
lines). `GET /seller-contacts?format=csv` gives the file back:

```bash
curl -H "Authorization: Bearer $KEY" -H 'Content-Type: text/csv' --data-binary @vendors.csv \
  https://invocheck.example.com/acme/api/v1/seller-contacts/import
# {"added":120,"changed":3,"unchanged":0}
```

## curl

```sh
KEY=ick_...                                   # the tenant's API key
API=https://invocheck.example.com/acme/api/v1

# Synchronous check: the JSON report (verdict, findings, explanation).
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  --data-binary @invoice.xml "$API/check?lang=en" | jq '{verdict, valid, explanation}'

# The HTML report instead of JSON.
curl -sS -H "Authorization: Bearer $KEY" -H 'Accept: text/html' \
  -H 'Content-Type: application/xml' --data-binary @invoice.xml "$API/check" > report.html

# As a multipart upload (the file name becomes the job's name).
curl -sS -H "Authorization: Bearer $KEY" -F invoice=@invoice.xml -F lang=de "$API/check"

# Asynchronous: queue, then poll.
URL=$(curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  --data-binary @invoice.xml "$API/jobs" | jq -r .url)
until s=$(curl -sS -H "Authorization: Bearer $KEY" "https://invocheck.example.com$URL" | jq -r .status);
      [ "$s" = done ] || [ "$s" = failed ]; do sleep 2; done
curl -sS -H "Authorization: Bearer $KEY" "https://invocheck.example.com$URL" | jq .report.verdict
curl -sS -H "Authorization: Bearer $KEY" "https://invocheck.example.com$URL/report.html" > report.html

# With a callback: the result is POSTed to your URL when the job ends.
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' \
  -H 'X-Callback-Url: https://erp.example.com/hooks/invocheck' \
  --data-binary @invoice.xml "$API/jobs"

# The jobs of the last checks, and the next page.
curl -sS -H "Authorization: Bearer $KEY" "$API/jobs?limit=20&mode=poll&state=done" | jq '.jobs[].id, .next'

# The invalid ones only (mode, state and verdict go again with before=).
curl -sS -H "Authorization: Bearer $KEY" "$API/jobs?verdict=invalid" | jq '.jobs[] | {id, input_name}'

# Where is invoice RE-2026-0001? q searches the invoice number, the
# seller's and buyer's names and the file name, ignoring case.
curl -sS -H "Authorization: Bearer $KEY" "$API/jobs?q=RE-2026-0001" | jq '.jobs[] | {id, verdict, invoice}'

# Which sellers send invalid invoices? The worst first; seller= lists
# one seller's jobs (the name exactly as listed).
curl -sS -H "Authorization: Bearer $KEY" "$API/sellers?limit=10" | jq '.sellers[] | {name, checks, invalid, reject, problem_percent}'
curl -sS -H "Authorization: Bearer $KEY" -G "$API/jobs" --data-urlencode "seller=Seller GmbH" --data-urlencode verdict=invalid | jq '.jobs[].id'

# Last week at a glance (the weekly summary mail as JSON); week=2026-W49
# for another.
curl -sS -H "Authorization: Bearer $KEY" "$API/summary" | jq '{week, checks, jobs, verdicts, sellers: .sellers[:5], rules: .rules[:5]}'

# Was this invoice checked before? A repeat names the first check of the
# same invoice (seller identifier and number); same_as lists them all.
curl -sS -H "Authorization: Bearer $KEY" "$API/jobs/$JOB" | jq '{repeat_of, same: .links.same_invoice}'
curl -sS -H "Authorization: Bearer $KEY" "$API/jobs?repeat=true" | jq '.jobs[] | {id, repeat_of, invoice}'

# The open invalid checks as a work list; mark one as handled with a note
# (the panel's users see the mark), or open it again. A valid check of the
# same invoice marks the invalid ones before it: handled.corrected_by.
curl -sS -H "Authorization: Bearer $KEY" "$API/jobs?verdict=invalid&handled=false" | jq '.jobs[] | {id, invoice}'
curl -sS -X PUT -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"note":"sent back to the supplier"}' "$API/jobs/$JOB/handled"
curl -sS -X DELETE -H "Authorization: Bearer $KEY" "$API/jobs/$JOB/handled"

# Assign a check to a user of the tenant, list a user's open checks, and
# remove the assignment.
curl -sS -X PUT -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"email":"ann@example.com"}' "$API/jobs/$JOB/assignee"
curl -sS -H "Authorization: Bearer $KEY" "$API/jobs?assignee=ann@example.com&handled=false" | jq '.jobs[] | {id, invoice}'
curl -sS -X DELETE -H "Authorization: Bearer $KEY" "$API/jobs/$JOB/assignee"

# What happened to a check, oldest first: received, checked, and who
# assigned, marked, mailed or shared it.
curl -sS -H "Authorization: Bearer $KEY" "$API/jobs/$JOB/history" | jq -r '.events[] | [.at, .kind, .actor // "", .detail // ""] | @tsv'

# Several checks at once (up to 200): handle with a note, reopen, assign
# with email, or unassign; each id gets done, unchanged, not_found,
# expired or not_done.
curl -sS -X POST -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"action":"assign","ids":["'$JOB'"],"email":"ann@example.com"}' "$API/jobs/bulk"
```

A checked job carries `invoice`, what the invoice says of itself, as
written in it: `number` (BT-1), `issue_date` (BT-2), `type_code` (BT-3),
`currency` (BT-5), `seller` (BT-27), `buyer` (BT-44) and `amount_due`
(BT-115); a term the invoice lacks is left out, and the object is gone
for an input that is no invoice and once the job expired. A batch's
summary has `invoice_number`, `seller`, `amount_due` and `currency` per
file (in the CSV as the last four columns).

The `url` of a job (and its `Location`) is a path on the server
(`/acme/api/v1/jobs/{id}`); put the scheme and host in front of it.

## Go

Only the standard library:

```go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

const (
	origin = "https://invocheck.example.com"
	api    = origin + "/acme/api/v1"
)

type job struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	URL    string `json:"url"`
	Error  string `json:"error"`
	Report *struct {
		Verdict     string `json:"verdict"`
		Valid       bool   `json:"valid"`
		Explanation string `json:"explanation"`
		Findings    []struct {
			Rule     string `json:"rule"`
			Severity string `json:"severity"`
			Message  string `json:"message"`
		} `json:"findings"`
	} `json:"report"`
}

func do(req *http.Request, v any) error {
	req.Header.Set("Authorization", "Bearer "+os.Getenv("INVOCHECK_KEY"))
	for {
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests {
			// A limit: wait as long as the server asks, then send again
			// (a request with a body gets a fresh copy of it).
			s, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			time.Sleep(time.Duration(max(s, 1)) * time.Second)
			if req.GetBody != nil {
				req.Body, _ = req.GetBody()
			}
			continue
		}
		if resp.StatusCode >= 300 {
			return fmt.Errorf("%s: %s", resp.Status, body)
		}
		return json.Unmarshal(body, v)
	}
}

func main() {
	invoice, err := os.ReadFile("invoice.xml")
	if err != nil {
		log.Fatal(err)
	}
	req, _ := http.NewRequest("POST", api+"/jobs?lang=en", bytes.NewReader(invoice))
	req.Header.Set("Content-Type", "application/xml")
	var j job
	if err := do(req, &j); err != nil {
		log.Fatal(err)
	}
	for j.Status != "done" && j.Status != "failed" {
		time.Sleep(2 * time.Second)
		req, _ := http.NewRequest("GET", origin+j.URL, nil)
		if err := do(req, &j); err != nil {
			log.Fatal(err)
		}
	}
	if j.Status == "failed" {
		log.Fatalf("the server could not check the invoice: %s", j.Error)
	}
	fmt.Println(j.Report.Verdict, "-", j.Report.Explanation)
	for _, f := range j.Report.Findings {
		fmt.Printf("%s %s: %s\n", f.Severity, f.Rule, f.Message)
	}
}
```

## Python

With [requests](https://pypi.org/project/requests/):

```python
import os, time, requests

ORIGIN = "https://invocheck.example.com"
API = ORIGIN + "/acme/api/v1"
s = requests.Session()
s.headers["Authorization"] = "Bearer " + os.environ["INVOCHECK_KEY"]

def call(method, url, **kw):
    while True:
        r = s.request(method, url, timeout=90, **kw)
        if r.status_code == 429:  # a limit: wait as long as the server asks
            time.sleep(int(r.headers.get("Retry-After", "1")))
            continue
        if r.status_code >= 300:
            raise RuntimeError(f"{r.status_code}: {r.json()['error']}")
        return r.json()

with open("invoice.xml", "rb") as f:
    invoice = f.read()

# Synchronous.
rep = call("POST", API + "/check", params={"lang": "en"}, data=invoice,
           headers={"Content-Type": "application/xml"})
print(rep["verdict"], rep["explanation"])
for f in rep["findings"]:
    print(f["severity"], f.get("rule", ""), f["message"])

# Asynchronous, polling.
job = call("POST", API + "/jobs", files={"invoice": ("invoice.xml", invoice, "application/xml")})
while job["status"] not in ("done", "failed"):
    time.sleep(2)
    job = call("GET", ORIGIN + job["url"])
print(job["status"], job.get("report", {}).get("verdict"))
```

## Callbacks

A job with `callback_url` (query, form field, or header `X-Callback-Url`)
POSTs its result, the JSON of `GET /jobs/{id}` with the report, to that
URL when it ends. The tenant needs a callback secret (panel: **Callback
secret**, owners only; or `invocheck-server tenant set-callback-secret`).
The request carries:

```
Content-Type: application/json
User-Agent: invocheck-server callback
X-Invocheck-Job: <job id>
X-Invocheck-Attempt: <1, 2, ...>
X-Invocheck-Timestamp: <unix seconds>
X-Invocheck-Signature: v1=<hex HMAC-SHA256 of "<timestamp>.<raw body>">
```

The HMAC key is the secret's text as UTF-8 bytes. A receiver:

1. reads the raw body and verifies the signature over
   `timestamp + "." + body` before parsing anything, comparing in constant
   time;
2. refuses a timestamp more than 5 minutes from its clock (every attempt
   is signed anew, so a retry is never too old);
3. answers 2xx within 10 seconds, and does the work afterwards;
4. deduplicates by `X-Invocheck-Job`: delivery is at least once.

Anything but a 2xx in time, a redirect included (redirects are not
followed), is retried: at once, then after 30 s, 2 min, 10 min, 30 min,
2 h, 6 h, 12 h and 24 h (9 attempts over about 45 hours by default; the
operator sets `callback.schedule`). Then the delivery is `failed`. The
state is in the job's `callback` field (`waiting`, `pending`, `delivered`,
`failed`, with the last status and error), so a client can also poll as a
fallback. The URL must be `https` and resolve to public addresses only,
unless the operator allows more; the tenant may restrict its hosts.

A delivery that has ended (`delivered` or `failed`, for instance after
your receiver was down longer than the retries) can be made again while
the job is in the buffer (before its `expires_at`):

```bash
curl -X POST -H "Authorization: Bearer $KEY" "$BASE/api/v1/jobs/$ID/callback"
# 202 {"url":"...","state":"pending","attempts":0,"max_attempts":9,...}
```

It runs the full schedule again, the attempts counting from 1, signed
with the current secret. `POST /batches/{id}/callback` does the same for
a batch. 409 `no_callback` (no callback URL), `not_done` (not ended yet)
or `delivery_pending` (still being delivered), 410 `expired`. The tenant
panel's **Callbacks** page lists the deliveries by state and has the
same button.

To see why a delivery failed, read the history of its attempts:

```bash
curl -H "Authorization: Bearer $KEY" "$BASE/api/v1/jobs/$ID/callback"
# 200 {"url":"...","state":"failed","attempts":9,"max_attempts":9,...,
#      "history":[{"attempt":9,"at":"...","status":502,"error":"answered 502 Bad Gateway",
#                  "duration_ms":31,"state":"failed"},
#                 {"attempt":8,"at":"...","error":"connection refused","duration_ms":2,"state":"pending"},...]}
```

Newest first, at most 50 attempts; after a redelivery the numbers start
at 1 again and the earlier attempts stay. `GET /batches/{id}/callback`
does the same for a batch; 409 `no_callback` without a callback URL.

Before the first callback job, check your receiver with a test delivery:

```bash
curl -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"url":"https://erp.example.com/hooks/invocheck"}' "$BASE/api/v1/callbacks/test"
# 200 {"url":"...","id":"test_…","delivered":true,"status":200,"duration_ms":84,
#      "body":"{\"event\":\"test\",…}","timestamp":1765267200,"signature":"v1=…"}
```

It is sent at once, signed like a job's delivery, without retries; the
request has `X-Invocheck-Test` in place of `X-Invocheck-Job` and a body
with `"event":"test"` (answer it 2xx, do not treat it as a job). A
refusal or no answer is still 200, with `delivered` false, `status` and
`error`. 400 `bad_callback_url`, 409 `no_callback_secret`, 429
`too_many_tests` (5 at once, then one a minute). The **Callbacks** page
of the panel has the same form.

### Verifying the signature in Go

```go
import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"
)

func verify(secret string, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		return nil, false
	}
	ts := r.Header.Get("X-Invocheck-Timestamp")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || math.Abs(time.Since(time.Unix(sec, 0)).Seconds()) > 300 {
		return nil, false
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	want := "v1=" + hex.EncodeToString(m.Sum(nil))
	return body, hmac.Equal([]byte(want), []byte(r.Header.Get("X-Invocheck-Signature")))
}

func hook(w http.ResponseWriter, r *http.Request) {
	body, ok := verify(secret, r)
	if !ok {
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	w.WriteHeader(http.StatusNoContent) // then process body, idempotently by X-Invocheck-Job
	go process(r.Header.Get("X-Invocheck-Job"), body)
}
```

### Verifying the signature in Python

```python
import hashlib, hmac, time

def verify(secret: str, headers, body: bytes) -> bool:
    ts = headers.get("X-Invocheck-Timestamp", "")
    if not ts.isdigit() or abs(time.time() - int(ts)) > 300:
        return False
    mac = hmac.new(secret.encode(), ts.encode() + b"." + body, hashlib.sha256)
    # As bytes: compare_digest refuses str with non-ASCII characters.
    return hmac.compare_digest(("v1=" + mac.hexdigest()).encode(),
                               headers.get("X-Invocheck-Signature", "").encode())

# Flask: verify(SECRET, request.headers, request.get_data())
```

### Verifying the signature in Node.js

```js
const crypto = require("node:crypto");

function verify(secret, headers, rawBody /* Buffer */) {
  const ts = headers["x-invocheck-timestamp"] || "";
  if (!/^\d+$/.test(ts) || Math.abs(Date.now() / 1000 - Number(ts)) > 300) return false;
  const want = "v1=" + crypto.createHmac("sha256", secret)
    .update(ts + ".").update(rawBody).digest("hex");
  const got = Buffer.from(headers["x-invocheck-signature"] || "");
  // Compare the bytes' lengths: timingSafeEqual throws on unequal ones.
  return got.length === want.length && crypto.timingSafeEqual(got, Buffer.from(want));
}

// Express: app.post("/hooks/invocheck", express.raw({ type: "application/json" }),
//   (req, res) => verify(SECRET, req.headers, req.body) ? res.sendStatus(204) : res.sendStatus(401));
```

The server's own `callback.Verify` (package `server/callback`) is the
reference implementation; its tests sign with `callback.Sign`.

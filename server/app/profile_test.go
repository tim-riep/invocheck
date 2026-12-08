package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/store"
)

const xrechnung30 = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0"

func send(t *testing.T, method, url, ctype string, body []byte, auth string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	req.Header.Set("Authorization", auth)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

const orderRule = `<schema xmlns="http://purl.oclc.org/dsdl/schematron" queryBinding="xslt2">
  <ns prefix="en" uri="https://xsd.riep-tech.de/electronic-invoicing/europe"/>
  <pattern><rule context="en:BillingDocument">
    <assert id="ACME-1" test="en:PurchaseOrderReference = 'PO-2'">We need the order number PO-2.</assert>
  </rule></pattern>
</schema>`

func TestProfileAPI(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	base, auth := s.URL+"/acme/api/v1", s.bearer("acme")
	resp, b := send(t, "GET", base+"/profile", "", nil, auth)
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"cius":""`) {
		t.Fatalf("empty profile: %s %s", resp.Status, b)
	}
	// A bad CIUS, a bad severity and bad rules are refused.
	for _, body := range []string{`{"cius":"urn:nothing"}`, `{"severities":{"BR-1":"loud"}}`, `{"force_cius":true}`, `{"unknown":1}`} {
		if resp, b := send(t, "PUT", base+"/profile", "application/json", []byte(body), auth); resp.StatusCode != 400 {
			t.Errorf("%s: %s %s", body, resp.Status, b)
		}
	}
	if resp, b := send(t, "PUT", base+"/profile/rules?name=x.xsl", "application/xml", []byte(`<xsl:stylesheet version="3.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform"><xsl:template match="/"><xsl:copy-of select="document('/etc/passwd')"/></xsl:template></xsl:stylesheet>`), auth); resp.StatusCode != 400 || !strings.Contains(string(b), "document() is not allowed") {
		t.Errorf("sandbox: %s %s", resp.Status, b)
	}

	// XRechnung when the invoice names none, its one error BR-DE-23-b a
	// warning.
	resp, b = send(t, "PUT", base+"/profile", "application/json", []byte(`{"cius":"`+xrechnung30+`","severities":{"BR-DE-23-b":"warning"}}`), auth)
	if resp.StatusCode != 200 {
		t.Fatalf("put: %s %s", resp.Status, b)
	}
	var pj struct {
		CIUS       string            `json:"cius"`
		Severities map[string]string `json:"severities"`
		UpdatedBy  string            `json:"updated_by"`
	}
	json.Unmarshal(b, &pj)
	if pj.CIUS != xrechnung30 || pj.Severities["BR-DE-23-b"] != "warning" || pj.UpdatedBy != "api key test" {
		t.Fatalf("saved: %s", b)
	}
	resp, b = post(t, base+"/check", "application/xml", read(t, validCase), "Authorization", auth)
	if resp.StatusCode != 200 {
		t.Fatalf("check: %s %s", resp.Status, b)
	}
	var rep struct {
		Verdict string `json:"verdict"`
		CIUS    string `json:"cius"`
		Profile struct {
			CIUS      string `json:"cius"`
			Overrides []struct {
				Rule string `json:"rule"`
			} `json:"overrides"`
		} `json:"profile"`
		Findings []struct {
			Rule     string `json:"rule"`
			Severity string `json:"severity"`
			Original string `json:"originalSeverity"`
		} `json:"findings"`
	}
	json.Unmarshal(b, &rep)
	if rep.Verdict != "valid" || !strings.HasPrefix(rep.Profile.CIUS, "XRechnung") || len(rep.Profile.Overrides) != 1 {
		t.Fatalf("report: %s", b)
	}
	// The other tenant has no profile.
	resp, b = post(t, s.URL+"/beta/api/v1/check", "application/xml", read(t, validCase), "Authorization", s.bearer("beta"))
	if r := decode(t, b); resp.StatusCode != 200 || r.Verdict != "valid" || strings.Contains(string(b), `"profile"`) {
		t.Fatalf("beta: %s %s", resp.Status, b)
	}

	// Own rules, as a job too.
	resp, b = send(t, "PUT", base+"/profile/rules?name=../acme.sch", "application/xml", []byte(orderRule), auth)
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"rules_name":"acme.sch"`) {
		t.Fatalf("rules: %s %s", resp.Status, b)
	}
	if resp, b := send(t, "GET", base+"/profile/rules", "", nil, auth); resp.StatusCode != 200 || string(b) != orderRule {
		t.Fatalf("get rules: %s %s", resp.Status, b)
	}
	resp, b = post(t, base+"/check", "application/xml", read(t, validCase), "Authorization", auth)
	if !strings.Contains(string(b), `"rule":"ACME-1"`) || !strings.Contains(string(b), `"rules":"acme.sch"`) {
		t.Fatalf("check with rules: %s", b)
	}

	// The audit log has every change.
	es, err := s.db.AuditEvents(context.Background(), store.AuditFilter{Tenant: tenantID(t, s.db, "acme"), Action: "profile"})
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, e := range es {
		actions = append(actions, e.Action+" "+e.Target+" "+e.Detail)
	}
	got := strings.Join(actions, "\n")
	for _, want := range []string{"profile.cius cius " + xrechnung30 + " (if the invoice names none)", "profile.severity BR-DE-23-b default → warning", "profile.rules acme.sch uploaded"} {
		if !strings.Contains(got, want) {
			t.Errorf("audit log lacks %q:\n%s", want, got)
		}
	}

	if resp, b := send(t, "DELETE", base+"/profile", "", nil, auth); resp.StatusCode != 200 {
		t.Fatalf("delete: %s %s", resp.Status, b)
	}
	if _, err := s.db.Profile(context.Background(), tenantID(t, s.db, "acme")); err == nil {
		t.Error("the profile is still stored")
	}
	resp, b = post(t, base+"/check", "application/xml", read(t, validCase), "Authorization", auth)
	if r := decode(t, b); r.Verdict != "valid" {
		t.Errorf("after delete: %s", b)
	}
}

func tenantID(t *testing.T, db *store.DB, slug string) int64 {
	t.Helper()
	tn, err := db.TenantBySlug(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return tn.ID
}

func TestPanelProfile(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.lang = "en"
	b.login("acme", "owner@acme.test")
	resp, body := b.get("/acme/panel/profile")
	wantStatus(t, "profile page", resp, body, 200)
	if !strings.Contains(body, `value="`+xrechnung30+`"`) || !strings.Contains(body, "No rules of your own.") {
		t.Fatalf("profile page: %.1500s", body)
	}
	resp, body = b.post("/acme/panel/profile", url.Values{"cius": {xrechnung30}, "severities": {"BR-DE-23-b = loud"}})
	wantStatus(t, "bad severity", resp, body, 400)
	resp, body = b.post("/acme/panel/profile", url.Values{"cius": {xrechnung30}, "force": {"on"}, "severities": {"# comment\nBR-DE-23-b warning\nBR-DE-21: fatal"}})
	wantStatus(t, "save", resp, body, 200)
	p, err := f.db.Profile(context.Background(), tenantID(t, f.db, "acme"))
	if err != nil || p.CIUS != xrechnung30 || !p.ForceCIUS || p.Severities["BR-DE-23-b"] != "warning" || p.Severities["BR-DE-21"] != "fatal" || p.UpdatedBy != "owner@acme.test" {
		t.Fatalf("stored: %v %+v", err, p)
	}

	// Rules: refused ones say why, good ones are compiled and stored.
	upload := func(name, src string) (*http.Response, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mw.WriteField("csrf", b.csrf)
		fw, _ := mw.CreateFormFile("rules", name)
		fw.Write([]byte(src))
		mw.Close()
		req, _ := http.NewRequest("POST", f.URL+"/acme/panel/profile/rules", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		return b.do(req)
	}
	resp, body = upload("evil.xsl", `<xsl:stylesheet version="3.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform"><xsl:include href="/etc/passwd"/></xsl:stylesheet>`)
	wantStatus(t, "evil rules", resp, body, 400)
	if !strings.Contains(body, "xsl:include is not allowed") {
		t.Errorf("no reason: %.1500s", body)
	}
	resp, body = upload("acme.sch", orderRule)
	wantStatus(t, "rules", resp, body, 200)
	if !strings.Contains(body, "acme.sch") {
		t.Errorf("rules not shown: %.1500s", body)
	}
	resp, body = b.get("/acme/panel/profile/rules")
	if resp.StatusCode != 200 || body != orderRule {
		t.Errorf("download: %s %.200s", resp.Status, body)
	}

	// An upload is checked with the profile, and the report shows it.
	id := uploadInvoice(t, b, "acme")
	resp, body = b.get("/acme/panel/jobs/" + id + "/report.html")
	wantStatus(t, "report", resp, body, 200)
	if !strings.Contains(body, "ACME-1") || !strings.Contains(body, "Check profile") {
		t.Errorf("the report does not show the profile: %.300s", body)
	}

	b.get("/acme/panel/profile")
	resp, body = b.post("/acme/panel/profile/rules/delete", nil)
	wantStatus(t, "delete rules", resp, body, 200)
	if p, _ := f.db.Profile(context.Background(), tenantID(t, f.db, "acme")); p.Rules != "" || p.CIUS != xrechnung30 {
		t.Errorf("after delete: %+v", p)
	}
	resp, body = b.get("/acme/panel/audit?action=profile")
	if !strings.Contains(body, "profile.rules") || !strings.Contains(body, "BR-DE-23-b") {
		t.Errorf("audit: %.2000s", body)
	}

	// A member may not change it.
	m := f.browser(t)
	m.login("acme", "member@acme.test")
	if resp, _ := m.get("/acme/panel/profile"); resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		t.Errorf("member: %s", resp.Status)
	}
}

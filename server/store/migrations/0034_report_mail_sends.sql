-- The report mails a tenant sent, without the job or the address: the
-- bound per tenant and day counts these, so deleting a job (whose
-- report_mails go with it) does not let the tenant mail again (review
-- BZ1). AddReportMail drops a tenant's rows older than a day.
CREATE TABLE report_mail_sends (
	tenant_id  INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	sent_at    INTEGER NOT NULL
);
CREATE INDEX report_mail_sends_tenant ON report_mail_sends (tenant_id, sent_at);
INSERT INTO report_mail_sends (tenant_id, sent_at) SELECT tenant_id, sent_at FROM report_mails;

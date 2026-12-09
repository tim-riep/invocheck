package retention

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/store"
)

// The export of a tenant's data (GDPR, art. 15 and 20) and its deletion
// (art. 17): everything the server keeps of a tenant, in one ZIP file,
// and all of it removed.

// exportReadme opens the ZIP file of an export.
const exportReadme = `invocheck: export of the data of a tenant

tenant.json     the tenant, its settings, domain mappings and OIDC login
                (without the client secret)
users.json      the users of its panel (without password hashes)
api_keys.json   its API keys (without the keys or their hashes)
jobs.json       its checks as the server records them
buffer/         the files of the checks still in the buffer
                (buffer/{job id}/invoice.xml, report.json, report.html)
archives.json   its archived checks (retention)
archive/        their files (archive/{job id}/...)
audit.json      its audit log
report_mails.json   the reports mailed to suppliers (address, by whom, when)
comments.json   the comments on its checks (check, author, when, text)
submit_links.json   its submission links (without the tokens)
seller_contacts.json  its seller contacts (address for report mails)
missing.txt     files the records name that were not found (if any)

The usage counts of the measurement (checks per day and mode, no
invoice content) are not part of the export; the platform keeps them
for billing.
`

type exportTenant struct {
	Slug          string         `json:"slug"`
	Name          string         `json:"name"`
	Enabled       bool           `json:"enabled"`
	Language      string         `json:"language"`
	CreatedAt     time.Time      `json:"created_at"`
	RetentionDays int            `json:"retention_days"`
	BlobProvider  string         `json:"blob_provider,omitempty"`
	Settings      store.Settings `json:"settings"`
	Domains       []string       `json:"domains,omitempty"`
	OIDC          *exportOIDC    `json:"oidc,omitempty"`
	ExportedAt    time.Time      `json:"exported_at"`
}

type exportOIDC struct {
	Enabled       bool     `json:"enabled"`
	Issuer        string   `json:"issuer"`
	ClientID      string   `json:"client_id"`
	Scopes        []string `json:"scopes,omitempty"`
	EmailClaim    string   `json:"email_claim,omitempty"`
	NameClaim     string   `json:"name_claim,omitempty"`
	GroupsClaim   string   `json:"groups_claim,omitempty"`
	AllowedGroups []string `json:"allowed_groups,omitempty"`
	AutoProvision bool     `json:"auto_provision"`
}

type exportUser struct {
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	Enabled     bool       `json:"enabled"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	OIDCSubject string     `json:"oidc_subject,omitempty"`
}

type exportKey struct {
	Name       string     `json:"name"`
	Hint       string     `json:"hint"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

type exportJob struct {
	ID          string     `json:"id"`
	Mode        string     `json:"mode"`
	State       string     `json:"state"`
	Language    string     `json:"language"`
	InputName   string     `json:"input_name,omitempty"`
	InputSize   int64      `json:"input_size"`
	CreatedAt   time.Time  `json:"created_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	ExpiresAt   time.Time  `json:"expires_at"`
	Verdict     string     `json:"verdict,omitempty"`
	Format      string     `json:"format,omitempty"`
	Error       string     `json:"error,omitempty"`
	CallbackURL string     `json:"callback_url,omitempty"`
	// InvoiceNumber, Seller and Buyer are what the invoice says, while
	// the job is not expired.
	InvoiceNumber string `json:"invoice_number,omitempty"`
	Seller        string `json:"seller,omitempty"`
	Buyer         string `json:"buyer,omitempty"`
	// Handled is the mark of a user who dealt with the check.
	Handled *exportHandled `json:"handled,omitempty"`
	// AssignedTo is the e-mail address of the user the check is
	// assigned to.
	AssignedTo string `json:"assigned_to,omitempty"`
}

type exportHandled struct {
	At   time.Time `json:"at"`
	By   string    `json:"by"`
	Note string    `json:"note,omitempty"`
}

type exportArchive struct {
	JobID     string    `json:"job_id"`
	Provider  string    `json:"provider"`
	Files     []string  `json:"files"`
	Size      int64     `json:"size"`
	Mode      string    `json:"mode"`
	InputName string    `json:"input_name,omitempty"`
	Verdict   string    `json:"verdict,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	// Encrypted: stored encrypted at rest (the export holds the
	// plaintext).
	Encrypted bool `json:"encrypted,omitempty"`
}

type exportAudit struct {
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target,omitempty"`
	Detail string    `json:"detail,omitempty"`
	IP     string    `json:"ip,omitempty"`
}

type exportReportMail struct {
	ID     string    `json:"id"`
	JobID  string    `json:"job_id"`
	To     string    `json:"to"`
	SentBy string    `json:"sent_by,omitempty"`
	SentAt time.Time `json:"sent_at"`
	Error  string    `json:"error,omitempty"`
}

type exportComment struct {
	ID     string    `json:"id"`
	JobID  string    `json:"job_id"`
	Author string    `json:"author,omitempty"`
	At     time.Time `json:"at"`
	Body   string    `json:"body"`
}

type exportSubmitLink struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Hint      string     `json:"hint"`
	CreatedBy string     `json:"created_by,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	Uploads   int64      `json:"uploads"`
	LastUse   *time.Time `json:"last_use,omitempty"`
	ForwardTo string     `json:"forward_to,omitempty"`
}

type exportSellerContact struct {
	ID       string `json:"id"`
	Seller   string `json:"seller"`
	Email    string `json:"email,omitempty"`
	AutoMail bool   `json:"auto_mail"`
	// Assignee is the address of the user responsible for the seller.
	Assignee  string    `json:"assignee,omitempty"`
	UpdatedBy string    `json:"updated_by,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MaxExports is the most exports written at the same time; each reads a
// tenant's whole archive and writes a copy of it to the disk.
const MaxExports = 2

// ErrExportBusy is the error of an export of a tenant whose export is
// being written already, or while MaxExports exports are.
var ErrExportBusy = errors.New("retention: an export is being written already")

// Export writes all data of the tenant as a ZIP file to w: its rows (no
// secrets: no password hashes, API key hashes, callback or OIDC client
// secret), the files of its jobs in the buffer and of its archive.
// ErrExportBusy if the tenant's export is being written already or
// MaxExports are.
func (m *Manager) Export(ctx context.Context, t *store.Tenant, w io.Writer) error {
	release, err := m.BeginExport(t.ID)
	if err != nil {
		return err
	}
	defer release()
	return m.WriteExport(ctx, t, w)
}

// BeginExport takes the export slot of the tenant: ErrExportBusy if its
// export is being written or handed out already, or MaxExports are. The
// caller writes the export with WriteExport and calls release once it is
// handed out: a panel writes it to a file in the data directory first,
// and a slot freed before its download ended let an owner who started
// download after download, each read slowly, fill the disk with copies of
// the tenant's archive (AE2).
//
// Across gateways on one database the slot is also the leader lease
// export:{tenant id} (HA milestone H6), renewed while the slot is held
// and given up with it: another gateway refuses the tenant's export with
// ErrExportBusy meanwhile. MaxExports stays per process (it bounds this
// gateway's disk).
func (m *Manager) BeginExport(tenantID int64) (release func(), err error) {
	m.exportMu.Lock()
	defer m.exportMu.Unlock()
	if m.exporting[tenantID] || len(m.exporting) >= MaxExports {
		return nil, ErrExportBusy
	}
	name := "export:" + strconv.FormatInt(tenantID, 10)
	if m.o.DB != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, held, err := m.o.DB.HoldLease(ctx, name, m.holder, ExportLease)
		cancel()
		if err != nil {
			return nil, err
		}
		if !held {
			return nil, ErrExportBusy
		}
	}
	m.exporting[tenantID] = true
	stop, held := make(chan struct{}), make(chan struct{})
	if m.o.DB != nil {
		go func() { m.holdExport(name, stop); close(held) }()
	} else {
		close(held)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stop)
			// A renewal under way would take the lease again after
			// the drop, for another ExportLease.
			<-held
			if m.o.DB != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				m.o.DB.DropLease(ctx, name, m.holder)
				cancel()
			}
			m.exportMu.Lock()
			delete(m.exporting, tenantID)
			m.exportMu.Unlock()
		})
	}, nil
}

// ExportLease is how long the lease of an export slot lasts without a
// renewal (a gateway that died while it wrote an export frees the
// tenant's slot after it); it is renewed every third of it.
const ExportLease = 2 * time.Minute

// holdExport renews the lease name until stop is closed.
func (m *Manager) holdExport(name string, stop <-chan struct{}) {
	t := time.NewTicker(ExportLease / 3)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if _, held, err := m.o.DB.HoldLease(ctx, name, m.holder, ExportLease); err != nil || !held {
			m.o.Log.Warn("export lease not renewed", "lease", name, "held", held, "error", fmt.Sprint(err))
		}
		cancel()
	}
}

// WriteExport writes the export of the tenant as Export does, in the slot
// the caller took with BeginExport.
func (m *Manager) WriteExport(ctx context.Context, t *store.Tenant, w io.Writer) error {
	z := zip.NewWriter(w)
	if err := m.export(ctx, t, z); err != nil {
		z.Close()
		return fmt.Errorf("retention: export of %s: %w", t.Slug, err)
	}
	return z.Close()
}

func (m *Manager) export(ctx context.Context, t *store.Tenant, z *zip.Writer) error {
	db := m.o.DB
	now := db.Now().UTC()
	file := func(name string) (io.Writer, error) {
		return z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
	}
	writeJSON := func(name string, v any) error {
		f, err := file(name)
		if err != nil {
			return err
		}
		e := json.NewEncoder(f)
		e.SetIndent("", "  ")
		return e.Encode(v)
	}
	f, err := file("README.txt")
	if err != nil {
		return err
	}
	io.WriteString(f, exportReadme)

	et := exportTenant{Slug: t.Slug, Name: t.Name, Enabled: t.Enabled, Language: t.Language, CreatedAt: t.CreatedAt,
		RetentionDays: t.RetentionDays, BlobProvider: t.BlobProvider, Settings: t.Settings, ExportedAt: now}
	ds, err := db.TenantDomains(ctx)
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.TenantID == t.ID {
			et.Domains = append(et.Domains, d.Domain)
		}
	}
	oc, err := db.OIDCConfig(ctx, t.ID)
	switch {
	case err == nil:
		et.OIDC = &exportOIDC{Enabled: oc.Enabled, Issuer: oc.Issuer, ClientID: oc.ClientID, Scopes: oc.Scopes,
			EmailClaim: oc.EmailClaim, NameClaim: oc.NameClaim, GroupsClaim: oc.GroupsClaim,
			AllowedGroups: oc.AllowedGroups, AutoProvision: oc.AutoProvision}
	case !errors.Is(err, store.ErrNotFound):
		return err
	}
	if err := writeJSON("tenant.json", et); err != nil {
		return err
	}

	us, err := db.Users(ctx, t.ID)
	if err != nil {
		return err
	}
	eu := []exportUser{}
	for _, u := range us {
		eu = append(eu, exportUser{Email: u.Email, Role: u.Role, Enabled: u.Enabled, CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt, OIDCSubject: u.OIDCSubject})
	}
	if err := writeJSON("users.json", eu); err != nil {
		return err
	}

	ks, err := db.APIKeys(ctx, t.ID)
	if err != nil {
		return err
	}
	ek := []exportKey{}
	for _, k := range ks {
		ek = append(ek, exportKey{Name: k.Name, Hint: k.Hint, CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt, ExpiresAt: k.ExpiresAt, RevokedAt: k.RevokedAt})
	}
	if err := writeJSON("api_keys.json", ek); err != nil {
		return err
	}

	// missing is bounded: a provider gone from the configuration would
	// name every file of a large archive.
	var missing []string
	more := 0
	miss := func(s string) {
		if len(missing) < maxMissing {
			missing = append(missing, s)
		} else {
			more++
		}
	}
	// The rows are read and written a page at a time, so the memory of an
	// export does not grow with the tenant's jobs, archives and log.
	f, err = file("jobs.json")
	if err != nil {
		return err
	}
	ja := &jsonArray{w: f}
	var lastJob *store.Job
	for {
		js, err := db.JobsAfter(ctx, t.ID, lastJob, exportPage)
		if err != nil {
			return err
		}
		for _, j := range js {
			var h *exportHandled
			if j.Handled != nil {
				h = &exportHandled{At: j.Handled.At, By: j.Handled.By, Note: j.Handled.Note}
			}
			var assigned string
			if j.Assignee != nil {
				assigned = j.Assignee.Email
			}
			ja.add(exportJob{Handled: h, AssignedTo: assigned, ID: j.ID, Mode: j.Mode, State: j.State, Language: j.Language, InputName: j.InputName,
				InputSize: j.InputSize, CreatedAt: j.CreatedAt, FinishedAt: j.FinishedAt, ExpiresAt: j.ExpiresAt,
				Verdict: j.Summary.Verdict, Format: j.Summary.Format, Error: j.Error, CallbackURL: j.CallbackURL,
				InvoiceNumber: j.Summary.Invoice.Number, Seller: j.Summary.Invoice.Seller, Buyer: j.Summary.Invoice.Buyer})
		}
		if len(js) < exportPage {
			break
		}
		lastJob = js[len(js)-1]
	}
	if err := ja.close(); err != nil {
		return err
	}
	// The files in the buffer of the jobs above, as they are (a job that
	// expires meanwhile is left out). By the rows, not the tenant's
	// directory: after a restore of an older database it may hold the
	// files of an earlier tenant of the slug, created after the backup.
	if m.o.Buffer != nil {
		lastJob = nil
		for {
			js, err := db.JobsAfter(ctx, t.ID, lastJob, exportPage)
			if err != nil {
				return err
			}
			for _, j := range js {
				for _, name := range Files {
					if err := m.copyFile(ctx, t, j.ID, name, "buffer/"+j.ID+"/"+name, file); err != nil {
						return err
					}
				}
			}
			if len(js) < exportPage {
				break
			}
			lastJob = js[len(js)-1]
		}
	}

	// The files of the archives first, then their rows: a ZIP file is
	// written one entry at a time.
	var lastArchive int64
	for {
		as, err := db.ArchivesAfter(ctx, t.ID, lastArchive, exportPage)
		if err != nil {
			return err
		}
		for _, a := range as {
			if m.o.Blobs == nil {
				miss("archive/" + a.JobID + ": no storage providers")
				continue
			}
			bs, _, err := m.o.Blobs.Get(a.Provider)
			if err != nil {
				miss(fmt.Sprintf("archive/%s: provider %s: %v", a.JobID, a.Provider, err))
				continue
			}
			for _, name := range a.Files {
				key := a.KeyPrefix + name
				rc, _, err := m.openObject(ctx, a, bs, key)
				if errors.Is(err, blob.ErrNotFound) {
					miss("archive/" + a.JobID + "/" + name)
					continue
				}
				if err != nil {
					return fmt.Errorf("archive/%s/%s: %w", a.JobID, name, &ProviderError{Provider: a.Provider, Err: err})
				}
				f, err := file("archive/" + a.JobID + "/" + path.Base(name))
				if err == nil {
					_, err = io.Copy(f, rc)
				}
				rc.Close()
				if err != nil {
					return err
				}
			}
		}
		if len(as) < exportPage {
			break
		}
		lastArchive = as[len(as)-1].ID
	}
	f, err = file("archives.json")
	if err != nil {
		return err
	}
	aa := &jsonArray{w: f}
	lastArchive = 0
	for {
		as, err := db.ArchivesAfter(ctx, t.ID, lastArchive, exportPage)
		if err != nil {
			return err
		}
		for _, a := range as {
			aa.add(exportArchive{JobID: a.JobID, Provider: a.Provider, Files: a.Files, Size: a.Size, Mode: a.Mode,
				InputName: a.InputName, Verdict: a.Verdict, CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt, Encrypted: a.Encrypted})
		}
		if len(as) < exportPage {
			break
		}
		lastArchive = as[len(as)-1].ID
	}
	if err := aa.close(); err != nil {
		return err
	}

	f, err = file("audit.json")
	if err != nil {
		return err
	}
	au := &jsonArray{w: f}
	var before int64
	for {
		es, err := db.AuditEvents(ctx, store.AuditFilter{Tenant: t.ID, Before: before, Limit: exportPage})
		if err != nil {
			return err
		}
		store.WithoutAdminIPs(es)
		for _, e := range es {
			au.add(exportAudit{At: e.At, Actor: e.Actor, Action: e.Action, Target: e.Target, Detail: e.Detail, IP: e.IP})
		}
		if len(es) < exportPage {
			break
		}
		before = es[len(es)-1].ID
	}
	if err := au.close(); err != nil {
		return err
	}
	f, err = file("report_mails.json")
	if err != nil {
		return err
	}
	rm := &jsonArray{w: f}
	var lastMail *store.ReportMail
	for {
		ms, err := db.ReportMailsAfter(ctx, t.ID, lastMail, exportPage)
		if err != nil {
			return err
		}
		for _, m := range ms {
			rm.add(exportReportMail{ID: m.ID, JobID: m.JobID, To: m.To, SentBy: m.SentBy, SentAt: m.SentAt, Error: m.Error})
		}
		if len(ms) < exportPage {
			break
		}
		lastMail = ms[len(ms)-1]
	}
	if err := rm.close(); err != nil {
		return err
	}
	f, err = file("comments.json")
	if err != nil {
		return err
	}
	cm := &jsonArray{w: f}
	var lastComment *store.Comment
	for {
		cs, err := db.CommentsAfter(ctx, t.ID, lastComment, exportPage)
		if err != nil {
			return err
		}
		for _, c := range cs {
			cm.add(exportComment{ID: c.ID, JobID: c.JobID, Author: c.Author, At: c.At, Body: c.Body})
		}
		if len(cs) < exportPage {
			break
		}
		lastComment = cs[len(cs)-1]
	}
	if err := cm.close(); err != nil {
		return err
	}
	// Submission links and seller contacts are bounded per tenant.
	ls, err := db.SubmitLinks(ctx, t.ID)
	if err != nil {
		return err
	}
	el := []exportSubmitLink{}
	for _, l := range ls {
		el = append(el, exportSubmitLink{ID: l.ID, Name: l.Name, Hint: l.Hint, CreatedBy: l.CreatedBy, CreatedAt: l.CreatedAt,
			ExpiresAt: l.ExpiresAt, Uploads: l.Uploads, LastUse: l.LastUse, ForwardTo: l.ForwardTo})
	}
	if err := writeJSON("submit_links.json", el); err != nil {
		return err
	}
	cs, err := db.SellerContacts(ctx, t.ID)
	if err != nil {
		return err
	}
	ec := []exportSellerContact{}
	for _, c := range cs {
		ec = append(ec, exportSellerContact{ID: c.ID, Seller: c.Name, Email: c.Email, AutoMail: !c.NoAutoMail, Assignee: c.Assignee, UpdatedBy: c.UpdatedBy, UpdatedAt: c.UpdatedAt})
	}
	if err := writeJSON("seller_contacts.json", ec); err != nil {
		return err
	}

	if len(missing) > 0 {
		f, err := file("missing.txt")
		if err != nil {
			return err
		}
		io.WriteString(f, strings.Join(missing, "\n")+"\n")
		if more > 0 {
			fmt.Fprintf(f, "and %d more\n", more)
		}
	}
	return nil
}

// maxMissing is the most lines of missing.txt.
const maxMissing = 1000

// exportPage is the number of rows an export reads at a time.
const exportPage = 500

// jsonArray writes a JSON array an element at a time, indented as
// json.Encoder.SetIndent("", "  ") would; the first error sticks.
type jsonArray struct {
	w   io.Writer
	n   int
	err error
}

func (a *jsonArray) add(v any) {
	if a.err != nil {
		return
	}
	b, err := json.MarshalIndent(v, "  ", "  ")
	if err != nil {
		a.err = err
		return
	}
	sep := ",\n  "
	if a.n == 0 {
		sep = "[\n  "
	}
	a.n++
	if _, err := io.WriteString(a.w, sep); err != nil {
		a.err = err
		return
	}
	_, a.err = a.w.Write(b)
}

// close ends the array.
func (a *jsonArray) close() error {
	if a.err != nil {
		return a.err
	}
	end := "\n]\n"
	if a.n == 0 {
		end = "[]\n"
	}
	_, a.err = io.WriteString(a.w, end)
	return a.err
}

// TempDir is where an export is written before it is handed out: the
// data directory (the parent of the buffer), not /tmp, which is a small
// tmpfs in the container; "" (the system's) without a buffer.
func (m *Manager) TempDir() string {
	return m.o.TempDir
}

// ExportTempPattern is the pattern of the temporary files of exports in
// TempDir (os.CreateTemp).
const ExportTempPattern = "export-*.zip.tmp"

// removeStaleExports removes the temporary files of exports in TempDir:
// at the start, before the panels serve, they are those of a process
// that ended while it wrote or sent an export. The system's temporary
// directory (no buffer) is left alone.
func (m *Manager) removeStaleExports() {
	dir := m.TempDir()
	if dir == "" {
		return
	}
	names, _ := filepath.Glob(filepath.Join(dir, ExportTempPattern))
	// And those of Encrypt (retention encrypt) cut off by a crash.
	more, _ := filepath.Glob(filepath.Join(dir, EncryptTempPattern))
	for _, n := range append(names, more...) {
		if err := os.Remove(n); err != nil {
			m.o.Log.Warn("removing an old export", "file", filepath.Base(n), "error", err.Error())
		}
	}
}

// copyFile copies the file name of the job from the buffer into the
// export's entry entry.
func (m *Manager) copyFile(ctx context.Context, t *store.Tenant, jobID, name, entry string, file func(string) (io.Writer, error)) error {
	in, _, err := m.o.Buffer.Open(ctx, t.ID, t.Slug, jobID, name)
	if errors.Is(err, buffer.ErrNotFound) {
		return nil // expired meanwhile
	}
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := file(entry)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, in)
	return err
}

// ErrShadowed: a tenant's deletion refused, as the objects below its slug
// include another provider's place or the data directory (AM2).
var ErrShadowed = errors.New("the objects below the slug include another provider's place or the data directory, of every tenant")

// DeleteTenant removes the tenant and all its data: it disables the
// tenant first (its sessions end, its keys stop working), then removes
// its buffer directory, every object below the tenant's slug in every
// provider, its rows (store.DB.DeleteTenant), and its buffer directory
// and objects once more: a check recorded after the first removal (a request
// authorised before the tenant was disabled) left its files behind with
// no row, and a new tenant given the slug exported them. A job the jobs
// manager checks after the rows are gone fails to record its result and
// removes its files. If a provider fails, the tenant stays (disabled)
// and the deletion can be run again; once its rows are deleted, a
// failure of the passes after them is ErrLeftovers.
//
// A tenant whose slug is the name of the directory (or prefix) another
// provider's place or the data directory lies in, inside an fs
// provider's, is not deleted, nothing changed: below its slug in the
// outer provider are all objects of the inner one, every tenant's, or
// the server's database and buffer (AM2).
func (m *Manager) DeleteTenant(ctx context.Context, t *store.Tenant) error {
	if m.o.Blobs != nil {
		if inner := m.o.Blobs.Shadowed(t.Slug); len(inner) > 0 {
			return fmt.Errorf("retention: delete %s: %w: blob provider %s; give each provider a place of its own first", t.Slug, ErrShadowed, strings.Join(inner, ", "))
		}
	}
	if err := m.o.DB.SetTenantEnabled(ctx, t.ID, false); err != nil {
		return fmt.Errorf("retention: delete %s: %w", t.Slug, err)
	}
	m.sweepMu.Lock()
	defer m.sweepMu.Unlock()
	m.countMu.Lock()
	defer m.countMu.Unlock()
	if err := m.removeBuffer(ctx, t); err != nil {
		return fmt.Errorf("retention: delete %s: %w", t.Slug, err)
	}
	if err := m.deleteObjects(ctx, t); err != nil {
		return err
	}
	if err := m.o.DB.DeleteTenant(ctx, t.ID); err != nil {
		return fmt.Errorf("retention: delete %s: %w", t.Slug, err)
	}
	// The rows are gone, so the deletion cannot be run again, and the
	// sweep of orphans leaves a slug without a tenant (AD4): a failure
	// of one pass does not skip the other.
	var errs []error
	if err := m.removeBuffer(ctx, t); err != nil {
		errs = append(errs, fmt.Errorf("retention: delete %s: %w (remove what is left of the buffer's %s/ by hand)", t.Slug, err, t.Slug))
	}
	// The objects once more, after the rows: the CLI deletes next to a
	// running server, whose archiving of a job of the tenant (not held by
	// this process's locks) may have recorded its archive after the first
	// pass; the row went with the tenant, the objects would stay. An
	// archiving whose row comes too late removes its objects itself
	// (AF2).
	if err := m.deleteObjects(ctx, t); err != nil {
		errs = append(errs, fmt.Errorf("%w (remove what is left below %s/ by hand)", err, t.Slug))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%w: %w", ErrLeftovers, errors.Join(errs...))
	}
	return nil
}

// ErrLeftovers wraps the error of a tenant's deletion that deleted its
// rows but left some of its files (in the buffer or a provider): the
// tenant is gone and the deletion cannot be run again; the caller
// records it as deleted (its audit entry) and names what is left.
var ErrLeftovers = errors.New("the tenant is deleted, but some of its files are left")

// deleteObjects deletes every object below the tenant's slug in every
// provider. A provider that fails does not keep the others from being
// cleared: past the tenant's rows, the deletion cannot be run again,
// and the objects the providers after a failing one hold would stay
// (review BF1).
func (m *Manager) deleteObjects(ctx context.Context, t *store.Tenant) error {
	if m.o.Blobs == nil {
		return nil
	}
	var errs []error
	seen := map[blob.Store]bool{}
	for _, name := range m.o.Blobs.Names() {
		bs, _, err := m.o.Blobs.Get(name)
		if err != nil || seen[bs] {
			continue
		}
		seen[bs] = true
		if err := deleteBelow(ctx, bs, t.Slug+"/"); err != nil {
			errs = append(errs, fmt.Errorf("retention: delete %s: %w", t.Slug, &ProviderError{Provider: name, Err: err}))
			continue
		}
		// The temporary files of Puts cut off by a crash or a lost
		// connection hold parts of the tenant's invoices too (AO2).
		if tr, ok := bs.(blob.TempRemover); ok {
			if _, err := tr.RemoveTemps(ctx, t.Slug+"/", time.Time{}); err != nil {
				errs = append(errs, fmt.Errorf("retention: delete %s: %w", t.Slug, &ProviderError{Provider: name, Err: err}))
			}
		}
	}
	return errors.Join(errs...)
}

// deleteBelow deletes every object of bs below prefix as it is listed:
// the keys of a tenant's whole archive, read first and deleted after,
// held memory by the number of its objects (AE3). The S3 provider lists
// page by page, the fs and SFTP providers a directory at a time (AI2); a
// listed key may be deleted before the next page or directory.
func deleteBelow(ctx context.Context, bs blob.Store, prefix string) error {
	for o, err := range bs.List(ctx, prefix) {
		if err != nil {
			return err
		}
		if err := bs.Delete(ctx, o.Key); err != nil {
			return err
		}
	}
	return nil
}

// removeBuffer removes the tenant's files in the buffer.
func (m *Manager) removeBuffer(ctx context.Context, t *store.Tenant) error {
	if m.o.Buffer == nil {
		return nil
	}
	return m.o.Buffer.RemoveTenant(ctx, t.Slug)
}

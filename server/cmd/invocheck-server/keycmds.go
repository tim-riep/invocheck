package main

import (
	"context"
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/tim-riep/invocheck/server/app"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

var errEncryptionOff = errors.New("encryption is off: configure blob.encryption.master_keys and blob.encryption.active")

// keysGenerate prints a new random master key.
func (c *cmd) keysGenerate(_ context.Context, args []string) error {
	if _, err := parse(c.flags("keys generate"), args, 0, ""); err != nil {
		return err
	}
	fmt.Fprintln(c.out, seal.NewKey())
	return nil
}

func (c *cmd) keys() (*seal.Keys, error) {
	if c.cfg == nil {
		return nil, errors.New("no configuration")
	}
	k, err := app.NewKeys(*c.cfg, c.db)
	if err == nil && k == nil {
		err = errEncryptionOff
	}
	return k, err
}

// keysStatus shows the master keys, which wrap the data keys, and how
// many archives of each tenant are encrypted.
func (c *cmd) keysStatus(ctx context.Context, args []string) error {
	if _, err := parse(c.flags("keys status"), args, 0, ""); err != nil {
		return err
	}
	k, err := c.keys()
	if err != nil && !errors.Is(err, errEncryptionOff) {
		return err
	}
	if k == nil {
		fmt.Fprintln(c.out, "encryption: off (new archives are stored in the clear)")
	} else {
		st, err := k.Status(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.out, "encryption: on, active master key %s\n", k.Master().Active())
		for _, id := range k.Master().IDs() {
			fmt.Fprintf(c.out, "  master key %s wraps %d data keys\n", id, st[id])
			delete(st, id)
		}
		for id, n := range st {
			fmt.Fprintf(c.out, "  master key %s (NOT CONFIGURED) wraps %d data keys: their archives cannot be read\n", id, n)
		}
	}
	ts, err := c.db.Tenants(ctx)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(c.out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "TENANT\tARCHIVES\tENCRYPTED")
	for _, t := range ts {
		n, enc, err := c.db.EncryptionStatus(ctx, t.ID)
		if err != nil {
			return err
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\n", t.Slug, n, enc)
	}
	return tw.Flush()
}

// keysRotate rewraps the data keys with the active master key; with
// -data-keys every tenant also gets a new data key for new archives.
func (c *cmd) keysRotate(ctx context.Context, args []string) error {
	fs := c.flags("keys rotate")
	dataKeys := fs.Bool("data-keys", false, "also give every tenant a new data key for its new archives")
	if _, err := parse(fs, args, 0, ""); err != nil {
		return err
	}
	k, err := c.keys()
	if err != nil {
		return err
	}
	n, err := k.Rotate(ctx)
	if err != nil {
		return err
	}
	detail := fmt.Sprintf("%d data keys rewrapped with master key %s", n, k.Master().Active())
	if *dataKeys {
		ts, err := c.db.Tenants(ctx)
		if err != nil {
			return err
		}
		ids := make([]int64, len(ts))
		for i, t := range ts {
			ids[i] = t.ID
		}
		if err := k.NewDataKeys(ctx, ids); err != nil {
			return err
		}
		detail += fmt.Sprintf(", %d new data keys", len(ids))
	}
	c.audit(ctx, store.Platform, store.AuditKeysRotate, "", detail)
	fmt.Fprintln(c.out, detail)
	fmt.Fprintln(c.out, "every data key is wrapped by the active master key now; the other master keys can go from the configuration once every server runs with this one active")
	return nil
}

// retentionEncrypt seals the archives written before encryption was on.
func (c *cmd) retentionEncrypt(ctx context.Context, args []string) error {
	if _, err := parse(c.flags("retention encrypt"), args, 0, ""); err != nil {
		return err
	}
	rm, done, err := c.retention()
	if err != nil {
		return err
	}
	defer done()
	res, err := rm.Encrypt(ctx)
	if errors.Is(err, retention.ErrEncryptionOff) {
		return errEncryptionOff
	}
	if res != (retention.EncryptResult{}) {
		c.audit(ctx, store.Platform, store.AuditEncrypt, "", fmt.Sprintf("%d archives encrypted, %d objects sealed, %d left with an object missing", res.Archives, res.Objects, res.Missing))
	}
	fmt.Fprintf(c.out, "%d archives encrypted (%d objects sealed)\n", res.Archives, res.Objects)
	if res.Missing > 0 {
		fmt.Fprintf(c.out, "%d archives left in the clear, an object is missing (see the log; retention reconcile)\n", res.Missing)
	}
	return err
}

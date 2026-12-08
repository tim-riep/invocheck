package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/tim-riep/invocheck/server/app"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

func (c *cmd) notifier() (*notify.Notifier, error) {
	if c.cfg == nil {
		return nil, errors.New("no configuration")
	}
	n, err := app.NewNotifier(*c.cfg, c.db, nil)
	if err == nil && n == nil {
		err = errors.New("notifications are off: configure notify.smtp_host and notify.from")
	}
	return n, err
}

// notifyTest sends a test mail to an address by the configured SMTP
// server.
func (c *cmd) notifyTest(ctx context.Context, args []string) error {
	rest, err := parse(c.flags("notify test"), args, 1, "an e-mail address")
	if err != nil {
		return err
	}
	to := store.NormalizeEmail(rest[0])
	if !store.ValidEmail(to) {
		return fmt.Errorf("%q is no e-mail address", rest[0])
	}
	n, err := c.notifier()
	if err != nil {
		return err
	}
	if err := n.Test(ctx, []string{to}); err != nil {
		return err
	}
	fmt.Fprintf(c.out, "test mail sent to %s\n", to)
	return nil
}

// notifyPending lists each tenant's events not yet notified and to whom
// they would go, without sending anything.
func (c *cmd) notifyPending(ctx context.Context, args []string) error {
	if _, err := parse(c.flags("notify pending"), args, 0, ""); err != nil {
		return err
	}
	n, err := c.notifier()
	if err != nil {
		return err
	}
	ts, err := c.db.Tenants(ctx)
	if err != nil {
		return err
	}
	for _, t := range ts {
		evs, err := n.Events(ctx, t)
		if err != nil {
			return err
		}
		sent, err := c.db.Notices(ctx, t.ID)
		if err != nil {
			return err
		}
		to, err := n.Recipients(ctx, t)
		if err != nil {
			return err
		}
		for _, e := range evs {
			state := "pending"
			if sent[e.Key] {
				state = "sent"
			}
			fmt.Fprintf(c.out, "%s\t%s\t%s\t%v\t%s\n", t.Slug, state, e.Kind, to, e.Text)
		}
	}
	return nil
}

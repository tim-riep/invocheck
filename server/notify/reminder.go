package notify

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// KindReminder is the prefix of the notice key of a user's reminder of
// its open checks; the user's id and the day follow.
const KindReminder = "reminder"

// ReminderHour is the hour (UTC) of a weekday from which the reminders
// are sent.
const ReminderHour = DigestHour

// reminderTop is the most checks a reminder names; the count is of all.
const reminderTop = 25

// reminderDue says the reminders of now's day are due: a weekday (Monday
// to Friday) from ReminderHour UTC.
func reminderDue(now time.Time) bool {
	now = now.UTC()
	return now.Weekday() != time.Saturday && now.Weekday() != time.Sunday && now.Hour() >= ReminderHour
}

// reminderKey is the notice key of the reminder of the user on now's day.
func reminderKey(userID int64, now time.Time) string {
	return KindReminder + ":" + strconv.FormatInt(userID, 10) + ":" + now.UTC().Format(time.DateOnly)
}

var reminderTexts = map[string]map[string]string{
	"en": {
		"subject1": "invocheck: 1 open check of %s",
		"subject":  "invocheck: %d open checks of %s",
		"intro1":   "1 check of %s in invocheck is assigned to you and not handled yet:",
		"intro":    "%d checks of %s in invocheck are assigned to you and not handled yet, the oldest first:",
		"since":    "since %s",
		"more":     "and %d more",
		"open":     "Your open checks in the panel:",
		"footer":   "You get this mail each weekday morning while checks are assigned to you; turn it off on your account page in the panel.",
	},
	"de": {
		"subject1": "invocheck: 1 offene Prüfung von %s",
		"subject":  "invocheck: %d offene Prüfungen von %s",
		"intro1":   "1 Prüfung von %s in invocheck ist Ihnen zugewiesen und noch nicht erledigt:",
		"intro":    "%d Prüfungen von %s in invocheck sind Ihnen zugewiesen und noch nicht erledigt, die älteste zuerst:",
		"since":    "seit %s",
		"more":     "und %d weitere",
		"open":     "Ihre offenen Prüfungen im Panel:",
		"footer":   "Diese E-Mail kommt an jedem Werktag morgens, solange Ihnen Prüfungen zugewiesen sind; Sie schalten sie im Panel auf Ihrer Konto-Seite ab.",
	},
}

func reminderText(lang, key string, args ...any) string {
	m, ok := reminderTexts[lang]
	if !ok {
		m = reminderTexts["en"]
	}
	return fmt.Sprintf(m[key], args...)
}

// Reminder is the mail that reminds the user to of its open checks of
// the tenant sender: the oldest ones js (each with the day it was
// assigned and a link to its page if the server has a panel address)
// and their count total.
func (n *Notifier) Reminder(lang, slug, sender, to string, js []*store.Job, total int) Report {
	var b strings.Builder
	subject := reminderText(lang, "subject", total, line(sender))
	if total == 1 {
		subject = reminderText(lang, "subject1", line(sender))
		b.WriteString(reminderText(lang, "intro1", line(sender)))
	} else {
		b.WriteString(reminderText(lang, "intro", total, line(sender)))
	}
	b.WriteString("\n\n")
	for _, j := range js {
		fmt.Fprintf(&b, "- %s", jobLine(lang, j))
		if j.Assignee != nil {
			fmt.Fprintf(&b, " (%s)", reminderText(lang, "since", j.Assignee.At.Format(time.DateOnly)))
		}
		b.WriteString("\n")
		if l := n.JobLink(slug, j.ID); l != "" {
			fmt.Fprintf(&b, "  %s\n", l)
		}
	}
	if more := total - len(js); more > 0 {
		fmt.Fprintf(&b, "- %s\n", reminderText(lang, "more", more))
	}
	if l := n.MyChecksLink(slug); l != "" {
		fmt.Fprintf(&b, "\n%s\n%s\n", reminderText(lang, "open"), l)
	}
	fmt.Fprintf(&b, "\n%s\n", reminderText(lang, "footer"))
	return Report{To: to, Sender: sender, Subject: line(subject), Text: b.String(), Automatic: true}
}

// reminders mails the tenant's users who want it the reminder of their
// open checks, once a weekday when due; sent are the notice keys sent,
// current collects the keys to keep. A user with no open checks gets no
// mail that day; a failed send is tried again at the next sweep.
func (n *Notifier) reminders(ctx context.Context, t *store.Tenant, sent, current map[string]bool) error {
	now := n.o.DB.Now()
	if !reminderDue(now) {
		return nil
	}
	us, err := n.o.DB.ReminderUsers(ctx, t.ID)
	if err != nil {
		return err
	}
	lang := "en"
	if t.Language == "de" {
		lang = "de"
	}
	sender := t.Name
	if sender == "" {
		sender = t.Slug
	}
	var errs []error
	var done []string
	for _, u := range us {
		key := reminderKey(u.ID, now)
		current[key] = true
		if sent[key] {
			continue
		}
		js, total, err := n.o.DB.OpenAssigned(ctx, t.ID, u.ID, reminderTop)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if total > 0 {
			if err := n.SendReport(ctx, n.Reminder(lang, t.Slug, sender, u.Email, js, total)); err != nil {
				errs = append(errs, err)
				continue
			}
			n.o.Log.Info("notify: reminder sent", "tenant", t.Slug, "user", u.ID, "checks", total)
		}
		done = append(done, key)
	}
	if len(done) > 0 {
		errs = append(errs, n.o.DB.AddNotices(context.WithoutCancel(ctx), t.ID, done))
	}
	return errors.Join(errs...)
}

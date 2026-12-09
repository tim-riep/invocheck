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
		"subject1":  "invocheck: 1 open check of %s",
		"subject":   "invocheck: %d open checks of %s",
		"intro1":    "1 check of %s in invocheck is assigned to you and not handled yet:",
		"intro":     "%d checks of %s in invocheck are assigned to you and not handled yet, the oldest first:",
		"since":     "since %s",
		"more":      "and %d more",
		"open":      "Your open checks in the panel:",
		"usubject1": "invocheck: 1 open invalid or rejected check of %s without anyone responsible",
		"usubject":  "invocheck: %d open invalid or rejected checks of %s without anyone responsible",
		"unone":     "No check of %s in invocheck is assigned to you and not handled.",
		"uintro1":   "1 invalid or rejected check of %s is assigned to nobody and not handled yet:",
		"uintro":    "%d invalid or rejected checks of %s are assigned to nobody and not handled yet, the oldest first:",
		"uopen":     "The open invalid or rejected checks without anyone responsible in the panel:",
		"footer":    "You get this mail each weekday morning while checks are assigned to you; turn it off on your account page in the panel.",
		"ufooter":   "You get this mail each weekday morning while checks are assigned to you or invalid or rejected checks to nobody; change it on your account page in the panel.",
	},
	"de": {
		"subject1":  "invocheck: 1 offene Prüfung von %s",
		"subject":   "invocheck: %d offene Prüfungen von %s",
		"intro1":    "1 Prüfung von %s in invocheck ist Ihnen zugewiesen und noch nicht erledigt:",
		"intro":     "%d Prüfungen von %s in invocheck sind Ihnen zugewiesen und noch nicht erledigt, die älteste zuerst:",
		"since":     "seit %s",
		"more":      "und %d weitere",
		"open":      "Ihre offenen Prüfungen im Panel:",
		"usubject1": "invocheck: 1 offene ungültige oder abgewiesene Prüfung von %s ohne Zuständigen",
		"usubject":  "invocheck: %d offene ungültige oder abgewiesene Prüfungen von %s ohne Zuständigen",
		"unone":     "Ihnen ist keine offene Prüfung von %s in invocheck zugewiesen.",
		"uintro1":   "1 ungültige oder abgewiesene Prüfung von %s ist niemandem zugewiesen und noch nicht erledigt:",
		"uintro":    "%d ungültige oder abgewiesene Prüfungen von %s sind niemandem zugewiesen und noch nicht erledigt, die älteste zuerst:",
		"uopen":     "Die offenen ungültigen oder abgewiesenen Prüfungen ohne Zuständigen im Panel:",
		"footer":    "Diese E-Mail kommt an jedem Werktag morgens, solange Ihnen Prüfungen zugewiesen sind; Sie schalten sie im Panel auf Ihrer Konto-Seite ab.",
		"ufooter":   "Diese E-Mail kommt an jedem Werktag morgens, solange Ihnen Prüfungen oder ungültige oder abgewiesene Prüfungen niemandem zugewiesen sind; Sie ändern das im Panel auf Ihrer Konto-Seite.",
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
// and their count total. With unassigned (the user's reminder is
// store.ReminderUnassigned) it also names the oldest open invalid checks
// assigned to nobody, ujs, and their count utotal.
func (n *Notifier) Reminder(lang, slug, sender, to string, js []*store.Job, total int, unassigned bool, ujs []*store.Job, utotal int) Report {
	var b strings.Builder
	var subject string
	switch {
	case total == 1:
		subject = reminderText(lang, "subject1", line(sender))
		b.WriteString(reminderText(lang, "intro1", line(sender)))
	case total > 1:
		subject = reminderText(lang, "subject", total, line(sender))
		b.WriteString(reminderText(lang, "intro", total, line(sender)))
	default:
		b.WriteString(reminderText(lang, "unone", line(sender)))
	}
	b.WriteString("\n\n")
	n.reminderJobs(&b, lang, slug, js, total, true)
	if total > 0 {
		if l := n.MyChecksLink(slug); l != "" {
			fmt.Fprintf(&b, "\n%s\n%s\n", reminderText(lang, "open"), l)
		}
	}
	footer := "footer"
	if unassigned {
		footer = "ufooter"
		if utotal > 0 {
			if subject == "" {
				subject = reminderText(lang, "usubject", utotal, line(sender))
				if utotal == 1 {
					subject = reminderText(lang, "usubject1", line(sender))
				}
			}
			if total > 0 {
				b.WriteString("\n")
			}
			if utotal == 1 {
				b.WriteString(reminderText(lang, "uintro1", line(sender)))
			} else {
				b.WriteString(reminderText(lang, "uintro", utotal, line(sender)))
			}
			b.WriteString("\n\n")
			n.reminderJobs(&b, lang, slug, ujs, utotal, false)
			if l := n.UnassignedLink(slug); l != "" {
				fmt.Fprintf(&b, "\n%s\n%s\n", reminderText(lang, "uopen"), l)
			}
		}
	}
	fmt.Fprintf(&b, "\n%s\n", reminderText(lang, footer))
	return Report{To: to, Sender: sender, Subject: line(subject), Text: b.String(), Automatic: true}
}

// reminderJobs writes the lines of the checks js of total, with the day
// each was assigned if since, and their links.
func (n *Notifier) reminderJobs(b *strings.Builder, lang, slug string, js []*store.Job, total int, since bool) {
	for _, j := range js {
		fmt.Fprintf(b, "- %s", jobLine(lang, j))
		if since && j.Assignee != nil {
			fmt.Fprintf(b, " (%s)", reminderText(lang, "since", j.Assignee.At.Format(time.DateOnly)))
		}
		b.WriteString("\n")
		if l := n.JobLink(slug, j.ID); l != "" {
			fmt.Fprintf(b, "  %s\n", l)
		}
	}
	if more := total - len(js); more > 0 {
		fmt.Fprintf(b, "- %s\n", reminderText(lang, "more", more))
	}
}

// reminders mails the tenant's users who want it the reminder of their
// open checks (and, if they chose so, of the open invalid checks assigned
// to nobody), once a weekday when due; sent are the notice keys sent,
// current collects the keys to keep. A user with nothing to name gets no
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
		unassigned := u.Reminder == store.ReminderUnassigned
		var ujs []*store.Job
		var utotal int
		if unassigned {
			if ujs, utotal, err = n.o.DB.OpenUnassigned(ctx, t.ID, reminderTop); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		if total > 0 || utotal > 0 {
			if err := n.SendReport(ctx, n.Reminder(lang, t.Slug, sender, u.Email, js, total, unassigned, ujs, utotal)); err != nil {
				errs = append(errs, err)
				continue
			}
			n.o.Log.Info("notify: reminder sent", "tenant", t.Slug, "user", u.ID, "checks", total, "unassigned", utotal)
		}
		done = append(done, key)
	}
	if len(done) > 0 {
		errs = append(errs, n.o.DB.AddNotices(context.WithoutCancel(ctx), t.ID, done))
	}
	return errors.Join(errs...)
}

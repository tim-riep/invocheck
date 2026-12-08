package measure

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Modes of a check, the same words as the modes of a job.
const (
	ModeSync     = "sync"
	ModePoll     = "poll"
	ModeCallback = "callback"
	// ModeMail is a check of an invoice attached to a mail.
	ModeMail = "mail"
)

// Event is one check.
type Event struct {
	TenantID int64  `json:"tenant"`
	Mode     string `json:"mode"`
	// At is the time of the check in Unix seconds, truncated to the minute.
	At        int64  `json:"at"`
	Countable bool   `json:"countable"`
	KeyHash   string `json:"key,omitempty"`
	// Verdict is "valid", "invalid", "reject" or "unchecked".
	Verdict string `json:"verdict"`
	// Format is the input format, for example "ubl-invoice", or "unknown".
	Format string `json:"format"`
	// Worker names the process that did the check.
	Worker string `json:"worker,omitempty"`
	// Check is the id of the check (the job id), if the reporter knows
	// it: the store counts one check once, also when two workers
	// report it (a gateway failover after the first had checked it) or
	// a job is checked again after a crash.
	Check string `json:"check,omitempty"`
}

// Minute truncates t to the minute in Unix seconds, the At of an event.
func Minute(t time.Time) int64 { return t.UTC().Truncate(time.Minute).Unix() }

var hexHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// checkID is the form of Event.Check.
var checkID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidCheckID reports whether s can be the Check of an event.
func ValidCheckID(s string) bool { return checkID.MatchString(s) }

// Validate checks the fields an ingest relies on.
func (e Event) Validate() error {
	switch {
	case e.TenantID <= 0:
		return errors.New("tenant must be positive")
	case e.Mode != ModeSync && e.Mode != ModePoll && e.Mode != ModeCallback && e.Mode != ModeMail:
		return fmt.Errorf("mode %q: use sync, poll, callback or mail", e.Mode)
	case e.At < minAt || e.At > maxAt:
		// Milliseconds sent as seconds, or a clock gone wrong: the day
		// of the rollups must be a date of four-digit years.
		return errors.New("at must be a time from 2000 to 9999 in Unix seconds")
	case e.Countable && !hexHash.MatchString(e.KeyHash):
		return errors.New("a countable event needs a key of 64 lower case hex digits")
	case !e.Countable && e.KeyHash != "":
		return errors.New("an event that is not countable has no key")
	case e.Verdict == "" || len(e.Verdict) > 32:
		return errors.New("verdict is empty or too long")
	case len(e.Format) > 32 || len(e.Worker) > 128:
		return errors.New("format or worker too long")
	case e.Check != "" && !checkID.MatchString(e.Check):
		return errors.New("check: 1 to 64 letters, digits, _ and -")
	case !text(e.Verdict) || !text(e.Format) || !text(e.Worker):
		return errors.New("verdict, format and worker must be UTF-8 without NUL")
	}
	return nil
}

// text reports whether s can be stored on both databases: PostgreSQL
// refuses a NUL byte and bytes that are not UTF-8 (JSON's \u0000 decodes
// to a NUL). Its error was a 500, so the outbox sent the batch again and
// again, and every later batch of the reporter waited behind it; a
// refused batch (400) is dropped at once.
func text(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }

// minAt and maxAt bound the time of an event: 2000-01-01 and the last
// second of 9999, in Unix seconds.
const (
	minAt = 946684800
	maxAt = 253402300799
)

// Batch is a package of events a reporter sends at once. Its id is chosen
// by the reporter and makes a retry idempotent.
type Batch struct {
	ID     string  `json:"id"`
	Source string  `json:"source"`
	Events []Event `json:"events"`
}

// MaxBatchEvents is the most events in one batch.
const MaxBatchEvents = 10000

var batchID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{8,128}$`)

// Validate checks the id and every event.
func (b Batch) Validate() error {
	if !batchID.MatchString(b.ID) {
		return errors.New("id: 8 to 128 letters, digits and _.:-")
	}
	if len(b.Source) > 128 || !text(b.Source) {
		return errors.New("source too long, or not UTF-8 without NUL")
	}
	if len(b.Events) > MaxBatchEvents {
		return fmt.Errorf("more than %d events", MaxBatchEvents)
	}
	for i, e := range b.Events {
		if err := e.Validate(); err != nil {
			return fmt.Errorf("event %d: %w", i, err)
		}
	}
	return nil
}

// Recorder takes the event of each check. The in-process measurement
// store is one (tests use it), the outbox (measure/outbox) the other.
type Recorder interface {
	Record(ctx context.Context, e Event) error
}

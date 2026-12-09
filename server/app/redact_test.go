package app

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"testing"
)

// infoLogs collects the info lines (and above) of every server the tests
// of this package start, and of slog.Default; TestMain greps them for
// what must never be logged (see logLeaks).
var infoLogs = &syncBuffer{}

// testLogger is the logger of a test server: its info lines go to
// infoLogs, and all its lines (debug too) to extra if set.
func testLogger(extra *syncBuffer) *slog.Logger {
	h := slog.Handler(slog.NewTextHandler(infoLogs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if extra != nil {
		h = fanout{h, slog.NewTextHandler(extra, &slog.HandlerOptions{Level: slog.LevelDebug})}
	}
	return slog.New(h)
}

// fanout sends each record to every handler that wants its level.
type fanout []slog.Handler

func (f fanout) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range f {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (f fanout) Handle(ctx context.Context, r slog.Record) error {
	for _, h := range f {
		if h.Enabled(ctx, r.Level) {
			if err := h.Handle(ctx, r.Clone()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f fanout) WithAttrs(as []slog.Attr) slog.Handler {
	out := make(fanout, len(f))
	for i, h := range f {
		out[i] = h.WithAttrs(as)
	}
	return out
}

func (f fanout) WithGroup(name string) slog.Handler {
	out := make(fanout, len(f))
	for i, h := range f {
		out[i] = h.WithGroup(name)
	}
	return out
}

// Secrets the tests use, and patterns of what must not be logged at info.
var (
	testSecrets = []string{testPassword, clientSecret, "a-callback-secret-of-acme", "Bearer "}
	leakPattern = []*regexp.Regexp{
		regexp.MustCompile(`ick_[a-z0-9]{8}_[A-Za-z0-9]+`),                // API keys
		regexp.MustCompile(`ics_[a-z2-7]{7,}`),                            // tokens of share links (review BW1)
		regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z.]+`), // e-mail addresses
		regexp.MustCompile(`(?i)\b(password|passwd|secret|client_secret|token|session|cookie|authorization|code_verifier)=`),
	}
)

// logLeaks returns the lines of logs that hold a secret, an API key, an
// e-mail address or an attribute named like a secret.
func logLeaks(logs string) []string {
	var out []string
	for _, line := range strings.Split(logs, "\n") {
		for _, s := range testSecrets {
			if strings.Contains(line, s) {
				out = append(out, fmt.Sprintf("secret %q in: %s", s, line))
			}
		}
		for _, re := range leakPattern {
			if m := re.FindString(line); m != "" {
				out = append(out, fmt.Sprintf("%q in: %s", m, line))
			}
		}
	}
	return out
}

func TestLogLeaks(t *testing.T) {
	for _, line := range []string{
		`level=INFO msg=login email=owner@acme.test`,
		`level=INFO msg=x key=ick_abcd1234_AAAAbbbbCCCC`,
		`level=WARN msg=x client_secret=xyz`,
		`level=INFO msg=request method=GET path=/acme/share/ics_abcdefghijklmnop status=200`,
		`level=INFO msg=x detail="` + testPassword + `"`,
	} {
		if len(logLeaks(line)) == 0 {
			t.Errorf("not caught: %s", line)
		}
	}
	if l := logLeaks(`level=INFO msg=request method=GET path=/acme/panel/ status=200 api_key=3 user=7 tenant=acme`); len(l) != 0 {
		t.Errorf("a clean line is caught: %v", l)
	}
}

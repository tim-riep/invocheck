// Package rulebox runs the tenants' own rules (the rules of a rule
// profile, an XSLT or a Schematron schema) in a child process bounded in
// memory. The XSLT engine counts a run's steps but not the memory they
// take: a string doubled forty times is a few steps and a terabyte, so
// rules run in the server's process could end it, and with it every
// tenant's checks. A child process that runs out of memory ends alone,
// and the run is a failed run of the rules (a fatal finding of the
// profile).
//
// The child is the server's own binary started with ChildEnv set: its main
// calls Child before anything else. It gets no environment besides, so
// no secret of the server's environment reaches it.
package rulebox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck"
)

// ChildEnv is set to "1" in the environment of a child; MemoryEnv holds
// its memory limit in bytes.
const (
	ChildEnv  = "INVOCHECK_RULES_CHILD"
	MemoryEnv = "INVOCHECK_RULES_MEMORY"
)

// DefaultMemory is the memory (data segment) a child may take.
const DefaultMemory = 1 << 30

// Runner is an invocheck.RuleRunner that runs each run of rules in a
// child process.
type Runner struct {
	exe    string
	memory int64
	sem    chan struct{}
}

// New returns a Runner that starts exe as the child, each with at most
// memory bytes of data segment (0: DefaultMemory), at most concurrency
// at once (0: the number of CPUs).
func New(exe string, memory int64, concurrency int) *Runner {
	if memory <= 0 {
		memory = DefaultMemory
	}
	if concurrency <= 0 {
		concurrency = runtime.NumCPU()
	}
	return &Runner{exe: exe, memory: memory, sem: make(chan struct{}, concurrency)}
}

// request is what a child reads from its standard input.
type request struct {
	XSLT      string `json:"xslt"`
	Billing   string `json:"billing"`
	TimeoutMS int64  `json:"timeout_ms"`
	MaxSteps  int64  `json:"max_steps"`
	MaxOutput int64  `json:"max_output"`
}

// response is what a child writes to its standard output.
type response struct {
	Output string `json:"output"`
	Error  string `json:"error,omitempty"`
}

// RunRules runs the rules in a child process (invocheck.RuleRunner).
func (r *Runner) RunRules(ctx context.Context, xslt, billing string, lim invocheck.RuleLimits) (string, error) {
	select {
	case r.sem <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-r.sem }()
	// The time limit counts from here, not from the wait for a slot.
	if lim.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, lim.Timeout)
		defer cancel()
	}
	in, err := json.Marshal(request{XSLT: xslt, Billing: billing, TimeoutMS: lim.Timeout.Milliseconds(),
		MaxSteps: lim.MaxSteps, MaxOutput: lim.MaxOutputBytes})
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, r.exe)
	cmd.Env = []string{ChildEnv + "=1", MemoryEnv + "=" + strconv.FormatInt(r.memory, 10), "GOMAXPROCS=2"}
	cmd.Stdin = bytes.NewReader(in)
	// The SVRL is bounded by MaxOutputBytes; JSON escaping at most
	// sixfolds it.
	out := &capped{max: 6*max(lim.MaxOutputBytes, 1<<20) + 64<<10}
	errOut := &capped{max: 16 << 10}
	cmd.Stdout, cmd.Stderr = out, errOut
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("the rules ran longer than %v", lim.Timeout)
		}
		return "", ctx.Err()
	}
	if err != nil {
		// The Go runtime ends a child out of memory with "out of
		// memory" or "cannot allocate memory", the race detector's with
		// "failed to allocate".
		if e := errOut.String(); strings.Contains(e, "out of memory") || strings.Contains(e, "cannot allocate memory") ||
			strings.Contains(e, "failed to allocate") {
			return "", fmt.Errorf("the rules took more than %d MiB of memory", r.memory>>20)
		}
		return "", fmt.Errorf("the run of the rules failed: %v", err)
	}
	if out.over {
		return "", errors.New("the rules reported too much")
	}
	var resp response
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		return "", fmt.Errorf("the run of the rules answered no result: %v", err)
	}
	if resp.Error != "" {
		return "", errors.New(resp.Error)
	}
	return resp.Output, nil
}

// capped is a buffer that keeps at most max bytes and notes more.
type capped struct {
	bytes.Buffer
	max  int64
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - int64(c.Len()); int64(len(p)) > room {
		c.over = true
		c.Buffer.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return c.Buffer.Write(p)
}

// IsChild reports whether this process was started as a child.
func IsChild() bool { return os.Getenv(ChildEnv) == "1" }

// Child runs the request on standard input under the memory limit of
// MemoryEnv, writes the answer to standard output and returns the exit
// code.
func Child() int {
	if m, err := strconv.ParseInt(os.Getenv(MemoryEnv), 10, 64); err == nil && m > 0 {
		if err := limitMemory(m); err != nil {
			fmt.Fprintln(os.Stderr, "rulebox: limiting the memory:", err)
			return 1
		}
	}
	var req request
	if err := json.NewDecoder(io.Reader(os.Stdin)).Decode(&req); err != nil {
		fmt.Fprintln(os.Stderr, "rulebox: reading the request:", err)
		return 1
	}
	lim := invocheck.RuleLimits{Timeout: time.Duration(req.TimeoutMS) * time.Millisecond, MaxSteps: req.MaxSteps,
		MaxOutputBytes: req.MaxOutput}
	var resp response
	out, err := invocheck.RunRules(context.Background(), req.XSLT, req.Billing, lim)
	if err != nil {
		resp.Error = err.Error()
	} else {
		resp.Output = out
	}
	if err := json.NewEncoder(os.Stdout).Encode(resp); err != nil {
		return 1
	}
	return 0
}

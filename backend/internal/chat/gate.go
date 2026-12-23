package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"leadecho/internal/tools"
)

// Tool gate modes (TOOL_GATE_MODE).
const (
	GateWatch   = "watch"   // ask and log; the tool always runs
	GateEnforce = "enforce" // the tool runs only when the gate allows it
)

const (
	gateTimeout     = 500 * time.Millisecond // how long a call waits for a decision
	gateHTTPTimeout = 5 * time.Second        // one request, off the call's path
	gateMaxFailures = 3                      // in a row, before the gate is left alone
	gatePause       = 30 * time.Second
	gateOutcomeTry  = 3
)

// gate asks a CloakPipe gate about every tool call before it runs and reports
// what became of it. See deploy/cloakpipe/README.md.
type gate struct {
	ToolSet
	url, token string
	enforce    bool
	workspaces []string // empty: all
	logger     zerolog.Logger

	timeout, pause, retryWait time.Duration

	mu          sync.Mutex
	failures    int
	pausedUntil time.Time
}

// WithGate puts the gate at url in front of ts, for the comma-separated
// workspace ids (all when empty). Without a url it returns ts.
func WithGate(ts ToolSet, url, token, mode, workspaces string, logger zerolog.Logger) ToolSet {
	if url == "" {
		return ts
	}
	return &gate{ToolSet: ts, url: strings.TrimRight(url, "/"), token: strings.TrimSpace(token), enforce: mode == GateEnforce, logger: logger,
		workspaces: strings.FieldsFunc(workspaces, func(r rune) bool { return r == ',' || r == ' ' }),
		timeout:    gateTimeout, pause: gatePause, retryWait: time.Second}
}

// decision is the gate's answer to POST /decide.
type decision struct {
	Decision string          `json:"decision"` // allow | deny | approve | replay
	Call     *uint64         `json:"call"`
	Reason   string          `json:"reason"`
	Mode     string          `json:"mode"`
	Result   json.RawMessage `json:"result"`
	err      error
}

// outcome is what POST /outcome is told. Only a fixed status is ever sent: the
// gate stores the result of a side effect to replay it, and tool output holds
// customer data. Error means the tool's effect is unknown.
type outcome struct {
	Call    uint64 `json:"call"`
	Result  string `json:"result,omitempty"`
	IsError bool   `json:"is_error,omitempty"`
	Error   string `json:"error,omitempty"`
}

var errGateUnavailable = &tools.Error{Msg: "This action could not be checked against the tool policy, so it was not run. Try again shortly."}

func (g *gate) Call(ctx context.Context, ws string, scopes []string, name string, args json.RawMessage) (any, error) {
	if len(g.workspaces) > 0 && !slices.Contains(g.workspaces, ws) {
		return g.ToolSet.Call(ctx, ws, scopes, name, args)
	}
	if g.paused() {
		if g.enforce {
			return nil, errGateUnavailable
		}
		return g.ToolSet.Call(ctx, ws, scopes, name, args)
	}

	// Asked in the background, so that the call id of an answer that comes too
	// late is still learned and settled.
	answer := make(chan decision, 1)
	go func() { answer <- g.decide(name, args) }()
	var d decision
	late := false
	timer := time.NewTimer(g.timeout)
	defer timer.Stop()
	select {
	case d = <-answer:
		g.logDecision(name, d)
		g.record(d.err == nil)
	case <-timer.C:
		late, d.err = true, errors.New("timed out")
		g.logDecision(name, d)
		g.record(false)
	case <-ctx.Done(): // the caller left; says nothing about the gate
		late, d.err = true, ctx.Err()
	}

	out := outcome{Error: "the tool did not return"} // stands if the tool panics
	defer func() {
		// ponytail: not awaited at shutdown; the gate then marks the call unknown when it next restarts.
		go func() {
			if late {
				if d = <-answer; d.err == nil {
					g.logDecision(name, d)
				}
			}
			if d.Decision == "allow" {
				out.Call = *d.Call
				g.report(name, out)
			}
		}()
	}()

	if g.enforce {
		notRun := outcome{Result: "not run", IsError: true}
		switch {
		case d.err != nil:
			out = notRun
			return nil, errGateUnavailable
		case d.Mode == "shadow": // allows what it would refuse
			out = notRun
			g.logger.Error().Str("tool", name).Msg("tool gate: TOOL_GATE_MODE is enforce but the gate runs in shadow mode; call refused")
			return nil, errGateUnavailable
		case d.Decision == "replay":
			return map[string]any{"status": "already done earlier, not run again", "result": d.Result}, nil
		case d.Decision == "approve":
			return nil, &tools.Error{Msg: "This action needs approval under the tool policy, so it was not run."}
		case d.Decision != "allow":
			return nil, &tools.Error{Msg: "This action was refused by the tool policy (" + reasonCode(d.Reason) + ")."}
		}
	}

	res, err := g.ToolSet.Call(ctx, ws, scopes, name, args)
	out = outcomeOf(ctx, err)
	return res, err
}

// outcomeOf: a tool that says no (tools.Error) does so before it changes
// anything, so the call may be repeated. After a cancellation, a timeout or an
// internal error nobody knows, and the gate must not take a repeat for safe.
func outcomeOf(ctx context.Context, err error) outcome {
	var te *tools.Error
	switch {
	case err == nil:
		return outcome{Result: "ok"}
	case ctx.Err() != nil:
		return outcome{Error: "cancelled or timed out"}
	case errors.As(err, &te), errors.Is(err, tools.ErrUnknownTool):
		return outcome{Result: "failed", IsError: true}
	}
	return outcome{Error: "internal error"}
}

func (g *gate) decide(name string, args json.RawMessage) decision {
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	var d decision
	status, err := g.post("/decide", map[string]any{"tool": name, "arguments": args}, &d)
	switch {
	case err != nil:
		return decision{err: err}
	case status != http.StatusOK:
		return decision{err: fmt.Errorf("status %d", status)}
	}
	switch d.Decision {
	case "allow":
		if d.Call == nil {
			return decision{err: errors.New("allow without a call id")}
		}
	case "deny", "approve", "replay":
	default:
		return decision{err: errors.New("unknown decision")}
	}
	return d
}

func (g *gate) report(name string, out outcome) {
	var status int
	var err error
	for try := range gateOutcomeTry {
		time.Sleep(time.Duration(try) * g.retryWait)
		// 404: not awaiting an outcome (any more), so sending it again is no use.
		if status, err = g.post("/outcome", out, nil); err == nil && (status == http.StatusOK || status == http.StatusNotFound) {
			break
		}
	}
	if err != nil || status != http.StatusOK {
		g.logger.Warn().Err(err).Int("status", status).Str("tool", name).Msg("tool gate: outcome not recorded")
	}
}

// post does not use the request's context: decisions and outcomes outlive it.
func (g *gate) post(path string, body, into any) (int, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return 0, errors.New("arguments are not valid JSON") // the cause may quote them
	}
	ctx, cancel := context.WithTimeout(context.Background(), gateHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.url+path, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	if into != nil && resp.StatusCode == http.StatusOK && json.Unmarshal(raw, into) != nil {
		return 0, errors.New("answer is not the expected JSON")
	}
	return resp.StatusCode, nil
}

func (g *gate) paused() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return time.Now().Before(g.pausedUntil)
}

// record counts failures in a row; the first one after a pause pauses again.
func (g *gate) record(ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if ok {
		g.failures = 0
		return
	}
	if g.failures++; g.failures >= gateMaxFailures {
		g.pausedUntil = time.Now().Add(g.pause)
		g.logger.Warn().Dur("pause", g.pause).Msg("tool gate: not answering, paused")
	}
}

// logDecision logs whatever is not a plain allow: tool and reason code only,
// never the gate's message or data, which may describe the arguments.
func (g *gate) logDecision(name string, d decision) {
	switch {
	case d.err != nil:
		g.logger.Warn().Err(d.err).Str("tool", name).Msg("tool gate: no usable answer")
	case d.Decision != "allow":
		g.logger.Warn().Str("tool", name).Str("decision", d.Decision).Str("reason", reasonCode(d.Reason)).Bool("enforced", g.enforce).Msg("tool gate: call not allowed")
	}
}

var reasonRe = regexp.MustCompile(`^[a-z_]{1,40}$`)

func reasonCode(s string) string {
	switch {
	case s == "":
		return "none"
	case !reasonRe.MatchString(s):
		return "unrecognised"
	}
	return s
}

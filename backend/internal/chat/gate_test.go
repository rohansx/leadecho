package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"leadecho/internal/tools"
)

const gateSecretArg = "customer-secret-text"

// fakeGate answers every /decide the same way and records what it is sent.
type fakeGate struct {
	*httptest.Server
	decides  atomic.Int32
	asked    chan map[string]any
	outcomes chan map[string]any
}

func newFakeGate(t *testing.T, status int, answer string, delay time.Duration) *fakeGate {
	t.Helper()
	g := &fakeGate{asked: make(chan map[string]any, 20), outcomes: make(chan map[string]any, 20)}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/outcome" {
			g.outcomes <- body
			_, _ = io.WriteString(w, `{"recorded":true}`)
			return
		}
		g.decides.Add(1)
		g.asked <- body
		time.Sleep(delay)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(g.Close)
	return g
}

func (g *fakeGate) outcome(t *testing.T) map[string]any {
	t.Helper()
	select {
	case o := <-g.outcomes:
		return o
	case <-time.After(3 * time.Second):
		t.Fatal("no outcome reported")
		return nil
	}
}

func (g *fakeGate) noOutcome(t *testing.T) {
	t.Helper()
	select {
	case o := <-g.outcomes:
		t.Fatalf("unexpected outcome %v", o)
	case <-time.After(50 * time.Millisecond):
	}
}

// testGate wraps ts with a short timeout; its log is safe to read once Call returned.
func testGate(ts ToolSet, url, mode string, log io.Writer) *gate {
	g := WithGate(ts, url+"/", "tok", mode, "", zerolog.New(zerolog.SyncWriter(log))).(*gate)
	g.timeout, g.retryWait = 100*time.Millisecond, time.Millisecond
	return g
}

func callQueue(ctx context.Context, ts ToolSet) (any, error) {
	return ts.Call(ctx, "ws-1", chatScopes, "queue_reply", json.RawMessage(`{"reply_id":"r1","content":"`+gateSecretArg+`"}`))
}

func queueTools(err error) *fakeTools {
	return &fakeTools{results: map[string]any{"queue_reply": "tool output"}, errs: map[string]error{"queue_reply": err}}
}

func TestGateOffReturnsTheRegistryItself(t *testing.T) {
	ft := &fakeTools{}
	if got := WithGate(ft, "", "tok", GateEnforce, "", zerolog.Nop()); got != ToolSet(ft) {
		t.Fatalf("got %T, want the registry unwrapped", got)
	}
}

func TestGateIsAskedOnlyAboutItsWorkspaces(t *testing.T) {
	for _, tc := range []struct {
		workspaces string
		asked      bool
	}{{"", true}, {"ws-1", true}, {"ws-0, ws-1", true}, {"ws-10", false}, {"ws-2,ws-3", false}} {
		t.Run(tc.workspaces, func(t *testing.T) {
			var asked atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				asked.Store(true)
				_, _ = io.WriteString(w, `{"decision":"deny","reason":"argument_invalid"}`)
			}))
			defer srv.Close()
			ft := queueTools(nil)
			if res, err := callQueue(context.Background(), WithGate(ft, srv.URL, "tok", GateWatch, tc.workspaces, zerolog.Nop())); err != nil || res != "tool output" {
				t.Fatalf("got %v, %v", res, err)
			}
			if asked.Load() != tc.asked {
				t.Fatalf("gate asked: %v, want %v", asked.Load(), tc.asked)
			}
		})
	}
}

func TestGateWatchNeverChangesTheCall(t *testing.T) {
	const allow = `{"decision":"allow","call":7,"mode":"shadow"}`
	tests := []struct {
		name        string
		status      int
		answer      string
		delay       time.Duration
		down        bool
		wantOutcome bool
		wantLog     string
	}{
		{name: "allow", status: 200, answer: allow, wantOutcome: true},
		{name: "deny", status: 200, answer: `{"decision":"deny","reason":"argument_invalid","message":"` + gateSecretArg + `"}`, wantLog: "argument_invalid"},
		{name: "approval", status: 200, answer: `{"decision":"approve","reason":"approval_required"}`, wantLog: "approval_required"},
		{name: "replay", status: 200, answer: `{"decision":"replay","result":{"content":[]}}`, wantLog: "replay"},
		{name: "a reason that is not a code is not logged", status: 200, answer: `{"decision":"deny","reason":"` + gateSecretArg + `"}`, wantLog: "unrecognised"},
		{name: "slow allow is still settled", status: 200, answer: allow, delay: 250 * time.Millisecond, wantOutcome: true, wantLog: "no usable answer"},
		{name: "down", down: true, wantLog: "no usable answer"},
		{name: "server error", status: 500, answer: `{"decision":"allow","call":7}`, wantLog: "no usable answer"},
		{name: "garbage", status: 200, answer: `<html>` + gateSecretArg, wantLog: "no usable answer"},
		{name: "unknown decision", status: 200, answer: `{"decision":"maybe"}`, wantLog: "no usable answer"},
		{name: "allow without a call id", status: 200, answer: `{"decision":"allow"}`, wantLog: "no usable answer"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newFakeGate(t, tc.status, tc.answer, tc.delay)
			if tc.down {
				srv.Close()
			}
			ft := queueTools(nil)
			var log bytes.Buffer
			start := time.Now()
			res, err := callQueue(context.Background(), testGate(ft, srv.URL, GateWatch, &log))
			if err != nil || res != "tool output" || len(ft.calls) != 1 {
				t.Fatalf("res=%v err=%v calls=%d", res, err, len(ft.calls))
			}
			if d := time.Since(start); d > 240*time.Millisecond {
				t.Errorf("call took %v: a slow gate must not hold it", d)
			}
			logged := log.String()
			if !strings.Contains(logged, tc.wantLog) || (tc.wantLog != "" && !strings.Contains(logged, "queue_reply")) {
				t.Errorf("log %q lacks %q or the tool", logged, tc.wantLog)
			}
			if tc.wantLog == "" && logged != "" {
				t.Errorf("unexpected log %q", logged)
			}
			if strings.Contains(logged, gateSecretArg) {
				t.Errorf("log holds an argument value: %q", logged)
			}
			if !tc.wantOutcome {
				srv.noOutcome(t)
				return
			}
			if o := srv.outcome(t); o["call"] != 7.0 || o["result"] != "ok" || o["error"] != nil {
				t.Errorf("outcome %v", o)
			}
		})
	}
}

func TestGateSendsToolAndExactArguments(t *testing.T) {
	srv := newFakeGate(t, 200, `{"decision":"allow","call":1}`, 0)
	g := testGate(queueTools(nil), srv.URL, GateWatch, io.Discard)
	if _, err := callQueue(context.Background(), g); err != nil {
		t.Fatal(err)
	}
	asked := <-srv.asked
	args, _ := asked["arguments"].(map[string]any)
	if asked["tool"] != "queue_reply" || len(args) != 2 || args["reply_id"] != "r1" || args["content"] != gateSecretArg {
		t.Fatalf("asked %v", asked)
	}
	if len(g.List()) != len((&fakeTools{}).List()) {
		t.Error("List must pass through")
	}
}

func TestGatePausesAfterRepeatedFailures(t *testing.T) {
	for _, mode := range []string{GateWatch, GateEnforce} {
		t.Run(mode, func(t *testing.T) {
			srv := newFakeGate(t, 500, "", 0)
			ft := queueTools(nil)
			g := testGate(ft, srv.URL, mode, io.Discard)
			g.pause = 100 * time.Millisecond
			for range gateMaxFailures + 3 {
				if _, err := callQueue(context.Background(), g); (err != nil) != (mode == GateEnforce) {
					t.Fatalf("err = %v", err)
				}
			}
			if n := srv.decides.Load(); n != gateMaxFailures {
				t.Fatalf("gate asked %d times, want %d", n, gateMaxFailures)
			}
			time.Sleep(120 * time.Millisecond)
			_, _ = callQueue(context.Background(), g)
			if n := srv.decides.Load(); n != gateMaxFailures+1 {
				t.Fatalf("gate asked %d times after the pause, want one more", n)
			}
			if mode == GateEnforce && len(ft.calls) != 0 {
				t.Fatal("a paused gate must not let calls through in enforce")
			}
		})
	}
}

func TestGateEnforce(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		answer  string
		delay   time.Duration
		wantErr string // "" = no error
		wantRun bool
		wantOut string // reported result; "" = no outcome
	}{
		{name: "allow", status: 200, answer: `{"decision":"allow","call":7,"mode":"enforce"}`, wantRun: true, wantOut: "ok"},
		{name: "deny", status: 200, answer: `{"decision":"deny","reason":"argument_invalid"}`, wantErr: "argument_invalid"},
		{name: "approval", status: 200, answer: `{"decision":"approve","reason":"approval_required"}`, wantErr: "needs approval"},
		{name: "replay", status: 200, answer: `{"decision":"replay","result":{"content":[{"type":"text","text":"ok"}]}}`},
		{name: "slow allow is settled as not run", status: 200, answer: `{"decision":"allow","call":7}`, delay: 250 * time.Millisecond, wantErr: "could not be checked", wantOut: "not run"},
		{name: "error", status: 500, wantErr: "could not be checked"},
		{name: "garbage", status: 200, answer: `nope`, wantErr: "could not be checked"},
		{name: "a gate left in shadow mode enforces nothing", status: 200, answer: `{"decision":"allow","call":7,"mode":"shadow"}`, wantErr: "could not be checked", wantOut: "not run"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newFakeGate(t, tc.status, tc.answer, tc.delay)
			ft := queueTools(nil)
			// Through Execute: a confirmed write shows the refusal to the user.
			got := Execute(context.Background(), testGate(ft, srv.URL, GateEnforce, io.Discard), "ws-1",
				ToolCall{Tool: "queue_reply", Args: json.RawMessage(`{"reply_id":"r1"}`)})
			if (len(ft.calls) == 1) != tc.wantRun {
				t.Fatalf("ran %d times, want run=%v", len(ft.calls), tc.wantRun)
			}
			if tc.wantErr == "" && got.Status != StatusDone || tc.wantErr != "" && (got.Status != StatusError || !strings.Contains(got.Error, tc.wantErr)) {
				t.Fatalf("got %+v, want error %q", got, tc.wantErr)
			}
			if tc.name == "replay" && !strings.Contains(string(got.Result), `"text":"ok"`) {
				t.Fatalf("replay result %s", got.Result)
			}
			if tc.wantOut == "" {
				srv.noOutcome(t)
			} else if o := srv.outcome(t); o["result"] != tc.wantOut || (tc.wantOut != "ok") != (o["is_error"] == true) {
				t.Fatalf("outcome %v", o)
			}
		})
	}
}

// cancelTools cancels the request while the tool runs, as a client going away does.
type cancelTools struct {
	fakeTools
	cancel context.CancelFunc
	err    error
}

func (c *cancelTools) Call(ctx context.Context, _ string, _ []string, _ string, _ json.RawMessage) (any, error) {
	c.cancel()
	return "tool output", c.err
}

func TestGateOutcomeOfFailedCalls(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		cancel      bool
		wantUnknown bool // reported as "error": the effect is not known
		wantIsError bool
	}{
		{name: "a refused call had no effect", err: &tools.Error{Msg: gateSecretArg}, wantIsError: true},
		{name: "unknown tool", err: tools.ErrUnknownTool, wantIsError: true},
		{name: "an internal error may have had one", err: errors.New(gateSecretArg), wantUnknown: true},
		{name: "cancelled while running", err: context.Canceled, cancel: true, wantUnknown: true},
		{name: "finished although cancelled", cancel: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newFakeGate(t, 200, `{"decision":"allow","call":7}`, 0)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var ts ToolSet = queueTools(tc.err)
			if tc.cancel {
				ts = &cancelTools{cancel: cancel, err: tc.err}
			}
			if _, err := callQueue(ctx, testGate(ts, srv.URL, GateWatch, io.Discard)); !errors.Is(err, tc.err) {
				t.Fatalf("err = %v, want the tool's own %v", err, tc.err)
			}
			o := srv.outcome(t)
			if (o["error"] != nil) != tc.wantUnknown || (o["is_error"] == true) != tc.wantIsError || (o["result"] != nil) == tc.wantUnknown {
				t.Fatalf("outcome %v", o)
			}
			if b, _ := json.Marshal(o); strings.Contains(string(b), gateSecretArg) || strings.Contains(string(b), "tool output") {
				t.Fatalf("outcome carries tool data: %s", b)
			}
		})
	}
}

func TestGateRetriesAnOutcome(t *testing.T) {
	var tries atomic.Int32
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/decide" {
			_, _ = io.WriteString(w, `{"decision":"allow","call":7}`)
			return
		}
		if tries.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		close(done)
	}))
	defer srv.Close()
	if _, err := callQueue(context.Background(), testGate(queueTools(nil), srv.URL, GateWatch, io.Discard)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("outcome not sent again")
	}
}

// The shipped manifest must name every assistant tool and exactly its arguments.
func TestGateManifestMatchesTheTools(t *testing.T) {
	raw, err := os.ReadFile("../../../deploy/cloakpipe/leadecho.manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(string(raw), "\ntools:\n")
	toolRe, argRe := regexp.MustCompile(`(?m)^  ([a-z_]+):`), regexp.MustCompile(`(?m)^      ([a-z_]+): \{`)
	got := map[string][]string{}
	at := toolRe.FindAllStringSubmatchIndex(body, -1)
	for i, m := range at {
		end := len(body)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		args := []string{}
		for _, a := range argRe.FindAllStringSubmatch(body[m[1]:end], -1) {
			args = append(args, a[1])
		}
		slices.Sort(args)
		got[body[m[2]:m[3]]] = args
	}
	list := tools.New(tools.Deps{}).WithResearch(tools.Deps{}).List()
	for _, tool := range list {
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Fatal(err)
		}
		want := []string{}
		for name := range schema.Properties {
			want = append(want, name)
		}
		slices.Sort(want)
		if args, ok := got[tool.Name]; !ok || !slices.Equal(args, want) {
			t.Errorf("%s: manifest has %v (declared %v), the tool takes %v", tool.Name, args, ok, want)
		}
	}
	if len(got) != len(list) {
		t.Errorf("manifest declares %d tools, the assistant has %d", len(got), len(list))
	}
}

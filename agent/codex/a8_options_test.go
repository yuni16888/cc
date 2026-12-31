package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/core"
)

func a8Transport(t *testing.T) *appServerSession {
	t.Helper()
	s := newTransportTestSession(t)
	s.currentTurn = ""
	s.a8 = &a8TurnControl{dir: t.TempDir(), mode: "suggest"}
	s.pendingApprovals = map[string]chan core.PermissionResult{}
	s.SetA8Progress(true)
	return s
}
func awaitA8Event(t *testing.T, s *appServerSession, want core.EventType) core.Event {
	t.Helper()
	select {
	case ev := <-s.events:
		if ev.Type != want {
			t.Fatalf("event=%s want=%s error=%v", ev.Type, want, ev.Error)
		}
		return ev
	case <-time.After(12 * time.Second):
		t.Fatal("event timed out")
	}
	return core.Event{}
}

func TestA8TurnRejectsUnverified(t *testing.T) {
	nonA8 := newTransportTestSession(t)
	if nonA8.SetA8TurnOptions("yolo", "auto") == nil {
		t.Fatal("non-A8 session accepted options")
	}
	s := a8Transport(t)
	s.SetA8Progress(false)
	if s.SetA8TurnOptions("full-auto", "parallel") == nil {
		t.Fatal("accepted outside authorized context")
	}
	s.SetA8Progress(true)
	for _, choice := range []a8Options{{"unsafe", "single"}, {"suggest", "unsafe"}} {
		if s.SetA8TurnOptions(choice.mode, choice.team) == nil {
			t.Fatal("unknown options accepted")
		}
	}
	restricted := false
	baseline := a8InitialSettings{ApprovalPolicy: "on-request", ApprovalsReviewer: "user", Sandbox: a8Sandbox{Type: "readOnly", NetworkAccess: &restricted}}
	if err := s.verifyA8Start(baseline, s.a8.dir, nil); err != nil {
		t.Fatal(err)
	}
	if s.verifyA8Start(baseline, t.TempDir(), nil) == nil {
		t.Fatal("cwd mismatch")
	}
	baseline.Sandbox.Type = "workspaceWrite"
	if s.verifyA8Start(baseline, s.a8.dir, nil) == nil {
		t.Fatal("sandbox mismatch")
	}
}

// Simulates the JSON-RPC boundary, including reversed acknowledgment order.
func TestA8TurnNativeSettings(t *testing.T) {
	for _, tc := range []struct{ name, mode, team string }{
		{"once", "full-auto", "parallel"}, {"children", "full-auto", "parallel"}, {"failedTurn", "yolo", "single"}, {"denied", "yolo", "parallel"}, {"wrongReadback", "full-auto", "auto"}, {"wrongReset", "yolo", "auto"}, {"failedSend", "full-auto", "single"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := a8Transport(t)
			var mu sync.Mutex
			var methods []string
			s.stdin = transportTestWriter(func(p []byte) (int, error) {
				mu.Lock()
				defer mu.Unlock()
				var req struct {
					ID     int64
					Method string
					Params map[string]any
				}
				if err := json.Unmarshal(p, &req); err != nil {
					return 0, err
				}
				methods = append(methods, req.Method)
				result := map[string]any{}
				var notice []byte
				switch req.Method {
				case "configRequirements/read":
					result["requirements"] = nil
					if tc.name == "denied" {
						result["requirements"] = map[string]any{"allowedSandboxModes": []string{"read-only"}}
					}
				case "thread/settings/update":
					policy := req.Params["sandboxPolicy"].(map[string]any)
					reset := policy["type"] == "readOnly"
					if !reset && tc.name == "wrongReadback" || reset && tc.name == "wrongReset" {
						policy["type"] = "externalSandbox"
					}
					req.Params["cwd"] = s.a8.dir
					notice, _ = json.Marshal(map[string]any{"threadId": "thread-1", "threadSettings": req.Params})
					if !reset {
						s.handleNotification("thread/settings/updated", notice)
						notice = nil
					}
				case "turn/start":
					if tc.name == "failedSend" {
						s.handleResponse(rpcResponseEnvelope{ID: req.ID, Error: &rpcError{Message: "refused"}})
						return len(p), nil
					}
					if _, ok := req.Params["approvalPolicy"]; ok {
						t.Error("turn overwrote verified approval")
					}
					if len(methods) == 3 && !strings.Contains(string(p), a8TeamHint(tc.team)) {
						t.Error("team intent not delivered")
					}
					result["turn"] = map[string]string{"id": "turn-1"}
				default:
					t.Errorf("unexpected method %q", req.Method)
				}
				raw, _ := json.Marshal(result)
				s.handleResponse(rpcResponseEnvelope{ID: req.ID, Result: raw})
				if notice != nil {
					s.handleNotification("thread/settings/updated", notice)
				}
				return len(p), nil
			})
			if err := s.SetA8TurnOptions(tc.mode, tc.team); err != nil {
				t.Fatal(err)
			}
			err := s.Send("hello", "msg", nil, nil)
			if tc.name == "denied" || tc.name == "wrongReadback" || tc.name == "failedSend" {
				if err == nil || s.Alive() {
					t.Fatalf("expected rejection: %v", err)
				}
				mu.Lock()
				defer mu.Unlock()
				if tc.name != "failedSend" && methods[len(methods)-1] == "turn/start" {
					t.Error("unverified task started")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if s.SetA8TurnOptions("suggest", "auto") == nil {
				t.Error("accepted while busy")
			}
			if tc.name == "children" {
				s.handleNotification("thread/started", []byte(`{"thread":{"id":"child","parentThreadId":"thread-1"}}`))
			}
			if tc.name == "failedTurn" {
				s.failTurn(quotaError{})
			} else {
				s.completeTurn()
			}
			if tc.name == "failedTurn" || tc.name == "wrongReset" {
				ev := awaitA8Event(t, s, core.EventError)
				if tc.name == "failedTurn" && ev.Metadata["quota_exhausted"] != true {
					t.Error("lost quota information")
				}
			} else {
				awaitA8Event(t, s, core.EventResult)
			}
			if tc.name == "wrongReset" || tc.name == "children" {
				if s.Alive() {
					t.Error("session reused after unconfirmed reset or elevated child")
				}
				return
			}
			if !s.Alive() {
				t.Fatal("unexpected shutdown")
			}
			if err := s.Send("next", "msg2", nil, nil); err != nil {
				t.Fatal(err)
			}
			s.completeTurn()
			awaitA8Event(t, s, core.EventResult)
			mu.Lock()
			defer mu.Unlock()
			if got := strings.Join(methods, ","); got != "configRequirements/read,thread/settings/update,turn/start,thread/settings/update,turn/start" {
				t.Errorf("unexpected order: %s", got)
			}
		})
	}
}

func TestA8TurnUnexpectedChange(t *testing.T) {
	s := a8Transport(t)
	s.handleNotification("thread/settings/updated", []byte(`{"threadId":"thread-1","threadSettings":{"approvalPolicy":"never","sandboxPolicy":{"type":"dangerFullAccess"}}}`))
	awaitA8Event(t, s, core.EventError)
	if s.Alive() || s.SetA8TurnOptions("suggest", "single") == nil {
		t.Fatal("accepted new turn after unexpected change")
	}
}

func TestA8TurnSubagentOwnership(t *testing.T) {
	s := a8Transport(t)
	s.currentTurn = "turn-1"
	s.a8.children = map[string]*a8Child{}
	type reply struct {
		ID     int
		Result struct{ Decision string }
	}
	replies := make(chan reply, 10)
	s.stdin = transportTestWriter(func(p []byte) (int, error) {
		var r reply
		if err := json.Unmarshal(p, &r); err != nil {
			return 0, err
		}
		replies <- r
		return len(p), nil
	})
	request := func(id int) {
		s.handleServerRequest(map[string]json.RawMessage{"id": []byte(fmt.Sprint(id)), "method": []byte(`"item/commandExecution/requestApproval"`), "params": []byte(`{"turnId":"t2","threadId":"child","command":"test"}`)})
	}
	expect := func(id int, decision string) {
		t.Helper()
		select {
		case r := <-replies:
			if r.ID != id || r.Result.Decision != decision {
				t.Fatal(r)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missing approval response")
		}
	}
	s.handleNotification("thread/started", []byte(`{"thread":{"id":"child","parentThreadId":"thread-1"}}`))
	s.handleNotification("turn/started", []byte(`{"threadId":"child","turn":{"id":"t2"}}`))
	request(1)
	expect(1, "decline")
	awaitA8Event(t, s, core.EventA8Progress)
	raw := `{"threadId":"thread-1","turnId":"turn-1","item":{"type":"collabAgentToolCall","senderThreadId":"thread-1","tool":"spawnAgent","status":"completed","receiverThreadIds":["child"],"agentsStates":{"child":{"status":"running","message":"PRIVATE"}}}}`
	s.handleNotification("item/completed", []byte(strings.Replace(raw, "turn-1", "stale", 1)))
	if len(s.events) > 0 {
		t.Fatal("stale ownership")
	}
	s.handleNotification("item/completed", []byte(raw))
	progress := awaitA8Event(t, s, core.EventA8Progress)
	if !strings.Contains(progress.Content, "运行中 1") || strings.Contains(progress.Content, "PRIVATE") {
		t.Fatal(progress.Content)
	}
	request(2)
	ev := awaitA8Event(t, s, core.EventPermissionRequest)
	if !strings.Contains(ev.ToolName, "子助手 child") || ev.RequestID != "2" {
		t.Fatal(ev)
	}
	request(3)
	expect(3, "decline")
	awaitA8Event(t, s, core.EventA8Progress)
	if err := s.RespondPermission("2", core.PermissionResult{Behavior: "allow"}); err != nil {
		t.Fatal(err)
	}
	expect(2, "accept")
	request(4)
	awaitA8Event(t, s, core.EventPermissionRequest)
	s.handleNotification("turn/completed", []byte(`{"threadId":"child","turn":{"id":"t2"}}`))
	if err := s.RespondPermission("4", core.PermissionResult{Behavior: "allow"}); err != nil {
		t.Fatal(err)
	}
	expect(4, "decline")
	awaitA8Event(t, s, core.EventA8Progress)
}

// The CLI is real. Only the local fixture supplies responses. Never run tools
// or select full access here. Check that the next turn has no inherited grant.
func TestA8TurnNativeLocalCLI(t *testing.T) {
	if os.Getenv("A8_TEST_CLI") != "1" {
		t.Skip("set A8_TEST_CLI=1 for local Codex")
	}
	bin, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer local-only" {
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(400)
			return
		}
		var q struct {
			Input []struct {
				Type, Text, Output string
				Content            []struct{ Text string }
			}
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			t.Error("invalid mock request")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		var prompt, agentID string
		waited := false
		for _, input := range q.Input {
			if input.Type == "message" {
				for _, part := range input.Content {
					if strings.Contains(part.Text, "local-parent-a8") {
						prompt = part.Text
					}
				}
			}
			if input.Type == "function_call_output" {
				var o struct {
					AgentID string `json:"agent_id"`
				}
				_ = json.Unmarshal([]byte(input.Output), &o)
				if o.AgentID != "" {
					agentID = o.AgentID
				} else {
					if agentID == "" {
						t.Errorf("unknown spawn result: %.240s", input.Output)
					}
					waited = true
				}
			}
		}
		if strings.Contains(prompt, a8TeamHint("parallel")) && !waited {
			name, args, id := "spawn_agent", map[string]any{"message": "Do not use any tools. Return child fixture only."}, "spawn"
			if agentID != "" {
				name, args, id = "wait_agent", map[string]any{"targets": []string{agentID}, "timeout_ms": 10000}, "wait"
			}
			encoded, _ := json.Marshal(args)
			item := map[string]any{"type": "function_call", "namespace": "multi_agent_v1", "name": name, "id": "fc_" + id, "call_id": "call_" + id, "arguments": string(encoded)}
			for _, event := range []map[string]any{
				{"type": "response.created", "response": map[string]any{"id": "resp_" + id, "status": "in_progress", "output": []any{}}},
				{"type": "response.output_item.done", "output_index": 0, "item": item},
				{"type": "response.completed", "response": map[string]any{"id": "resp_" + id, "status": "completed", "output": []any{item}, "usage": map[string]int{"input_tokens": 2, "output_tokens": 1, "total_tokens": 3}}},
			} {
				body, _ := json.Marshal(event)
				fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], body)
			}
			return
		}
		fmt.Fprint(w, `event: response.created
data: {"type":"response.created","response":{"id":"resp_a8","status":"in_progress","output":[]}}

event: response.output_item.done
data: {"type":"response.output_item.done","output_index":0,"item":{"id":"msg_a8","type":"message","role":"assistant","content":[{"type":"output_text","text":"fixture"}]}}

event: response.completed
data: {"type":"response.completed","response":{"id":"resp_a8","status":"completed","output":[],"usage":{"input_tokens":10,"output_tokens":1,"total_tokens":11}}}

`)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	a, err := New(map[string]any{"a8": true, "work_dir": t.TempDir(), "model": "gpt-5.4", "backend": "app_server", "mode": "suggest", "env": map[string]string{"A8_TEST_KEY": "local-only"}, "cmd": []string{bin, "-c", fmt.Sprintf(`model_providers.a8={ name="A8", base_url=%q, env_key="A8_TEST_KEY", wire_api="responses" }`, srv.URL+"/v1"), "-c", `model_provider="a8"`}})
	if err != nil {
		t.Fatal(err)
	}
	if !a.(*Agent).A8TurnOptionsSupported() {
		t.Fatal("missing support")
	}
	session, err := a.StartSession(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	s := session.(*appServerSession)
	s.SetA8Progress(true)
	for i, mode := range []string{"full-auto", "suggest", "suggest"} {
		team, input := "single", "reply fixture only"
		if i == 2 {
			team, input = "parallel", "local-parent-a8"
		}
		if err := s.SetA8TurnOptions(mode, team); err != nil {
			t.Fatal(err)
		}
		if err := s.Send(input, "1", nil, nil); err != nil {
			t.Fatal(err)
		}
		var gotText, gotChild bool
		for {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case ev, ok := <-s.Events():
				if !ok || ev.Type == core.EventError {
					t.Fatalf("mode %s, err %v", mode, ev.Error)
				}
				if ev.Type == core.EventA8Progress && strings.HasPrefix(ev.Content, "子助手") {
					t.Log(ev.Content)
					gotChild = gotChild || strings.Contains(ev.Content, "完成 1")
				}
				if ev.Type == core.EventText {
					gotText = gotText || strings.Contains(ev.Content, "fixture")
				}
				if ev.Type == core.EventResult {
					goto finished
				}
			}
		}
	finished:
		s.stateMu.Lock()
		restored := s.a8.mode == "suggest" && !s.a8.busy
		s.stateMu.Unlock()
		if i == 2 && !gotChild {
			t.Fatal("no completed child agent reported")
		}
		if !restored || !gotText {
			t.Fatalf("mode %s: restored=%v text=%v", mode, restored, gotText)
		}
	}
}

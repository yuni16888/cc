package acp

import (
	"context"
	"encoding/json"
	"testing"
)

func TestA8DSHCatalog(t *testing.T) {
	var o acpConfigOption
	if err := json.Unmarshal([]byte(`{"id":"model","currentValue":"[\"a8\",\"test\"]","options":[{"group":"a8","options":[{"value":"[\"a8\",\"test\"]","name":"测试"},{"value":"[\"foreign\",\"invalid\"]"}]},{"group":"b","options":[{"value":"[\"b\",\"test\"]"},{"value":"[\"b\",\"foo\"]"}]}]}`), &o); err != nil {
		t.Fatal(err)
	}
	a := &Agent{dsh: true}
	s := &acpSession{dsh: &dshCatalog{provider: "a8"}, callbacks: a}
	s.absorbConfigOptions([]acpConfigOption{o})
	list := a.AvailableModels(context.Background())
	if a.GetModel() != "test" || len(list) != 1 || list[0].Alias != "测试" || s.dsh.value("test") != o.CurrentValue || s.dsh.value("invalid") != "" {
		t.Error("did not isolate managed provider")
	}
	s.dsh = &dshCatalog{}
	s.absorbConfigOptions([]acpConfigOption{o})
	if a.GetModel() != "a8/test" || s.dsh.value("test") != "" || s.dsh.value("foo") != `["b","foo"]` {
		t.Error("ambiguous native selector")
	}
}
func TestA8DSHApprovalOrigin(t *testing.T) {
	s := &acpSession{acpSessID: "1", dsh: &dshCatalog{}}
	call := []byte(`{"sessionId":"1","update":{"sessionUpdate":"tool_call","toolCallId":"a","title":"write"}}`)
	if s.dshOwnsUpdate([]byte(`{"sessionId":"1","update":{"sessionUpdate":"agent_thought_chunk","content":{"text":"not public"}}}`)) {
		t.Fatal("private reasoning admitted")
	}
	s.resolveToolCallName(call)
	if !s.dshOwnsUpdate(call) || s.dshToolName("2", "a") != "" || s.dshToolName("1", "a") != "write" {
		t.Fatal("origin")
	}
	s.resolveToolCallName([]byte(`{"sessionId":"1","update":{"sessionUpdate":"tool_call_update","toolCallId":"a","status":"failed"}}`))
	if s.dshToolName("1", "a") != "" {
		t.Fatal("stale call")
	}
	opts := []permissionOption{{Kind: "allow_once", OptionID: "allow-once"}, {Kind: "reject_once", OptionID: "reject-once"}}
	if !dshOneShot(opts) {
		t.Error("valid one-shot refused")
	}
	opts[0].Kind = "allow_always"
	if dshOneShot(opts) {
		t.Error("persistent approval accepted")
	}
}

package codex

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/chenhg5/cc-connect/core"
)

// Ownership is scoped to a parent turn. A separate thread/started or a
// user-supplied reference alone cannot establish an approval relationship.
type a8Child struct {
	spawned, linked bool
	turn, status    string
}

func (s *appServerSession) a8ProgressLine(text string) {
	if s.a8Progress.Load() {
		s.emit(core.Event{Type: core.EventA8Progress, Content: text})
	}
}

func (s *appServerSession) a8Notification(method string, raw json.RawMessage) bool {
	switch method {
	case "thread/settings/updated":
		s.confirmA8Mode(raw)
		return true
	case "thread/started":
		var event struct {
			Thread struct{ ID, ParentThreadID string }
		}
		if json.Unmarshal(raw, &event) == nil {
			t := event.Thread
			s.stateMu.Lock()
			if s.currentTurn != "" && s.a8.children != nil && t.ID != "" && t.ID != s.CurrentSessionID() && t.ParentThreadID == s.CurrentSessionID() {
				child := s.a8.children[t.ID]
				if child == nil {
					child = &a8Child{}
					s.a8.children[t.ID] = child
				}
				child.linked = true
			}
			s.stateMu.Unlock()
		}
		return true
	case "turn/started", "turn/completed":
		var ev struct {
			ThreadID string
			Turn     struct{ ID, RootTurnID, Status string }
		}
		if json.Unmarshal(raw, &ev) != nil || ev.ThreadID == "" || ev.Turn.ID == "" {
			return true
		}
		if ev.ThreadID == s.CurrentSessionID() {
			return false
		}
		s.stateMu.Lock()
		summary := ""
		// Some CLI versions announce child turns with the parent's rootTurnId
		// without a preceding thread/started. A spawn event is still mandatory.
		if s.currentTurn != "" && s.a8.children != nil {
			linked := ev.Turn.RootTurnID != "" && ev.Turn.RootTurnID == s.currentTurn
			child := s.a8.children[ev.ThreadID]
			if child == nil && linked {
				child = &a8Child{}
				s.a8.children[ev.ThreadID] = child
			}
			if child != nil && (ev.Turn.RootTurnID == "" || linked) {
				if method == "turn/started" {
					child.linked = child.linked || linked
					child.turn, child.status = ev.Turn.ID, "running"
				} else if child.turn == ev.Turn.ID {
					child.turn, child.status = "", ev.Turn.Status
					if child.status == "failed" {
						child.status = "errored"
					}
				}
				if child.spawned {
					summary = s.a8.childSummary()
				}
			}
		}
		s.stateMu.Unlock()
		if summary != "" {
			s.a8ProgressLine(summary)
		}
		return true
	case "item/started", "item/completed":
		var ev struct {
			ThreadID, TurnID string
			Item             struct {
				Type, Tool, SenderThreadID, Status string
				ReceiverThreadIDs                  []string
				AgentsStates                       map[string]struct{ Status string }
			}
		}
		if json.Unmarshal(raw, &ev) != nil || ev.Item.Type != "collabAgentToolCall" {
			return false
		}
		item := ev.Item
		if ev.ThreadID == "" || ev.ThreadID != s.CurrentSessionID() || item.SenderThreadID != ev.ThreadID || ev.TurnID == "" {
			return true
		}
		s.stateMu.Lock()
		if ev.TurnID != s.currentTurn || s.a8.children == nil {
			s.stateMu.Unlock()
			return true
		}
		confirmed := item.Tool == "spawnAgent" && item.Status == "completed" && method == "item/completed"
		if confirmed {
			for _, id := range item.ReceiverThreadIDs {
				if id == "" || id == ev.ThreadID {
					continue
				}
				if s.a8.children[id] == nil {
					s.a8.children[id] = &a8Child{}
				}
				s.a8.children[id].spawned = true
			}
		}
		for id, status := range item.AgentsStates {
			if child := s.a8.children[id]; child != nil && child.spawned {
				if child.turn != "" && status.Status == "pendingInit" {
					continue
				}
				child.status = status.Status
				switch status.Status {
				case "completed", "errored", "interrupted", "shutdown", "notFound":
					child.turn = ""
				}
			}
		}
		summary := ""
		if method == "item/completed" && item.Status != "failed" {
			summary = s.a8.childSummary()
		}
		s.stateMu.Unlock()
		if method == "item/completed" {
			if item.Status == "failed" {
				s.a8ProgressLine("子助手 · 协作调用失败")
			} else if summary != "" {
				s.a8ProgressLine(summary)
			}
		}
		return true
	case "error":
		var ev struct {
			ThreadID  string
			WillRetry bool
		}
		if json.Unmarshal(raw, &ev) == nil && ((ev.ThreadID != "" && ev.ThreadID != s.CurrentSessionID()) || ev.WillRetry) {
			return true
		}
	}
	return false
}

// Collab tool call completion does not imply child task completion. Report
// only the statuses Codex supplied. Never forward child prompts or replies.
func (c *a8TurnControl) childSummary() string {
	counts := map[string]int{}
	total := 0
	for _, child := range c.children {
		if !child.spawned {
			continue
		}
		total++
		counts[child.status]++
	}
	if total == 0 {
		return ""
	}
	parts := []string{fmt.Sprintf("子助手 · 已创建 %d", total)}
	known := 0
	for _, pair := range [][2]string{{"pendingInit", "初始化"}, {"running", "运行中"}, {"completed", "完成"}, {"interrupted", "已中断"}, {"errored", "异常"}, {"shutdown", "已关闭"}, {"notFound", "未找到"}} {
		if n := counts[pair[0]]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", pair[1], n))
			known += n
		}
	}
	if known != total {
		parts = append(parts, fmt.Sprintf("状态未知 %d", total-known))
	}
	summary := strings.Join(parts, " · ")
	if summary == c.lastSummary {
		return ""
	}
	c.lastSummary = summary
	return summary
}

func (s *appServerSession) a8ApprovalSource(params map[string]any) (string, bool) {
	if s.a8 == nil {
		return "", true
	}
	thread, _ := params["threadId"].(string)
	turn, _ := params["turnId"].(string)
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if thread == "" || turn == "" || s.currentTurn == "" || !s.alive.Load() {
		return "", false
	}
	if thread == s.CurrentSessionID() {
		return "", turn == s.currentTurn
	}
	child := s.a8.children[thread]
	if child == nil || !child.spawned || !child.linked || child.turn != turn || !s.a8Progress.Load() {
		return "", false
	}
	return "子助手 " + thread + " · ", true
}

// At most one pending approval can be shown by CC-Connect for this chat.
// Never let two agents overwrite each other's permission button.
func (s *appServerSession) checkA8Approval(rawID json.RawMessage, method string, params json.RawMessage) bool {
	var fields map[string]any
	_ = json.Unmarshal(params, &fields)
	_, valid := s.a8ApprovalSource(fields)
	s.approvalsMu.Lock()
	busy := len(s.pendingApprovals) > 0
	s.approvalsMu.Unlock()
	if valid && !busy && len(rawID) > 0 && string(rawID) != "null" {
		return true
	}
	result := map[string]any{"decision": "decline"}
	if method == "item/permissions/requestApproval" {
		result = map[string]any{"permissions": map[string]any{}}
	}
	_ = s.writeJSON(map[string]any{"jsonrpc": "2.0", "id": rawID, "result": result})
	s.a8ProgressLine("审批 · 请求来源未确认或已有其他审批，已拒绝")
	return false
}

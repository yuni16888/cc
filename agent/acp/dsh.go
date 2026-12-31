package acp

import (
	"encoding/json"
	"sync"

	"github.com/chenhg5/cc-connect/core"
)

// DSH exposes grouped models. Preserve the opaque ACP value rather than
// reconstructing it from display text. Managed profiles see one route only.
type dshGroup struct {
	Group   string
	Options []struct{ Value, Name, Description string }
}
type dshCatalog struct {
	mu       sync.RWMutex
	provider string
	values   map[string]string
}

func (d *dshCatalog) value(name string) string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.values[name]
}

func (s *acpSession) absorbDSHModels(o acpConfigOption) {
	d := s.dsh
	values := map[string]string{}
	bare := map[string]string{}
	var models []core.ModelOption
	var current string
	for _, g := range o.groups {
		if g.Group == "" || d.provider != "" && g.Group != d.provider {
			continue
		}
		for _, choice := range g.Options {
			var pair []string
			if json.Unmarshal([]byte(choice.Value), &pair) != nil || len(pair) != 2 || pair[0] != g.Group || pair[1] == "" {
				continue
			}
			id := pair[1]
			if d.provider == "" {
				if _, duplicate := bare[id]; duplicate {
					bare[id] = ""
				} else {
					bare[id] = choice.Value
				}
				id = g.Group + "/" + id
			}
			values[id] = choice.Value
			if choice.Value == o.CurrentValue {
				current = id
			}
			models = append(models, core.ModelOption{Name: id, Alias: choice.Name, Desc: choice.Description})
		}
	}
	for name, val := range bare {
		if _, qualified := values[name]; !qualified {
			values[name] = val
		}
	}
	d.mu.Lock()
	d.values = values
	d.mu.Unlock()
	if s.callbacks != nil {
		s.callbacks.reportModels(current, models)
	}
}

func dshConfirmed(options []acpConfigOption, id, value string) bool {
	for _, o := range options {
		if o.ID == id {
			return o.CurrentValue == value
		}
	}
	return false
}

func (s *acpSession) dshOwnsUpdate(raw json.RawMessage) bool {
	var ev struct {
		SessionID string
		Update    struct{ SessionUpdate string }
	}
	if json.Unmarshal(raw, &ev) != nil || ev.SessionID == "" || ev.SessionID != s.currentACPSessionID() {
		return false
	}
	// Never forward model reasoning or vendor-specific trace payloads.
	switch ev.Update.SessionUpdate {
	case "agent_message_chunk", "tool_call", "tool_call_update", "usage_update", "config_option_update", "plan":
		return true
	}
	return false
}

// DSH's one-shot approval only identifies a tool call. Require a matching,
// still-active, previously announced call in this session before prompting.
func (s *acpSession) dshToolName(sid, id string) string {
	if sid == "" || sid != s.currentACPSessionID() || id == "" {
		return ""
	}
	s.toolNameMu.Lock()
	defer s.toolNameMu.Unlock()
	return s.toolNameByID[toolCallKey{sid, id}]
}

// Only the documented one-shot pair is accepted. Avoid the generic ACP
// fallback to an arbitrary option if the vendor changes its protocol.
func dshOneShot(options []permissionOption) bool {
	if len(options) != 2 {
		return false
	}
	var allow, reject bool
	for _, o := range options {
		if o.Kind == "allow_once" && o.OptionID == "allow-once" {
			allow = true
		}
		if o.Kind == "reject_once" && o.OptionID == "reject-once" {
			reject = true
		}
	}
	return allow && reject
}

// A8RequireResume prevents core fallback to an unrelated new session.
func (a *Agent) A8RequireResume() bool { return a.dsh }
func (a *Agent) A8ProfileID() string {
	if a.dsh {
		return "dsh"
	}
	return a.Name()
}

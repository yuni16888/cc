package opencode

import (
	"math"

	"github.com/chenhg5/cc-connect/core"
)

// One accumulator per "opencode run" stdout stream. A previous subprocess
// may still be draining when the next queued message starts.
type a8RunUsage struct {
	session                    string
	starts, finishes           int
	bad                        bool
	ids                        map[string]bool
	input, output, read, write int
}

func a8Count(raw any) (int, bool) {
	switch n := raw.(type) {
	case int:
		return n, n >= 0 && n <= math.MaxInt32
	case float64:
		if n >= 0 && n <= math.MaxInt32 && n == math.Trunc(n) {
			return int(n), true
		}
	}
	return 0, false
}

// OpenCode step-finish reports step-local non-cache input, output,
// reasoning and cache read/write separately. Never add reasoning to output.
func (u *a8RunUsage) observe(raw map[string]any) {
	part, _ := raw["part"].(map[string]any)
	for _, source := range []map[string]any{raw, part} {
		if sid, _ := source["sessionID"].(string); sid != "" {
			if u.session != "" && u.session != sid {
				u.bad = true
			}
			u.session = sid
		}
	}
	if raw["type"] == "step_start" {
		u.starts++
		return
	}
	if id, _ := part["id"].(string); id != "" {
		if u.ids == nil {
			u.ids = map[string]bool{}
		}
		if u.ids[id] {
			return
		}
		u.ids[id] = true
	}
	u.finishes++
	tokens, _ := part["tokens"].(map[string]any)
	input, iok := a8Count(tokens["input"])
	output, ook := a8Count(tokens["output"])
	if !iok || !ook {
		u.bad = true
		return
	}
	var read, write int
	if rawCache, exists := tokens["cache"]; exists {
		cache, _ := rawCache.(map[string]any)
		read, iok = a8Count(cache["read"])
		write, ook = a8Count(cache["write"])
		if !iok || !ook {
			u.bad = true
			return
		}
	}
	u.input += input
	u.output += output
	u.read += read
	u.write += write
}

func (u *a8RunUsage) apply(e *core.Event) {
	if u == nil || u.bad || u.finishes == 0 || u.starts != u.finishes {
		return
	}
	e.InputTokens = u.input
	e.OutputTokens = u.output
	e.CacheReadInputTokens = u.read
	e.CacheCreationInputTokens = u.write
}

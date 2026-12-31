package a8

// Only adapters with a fixed executable name and a bounded default permission
// mode belong here. Never accept a launch command from the web panel.
type NativeAdapter struct{ Command, Label, Mode string }

var NativeAdapters = map[string]NativeAdapter{
	"gemini":      {"gemini", "Gemini CLI", "default"},
	"copilot":     {"copilot", "GitHub Copilot", "default"},
	"kimi":        {"kimi", "Kimi（计划模式）", "plan"},
	"qoder":       {"qodercli", "Qoder", "default"},
	"iflow":       {"iflow", "iFlow", "default"},
	"antigravity": {"agy", "Antigravity", "default"},
}

// NativeFirst is persisted only for new local connections. Previously saved
// profiles keep their original managed program priority until the user opts in.
func (p Profile) PreferLocal() bool {
	return p.NativeFirst && p.Auth == "existing" && !p.UseDesktop
}

// NativeNodeEntries are fixed entrypoints from the respective npm packages.
var NativeNodeEntries = map[string]string{
	"gemini": "@google/gemini-cli/bundle/gemini.js",
	"qoder":  "@qoder-ai/qodercli/bundle/qodercli.js",
	"iflow":  "@iflow-ai/iflow-cli/bundle/entry.js",
}

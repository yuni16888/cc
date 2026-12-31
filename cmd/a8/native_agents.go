package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/chenhg5/cc-connect/internal/a8"
)

// Additional native-only adapters use a fixed executable, never a shell
// command, a .cmd wrapper, or a binary selected by a Telegram message.
func localAgent(agent string) (string, error) {
	spec, ok := a8.NativeAdapters[agent]
	if !ok {
		return "", errors.New("不支持的本机助手")
	}
	home, _ := os.UserHomeDir()
	name := spec.Command + ".exe"
	paths := []string{name}
	if filepath.IsAbs(home) {
		paths = append(paths, filepath.Join(home, ".local", "bin", name))
	}
	if agent == "copilot" {
		// The official npm-loader dispatches to the native platform package.
		for _, base := range localNPMPrefixes(spec.Command) {
			root := filepath.Join(base, "node_modules")
			const binary = "@github/copilot-win32-x64/copilot.exe"
			paths = append(paths,
				filepath.Join(root, "@github/copilot/node_modules", binary),
				filepath.Join(root, binary))
		}
	} else if len(localNodeEntry(agent)) > 0 {
		paths = append(paths, "node.exe")
		if base := os.Getenv("ProgramFiles"); filepath.IsAbs(base) && len(filepath.VolumeName(base)) <= 2 {
			paths = append(paths, filepath.Join(base, "nodejs", "node.exe"))
		}
		if base := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(base) && len(filepath.VolumeName(base)) <= 2 {
			paths = append(paths, filepath.Join(base, "Programs", "nodejs", "node.exe"))
		}
	}
	for _, candidate := range paths {
		file, err := exec.LookPath(candidate)
		if err == nil && filepath.IsAbs(file) && len(filepath.VolumeName(file)) <= 2 &&
			strings.EqualFold(filepath.Ext(file), ".exe") && !desktopOrPlaceholder(file) {
			return file, nil
		}
	}
	return "", errors.New("未找到 " + spec.Label + " 的本机执行程序，请检查安装并刷新")
}

// Only use the existence of the corresponding .cmd as a marker for custom
// npm prefixes. Its contents and arguments never enter a command.
func localNPMPrefixes(command string) []string {
	var roots []string
	for _, dir := range nativePathDirs() {
		if regularScript(filepath.Join(dir, command+".cmd")) {
			roots = append(roots, dir)
		}
	}
	for _, dir := range npmPrefixes() {
		if len(filepath.VolumeName(dir)) <= 2 {
			roots = append(roots, dir)
		}
	}
	return roots
}

func localNodeEntry(agent string) []string {
	entry, ok := a8.NativeNodeEntries[agent]
	if !ok {
		return nil
	}
	for _, base := range localNPMPrefixes(a8.NativeAdapters[agent].Command) {
		path := filepath.Join(base, "node_modules", entry)
		if regularScript(path) {
			return []string{path}
		}
	}
	return nil
}

func (d *desktop) launchPrefix(p a8.Profile, file string) []string {
	if _, ok := a8.NativeNodeEntries[p.Agent]; ok && strings.EqualFold(filepath.Base(file), "node.exe") {
		return localNodeEntry(p.Agent)
	}
	if p.PreferLocal() {
		return d.nativePrefix(p.Agent, file)
	}
	return d.prefix(p.Agent, file)
}

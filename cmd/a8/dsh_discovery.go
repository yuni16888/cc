package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
)

const dshDesktopName = "DeepSeek Harness.exe"

type dshCandidate struct{ path, source string }
type dshReport struct {
	Path   string `json:"path,omitempty"`
	Source string `json:"source,omitempty"`
	Issue  string `json:"issue,omitempty"`
	Ticket string `json:"ticket,omitempty"`
}

func (r dshReport) usable() bool { return r.Path != "" && r.Issue == "" }

func dshPathCandidates() []string {
	var paths []string
	for _, dir := range nativePathDirs() {
		if !nativeLocal(dir) {
			continue
		}
		paths = append(paths, filepath.Join(dir, dshDesktopName))
		// A desktop installer can add its cli/bin directory to PATH.
		if strings.HasSuffix(strings.ToLower(filepath.ToSlash(dir)), "/resources/runtime/cli/bin") {
			paths = append(paths, filepath.Join(dir, "../../../..", dshDesktopName))
		}
	}
	return paths
}

// Only collect candidates on explicit discovery or when migrating an old
// profile. Never run a shortcut or read a running process's arguments.
func discoverDSH(saved []string) dshReport {
	var paths []dshCandidate
	add := func(source string, files []string) {
		for _, file := range files {
			paths = append(paths, dshCandidate{file, source})
		}
	}
	add("已保存的位置", saved)
	add("Windows 安装记录", dshRegistryPaths())
	add("快捷方式", dshShortcutPaths())
	add("系统 PATH", dshPathCandidates())
	add("正在运行的程序", dshProcessPaths())
	return inspectDSH(paths, bundledDSHTrusted)
}

func inspectDSH(paths []dshCandidate, trusted func(string) bool) dshReport {
	seen := map[string]bool{}
	var first dshReport
	for _, candidate := range paths {
		path := filepath.Clean(candidate.path)
		if !filepath.IsAbs(path) || !nativeLocal(path) || !strings.EqualFold(filepath.Base(path), dshDesktopName) {
			continue
		}
		key := strings.ToLower(path)
		if seen[key] {
			continue
		}
		seen[key] = true
		if !nativeFile(context.Background(), path) {
			continue
		}
		exe, _, why := checkDSHBundle(filepath.Dir(path), trusted)
		result := dshReport{Path: path, Source: candidate.source, Issue: why}
		if result.usable() {
			result.Path = exe
			return result
		}
		if first.Path == "" {
			first = result
		}
	}
	return first
}

// Do not let an API request supply an executable. The browser sends only
// the opaque ticket for a path discovered or picked on this computer.
type dshSelection struct {
	mu     sync.Mutex
	report dshReport
}

func (s *dshSelection) set(r dshReport) dshReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.usable() {
		if s.report.Path == r.Path && s.report.usable() {
			r.Ticket = s.report.Ticket
		} else {
			r.Ticket = nonce(16)
		}
	}
	s.report = r
	return r
}
func (s *dshSelection) selected(ticket string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ticket == "" || ticket != s.report.Ticket || !s.report.usable() {
		return "", errors.New("DS 组件位置已变化，请重新检测并确认")
	}
	return s.report.Path, nil
}

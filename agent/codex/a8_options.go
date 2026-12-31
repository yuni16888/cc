package codex

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/chenhg5/cc-connect/core"
)

// Every A8 thread starts at the restricted baseline. Its dedicated app-server
// owns these settings. Never change the shared Agent mode or the user's TOML.
type a8TurnControl struct {
	dir      string
	killOnce sync.Once
	// Mutable fields protected by appServerSession.stateMu.
	mode        string
	next        a8Options
	busy        bool
	confirm     chan bool
	children    map[string]*a8Child
	lastSummary string
}

type a8Options struct{ mode, team string }

func (a *Agent) A8TurnOptionsSupported() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.readOnlyCatalog && a.backend == "app_server" && a.mode == "suggest" && a.permissionProfile == "" && appServerListenURL(a.appServerURL) == ""
}

// Stage one call only. Send consumes this even if attachment preparation fails.
func (s *appServerSession) SetA8TurnOptions(mode, team string) error {
	if s.a8 == nil {
		return errors.New("此助手未启用 A8 独立权限控制")
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	next := s.a8.next
	s.a8.next = a8Options{}
	if !s.a8Progress.Load() || !s.alive.Load() {
		return errors.New("未连接授权的 A8 会话")
	}
	if s.currentTurn != "" || s.a8.busy || next.mode != "" {
		return errors.New("请在上一回合结束后设置权限")
	}
	if (mode != "suggest" && mode != "full-auto" && mode != "yolo") || (team != "auto" && team != "single" && team != "parallel") {
		return errors.New("权限或协作方式无效")
	}
	s.a8.next = a8Options{mode, team}
	return nil
}

type a8Sandbox struct {
	Type                                 string
	NetworkAccess                        *bool
	WritableRoots                        []string
	ExcludeTmpdirEnvVar, ExcludeSlashTmp bool
}

type a8InitialSettings struct {
	Sandbox               a8Sandbox
	ApprovalPolicy        any
	ApprovalsReviewer     string
	RuntimeWorkspaceRoots []string
}

func (c *a8TurnControl) matchesDir(cwd string, roots []string) bool {
	dir, e := os.Stat(c.dir)
	current, e2 := os.Stat(cwd)
	if e != nil || e2 != nil || !os.SameFile(dir, current) {
		return false
	}
	for _, r := range roots {
		other, err := os.Stat(r)
		if err != nil || !os.SameFile(dir, other) {
			return false
		}
	}
	return true
}

func (b a8Sandbox) matches(mode string, approval any) bool {
	switch mode {
	case "suggest":
		return approval == "on-request" && b.Type == "readOnly" && b.NetworkAccess != nil && !*b.NetworkAccess
	case "full-auto":
		return approval == "never" && b.Type == "workspaceWrite" && b.NetworkAccess != nil && !*b.NetworkAccess && b.ExcludeTmpdirEnvVar && b.ExcludeSlashTmp && len(b.WritableRoots) == 0
	case "yolo":
		return approval == "never" && b.Type == "dangerFullAccess"
	}
	return false
}

func (s *appServerSession) verifyA8Start(v a8InitialSettings, cwd string, profile *appServerActivePermissionProfile) error {
	if s.a8 != nil && (profile != nil || v.ApprovalsReviewer != "user" || !v.Sandbox.matches("suggest", v.ApprovalPolicy) || !s.a8.matchesDir(cwd, v.RuntimeWorkspaceRoots)) {
		return errors.New("Codex 未确认按需审批、只读沙箱或项目目录，已拒绝启动")
	}
	return nil
}

const a8RPCTimeout = 6 * time.Second

func (s *appServerSession) checkA8Policy(mode string) error {
	var response struct{ Requirements json.RawMessage }
	if err := s.requestWithTimeout("configRequirements/read", map[string]any{}, &response, a8RPCTimeout); err != nil {
		return errors.New("Codex 无法读取本机策略，已拒绝扩大权限")
	}
	var policy struct {
		AllowedApprovalPolicies   []any
		AllowedSandboxModes       []string
		AllowedPermissionProfiles map[string]bool
	}
	if json.Unmarshal(response.Requirements, &policy) != nil {
		return errors.New("Codex 策略无法核验")
	}
	approval, sandbox := appServerModeSettings(mode)
	if (policy.AllowedApprovalPolicies != nil && !slices.Contains(policy.AllowedApprovalPolicies, any(approval))) ||
		(policy.AllowedSandboxModes != nil && !slices.Contains(policy.AllowedSandboxModes, sandbox)) || policy.AllowedPermissionProfiles != nil {
		return errors.New("当前组织策略不允许此权限或要求指定权限配置")
	}
	return nil
}

func (s *appServerSession) beginA8Turn(o a8Options) error {
	s.stateMu.Lock()
	if s.a8.busy || s.currentTurn != "" || s.a8.mode != "suggest" || !s.alive.Load() {
		s.stateMu.Unlock()
		return errors.New("助手未恢复受限状态，已拒绝本轮")
	}
	s.a8.busy = true
	s.a8.children = map[string]*a8Child{}
	s.a8.lastSummary = ""
	s.stateMu.Unlock()
	if o.mode == "" || o.mode == "suggest" {
		return nil
	}
	if err := s.checkA8Policy(o.mode); err != nil {
		s.abortTransport()
		return err
	}
	if err := s.applyA8Mode(o.mode); err != nil {
		s.abortTransport()
		return err
	}
	return nil
}

// thread/settings/update only acknowledges receipt. Require the independent
// thread/settings/updated event, even if delivered before the RPC response.
func (s *appServerSession) applyA8Mode(mode string) error {
	policy := map[string]any{"type": "readOnly", "networkAccess": false}
	switch mode {
	case "full-auto":
		policy = map[string]any{"type": "workspaceWrite", "writableRoots": []string{}, "networkAccess": false, "excludeTmpdirEnvVar": true, "excludeSlashTmp": true}
	case "yolo":
		policy = map[string]any{"type": "dangerFullAccess"}
	case "suggest":
	default:
		return errors.New("权限模式无效")
	}
	approval, _ := appServerModeSettings(mode)
	ch := make(chan bool, 1)
	s.stateMu.Lock()
	s.a8.mode = mode
	s.a8.confirm = ch
	s.stateMu.Unlock()
	defer func() { s.stateMu.Lock(); s.a8.confirm = nil; s.stateMu.Unlock() }()
	req := map[string]any{"threadId": s.CurrentSessionID(), "approvalPolicy": approval, "approvalsReviewer": "user", "sandboxPolicy": policy}
	if err := s.requestWithTimeout("thread/settings/update", req, nil, a8RPCTimeout); err != nil {
		return errors.New("Codex 拒绝变更权限或不支持此接口，请检查策略和 CLI 版本")
	}
	select {
	case ok := <-ch:
		if ok {
			return nil
		}
	case <-s.contextDone():
	case <-time.After(a8RPCTimeout):
	}
	return errors.New("Codex 的实际权限与申请不一致或未确认，已停止执行")
}

func (s *appServerSession) confirmA8Mode(raw json.RawMessage) {
	var event struct {
		ThreadID       string
		ThreadSettings struct {
			Cwd                     string
			ApprovalPolicy          any
			ApprovalsReviewer       string
			SandboxPolicy           a8Sandbox
			ActivePermissionProfile *appServerActivePermissionProfile
			Environments            []struct {
				EnvironmentID, Cwd    string
				RuntimeWorkspaceRoots []string
			}
		}
	}
	if json.Unmarshal(raw, &event) != nil || event.ThreadID != s.CurrentSessionID() {
		return
	}
	s.stateMu.Lock()
	c := s.a8
	expected, ch := c.mode, c.confirm
	s.stateMu.Unlock()
	v := event.ThreadSettings
	ok := v.ActivePermissionProfile == nil && v.ApprovalsReviewer == "user" && v.SandboxPolicy.matches(expected, v.ApprovalPolicy) && c.matchesDir(v.Cwd, nil)
	for _, env := range v.Environments {
		ok = ok && env.EnvironmentID == "local" && c.matchesDir(env.Cwd, env.RuntimeWorkspaceRoots)
	}
	if ch != nil {
		select {
		case ch <- ok:
			return
		default:
		}
	}
	if !ok {
		s.killA8Processes()
		s.emitError(errors.New("Codex 权限发生意外变化，已停用执行器"))
		s.abortTransport()
	}
}

func (s *appServerSession) endA8Turn(event core.Event) {
	deliver := func() {
		if event.Type == core.EventError {
			s.emitError(event.Error)
		} else {
			s.emit(event)
		}
	}
	s.stateMu.Lock()
	c := s.a8
	elevated := c.mode != "suggest"
	children := len(c.children) > 0
	c.children = nil
	if !elevated {
		c.busy = false
	}
	s.stateMu.Unlock()
	if !elevated {
		deliver()
		return
	}
	// This method runs on the stdio reader. Reset asynchronously so it can
	// process the confirmation. Hold the final result until the reset is done.
	go func() {
		err := s.applyA8Mode("suggest")
		if err != nil || children {
			// A child inherits its parent's old permissions. Retire the process
			// instead of relying on an update to the parent to revoke a child's grant.
			s.killA8Processes()
			if err != nil {
				s.emitError(errors.New("未能确认已恢复按需审批，执行器已停用。请检查上一轮结果后再继续"))
				s.abortTransport()
				return
			}
		}
		s.stateMu.Lock()
		c.busy = false
		s.stateMu.Unlock()
		deliver()
		if children {
			s.abortTransport()
		}
	}()
}

func (s *appServerSession) killA8Processes() {
	if s.a8 == nil {
		return
	}
	s.procMu.Lock()
	cmd := s.cmd
	s.procMu.Unlock()
	s.killA8Command(cmd)
}

// Cover session.Close, RPC failures and context cancellation even when the
// context expires during cmd.Start before s.cmd has been published.
func (s *appServerSession) killA8Command(cmd *exec.Cmd) {
	s.alive.Store(false)
	if cmd == nil || cmd.Process == nil {
		return
	}
	s.a8.killOnce.Do(func() {
		_ = forceKillCmd(cmd)
		_ = cmd.Process.Kill()
	})
}

func a8TeamHint(team string) string {
	switch team {
	case "single":
		return "本轮请由主助手独立完成，不要调用子助手。"
	case "auto":
		return "本轮如有可独立并行且值得拆分的工作，可调用 Codex 原生子助手。请隔离各自修改范围，由主助手检查并汇总。"
	case "parallel":
		return "本轮明确请求使用 Codex 原生子助手并行处理独立部分。请分配互不冲突的修改范围，由主助手整合、测试并汇总。如无法委派，请说明原因，不要模拟子助手。"
	}
	return ""
}

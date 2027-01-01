package a8_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/agent/codex"
	"github.com/chenhg5/cc-connect/config"
	"github.com/chenhg5/cc-connect/core"
	"github.com/chenhg5/cc-connect/internal/a8"
	_ "github.com/chenhg5/cc-connect/platform/telegram"
)

type tgMock func(*http.Request) (*http.Response, error)

func (f tgMock) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Opt in with A8_TEST_TELEGRAM_CLI=1. The real Telegram client and Engine
// talk to a real Codex app-server. Only Telegram's HTTP and Responses SSE
// endpoints are simulated. Do not run concurrently with other transports.
func TestA8TelegramCodex(t *testing.T) {
	if os.Getenv("A8_TEST_TELEGRAM_CLI") != "1" {
		t.Skip("requires Linux Codex CLI and A8_TEST_TELEGRAM_CLI=1")
	}
	for _, mode := range []string{"existing", "custom"} {
		t.Run(mode, func(t *testing.T) { checkTelegramAgent(t, mode) })
	}
}
func checkTelegramAgent(t *testing.T, mode string) {
	dsHandoff := mode == "dsh-switch"
	if dsHandoff {
		mode = "dsh"
	}
	desktopTurn := mode == "ccswitch-handoff"
	native := mode == "ccswitch" || desktopTurn
	finalTurn := int32(2)
	if desktopTurn {
		finalTurn = 3
	}
	extra := mode == "dsh" || mode == "claudecode"
	bin, err := exec.LookPath("codex")
	if !extra && err != nil {
		t.Fatal(err)
	}
	home, dir := t.TempDir(), t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "CODEX_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(k, home)
	}
	for _, k := range []string{"OPENAI_API_KEY", "OPENAI_BASE_URL", "CODEX_API_KEY", "CODEX_API_BASE", "CODEX_ACCESS_TOKEN"} {
		t.Setenv(k, "")
	}
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	const owner = 123456789
	const key = "local-test-fixture"
	const reply = "已完成本次本机验证"
	type obj = map[string]any
	type posted struct {
		method, text, markup string
		id                   int
	}
	messages := make(chan posted, 64)
	ready := make(chan struct{})
	var calls atomic.Int32
	var picked atomic.Value
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if extra {
			answer := reply
			if dsHandoff {
				answer = checkDSMobileRequest(t, r, calls.Load(), reply)
			}
			if mobileResponse(t, mode, key, answer, ready, w, r) {
				calls.Add(1)
			}
			return
		}
		turn := calls.Add(1)
		model, prompt, text := "gpt-5.4", "mobile-task-proof", reply
		if native {
			model = nativeTGModel
			if desktopTurn && turn == 2 {
				prompt, text = nativeDesktopPrompt, nativeDesktopReply
			}
			if turn == finalTurn {
				model, _ = picked.Load().(string)
				prompt, text = nativeTGPhrase, nativeTGResponse
			}
		}
		var q struct {
			Model  string
			Stream bool
			Input  json.RawMessage
		}
		if r.Method != "POST" || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+key || json.NewDecoder(r.Body).Decode(&q) != nil || q.Model != model || model == "" || !q.Stream || !bytes.Contains(q.Input, []byte(prompt)) || bytes.Contains(q.Input, []byte("blocked-fixture")) {
			t.Error("unexpected provider request or missing input isolation")
			w.WriteHeader(400)
			return
		}
		if native && turn >= 2 && (!bytes.Contains(q.Input, []byte("mobile-task-proof")) || !bytes.Contains(q.Input, []byte(reply))) {
			t.Error("native thread lost the first Telegram prompt or answer on resume")
		}
		if desktopTurn && turn == finalTurn && (!bytes.Contains(q.Input, []byte(nativeDesktopPrompt)) || !bytes.Contains(q.Input, []byte(nativeDesktopReply))) {
			t.Error("Telegram resume lost the independent desktop exchange")
		}
		t.Logf("authorized loopback Responses request %d, model=%s", turn, q.Model)
		select {
		case <-ready:
		case <-r.Context().Done():
			return
		case <-time.After(8 * time.Second):
			t.Error("no live Telegram card before provider completion")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		emit := func(name string, data obj) {
			data["type"] = name
			b, _ := json.Marshal(data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
			w.(http.Flusher).Flush()
		}
		responseID, itemID := fmt.Sprintf("resp_test_%d", turn), fmt.Sprintf("msg_test_%d", turn)
		emit("response.created", obj{"response": obj{"id": responseID, "status": "in_progress", "output": []obj{}}})
		item := obj{"type": "message", "id": itemID, "role": "assistant", "content": []any{}}
		emit("response.output_item.added", obj{"item": item, "output_index": 0})
		emit("response.output_text.delta", obj{"delta": text, "output_index": 0, "content_index": 0, "item_id": itemID})
		item["content"] = []obj{{"type": "output_text", "text": text, "annotations": []any{}}}
		emit("response.output_item.done", obj{"item": item, "output_index": 0})
		emit("response.completed", obj{"response": obj{"id": responseID, "status": "completed", "output": []obj{item}, "usage": obj{"input_tokens": 20, "output_tokens": 12, "total_tokens": 32}}})
	}))
	defer relay.Close()
	x := a8.Envelope{Active: a8.Profile{ID: "0123456789abcdef", Label: "手机验收", Agent: "codex", Protocol: "responses", Dir: dir, Key: key, Base: relay.URL + "/v1", Model: "gpt-5.4"}, Token: "123456:" + strings.Repeat("x", 32), User: strconv.Itoa(owner), Control: strings.Repeat("x", 32), Binary: bin}
	x.Active.Auth = mode
	if extra {
		mobileProfile(t, &x, mode)
	}
	if native {
		nativeSwitchFixture(t, &x, home, relay.URL, key)
	}
	if mode == "existing" {
		t.Setenv("A8_TEST_NATIVE_TG", key)
		settings := fmt.Sprintf(`model_provider = "mobile"
model = "gpt-5.4"
[model_providers.mobile]
name = "Local fixture"
base_url = %q
env_key = "A8_TEST_NATIVE_TG"
wire_api = "responses"
`, relay.URL+"/v1")
		x.Active.Model = ""
		x.Active.Key = ""
		x.Active.Base = ""
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(settings), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Config{Projects: []config.ProjectConfig{{}}}
	if err := x.Apply(&cfg); err != nil {
		t.Fatal(err)
	}
	project := cfg.Projects[0]
	if native && (len(project.Agent.Providers) != 0 || project.Agent.Options["provider"] != nil || project.Agent.Options["env"] != nil || project.Agent.Options["model"] != "") {
		t.Fatal("A8 replaced the native provider or model")
	}
	ag, err := core.CreateAgent(project.Agent.Type, project.Agent.Options)
	if err != nil {
		t.Fatal(err)
	}
	var starts chan handoffStart
	if native {
		starts = make(chan handoffStart, 2)
		ag = &handoffCodex{Agent: ag.(*codex.Agent), starts: starts}
	}
	if mode == "custom" {
		ps := ag.(core.ProviderSwitcher)
		ps.SetProviders([]core.ProviderConfig{{Name: "a8"}})
		if !ps.SetActiveProvider("a8") {
			t.Fatal("inactive provider")
		}
	}
	var polls, serial atomic.Int32
	var typing atomic.Bool
	updates := make(chan obj, 1)
	message := func(n, user int, text string) obj {
		return obj{"update_id": n, "message": obj{"message_id": n, "date": time.Now().Unix(), "chat": obj{"type": "private", "id": user}, "from": obj{"id": user, "is_bot": false, "first_name": "tester"}, "text": text}}
	}
	// Simulate iPhone taps using only markup produced by the real SDK.
	tap := func(m posted, n int, label string) {
		t.Helper()
		var buttons struct {
			Rows [][]struct {
				Text string
				Data string `json:"callback_data"`
			} `json:"inline_keyboard"`
		}
		if err := json.Unmarshal([]byte(m.markup), &buttons); err != nil {
			t.Fatal(err)
		}
		data := ""
		for _, row := range buttons.Rows {
			for _, b := range row {
				if b.Text == label {
					data = b.Data
				}
			}
		}
		if data == "" || len(data) > 64 {
			t.Fatal("unusable callback", label)
		}
		updates <- obj{"update_id": n, "callback_query": obj{"id": strconv.Itoa(n), "from": obj{"id": owner, "first_name": "tester"}, "data": data, "message": obj{"date": time.Now().Unix(), "from": obj{"id": 98765, "is_bot": true, "first_name": "test"}, "message_id": m.id, "chat": obj{"type": "private", "id": owner}, "text": m.text, "reply_markup": json.RawMessage(m.markup)}}}
	}
	steps := []string{"项目自动", "仅下个任务", "确认启用"}
	tapped := 0
	menuID := 0
	ended := make(chan struct{})
	old := http.DefaultTransport
	http.DefaultTransport = tgMock(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		if r.URL.Host != "api.telegram.org" || !strings.HasPrefix(r.URL.Path, "/bot"+x.Token+"/") {
			return nil, fmt.Errorf("non-test endpoint denied")
		}
		method := path.Base(r.URL.Path)
		var result any = true
		switch method {
		case "sendChatAction":
			typing.Store(true)
			io.Copy(io.Discard, r.Body)
		case "getMe":
			io.Copy(io.Discard, r.Body)
			result = obj{"id": 98765, "is_bot": true, "first_name": "test", "username": "local_a8_bot"}
		case "getUpdates":
			io.Copy(io.Discard, r.Body)
			if polls.Add(1) > 1 {
				select {
				case next := <-updates:
					result = []obj{next}
				case <-r.Context().Done():
					close(ended)
					return nil, r.Context().Err()
				}
			} else {
				last := "📂 会话"

				result = []obj{message(1, owner+1, "blocked-fixture"), message(2, owner, "/start"), message(3, owner, "💬 新建"), message(4, owner, last)}
			}
		case "sendMessage", "editMessageText":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				return nil, err
			}
			if r.FormValue("chat_id") != x.User {
				t.Error("reply sent to unbound account")
			}
			id := 100 + int(serial.Add(1))
			if method == "editMessageText" {
				id, _ = strconv.Atoi(r.FormValue("message_id"))
			}
			messages <- posted{method, r.FormValue("text"), r.FormValue("reply_markup"), id}
			result = obj{"message_id": id, "date": time.Now().Unix(), "chat": obj{"type": "private", "id": owner}}
		default:
			io.Copy(io.Discard, r.Body)
		}
		data, _ := json.Marshal(obj{"ok": true, "result": result})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), Header: http.Header{}}, nil
	})
	defer func() { http.DefaultTransport = old }()
	pc := project.Platforms[0]
	recent, _ := pc.Options["a8_recent"].(bool)
	if recent != (mode == "existing" || native || mode == "dsh") {
		t.Fatal("wrong recent-session profile scope")
	}
	pl, err := core.CreatePlatform(pc.Type, pc.Options)
	if err != nil {
		t.Fatal(err)
	}
	next := core.A8Profile{ID: "abcdef0123456789", Label: "同一目录", Agent: "dsh", Dir: dir}
	if mode == "dsh" {
		next.Agent = "claudecode"
	} else if mode == "claudecode" {
		next.Agent = "codex"
	}
	switched := make(chan string, 2)
	core.ConfigureA8Profiles([]core.A8Profile{
		{ID: x.Active.ID, Label: x.Active.Label, Dir: dir, Agent: x.Active.Agent},
		next, {ID: "0000000000000fff", Label: "不同目录", Agent: "codex", Dir: t.TempDir()},
	}, func(id string) { switched <- id })
	defer core.ConfigureA8Profiles(nil, nil)
	engine := core.NewEngine(project.Name, ag, []core.Platform{pl}, filepath.Join(home, "sessions.json"), core.LangChinese)
	engine.SetA8Access(x.User, false)
	if dsHandoff {
		engine.EnableA8SessionPrivacy()
		engine.EnableA8DSHHandoff()
	}
	if native {
		engine.SetA8CodexHandoff(true)
	}
	engine.SetPlatformAccess(pl, x.User, "")
	if recent {
		engine.EnableA8SessionPrivacy()
		engine.EnableA8Recent()
	}
	engine.SetDisplayConfig(core.DisplayCfg{Mode: "full"})
	engine.SetDisabledCommands(project.DisabledCommands)
	engine.SetDataDir(home)
	if err := engine.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := engine.Stop(); err != nil {
			t.Error(err)
		}
		if polls.Load() > 1 {
			select {
			case <-ended:
			case <-time.After(3 * time.Second):
				t.Error("poller did not stop")
			}
		}
	}()
	var keyboard, created, folded, answer bool
	taskID := 0
	var more posted
	nav := 0
	timeout := time.After(150 * time.Second)
	for !keyboard || !created || !folded || !answer {
		select {
		case m := <-messages:
			t.Logf("nav %d  %.55s", nav, m.text)
			switch {
			case nav == 0 && (strings.Contains(m.markup, "电脑历史") || mode == "dsh" && strings.Contains(m.markup, "电脑会话")):
				if strings.Contains(m.markup, "最近会话") != recent {
					t.Fatal("missing or unauthorized latest picker")
				}
				nav++
				updates <- message(5, owner, "••• 更多")
			case nav == 1 && strings.Contains(m.text, "更多功能") && strings.Contains(m.markup, "切换助手"):
				more = m
				nav++
				updates <- message(6, owner, "📋 任务")
			case nav == 2 && strings.Contains(m.text, "任务中心"):
				nav++
				updates <- message(7, owner, "🔐 权限")
			case nav == 3 && mode != "custom" && strings.Contains(m.text, "权限") && (strings.Contains(m.text, "项目自动") || strings.Contains(m.text, "执行权限")):
				nav++
				updates <- message(8, owner, "mobile-task-proof")
			}
			if mode == "custom" && tapped <= len(steps) && strings.Contains(m.markup, "/a8perm") {
				if tapped == 0 {
					menuID = m.id
				} else if m.method != "editMessageText" || menuID != m.id {
					t.Fatal("permission menu not edited in place")
				}
				if tapped == len(steps) {
					if !strings.Contains(m.text, "已选择 · 项目自动 · 仅下个任务") {
						t.Fatal("permissions not confirmed", m.text)
					}
					updates <- message(11, owner, "mobile-task-proof")
				} else {
					tap(m, 8+tapped, steps[tapped])
				}
				tapped++
			}
			switch {
			case strings.Contains(m.text, "电脑在线"):
				keyboard = strings.Contains(m.markup, "is_persistent")
				for _, label := range []string{"💬 新建", "📂 会话", "🧠 模型", "🔐 权限", "📋 任务", "••• 更多"} {
					if !strings.Contains(m.markup, label) {
						t.Fatal("missing", label)
					}
				}
			case strings.Contains(m.text, "已新建聊天"):
				created = true
			case strings.Contains(m.text, "正在执行") && taskID == 0:
				if extra && !typing.Load() {
					t.Fatal("missing activity indication before task card")
				}
				taskID = m.id
				close(ready)
			case strings.Contains(m.text, "本轮结束"):
				folded = m.method == "editMessageText" && m.id == taskID && strings.Contains(m.markup, "展开执行过程")
			case strings.Contains(m.text, reply):
				answer = true
			}
			t.Logf("%s #%d keyboard=%t new=%t live=%d folded=%t answered=%t", m.method, m.id, keyboard, created, taskID, folded, answer)
		case <-timeout:
			t.Fatalf("incomplete: polls=%d relay=%d", polls.Load(), calls.Load())
		}
	}
	// The final text can be a stream preview. Wait until the real turn has
	// finished and its assistant response is also in the bridge transcript.
	sm := engine.GetSessions()
	s := sm.FindByID(sm.ActiveSessionID("telegram:" + x.User + ":" + x.User))
	if s == nil {
		t.Fatal("no active bridge session")
	}
	for s.Busy() {
		select {
		case <-timeout:
			t.Fatal("turn did not finish")
		case <-time.After(20 * time.Millisecond):
		}
	}
	hist := s.GetHistory(2)
	if len(hist) != 2 || !strings.Contains(hist[1].Content, reply) || s.GetAgentSessionID() == "" {
		t.Fatal("missing final response or thread identity")
	}
	if sm.ActiveSessionID("telegram:123456790:123456790") != "" {
		t.Fatal("unbound account created a session")
	}
	if mode == "custom" && tapped != 4 {
		t.Fatal("missing authorization flow")
	}
	if calls.Load() != 1 {
		t.Errorf("expected one authorized request, got %d", calls.Load())
	}
	if dsHandoff {
		wait := func(label string) posted {
			t.Helper()
			expired := time.After(55 * time.Second)
			for {
				select {
				case item := <-messages:
					if strings.Contains(item.markup+item.text, label) {
						return item
					}
				case <-expired:
					t.Fatal("missing DS message or callback", label)
				}
			}
		}
		released := func() {
			t.Helper()
			for len(engine.ActiveSessionKeys()) > 0 {
				select {
				case <-timeout:
					t.Fatal("DSH still active")
				case <-time.After(100 * time.Millisecond):
				}
			}
		}
		a := s.GetAgentSessionID()
		released()
		updates <- message(20, owner, "📂 会话")
		tap(wait("当前会话"), 21, "当前会话")
		detail := wait("同步电脑")
		if !strings.Contains(detail.text, "DS 最近对话") || !strings.Contains(detail.text, reply) {
			t.Fatal("missing native preview", detail.text)
		}
		tap(detail, 22, "同步电脑")
		tap(wait("开启同步"), 23, "开启同步")
		card := wait("停止同步")
		if !strings.Contains(card.text, reply) {
			t.Fatal("empty DS card")
		}
		externalDSMobileTurn(t, project.Agent, a)
		edited := wait("computer-result")
		if edited.method != "editMessageText" || edited.id != card.id || !strings.Contains(edited.text, "computer-alpha") {
			t.Fatal("desktop message not reflected on original card")
		}
		tap(edited, 24, "停止同步")
		wait("已停止同步")
		updates <- message(25, owner, "💬 新建")
		wait("已新建聊天")
		updates <- message(26, owner, "mobile-task-proof other-beta")
		wait("other-result")
		released()
		if current := sm.GetOrCreateActive("telegram:" + x.User + ":" + x.User).GetAgentSessionID(); current == "" || current == a {
			t.Fatal("B has wrong ID")
		}
		updates <- message(27, owner, "📂 会话")
		tap(wait("电脑会话"), 28, "电脑会话")
		label := "mobile-task-proof · " + a[len(a)-5:]
		tap(wait(label), 29, label)
		back := wait("刷新回显")
		if !strings.Contains(back.text, "computer-result") || strings.Contains(back.text, "other-result") {
			t.Fatal("wrong DS echo", back.text)
		}
		tap(back, 30, "刷新回显")
		wait("刷新回显")
		updates <- message(31, owner, "mobile-task-proof return-alpha")
		wait("alpha-final")
		released()
		if s.GetAgentSessionID() != a || sm.ActiveSessionID("telegram:"+x.User+":"+x.User) != s.ID || calls.Load() != 4 {
			t.Fatal("failed to restore A")
		}
		t.Log("DS: phone A, external process A, original card updated, phone B, chose native A, refreshed and continued A")
		return
	}
	var thread string
	if native {
		thread = waitNativeHandoff(t, engine, s, starts)
		if desktopTurn {
			waitCard := func(label string) posted {
				t.Helper()
				expired := time.After(22 * time.Second)
				for {
					select {
					case item := <-messages:
						t.Logf("handoff card: %.105s", item.text)
						if strings.Contains(item.markup, label) {
							return item
						}
					case <-expired:
						t.Fatal("missing handoff action", label)
					}
				}
			}
			updates <- message(20, owner, "📂 会话")
			tap(waitCard("当前会话"), 21, "当前会话")
			tap(waitCard("同步电脑"), 22, "同步电脑")
			tap(waitCard("开启同步"), 23, "开启同步")
			initial := waitCard("停止同步")
			if !strings.Contains(initial.text, reply) || strings.Contains(initial.text, "本轮如有可独立") {
				t.Fatal("first native reply missing from card", initial.text)
			}
			runNativeDesktopTurn(t, bin, dir, thread)
			reader := ag.(interface {
				A8RecentSessions(context.Context) ([]core.AgentSessionInfo, error)
			})
			catalog, err := reader.A8RecentSessions(context.Background())
			if err != nil || len(catalog) == 0 || catalog[0].ID != thread {
				t.Fatalf("native recent Codex catalog lost desktop thread: %v", err)
			}
			t.Log("recent Codex catalog points to the independently updated desktop thread")
			deadline := time.After(18 * time.Second)
			for {
				select {
				case item := <-messages:
					if item.method == "editMessageText" && item.id == initial.id && strings.Contains(item.text, nativeDesktopReply) && strings.Contains(item.text, nativeDesktopPrompt) {
						t.Log("desktop turn reflected on same phone card")
						tap(item, 24, "停止同步")
						goto mirrored
					}
				case <-deadline:
					t.Fatal("no desktop update on original phone card")
				}
			}
		mirrored:
			if calls.Load() != 2 || len(engine.ActiveSessionKeys()) != 0 || s.GetAgentSessionID() != thread {
				t.Fatal("expected one independent desktop turn while the Telegram agent was idle")
			}
		}
	}
	var modelMenu posted
	menuUpdate := 12
	if desktopTurn {
		menuUpdate = 32
	}
	updates <- message(menuUpdate, owner, "🧠 模型")
	for {
		select {
		case m := <-messages:
			if strings.Contains(m.text, "切换模型") {
				if extra && !strings.Contains(m.text+m.markup, x.Active.Model) {
					t.Fatal("current model missing", m.text)
				}
				modelMenu = m
				goto checked
			}
		case <-timeout:
			t.Fatal("missing model menu")
		}
	}
checked:
	if native {
		target := otherNativeModel(t, modelMenu.markup)
		picked.Store(target)
		tap(modelMenu, 33, target)
		sent := false
		wait := time.After(30 * time.Second)
		for {
			select {
			case m := <-messages:
				t.Logf("model tap %s %.70s", m.method, m.text)
				if !sent && strings.Contains(m.text, "模型已切换") && strings.Contains(m.text, target) {
					sent = true
					updates <- message(34, owner, nativeTGPhrase)
				}
				if sent && strings.Contains(m.text, nativeTGResponse) {
					for s.Busy() {
						select {
						case <-wait:
							t.Fatal("second turn stalled")
						case <-time.After(20 * time.Millisecond):
						}
					}
					select {
					case next := <-starts:
						if next.resumeID != thread || next.session.CurrentSessionID() != thread {
							t.Fatal("Telegram Codex process did not resume the released thread")
						}
					default:
						t.Fatal("no new Codex process observed after idle handoff")
					}
					if calls.Load() != finalTurn || s.GetAgentSessionID() != thread || s.HistoryLen() != 4 {
						t.Fatal("model switch lost the native thread or failed to finish")
					}
					return
				}
			case <-wait:
				t.Fatalf("TG model switch incomplete: target=%s sent=%v requests=%d", target, sent, calls.Load())
			}
		}
	}
	// Follow the SDK's real callback data up to the launcher IPC boundary.
	// The previous inline menu is still actionable. A second reply-keyboard
	// tap within one second is intentionally suppressed by the adapter.
	tap(more, 14, "切换助手")
	phase := 1
	limit := time.After(15 * time.Second)
	for {
		select {
		case m := <-messages:
			switch {
			case phase == 1 && strings.Contains(m.text, "切换助手"):
				if strings.Contains(m.markup, "不同目录") {
					t.Fatal("wrong project")
				}
				tap(m, 15, "1 · "+core.A8AssistantName(next.Agent)+" / "+next.Label)
				phase++
			}
		case id := <-switched:
			if id != next.ID || phase != 2 {
				t.Fatal("incorrect selected profile")
			}
			t.Logf("launcher selection verified: %s to %s", x.Active.Agent, next.Agent)
			return
		case <-limit:
			t.Fatalf("assistant selection blocked at step %d", phase)
		}
	}

}

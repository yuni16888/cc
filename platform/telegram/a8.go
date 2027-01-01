package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/cc-connect/core"
	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type a8Private struct {
	owner     int64
	changedAt int64
	welcomeID int
	warned    sync.Once
	welcome   string
	startup   func(context.Context) string
	mu        sync.Mutex
	clicks    map[string]time.Time
}

func a8Options(opts map[string]any, allowFrom string) (*a8Private, error) {
	raw, exists := opts["a8"]
	if !exists || raw == false {
		return nil, nil
	}
	if raw != true {
		return nil, errors.New("telegram: a8 must be a boolean")
	}
	id, err := strconv.ParseInt(allowFrom, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != allowFrom {
		return nil, errors.New("telegram: A8 requires exactly one positive numeric allow_from")
	}
	welcome, _ := opts["a8_welcome"].(string)
	return &a8Private{owner: id, welcome: welcome, clicks: make(map[string]time.Time)}, nil
}
func (p *Platform) A8Enabled() bool { return p.a8 != nil }

func (a *a8Private) authorized(chat models.Chat, from *models.User) bool {
	return from != nil && !from.IsBot && chat.Type == models.ChatTypePrivate && chat.ID == a.owner && from.ID == a.owner
}

// Check the button as Telegram returned it on the bot's own message. A client
// can send arbitrary callback_data. Approval checks also run in the engine.
func (p *Platform) a8ValidButton(cb *models.CallbackQuery) bool {
	m := cb.Message.Message
	if m == nil || m.From == nil || m.ReplyMarkup == nil || cb.ID == "" || cb.Data == "" || !p.a8.authorized(m.Chat, &cb.From) {
		return false
	}
	p.mu.RLock()
	ours := p.selfUser != nil && m.From.ID == p.selfUser.ID
	p.mu.RUnlock()
	if !ours || strings.HasPrefix(cb.Data, "perm:") {
		return false
	}
	for _, row := range m.ReplyMarkup.InlineKeyboard {
		for _, btn := range row {
			if btn.CallbackData == cb.Data {
				return true
			}
		}
	}
	return false
}

func (a *a8Private) duplicate(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, t := range a.clicks {
		if now.Sub(t) > time.Second {
			delete(a.clicks, k)
		}
	}
	if _, ok := a.clicks[key]; ok {
		return true
	}
	a.clicks[key] = now
	return false
}

func (p *Platform) A8Home(ctx context.Context, reply any, content string) error {
	return p.a8Home(ctx, reply, content, false)
}
func (p *Platform) a8Home(ctx context.Context, reply any, content string, startup bool) error {
	rc, ok := reply.(replyContext)
	if !ok || !p.A8Enabled() || rc.chatID != p.a8.owner {
		return errors.New("telegram: invalid A8 destination")
	}
	b, err := p.connectedBot("home")
	if err != nil {
		return err
	}
	kb := &models.ReplyKeyboardMarkup{ResizeKeyboard: true, IsPersistent: true, InputFieldPlaceholder: "输入任务，或点下方菜单"}
	for _, r := range core.A8Keyboard() {
		row := make([]models.KeyboardButton, len(r))
		for i, label := range r {
			row[i].Text = label
		}
		kb.Keyboard = append(kb.Keyboard, row)
	}
	sent, err := b.SendMessage(ctx, &tgbot.SendMessageParams{ChatID: rc.chatID, MessageThreadID: rc.threadID, Text: content, ReplyMarkup: kb})
	if err != nil {
		return errors.New(core.SafeError(err, p.token))
	}
	if startup && p.a8.changedAt != 0 && sent != nil {
		p.a8.welcomeID = sent.ID
	}
	return nil
}

// Runs before Telegram polling starts. Updates sent while offline must not
// silently become prompts for a different thread. Use the server-assigned
// message boundary where available, falling back to time in silent mode.
func (p *Platform) A8SessionChanged() { p.a8.changedAt = time.Now().Unix() }
func (a *a8Private) beforeChange(id, date int) bool {
	if a.changedAt == 0 {
		return false
	}
	if a.welcomeID > 0 {
		return id <= a.welcomeID
	}
	return int64(date) <= a.changedAt
}

func (p *Platform) a8OfflineNotice(ctx context.Context) {
	p.a8.warned.Do(func() {
		notify, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_ = p.A8Home(notify, replyContext{chatID: p.a8.owner}, "已切换到最近会话。旧消息或旧按钮未执行，请核对会话后重新发送。")
	})
}

// Inline navigation edits its originating menu. Plain text avoids interpreting
// model names and project/session titles as Markdown or HTML.
func (p *Platform) a8Inline(ctx context.Context, rc replyContext, content string, markup *models.InlineKeyboardMarkup) error {
	b, err := p.connectedBot("menu")
	if err != nil {
		return err
	}
	if rc.chatID != p.a8.owner {
		return errors.New("telegram: invalid A8 destination")
	}
	if rc.editMenu && rc.messageID > 0 {
		_, err = b.EditMessageText(ctx, &tgbot.EditMessageTextParams{ChatID: rc.chatID, MessageID: rc.messageID, Text: content, ReplyMarkup: markup})
		if err == nil || strings.Contains(err.Error(), "not modified") {
			return nil
		}
		slog.Warn("telegram: menu edit failed", "error", core.SafeError(err, p.token))
	}
	_, err = b.SendMessage(ctx, &tgbot.SendMessageParams{ChatID: rc.chatID, MessageThreadID: rc.threadID, Text: content, ReplyMarkup: markup})
	if err != nil {
		return fmt.Errorf("telegram: menu: %s", core.SafeError(err, p.token))
	}
	return nil
}

// SetA8Startup registers a pre-poll hook before this private platform starts.
func (p *Platform) SetA8Startup(f func(context.Context) string) {
	if p.a8 != nil {
		p.a8.startup = f
	}
}
func (p *Platform) a8Welcome(parent context.Context, gen uint64) {
	if gen != 1 || p.a8 == nil {
		return
	}
	hint := "点击下方菜单，或直接发送任务。"
	if p.a8.startup != nil {
		hint = p.a8.startup(parent)
	}
	if p.a8.welcome == "" || parent.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	if err := p.a8Home(ctx, replyContext{chatID: p.a8.owner}, "A8 AI · 电脑已连接\n"+p.a8.welcome+"\n"+hint, true); err != nil {
		slog.Warn("A8: startup keyboard unavailable")
	}
}

// A8OwnerID is unavailable in ordinary, potentially multi-user deployments.
func (p *Platform) A8OwnerID() string {
	if p.a8 == nil {
		return ""
	}
	return strconv.FormatInt(p.a8.owner, 10)
}

// A8PrivateUpdate distinguishes verified, direct updates from reconstructed
// reply contexts used by scheduled jobs and management operations.
func (p *Platform) A8PrivateUpdate(reply any, callback bool) bool {
	rc, ok := reply.(replyContext)
	return ok && p.a8 != nil && rc.a8Source == p.a8 && rc.chatID == p.a8.owner && rc.a8Callback == callback
}

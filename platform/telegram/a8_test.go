package telegram

import (
	"context"
	"github.com/chenhg5/cc-connect/core"
	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"testing"
)

type a8StubBot struct {
	*stubTelegramBot
	last *tgbot.SendMessageParams
}

func (b *a8StubBot) SendMessage(ctx context.Context, p *tgbot.SendMessageParams) (*models.Message, error) {
	b.last = p
	return b.stubTelegramBot.SendMessage(ctx, p)
}
func TestA8PrivateKeyboardAndCallbacks(t *testing.T) {
	ctx := context.Background()
	for _, id := range []string{"", "*", "7,8", "-1", "0", "07", "7.0", "Alice"} {
		if _, err := New(map[string]any{"token": "x", "a8": true, "allow_from": id}); err == nil {
			t.Fatalf("accepted %q", id)
		}
	}
	platform, err := New(map[string]any{"token": "x", "a8": true, "allow_from": "7"})
	if err != nil {
		t.Fatal(err)
	}
	p := platform.(*Platform)
	b := &a8StubBot{stubTelegramBot: newStubTelegramBot()}
	p.bot = b
	p.selfUser = &models.User{ID: 90, IsBot: true}
	var delivered []*core.Message
	p.handler = func(_ core.Platform, m *core.Message) { delivered = append(delivered, m) }
	if _, err := p.ReconstructReplyCtx("telegram:8:8"); err == nil {
		t.Fatal("foreign chat")
	}
	m := &models.Message{ID: 1, Chat: models.Chat{Type: models.ChatTypeGroup, ID: 7}, From: &models.User{ID: 7}, Text: "💬 新建"}
	p.handleMessage(ctx, m)
	m.Chat.Type = models.ChatTypePrivate
	m.From.ID = 8
	p.handleMessage(ctx, m)
	if len(delivered) > 0 {
		t.Fatal("unauthorized delivery")
	}
	m.From.ID = 7
	p.handleMessage(ctx, m)
	m.ID++
	p.handleMessage(ctx, m)
	if len(delivered) != 1 {
		t.Fatalf("double click delivered %d", len(delivered))
	}
	rc, err := p.ReconstructReplyCtx("telegram:7:7")
	if err != nil || p.A8OwnerID() != "7" || p.A8PrivateUpdate(rc, false) || p.A8PrivateUpdate(rc, true) || !p.A8PrivateUpdate(delivered[0].ReplyCtx, false) || p.A8PrivateUpdate(delivered[0].ReplyCtx, true) {
		t.Fatal("untrusted or misidentified message source")
	}
	if err := p.A8Home(ctx, delivered[0].ReplyCtx, "首页"); err != nil {
		t.Fatal(err)
	}
	kb, ok := b.last.ReplyMarkup.(*models.ReplyKeyboardMarkup)
	if !ok || !kb.IsPersistent || !kb.ResizeKeyboard || len(kb.Keyboard) != 2 {
		t.Fatalf("keyboard: %+v", b.last.ReplyMarkup)
	}
	count := 0
	for _, row := range kb.Keyboard {
		count += len(row)
	}
	if count != 6 || kb.Keyboard[1][2].Text != "••• 更多" || kb.Keyboard[1][0].Text != "🔐 权限" {
		t.Fatalf("keyboard %v", kb)
	}
	m.From = p.selfUser
	m.ReplyMarkup = &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{{Text: "下一页", CallbackData: "cmd:/a8m page all 1"}, {Text: "上一页", CallbackData: "cmd:/a8m"}, {Text: "允许", CallbackData: "perm:allow"}}}}
	cb := &models.CallbackQuery{ID: "a", From: models.User{ID: 8}, Data: "cmd:/a8m", Message: models.MaybeInaccessibleMessage{Message: m}}
	p.handleCallbackQuery(ctx, cb)
	cb.From.ID = 7
	cb.Data = "cmd:/shell echo"
	p.handleCallbackQuery(ctx, cb)
	cb.Data = "perm:allow"
	p.handleCallbackQuery(ctx, cb)
	m.Chat.Type = models.ChatTypeSupergroup
	cb.Data = "cmd:/a8m"
	p.handleCallbackQuery(ctx, cb)
	if len(delivered) != 1 {
		t.Fatal("unexpected callback accepted")
	}
	m.Chat.Type = models.ChatTypePrivate
	p.handleCallbackQuery(ctx, cb)
	cb.ID = "b"
	p.handleCallbackQuery(ctx, cb)
	cb.ID = "c"
	cb.Data = "cmd:/a8m page all 1"
	p.handleCallbackQuery(ctx, cb)
	if len(delivered) != 3 || delivered[2].Content != "/a8m page all 1" || delivered[1].MessageID == delivered[2].MessageID {
		t.Fatalf("delivery %+v", delivered)
	}
	if !p.A8PrivateUpdate(delivered[2].ReplyCtx, true) || p.A8PrivateUpdate(delivered[2].ReplyCtx, false) {
		t.Fatal("misidentified callback")
	}
	if err := p.SendWithButtons(ctx, delivered[2].ReplyCtx, "第二页", [][]core.ButtonOption{{{Text: "返回首页", Data: "cmd:/a8"}}}); err != nil {
		t.Fatal(err)
	}
	if b.editMessageTextCalls != 1 || b.sendMessageCalls != 1 {
		t.Fatalf("edits %d sends %d", b.editMessageTextCalls, b.sendMessageCalls)
	}
}

func TestA8WelcomeOnce(t *testing.T) {
	pp, err := New(map[string]any{"token": "x", "a8": true, "allow_from": "7", "a8_welcome": "示例"})
	if err != nil {
		t.Fatal(err)
	}
	p := pp.(*Platform)
	b := &a8StubBot{stubTelegramBot: newStubTelegramBot()}
	p.bot = b
	p.a8Welcome(context.Background(), 1)
	if b.last == nil || b.last.ChatID != int64(7) {
		t.Fatal("missing owner keyboard")
	}
	b.last = nil
	p.a8Welcome(context.Background(), 2)
	if b.last != nil {
		t.Fatal("duplicate notification on reconnection")
	}
}

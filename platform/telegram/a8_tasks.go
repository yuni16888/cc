package telegram

import (
	"context"
	"fmt"
	"strings"

	"github.com/chenhg5/cc-connect/core"
	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// A8TaskCard uses the existing authenticated bot, including its 429 handling.
// Untrusted tool output is plain text, never Telegram markup.
func (p *Platform) A8TaskCard(ctx context.Context, replyCtx any, messageID int, text string, buttons [][]core.ButtonOption) (int, error) {
	rc, ok := replyCtx.(replyContext)
	if !ok || !p.A8Enabled() || rc.chatID != p.a8.owner {
		return 0, fmt.Errorf("telegram: invalid task target")
	}
	bot, err := p.connectedBot("A8 task")
	if err != nil {
		return 0, err
	}
	markup := &models.InlineKeyboardMarkup{}
	for _, row := range buttons {
		line := []models.InlineKeyboardButton{}
		for _, b := range row {
			line = append(line, models.InlineKeyboardButton{Text: b.Text, CallbackData: b.Data})
		}
		markup.InlineKeyboard = append(markup.InlineKeyboard, line)
	}
	preview := &models.LinkPreviewOptions{IsDisabled: tgbot.True()}
	if messageID != 0 {
		_, err = bot.EditMessageText(ctx, &tgbot.EditMessageTextParams{ChatID: rc.chatID, MessageID: messageID, Text: text, ReplyMarkup: markup, LinkPreviewOptions: preview})
		if err != nil && strings.Contains(err.Error(), "message is not modified") {
			err = nil
		}
		return messageID, err
	}
	result, err := bot.SendMessage(ctx, &tgbot.SendMessageParams{ChatID: rc.chatID, MessageThreadID: rc.threadID, Text: text, ReplyMarkup: markup, LinkPreviewOptions: preview})
	if err != nil {
		return 0, err
	}
	if result == nil {
		return 0, fmt.Errorf("telegram: missing task message")
	}
	return result.ID, nil
}

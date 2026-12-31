package telegram

import (
	"context"
	"testing"

	"github.com/chenhg5/cc-connect/core"
)

func TestA8TaskCardPrivateAndEdit(t *testing.T) {
	b := newStubTelegramBot()
	p := &Platform{a8: &a8Private{owner: 7}, bot: b}
	ctx := context.Background()
	rows := [][]core.ButtonOption{{{Text: "展开", Data: "cmd:/a8task list"}}}
	if _, err := p.A8TaskCard(ctx, replyContext{chatID: 8}, 0, "test", rows); err == nil {
		t.Fatal("foreign target accepted")
	}
	id, err := p.A8TaskCard(ctx, replyContext{chatID: 7}, 0, "test", rows)
	if err != nil || id != 99 {
		t.Fatalf("send %v %v", id, err)
	}
	if _, err := p.A8TaskCard(ctx, replyContext{chatID: 7}, id, "edited", rows); err != nil {
		t.Fatal(err)
	}
	if b.sendMessageCalls != 1 || b.editMessageTextCalls != 1 {
		t.Fatal("did not edit")
	}
}

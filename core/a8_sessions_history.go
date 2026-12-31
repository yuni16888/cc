package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func a8Role(role string) string {
	switch role {
	case "user":
		return "我"
	case "assistant":
		return "助手"
	}
	return role
}

func a8Transcript(entries []HistoryEntry, md bool) string {
	var buf strings.Builder
	for _, h := range entries {
		if md {
			buf.WriteString("## ")
		}
		buf.WriteString(a8Role(h.Role))
		if !h.Timestamp.IsZero() {
			buf.WriteString(" · " + h.Timestamp.Local().Format(time.DateTime))
		}
		buf.WriteString("\n\n" + h.Content + "\n\n")
	}
	return buf.String()
}

func (m *a8SessionMenu) history(op, arg string) {
	s := m.active
	id := m.token(s.ID)
	mode, page, _ := strings.Cut(arg, ".")
	if mode == "" {
		mode = "10"
	}
	if op == "native" {
		mode = "pc"
	}
	if !strings.Contains("|10|30|50|0|search|pc|", "|"+mode+"|") || strings.Contains(mode, "|") {
		m.stale()
		return
	}
	n, _ := strconv.Atoi(mode)
	entries := s.GetHistory(n)
	sid := s.GetAgentSessionID()
	hp, canRead := m.agent.(HistoryProvider)
	origin := "本地"
	if mode == "pc" || len(entries) == 0 && canRead && sid != "" {
		if !canRead || sid == "" {
			m.tell("当前助手未提供电脑历史读取。")
			return
		}
		h, err := hp.GetSessionHistory(m.ctx, sid, n)
		if err != nil {
			m.tell("读取助手历史失败。")
			return
		}
		entries = h
		origin = "电脑"
	}
	if mode == "search" {
		var filtered []HistoryEntry
		for _, entry := range entries {
			if m.dialog.historySearch != "" && strings.Contains(strings.ToLower(entry.Content), m.dialog.historySearch) {
				filtered = append(filtered, entry)
			}
		}
		entries = filtered
		origin += "搜索 · " + a8OneLine(m.dialog.historySearch, 24)
	}
	transcript := a8Transcript(entries, op == "md")
	if op == "md" || op == "txt" {
		if len(entries) == 0 {
			m.tell("没有可导出的消息。")
			return
		}
		if len(transcript) > 45<<20 {
			m.tell("历史超过 45 MB，请选择较小范围。")
			return
		}
		sender, ok := m.p.(FileSender)
		mime := "text/plain"
		if op == "md" {
			mime = "text/markdown"
		}
		if !ok || m.waitOutgoing(m.p) != nil || sender.SendFile(m.ctx, m.msg.ReplyCtx, FileAttachment{FileName: "A8-" + id + "." + op, MimeType: mime, Data: []byte(transcript)}) != nil {
			m.tell("文件发送失败，请检查连接后重试。")
		}
		return
	}
	content := []rune(transcript)
	lo, hi, marker, nav := a8Window(page, len(content), 1500, "hist "+mode+".%d "+id)
	t := fmt.Sprintf("%s · %s · %d 条 · %s\n\n%s", m.title(s), origin, len(entries), marker, string(content[lo:hi]))
	rows := [][]ButtonOption{
		nav,
		{a8sb("近 10 条", "hist 10 "+id), a8sb("30 条", "hist 30 "+id), a8sb("50 条", "hist 50 "+id), a8sb("全部", "hist 0 "+id)},
		{a8sb("搜索", "lookup"), a8sb("导出 MD", "md "+mode+" "+id), a8sb("导出 TXT", "txt "+mode+" "+id)},
	}
	if sid != "" && canRead {
		rows = append(rows, []ButtonOption{a8sb("查看电脑原始记录", "native 0 "+id)})
	}
	rows = append(rows, []ButtonOption{a8sb("当前会话", "detail "+id), {Text: "压缩上下文", Data: "cmd:/compress"}, {Text: "首页", Data: "cmd:/a8"}})
	m.show(t, rows...)
}

package core

import (
	"fmt"
	"strings"
)

// Prices are explicitly supplied by the owner for one configured model.
// Cache pricing and provider-specific surcharges are not inferred.
type A8Pricing struct {
	Model                    string
	Input, Output, Threshold float64
}

var a8Rates A8Pricing

func ConfigureA8Pricing(p A8Pricing) { a8Rates = p }

func (p A8Pricing) describe(ev Event) string {
	var fields []string
	for _, part := range []struct {
		label string
		count int
	}{{"输入", ev.InputTokens}, {"输出", ev.OutputTokens}, {"缓存读", ev.CacheReadInputTokens}, {"缓存写", ev.CacheCreationInputTokens}} {
		if part.count > 0 {
			fields = append(fields, fmt.Sprintf("%s %d", part.label, part.count))
		}
	}
	msg := strings.Join(fields, " ")
	if p.Model == "" || ev.InputTokens <= 0 || ev.OutputTokens <= 0 || p.Input <= 0 || p.Output <= 0 {
		return msg
	}
	cost := (float64(ev.InputTokens)*p.Input + float64(ev.OutputTokens)*p.Output) / 1e6
	msg += fmt.Sprintf("\n非缓存估算 ¥%.6f", cost)
	if p.Threshold > 0 && cost >= p.Threshold {
		msg += " · 已达单轮提醒金额"
	}
	return msg
}

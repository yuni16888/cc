package a8

import (
	"encoding/json"
	"errors"
	"github.com/chenhg5/cc-connect/config"
	"slices"
	"strings"
)

var Platforms = []string{"telegram", "feishu", "lark", "weixin", "wecom", "qq", "qqbot", "dingtalk", "discord", "slack", "line", "matrix", "googlechat", "webex", "cloud_web", "max", "tuitui", "weibo", "wps-agentspace", "wps-xiezuo", "yuanbao"}

type Channel struct {
	Type, Users, Disabled, Options string
	Enabled, Configured            bool
}

func (c Channel) Config() (config.PlatformConfig, error) {
	var pc config.PlatformConfig
	if !slices.Contains(Platforms, c.Type) || c.Type == "telegram" {
		return pc, errors.New("未知平台或需单独配对")
	}
	if strings.ContainsAny(c.Users, "*\r\n") {
		return pc, errors.New("请逐项填写授权身份，不能使用通配符")
	}
	for _, id := range strings.Split(c.Users, ",") {
		if strings.TrimSpace(id) == "" {
			return pc, errors.New("授权身份不能为空")
		}
	}
	var options map[string]any
	if len(c.Options) > 24000 || json.Unmarshal([]byte(c.Options), &options) != nil || options == nil {
		return pc, errors.New("平台选项需要 JSON 对象，最长 24 KB")
	}
	if c.Type == "wps-agentspace" && options["wps_sid"] == nil {
		return pc, errors.New("请提供 WPS 原生凭据 wps_sid")
	}
	for k, v := range options {
		if f, ok := v.(float64); ok && float64(int64(f)) == f {
			options[k] = int64(f)
		}
	}
	options["allow_from"] = c.Users
	delete(options, "a8")
	delete(options, "admin_from")
	return config.PlatformConfig{Type: c.Type, Options: options}, nil
}
func (p Profile) HasChannel() bool {
	if !p.TelegramOff {
		return true
	}
	for _, c := range p.Channels {
		if c.Enabled {
			return true
		}
	}
	return false
}
func (x Envelope) PlatformConfigs() ([]config.PlatformConfig, error) {
	var out []config.PlatformConfig
	if !x.Active.TelegramOff {
		if !CheckUser(x.User) || !CheckToken(x.Token) {
			return nil, errors.New("请配对 Telegram")
		}
		out = append(out, config.PlatformConfig{Type: "telegram", Options: map[string]any{"a8": true, "token": x.Token, "allow_from": x.User}})
	}
	seen := map[string]bool{}
	for _, ch := range x.Active.Channels {
		if !ch.Enabled {
			continue
		}
		pc, err := ch.Config()
		if err != nil {
			return nil, err
		}
		if seen[pc.Type] {
			return nil, errors.New("同一配置中平台重复")
		}
		seen[pc.Type] = true
		pc.Options["a8_policy_disabled"] = ch.Disabled
		out = append(out, pc)
	}
	if len(out) == 0 {
		return nil, errors.New("未启用聊天平台")
	}
	return out, nil
}

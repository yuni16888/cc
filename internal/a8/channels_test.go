package a8

import (
	"strings"
	"testing"
)

func TestA8ConcurrentChannels(t *testing.T) {
	x := Envelope{User: "123", Token: "123456:" + strings.Repeat("x", 36)}
	x.Active.Channels = []Channel{{Type: "feishu", Options: `{"allow_from":"*","app_id":"test"}`, Users: "ou_example", Enabled: true}, {Type: "qq", Options: "{}", Users: "456", Enabled: true}}
	c, err := x.PlatformConfigs()
	if err != nil || len(c) != 3 || c[1].Options["allow_from"] != "ou_example" || c[2].Options["a8"] != nil {
		t.Fatalf("unexpected result %v", err)
	}
	x.Active.TelegramOff = true
	x.Token = ""
	x.User = ""
	x.Active.Channels[1].Enabled = false
	c, err = x.PlatformConfigs()
	if err != nil || len(c) != 1 || c[0].Type != "feishu" {
		t.Fatal("toggle")
	}
	x.Active.Channels[0].Users = "*"
	if _, err = x.PlatformConfigs(); err == nil {
		t.Fatal("wildcard accepted")
	}
}

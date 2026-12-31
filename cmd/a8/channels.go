package main

import (
	"errors"
	"github.com/chenhg5/cc-connect/internal/a8"
	"slices"
	"strings"
)

func (d *desktop) channels(q request) (object, error) {
	p, ok := d.profile(d.data.Selected)
	if q.Action == "channels" {
		items := []a8.Channel{{Type: "telegram", Users: d.data.User, Enabled: ok && !p.TelegramOff && d.data.User != "", Configured: d.data.User != ""}}
		for _, c := range p.Channels {
			c.Options = ""
			c.Configured = true
			items = append(items, c)
		}
		return object{"platforms": a8.Platforms, "channels": items}, nil
	}
	if !ok {
		return nil, errors.New("请先新建并保存一套助手和项目配置")
	}
	c := q.Channel
	c.Users = strings.TrimSpace(c.Users)
	c.Options = strings.TrimSpace(c.Options)
	if c.Type == "telegram" {
		if q.Action != "channelSave" || c.Options != "" {
			return nil, errors.New("请在 Telegram 管理中更改绑定")
		}
		if c.Enabled && d.data.User == "" {
			return nil, errors.New("请先在 Telegram 管理中配对")
		}
		p.TelegramOff = !c.Enabled
	} else {
		p.Channels = slices.Clone(p.Channels)
		i := slices.IndexFunc(p.Channels, func(t a8.Channel) bool { return t.Type == c.Type })
		if q.Action == "channelDelete" {
			if i < 0 {
				return nil, errors.New("平台尚未配置")
			}
			p.Channels = slices.Delete(p.Channels, i, i+1)
		} else {
			if c.Options == "" && i >= 0 {
				c.Options = p.Channels[i].Options
			}
			if _, err := c.Config(); err != nil {
				return nil, err
			}
			if i < 0 {
				p.Channels = append(p.Channels, c)
			} else {
				p.Channels[i] = c
			}
		}
	}
	v := d.data
	v.FullProfile = ""
	v.Profiles = slices.Clone(v.Profiles)
	for i := range v.Profiles {
		if v.Profiles[i].ID == p.ID {
			v.Profiles[i] = p
		}
	}
	if err := d.persist(v); err != nil {
		return nil, errors.New("保存平台配置失败")
	}
	d.stop()
	if !p.HasChannel() {
		return object{"message": "已关闭所有平台"}, nil
	}
	return object{"message": "配置已保存，正在重启连接。请检查日志和平台实际收发。"}, d.start()
}

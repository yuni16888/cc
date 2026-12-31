package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/chenhg5/cc-connect/internal/a8"
	"io"
	"net/http"
	"strings"
	"time"
)

type object = map[string]any

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
func call(endpoint, protocol, key string, body any) (io.ReadCloser, error) {
	method := "GET"
	var buf bytes.Buffer
	if body != nil {
		method = "POST"
		json.NewEncoder(&buf).Encode(body)
	}
	req, err := http.NewRequest(method, endpoint, &buf)
	if err != nil {
		return nil, errors.New("请检查服务地址")
	}
	req.Header.Set("Content-Type", "application/json")
	if protocol == "messages" {
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := (&http.Client{Timeout: 40 * time.Second, CheckRedirect: noRedirect}).Do(req)
	if err != nil {
		return nil, errors.New("连接失败，请检查网络、代理、证书或超时")
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		hint := map[int]string{400: "参数或模型不兼容", 401: "凭据未通过", 403: "访问被拒绝", 404: "地址或模型不存在", 409: "请停止其他轮询器并关闭 webhook", 429: "请求过多或额度不足"}[resp.StatusCode]
		return nil, fmt.Errorf("HTTP %d %s", resp.StatusCode, hint)
	}
	return resp.Body, nil
}

func probe(p a8.Profile, action string) (object, error) {
	p = p.ResolveAuth()
	if err := p.ValidateAPI(); err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(p.Base, "/")
	if action == "models" {
		b, err := call(endpoint+"/models", p.Protocol, p.Key, nil)
		if err != nil {
			return nil, err
		}
		defer b.Close()
		var obj struct{ Data []struct{ ID string } }
		if json.NewDecoder(io.LimitReader(b, 4<<20)).Decode(&obj) != nil || len(obj.Data) == 0 {
			return nil, errors.New("未返回模型列表，可手动填写")
		}
		var list []string
		for _, m := range obj.Data {
			if m.ID != "" && len(m.ID) < 160 {
				list = append(list, m.ID)
			}
		}
		return object{"models": list}, nil
	}
	if p.Model == "" {
		return nil, errors.New("请填写模型 ID")
	}
	prompt := "Reply with OK."
	input := object{"type": "object", "properties": object{}, "additionalProperties": false}
	fn := object{"name": "a8_ping", "description": "Connectivity check only", "parameters": input}
	tools := action == "tools"
	if tools {
		prompt = "Call a8_ping once, do not write text."
	}
	payload := object{"model": p.Model, "stream": true}
	switch p.Protocol {
	case "responses":
		endpoint += "/responses"
		payload["input"] = []object{{"role": "user", "content": prompt}}
		payload["store"] = false
		if tools {
			fn["type"] = "function"
			payload["tools"] = []object{fn}
		}
	case "chat":
		endpoint += "/chat/completions"
		payload["messages"] = []object{{"role": "user", "content": prompt}}
		if tools {
			payload["tools"] = []object{{"type": "function", "function": fn}}
		}
	case "messages":
		endpoint += "/messages"
		payload["max_tokens"] = 256
		payload["messages"] = []object{{"role": "user", "content": prompt}}
		if tools {
			payload["tools"] = []object{{"name": "a8_ping", "input_schema": input}}
		}
	}
	b, err := call(endpoint, p.Protocol, p.Key, payload)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	s := bufio.NewScanner(io.LimitReader(b, 4<<20))
	s.Buffer(make([]byte, 65536), 2<<20)
	for s.Scan() {
		if !strings.HasPrefix(s.Text(), "data:") {
			continue
		}
		var ev struct {
			Type                string
			Item, Content_block struct{ Type, Name, Text string }
			Delta               json.RawMessage
			Choices             []struct {
				Delta struct {
					Content    string
					Tool_calls []struct{ Function struct{ Name string } }
				}
			}
		}
		if json.Unmarshal([]byte(strings.TrimSpace(s.Text()[5:])), &ev) != nil {
			continue
		}
		if ev.Type == "error" || ev.Type == "response.failed" {
			return nil, errors.New("中转站返回错误事件，请核对协议、模型及余额")
		}
		hit := false
		switch p.Protocol {
		case "responses":
			var delta string
			json.Unmarshal(ev.Delta, &delta)
			hit = (!tools && ev.Type == "response.output_text.delta" && delta != "") || (tools && ev.Item.Type == "function_call" && ev.Item.Name == "a8_ping")
		case "messages":
			var delta struct{ Text string }
			json.Unmarshal(ev.Delta, &delta)
			hit = (!tools && delta.Text != "") || (tools && ev.Content_block.Type == "tool_use" && ev.Content_block.Name == "a8_ping")
		case "chat":
			for _, c := range ev.Choices {
				if !tools && c.Delta.Content != "" {
					hit = true
				}
				for _, t := range c.Delta.Tool_calls {
					if tools && t.Function.Name == "a8_ping" {
						hit = true
					}
				}
			}
		}
		if hit {
			return object{"message": map[bool]string{true: "收到 a8_ping 工具调用事件，未执行本地工具", false: "已收到有效的流式文本增量"}[tools]}, nil
		}
	}
	return nil, errors.New("没有收到预期的流式事件，请核对中转站支持的协议")
}
func telegram(token, method string, params object, out any) error {
	if !a8.CheckToken(token) {
		return errors.New("Bot Token 格式不正确")
	}
	b, err := call("https://api.telegram.org/bot"+token+"/"+method, "", "", params)
	if err != nil {
		return err
	}
	defer b.Close()
	var v struct {
		OK     bool
		Result json.RawMessage
	}
	if json.NewDecoder(io.LimitReader(b, 4<<20)).Decode(&v) != nil || !v.OK || json.Unmarshal(v.Result, out) != nil {
		return errors.New("Telegram 响应无效")
	}
	return nil
}
func findUser(token, code string) (string, error) {
	var updates []struct {
		Update_id int64
		Message   struct {
			Text string
			From struct {
				ID     int64
				Is_bot bool
			}
			Chat struct {
				ID   int64
				Type string
			}
		}
	}
	if err := telegram(token, "getUpdates", object{"timeout": 2, "limit": 100}, &updates); err != nil {
		return "", err
	}
	for _, update := range updates {
		m := update.Message
		if m.Text == code && m.Chat.Type == "private" && !m.From.Is_bot && m.From.ID > 0 && m.Chat.ID == m.From.ID {
			var discarded json.RawMessage
			if err := telegram(token, "getUpdates", object{"offset": update.Update_id + 1, "limit": 1}, &discarded); err != nil {
				return "", err
			}
			return fmt.Sprint(m.From.ID), nil
		}
	}
	return "", errors.New("未找到私聊配对码，请发给指定 Bot 后重试。请使用专用新 Bot")
}

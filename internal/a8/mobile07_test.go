package a8_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	_ "github.com/chenhg5/cc-connect/agent/acp"
	_ "github.com/chenhg5/cc-connect/agent/claudecode"
	"github.com/chenhg5/cc-connect/internal/a8"
)

func TestA8TelegramAssistants(t *testing.T) {
	for _, mode := range []string{"dsh", "claudecode"} {
		t.Run(mode, func(t *testing.T) {
			if os.Getenv(map[string]string{"dsh": "A8_TEST_DSH", "claudecode": "A8_TEST_CLAUDE"}[mode]) == "" {
				t.Skip("requires local CLI")
			}
			for _, entry := range os.Environ() {
				k, _, _ := strings.Cut(entry, "=")
				for _, prefix := range []string{"CLAUDE", "ANTHROPIC", "DEEPSEEK", "DSH_"} {
					if strings.HasPrefix(k, prefix) {
						t.Setenv(k, "")
					}
				}
			}
			checkTelegramAgent(t, mode)
		})
	}
}

func mobileProfile(t *testing.T, x *a8.Envelope, mode string) {
	x.Active.Agent = mode
	x.StateDir = t.TempDir()
	x.Active.Auth = "custom"
	if mode == "dsh" {
		bin, err := exec.LookPath("node")
		if err != nil {
			t.Fatal(err)
		}
		x.Binary = bin
		x.Prefix = []string{os.Getenv("A8_TEST_DSH")}
		x.Active.Protocol = "chat"
		x.Active.Model = "test-m"
	} else {
		x.Binary = os.Getenv("A8_TEST_CLAUDE")
		x.Active.Protocol = "messages"
		x.Active.Model = "claude-sonnet-4-6"
	}
}

func mobileResponse(t *testing.T, mode, key, reply string, ready <-chan struct{}, w http.ResponseWriter, r *http.Request) bool {
	var q struct {
		Model    string
		Stream   bool
		Messages json.RawMessage
	}
	raw, _ := io.ReadAll(r.Body)
	if r.Method != "POST" || json.Unmarshal(raw, &q) != nil || !bytes.Contains(q.Messages, []byte("mobile-task-proof")) {
		w.WriteHeader(404)
		return false
	}
	valid := r.URL.Path == "/v1/chat/completions" && q.Model == "test-m" && r.Header.Get("Authorization") == "Bearer "+key
	if mode == "claudecode" {
		valid = r.URL.Path == "/v1/messages" && q.Model == "claude-sonnet-4-6" && r.Header.Get("X-Api-Key") == key
	}
	if !valid || !q.Stream || bytes.Contains(q.Messages, []byte("blocked-fixture")) {
		t.Error("unexpected protocol, credentials or content")
		w.WriteHeader(400)
		return false
	}
	select {
	case <-ready:
	case <-r.Context().Done():
		return false
	case <-time.After(12 * time.Second):
		t.Error("no task card before completion")
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if mode == "dsh" {
		for _, c := range []string{fmt.Sprintf(`{"index":0,"delta":{"role":"assistant","content":%q},"finish_reason":null}`, reply), `{"index":0,"delta":{},"finish_reason":"stop"}`} {
			fmt.Fprintf(w, "data: {\"id\":\"chatcmpl-test\",\"object\":\"chat.completion.chunk\",\"created\":1700000000,\"model\":\"test-m\",\"choices\":[%s]}\n\n", c)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	} else {
		emit := func(typ, data string) { fmt.Fprintf(w, "event: %s\ndata: {\"type\":%q,%s}\n\n", typ, typ, data) }
		emit("message_start", fmt.Sprintf(`"message":{"id":"msg_mobile","type":"message","role":"assistant","model":%q,"content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":20,"output_tokens":1}}`, q.Model))
		emit("content_block_start", `"index":0,"content_block":{"type":"text","text":""}`)
		emit("content_block_delta", fmt.Sprintf(`"index":0,"delta":{"type":"text_delta","text":%q}`, reply))
		emit("content_block_stop", `"index":0`)
		emit("message_delta", `"delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":12}`)
		emit("message_stop", `"usage":{"output_tokens":12}`)
	}
	return true
}

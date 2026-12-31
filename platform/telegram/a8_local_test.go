package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/core"
	"github.com/go-telegram/bot/models"
)

func localPlatform(t *testing.T, endpoint string) *Platform {
	t.Helper()
	raw, err := New(map[string]any{"a8": true, "allow_from": "7", "token": "token", "a8_local_url": endpoint, "a8_local_dir": t.TempDir(), "a8_project_dir": t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	p := raw.(*Platform)
	t.Cleanup(func() { p.Stop() })
	return p
}
func TestA8LocalAPIAndStreaming(t *testing.T) {
	const incomingSize = 21 << 20
	const outgoingSize = 51 << 20
	receipt := make(chan string, 2)
	var path atomic.Value
	var polls, uploads, rich, edits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bottoken/getMe":
			fmt.Fprint(w, `{"ok":true,"result":{"id":42,"is_bot":true,"username":"example"}}`)
			return
		case "/bottoken/getUpdates":
			io.Copy(io.Discard, r.Body)
			if polls.Add(1) == 1 {
				fmt.Fprintf(w, `{"ok":true,"result":[{"update_id":10,"message":{"message_id":15,"from":{"id":7},"chat":{"type":"private","id":7},"caption":"not a prompt","document":{"file_id":"doc","file_name":"../../archive.zip","file_size":%d}}}]}`, incomingSize)
			} else {
				select {
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
					fmt.Fprint(w, `{"ok":true,"result":[]}`)
				}
			}
			return
		case "/bottoken/getFile":
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": models.File{FileID: "doc", FilePath: path.Load().(string), FileSize: incomingSize}})
			return
		case "/bottoken/sendMessage":
			if err := r.ParseMultipartForm(1 << 16); err != nil {
				t.Error(err)
				return
			}
			if r.FormValue("chat_id") != "7" {
				t.Error("wrong chat")
			}
			receipt <- r.FormValue("text")
		case "/bottoken/sendDocument":
			m, err := r.MultipartReader()
			if err != nil {
				t.Error(err)
				return
			}
			var size int64
			for {
				field, err := m.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Error(err)
					return
				}
				if field.FormName() == "document" {
					if field.FileName() != "out.zip" {
						t.Errorf("filename: %s", field.FileName())
					}
					size, err = io.Copy(io.Discard, field)
					if err != nil {
						t.Error(err)
						return
					}
				} else if field.FormName() == "chat_id" {
					v, _ := io.ReadAll(field)
					if string(v) != "7" {
						t.Error("wrong recipient")
					}
				}
			}
			if size != outgoingSize {
				t.Errorf("uploaded %d", size)
			}
			uploads.Add(1)
		case "/bottoken/sendRichMessage":
			rich.Add(1)
		case "/bottoken/editMessageText":
			edits.Add(1)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":12}}`)
	}))
	defer server.Close()
	p := localPlatform(t, server.URL)
	defer p.Stop()
	path.Store(filepath.Join(p.local.data.Name(), "archive"))
	sparseFile(t, path.Load().(string), incomingSize)
	var dispatched atomic.Int64
	if err := p.Start(func(core.Platform, *core.Message) { dispatched.Add(1) }); err != nil {
		t.Fatal(err)
	}
	select {
	case msg := <-receipt:
		if !strings.Contains(msg, a8Inbox) || !strings.Contains(msg, "未发送给助手") {
			t.Fatal(msg)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for local receipt")
	}
	if dispatched.Load() != 0 {
		t.Fatal("large attachment forwarded to agent")
	}
	entries, err := os.ReadDir(filepath.Join(p.local.project.Name(), a8Inbox))
	if err != nil || len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), "_archive.zip") {
		t.Fatalf("inbox: %v %v", entries, err)
	}
	info, err := entries[0].Info()
	if err != nil || info.Size() != incomingSize {
		t.Fatal("wrong saved size")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := p.sendRichMessage(ctx, 7, 0, 0, "test", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := p.editRichMessage(ctx, 7, 12, "test", nil); err != nil {
		t.Fatal(err)
	}
	out := sparseFile(t, filepath.Join(p.local.project.Name(), "out.zip"), outgoingSize)
	for _, key := range []string{"telegram:8:8", "telegram:7:8", "telegram:7", "telegram:7:0:7", "telegram:7:1:9", "other:7:7"} {
		if err := p.A8SendLargeFile(ctx, key, out, "out.zip"); err == nil {
			t.Fatal("accepted", key)
		}
	}
	if err := p.A8SendLargeFile(ctx, "telegram:7:7", out, "../out.zip"); err != nil {
		t.Fatal(err)
	}
	if uploads.Load() != 1 || rich.Load() != 1 || edits.Load() != 1 {
		t.Fatal("missing or duplicate API calls")
	}
}

func sparseFile(t *testing.T, path string, n int64) *os.File {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if err = f.Truncate(n); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestA8LocalConfigurationAndRedirect(t *testing.T) {
	for _, endpoint := range []string{"http://localhost:9011", "http://127.0.0.1:0", "http://127.0.0.1:65536", "https://example.com", "http://127.0.0.1:80/", "http://127.0.0.1:80@example.com"} {
		if _, err := New(map[string]any{"a8": true, "allow_from": "7", "token": "x", "a8_local_url": endpoint, "a8_local_dir": t.TempDir(), "a8_project_dir": t.TempDir()}); err == nil {
			t.Error("accepted", endpoint)
		}
	}
	var followed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/forbidden" {
			followed.Store(true)
			return
		}
		http.Redirect(w, r, "/forbidden", http.StatusFound)
	}))
	defer server.Close()
	p := localPlatform(t, server.URL)
	if _, _, _, err := p.local.newBot("x", nil, nil); err == nil {
		t.Fatal("redirect accepted by SDK")
	}
	if _, err := p.sendRichMessage(context.Background(), 7, 0, 0, "test", nil); err == nil {
		t.Fatal("redirect accepted by raw client")
	}
	if followed.Load() {
		t.Fatal("redirect followed")
	}
	plain, err := New(map[string]any{"token": "x", "allow_from": "7"})
	if err != nil || plain.(*Platform).A8OwnerID() != "" || plain.(*Platform).apiBase() != "https://api.telegram.org" {
		t.Fatal("default changed")
	}
}
func TestA8LocalBoundaries(t *testing.T) {
	p := localPlatform(t, "http://127.0.0.1:9988")
	l := p.local
	ctx := context.Background()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	small := filepath.Join(l.data.Name(), "small.txt")
	for _, file := range []string{small, outside} {
		if err := os.WriteFile(file, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data, msg, err := l.receive(ctx, &models.File{FilePath: small}, "small.txt", 4, false)
	if err != nil || msg != "" || string(data) != "test" {
		t.Fatal("small file flow", msg, err)
	}
	for _, name := range []string{"small.txt", outside, l.data.Name(), small + ":other"} {
		if _, _, err = l.receive(ctx, &models.File{FilePath: name}, "bad", 0, false); err == nil {
			t.Fatal("accepted", name)
		}
	}
	if _, _, err = l.receive(ctx, &models.File{FilePath: small}, "bad", 5, false); err == nil {
		t.Fatal("mismatched size accepted")
	}
	if _, err = l.save(ctx, strings.NewReader("truncated"), "file.zip", 100); err == nil {
		t.Fatal("truncation accepted")
	}
	files, err := os.ReadDir(filepath.Join(l.project.Name(), a8Inbox))
	if err != nil || len(files) > 0 {
		t.Fatal("partial file left behind")
	}
	if a8FileName("..\\..\\bad\nname:stream") != "bad_name_stream" {
		t.Fatal("unsafe filename")
	}
	if err := os.Symlink(outside, filepath.Join(l.data.Name(), "link")); err == nil {
		if _, err = l.source(filepath.Join(l.data.Name(), "link")); err == nil {
			t.Fatal("link accepted")
		}
	}
	tooBig := sparseFile(t, filepath.Join(l.data.Name(), "big"), a8LocalLimit+1)
	if _, _, err = l.receive(ctx, &models.File{FilePath: tooBig.Name()}, "big", 0, false); err == nil {
		t.Fatal("oversize read")
	}
	p.bot = newStubTelegramBot()
	if err := p.A8SendLargeFile(ctx, "telegram:7:7", tooBig, "big"); err == nil {
		t.Fatal("oversize upload")
	}
	if err := tooBig.Truncate(a8LocalLimit); err != nil {
		t.Fatal(err)
	}
	if err := p.A8SendLargeFile(ctx, "telegram:7:7", tooBig, "big"); err != nil {
		t.Fatal("upper limit", err)
	}
}

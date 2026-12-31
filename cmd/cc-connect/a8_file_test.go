package main

import (
	"context"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type a8FileStub chan string

func (c a8FileStub) A8SendLargeFile(_ context.Context, session string, f *os.File, name string) error {
	b, e := io.ReadAll(io.NewSectionReader(f, 0, 80))
	c <- session + "/" + name + "/" + string(b)
	return e
}
func TestA8Document(t *testing.T) {
	const owner = "telegram:123:123"
	stub := make(a8FileStub, 2)
	handler := a8DocumentHandler(stub, "项目", owner, "private")
	for _, tc := range []struct {
		session, key, name string
		size               int64
		status             int
	}{
		{owner, "", "a.txt", 3, 403}, {"telegram:4:4", "private", "a.txt", 3, 403},
		{owner, "private", "../out", 3, 403}, {owner, "private", "a", a8MaxFile + 1, 413},
		{owner, "private", "a", 5, 400},
	} {
		q := url.Values{"name": {tc.name}, "session": {tc.session}, "project": {"项目"}}
		r := httptest.NewRequest("POST", "/document?"+q.Encode(), strings.NewReader("abc"))
		r.Header.Set("Authorization", "Bearer "+tc.key)
		r.ContentLength = tc.size
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || len(stub) != 0 {
			t.Fatal("unexpected result", tc, w.Code)
		}
	}
	srv := httptest.NewServer(handler)
	defer srv.Close()
	_, port, _ := strings.Cut(srv.Listener.Addr().String(), ":")
	root := t.TempDir()
	for k, v := range map[string]string{"A8_DOCUMENT_ROOT": root, "A8_DOCUMENT_KEY": "private", "A8_DOCUMENT_PORT": port, "CC_SESSION_KEY": owner, "CC_PROJECT": "项目"} {
		t.Setenv(k, v)
	}
	file := filepath.Join(root, "测试.zip")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := sendA8Document(file); err != nil {
		t.Fatal(err)
	}
	if <-stub != "telegram:123:123/测试.zip/data" {
		t.Fatal("wrong content")
	}
	outside := filepath.Join(t.TempDir(), "other")
	os.WriteFile(outside, []byte("outside"), 0600)
	if sendA8Document(outside) == nil {
		t.Fatal("outside accepted")
	}
	link := filepath.Join(root, "link")
	if os.Symlink(outside, link) == nil && sendA8Document(link) == nil {
		t.Fatal("link outside accepted")
	}
}

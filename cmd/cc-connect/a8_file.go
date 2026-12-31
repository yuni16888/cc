package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// In local Bot API mode send a single document without JSON/Base64. The
// caller opens the document with its own access rights. The bridge never
// interprets a request as a host path. One transfer at a time limits disk use.
const a8MaxFile = 2000 << 20

type a8DocumentSender interface {
	A8SendLargeFile(context.Context, string, *os.File, string) error
}

func startA8Transfer(done <-chan struct{}, project string, opts map[string]any, platform any) error {
	tg, ok := platform.(a8DocumentSender)
	owner, _ := opts["allow_from"].(string)
	root, _ := opts["a8_project_dir"].(string)
	if !ok || owner == "" || !filepath.IsAbs(root) {
		return errors.New("invalid configuration")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	key := rand.Text()
	handler := a8DocumentHandler(tg, project, "telegram:"+owner+":"+owner, key)
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Hour, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	for k, v := range map[string]string{"A8_DOCUMENT_KEY": key, "A8_DOCUMENT_PORT": strconv.Itoa(ln.Addr().(*net.TCPAddr).Port), "A8_DOCUMENT_ROOT": root} {
		if err = os.Setenv(k, v); err != nil {
			ln.Close()
			return err
		}
	}
	go server.Serve(ln)
	go func() { <-done; server.Close() }()
	return nil
}
func a8DocumentHandler(tg a8DocumentSender, project, session, key string) http.Handler {
	slot := make(chan struct{}, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key == "" || r.Method != "POST" || r.URL.Path != "/document" || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) != 1 {
			http.Error(w, "拒绝访问", 403)
			return
		}
		q := r.URL.Query()
		if q.Get("project") != project || q.Get("session") != session || !filepath.IsLocal(q.Get("name")) || filepath.Base(q.Get("name")) != q.Get("name") {
			http.Error(w, "仅允许已绑定私聊与当前项目", 403)
			return
		}
		if r.ContentLength <= 0 || r.ContentLength > a8MaxFile {
			http.Error(w, "大小不符合限制", 413)
			return
		}
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		default:
			http.Error(w, "正在发送其他文件", 429)
			return
		}
		f, err := os.CreateTemp("", "a8-document-*")
		if err != nil {
			http.Error(w, "临时目录不可写", 500)
			return
		}
		defer os.Remove(f.Name())
		defer f.Close()
		if n, e := io.Copy(f, io.LimitReader(r.Body, r.ContentLength)); e != nil || n != r.ContentLength {
			http.Error(w, "传输不完整，请检查磁盘空间", 400)
			return
		}
		if err = tg.A8SendLargeFile(r.Context(), session, f, q.Get("name")); err != nil {
			http.Error(w, "Telegram 文件发送失败", 502)
			return
		}
		w.WriteHeader(200)
	})
}
func sendA8Document(path string) error {
	port, err := strconv.ParseUint(os.Getenv("A8_DOCUMENT_PORT"), 10, 16)
	root := os.Getenv("A8_DOCUMENT_ROOT")
	if err != nil || port == 0 || !filepath.IsAbs(root) {
		return errors.New("本地文件组件未就绪")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || !filepath.IsLocal(rel) {
		return errors.New("文件必须在当前授权项目内")
	}
	f, err := os.OpenInRoot(root, rel)
	if err != nil {
		return errors.New("无法打开项目文件")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > a8MaxFile {
		return errors.New("请选择不超过 2000 MB 的非空普通文件")
	}
	q := url.Values{"name": {filepath.Base(rel)}, "session": {os.Getenv("CC_SESSION_KEY")}, "project": {os.Getenv("CC_PROJECT")}}
	req, err := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/document?", port)+q.Encode(), io.NewSectionReader(f, 0, info.Size()))
	if err != nil {
		return err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Authorization", "Bearer "+os.Getenv("A8_DOCUMENT_KEY"))
	client := http.Client{Timeout: 2 * time.Hour, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("文件服务未响应，请检查连接")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("发送失败，状态码 %d", resp.StatusCode)
	}
	return nil
}

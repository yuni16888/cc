package telegram

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/chenhg5/cc-connect/core"
	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const (
	a8CloudDownload = 20 << 20
	a8CloudUpload   = 50 << 20
	a8LocalLimit    = 2000 << 20
	a8Inbox         = "A8收件箱"
)

// Pin both directory handles at configuration time. File paths returned by
// --local are never used as URLs and cannot escape either os.Root.
type a8LocalAPI struct {
	endpoint         string
	ctx              context.Context
	cancel           context.CancelFunc
	data, project    *os.Root
	slots            chan struct{}
	client, transfer *http.Client
}

func a8LocalOptions(opts map[string]any, owner *a8Private, client *http.Client) (*a8LocalAPI, error) {
	raw, configured := opts["a8_local_url"]
	if !configured || raw == "" {
		return nil, nil
	}
	endpoint, _ := raw.(string)
	const prefix = "http://127.0.0.1:"
	port, err := strconv.Atoi(strings.TrimPrefix(endpoint, prefix))
	if owner == nil || err != nil || port < 1 || port > 65535 || endpoint != prefix+strconv.Itoa(port) || client.Transport != nil {
		return nil, errors.New("telegram: A8 local mode requires a private loopback endpoint without a proxy")
	}
	data, _ := opts["a8_local_dir"].(string)
	project, _ := opts["a8_project_dir"].(string)
	for _, dir := range []string{data, project} {
		if !filepath.IsAbs(dir) || filepath.Dir(filepath.Clean(dir)) == filepath.Clean(dir) || strings.HasPrefix(filepath.ToSlash(dir), "//") {
			return nil, errors.New("telegram: expected absolute local subdirectories")
		}
	}
	root, err := os.OpenRoot(data)
	if err != nil {
		return nil, errors.New("telegram: local storage directory unavailable")
	}
	dest, err := os.OpenRoot(project)
	if err != nil {
		root.Close()
		return nil, errors.New("telegram: project directory unavailable")
	}
	// Do not inherit a system HTTP proxy. The same restriction covers the
	// SDK, raw rich-message calls and long-running file transfers.
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	client.Transport = &http.Transport{IdleConnTimeout: 90 * time.Second, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != strings.TrimPrefix(endpoint, "http://") {
			return nil, errors.New("telegram: local endpoint mismatch")
		}
		return dialer.DialContext(ctx, network, address)
	}}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("telegram: redirect forbidden") }
	transfer := *client
	transfer.Timeout = 2 * time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	return &a8LocalAPI{ctx: ctx, cancel: cancel, endpoint: endpoint, data: root, project: dest, client: client, transfer: &transfer, slots: make(chan struct{}, 2)}, nil
}
func (l *a8LocalAPI) close() {
	if l == nil {
		return
	}
	l.cancel()
	l.data.Close()
	l.project.Close()
	l.client.CloseIdleConnections()
}
func (l *a8LocalAPI) Do(req *http.Request) (*http.Response, error) {
	switch filepath.Base(req.URL.Path) {
	case "getFile", "sendDocument":
		return l.transfer.Do(req)
	}
	return l.client.Do(req)
}
func (l *a8LocalAPI) newBot(token string, handler func(context.Context, *models.Update), _ *http.Client) (telegramBot, *models.User, func(context.Context), error) {
	return newBotAt(token, handler, l, l.endpoint)
}
func (p *Platform) apiBase() string {
	if p.local != nil {
		return p.local.endpoint
	}
	return "https://api.telegram.org"
}

// Local large transfers never enter the ordinary attachment/agent pipeline.
// Bound concurrency so polling remains responsive to approvals and /stop.
func (p *Platform) attachment(ctx context.Context, rc replyContext, id, name string, size int64, saveOnly bool) ([]byte, bool) {
	if p.local == nil {
		data, err := p.downloadFile(id)
		if err != nil {
			slog.Error("telegram: download failed", "error", core.SafeError(err, p.token))
		}
		return data, err == nil
	}
	if !p.A8PrivateUpdate(rc, false) {
		return nil, false
	}
	bot, err := p.connectedBot("local attachment")
	if err != nil {
		return nil, false
	}
	notify := func(text string) {
		_, err := bot.SendMessage(ctx, &tgbot.SendMessageParams{ChatID: rc.chatID, MessageThreadID: rc.threadID, Text: text, LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: tgbot.True()}})
		if err != nil {
			slog.Warn("telegram: local file receipt unavailable")
		}
	}
	if size > a8LocalLimit {
		notify("文件超过本地模式的 2000 MB 限制。")
		return nil, false
	}
	fetch := func() ([]byte, bool) {
		ref, err := bot.GetFile(ctx, &tgbot.GetFileParams{FileID: id})
		if err != nil || ref == nil {
			notify("获取附件失败，请检查本地 Telegram 服务后重试。")
			return nil, false
		}
		data, receipt, err := p.local.receive(ctx, ref, name, size, saveOnly)
		if err != nil {
			notify("接收失败，请检查文件大小、磁盘空间和本地目录权限。")
			return nil, false
		}
		if receipt != "" {
			notify(receipt)
			return nil, false
		}
		return data, true
	}
	if size > a8CloudDownload || saveOnly {
		select {
		case p.local.slots <- struct{}{}:
			go func() { defer func() { <-p.local.slots }(); fetch() }()
		default:
			notify("正在接收其他文件，请稍后重发。")
		}
		return nil, false
	}
	return fetch()
}

func (l *a8LocalAPI) receive(ctx context.Context, ref *models.File, name string, declared int64, saveOnly bool) ([]byte, string, error) {
	src, err := l.source(filepath.FromSlash(ref.FilePath))
	if err != nil {
		return nil, "", err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > a8LocalLimit || ref.FileSize > 0 && ref.FileSize != info.Size() || declared > 0 && declared != info.Size() {
		return nil, "", errors.New("invalid local attachment size or type")
	}
	n := info.Size()
	if !saveOnly && n <= a8CloudDownload {
		data := make([]byte, int(n))
		_, err = io.ReadFull(src, data)
		return data, "", err
	}
	path, err := l.save(ctx, src, name, n)
	if err != nil {
		return nil, "", err
	}
	return nil, fmt.Sprintf("附件已保存至项目 · %.2f MB\n%s\n文件和附言未发送给助手。", float64(n)/(1<<20), path), nil
}

func (l *a8LocalAPI) source(path string) (*os.File, error) {
	rel, err := filepath.Rel(l.data.Name(), path)
	if err != nil || !filepath.IsAbs(path) || !filepath.IsLocal(rel) || strings.Contains(rel, ":") || rel == "." {
		return nil, errors.New("invalid local storage path")
	}
	// Lstat rejects links (even to files inside the storage directory) and
	// special files. Open under os.Root enforces containment during lookup.
	for part := rel; part != "."; part = filepath.Dir(part) {
		info, err := l.data.Lstat(part)
		if err != nil || part == rel && !info.Mode().IsRegular() || part != rel && !info.IsDir() {
			return nil, errors.New("invalid local storage entry")
		}
	}
	return l.data.Open(rel)
}

func a8FileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" || len(name) > 210 {
		return "attachment.bin"
	}
	return name
}

func (l *a8LocalAPI) save(ctx context.Context, src io.Reader, name string, n int64) (string, error) {
	if err := l.project.Mkdir(a8Inbox, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	info, err := l.project.Lstat(a8Inbox)
	if err != nil || !info.IsDir() {
		return "", errors.New("invalid inbox")
	}
	inbox, err := l.project.OpenRoot(a8Inbox)
	if err != nil {
		return "", err
	}
	defer inbox.Close()
	base := rand.Text()[:12] + "_" + a8FileName(name)
	dest, err := inbox.OpenFile(base, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, err = io.CopyN(dest, &a8CancellableReader{ctx, src}, n)
	if closeErr := dest.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		inbox.Remove(base)
		return "", err
	}
	return filepath.Join(a8Inbox, base), nil
}

type a8CancellableReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *a8CancellableReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// A8SendLargeFile receives an already-authorized open handle. The caller
// owns it. go-telegram/bot v1.20 streams multipart via io.Pipe and io.Copy.
// SectionReader bounds the upload even if another process appends to it.
func (p *Platform) A8SendLargeFile(ctx context.Context, sessionKey string, file *os.File, name string) error {
	if !p.A8Enabled() || file == nil {
		return errors.New("未授权的文件发送请求")
	}
	raw, err := p.ReconstructReplyCtx(sessionKey)
	if err != nil {
		return errors.New("无效会话")
	}
	rc := raw.(replyContext)
	if rc.threadID < 0 || sessionKey != p.buildSessionKey(p.a8.owner, rc.threadID, p.a8.owner) {
		return errors.New("仅支持已绑定的私人会话")
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("文件为空或无法读取")
	}
	if info.Size() > a8LocalLimit {
		return errors.New("文件超过 2000 MB")
	}
	if p.local == nil && info.Size() > a8CloudUpload {
		return errors.New("超过 50 MB，请先启用本地 Telegram 服务")
	}
	bot, err := p.connectedBot("file transfer")
	if err != nil {
		return err
	}
	if p.local != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(p.local.ctx, cancel)
		defer stop()
	}
	_, err = bot.SendDocument(ctx, &tgbot.SendDocumentParams{ChatID: rc.chatID, MessageThreadID: rc.threadID, Document: &models.InputFileUpload{
		Filename: a8FileName(name), Data: io.NewSectionReader(file, 0, info.Size()),
	}})
	if err != nil {
		return errors.New("文件发送失败，请检查连接或文件大小")
	}
	return nil
}

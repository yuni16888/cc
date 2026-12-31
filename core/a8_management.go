package core

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Keep the existing management API auth and session serializers, but only
// expose the two read-only endpoints used by the local Windows dashboard.
func (m *ManagementServer) StartA8(name string) error {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	h := m.buildHandler(http.NewServeMux())
	m.server = &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/a8/tasks" && r.URL.RawQuery == "" && m.authenticate(r) {
			m.mu.RLock()
			e := m.engines[name]
			m.mu.RUnlock()
			if e == nil {
				http.NotFound(w, r)
				return
			}
			var rows []map[string]any
			e.a8Log.Lock()
			for _, t := range e.a8Log.recent {
				t.mu.Lock()
				rows = append(rows, map[string]any{"agent": t.agent, "session": t.session, "start": t.start, "phase": t.phase, "calls": t.calls, "usage": t.usage})
				t.mu.Unlock()
			}
			e.a8Log.Unlock()
			json.NewEncoder(w).Encode(rows)
			return
		}
		if r.Method != "GET" || r.URL.RawQuery != "" || (r.URL.Path != "/api/v1/projects" && r.URL.EscapedPath() != "/api/v1/projects/"+url.PathEscape(name)+"/sessions") {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})}
	go m.server.Serve(l)
	fmt.Printf("A8:%s:addr:%s\n", m.token, l.Addr())
	return nil
}

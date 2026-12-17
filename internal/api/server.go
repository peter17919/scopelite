package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strconv"
	"strings"

	"scopelite/internal/engine"
	"scopelite/internal/scheduler"
	"scopelite/internal/store"
)

// Server is the HTTP API + embedded SPA handler.
type Server struct {
	st      *store.Store
	mgr     *engine.Manager
	secret  []byte
	dist    fs.FS
	mux     *http.ServeMux
	version string
	sched   *scheduler.Scheduler
}

// New builds the API server. dist may be nil (API-only tests).
func New(st *store.Store, mgr *engine.Manager, dist fs.FS, version string) (*Server, error) {
	secret, err := st.GetSetting("session_secret")
	if err != nil {
		return nil, err
	}
	if secret == "" {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		secret = hex.EncodeToString(b)
		if err := st.SetSetting("session_secret", secret); err != nil {
			return nil, err
		}
	}
	s := &Server{
		st: st, mgr: mgr, secret: []byte(secret), dist: dist, mux: http.NewServeMux(),
		version: version, sched: scheduler.New(st, mgr),
	}
	s.routes()
	return s, nil
}

// StartScheduler starts the background due-plan loop. Tests that only need the
// HTTP API intentionally never call this.
func (s *Server) StartScheduler() { s.sched.Start() }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.version})
	})

	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/auth/me", s.handleMe)
	s.mux.HandleFunc("POST /api/auth/password", s.auth(s.handleChangePassword))

	s.mux.HandleFunc("GET /api/overview", s.auth(s.handleOverview))

	s.mux.HandleFunc("GET /api/mcp/meta", s.auth(s.handleMCPMeta))
	s.mux.HandleFunc("GET /api/mcp/keys", s.auth(s.handleListAPIKeys))
	s.mux.HandleFunc("POST /api/mcp/keys", s.auth(s.handleCreateAPIKey))
	s.mux.HandleFunc("DELETE /api/mcp/keys/{id}", s.auth(s.handleDeleteAPIKey))
	s.mux.HandleFunc("POST /mcp", s.handleMCPRPC)
	s.mux.HandleFunc("GET /mcp", s.handleMCPGet)
	s.mux.HandleFunc("DELETE /mcp", s.handleMCPDelete)

	s.mux.HandleFunc("GET /api/enterprises", s.auth(s.handleListEnterprises))
	s.mux.HandleFunc("POST /api/enterprises", s.auth(s.handleCreateEnterprise))
	s.mux.HandleFunc("PUT /api/enterprises/{id}", s.auth(s.handleUpdateEnterprise))
	s.mux.HandleFunc("DELETE /api/enterprises/{id}", s.auth(s.handleDeleteEnterprise))
	s.mux.HandleFunc("GET /api/enterprises/{id}/tree", s.auth(s.handleEnterpriseTree))
	s.mux.HandleFunc("POST /api/enterprises/{id}/roots", s.auth(s.handleAddRoots))
	s.mux.HandleFunc("DELETE /api/enterprises/{id}/roots/{rootId}", s.auth(s.handleDeleteRoot))
	s.mux.HandleFunc("GET /api/hierarchy/root", s.auth(s.handleRootHierarchy))

	s.mux.HandleFunc("GET /api/assets", s.auth(s.handleListAssets))
	s.mux.HandleFunc("POST /api/assets", s.auth(s.handleCreateAsset))
	s.mux.HandleFunc("POST /api/assets/batch-delete", s.auth(s.handleBatchDeleteAssets))
	s.mux.HandleFunc("GET /api/assets/{id}", s.auth(s.handleGetAsset))
	s.mux.HandleFunc("DELETE /api/assets/{id}", s.auth(s.handleDeleteAsset))

	s.mux.HandleFunc("GET /api/schedules", s.auth(s.handleListSchedules))
	s.mux.HandleFunc("POST /api/schedules", s.auth(s.handleCreateSchedule))
	s.mux.HandleFunc("PUT /api/schedules/{id}", s.auth(s.handleUpdateSchedule))
	s.mux.HandleFunc("DELETE /api/schedules/{id}", s.auth(s.handleDeleteSchedule))
	s.mux.HandleFunc("POST /api/schedules/{id}/toggle", s.auth(s.handleToggleSchedule))
	s.mux.HandleFunc("POST /api/schedules/{id}/run", s.auth(s.handleRunSchedule))

	s.mux.HandleFunc("GET /api/tasks", s.auth(s.handleListTasks))
	s.mux.HandleFunc("POST /api/tasks", s.auth(s.handleCreateTask))
	s.mux.HandleFunc("GET /api/tasks/{id}", s.auth(s.handleGetTask))
	s.mux.HandleFunc("DELETE /api/tasks/{id}", s.auth(s.handleDeleteTask))
	s.mux.HandleFunc("POST /api/tasks/{id}/stop", s.auth(s.handleStopTask))
	s.mux.HandleFunc("POST /api/tasks/{id}/restart", s.auth(s.handleRestartTask))

	s.mux.HandleFunc("GET /api/templates", s.auth(s.handleListTemplates))
	s.mux.HandleFunc("POST /api/templates", s.auth(s.handleCreateTemplate))
	s.mux.HandleFunc("PUT /api/templates/{id}", s.auth(s.handleUpdateTemplate))
	s.mux.HandleFunc("DELETE /api/templates/{id}", s.auth(s.handleDeleteTemplate))

	s.mux.HandleFunc("GET /api/tools", s.auth(s.handleListTools))
	s.mux.HandleFunc("POST /api/tools/{key}/check-path", s.auth(s.handleCheckToolPath))
	s.mux.HandleFunc("GET /api/dictionaries", s.auth(s.handleListDictionaries))
	s.mux.HandleFunc("POST /api/dictionaries", s.auth(s.handleUploadDictionary))
	s.mux.HandleFunc("DELETE /api/dictionaries/{id}", s.auth(s.handleDeleteDictionary))
	s.mux.HandleFunc("PUT /api/tools/{key}", s.auth(s.handleUpdateTool))
	s.mux.HandleFunc("POST /api/tools/{key}/reset", s.auth(s.handleResetTool))

	s.mux.HandleFunc("/", s.serveSPA)
}

// Handler returns the root handler with recovery + security headers.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, rec)
				if strings.HasPrefix(r.URL.Path, "/api") {
					writeError(w, http.StatusInternalServerError, "服务器内部错误")
				} else {
					http.Error(w, "internal server error", http.StatusInternalServerError)
				}
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "no-referrer")
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) serveSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api") {
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	if s.dist == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "." || name == "" {
		name = "index.html"
	}
	if f, err := s.dist.Open(name); err == nil {
		defer f.Close()
		if info, err := f.Stat(); err == nil && !info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			if strings.HasSuffix(name, ".html") {
				w.Header().Set("Cache-Control", "no-cache")
			}
			http.ServeContent(w, r, name, info.ModTime(), f.(io.ReadSeeker))
			return
		}
	}
	// SPA fallback for client-side routes.
	index, err := s.dist.Open("index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer index.Close()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = io.Copy(w, index)
}

// ---------------------------------------------------------------------------
// Small JSON helpers
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return errors.New("请求内容不是有效的 JSON")
	}
	return nil
}

func queryInt(r *http.Request, key string, def int) int {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

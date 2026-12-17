package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"scopelite/internal/engine"
	"scopelite/internal/store"
)

type toolView struct {
	Key              string            `json:"key"`
	Name             string            `json:"name"`
	DisplayName      string            `json:"displayName"`
	Module           string            `json:"module"`
	ModuleLabel      string            `json:"moduleLabel"`
	Description      string            `json:"description"`
	Version          string            `json:"version"`
	Schema           []engine.ParamDef `json:"schema"`
	Values           map[string]any    `json:"values"`
	Enabled          bool              `json:"enabled"`
	SupportsExternal bool              `json:"supportsExternal"`
	ExternalHint     string            `json:"externalHint,omitempty"`
	Mode             string            `json:"mode"`
	Path             string            `json:"path"`
	Args             string            `json:"args"`
	PathExists       bool              `json:"pathExists"`
	UpdatedAt        string            `json:"updatedAt,omitempty"`
}

func (s *Server) toolViews() ([]toolView, error) {
	states, err := s.st.ToolStates()
	if err != nil {
		return nil, err
	}
	out := make([]toolView, 0, len(engine.Tools()))
	for _, def := range engine.Tools() {
		st, found := states[def.Key]
		enabled := true
		values := def.DefaultParams()
		updated := ""
		displayName, description := def.Name, def.Description
		mode, path, args := "builtin", "", ""
		if found {
			enabled = st.Enabled
			updated = st.UpdatedAt
			for k, v := range st.Params {
				values[k] = v
			}
			if strings.TrimSpace(st.DisplayName) != "" {
				displayName = st.DisplayName
			}
			if strings.TrimSpace(st.Description) != "" {
				description = st.Description
			}
			if def.SupportsExternal && st.Mode == "external" {
				mode = "external"
			}
			path, args = st.Path, st.Args
		}
		if normalized, err := def.NormalizeParams(values); err == nil {
			values = normalized
		}
		for _, p := range def.Params {
			if p.Type != "dict" {
				continue
			}
			if v, ok := values[p.Key]; ok {
				values[p.Key] = engine.NormalizeDictID(engine.DictKindForTool(def.Key), fmt.Sprint(v))
			}
		}
		pathExists := false
		if path != "" {
			if stat, err := os.Stat(path); err == nil && !stat.IsDir() {
				pathExists = true
			}
		}
		out = append(out, toolView{
			Key: def.Key, Name: def.Name, DisplayName: displayName, Module: def.Module,
			ModuleLabel: def.ModuleLabel, Description: description, Version: def.Version,
			Schema: def.Params, Values: values, Enabled: enabled,
			SupportsExternal: def.SupportsExternal, ExternalHint: def.ExternalHint,
			Mode: mode, Path: path, Args: args, PathExists: pathExists, UpdatedAt: updated,
		})
	}
	return out, nil
}

func (s *Server) handleListTools(w http.ResponseWriter, r *http.Request) {
	views, err := s.toolViews()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取工具配置失败")
		return
	}
	dicts, err := s.st.ListDictionaries()
	if err != nil {
		dicts = []store.Dictionary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":        views,
		"dictionaries": append(engine.BuiltinDictionaryRows(), dicts...),
	})
}

// validateDictParams makes sure every dict-typed value points at a known dictionary.
func (s *Server) validateDictParams(def *engine.ToolDef, params map[string]any) error {
	for _, p := range def.Params {
		if p.Type != "dict" {
			continue
		}
		value := strings.TrimSpace(fmt.Sprint(params[p.Key]))
		if value == "" {
			return errors.New("请为「" + p.Label + "」选择一个字典")
		}
		if _, ok := engine.LookupBuiltinDict(value); ok {
			continue
		}
		if _, err := s.st.GetDictionary(value); err != nil {
			return errors.New("「" + p.Label + "」引用的字典不存在，请重新选择")
		}
	}
	return nil
}

func (s *Server) handleUpdateTool(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	def, ok := engine.GetTool(key)
	if !ok {
		writeError(w, http.StatusNotFound, "工具不存在")
		return
	}
	var req struct {
		Enabled     *bool          `json:"enabled"`
		DisplayName *string        `json:"displayName"`
		Description *string        `json:"description"`
		Mode        *string        `json:"mode"`
		Path        *string        `json:"path"`
		Args        *string        `json:"args"`
		Params      map[string]any `json:"params"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	states, err := s.st.ToolStates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取工具配置失败")
		return
	}
	current, found := states[key]
	next := store.ToolState{Key: key, Enabled: true, Mode: "builtin", Params: def.DefaultParams()}
	if found {
		next = current
	}
	for k, v := range def.DefaultParams() {
		if _, ok := next.Params[k]; !ok {
			next.Params[k] = v
		}
	}

	if req.Enabled != nil {
		next.Enabled = *req.Enabled
	}
	if req.DisplayName != nil {
		next.DisplayName = strings.TrimSpace(*req.DisplayName)
		if len([]rune(next.DisplayName)) > 40 {
			writeError(w, http.StatusBadRequest, "工具名称不能超过 40 个字符")
			return
		}
	}
	if req.Description != nil {
		next.Description = strings.TrimSpace(*req.Description)
		if len([]rune(next.Description)) > 500 {
			writeError(w, http.StatusBadRequest, "工具描述不能超过 500 个字符")
			return
		}
	}
	if req.Mode != nil {
		mode := strings.TrimSpace(*req.Mode)
		if mode != "external" {
			mode = "builtin"
		}
		if mode == "external" && !def.SupportsExternal {
			writeError(w, http.StatusBadRequest, "该工具当前只支持内置实现")
			return
		}
		next.Mode = mode
	}
	if req.Path != nil {
		next.Path = strings.TrimSpace(*req.Path)
	}
	if req.Args != nil {
		next.Args = strings.TrimSpace(*req.Args)
	}
	if next.Mode == "external" {
		if next.Path == "" {
			writeError(w, http.StatusBadRequest, "使用外部程序时需要填写可执行文件路径")
			return
		}
		if !filepath.IsAbs(next.Path) {
			writeError(w, http.StatusBadRequest, "外部程序路径必须是绝对路径，例如 /usr/local/bin/httpx")
			return
		}
	}
	if req.Params != nil {
		for k, v := range req.Params {
			next.Params[k] = v
		}
	}
	normalized, err := def.NormalizeParams(next.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	next.Params = normalized
	if err := s.validateDictParams(def, normalized); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.st.SaveToolConfig(next); err != nil {
		writeError(w, http.StatusInternalServerError, "保存工具配置失败")
		return
	}
	views, _ := s.toolViews()
	for _, v := range views {
		if v.Key == key {
			writeJSON(w, http.StatusOK, v)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleResetTool(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	def, ok := engine.GetTool(key)
	if !ok {
		writeError(w, http.StatusNotFound, "工具不存在")
		return
	}
	if err := s.st.EnsureTool(key, true, def.DefaultParams()); err != nil {
		writeError(w, http.StatusInternalServerError, "重置工具配置失败")
		return
	}
	st := store.ToolState{Key: key, Enabled: true, Mode: "builtin", Params: def.DefaultParams()}
	if err := s.st.SaveToolConfig(st); err != nil {
		writeError(w, http.StatusInternalServerError, "重置工具配置失败")
		return
	}
	views, _ := s.toolViews()
	for _, v := range views {
		if v.Key == key {
			writeJSON(w, http.StatusOK, v)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleCheckToolPath reports whether a configured binary exists and is executable.
func (s *Server) handleCheckToolPath(w http.ResponseWriter, r *http.Request) {
	if _, ok := engine.GetTool(r.PathValue("key")); !ok {
		writeError(w, http.StatusNotFound, "工具不存在")
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	path := strings.TrimSpace(req.Path)
	if path == "" {
		writeError(w, http.StatusBadRequest, "请输入路径")
		return
	}
	stat, err := os.Stat(path)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"exists": false, "executable": false, "message": "文件不存在"})
		return
	}
	if stat.IsDir() {
		writeJSON(w, http.StatusOK, map[string]any{"exists": true, "executable": false, "message": "这是一个目录"})
		return
	}
	executable := stat.Mode()&0o111 != 0
	msg := "文件存在且可执行"
	if !executable {
		msg = "文件存在但没有执行权限"
	}
	writeJSON(w, http.StatusOK, map[string]any{"exists": true, "executable": executable, "message": msg})
}

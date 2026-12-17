package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"scopelite/internal/engine"
	"scopelite/internal/store"
)

func (s *Server) handleListAssets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	aq := store.AssetQuery{
		Type:     strings.TrimSpace(q.Get("type")),
		Q:        strings.TrimSpace(q.Get("q")),
		Project:  strings.TrimSpace(q.Get("project")),
		Task:     strings.TrimSpace(q.Get("task")),
		Page:     queryInt(r, "page", 1),
		PageSize: queryInt(r, "pageSize", 20),
	}
	if aq.Type == "all" {
		aq.Type = ""
	}
	if aq.Page < 1 {
		aq.Page = 1
	}
	if aq.PageSize < 1 || aq.PageSize > 200 {
		aq.PageSize = 20
	}
	items, total, counts, err := s.st.ListAssets(aq)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询资产失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "counts": counts, "page": aq.Page, "pageSize": aq.PageSize,
	})
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAsset(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "资产不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询资产失败")
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeleteAsset(w http.ResponseWriter, r *http.Request) {
	err := s.st.DeleteAsset(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "资产不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "删除资产失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleBatchDeleteAssets(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "未选择资产")
		return
	}
	if len(req.IDs) > 1000 {
		req.IDs = req.IDs[:1000]
	}
	n, err := s.st.DeleteAssets(req.IDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "删除资产失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n})
}

func (s *Server) handleCreateAsset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Type    string `json:"type"`
		Value   string `json:"value"`
		Project string `json:"project"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Type = strings.TrimSpace(req.Type)
	req.Value = strings.TrimSpace(req.Value)
	req.Project = strings.TrimSpace(req.Project)
	if req.Value == "" {
		writeError(w, http.StatusBadRequest, "请输入资产值")
		return
	}
	var in store.AssetInput
	in.Project = req.Project
	in.Source = "manual"
	switch req.Type {
	case "domain":
		v := strings.TrimSuffix(strings.ToLower(req.Value), ".")
		hosts, ips, urls, total := engine.ParseTargets(v)
		if total != 1 || len(hosts) != 1 || len(ips) != 0 || len(urls) != 0 {
			writeError(w, http.StatusBadRequest, "请输入合法的域名，例如 example.com 或 admin.example.com")
			return
		}
		in.Type, in.Value, in.Host = "domain", hosts[0], hosts[0]
	case "ip":
		ip := net.ParseIP(req.Value)
		if ip == nil {
			writeError(w, http.StatusBadRequest, "请输入合法的 IP 地址")
			return
		}
		in.Type, in.Value, in.IP = "ip", ip.String(), ip.String()
	case "url":
		u, err := url.Parse(req.Value)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			writeError(w, http.StatusBadRequest, "请输入以 http:// 或 https:// 开头的完整 URL")
			return
		}
		port := 0
		if p := u.Port(); p != "" {
			port, _ = strconv.Atoi(p)
		} else if u.Scheme == "https" {
			port = 443
		} else {
			port = 80
		}
		in.Type, in.Value, in.Host, in.Scheme, in.Port = "url", req.Value, u.Hostname(), u.Scheme, port
		if ip := net.ParseIP(u.Hostname()); ip != nil {
			in.IP = ip.String()
		}
	default:
		writeError(w, http.StatusBadRequest, "资产类型仅支持 domain、ip、url")
		return
	}
	if err := s.st.UpsertAsset(in); err != nil {
		writeError(w, http.StatusInternalServerError, "保存资产失败")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
}

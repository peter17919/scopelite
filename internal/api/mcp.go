package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"scopelite/internal/store"
)

// ---------------------------------------------------------------------------
// MCP (Model Context Protocol) — Streamable HTTP, JSON responses (stateless)
// ---------------------------------------------------------------------------

type mcpRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func writeRPCResult(w http.ResponseWriter, id json.RawMessage, result any) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func writeRPCError(w http.ResponseWriter, id json.RawMessage, code int, message string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "error": mcpRPCError{Code: code, Message: message}})
}

// mcpRequestKey extracts X-API-Key or Authorization: Bearer <key>.
func mcpRequestKey(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-API-Key")); v != "" {
		return v
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (s *Server) authenticateMCP(w http.ResponseWriter, r *http.Request) bool {
	raw := mcpRequestKey(r)
	if raw == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="scopelite-mcp"`)
		writeError(w, http.StatusUnauthorized, "缺少 API Key：请使用 X-API-Key 或 Authorization: Bearer <key>")
		return false
	}
	if _, err := s.st.ValidateAPIKey(raw); err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="scopelite-mcp"`)
		writeError(w, http.StatusUnauthorized, "API Key 无效或已撤销")
		return false
	}
	return true
}

// handleMCPRPC serves POST /mcp (Streamable HTTP, JSON response).
func (s *Server) handleMCPRPC(w http.ResponseWriter, r *http.Request) {
	if !s.authenticateMCP(w, r) {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取请求失败")
		return
	}
	var req mcpRPCRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0", "id": nil,
			"error": mcpRPCError{Code: -32700, Message: "Parse error: " + err.Error()},
		})
		return
	}
	notification := len(req.ID) == 0

	switch req.Method {
	case "initialize":
		version := "2025-06-18"
		if len(req.Params) > 0 {
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			if json.Unmarshal(req.Params, &p) == nil && p.ProtocolVersion != "" {
				version = p.ProtocolVersion
			}
		}
		result := map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "scopelite", "version": s.version},
			"instructions":    "ScopeLite 资产测绘 MCP：按企业名或任务名查询并导入资产到 lemon。",
		}
		if notification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCResult(w, req.ID, result)
		return
	case "ping":
		if notification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCResult(w, req.ID, map[string]any{})
		return
	case "tools/list":
		defs := s.mcpToolDefs()
		list := make([]map[string]any, 0, len(defs))
		for _, d := range defs {
			list = append(list, map[string]any{
				"name": d.Name, "description": d.Description, "inputSchema": d.Schema,
			})
		}
		if notification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCResult(w, req.ID, map[string]any{"tools": list})
		return
	case "tools/call":
		if notification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			writeRPCError(w, req.ID, -32602, "Invalid params: "+err.Error())
			return
		}
		var def *mcpToolDef
		for _, d := range s.mcpToolDefs() {
			if d.Name == p.Name {
				dd := d
				def = &dd
				break
			}
		}
		if def == nil {
			writeRPCError(w, req.ID, -32601, "Unknown tool: "+p.Name)
			return
		}
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
		out, err := def.Handler(p.Arguments)
		if err != nil {
			writeRPCResult(w, req.ID, map[string]any{
				"content": []map[string]any{{"type": "text", "text": err.Error()}}, "isError": true,
			})
			return
		}
		data, merr := json.Marshal(out)
		if merr != nil {
			writeRPCResult(w, req.ID, map[string]any{
				"content": []map[string]any{{"type": "text", "text": "marshal error: " + merr.Error()}}, "isError": true,
			})
			return
		}
		writeRPCResult(w, req.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(data)}},
			"isError": false,
		})
		return
	case "resources/list":
		if notification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCResult(w, req.ID, map[string]any{"resources": []any{}})
		return
	case "prompts/list":
		if notification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCResult(w, req.ID, map[string]any{"prompts": []any{}})
		return
	default:
		if strings.HasPrefix(req.Method, "notifications/") || notification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeRPCError(w, req.ID, -32601, "Method not found: "+req.Method)
		return
	}
}

func (s *Server) handleMCPDelete(w http.ResponseWriter, r *http.Request) {
	if !s.authenticateMCP(w, r) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMCPGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", "POST, DELETE")
	writeError(w, http.StatusMethodNotAllowed, "ScopeLite MCP 使用 Streamable HTTP：请向 /mcp 发送 POST JSON-RPC 请求")
}

// ---------------------------------------------------------------------------
// Tool definitions
// ---------------------------------------------------------------------------

type mcpToolDef struct {
	Name        string
	Description string
	Group       string
	Schema      map[string]any
	Handler     func(args map[string]any) (any, error)
}

func (s *Server) mcpToolDefs() []mcpToolDef {
	return []mcpToolDef{
		{
			Name:        "list_enterprises",
			Group:       "企业",
			Description: "列出 ScopeLite 中的企业（名称、根域名、资产统计）。可按企业名搜索。",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"search":    map[string]any{"type": "string", "description": "按企业名模糊搜索，可省略"},
					"pageIndex": map[string]any{"type": "integer", "description": "页码，从 1 开始，默认 1"},
					"pageSize":  map[string]any{"type": "integer", "description": "每页条数，默认 50，最大 200"},
				},
			},
			Handler: s.mcpListEnterprises,
		},
		{
			Name:        "list_projects_data",
			Group:       "lemon 兼容",
			Description: "lemon 资产同步兼容工具：以「项目」的形态分页返回 ScopeLite 企业（id 即企业名，name 为企业名，AssetCount 为统计数，tag 为企业）。可按企业名搜索。",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"search":    map[string]any{"type": "string", "description": "按企业名搜索"},
					"pageIndex": map[string]any{"type": "integer", "description": "页码，从 1 开始，默认 1"},
					"pageSize":  map[string]any{"type": "integer", "description": "每页条数，默认 50"},
				},
			},
			Handler: s.mcpListProjectsData,
		},
		{
			Name:        "get_project",
			Group:       "lemon 兼容",
			Description: "lemon 资产同步兼容工具：按企业名（或企业 ID）返回企业名称与根域名列表（target 为换行分隔的根域名），用于 lemon 按项目建立企业并写入资产范围。",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "企业名（也兼容企业 ID）"},
				},
				"required": []string{"id"},
			},
			Handler: s.mcpGetProject,
		},
		{
			Name:        "list_tasks",
			Group:       "lemon 兼容",
			Description: "lemon 资产同步兼容工具：分页列出扫描任务（按创建时间倒序），返回 {list:[{id,name,progress,status,creatTime,endTime,...,enterpriseName}]}，可按任务名搜索。",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"search":    map[string]any{"type": "string", "description": "按任务名模糊搜索"},
					"pageIndex": map[string]any{"type": "integer", "description": "页码，从 1 开始，默认 1"},
					"pageSize":  map[string]any{"type": "integer", "description": "每页条数，默认 50"},
				},
			},
			Handler: s.mcpListTasks,
		},
		{
			Name:        "list_assets",
			Group:       "lemon 兼容",
			Description: "lemon 资产同步兼容工具：按企业名或任务名分页拉取资产，返回 {list:[...],total}。asset_type=subdomain 返回域名资产（host/type/value/ip）；asset_type=asset 返回服务/URL 资产（domain/ip/port/service/url/title/status/products）；asset_type=app 暂无数据返回空。filter 示例：{\"enterprise\":[\"思必驰\"]} 或 {\"project\":[\"思必驰\"]}（lemon 项目维度）或 {\"task\":[\"某任务名\"]}（lemon 任务维度）；filter.enterprise/project/company 都按企业名或 ID 匹配。",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"asset_type": map[string]any{"type": "string", "description": "subdomain（域名）| asset（服务/URL）| app（暂无）；也兼容 domain/service/url"},
					"filter": map[string]any{
						"type":        "object",
						"description": "按企业名或任务名过滤：enterprise/project/company 填企业名（或企业 ID）数组；task 填任务名（或任务 ID）数组。同一 key 多个值为 OR，不同 key 为 AND。",
						"properties": map[string]any{
							"enterprise": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"project":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"company":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"task":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						},
					},
					"search":    map[string]any{"type": "string", "description": "可选：在资产值/标题中模糊筛选"},
					"pageIndex": map[string]any{"type": "integer", "description": "页码，从 1 开始，默认 1"},
					"pageSize":  map[string]any{"type": "integer", "description": "每页条数，默认 100，最大 500"},
				},
				"required": []string{"asset_type"},
			},
			Handler: s.mcpListAssets,
		},
	}
}

func (s *Server) handleMCPMeta(w http.ResponseWriter, r *http.Request) {
	defs := s.mcpToolDefs()
	tools := make([]map[string]any, 0, len(defs))
	for _, d := range defs {
		tools = append(tools, map[string]any{
			"name": d.Name, "description": d.Description, "group": d.Group, "schema": d.Schema,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"endpoint":  "/mcp",
		"transport": "streamable-http (POST JSON-RPC 2.0)",
		"auth":      []string{"X-API-Key", "Authorization: Bearer <api-key>"},
		"tools":     tools,
	})
}

// ---------------------------------------------------------------------------
// Argument helpers
// ---------------------------------------------------------------------------

func mcpArgString(args map[string]any, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func mcpArgInt(args map[string]any, key string, def int) int {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	case string:
		if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			return i
		}
	}
	return def
}

func mcpStringList(v any) []string {
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) != "" {
			return []string{strings.TrimSpace(t)}
		}
	case []any:
		out := []string{}
		for _, it := range t {
			if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case []string:
		return t
	}
	return nil
}

func (s *Server) mcpPage(args map[string]any, defSize, maxSize int) (page, size, offset int) {
	page = mcpArgInt(args, "pageIndex", 1)
	if page < 1 {
		page = 1
	}
	size = mcpArgInt(args, "pageSize", defSize)
	if size < 1 {
		size = defSize
	}
	if size > maxSize {
		size = maxSize
	}
	return page, size, (page - 1) * size
}

func mcpSlicePage[T any](items []T, offset, size int) []T {
	if offset >= len(items) {
		return []T{}
	}
	end := offset + size
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}

// ---------------------------------------------------------------------------
// Enterprise / project tools
// ---------------------------------------------------------------------------

func (s *Server) mcpListEnterprises(args map[string]any) (any, error) {
	ents, err := s.st.ListEnterprises()
	if err != nil {
		return nil, err
	}
	search := strings.ToLower(mcpArgString(args, "search"))
	type item struct {
		ID          string           `json:"id"`
		Name        string           `json:"name"`
		Description string           `json:"description"`
		RootDomains []string         `json:"rootDomains"`
		Counts      any              `json:"counts"`
		Roots       []map[string]any `json:"roots"`
	}
	items := make([]item, 0, len(ents))
	for _, e := range ents {
		if search != "" && !strings.Contains(strings.ToLower(e.Name), search) {
			continue
		}
		roots := make([]string, 0, len(e.Roots))
		rootItems := make([]map[string]any, 0, len(e.Roots))
		for _, r := range e.Roots {
			roots = append(roots, r.RootDomain)
			rootItems = append(rootItems, map[string]any{"rootDomain": r.RootDomain, "counts": r.Counts})
		}
		items = append(items, item{ID: e.ID, Name: e.Name, Description: e.Description, RootDomains: roots, Counts: e.Counts, Roots: rootItems})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	page, size, off := s.mcpPage(args, 50, 200)
	return map[string]any{
		"list": mcpSlicePage(items, off, size), "total": len(items), "pageIndex": page, "pageSize": size,
	}, nil
}

func (s *Server) mcpListProjectsData(args map[string]any) (any, error) {
	ents, err := s.st.ListEnterprises()
	if err != nil {
		return nil, err
	}
	search := strings.ToLower(mcpArgString(args, "search"))
	type proj struct {
		ID         string   `json:"id"`
		Name       string   `json:"name"`
		Logo       string   `json:"logo"`
		AssetCount int      `json:"AssetCount"`
		Tag        string   `json:"tag"`
		Roots      []string `json:"rootDomains,omitempty"`
	}
	all := make([]proj, 0, len(ents))
	for _, e := range ents {
		if search != "" && !strings.Contains(strings.ToLower(e.Name), search) {
			continue
		}
		roots := make([]string, 0, len(e.Roots))
		for _, r := range e.Roots {
			roots = append(roots, r.RootDomain)
		}
		assetCount := e.Counts.Subdomains + e.Counts.IPs + e.Counts.Ports + e.Counts.Services + e.Counts.URLs
		// id intentionally uses the enterprise NAME: lemon's project dimension then
		// forwards it as filter.project, and leaf assets can be filtered by name.
		all = append(all, proj{ID: e.Name, Name: e.Name, Logo: "", AssetCount: assetCount, Tag: "企业", Roots: roots})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	page, size, off := s.mcpPage(args, 50, 200)
	return map[string]any{
		"result": map[string]any{"All": mcpSlicePage(all, off, size)},
		"tag":    map[string]int{"企业": len(all)},
		"total":  len(all), "pageIndex": page, "pageSize": size,
	}, nil
}

func (s *Server) findEnterpriseRef(ref string) (*store.Enterprise, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, errors.New("企业名不能为空")
	}
	ents, err := s.st.ListEnterprises()
	if err != nil {
		return nil, err
	}
	for i := range ents {
		if ents[i].ID == ref || strings.EqualFold(ents[i].Name, ref) {
			return &ents[i], nil
		}
	}
	return nil, fmt.Errorf("企业不存在：%s", ref)
}

func (s *Server) mcpGetProject(args map[string]any) (any, error) {
	ent, err := s.findEnterpriseRef(mcpArgString(args, "id"))
	if err != nil {
		return nil, err
	}
	roots := make([]string, 0, len(ent.Roots))
	for _, r := range ent.Roots {
		roots = append(roots, r.RootDomain)
	}
	return map[string]any{
		"id": ent.ID, "name": ent.Name, "target": strings.Join(roots, "\n"),
		"description": ent.Description, "rootDomains": roots, "counts": ent.Counts,
	}, nil
}

// ---------------------------------------------------------------------------
// Task tool
// ---------------------------------------------------------------------------

func (s *Server) mcpListTasks(args map[string]any) (any, error) {
	tasks, err := s.st.ListTasks("", 5000)
	if err != nil {
		return nil, err
	}
	search := strings.ToLower(mcpArgString(args, "search"))
	type item struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Status         string `json:"status"`
		Progress       int    `json:"progress"`
		CreatTime      string `json:"creatTime"`
		EndTime        string `json:"endTime"`
		TemplateName   string `json:"templateName,omitempty"`
		EnterpriseName string `json:"enterpriseName,omitempty"`
		TargetCount    int    `json:"targetCount"`
		AssetCount     int    `json:"assetCount"`
		Targets        string `json:"targets,omitempty"`
	}
	items := make([]item, 0, len(tasks))
	for _, t := range tasks {
		if search != "" && !strings.Contains(strings.ToLower(t.Name), search) {
			continue
		}
		items = append(items, item{
			ID: t.ID, Name: t.Name, Status: t.Status, Progress: t.Progress,
			CreatTime: t.CreatedAt, EndTime: t.EndedAt, TemplateName: t.TemplateName,
			EnterpriseName: t.EnterpriseName, TargetCount: t.TargetCount, AssetCount: t.AssetCount,
			Targets: t.Targets,
		})
	}
	page, size, off := s.mcpPage(args, 50, 200)
	return map[string]any{
		"list": mcpSlicePage(items, off, size), "total": len(items), "pageIndex": page, "pageSize": size,
	}, nil
}

// ---------------------------------------------------------------------------
// Asset tool (lemon compatible shapes)
// ---------------------------------------------------------------------------

type mcpSubdomainAsset struct {
	Host  string   `json:"host"`
	Type  string   `json:"type"`
	Value []string `json:"value"`
	IP    []string `json:"ip"`
}

type mcpServiceAsset struct {
	Domain   string   `json:"domain"`
	IP       string   `json:"ip"`
	Port     string   `json:"port"`
	Service  string   `json:"service"`
	URL      string   `json:"url"`
	Title    string   `json:"title"`
	Status   *int     `json:"status,omitempty"`
	Products []string `json:"products"`
	Icon     string   `json:"icon"`
}

type mcpAssetEntry struct {
	Key  string
	Data any
	Sort string
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func assetIPList(a store.Asset) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	switch v := a.Raw["ips"].(type) {
	case []any:
		for _, it := range v {
			if str, ok := it.(string); ok {
				add(str)
			}
		}
	case []string:
		for _, str := range v {
			add(str)
		}
	}
	if a.IP != "" {
		add(a.IP)
	}
	sort.Strings(out)
	return out
}

func intPtrIfPositive(v int) *int {
	if v <= 0 {
		return nil
	}
	n := v
	return &n
}

func isWebServiceName(name string) bool {
	return strings.EqualFold(name, "http") || strings.EqualFold(name, "https")
}

func (s *Server) collectEnterpriseEntries(ent *store.Enterprise, assetType string) ([]mcpAssetEntry, error) {
	_, roots, err := s.st.GetEnterpriseTree(ent.ID)
	if err != nil {
		return nil, err
	}
	entries := []mcpAssetEntry{}
	seen := map[string]bool{}
	add := func(e mcpAssetEntry) {
		if seen[e.Key] {
			return
		}
		seen[e.Key] = true
		entries = append(entries, e)
	}
	wantSub := assetType == "subdomain" || assetType == "domain"
	wantURL := assetType == "url"
	wantSvc := assetType == "asset" || assetType == "service" || assetType == "url"
	if !wantSub && !wantSvc {
		return entries, nil
	}
	for _, root := range roots {
		for _, sub := range root.Subdomains {
			ips := make([]string, 0, len(sub.IPs))
			for _, ip := range sub.IPs {
				ips = append(ips, ip.IP)
			}
			if wantSub {
				add(mcpAssetEntry{Key: "sub|" + sub.Host, Sort: "sub|" + sub.Host, Data: mcpSubdomainAsset{
					Host: sub.Host, Type: "A", Value: ips, IP: ips,
				}})
			}
			if !wantSvc {
				continue
			}
			for _, ip := range sub.IPs {
				for _, port := range ip.Ports {
					portStr := strconv.Itoa(port.Port)
					for _, svc := range port.Services {
						if len(svc.URLs) > 0 {
							if !wantSvc {
								continue
							}
							for _, u := range svc.URLs {
								key := "url|" + u.Value
								add(mcpAssetEntry{Key: key, Sort: key, Data: mcpServiceAsset{
									Domain: sub.Host, IP: ip.IP, Port: portStr, Service: svc.Name,
									URL: u.Value, Title: u.Title, Status: intPtrIfPositive(u.StatusCode),
									Products: nonNilStrings(u.Tech), Icon: "",
								}})
							}
							continue
						}
						if isWebServiceName(svc.Name) || (wantURL && assetType == "url") {
							continue
						}
						key := "svc|" + ip.IP + "|" + portStr + "|" + svc.Name
						add(mcpAssetEntry{Key: key, Sort: key, Data: mcpServiceAsset{
							Domain: sub.Host, IP: ip.IP, Port: portStr, Service: svc.Name,
							Products: []string{},
						}})
					}
				}
			}
		}
	}
	return entries, nil
}

func (s *Server) allTaskAssets(taskID string) ([]store.Asset, error) {
	all := []store.Asset{}
	for page := 1; ; page++ {
		items, total, _, err := s.st.ListAssets(store.AssetQuery{Task: taskID, Page: page, PageSize: 200})
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(items) < 200 || len(all) >= total {
			break
		}
	}
	return all, nil
}

func (s *Server) collectTaskEntries(taskIDs []string, assetType string) ([]mcpAssetEntry, error) {
	entries := []mcpAssetEntry{}
	seen := map[string]bool{}
	add := func(e mcpAssetEntry) {
		if seen[e.Key] {
			return
		}
		seen[e.Key] = true
		entries = append(entries, e)
	}
	wantSub := assetType == "subdomain" || assetType == "domain"
	wantSvc := assetType == "asset" || assetType == "service" || assetType == "url"
	if !wantSub && !wantSvc {
		return entries, nil
	}
	for _, tid := range taskIDs {
		assets, err := s.allTaskAssets(tid)
		if err != nil {
			return nil, err
		}
		for _, a := range assets {
			switch a.Type {
			case "domain":
				if !wantSub {
					continue
				}
				ips := assetIPList(a)
				add(mcpAssetEntry{Key: "sub|" + a.Value, Sort: "sub|" + a.Value, Data: mcpSubdomainAsset{
					Host: a.Value, Type: "A", Value: ips, IP: ips,
				}})
			case "url":
				if !wantSvc {
					continue
				}
				svcName := strings.ToLower(a.Scheme)
				if svcName == "" {
					svcName = "http"
				}
				key := "url|" + a.Value
				add(mcpAssetEntry{Key: key, Sort: key, Data: mcpServiceAsset{
					Domain: a.Host, IP: a.IP, Port: strconv.Itoa(a.Port), Service: svcName,
					URL: a.Value, Title: a.Title, Status: intPtrIfPositive(a.StatusCode),
					Products: nonNilStrings(a.Tech), Icon: "",
				}})
			case "service":
				if assetType == "url" {
					continue
				}
				if isWebServiceName(a.Service) || isWebServiceName(a.Scheme) {
					// HTTP(S) services are represented by their URL assets.
					continue
				}
				portStr := strconv.Itoa(a.Port)
				key := "svc|" + a.IP + "|" + portStr + "|" + a.Service
				add(mcpAssetEntry{Key: key, Sort: key, Data: mcpServiceAsset{
					Domain: a.Host, IP: a.IP, Port: portStr, Service: a.Service,
					URL: "", Title: "", Products: []string{}, Icon: "",
				}})
			}
		}
	}
	return entries, nil
}

func (s *Server) findTasksByRef(ref string) ([]store.Task, error) {
	ref = strings.TrimSpace(ref)
	tasks, err := s.st.ListTasks("", 5000)
	if err != nil {
		return nil, err
	}
	matches := []store.Task{}
	for _, t := range tasks {
		if t.ID == ref || strings.EqualFold(t.Name, ref) {
			matches = append(matches, t)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("任务不存在：%s", ref)
	}
	return matches, nil
}

func (s *Server) mcpListAssets(args map[string]any) (any, error) {
	assetType := strings.ToLower(mcpArgString(args, "asset_type"))
	if assetType == "" {
		return nil, errors.New("缺少 asset_type（subdomain / asset / app）")
	}
	if assetType == "app" {
		return map[string]any{"list": []any{}, "total": 0}, nil
	}
	if assetType != "subdomain" && assetType != "domain" && assetType != "asset" && assetType != "service" && assetType != "url" {
		return nil, fmt.Errorf("不支持的 asset_type：%s（可用：subdomain / asset / app）", assetType)
	}

	filter, _ := args["filter"].(map[string]any)
	entRefs := []string{}
	for _, k := range []string{"enterprise", "project", "company"} {
		if v, ok := filter[k]; ok {
			entRefs = append(entRefs, mcpStringList(v)...)
		}
	}
	taskRefs := mcpStringList(filter["task"])
	if len(entRefs) == 0 && len(taskRefs) == 0 {
		return nil, errors.New("filter 必须提供企业名（enterprise/project/company）或任务名（task）")
	}

	var entries []mcpAssetEntry
	if len(taskRefs) > 0 {
		taskIDs := []string{}
		for _, ref := range taskRefs {
			tasks, err := s.findTasksByRef(ref)
			if err != nil {
				return nil, err
			}
			for _, t := range tasks {
				taskIDs = append(taskIDs, t.ID)
			}
		}
		te, err := s.collectTaskEntries(taskIDs, assetType)
		if err != nil {
			return nil, err
		}
		entries = te
	}
	if len(entRefs) > 0 {
		ee := []mcpAssetEntry{}
		entSeen := map[string]bool{}
		for _, ref := range entRefs {
			ent, err := s.findEnterpriseRef(ref)
			if err != nil {
				return nil, err
			}
			if entSeen[ent.ID] {
				continue
			}
			entSeen[ent.ID] = true
			te, err := s.collectEnterpriseEntries(ent, assetType)
			if err != nil {
				return nil, err
			}
			ee = append(ee, te...)
		}
		if len(taskRefs) > 0 {
			entKeys := map[string]bool{}
			for _, e := range ee {
				entKeys[e.Key] = true
			}
			filtered := make([]mcpAssetEntry, 0, len(entries))
			for _, e := range entries {
				if entKeys[e.Key] {
					filtered = append(filtered, e)
				}
			}
			entries = filtered
		} else {
			entries = ee
		}
	}

	if search := strings.ToLower(mcpArgString(args, "search")); search != "" {
		filtered := make([]mcpAssetEntry, 0, len(entries))
		for _, e := range entries {
			data, _ := json.Marshal(e.Data)
			if strings.Contains(strings.ToLower(string(data)), search) {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Sort != entries[j].Sort {
			return entries[i].Sort < entries[j].Sort
		}
		return entries[i].Key < entries[j].Key
	})
	page, size, off := s.mcpPage(args, 100, 500)
	list := mcpSlicePage(entries, off, size)
	out := make([]any, 0, len(list))
	for _, e := range list {
		out = append(out, e.Data)
	}
	return map[string]any{
		"list": out, "total": len(entries), "pageIndex": page, "pageSize": size,
	}, nil
}

// ---------------------------------------------------------------------------
// API key management endpoints (cookie-authenticated)
// ---------------------------------------------------------------------------

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.st.ListAPIKeys()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取 API Key 列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": keys})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if len([]rune(name)) > 60 {
		name = string([]rune(name)[:60])
	}
	k, raw, err := s.st.CreateAPIKey(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建 API Key 失败")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"key": raw, "item": k})
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	err := s.st.DeleteAPIKey(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "API Key 不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "删除 API Key 失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

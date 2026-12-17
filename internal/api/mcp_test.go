package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"scopelite/internal/store"
)

func (e *testEnv) mcpPost(key, body string) (int, map[string]any) {
	e.t.Helper()
	req, err := http.NewRequest("POST", e.base+"/mcp", bytes.NewReader([]byte(body)))
	if err != nil {
		e.t.Fatalf("mcp request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("mcp do: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func (e *testEnv) mcpCall(key, method string, params any) (int, map[string]any) {
	e.t.Helper()
	body := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		body["params"] = params
	}
	data, _ := json.Marshal(body)
	return e.mcpPost(key, string(data))
}

// mcpToolText invokes a tool and returns the decoded JSON payload plus isError.
func (e *testEnv) mcpToolText(key, name string, args map[string]any) (map[string]any, bool) {
	e.t.Helper()
	status, resp := e.mcpCall(key, "tools/call", map[string]any{"name": name, "arguments": args})
	if status != 200 {
		e.t.Fatalf("tools/call %s status = %d %v", name, status, resp)
	}
	if _, hasErr := resp["error"]; hasErr {
		e.t.Fatalf("tools/call %s rpc error: %v", name, resp["error"])
	}
	res := resp["result"].(map[string]any)
	isErr, _ := res["isError"].(bool)
	content := res["content"].([]any)
	text := content[0].(map[string]any)["text"].(string)
	if isErr {
		return map[string]any{"text": text}, true
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		e.t.Fatalf("tool %s returned non-JSON text: %v (%s)", name, err, text)
	}
	return out, false
}

func TestMCPProtocolAndAPIKeys(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	// Unauthenticated and bogus keys are rejected.
	if status, _ := e.mcpCall("", "initialize", map[string]any{"protocolVersion": "2025-06-18"}); status != 401 {
		t.Fatalf("initialize without key = %d, want 401", status)
	}
	if status, _ := e.mcpCall("slk_wrong", "tools/list", map[string]any{}); status != 401 {
		t.Fatalf("bogus key = %d, want 401", status)
	}

	status, body := e.do("POST", "/api/mcp/keys", map[string]any{"name": "lemon"})
	if status != 201 {
		t.Fatalf("create key = %d %v", status, body)
	}
	rawKey, _ := body["key"].(string)
	if !strings.HasPrefix(rawKey, "slk_") || len(rawKey) < 30 {
		t.Fatalf("raw key looks wrong: %q", rawKey)
	}
	keyID := body["item"].(map[string]any)["id"].(string)

	// The list endpoint must never expose the raw key.
	_, listBody := e.do("GET", "/api/mcp/keys", nil)
	lb, _ := json.Marshal(listBody)
	if strings.Contains(string(lb), rawKey) {
		t.Fatal("list API keys leaks the raw key")
	}
	if len(listBody["items"].([]any)) != 1 {
		t.Fatalf("api keys count = %d", len(listBody["items"].([]any)))
	}

	// initialize handshake.
	status, resp := e.mcpCall(rawKey, "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "lemon", "version": "0.2"},
	})
	if status != 200 {
		t.Fatalf("initialize status = %d %v", status, resp)
	}
	result := resp["result"].(map[string]any)
	if result["protocolVersion"] != "2025-06-18" {
		t.Fatalf("protocolVersion = %v", result["protocolVersion"])
	}
	if result["serverInfo"].(map[string]any)["name"] != "scopelite" {
		t.Fatalf("serverInfo = %v", result["serverInfo"])
	}

	// notifications/initialized must be accepted without an id (202).
	notif := `{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`
	if status, _ := e.mcpPost(rawKey, notif); status != http.StatusAccepted {
		t.Fatalf("notification status = %d, want 202", status)
	}

	// tools/list exposes the lemon-compatible tools and their schemas.
	status, resp = e.mcpCall(rawKey, "tools/list", map[string]any{})
	if status != 200 {
		t.Fatalf("tools/list status = %d", status)
	}
	names := map[string]bool{}
	for _, raw := range resp["result"].(map[string]any)["tools"].([]any) {
		tool := raw.(map[string]any)
		names[tool["name"].(string)] = true
		if tool["inputSchema"] == nil {
			t.Fatalf("tool %v has no inputSchema", tool["name"])
		}
	}
	for _, want := range []string{"list_enterprises", "list_projects_data", "get_project", "list_tasks", "list_assets"} {
		if !names[want] {
			t.Fatalf("tools/list missing %s (got %v)", want, names)
		}
	}

	// ping + unknown method.
	if status, resp = e.mcpCall(rawKey, "ping", nil); status != 200 || resp["result"] == nil {
		t.Fatalf("ping = %d %v", status, resp)
	}
	if status, resp = e.mcpCall(rawKey, "no/such/method", nil); status != 200 || resp["error"] == nil {
		t.Fatalf("unknown method = %d %v", status, resp)
	}

	// Authorization: Bearer also works.
	req, _ := http.NewRequest("POST", e.base+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"ping"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+rawKey)
	bearerResp, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("bearer request: %v", err)
	}
	bearerResp.Body.Close()
	if bearerResp.StatusCode != 200 {
		t.Fatalf("bearer auth status = %d", bearerResp.StatusCode)
	}

	// Revoking the key blocks it immediately.
	if status, _ := e.do("DELETE", "/api/mcp/keys/"+keyID, nil); status != 200 {
		t.Fatalf("delete key = %d", status)
	}
	if status, _ := e.mcpCall(rawKey, "tools/list", map[string]any{}); status != 401 {
		t.Fatalf("revoked key should be 401, got %d", status)
	}
}

func TestMCPAssetQueriesByEnterpriseAndTask(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	_, created := e.do("POST", "/api/enterprises", map[string]any{"name": "MCP 测试企业"})
	entID := created["id"].(string)
	if status, body := e.do("POST", "/api/enterprises/"+entID+"/roots", map[string]any{"domains": []string{"example.com"}}); status != 200 {
		t.Fatalf("add root = %d %v", status, body)
	}

	// A finished task and a few linked assets.
	task := &store.Task{
		ID: "task-mcp-1", Name: "MCP 测试任务", Targets: "example.com", Project: "mcp",
		Status: "done", Progress: 100, TargetCount: 1, AssetCount: 4,
		Steps: []store.TaskStep{}, Logs: []string{}, CreatedAt: store.Now(), EndedAt: store.Now(),
	}
	if err := e.st.CreateTask(task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	mk := func(in store.AssetInput) {
		in.TaskID = "task-mcp-1"
		if err := e.st.UpsertAsset(in); err != nil {
			t.Fatalf("upsert asset: %v", err)
		}
	}
	mk(store.AssetInput{Type: "domain", Value: "example.com", Host: "example.com", IP: "203.0.113.10", Source: "dns-resolve", Raw: map[string]any{"ips": []any{"203.0.113.10"}}})
	mk(store.AssetInput{Type: "domain", Value: "www.example.com", Host: "www.example.com", IP: "203.0.113.10", Source: "subdomain-brute", Raw: map[string]any{"ips": []any{"203.0.113.10"}}})
	mk(store.AssetInput{Type: "ip", Value: "203.0.113.10", IP: "203.0.113.10"})
	mk(store.AssetInput{Type: "service", Value: "203.0.113.10:443", Host: "203.0.113.10", IP: "203.0.113.10", Port: 443, Scheme: "https", Service: "https", Source: "tcp-connect"})
	mk(store.AssetInput{Type: "url", Value: "https://www.example.com/", Host: "www.example.com", IP: "203.0.113.10", Port: 443, Scheme: "https", StatusCode: 200, Title: "Home", Server: "nginx", Tech: []string{"Nginx"}, Source: "http-probe"})

	_, keyBody := e.do("POST", "/api/mcp/keys", map[string]any{"name": "lemon-test"})
	key := keyBody["key"].(string)

	// project dimension: enterprises appear under list_projects_data with id=NAME.
	proj, isErr := e.mcpToolText(key, "list_projects_data", map[string]any{"pageIndex": 1, "pageSize": 50})
	if isErr {
		t.Fatalf("list_projects_data error: %v", proj)
	}
	all := proj["result"].(map[string]any)["All"].([]any)
	if len(all) != 1 {
		t.Fatalf("projects = %v", all)
	}
	p := all[0].(map[string]any)
	if p["id"] != "MCP 测试企业" || p["name"] != "MCP 测试企业" {
		t.Fatalf("project item = %v", p)
	}
	if p["AssetCount"].(float64) <= 0 {
		t.Fatalf("AssetCount = %v", p["AssetCount"])
	}
	// get_project by enterprise name returns newline roots for lemon's company+scope.
	gp, isErr := e.mcpToolText(key, "get_project", map[string]any{"id": "MCP 测试企业"})
	if isErr || gp["name"] != "MCP 测试企业" || gp["target"] != "example.com" {
		t.Fatalf("get_project = %v", gp)
	}

	// list_tasks with search returns lemon's expected shape.
	tl, isErr := e.mcpToolText(key, "list_tasks", map[string]any{"search": "MCP", "pageIndex": 1, "pageSize": 50})
	if isErr {
		t.Fatalf("list_tasks error: %v", tl)
	}
	tlist := tl["list"].([]any)
	if len(tlist) != 1 || tlist[0].(map[string]any)["name"] != "MCP 测试任务" {
		t.Fatalf("list_tasks = %v", tl)
	}
	if tlist[0].(map[string]any)["progress"].(float64) != 100 || tlist[0].(map[string]any)["creatTime"] == "" {
		t.Fatalf("task item fields = %v", tlist[0])
	}

	// list_assets by enterprise NAME (project filter used by lemon).
	subs, isErr := e.mcpToolText(key, "list_assets", map[string]any{
		"asset_type": "subdomain", "filter": map[string]any{"project": []string{"MCP 测试企业"}}, "pageIndex": 1, "pageSize": 100,
	})
	if isErr {
		t.Fatalf("list_assets subdomain error: %v", subs)
	}
	sublist := subs["list"].([]any)
	if len(sublist) != 2 {
		t.Fatalf("subdomains = %v", sublist)
	}
	hosts := map[string]bool{}
	for _, raw := range sublist {
		it := raw.(map[string]any)
		hosts[it["host"].(string)] = true
		ips := it["ip"].([]any)
		if len(ips) != 1 || ips[0] != "203.0.113.10" {
			t.Fatalf("subdomain ip = %v", it)
		}
		if it["type"] != "A" || len(it["value"].([]any)) != 1 {
			t.Fatalf("subdomain record shape = %v", it)
		}
	}
	if !hosts["example.com"] || !hosts["www.example.com"] {
		t.Fatalf("subdomain hosts = %v", hosts)
	}

	// list_assets by enterprise name using the explicit `enterprise` key.
	subs2, isErr := e.mcpToolText(key, "list_assets", map[string]any{
		"asset_type": "subdomain", "filter": map[string]any{"enterprise": []string{"MCP 测试企业"}}, "pageIndex": 1, "pageSize": 100,
	})
	if isErr || len(subs2["list"].([]any)) != 2 {
		t.Fatalf("enterprise filter = %v", subs2)
	}

	// list_assets (asset → service+URL records lemon ingests).
	svc, isErr := e.mcpToolText(key, "list_assets", map[string]any{
		"asset_type": "asset", "filter": map[string]any{"project": []string{"MCP 测试企业"}}, "pageIndex": 1, "pageSize": 100,
	})
	if isErr {
		t.Fatalf("list_assets asset error: %v", svc)
	}
	svclist := svc["list"].([]any)
	if len(svclist) != 1 {
		t.Fatalf("service records = %v", svclist)
	}
	s := svclist[0].(map[string]any)
	if s["url"] != "https://www.example.com/" || s["status"].(float64) != 200 || s["title"] != "Home" || s["service"] != "https" || s["port"] != "443" {
		t.Fatalf("service record = %v", s)
	}
	if prods := s["products"].([]any); len(prods) != 1 || prods[0] != "Nginx" {
		t.Fatalf("service products = %v", s["products"])
	}

	// app type has no ScopeLite equivalent → empty list.
	app, isErr := e.mcpToolText(key, "list_assets", map[string]any{
		"asset_type": "app", "filter": map[string]any{"project": []string{"MCP 测试企业"}},
	})
	if isErr || len(app["list"].([]any)) != 0 {
		t.Fatalf("app assets = %v", app)
	}

	// list_assets by TASK NAME (lemon task dimension).
	tsub, isErr := e.mcpToolText(key, "list_assets", map[string]any{
		"asset_type": "subdomain", "filter": map[string]any{"task": []string{"MCP 测试任务"}}, "pageIndex": 1, "pageSize": 100,
	})
	if isErr || len(tsub["list"].([]any)) != 2 {
		t.Fatalf("task subdomains = %v", tsub)
	}
	tasset, isErr := e.mcpToolText(key, "list_assets", map[string]any{
		"asset_type": "asset", "filter": map[string]any{"task": []string{"MCP 测试任务"}}, "pageIndex": 1, "pageSize": 100,
	})
	if isErr || len(tasset["list"].([]any)) != 1 {
		t.Fatalf("task assets = %v", tasset)
	}

	// pagination: total is stable and pageSize is honored.
	pg, _ := e.mcpToolText(key, "list_assets", map[string]any{
		"asset_type": "subdomain", "filter": map[string]any{"task": []string{"MCP 测试任务"}}, "pageIndex": 1, "pageSize": 1,
	})
	if len(pg["list"].([]any)) != 1 || pg["total"].(float64) != 2 {
		t.Fatalf("pagination = %v", pg)
	}

	// unknown task → tool error (isError), not a crash.
	bad, isErr := e.mcpToolText(key, "list_assets", map[string]any{
		"asset_type": "subdomain", "filter": map[string]any{"task": []string{"不存在的任务"}},
	})
	if !isErr || !strings.Contains(bad["text"].(string), "任务不存在") {
		t.Fatalf("unknown task should return isError: %v", bad)
	}
}

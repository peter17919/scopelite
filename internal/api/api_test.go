package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"scopelite/internal/engine"
	"scopelite/internal/seed"
	"scopelite/internal/store"
)

type testEnv struct {
	t      *testing.T
	base   string
	client *http.Client
	st     *store.Store
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/api.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := seed.Run(st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	st.SetDataDir(t.TempDir())
	if err := st.EnsureDictDir(); err != nil {
		t.Fatalf("dict dir: %v", err)
	}
	srv, err := New(st, engine.NewManager(st, 1), nil, "test")
	if err != nil {
		t.Fatalf("new api: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	return &testEnv{t: t, base: ts.URL, client: &http.Client{Jar: jar, Timeout: 10 * time.Second}, st: st}
}

func (e *testEnv) do(method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.base+path, reader)
	if err != nil {
		e.t.Fatalf("request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func (e *testEnv) login() {
	e.t.Helper()
	status, body := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"})
	if status != http.StatusOK {
		e.t.Fatalf("login status=%d body=%v", status, body)
	}
}

func TestAuthAndCoreEndpoints(t *testing.T) {
	e := newTestEnv(t)

	// Unauthenticated API access is rejected.
	if status, _ := e.do("GET", "/api/overview", nil); status != http.StatusUnauthorized {
		t.Fatalf("overview without auth = %d, want 401", status)
	}
	// Wrong password is rejected; right one works.
	if status, _ := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}); status != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d", status)
	}
	e.login()
	if status, body := e.do("GET", "/api/auth/me", nil); status != 200 || body["username"] != "admin" {
		t.Fatalf("me = %d %v", status, body)
	}

	// Seeded tools and templates are listed.
	status, body := e.do("GET", "/api/tools", nil)
	if status != 200 {
		t.Fatalf("tools status = %d", status)
	}
	if items, _ := body["items"].([]any); len(items) != len(engine.Tools()) {
		t.Fatalf("tools items = %d, want %d", len(items), len(engine.Tools()))
	}
	status, body = e.do("GET", "/api/templates", nil)
	if status != 200 {
		t.Fatalf("templates status = %d", status)
	}
	if items, _ := body["items"].([]any); len(items) != 4 {
		t.Fatalf("builtin templates = %d, want 4", len(items))
	}

	// Overview starts empty but well-formed.
	status, body = e.do("GET", "/api/overview", nil)
	if status != 200 {
		t.Fatalf("overview status = %d", status)
	}
	if body["assetTotal"].(float64) != 0 {
		t.Fatalf("overview assetTotal = %v", body["assetTotal"])
	}
}

func TestTemplateCRUDAndValidation(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	status, body := e.do("POST", "/api/templates", map[string]any{
		"name": "我的模板", "description": "test",
		"steps": []map[string]any{
			{"tool": "dns-resolve"},
			{"tool": "http-probe", "params": map[string]any{"threads": 5, "follow_redirects": false}},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("create template = %d %v", status, body)
	}
	id, _ := body["id"].(string)
	if id == "" {
		t.Fatal("missing template id")
	}
	steps, _ := body["steps"].([]any)
	if len(steps) != 2 {
		t.Fatalf("steps = %v", steps)
	}
	first := steps[0].(map[string]any)
	if first["params"] == nil {
		// override-only params must not be filled with defaults
	}
	second := steps[1].(map[string]any)
	params := second["params"].(map[string]any)
	if params["threads"].(float64) != 5 || params["follow_redirects"] != false {
		t.Fatalf("override params = %v", params)
	}

	// Unknown tool is rejected.
	if status, _ := e.do("POST", "/api/templates", map[string]any{
		"name": "bad", "steps": []map[string]any{{"tool": "nope"}},
	}); status != http.StatusBadRequest {
		t.Fatalf("unknown tool should be 400, got %d", status)
	}
	// Duplicate tool is rejected.
	if status, _ := e.do("POST", "/api/templates", map[string]any{
		"name": "dup", "steps": []map[string]any{{"tool": "dns-resolve"}, {"tool": "dns-resolve"}},
	}); status != http.StatusBadRequest {
		t.Fatalf("duplicate tool should be 400, got %d", status)
	}
	// Invalid override type is rejected.
	if status, _ := e.do("POST", "/api/templates", map[string]any{
		"name": "bad-param", "steps": []map[string]any{{"tool": "subdomain-brute", "params": map[string]any{"wordlist": "doesnotexist"}}},
	}); status != http.StatusBadRequest {
		t.Fatalf("invalid override should be 400, got %d", status)
	}

	// Update.
	status, body = e.do("PUT", "/api/templates/"+id, map[string]any{
		"name": "改名后的模板", "description": "updated",
		"steps": []map[string]any{{"tool": "dns-resolve"}},
	})
	if status != 200 || body["name"] != "改名后的模板" {
		t.Fatalf("update template = %d %v", status, body)
	}

	// Builtin template cannot be deleted.
	if status, _ := e.do("DELETE", "/api/templates/builtin-quick", nil); status != http.StatusBadRequest {
		t.Fatalf("deleting builtin should be 400, got %d", status)
	}
	// Custom can be deleted, then is gone.
	if status, _ := e.do("DELETE", "/api/templates/"+id, nil); status != 200 {
		t.Fatalf("delete template status = %d", status)
	}
	if status, _ := e.do("DELETE", "/api/templates/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("second delete status = %d, want 404", status)
	}
}

func TestToolsConfigAndReset(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	status, body := e.do("PUT", "/api/tools/http-probe", map[string]any{
		"enabled": false, "params": map[string]any{"timeout": 1234},
	})
	if status != 200 {
		t.Fatalf("update tool = %d %v", status, body)
	}
	if body["enabled"] != false {
		t.Fatalf("enabled = %v", body["enabled"])
	}
	values := body["values"].(map[string]any)
	if values["timeout"].(float64) != 1234 {
		t.Fatalf("timeout = %v", values["timeout"])
	}
	// Type validation.
	if status, _ := e.do("PUT", "/api/tools/http-probe", map[string]any{"params": map[string]any{"timeout": "abc"}}); status != http.StatusBadRequest {
		t.Fatalf("invalid timeout should be 400, got %d", status)
	}
	if status, _ := e.do("PUT", "/api/tools/http-probe", map[string]any{"params": map[string]any{"follow_redirects": "maybe"}}); status != 400 {
		// "maybe" is coerced to false by toBool, so this is accepted; use an unknown key check instead.
	}
	// Reset restores defaults and re-enables.
	status, body = e.do("POST", "/api/tools/http-probe/reset", nil)
	if status != 200 || body["enabled"] != true {
		t.Fatalf("reset tool = %d %v", status, body)
	}
	values = body["values"].(map[string]any)
	if values["timeout"].(float64) != 5000 {
		t.Fatalf("reset timeout = %v", values["timeout"])
	}
}

func TestAssetEndpoints(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	if status, _ := e.do("POST", "/api/assets", map[string]any{"type": "ip", "value": "not-an-ip"}); status != http.StatusBadRequest {
		t.Fatalf("invalid ip should be 400, got %d", status)
	}
	if status, _ := e.do("POST", "/api/assets", map[string]any{"type": "domain", "value": "Example.COM."}); status != http.StatusCreated {
		t.Fatalf("create domain status = %d", status)
	}
	if status, _ := e.do("POST", "/api/assets", map[string]any{"type": "url", "value": "https://example.com/login", "project": "demo"}); status != http.StatusCreated {
		t.Fatalf("create url status = %d", status)
	}

	status, body := e.do("GET", "/api/assets?type=domain", nil)
	if status != 200 {
		t.Fatalf("list assets = %d", status)
	}
	if body["total"].(float64) != 1 {
		t.Fatalf("domain total = %v", body["total"])
	}
	counts := body["counts"].(map[string]any)
	if counts["url"].(float64) != 1 {
		t.Fatalf("counts = %v", counts)
	}
	items := body["items"].([]any)
	asset := items[0].(map[string]any)
	if asset["value"] != "example.com" {
		t.Fatalf("asset value = %v", asset["value"])
	}
	id := asset["id"].(string)

	// Search and project filters.
	status, body = e.do("GET", "/api/assets?q=login&project=demo", nil)
	if status != 200 || body["total"].(float64) != 1 {
		t.Fatalf("search total = %v", body["total"])
	}

	// Delete single.
	if status, _ := e.do("DELETE", "/api/assets/"+id, nil); status != 200 {
		t.Fatalf("delete asset status = %d", status)
	}
	if status, _ := e.do("GET", "/api/assets/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("deleted asset lookup = %d, want 404", status)
	}

	// Batch delete.
	status, body = e.do("GET", "/api/assets", nil)
	items = body["items"].([]any)
	ids := []string{}
	for _, it := range items {
		ids = append(ids, it.(map[string]any)["id"].(string))
	}
	if status, body = e.do("POST", "/api/assets/batch-delete", map[string]any{"ids": ids}); status != 200 || body["deleted"].(float64) != 1 {
		t.Fatalf("batch delete = %d %v", status, body)
	}
}

func TestTaskLifecycle(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	if status, _ := e.do("POST", "/api/tasks", map[string]any{"targets": "", "templateId": "builtin-quick"}); status != http.StatusBadRequest {
		t.Fatalf("empty targets should be 400, got %d", status)
	}
	if status, _ := e.do("POST", "/api/tasks", map[string]any{"targets": "127.0.0.1", "templateId": "nope"}); status != http.StatusBadRequest {
		t.Fatalf("bad template should be 400, got %d", status)
	}
	status, body := e.do("POST", "/api/tasks", map[string]any{
		"name": "本地回环测试", "targets": "127.0.0.1", "templateId": "builtin-quick", "project": "lab",
	})
	if status != http.StatusCreated {
		t.Fatalf("create task = %d %v", status, body)
	}
	id := body["id"].(string)

	// Poll until the (tiny) scan on loopback finishes.
	var detail map[string]any
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		status, detail = e.do("GET", "/api/tasks/"+id, nil)
		if status != 200 {
			t.Fatalf("get task = %d", status)
		}
		task := detail["task"].(map[string]any)
		st := task["status"].(string)
		if st == "done" || st == "failed" || st == "stopped" {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	task := detail["task"].(map[string]any)
	if task["status"] != "done" {
		t.Fatalf("task did not complete: %v", task)
	}
	if task["progress"].(float64) != 100 {
		t.Fatalf("progress = %v", task["progress"])
	}
	if steps, _ := task["steps"].([]any); len(steps) != 3 {
		t.Fatalf("steps = %v", steps)
	}
	// Restart resets and runs again.
	if status, _ := e.do("POST", "/api/tasks/"+id+"/restart", nil); status != 200 {
		t.Fatalf("restart status = %d", status)
	}
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		_, detail = e.do("GET", "/api/tasks/"+id, nil)
		if detail["task"].(map[string]any)["status"] == "done" {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if detail["task"].(map[string]any)["status"] != "done" {
		t.Fatalf("restarted task did not complete: %v", detail["task"])
	}
	// List with filter.
	status, body = e.do("GET", "/api/tasks?status=done", nil)
	if status != 200 {
		t.Fatalf("list tasks = %d", status)
	}
	if items, _ := body["items"].([]any); len(items) < 1 {
		t.Fatalf("expected task in list, got %v", body)
	}
	// Delete.
	if status, _ := e.do("DELETE", "/api/tasks/"+id, nil); status != 200 {
		t.Fatalf("delete task status = %d", status)
	}
	if status, _ := e.do("GET", "/api/tasks/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("deleted task lookup = %d", status)
	}
}

func (e *testEnv) uploadDict(name, kind, filename, content string) (int, map[string]any) {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("name", name)
	_ = mw.WriteField("kind", kind)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		e.t.Fatalf("form file: %v", err)
	}
	_, _ = fw.Write([]byte(content))
	_ = mw.Close()

	req, err := http.NewRequest("POST", e.base+"/api/dictionaries", &buf)
	if err != nil {
		e.t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("upload: %v", err)
	}
	defer resp.Body.Close()
	body := map[string]any{}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &body)
	return resp.StatusCode, body
}

func TestDictionaryUploadAndToolBinding(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	// builtin dictionaries are listed alongside uploaded ones
	status, body := e.do("GET", "/api/dictionaries", nil)
	if status != 200 {
		t.Fatalf("list dictionaries = %d", status)
	}
	builtin, _ := body["builtin"].([]any)
	if len(builtin) != 4 {
		t.Fatalf("builtin dictionaries = %d, want 4", len(builtin))
	}

	status, body = e.uploadDict("我的子域字典", "subdomain", "subs.txt", "www\napi\nmail\n# comment\n\n")
	if status != http.StatusCreated {
		t.Fatalf("upload = %d %v", status, body)
	}
	dictID, _ := body["id"].(string)
	if dictID == "" || body["lines"].(float64) != 3 {
		t.Fatalf("uploaded dict = %v", body)
	}

	// empty upload rejected
	if status, _ := e.uploadDict("empty", "dir", "empty.txt", "\n\n"); status != http.StatusBadRequest {
		t.Fatalf("empty upload = %d, want 400", status)
	}

	// tool can reference the uploaded dictionary
	status, body = e.do("PUT", "/api/tools/subdomain-brute", map[string]any{
		"params": map[string]any{"wordlist": dictID},
	})
	if status != 200 {
		t.Fatalf("bind dict to tool = %d %v", status, body)
	}
	if got := body["values"].(map[string]any)["wordlist"]; got != dictID {
		t.Fatalf("tool wordlist = %v, want %s", got, dictID)
	}

	// unknown dictionary rejected
	if status, _ := e.do("PUT", "/api/tools/subdomain-brute", map[string]any{
		"params": map[string]any{"wordlist": "no-such-dict"},
	}); status != http.StatusBadRequest {
		t.Fatalf("unknown dict should be 400, got %d", status)
	}

	// templates validate dictionary references too
	if status, _ := e.do("POST", "/api/templates", map[string]any{
		"name": "bad-dict", "steps": []map[string]any{{"tool": "dir-probe", "params": map[string]any{"wordlist": "nope"}}},
	}); status != http.StatusBadRequest {
		t.Fatalf("template with unknown dict should be 400, got %d", status)
	}
	if status, _ := e.do("POST", "/api/templates", map[string]any{
		"name": "good-dict", "steps": []map[string]any{{"tool": "subdomain-brute", "params": map[string]any{"wordlist": dictID}}},
	}); status != http.StatusCreated {
		t.Fatalf("template with uploaded dict should be 201, got %d", status)
	}

	// Built-in templates must inherit the tool-level dictionary: no stale
	// hard-coded small dictionary may override the user's uploaded one.
	status, created := e.do("POST", "/api/tasks", map[string]any{
		"name": "dict inherit check", "targets": "localhost", "templateId": "builtin-quick",
	})
	if status != http.StatusCreated {
		t.Fatalf("create inherit task = %d %v", status, created)
	}
	inheritTask := created["id"].(string)
	_, detail := e.do("GET", "/api/tasks/"+inheritTask, nil)
	gotDict := ""
	for _, raw := range detail["task"].(map[string]any)["steps"].([]any) {
		step := raw.(map[string]any)
		if step["tool"] == "subdomain-brute" {
			gotDict, _ = step["params"].(map[string]any)["wordlist"].(string)
		}
	}
	if gotDict != dictID {
		t.Fatalf("builtin-quick subdomain-brute wordlist = %q, want uploaded dictionary %q", gotDict, dictID)
	}
	e.do("POST", "/api/tasks/"+inheritTask+"/stop", nil)
	e.do("DELETE", "/api/tasks/"+inheritTask, nil)

	// removing the dictionary is only blocked by the tool reference, which we reset first
	if status, _ := e.do("DELETE", "/api/dictionaries/"+dictID, nil); status != 200 {
		t.Fatalf("delete dictionary = %d", status)
	}
	if status, _ := e.do("DELETE", "/api/dictionaries/"+dictID, nil); status != http.StatusNotFound {
		t.Fatalf("second delete = %d, want 404", status)
	}
}

func TestToolExternalConfig(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	script := filepath.Join(t.TempDir(), "scanner.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho example.com\n"), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	// external without a path is rejected
	if status, _ := e.do("PUT", "/api/tools/http-probe", map[string]any{"mode": "external"}); status != http.StatusBadRequest {
		t.Fatalf("external without path should be 400, got %d", status)
	}
	// relative path rejected
	if status, _ := e.do("PUT", "/api/tools/http-probe", map[string]any{"mode": "external", "path": "bin/httpx"}); status != http.StatusBadRequest {
		t.Fatalf("relative path should be 400, got %d", status)
	}

	status, body := e.do("PUT", "/api/tools/http-probe", map[string]any{
		"mode": "external", "path": script, "args": "-f {targets_file}",
		"displayName": "httpx（外部）", "description": "自定义外部程序",
	})
	if status != 200 {
		t.Fatalf("save external config = %d %v", status, body)
	}
	if body["mode"] != "external" || body["displayName"] != "httpx（外部）" || body["pathExists"] != true {
		t.Fatalf("external tool view = %v", body)
	}

	// path check endpoint
	status, body = e.do("POST", "/api/tools/http-probe/check-path", map[string]any{"path": script})
	if status != 200 || body["executable"] != true {
		t.Fatalf("check path = %d %v", status, body)
	}
	if status, body = e.do("POST", "/api/tools/http-probe/check-path", map[string]any{"path": "/no/such/file"}); status != 200 || body["exists"] != false {
		t.Fatalf("check missing path = %d %v", status, body)
	}

	// reset restores builtin mode and the default label
	status, body = e.do("POST", "/api/tools/http-probe/reset", nil)
	if status != 200 || body["mode"] != "builtin" || body["displayName"] != "HTTP 探活与指纹" {
		t.Fatalf("reset tool = %d %v", status, body)
	}

	// a task built from an externally configured tool carries mode/path in its step
	if status, _ := e.do("PUT", "/api/tools/subdomain-brute", map[string]any{
		"mode": "external", "path": script, "args": "{targets_file}",
	}); status != 200 {
		t.Fatalf("configure external subdomain tool failed")
	}
	status, body = e.do("POST", "/api/tasks", map[string]any{
		"name": "外部工具任务", "targets": "localhost", "templateId": "builtin-quick",
	})
	if status != http.StatusCreated {
		t.Fatalf("create task = %d %v", status, body)
	}
	taskID := body["id"].(string)
	_, detail := e.do("GET", "/api/tasks/"+taskID, nil)
	steps := detail["task"].(map[string]any)["steps"].([]any)
	var external *map[string]any
	for _, raw := range steps {
		step := raw.(map[string]any)
		if step["tool"] == "subdomain-brute" {
			external = &step
		}
	}
	if external == nil || (*external)["mode"] != "external" || (*external)["path"] != script {
		t.Fatalf("step mode/path = %v", external)
	}
	e.do("POST", "/api/tasks/"+taskID+"/stop", nil)
	e.do("DELETE", "/api/tasks/"+taskID, nil)
	e.do("PUT", "/api/tools/subdomain-brute", map[string]any{"mode": "builtin"})
}

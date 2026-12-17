package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"scopelite/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for _, def := range Tools() {
		if err := st.EnsureTool(def.Key, true, def.DefaultParams()); err != nil {
			t.Fatalf("seed tool: %v", err)
		}
	}
	return st
}

func TestParseTargets(t *testing.T) {
	hosts, ips, urls, total := ParseTargets("example.com\napi.example.com\n10.0.0.1\nhttps://web.example.com/login\n# comment\n*.wild.example.com")
	if total != 6 {
		t.Fatalf("total = %d, want 6 (hosts=%v ips=%v urls=%v)", total, hosts, ips, urls)
	}
	if len(hosts) != 4 || len(ips) != 1 || len(urls) != 1 {
		t.Fatalf("buckets hosts=%v ips=%v urls=%v", hosts, ips, urls)
	}
	found := map[string]bool{}
	for _, h := range hosts {
		found[h] = true
	}
	for _, want := range []string{"example.com", "api.example.com", "wild.example.com", "web.example.com"} {
		if !found[want] {
			t.Fatalf("missing host %q in %v", want, hosts)
		}
	}
	if _, _, _, n := ParseTargets("   \n# nothing\n"); n != 0 {
		t.Fatalf("empty total = %d", n)
	}
}

func TestParsePorts(t *testing.T) {
	ports := parsePorts("80,443,8000-8002")
	if len(ports) != 5 {
		t.Fatalf("ports = %v", ports)
	}
	if len(parsePorts("top100")) < 50 || len(parsePorts("web")) == 0 {
		t.Fatal("predefined port lists should not be empty")
	}
}

func TestRunPipelineAgainstLocalServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx/1.25.0")
		w.Header().Set("X-Powered-By", "PHP/8.2")
		_, _ = w.Write([]byte("<html><head><title>ScopeLite Test Page</title></head><body>ok</body></html>"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	st := testStore(t)
	tpl := &store.Template{
		ID: "tpl-test", Name: "test", Description: "",
		Steps: []store.TemplateStep{
			{Tool: "dns-resolve"},
			{Tool: "tcp-connect", Params: map[string]any{"ports": strconv.Itoa(port), "timeout": 500}},
			{Tool: "http-probe", Params: map[string]any{"timeout": 2000, "threads": 4}},
		},
		CreatedAt: store.Now(), UpdatedAt: store.Now(),
	}
	if err := st.CreateTemplate(tpl); err != nil {
		t.Fatalf("create template: %v", err)
	}
	states, _ := st.ToolStates()
	steps := BuildSteps(tpl, states)
	task := &store.Task{
		ID: "task-test", Name: "local", Targets: "localhost", TemplateID: tpl.ID, TemplateName: tpl.Name,
		Status: "pending", Steps: steps, Logs: []string{}, CreatedAt: store.Now(),
	}
	if err := st.CreateTask(task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	mgr := NewManager(st, 1)
	if err := mgr.Start(task.ID); err != nil {
		t.Fatalf("start: %v", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	var got *store.Task
	var err error
	for time.Now().Before(deadline) {
		got, err = st.GetTask(task.ID)
		if err != nil {
			t.Fatalf("get task: %v", err)
		}
		if got.Status == "done" || got.Status == "failed" || got.Status == "stopped" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.Status != "done" {
		t.Fatalf("task status = %s, error = %q, logs = %v", got.Status, got.Error, got.Logs)
	}
	if got.Progress != 100 {
		t.Fatalf("progress = %d", got.Progress)
	}
	assets, total, counts, err := st.ListAssets(store.AssetQuery{Page: 1, PageSize: 100, Task: task.ID})
	if err != nil {
		t.Fatalf("list assets: %v", err)
	}
	if total == 0 {
		t.Fatalf("expected assets, got none; logs=%v", got.Logs)
	}
	foundURL, foundService := false, false
	for _, a := range assets {
		if a.Type == "url" && a.StatusCode == 200 && a.Title == "ScopeLite Test Page" {
			foundURL = true
			if len(a.Tech) == 0 {
				t.Fatalf("expected tech detection on url asset")
			}
			for _, tech := range a.Tech {
				if tech == "Nginx" || tech == "PHP" {
					goto techOK
				}
			}
			t.Fatalf("tech does not contain Nginx/PHP: %v", a.Tech)
		techOK:
		}
		if a.Type == "service" && a.Port == port {
			foundService = true
		}
	}
	if !foundURL || !foundService {
		t.Fatalf("foundURL=%v foundService=%v counts=%v assets=%v", foundURL, foundService, counts, assets)
	}
}

func TestStopRunningTask(t *testing.T) {
	// A non-routable IP port keeps dialing until the context is cancelled.
	st := testStore(t)
	tpl := &store.Template{
		ID: "tpl-test2", Name: "slow",
		Steps:     []store.TemplateStep{{Tool: "tcp-connect", Params: map[string]any{"ports": "80,443,8000-8030", "timeout": 5000, "threads": 1}}},
		CreatedAt: store.Now(), UpdatedAt: store.Now(),
	}
	if err := st.CreateTemplate(tpl); err != nil {
		t.Fatalf("create template: %v", err)
	}
	states, _ := st.ToolStates()
	task := &store.Task{ID: "task-stop", Name: "slow", Targets: "192.0.2.1", TemplateID: tpl.ID, TemplateName: tpl.Name,
		Status: "pending", Steps: BuildSteps(tpl, states), Logs: []string{}, CreatedAt: store.Now()}
	if err := st.CreateTask(task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	mgr := NewManager(st, 1)
	if err := mgr.Start(task.ID); err != nil {
		t.Fatalf("start: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if !mgr.Stop(task.ID) {
		t.Fatal("expected running task to be cancellable")
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := st.GetTask(task.ID)
		if got != nil && got.Status == "stopped" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	got, _ := st.GetTask(task.ID)
	t.Fatalf("task did not stop in time: %+v", got)
}

func TestExternalToolImport(t *testing.T) {
	st := testStore(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-scanner.sh")
	body := "#!/bin/sh\nprintf 'www.example.org\\n203.0.113.77\\nhttp://www.example.org/login\\n203.0.113.77:8443\\n'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	if err := st.SaveToolConfig(store.ToolState{
		Key: "subdomain-brute", Enabled: true, Mode: "external", Path: script,
		Args:   "-f {targets_file} -w {wordlist} -t {threads}",
		Params: map[string]any{"wordlist": "subdomain-small", "threads": float64(5), "timeout": float64(1000)},
	}); err != nil {
		t.Fatalf("save tool config: %v", err)
	}
	tpl := &store.Template{
		ID: "tpl-ext", Name: "external",
		Steps:     []store.TemplateStep{{Tool: "subdomain-brute"}},
		CreatedAt: store.Now(), UpdatedAt: store.Now(),
	}
	if err := st.CreateTemplate(tpl); err != nil {
		t.Fatalf("create template: %v", err)
	}
	states, _ := st.ToolStates()
	steps := BuildSteps(tpl, states)
	if len(steps) != 1 || steps[0].Mode != "external" || steps[0].Path != script {
		t.Fatalf("step mode/path = %+v", steps)
	}
	task := &store.Task{
		ID: "task-ext", Name: "ext", Targets: "example.org", TemplateID: tpl.ID, TemplateName: tpl.Name,
		Status: "pending", Steps: steps, Logs: []string{}, CreatedAt: store.Now(),
	}
	if err := st.CreateTask(task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	mgr := NewManager(st, 1)
	if err := mgr.Start(task.ID); err != nil {
		t.Fatalf("start: %v", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	var got *store.Task
	var err error
	for time.Now().Before(deadline) {
		got, err = st.GetTask(task.ID)
		if err != nil {
			t.Fatalf("get task: %v", err)
		}
		if got.Status == "done" || got.Status == "failed" || got.Status == "stopped" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.Status != "done" {
		t.Fatalf("external task status = %s, error = %q, logs = %v", got.Status, got.Error, got.Logs)
	}
	_, total, counts, err := st.ListAssets(store.AssetQuery{Page: 1, PageSize: 100})
	if err != nil {
		t.Fatalf("list assets: %v", err)
	}
	if total < 4 {
		t.Fatalf("imported assets = %d (%v), want >= 4", total, counts)
	}
	if counts["domain"] == 0 || counts["ip"] == 0 || counts["service"] == 0 || counts["url"] == 0 {
		t.Fatalf("missing asset types: %v", counts)
	}
}

func TestBuiltinDictResolution(t *testing.T) {
	words, err := ResolveWords(nil, "subdomain", "small")
	if err != nil || len(words) != len(subdomainSmall) {
		t.Fatalf("legacy small dict = %d words, err %v", len(words), err)
	}
	if _, err := ResolveWords(nil, "subdomain", "missing-dict-id"); err == nil {
		t.Fatal("unknown dictionary should fail")
	}
	path, err := ResolveDictPath(nil, "dir", DictDirSmall)
	if err != nil {
		t.Fatalf("builtin dict path: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		t.Fatalf("builtin dict file: %v", err)
	}
}

func TestSubdomainBruteWildcardExclusion(t *testing.T) {
	st := testStore(t)
	oldLookup := lookupHostsFn
	defer func() { lookupHostsFn = oldLookup }()

	const root = "wild.test"
	// www resolves specifically; every other subdomain gets the wildcard IP.
	lookupHostsFn = func(ctx context.Context, host string, timeoutMs int) []string {
		if host == "www."+root {
			return []string{"192.0.2.10"}
		}
		if strings.HasSuffix(host, "."+root) {
			return []string{"192.0.2.99"}
		}
		return nil
	}

	runWith := func(taskID string, exclude bool) (int, []string, []string) {
		t.Helper()
		rc := NewRunContext(context.Background(), st, taskID, "", []string{root}, nil, nil)
		var logs []string
		var mu sync.Mutex
		rc.SetCallbacks(nil, func(msg string) {
			mu.Lock()
			logs = append(logs, msg)
			mu.Unlock()
		})
		def, _ := GetTool("subdomain-brute")
		params, err := def.NormalizeParams(map[string]any{"wordlist": "subdomain-small", "threads": 4, "exclude_wildcard": exclude})
		if err != nil {
			t.Fatalf("normalize params: %v", err)
		}
		if err := runSubdomainBrute(rc, params); err != nil {
			t.Fatalf("brute: %v", err)
		}
		assets, total, _, err := st.ListAssets(store.AssetQuery{Type: "domain", Task: taskID, Page: 1, PageSize: 100})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		_ = total
		values := make([]string, 0, len(assets))
		for _, a := range assets {
			values = append(values, a.Value)
		}
		return total, values, logs
	}

	// Default (exclude_wildcard=true): wildcard answers are dropped, www is kept.
	def, _ := GetTool("subdomain-brute")
	if d := def.DefaultParams()["exclude_wildcard"]; d != true {
		t.Fatalf("exclude_wildcard default = %v, want true", d)
	}
	total, values, logs := runWith("task-wild-on", true)
	if total != 1 || len(values) != 1 || values[0] != "www."+root {
		t.Fatalf("wildcard-excluded domains = %d %v, want only www.%s", total, values, root)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "检测到泛域名解析") || !strings.Contains(joined, "泛域名解析排除：跳过") {
		t.Fatalf("logs missing wildcard notices: %s", joined)
	}

	// Turning the option off keeps every resolved candidate.
	total, values, _ = runWith("task-wild-off", false)
	if total <= 1 {
		t.Fatalf("without exclusion expected many domains, got %d", total)
	}
	foundAPI := false
	for _, v := range values {
		if v == "api."+root {
			foundAPI = true
		}
	}
	if !foundAPI {
		t.Fatalf("without exclusion api.%s should be kept (%d domains)", root, len(values))
	}
}

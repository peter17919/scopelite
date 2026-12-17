package api

import (
	"testing"

	"scopelite/internal/store"
)

func TestEnterpriseCRUDAndRootRegistration(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	// Validation.
	if status, _ := e.do("POST", "/api/enterprises", map[string]any{"name": "  "}); status != 400 {
		t.Fatalf("empty enterprise name should be 400, got %d", status)
	}
	status, body := e.do("POST", "/api/enterprises", map[string]any{"name": "Acme 集团", "description": "主要客户"})
	if status != 201 {
		t.Fatalf("create enterprise = %d %v", status, body)
	}
	id, _ := body["id"].(string)
	if id == "" {
		t.Fatal("missing enterprise id")
	}
	// Case-insensitive duplicate name.
	if status, _ := e.do("POST", "/api/enterprises", map[string]any{"name": "acme 集团"}); status != 409 {
		t.Fatalf("duplicate enterprise name should be 409, got %d", status)
	}

	// Add roots: normalization + partial errors in one request.
	status, body = e.do("POST", "/api/enterprises/"+id+"/roots", map[string]any{
		"domains": []string{"Example.COM.", "https://api.example.com/login", "*.cdn.example.com", "bad domain!"},
	})
	if status != 200 {
		t.Fatalf("add roots = %d %v", status, body)
	}
	added, _ := body["added"].([]any)
	if len(added) != 3 {
		t.Fatalf("added = %v, want 3", added)
	}
	errs, _ := body["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("errors = %v, want 1 invalid entry", errs)
	}

	// Re-adding is idempotent and reports "existing".
	status, body = e.do("POST", "/api/enterprises/"+id+"/roots", map[string]any{"domains": []string{"example.com"}})
	if status != 200 || len(body["existing"].([]any)) != 1 || len(body["added"].([]any)) != 0 {
		t.Fatalf("re-add root = %d %v", status, body)
	}

	// Another enterprise cannot take an already assigned root.
	_, other := e.do("POST", "/api/enterprises", map[string]any{"name": "Beta Corp"})
	otherID := other["id"].(string)
	status, body = e.do("POST", "/api/enterprises/"+otherID+"/roots", map[string]any{"domains": []string{"example.com", "beta.example"}})
	if status != 200 {
		t.Fatalf("add roots to other = %d %v", status, body)
	}
	if got := len(body["added"].([]any)); got != 1 {
		t.Fatalf("other added = %d, want 1 (beta.example only)", got)
	}
	if errs := body["errors"].([]any); len(errs) != 1 || !containsSubstring(errs[0].(map[string]any)["message"].(string), "Acme") {
		t.Fatalf("expected conflict message referencing Acme, got %v", errs)
	}

	// List includes both with roots and counts.
	status, body = e.do("GET", "/api/enterprises", nil)
	if status != 200 {
		t.Fatalf("list enterprises = %d", status)
	}
	items := body["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("enterprises = %d, want 2", len(items))
	}
	first := items[0].(map[string]any)
	if first["name"] != "Acme 集团" || len(first["roots"].([]any)) != 3 {
		t.Fatalf("first enterprise = %v", first)
	}

	// Rename + duplicate conflict.
	status, body = e.do("PUT", "/api/enterprises/"+id, map[string]any{"name": "Acme Holdings", "description": "改名"})
	if status != 200 || body["name"] != "Acme Holdings" {
		t.Fatalf("rename = %d %v", status, body)
	}
	if status, _ := e.do("PUT", "/api/enterprises/"+id, map[string]any{"name": "Beta Corp"}); status != 409 {
		t.Fatalf("rename to existing name should be 409, got %d", status)
	}

	// Remove one root.
	treeStatus, treeBody := e.do("GET", "/api/enterprises/"+id+"/tree", nil)
	if treeStatus != 200 {
		t.Fatalf("tree = %d %v", treeStatus, treeBody)
	}
	roots := treeBody["roots"].([]any)
	firstRoot := roots[0].(map[string]any)
	rootID := firstRoot["rootId"].(string)
	if status, _ := e.do("DELETE", "/api/enterprises/"+id+"/roots/"+rootID, nil); status != 200 {
		t.Fatalf("delete root status = %d", status)
	}
	if status, _ := e.do("DELETE", "/api/enterprises/"+id+"/roots/"+rootID, nil); status != 404 {
		t.Fatalf("second delete root status = %d, want 404", status)
	}

	// Delete enterprise.
	if status, _ := e.do("DELETE", "/api/enterprises/"+id, nil); status != 200 {
		t.Fatalf("delete enterprise = %d", status)
	}
	if status, _ := e.do("GET", "/api/enterprises/"+id+"/tree", nil); status != 404 {
		t.Fatalf("deleted enterprise tree = %d, want 404", status)
	}
}

func containsSubstring(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestEnterpriseHierarchyAttribution(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	// Simulate previously-scanned assets (no enterprise existed at scan time).
	mustUpsert := func(in store.AssetInput) {
		t.Helper()
		if err := e.st.UpsertAsset(in); err != nil {
			t.Fatalf("upsert asset %s: %v", in.Value, err)
		}
	}
	const ipA, ipB = "203.0.113.10", "203.0.113.11"
	mustUpsert(store.AssetInput{Type: "domain", Value: "example.com", Host: "example.com", IP: ipA, Source: "dns-resolve", Raw: map[string]any{"ips": []any{ipA}}})
	mustUpsert(store.AssetInput{Type: "domain", Value: "www.example.com", Host: "www.example.com", IP: ipA, Source: "subdomain-brute", Raw: map[string]any{"ips": []any{ipA}}})
	mustUpsert(store.AssetInput{Type: "domain", Value: "api.example.com", Host: "api.example.com", IP: ipB, Source: "subdomain-brute", Raw: map[string]any{"ips": []any{ipB}}})
	mustUpsert(store.AssetInput{Type: "domain", Value: "unrelated.test", Host: "unrelated.test", IP: "198.51.100.5", Raw: map[string]any{"ips": []any{"198.51.100.5"}}})
	mustUpsert(store.AssetInput{Type: "ip", Value: ipA, IP: ipA})
	mustUpsert(store.AssetInput{Type: "ip", Value: ipB, IP: ipB})
	mustUpsert(store.AssetInput{Type: "service", Value: ipA + ":443", Host: ipA, IP: ipA, Port: 443, Scheme: "https", Service: "https", Source: "tcp-connect"})
	mustUpsert(store.AssetInput{Type: "service", Value: ipB + ":8443", Host: ipB, IP: ipB, Port: 8443, Scheme: "https", Service: "https", Source: "tcp-connect"})
	mustUpsert(store.AssetInput{Type: "url", Value: "https://www.example.com/", Host: "www.example.com", IP: ipA, Port: 443, Scheme: "https", StatusCode: 200, Title: "Home", Server: "nginx", Tech: []string{"Nginx"}, Source: "http-probe", Raw: map[string]any{"length": 10}})
	mustUpsert(store.AssetInput{Type: "url", Value: "https://api.example.com:8443/login", Host: "api.example.com", IP: ipB, Port: 8443, Scheme: "https", StatusCode: 401, Title: "Login", Source: "http-probe"})

	// Create enterprise, then add the root domain → assets attribute automatically.
	_, created := e.do("POST", "/api/enterprises", map[string]any{"name": "Acme 集团"})
	entID := created["id"].(string)
	status, addRes := e.do("POST", "/api/enterprises/"+entID+"/roots", map[string]any{"domains": []string{"example.com"}})
	if status != 200 || len(addRes["added"].([]any)) != 1 {
		t.Fatalf("add root = %d %v", status, addRes)
	}

	status, body := e.do("GET", "/api/enterprises/"+entID+"/tree", nil)
	if status != 200 {
		t.Fatalf("tree status = %d %v", status, body)
	}
	roots := body["roots"].([]any)
	if len(roots) != 1 {
		t.Fatalf("roots = %d, want 1", len(roots))
	}
	tree := roots[0].(map[string]any)
	if tree["rootDomain"] != "example.com" || tree["registered"] != true {
		t.Fatalf("root tree header = %v", tree["rootDomain"])
	}
	counts := tree["counts"].(map[string]any)
	// 2 subdomains (www + api, apex excluded), 2 IPs, 2 ports, 2 services, 2 URLs.
	if counts["subdomains"].(float64) != 2 || counts["ips"].(float64) != 2 || counts["ports"].(float64) != 2 || counts["services"].(float64) != 2 || counts["urls"].(float64) != 2 {
		t.Fatalf("root counts = %v", counts)
	}

	subs := tree["subdomains"].([]any)
	if len(subs) != 3 {
		t.Fatalf("subdomains nodes = %d, want 3 (apex + www + api): %v", len(subs), subs)
	}
	apex := subs[0].(map[string]any)
	if apex["host"] != "example.com" || apex["apex"] != true {
		t.Fatalf("first node should be apex: %v", apex)
	}
	if got := len(apex["ips"].([]any)); got != 1 {
		t.Fatalf("apex ips = %d, want 1", got)
	}

	byHost := map[string]map[string]any{}
	for _, raw := range subs {
		node := raw.(map[string]any)
		byHost[node["host"].(string)] = node
	}
	www := byHost["www.example.com"]
	if www == nil {
		t.Fatal("www.example.com missing from hierarchy")
	}
	wwwIPs := www["ips"].([]any)
	if len(wwwIPs) != 1 {
		t.Fatalf("www ips = %v", wwwIPs)
	}
	wwwIP := wwwIPs[0].(map[string]any)
	if wwwIP["ip"] != ipA {
		t.Fatalf("www ip = %v", wwwIP["ip"])
	}
	wwwPorts := wwwIP["ports"].([]any)
	if len(wwwPorts) != 1 {
		t.Fatalf("www ports = %v", wwwPorts)
	}
	wwwPort := wwwPorts[0].(map[string]any)
	if wwwPort["port"].(float64) != 443 {
		t.Fatalf("www port = %v", wwwPort["port"])
	}
	wwwServices := wwwPort["services"].([]any)
	if len(wwwServices) != 1 {
		t.Fatalf("www services = %v", wwwServices)
	}
	wwwService := wwwServices[0].(map[string]any)
	if wwwService["name"] != "https" {
		t.Fatalf("www service name = %v", wwwService["name"])
	}
	wwwURLs := wwwService["urls"].([]any)
	if len(wwwURLs) != 1 || wwwURLs[0].(map[string]any)["value"] != "https://www.example.com/" {
		t.Fatalf("www urls = %v", wwwURLs)
	}

	api := byHost["api.example.com"]
	apiPort := api["ips"].([]any)[0].(map[string]any)["ports"].([]any)[0].(map[string]any)
	if apiPort["port"].(float64) != 8443 {
		t.Fatalf("api port = %v", apiPort["port"])
	}
	apiURLs := apiPort["services"].([]any)[0].(map[string]any)["urls"].([]any)
	if len(apiURLs) != 1 || apiURLs[0].(map[string]any)["statusCode"].(float64) != 401 {
		t.Fatalf("api urls = %v", apiURLs)
	}

	// Enterprise-level counts equal the tree counts here.
	ent := body["enterprise"].(map[string]any)
	ec := ent["counts"].(map[string]any)
	if ec["subdomains"].(float64) != 2 || ec["urls"].(float64) != 2 {
		t.Fatalf("enterprise counts = %v", ec)
	}

	// Unrelated asset is not attributed.
	if status, list := e.do("GET", "/api/assets?q=unrelated", nil); status != 200 || list["total"].(float64) != 1 {
		t.Fatalf("unrelated asset should still exist in flat list")
	}

	// Root chain endpoint works with uppercase/trailing dot and reports registration.
	status, chain := e.do("GET", "/api/hierarchy/root?domain=EXAMPLE.COM.", nil)
	if status != 200 {
		t.Fatalf("root chain = %d %v", status, chain)
	}
	if chain["registered"] != true || chain["enterpriseName"] != "Acme 集团" {
		t.Fatalf("chain registration = %v / %v", chain["registered"], chain["enterpriseName"])
	}
	if len(chain["subdomains"].([]any)) != 3 {
		t.Fatalf("chain subdomains = %v", chain["subdomains"])
	}

	// An unregistered root still builds a chain from assets (apex only here).
	status, chain = e.do("GET", "/api/hierarchy/root?domain=unrelated.test", nil)
	if status != 200 || chain["registered"] != false {
		t.Fatalf("unregistered chain = %d %v", status, chain)
	}
	if len(chain["subdomains"].([]any)) != 1 {
		t.Fatalf("unregistered chain subdomains = %v", chain["subdomains"])
	}
	if status, _ := e.do("GET", "/api/hierarchy/root?domain=not a domain", nil); status != 400 {
		t.Fatalf("invalid root chain query should be 400, got %d", status)
	}

	// Removing the root releases attribution but keeps the assets.
	treeRootID := tree["rootId"].(string)
	if status, _ := e.do("DELETE", "/api/enterprises/"+entID+"/roots/"+treeRootID, nil); status != 200 {
		t.Fatalf("delete root status = %d", status)
	}
	_, body = e.do("GET", "/api/enterprises/"+entID+"/tree", nil)
	if len(body["roots"].([]any)) != 0 {
		t.Fatalf("roots after delete = %v", body["roots"])
	}
	if status, list := e.do("GET", "/api/assets?q=example.com", nil); status != 200 || list["total"].(float64) == 0 {
		t.Fatalf("assets should remain after releasing root: %v", list)
	}
}

func TestTaskCanScanEnterpriseRoots(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	// Create an empty enterprise: using it as a task target must fail cleanly.
	_, created := e.do("POST", "/api/enterprises", map[string]any{"name": "根域名巡检企业"})
	entID := created["id"].(string)
	if status, body := e.do("POST", "/api/tasks", map[string]any{
		"name": "empty enterprise", "templateId": "builtin-quick", "enterpriseId": entID,
	}); status != 400 || !containsSubstring(body["error"].(string), "根域名") {
		t.Fatalf("empty enterprise task should be 400 with a root-domain hint, got %d %v", status, body)
	}

	// Unknown enterprise is rejected.
	if status, _ := e.do("POST", "/api/tasks", map[string]any{
		"name": "unknown", "templateId": "builtin-quick", "enterpriseId": "missing",
	}); status != 400 {
		t.Fatalf("unknown enterprise should be 400, got %d", status)
	}

	// Register two roots; the task must pick these automatically and ignore
	// whatever targets the client sent.
	if status, body := e.do("POST", "/api/enterprises/"+entID+"/roots", map[string]any{
		"domains": []string{"localhost", "sub.localhost"},
	}); status != 200 || len(body["added"].([]any)) != 2 {
		t.Fatalf("add roots = %d %v", status, body)
	}
	status, body := e.do("POST", "/api/tasks", map[string]any{
		"name": "企业根域名巡检", "templateId": "builtin-quick", "enterpriseId": entID,
		"targets": "ignored.invalid",
	})
	if status != 201 {
		t.Fatalf("enterprise task create = %d %v", status, body)
	}
	taskID := body["id"].(string)

	status, detail := e.do("GET", "/api/tasks/"+taskID, nil)
	if status != 200 {
		t.Fatalf("get task = %d %v", status, detail)
	}
	task := detail["task"].(map[string]any)
	if task["enterpriseId"] != entID || task["enterpriseName"] != "根域名巡检企业" {
		t.Fatalf("task enterprise fields = %v / %v", task["enterpriseId"], task["enterpriseName"])
	}
	if task["targets"] != "localhost\nsub.localhost" {
		t.Fatalf("task targets = %q, want enterprise roots", task["targets"])
	}
	if task["targetCount"].(float64) != 2 {
		t.Fatalf("targetCount = %v, want 2", task["targetCount"])
	}
	if containsSubstring(task["targets"].(string), "ignored.invalid") {
		t.Fatal("client-supplied targets must not be used when an enterprise is selected")
	}

	// The list response also carries the enterprise snapshot for badges.
	status, list := e.do("GET", "/api/tasks", nil)
	if status != 200 {
		t.Fatalf("list tasks = %d", status)
	}
	found := false
	for _, raw := range list["items"].([]any) {
		item := raw.(map[string]any)
		if item["id"] == taskID {
			found = item["enterpriseName"] == "根域名巡检企业" && item["enterpriseId"] == entID
		}
	}
	if !found {
		t.Fatalf("task list does not carry enterprise snapshot: %v", list["items"])
	}

	// Clean up the running task and enterprise.
	e.do("POST", "/api/tasks/"+taskID+"/stop", nil)
	if status, _ := e.do("DELETE", "/api/tasks/"+taskID, nil); status != 200 {
		t.Fatalf("delete task = %d", status)
	}
}

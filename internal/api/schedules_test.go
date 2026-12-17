package api

import (
	"net/http"
	"testing"
)

func TestScheduleCRUDAndRunNow(t *testing.T) {
	e := newTestEnv(t)
	e.login()

	_, created := e.do("POST", "/api/enterprises", map[string]any{"name": "定时测试企业"})
	entID := created["id"].(string)
	if status, body := e.do("POST", "/api/enterprises/"+entID+"/roots", map[string]any{"domains": []string{"localhost"}}); status != 200 {
		t.Fatalf("add root = %d %v", status, body)
	}

	body := map[string]any{
		"name": "每日本机巡检", "enterpriseId": entID, "templateId": "builtin-quick",
		"frequency": "daily", "timeOfDay": "02:00",
	}
	status, createdSched := e.do("POST", "/api/schedules", body)
	if status != http.StatusCreated {
		t.Fatalf("create schedule = %d %v", status, createdSched)
	}
	item := createdSched["item"].(map[string]any)
	id := item["id"].(string)
	if item["enterpriseName"] != "定时测试企业" || item["nextRunAt"] == "" || item["enabled"] != true {
		t.Fatalf("created schedule = %v", item)
	}

	_, list := e.do("GET", "/api/schedules", nil)
	if len(list["items"].([]any)) != 1 {
		t.Fatalf("schedule list = %v", list)
	}

	status, updated := e.do("PUT", "/api/schedules/"+id, map[string]any{
		"name": "每 2 小时本机巡检", "enterpriseId": entID, "templateId": "builtin-quick",
		"frequency": "hourly", "intervalHours": 2, "timeOfDay": "02:00",
	})
	if status != 200 {
		t.Fatalf("update schedule = %d %v", status, updated)
	}
	uis := updated["item"].(map[string]any)
	if uis["frequency"] != "hourly" || uis["intervalHours"].(float64) != 2 || uis["name"] != "每 2 小时本机巡检" {
		t.Fatalf("updated item = %v", uis)
	}

	status, toggled := e.do("POST", "/api/schedules/"+id+"/toggle", nil)
	off := toggled["item"].(map[string]any)
	if status != 200 || off["enabled"] != false || off["nextRunAt"] != nil {
		t.Fatalf("toggle off = %d %v", status, toggled)
	}
	status, toggled = e.do("POST", "/api/schedules/"+id+"/toggle", nil)
	if status != 200 || toggled["item"].(map[string]any)["enabled"] != true || toggled["item"].(map[string]any)["nextRunAt"] == "" {
		t.Fatalf("toggle on = %d %v", status, toggled)
	}

	// Run now creates an enterprise-scoped task using current roots.
	status, ran := e.do("POST", "/api/schedules/"+id+"/run", nil)
	if status != 200 {
		t.Fatalf("run schedule = %d %v", status, ran)
	}
	taskID := ran["taskId"].(string)
	_, detail := e.do("GET", "/api/tasks/"+taskID, nil)
	task := detail["task"].(map[string]any)
	if task["enterpriseId"] != entID || task["enterpriseName"] != "定时测试企业" || task["targets"] != "localhost" {
		t.Fatalf("scheduled task = %v", task)
	}
	if len(task["steps"].([]any)) == 0 {
		t.Fatalf("scheduled task has no steps: %v", task)
	}
	e.do("POST", "/api/tasks/"+taskID+"/stop", nil)
	e.do("DELETE", "/api/tasks/"+taskID, nil)

	if status, _ := e.do("DELETE", "/api/schedules/"+id, nil); status != 200 {
		t.Fatalf("delete schedule = %d", status)
	}
	_, list = e.do("GET", "/api/schedules", nil)
	if len(list["items"].([]any)) != 0 {
		t.Fatalf("schedule not deleted: %v", list)
	}
}

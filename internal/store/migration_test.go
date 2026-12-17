package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestOpenMigratesLegacyTasksTable makes sure databases created by the
// previous build (without enterprise_id / enterprise_name) still open and can
// persist tasks with the new fields.
func TestOpenMigratesLegacyTasksTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	_, err = raw.Exec(`CREATE TABLE tasks (
	  id TEXT PRIMARY KEY, name TEXT NOT NULL, targets TEXT NOT NULL,
	  project TEXT NOT NULL DEFAULT '', template_id TEXT NOT NULL DEFAULT '',
	  template_name TEXT NOT NULL DEFAULT '', status TEXT NOT NULL,
	  progress INTEGER NOT NULL DEFAULT 0, stage TEXT NOT NULL DEFAULT '',
	  target_count INTEGER NOT NULL DEFAULT 0, asset_count INTEGER NOT NULL DEFAULT 0,
	  error TEXT NOT NULL DEFAULT '', steps TEXT NOT NULL DEFAULT '[]',
	  logs TEXT NOT NULL DEFAULT '[]', created_at TEXT NOT NULL,
	  started_at TEXT NOT NULL DEFAULT '', ended_at TEXT NOT NULL DEFAULT ''
	)`)
	if err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO tasks (id, name, targets, status, created_at) VALUES ('old', 'old task', 'example.com', 'done', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}
	_ = raw.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open legacy db: %v", err)
	}
	defer st.Close()

	old, err := st.GetTask("old")
	if err != nil {
		t.Fatalf("legacy row should load: %v", err)
	}
	if old.EnterpriseID != "" || old.EnterpriseName != "" {
		t.Fatalf("legacy row enterprise fields = %q / %q", old.EnterpriseID, old.EnterpriseName)
	}

	nt := &Task{
		ID: "new", Name: "new task", Targets: "localhost", Status: "done",
		EnterpriseID: "ent-1", EnterpriseName: "Acme", CreatedAt: Now(),
		Steps: []TaskStep{}, Logs: []string{},
	}
	if err := st.CreateTask(nt); err != nil {
		t.Fatalf("CreateTask after migration: %v", err)
	}
	got, err := st.GetTask("new")
	if err != nil {
		t.Fatalf("GetTask after migration: %v", err)
	}
	if got.EnterpriseID != "ent-1" || got.EnterpriseName != "Acme" {
		t.Fatalf("enterprise fields not persisted: %+v", got)
	}
	if err := st.UpdateTask(got); err != nil {
		t.Fatalf("UpdateTask after migration: %v", err)
	}
}

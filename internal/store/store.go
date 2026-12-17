package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the SQLite / PostgreSQL database.
type Store struct {
	db          *DB
	dictDirPath string
}

// NewID returns a short random identifier used for every entity.
func NewID() string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Now returns the canonical timestamp format used in the database.
func Now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

const schema = `
CREATE TABLE IF NOT EXISTS assets (
  id TEXT PRIMARY KEY,
  type TEXT NOT NULL,
  value TEXT NOT NULL,
  host TEXT NOT NULL DEFAULT '',
  ip TEXT NOT NULL DEFAULT '',
  port INTEGER NOT NULL DEFAULT 0,
  scheme TEXT NOT NULL DEFAULT '',
  service TEXT NOT NULL DEFAULT '',
  status_code INTEGER NOT NULL DEFAULT 0,
  title TEXT NOT NULL DEFAULT '',
  server TEXT NOT NULL DEFAULT '',
  tech TEXT NOT NULL DEFAULT '[]',
  project TEXT NOT NULL DEFAULT '',
  task_id TEXT NOT NULL DEFAULT '',
  first_task_id TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT '',
  tags TEXT NOT NULL DEFAULT '[]',
  raw TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(type, value)
);
CREATE INDEX IF NOT EXISTS idx_assets_type ON assets(type);
CREATE INDEX IF NOT EXISTS idx_assets_task ON assets(task_id);
CREATE INDEX IF NOT EXISTS idx_assets_first_task ON assets(first_task_id);
CREATE INDEX IF NOT EXISTS idx_assets_project ON assets(project);

CREATE TABLE IF NOT EXISTS tasks (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  targets TEXT NOT NULL,
  project TEXT NOT NULL DEFAULT '',
  enterprise_id TEXT NOT NULL DEFAULT '',
  enterprise_name TEXT NOT NULL DEFAULT '',
  template_id TEXT NOT NULL DEFAULT '',
  template_name TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  progress INTEGER NOT NULL DEFAULT 0,
  stage TEXT NOT NULL DEFAULT '',
  target_count INTEGER NOT NULL DEFAULT 0,
  asset_count INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '',
  steps TEXT NOT NULL DEFAULT '[]',
  logs TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL,
  started_at TEXT NOT NULL DEFAULT '',
  ended_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS scan_schedules (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  enterprise_id TEXT NOT NULL,
  enterprise_name TEXT NOT NULL DEFAULT '',
  template_id TEXT NOT NULL,
  template_name TEXT NOT NULL DEFAULT '',
  frequency TEXT NOT NULL DEFAULT 'daily',
  time_of_day TEXT NOT NULL DEFAULT '02:00',
  weekday INTEGER NOT NULL DEFAULT 1,
  interval_hours INTEGER NOT NULL DEFAULT 24,
  enabled INTEGER NOT NULL DEFAULT 1,
  next_run_at TEXT NOT NULL DEFAULT '',
  last_run_at TEXT NOT NULL DEFAULT '',
  last_status TEXT NOT NULL DEFAULT '',
  last_error TEXT NOT NULL DEFAULT '',
  last_task_id TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_scan_schedules_next ON scan_schedules(enabled, next_run_at);

CREATE TABLE IF NOT EXISTS templates (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  steps TEXT NOT NULL DEFAULT '[]',
  builtin INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tools (
  key TEXT PRIMARY KEY,
  enabled INTEGER NOT NULL DEFAULT 1,
  params TEXT NOT NULL DEFAULT '{}',
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  username TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS api_keys (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  prefix TEXT NOT NULL,
  key_hash TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL,
  last_used_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS dictionaries (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  kind TEXT NOT NULL DEFAULT 'generic',
  filename TEXT NOT NULL,
  size INTEGER NOT NULL DEFAULT 0,
  lines INTEGER NOT NULL DEFAULT 0,
  builtin INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS enterprises (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS enterprise_roots (
  id TEXT PRIMARY KEY,
  enterprise_id TEXT NOT NULL,
  root_domain TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_enterprise_roots_enterprise ON enterprise_roots(enterprise_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_enterprises_name ON enterprises (lower(name));
`

// Open opens (and migrates) a SQLite file or PostgreSQL database.
// A dsn beginning with postgres://, postgresql:// or a libpq keyword string
// (host=…) uses PostgreSQL via pgx; anything else is treated as a SQLite file.
// The SQLite path remains supported for local development and the test suite.
func Open(dsn string) (*Store, error) {
	if dsn == "" {
		dsn = "scopelite.db"
	}
	kind := driverSQLite
	openDSN := dsn
	if isPostgresDSN(dsn) {
		kind = driverPostgres
	} else {
		openDSN = "file:" + dsn + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
		if dsn == ":memory:" {
			openDSN = "file::memory:?cache=shared"
		}
	}
	driverName := string(kind)
	if kind == driverPostgres {
		driverName = "pgx"
	}
	rawDB, err := sql.Open(driverName, openDSN)
	if err != nil {
		return nil, err
	}
	db := &DB{DB: rawDB, driver: kind}
	if kind == driverSQLite {
		// One connection keeps SQLite writes deterministic for this single-process app.
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(16)
		db.SetMaxIdleConns(8)
	}
	if err := execSchema(db, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	// CREATE TABLE IF NOT EXISTS does not add columns to databases created by
	// older builds, so additive migrations are applied explicitly here.
	if err := ensureColumn(db, "tasks", "enterprise_id", "enterprise_id TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate tasks.enterprise_id: %w", err)
	}
	if err := ensureColumn(db, "tasks", "enterprise_name", "enterprise_name TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate tasks.enterprise_name: %w", err)
	}
	for _, col := range [][2]string{
		{"display_name", "display_name TEXT NOT NULL DEFAULT ''"},
		{"description", "description TEXT NOT NULL DEFAULT ''"},
		{"mode", "mode TEXT NOT NULL DEFAULT 'builtin'"},
		{"path", "path TEXT NOT NULL DEFAULT ''"},
		{"args", "args TEXT NOT NULL DEFAULT ''"},
	} {
		if err := ensureColumn(db, "tools", col[0], col[1]); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("migrate tools.%s: %w", col[0], err)
		}
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Ping checks connectivity.
func (s *Store) Ping() error { return s.db.Ping() }

func marshal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

func unmarshalMap(raw string) map[string]any {
	out := map[string]any{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func unmarshalSlice(raw string) []string {
	out := []string{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
		if out == nil {
			out = []string{}
		}
	}
	return out
}

func marshalSlice(v []string) string {
	if v == nil {
		return "[]"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func unmarshalSteps(raw string) []TaskStep {
	out := []TaskStep{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
		if out == nil {
			out = []TaskStep{}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Assets
// ---------------------------------------------------------------------------

const assetColumns = `a.id, a.type, a.value, a.host, a.ip, a.port, a.scheme, a.service,
 a.status_code, a.title, a.server, a.tech, a.project, a.task_id, a.first_task_id,
 a.source, a.tags, a.raw, a.created_at, a.updated_at, COALESCE(t.name, '')`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAsset(r rowScanner) (Asset, error) {
	var a Asset
	var tech, tags, raw string
	err := r.Scan(&a.ID, &a.Type, &a.Value, &a.Host, &a.IP, &a.Port, &a.Scheme, &a.Service,
		&a.StatusCode, &a.Title, &a.Server, &tech, &a.Project, &a.TaskID, &a.FirstTaskID,
		&a.Source, &tags, &raw, &a.CreatedAt, &a.UpdatedAt, &a.TaskName)
	if err != nil {
		return a, err
	}
	a.Tech = unmarshalSlice(tech)
	a.Tags = unmarshalSlice(tags)
	a.Raw = unmarshalMap(raw)
	return a, nil
}

// UpsertAsset inserts a new asset or merges newly learned fields into the
// existing row with the same (type, value).
func (s *Store) UpsertAsset(in AssetInput) error {
	in.Type = strings.TrimSpace(in.Type)
	in.Value = strings.TrimSpace(in.Value)
	if in.Type == "" || in.Value == "" {
		return fmt.Errorf("asset type and value are required")
	}
	now := Now()
	tech := marshalSlice(in.Tech)
	tags := marshalSlice(in.Tags)
	raw := "{}"
	if in.Raw != nil {
		raw = marshal(in.Raw)
	}
	_, err := s.db.Exec(`
INSERT INTO assets (id,type,value,host,ip,port,scheme,service,status_code,title,server,tech,project,task_id,first_task_id,source,tags,raw,created_at,updated_at)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(type,value) DO UPDATE SET
  host = CASE WHEN excluded.host <> '' THEN excluded.host ELSE assets.host END,
  ip = CASE WHEN excluded.ip <> '' THEN excluded.ip ELSE assets.ip END,
  port = CASE WHEN excluded.port <> 0 THEN excluded.port ELSE assets.port END,
  scheme = CASE WHEN excluded.scheme <> '' THEN excluded.scheme ELSE assets.scheme END,
  service = CASE WHEN excluded.service <> '' THEN excluded.service ELSE assets.service END,
  status_code = CASE WHEN excluded.status_code <> 0 THEN excluded.status_code ELSE assets.status_code END,
  title = CASE WHEN excluded.title <> '' THEN excluded.title ELSE assets.title END,
  server = CASE WHEN excluded.server <> '' THEN excluded.server ELSE assets.server END,
  tech = CASE WHEN excluded.tech <> '[]' THEN excluded.tech ELSE assets.tech END,
  project = CASE WHEN excluded.project <> '' THEN excluded.project ELSE assets.project END,
  task_id = CASE WHEN excluded.task_id <> '' THEN excluded.task_id ELSE assets.task_id END,
  source = CASE WHEN excluded.source <> '' THEN excluded.source ELSE assets.source END,
  tags = CASE WHEN excluded.tags <> '[]' THEN excluded.tags ELSE assets.tags END,
  raw = CASE WHEN excluded.raw <> '{}' THEN excluded.raw ELSE assets.raw END,
  updated_at = excluded.updated_at`,
		NewID(), in.Type, in.Value, in.Host, in.IP, in.Port, in.Scheme, in.Service,
		in.StatusCode, in.Title, in.Server, tech, in.Project, in.TaskID, nullableTaskID(in.TaskID),
		in.Source, tags, raw, now, now)
	return err
}

func nullableTaskID(id string) string { return id }

func buildAssetWhere(q AssetQuery, includeType bool) (string, []any) {
	var conds []string
	var args []any
	if includeType && q.Type != "" && q.Type != "all" {
		conds = append(conds, "a.type = ?")
		args = append(args, q.Type)
	}
	if term := strings.TrimSpace(q.Q); term != "" {
		like := "%" + term + "%"
		conds = append(conds, "(a.value LIKE ? OR a.host LIKE ? OR a.ip LIKE ? OR a.title LIKE ? OR a.service LIKE ? OR a.server LIKE ? OR a.tech LIKE ?)")
		for i := 0; i < 7; i++ {
			args = append(args, like)
		}
	}
	if p := strings.TrimSpace(q.Project); p != "" {
		conds = append(conds, "a.project = ?")
		args = append(args, p)
	}
	if t := strings.TrimSpace(q.Task); t != "" {
		conds = append(conds, "(a.task_id = ? OR a.first_task_id = ?)")
		args = append(args, t, t)
	}
	if len(conds) == 0 {
		return "WHERE 1=1", args
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

// ListAssets returns a page of assets, the total matching count and per-type
// counts that respect all filters except the type tab itself.
func (s *Store) ListAssets(q AssetQuery) ([]Asset, int, map[string]int, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 {
		q.PageSize = 20
	}
	if q.PageSize > 200 {
		q.PageSize = 200
	}
	where, args := buildAssetWhere(q, true)

	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM assets a "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, err
	}

	// type counts ignore the type filter
	whereAll, argsAll := buildAssetWhere(q, false)
	counts := map[string]int{}
	rows, err := s.db.Query("SELECT a.type, COUNT(*) FROM assets a "+whereAll+" GROUP BY a.type", argsAll...)
	if err != nil {
		return nil, 0, nil, err
	}
	for rows.Next() {
		var t string
		var c int
		if err := rows.Scan(&t, &c); err != nil {
			rows.Close()
			return nil, 0, nil, err
		}
		counts[t] = c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, nil, err
	}

	listArgs := append(append([]any{}, args...), q.PageSize, (q.Page-1)*q.PageSize)
	rows, err = s.db.Query(`SELECT `+assetColumns+` FROM assets a LEFT JOIN tasks t ON t.id = a.task_id `+
		where+` ORDER BY a.updated_at DESC, a.value ASC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, nil, err
	}
	defer rows.Close()
	items := []Asset{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		items = append(items, a)
	}
	return items, total, counts, rows.Err()
}

// GetAsset fetches one asset by id.
func (s *Store) GetAsset(id string) (*Asset, error) {
	row := s.db.QueryRow(`SELECT `+assetColumns+` FROM assets a LEFT JOIN tasks t ON t.id = a.task_id WHERE a.id = ?`, id)
	a, err := scanAsset(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// DeleteAsset removes one asset.
func (s *Store) DeleteAsset(id string) error {
	res, err := s.db.Exec("DELETE FROM assets WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAssets removes several assets and returns the affected row count.
func (s *Store) DeleteAssets(ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	res, err := s.db.Exec("DELETE FROM assets WHERE id IN ("+ph+")", args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CountTaskAssets counts assets first seen or last seen by a task.
func (s *Store) CountTaskAssets(taskID string) (int, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM assets WHERE task_id = ? OR first_task_id = ?", taskID, taskID).Scan(&n)
	return n, err
}

// TaskAssets returns the most recently updated assets linked to a task.
func (s *Store) TaskAssets(taskID string, limit int) ([]Asset, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT `+assetColumns+` FROM assets a LEFT JOIN tasks t ON t.id = a.task_id
 WHERE a.task_id = ? OR a.first_task_id = ? ORDER BY a.updated_at DESC LIMIT ?`, taskID, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Asset{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Tasks
// ---------------------------------------------------------------------------

const taskColumns = `id, name, targets, project, enterprise_id, enterprise_name, template_id, template_name, status, progress,
 stage, target_count, asset_count, error, steps, logs, created_at, started_at, ended_at`

func scanTask(r rowScanner, withLogs bool) (Task, error) {
	var t Task
	var steps, logs string
	err := r.Scan(&t.ID, &t.Name, &t.Targets, &t.Project, &t.EnterpriseID, &t.EnterpriseName,
		&t.TemplateID, &t.TemplateName, &t.Status,
		&t.Progress, &t.Stage, &t.TargetCount, &t.AssetCount, &t.Error, &steps, &logs,
		&t.CreatedAt, &t.StartedAt, &t.EndedAt)
	if err != nil {
		return t, err
	}
	t.Steps = unmarshalSteps(steps)
	if withLogs {
		t.Logs = unmarshalSlice(logs)
	}
	return t, nil
}

// CreateTask inserts a new task.
func (s *Store) CreateTask(t *Task) error {
	_, err := s.db.Exec(`INSERT INTO tasks (`+taskColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.ID, t.Name, t.Targets, t.Project, t.EnterpriseID, t.EnterpriseName,
		t.TemplateID, t.TemplateName, t.Status, t.Progress,
		t.Stage, t.TargetCount, t.AssetCount, t.Error, marshal(t.Steps), marshalSlice(t.Logs),
		t.CreatedAt, t.StartedAt, t.EndedAt)
	return err
}

// UpdateTask persists the mutable state of a task.
func (s *Store) UpdateTask(t *Task) error {
	res, err := s.db.Exec(`UPDATE tasks SET name=?, targets=?, project=?, enterprise_id=?, enterprise_name=?,
 template_id=?, template_name=?,
 status=?, progress=?, stage=?, target_count=?, asset_count=?, error=?, steps=?, logs=?,
 started_at=?, ended_at=? WHERE id=?`,
		t.Name, t.Targets, t.Project, t.EnterpriseID, t.EnterpriseName,
		t.TemplateID, t.TemplateName,
		t.Status, t.Progress, t.Stage, t.TargetCount, t.AssetCount, t.Error, marshal(t.Steps),
		marshalSlice(t.Logs), t.StartedAt, t.EndedAt, t.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetTask loads a task including logs.
func (s *Store) GetTask(id string) (*Task, error) {
	row := s.db.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id = ?`, id)
	t, err := scanTask(row, true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListTasks lists tasks newest first, optionally filtered by status.
func (s *Store) ListTasks(status string, limit int) ([]Task, error) {
	if limit <= 0 {
		limit = 100
	}
	query := `SELECT ` + taskColumns + ` FROM tasks`
	var args []any
	if status != "" && status != "all" {
		query += " WHERE status = ?"
		args = append(args, status)
	}
	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteTask removes a task row (assets are kept as a historical index).
func (s *Store) DeleteTask(id string) error {
	res, err := s.db.Exec("DELETE FROM tasks WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// InterruptStaleTasks marks tasks left running/pending by a previous process as failed.
func (s *Store) InterruptStaleTasks() error {
	_, err := s.db.Exec(`UPDATE tasks SET status='failed', error='服务重启，任务已中断', ended_at=? WHERE status IN ('running','pending')`, Now())
	return err
}

// TaskStatusCounts returns counts grouped by status.
func (s *Store) TaskStatusCounts() (map[string]int, error) {
	rows, err := s.db.Query("SELECT status, COUNT(*) FROM tasks GROUP BY status")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Templates
// ---------------------------------------------------------------------------

const templateColumns = `id, name, description, steps, builtin, created_at, updated_at`

func scanTemplate(r rowScanner) (Template, error) {
	var t Template
	var steps string
	var builtin int
	if err := r.Scan(&t.ID, &t.Name, &t.Description, &steps, &builtin, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return t, err
	}
	_ = json.Unmarshal([]byte(steps), &t.Steps)
	if t.Steps == nil {
		t.Steps = []TemplateStep{}
	}
	t.Builtin = builtin == 1
	return t, nil
}

// ListTemplates returns all templates ordered by builtin desc, name.
func (s *Store) ListTemplates() ([]Template, error) {
	rows, err := s.db.Query("SELECT " + templateColumns + " FROM templates ORDER BY builtin DESC, name ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Template{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTemplate loads one template.
func (s *Store) GetTemplate(id string) (*Template, error) {
	row := s.db.QueryRow("SELECT "+templateColumns+" FROM templates WHERE id = ?", id)
	t, err := scanTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// CreateTemplate inserts a template.
func (s *Store) CreateTemplate(t *Template) error {
	_, err := s.db.Exec("INSERT INTO templates ("+templateColumns+") VALUES (?,?,?,?,?,?,?)",
		t.ID, t.Name, t.Description, marshal(t.Steps), boolInt(t.Builtin), t.CreatedAt, t.UpdatedAt)
	return err
}

// UpdateTemplate updates name, description and steps.
func (s *Store) UpdateTemplate(t *Template) error {
	res, err := s.db.Exec("UPDATE templates SET name=?, description=?, steps=?, updated_at=? WHERE id=?",
		t.Name, t.Description, marshal(t.Steps), t.UpdatedAt, t.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteTemplate removes a template by id.
func (s *Store) DeleteTemplate(id string) error {
	res, err := s.db.Exec("DELETE FROM templates WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CountTemplates returns the template count.
func (s *Store) CountTemplates() (int, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM templates").Scan(&n)
	return n, err
}

// ---------------------------------------------------------------------------
// Tools
// ---------------------------------------------------------------------------

// EnsureTool seeds a tool row with default params if it doesn't exist yet.
func (s *Store) EnsureTool(key string, defaultEnabled bool, defaults map[string]any) error {
	var exists int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM tools WHERE key = ?", key).Scan(&exists); err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	_, err := s.db.Exec("INSERT INTO tools (key, enabled, params, updated_at) VALUES (?,?,?,?)",
		key, boolInt(defaultEnabled), marshal(defaults), Now())
	return err
}

// ToolStates returns all persisted tool configurations keyed by tool key.
func (s *Store) ToolStates() (map[string]ToolState, error) {
	rows, err := s.db.Query("SELECT key, enabled, display_name, description, mode, path, args, params, updated_at FROM tools")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]ToolState{}
	for rows.Next() {
		var st ToolState
		var enabled int
		var params string
		if err := rows.Scan(&st.Key, &enabled, &st.DisplayName, &st.Description, &st.Mode, &st.Path, &st.Args, &params, &st.UpdatedAt); err != nil {
			return nil, err
		}
		st.Enabled = enabled == 1
		if st.Mode == "" {
			st.Mode = "builtin"
		}
		st.Params = unmarshalMap(params)
		out[st.Key] = st
	}
	return out, rows.Err()
}

// SaveToolState persists the editable configuration of a tool.
func (s *Store) SaveToolState(key string, enabled bool, params map[string]any) error {
	return s.SaveToolConfig(ToolState{Key: key, Enabled: enabled, Params: params, Mode: "builtin"})
}

// SaveToolConfig persists the full editable configuration of a tool.
func (s *Store) SaveToolConfig(st ToolState) error {
	mode := st.Mode
	if mode != "external" {
		mode = "builtin"
	}
	res, err := s.db.Exec(`UPDATE tools SET enabled=?, display_name=?, description=?, mode=?, path=?, args=?, params=?, updated_at=? WHERE key=?`,
		boolInt(st.Enabled), st.DisplayName, st.Description, mode, st.Path, st.Args, marshal(st.Params), Now(), st.Key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ToolCounts returns (enabled, total).
func (s *Store) ToolCounts() (int, int, error) {
	var enabled, total int
	if err := s.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(enabled),0) FROM tools").Scan(&total, &enabled); err != nil {
		return 0, 0, err
	}
	return enabled, total, nil
}

// ---------------------------------------------------------------------------
// Users & settings
// ---------------------------------------------------------------------------

// GetUser looks up a user by username.
func (s *Store) GetUser(username string) (*User, error) {
	var u User
	err := s.db.QueryRow("SELECT id, username, password_hash FROM users WHERE username = ?", username).
		Scan(&u.ID, &u.Username, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// CreateUser inserts a user if the username is free.
func (s *Store) CreateUser(username, passwordHash string) error {
	_, err := s.db.Exec("INSERT INTO users (id, username, password_hash) VALUES (?,?,?)", NewID(), username, passwordHash)
	return err
}

// SetPassword updates a user's password hash.
func (s *Store) SetPassword(username, passwordHash string) error {
	res, err := s.db.Exec("UPDATE users SET password_hash=? WHERE username=?", passwordHash, username)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetSetting reads a setting value (empty string if absent).
func (s *Store) GetSetting(key string) (string, error) {
	var v string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSetting writes a setting value.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// ---------------------------------------------------------------------------
// Overview
// ---------------------------------------------------------------------------

// GetOverview gathers the dashboard summary.
func (s *Store) GetOverview() (*Overview, error) {
	ov := &Overview{AssetByType: map[string]int{}, TypeCounts: map[string]int{}, Daily: []DailyCount{}}

	rows, err := s.db.Query("SELECT type, COUNT(*) FROM assets GROUP BY type")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			rows.Close()
			return nil, err
		}
		ov.AssetByType[t] = n
		ov.AssetTotal += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := s.db.QueryRow("SELECT COUNT(*) FROM tasks").Scan(&ov.TaskTotal); err != nil {
		return nil, err
	}
	statuses, err := s.TaskStatusCounts()
	if err != nil {
		return nil, err
	}
	ov.TaskRunning = statuses["running"] + statuses["pending"]
	ov.TaskDone = statuses["done"]
	if err := s.db.QueryRow("SELECT COUNT(*) FROM templates").Scan(&ov.TemplateCnt); err != nil {
		return nil, err
	}
	enabled, total, err := s.ToolCounts()
	if err != nil {
		return nil, err
	}
	ov.ToolEnabled, ov.ToolTotal = enabled, total

	recentTasks, err := s.ListTasks("", 6)
	if err != nil {
		return nil, err
	}
	if recentTasks == nil {
		recentTasks = []Task{}
	}
	ov.RecentTasks = recentTasks

	assetRows, err := s.db.Query(`SELECT ` + assetColumns + ` FROM assets a LEFT JOIN tasks t ON t.id = a.task_id
 ORDER BY a.updated_at DESC LIMIT 8`)
	if err != nil {
		return nil, err
	}
	ov.RecentAssets = []Asset{}
	for assetRows.Next() {
		a, err := scanAsset(assetRows)
		if err != nil {
			assetRows.Close()
			return nil, err
		}
		ov.RecentAssets = append(ov.RecentAssets, a)
	}
	assetRows.Close()

	// Seven-day discovery chart.
	today := time.Now()
	for i := 6; i >= 0; i-- {
		d := today.AddDate(0, 0, -i).Format("2006-01-02")
		ov.Daily = append(ov.Daily, DailyCount{Date: d})
	}
	start := ov.Daily[0].Date
	dayRows, err := s.db.Query("SELECT substr(created_at,1,10) AS d, COUNT(*) FROM assets WHERE substr(created_at,1,10) >= ? GROUP BY d", start)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for dayRows.Next() {
		var d string
		var n int
		if err := dayRows.Scan(&d, &n); err != nil {
			dayRows.Close()
			return nil, err
		}
		counts[d] = n
	}
	dayRows.Close()
	for i := range ov.Daily {
		ov.Daily[i].Count = counts[ov.Daily[i].Date]
	}

	ov.Projects = []string{}
	projRows, err := s.db.Query(`SELECT DISTINCT project FROM assets WHERE project <> ''
 UNION SELECT DISTINCT project FROM tasks WHERE project <> '' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	for projRows.Next() {
		var p string
		if err := projRows.Scan(&p); err != nil {
			projRows.Close()
			return nil, err
		}
		ov.Projects = append(ov.Projects, p)
	}
	projRows.Close()
	ov.TypeCounts = ov.AssetByType
	return ov, nil
}

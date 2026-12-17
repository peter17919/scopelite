package store

import (
	"database/sql"
	"fmt"
	"os"
)

// MigrationReport summarizes a legacy SQLite → PostgreSQL import.
type MigrationReport struct {
	Tables map[string]int
}

// MigrateFromSQLite copies every ScopeLite table from a legacy SQLite file into
// this (empty) PostgreSQL store. It is intentionally a one-shot migration: the
// destination must be empty so a half-applied import cannot silently mix data.
func (s *Store) MigrateFromSQLite(path string) (*MigrationReport, error) {
	if s.Backend() != "PostgreSQL" {
		return nil, fmt.Errorf("迁移目标必须是 PostgreSQL（当前为 %s）", s.Backend())
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("读取 SQLite 数据库失败: %w", err)
	}
	// Refuse to import into a database that already has application data.
	for _, table := range []string{"users", "settings", "tools", "templates", "enterprises", "assets", "tasks", "scan_schedules", "dictionaries", "api_keys"} {
		var n int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
			return nil, fmt.Errorf("检查目标表 %s: %w", table, err)
		}
		if n > 0 {
			return nil, fmt.Errorf("目标数据库已有数据（%s=%d），拒绝重复迁移；请使用空的新数据库", table, n)
		}
	}

	src, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	defer src.Close()
	src.SetMaxOpenConns(1)
	if err := src.Ping(); err != nil {
		return nil, fmt.Errorf("打开源 SQLite: %w", err)
	}

	// No foreign keys exist in this schema; this order only keeps the migration
	// readable. All identifiers are fixed, never user input.
	tables := []string{"users", "settings", "tools", "templates", "enterprises", "enterprise_roots", "assets", "tasks", "scan_schedules", "dictionaries", "api_keys"}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	report := &MigrationReport{Tables: map[string]int{}}
	for _, table := range tables {
		cols, err := sqliteColumns(src, table)
		if err != nil {
			return nil, err
		}
		if len(cols) == 0 {
			continue
		}
		selectSQL := "SELECT " + joinIdentifiers(cols) + " FROM " + table
		rows, err := src.Query(selectSQL)
		if err != nil {
			return nil, fmt.Errorf("读取 %s: %w", table, err)
		}
		placeholders := ""
		for i := range cols {
			if i > 0 {
				placeholders += ","
			}
			placeholders += "?"
		}
		insertSQL := "INSERT INTO " + table + " (" + joinIdentifiers(cols) + ") VALUES (" + placeholders + ") ON CONFLICT DO NOTHING"
		n := 0
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return nil, fmt.Errorf("读取 %s 行: %w", table, err)
			}
			for i, v := range vals {
				if b, ok := v.([]byte); ok {
					vals[i] = string(b)
				}
			}
			if _, err := tx.Exec(insertSQL, vals...); err != nil {
				rows.Close()
				return nil, fmt.Errorf("写入 %s: %w", table, err)
			}
			n++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("遍历 %s: %w", table, err)
		}
		rows.Close()
		report.Tables[table] = n
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return report, nil
}

func sqliteColumns(src *sql.DB, table string) ([]string, error) {
	rows, err := src.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := []string{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

func joinIdentifiers(cols []string) string {
	out := ""
	for i, c := range cols {
		if i > 0 {
			out += ","
		}
		out += `"` + c + `"`
	}
	return out
}

// Backend returns the human-readable database backend name.
func (s *Store) Backend() string {
	if s.db.driver == driverPostgres {
		return "PostgreSQL"
	}
	return "SQLite"
}

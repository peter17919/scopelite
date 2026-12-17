package store

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// driverKind distinguishes the small SQL dialect differences between the local
// SQLite development database and the production PostgreSQL database.
type driverKind string

const (
	driverSQLite   driverKind = "sqlite"
	driverPostgres driverKind = "postgres"
)

// DB is a thin database/sql wrapper that rebinds '?' placeholders for
// PostgreSQL ($1, $2, …). All store queries keep using '?' so the same code
// works with both drivers.
type DB struct {
	*sql.DB
	driver driverKind
}

func rebindPostgres(query string) string {
	var b strings.Builder
	b.Grow(len(query) + 8)
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (d *DB) query(q string) string {
	if d.driver == driverPostgres {
		return rebindPostgres(q)
	}
	return q
}

func (d *DB) Exec(query string, args ...any) (sql.Result, error) {
	return d.DB.Exec(d.query(query), args...)
}

func (d *DB) Query(query string, args ...any) (*sql.Rows, error) {
	return d.DB.Query(d.query(query), args...)
}

func (d *DB) QueryRow(query string, args ...any) *sql.Row {
	return d.DB.QueryRow(d.query(query), args...)
}

// Begin starts a transaction whose Exec/Query calls get the same rebinding.
func (d *DB) Begin() (*Tx, error) {
	tx, err := d.DB.Begin()
	if err != nil {
		return nil, err
	}
	return &Tx{Tx: tx, driver: d.driver}, nil
}

// Tx wraps *sql.Tx with the same placeholder rebinding as DB.
type Tx struct {
	*sql.Tx
	driver driverKind
}

func (t *Tx) query(q string) string {
	if t.driver == driverPostgres {
		return rebindPostgres(q)
	}
	return q
}

func (t *Tx) Exec(query string, args ...any) (sql.Result, error) {
	return t.Tx.Exec(t.query(query), args...)
}

func (t *Tx) Query(query string, args ...any) (*sql.Rows, error) {
	return t.Tx.Query(t.query(query), args...)
}

func (t *Tx) QueryRow(query string, args ...any) *sql.Row {
	return t.Tx.QueryRow(t.query(query), args...)
}

func isPostgresDSN(dsn string) bool {
	s := strings.TrimSpace(dsn)
	return strings.HasPrefix(s, "postgres://") ||
		strings.HasPrefix(s, "postgresql://") ||
		strings.HasPrefix(s, "host=") ||
		strings.HasPrefix(s, "port=") ||
		strings.HasPrefix(s, "user=")
}

func execSchema(db *DB, script string) error {
	for _, raw := range strings.Split(script, ";") {
		stmt := strings.TrimSpace(raw)
		if stmt == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("schema: %w", err)
		}
	}
	return nil
}

func ensureColumn(db *DB, table, column, ddl string) error {
	if db.driver == driverPostgres {
		var exists bool
		err := db.QueryRow(`SELECT EXISTS (
  SELECT 1 FROM information_schema.columns
  WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?
)`, table, column).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			return nil
		}
		_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + ddl)
		return err
	}

	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if found {
		return nil
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + ddl)
	return err
}

package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
)

// APIKey is the public metadata of an MCP API key. The raw key is only ever
// returned once, on creation; only its SHA-256 hash is persisted.
type APIKey struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Prefix     string `json:"prefix"`
	CreatedAt  string `json:"createdAt"`
	LastUsedAt string `json:"lastUsedAt,omitempty"`
}

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// CreateAPIKey creates a new API key and returns the record plus the raw key.
func (s *Store) CreateAPIKey(name string) (*APIKey, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "API Key"
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return nil, "", err
	}
	raw := "slk_" + hex.EncodeToString(buf)
	prefix := raw[:12]
	k := &APIKey{ID: NewID(), Name: name, Prefix: prefix, CreatedAt: Now()}
	_, err := s.db.Exec(`INSERT INTO api_keys (id, name, prefix, key_hash, created_at, last_used_at)
 VALUES (?,?,?,?,?,'')`, k.ID, k.Name, k.Prefix, hashAPIKey(raw), k.CreatedAt)
	if err != nil {
		return nil, "", err
	}
	return k, raw, nil
}

// ListAPIKeys lists API keys without their secrets.
func (s *Store) ListAPIKeys() ([]APIKey, error) {
	rows, err := s.db.Query(`SELECT id, name, prefix, created_at, last_used_at FROM api_keys ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Prefix, &k.CreatedAt, &k.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeleteAPIKey revokes one API key.
func (s *Store) DeleteAPIKey(id string) error {
	res, err := s.db.Exec("DELETE FROM api_keys WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ValidateAPIKey checks a raw key and updates its last_used_at timestamp.
func (s *Store) ValidateAPIKey(raw string) (*APIKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrNotFound
	}
	var k APIKey
	err := s.db.QueryRow(`SELECT id, name, prefix, created_at, last_used_at FROM api_keys WHERE key_hash = ?`, hashAPIKey(raw)).
		Scan(&k.ID, &k.Name, &k.Prefix, &k.CreatedAt, &k.LastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	now := Now()
	_, _ = s.db.Exec("UPDATE api_keys SET last_used_at = ? WHERE id = ?", now, k.ID)
	k.LastUsedAt = now
	return &k, nil
}

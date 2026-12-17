package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// DictDirName is the sub directory (inside the data dir) holding uploaded dictionaries.
const DictDirName = "dicts"

// NewID-based file layout: <data>/dicts/<id>.txt

func (s *Store) dictDir() string       { return s.dictDirPath }
func (s *Store) SetDataDir(dir string) { s.dictDirPath = filepath.Join(dir, DictDirName) }

// EnsureDictDir creates the dictionary directory.
func (s *Store) EnsureDictDir() error {
	if s.dictDirPath == "" {
		return errors.New("data dir not configured")
	}
	return os.MkdirAll(s.dictDirPath, 0o755)
}

// CountDictLines counts non-empty lines in a wordlist file.
func CountDictLines(path string) (int, int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}
	lines := 0
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
	}
	return lines, int64(len(data)), nil
}

// CreateDictionary stores metadata for an uploaded file (the file is written by the caller).
func (s *Store) CreateDictionary(id, name, kind, filename string, size int64, lines int) (*Dictionary, error) {
	d := &Dictionary{ID: id, Name: name, Kind: kind, Filename: filename, Size: size, Lines: lines, CreatedAt: Now()}
	_, err := s.db.Exec(`INSERT INTO dictionaries (id, name, kind, filename, size, lines, builtin, created_at)
 VALUES (?,?,?,?,?,?,0,?)`, d.ID, d.Name, d.Kind, d.Filename, d.Size, d.Lines, d.CreatedAt)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// ListDictionaries returns uploaded dictionaries newest first.
func (s *Store) ListDictionaries() ([]Dictionary, error) {
	rows, err := s.db.Query(`SELECT id, name, kind, filename, size, lines, builtin, created_at FROM dictionaries ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Dictionary{}
	for rows.Next() {
		var d Dictionary
		var builtin int
		if err := rows.Scan(&d.ID, &d.Name, &d.Kind, &d.Filename, &d.Size, &d.Lines, &builtin, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.Builtin = builtin == 1
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDictionary returns one uploaded dictionary.
func (s *Store) GetDictionary(id string) (*Dictionary, error) {
	var d Dictionary
	var builtin int
	err := s.db.QueryRow(`SELECT id, name, kind, filename, size, lines, builtin, created_at FROM dictionaries WHERE id = ?`, id).
		Scan(&d.ID, &d.Name, &d.Kind, &d.Filename, &d.Size, &d.Lines, &builtin, &d.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d.Builtin = builtin == 1
	return &d, nil
}

// DictionaryPath returns the on-disk path of an uploaded dictionary.
func (s *Store) DictionaryPath(id string) (string, *Dictionary, error) {
	d, err := s.GetDictionary(id)
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(s.dictDir(), d.ID+".txt"), d, nil
}

// DeleteDictionary removes an uploaded dictionary and its file.
func (s *Store) DeleteDictionary(id string) error {
	d, err := s.GetDictionary(id)
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := s.db.Exec("DELETE FROM dictionaries WHERE id = ?", id); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.dictDir(), d.ID+".txt"))
	return nil
}

// DictFilePath builds the storage path for a new dictionary id.
func (s *Store) DictFilePath(id string) string { return filepath.Join(s.dictDir(), id+".txt") }

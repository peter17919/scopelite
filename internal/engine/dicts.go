package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"scopelite/internal/store"
)

// Builtin dictionary identifiers. They are virtual rows: the words live in code
// but behave like uploaded files for both builtin and external tools.
const (
	DictSubdomainSmall  = "subdomain-small"
	DictSubdomainCommon = "subdomain-common"
	DictDirSmall        = "dir-small"
	DictDirCommon       = "dir-common"
)

type BuiltinDict struct {
	ID    string
	Name  string
	Kind  string
	Words []string
}

// BuiltinDicts lists the dictionaries shipped with scopelite.
func BuiltinDicts() []BuiltinDict {
	return []BuiltinDict{
		{ID: DictSubdomainSmall, Name: "子域名字典（小）", Kind: "subdomain", Words: subdomainSmall},
		{ID: DictSubdomainCommon, Name: "子域名字典（常用）", Kind: "subdomain", Words: subdomainCommon},
		{ID: DictDirSmall, Name: "路径字典（小）", Kind: "dir", Words: dirSmall},
		{ID: DictDirCommon, Name: "路径字典（常用）", Kind: "dir", Words: dirCommon},
	}
}

// LookupBuiltinDict finds a builtin dictionary by id.
func LookupBuiltinDict(id string) (BuiltinDict, bool) {
	for _, d := range BuiltinDicts() {
		if d.ID == id {
			return d, true
		}
	}
	return BuiltinDict{}, false
}

// BuiltinDictionaryRows exposes builtin dictionaries in the API shape.
func BuiltinDictionaryRows() []store.Dictionary {
	rows := make([]store.Dictionary, 0, 4)
	for _, d := range BuiltinDicts() {
		rows = append(rows, store.Dictionary{
			ID: d.ID, Name: d.Name, Kind: d.Kind, Filename: "(内置)", Lines: len(d.Words), Builtin: true,
		})
	}
	return rows
}

// NormalizeDictID maps legacy values ("small"/"common") to canonical ids and
// leaves already-canonical ids untouched.
func NormalizeDictID(kind, value string) string { return legacyDictID(kind, value) }

func legacyDictID(kind, value string) string {
	switch value {
	case "small", "common":
		if kind == "dir" {
			return "dir-" + value
		}
		return "subdomain-" + value
	}
	return value
}

// ResolveWords returns the words for a dictionary id (builtin or uploaded).
// `kind` disambiguates legacy values such as "common". An empty value falls
// back to the builtin common list for that kind.
func ResolveWords(st *store.Store, kind, value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		if kind == "dir" {
			value = DictDirCommon
		} else {
			value = DictSubdomainCommon
		}
	}
	value = legacyDictID(kind, value)
	if d, ok := LookupBuiltinDict(value); ok {
		return d.Words, nil
	}
	if st == nil {
		return nil, fmt.Errorf("字典 %s 不存在", value)
	}
	path, _, err := st.DictionaryPath(value)
	if err != nil {
		return nil, fmt.Errorf("字典 %s 不存在", value)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取字典失败: %w", err)
	}
	words := make([]string, 0, 256)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		words = append(words, line)
	}
	if len(words) == 0 {
		return nil, fmt.Errorf("字典 %s 为空", value)
	}
	return words, nil
}

// ResolveDictPath returns a filesystem path for a dictionary, materialising
// builtin dictionaries into the temp dir so external tools can read them.
func ResolveDictPath(st *store.Store, kind, value string) (string, error) {
	value = legacyDictID(kind, value)
	if d, ok := LookupBuiltinDict(value); ok {
		dir := filepath.Join(os.TempDir(), "scopelite-dicts")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		path := filepath.Join(dir, d.ID+".txt")
		if _, err := os.Stat(path); err != nil {
			if err := os.WriteFile(path, []byte(strings.Join(d.Words, "\n")+"\n"), 0o644); err != nil {
				return "", err
			}
		}
		return path, nil
	}
	if st == nil {
		return "", fmt.Errorf("字典 %s 不存在", value)
	}
	path, _, err := st.DictionaryPath(value)
	if err != nil {
		return "", fmt.Errorf("字典 %s 不存在", value)
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("字典文件不存在")
	}
	return path, nil
}

// CanonicalizeLegacyDicts upgrades dictionary parameters written by older
// builds ("small"/"common") to their canonical ids in tools and templates.
// User-uploaded dictionary ids are left untouched.
func CanonicalizeLegacyDicts(st *store.Store) error {
	states, err := st.ToolStates()
	if err != nil {
		return err
	}
	for key, state := range states {
		def, ok := GetTool(key)
		if !ok {
			continue
		}
		changed := false
		if state.Params == nil {
			state.Params = map[string]any{}
		}
		for _, p := range def.Params {
			if p.Type != "dict" {
				continue
			}
			raw, exists := state.Params[p.Key]
			if !exists {
				continue
			}
			v := strings.TrimSpace(fmt.Sprint(raw))
			nv := NormalizeDictID(dictParamKind(key), v)
			if nv != v {
				state.Params[p.Key] = nv
				state.Key = key
				changed = true
			}
		}
		if changed {
			if err := st.SaveToolConfig(state); err != nil {
				return err
			}
		}
	}

	templates, err := st.ListTemplates()
	if err != nil {
		return err
	}
	for i := range templates {
		t := templates[i]
		changed := false
		for si := range t.Steps {
			def, ok := GetTool(t.Steps[si].Tool)
			if !ok || t.Steps[si].Params == nil {
				continue
			}
			for _, p := range def.Params {
				if p.Type != "dict" {
					continue
				}
				raw, exists := t.Steps[si].Params[p.Key]
				if !exists {
					continue
				}
				v := strings.TrimSpace(fmt.Sprint(raw))
				nv := NormalizeDictID(dictParamKind(t.Steps[si].Tool), v)
				if nv != v {
					t.Steps[si].Params[p.Key] = nv
					changed = true
				}
			}
		}
		if changed {
			t.UpdatedAt = store.Now()
			if err := st.UpdateTemplate(&t); err != nil {
				return err
			}
		}
	}
	return nil
}

// DictDisplayName resolves a dictionary id (builtin or uploaded) to its display name.
func DictDisplayName(st *store.Store, kind, id string) string {
	id = NormalizeDictID(kind, id)
	if d, ok := LookupBuiltinDict(id); ok {
		return d.Name
	}
	if st != nil {
		if d, err := st.GetDictionary(id); err == nil {
			return d.Name
		}
	}
	return id
}

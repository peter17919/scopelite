package api

import (
	"bufio"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"scopelite/internal/engine"
	"scopelite/internal/store"
)

const maxDictBytes = 8 << 20 // 8 MiB

// handleListDictionaries returns builtin + uploaded dictionaries.
func (s *Server) handleListDictionaries(w http.ResponseWriter, r *http.Request) {
	uploaded, err := s.st.ListDictionaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取字典列表失败")
		return
	}
	if uploaded == nil {
		uploaded = []store.Dictionary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": uploaded, "builtin": engine.BuiltinDictionaryRows()})
}

// handleUploadDictionary accepts a multipart upload and stores the wordlist.
func (s *Server) handleUploadDictionary(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxDictBytes+1<<20)
	if err := r.ParseMultipartForm(maxDictBytes); err != nil {
		writeError(w, http.StatusBadRequest, "上传失败：文件过大或格式不正确（最大 8MB）")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请选择要上传的字典文件")
		return
	}
	defer file.Close()

	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(header.Filename), filepath.Ext(header.Filename))
	}
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	kind := strings.TrimSpace(r.FormValue("kind"))
	if kind != "dir" && kind != "subdomain" && kind != "generic" {
		kind = "generic"
	}

	if err := s.st.EnsureDictDir(); err != nil {
		writeError(w, http.StatusInternalServerError, "创建字典目录失败")
		return
	}
	id := store.NewID()
	path := s.st.DictFilePath(id)
	dst, err := createFile(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存字典失败")
		return
	}
	written, copyErr := io.Copy(dst, io.LimitReader(file, maxDictBytes+1))
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = removeFile(path)
		writeError(w, http.StatusInternalServerError, "保存字典失败")
		return
	}
	if written > maxDictBytes {
		_ = removeFile(path)
		writeError(w, http.StatusBadRequest, "字典文件超过 8MB 限制")
		return
	}

	lines, size, err := store.CountDictLines(path)
	if err != nil {
		_ = removeFile(path)
		writeError(w, http.StatusInternalServerError, "读取字典失败")
		return
	}
	if lines == 0 {
		_ = removeFile(path)
		writeError(w, http.StatusBadRequest, "字典内容为空")
		return
	}
	d, err := s.st.CreateDictionary(id, name, kind, header.Filename, size, lines)
	if err != nil {
		_ = removeFile(path)
		writeError(w, http.StatusInternalServerError, "保存字典信息失败")
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) handleDeleteDictionary(w http.ResponseWriter, r *http.Request) {
	err := s.st.DeleteDictionary(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "字典不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "删除字典失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// countLines is a small helper kept for tests.
func countLines(r io.Reader) int {
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	return n
}

func createFile(path string) (*os.File, error) { return os.Create(path) }
func removeFile(path string) error             { return os.Remove(path) }

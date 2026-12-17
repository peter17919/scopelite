package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"scopelite/internal/engine"
	"scopelite/internal/store"
)

type templateStepReq struct {
	Tool   string         `json:"tool"`
	Params map[string]any `json:"params"`
}

type templateReq struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Steps       []templateStepReq `json:"steps"`
}

// validateTemplate turns the request into normalized template steps.
func validateTemplate(req *templateReq) ([]store.TemplateStep, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if req.Name == "" {
		return nil, errors.New("请输入模板名称")
	}
	if len([]rune(req.Name)) > 60 {
		return nil, errors.New("模板名称不能超过 60 个字符")
	}
	if len([]rune(req.Description)) > 300 {
		return nil, errors.New("模板描述不能超过 300 个字符")
	}
	if len(req.Steps) == 0 {
		return nil, errors.New("模板至少需要包含一个工具步骤")
	}
	if len(req.Steps) > 12 {
		return nil, errors.New("模板最多包含 12 个工具步骤")
	}
	seen := map[string]bool{}
	out := make([]store.TemplateStep, 0, len(req.Steps))
	for _, st := range req.Steps {
		st.Tool = strings.TrimSpace(st.Tool)
		def, ok := engine.GetTool(st.Tool)
		if !ok {
			return nil, fmt.Errorf("未知的工具：%s", st.Tool)
		}
		if seen[st.Tool] {
			return nil, fmt.Errorf("工具「%s」在模板中重复出现", def.Name)
		}
		seen[st.Tool] = true
		params, err := def.NormalizeOverrides(st.Params)
		if err != nil {
			return nil, fmt.Errorf("「%s」：%w", def.Name, err)
		}
		out = append(out, store.TemplateStep{Tool: st.Tool, Params: params})
	}
	return out, nil
}

// validateTemplateDicts checks dict-typed overrides against builtin + uploaded dictionaries.
func (s *Server) validateTemplateDicts(steps []store.TemplateStep) error {
	for _, step := range steps {
		def, ok := engine.GetTool(step.Tool)
		if !ok {
			continue
		}
		for _, p := range def.Params {
			if p.Type != "dict" {
				continue
			}
			value, ok := step.Params[p.Key]
			if !ok {
				continue // inherits the tool configuration
			}
			id := strings.TrimSpace(fmt.Sprint(value))
			id = engine.NormalizeDictID(engine.DictKindForTool(def.Key), id)
			if _, builtin := engine.LookupBuiltinDict(id); builtin {
				continue
			}
			if _, err := s.st.GetDictionary(id); err != nil {
				return fmt.Errorf("「%s」的%s引用了不存在的字典", def.Name, p.Label)
			}
		}
	}
	return nil
}

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListTemplates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询模板失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var req templateReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	steps, err := validateTemplate(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.validateTemplateDicts(steps); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := store.Now()
	tpl := &store.Template{
		ID: store.NewID(), Name: req.Name, Description: req.Description,
		Steps: steps, Builtin: false, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.st.CreateTemplate(tpl); err != nil {
		writeError(w, http.StatusInternalServerError, "创建模板失败")
		return
	}
	writeJSON(w, http.StatusCreated, tpl)
}

func (s *Server) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.st.GetTemplate(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "模板不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询模板失败")
		return
	}
	var req templateReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	steps, err := validateTemplate(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.validateTemplateDicts(steps); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing.Name = req.Name
	existing.Description = req.Description
	existing.Steps = steps
	existing.UpdatedAt = store.Now()
	if err := s.st.UpdateTemplate(existing); err != nil {
		writeError(w, http.StatusInternalServerError, "保存模板失败")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tpl, err := s.st.GetTemplate(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "模板不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询模板失败")
		return
	}
	if tpl.Builtin {
		writeError(w, http.StatusBadRequest, "内置模板不可删除；可以编辑它，或新建一个自定义模板")
		return
	}
	if err := s.st.DeleteTemplate(id); err != nil {
		writeError(w, http.StatusInternalServerError, "删除模板失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

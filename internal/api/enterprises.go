package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"scopelite/internal/store"
)

var rootDomainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// normalizeRootDomainInput accepts plain domains, URLs, wildcard hosts and
// host:port forms and returns a canonical lower-case root domain.
func normalizeRootDomainInput(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("请输入根域名")
	}
	s = strings.TrimPrefix(s, "*.")
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return "", errors.New("域名格式不正确")
		}
		s = u.Hostname()
	} else {
		if strings.ContainsAny(s, " \t\r\n") {
			return "", errors.New("域名格式不正确")
		}
		if i := strings.IndexAny(s, "/?#"); i >= 0 {
			s = s[:i]
		}
		if h, _, err := net.SplitHostPort(s); err == nil {
			s = h
		}
	}
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
	if s == "" {
		return "", errors.New("请输入根域名")
	}
	if net.ParseIP(s) != nil {
		return "", errors.New("请输入域名而不是 IP 地址")
	}
	if len(s) > 253 || !rootDomainRe.MatchString(s) {
		return "", errors.New("域名格式不正确")
	}
	return s, nil
}

func validEnterpriseFields(name, description string) (string, string, string) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return "", "", "请输入企业名称"
	}
	if len([]rune(name)) > 80 {
		return "", "", "企业名称不能超过 80 个字符"
	}
	if len([]rune(description)) > 300 {
		return "", "", "企业描述不能超过 300 个字符"
	}
	return name, description, ""
}

func (s *Server) handleListEnterprises(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListEnterprises()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取企业列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateEnterprise(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name, desc, msg := validEnterpriseFields(req.Name, req.Description)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	exists, err := s.st.EnterpriseNameExists(name, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "校验企业名称失败")
		return
	}
	if exists {
		writeError(w, http.StatusConflict, "企业名称已存在")
		return
	}
	ent, err := s.st.CreateEnterprise(name, desc)
	if errors.Is(err, store.ErrEnterpriseNameTaken) {
		writeError(w, http.StatusConflict, "企业名称已存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建企业失败")
		return
	}
	writeJSON(w, http.StatusCreated, ent)
}

func (s *Server) handleUpdateEnterprise(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name, desc, msg := validEnterpriseFields(req.Name, req.Description)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	exists, err := s.st.EnterpriseNameExists(name, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "校验企业名称失败")
		return
	}
	if exists {
		writeError(w, http.StatusConflict, "企业名称已存在")
		return
	}
	err = s.st.UpdateEnterprise(id, name, desc)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "企业不存在")
		return
	}
	if errors.Is(err, store.ErrEnterpriseNameTaken) {
		writeError(w, http.StatusConflict, "企业名称已存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存企业失败")
		return
	}
	ent, err := s.st.GetEnterprise(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取企业失败")
		return
	}
	writeJSON(w, http.StatusOK, ent)
}

func (s *Server) handleDeleteEnterprise(w http.ResponseWriter, r *http.Request) {
	err := s.st.DeleteEnterprise(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "企业不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "删除企业失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleEnterpriseTree(w http.ResponseWriter, r *http.Request) {
	ent, trees, err := s.st.GetEnterpriseTree(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "企业不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取企业资产树失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enterprise": ent, "roots": trees})
}

func (s *Server) handleRootHierarchy(w http.ResponseWriter, r *http.Request) {
	domain, err := normalizeRootDomainInput(r.URL.Query().Get("domain"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tree, err := s.st.GetRootHierarchy(domain)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取根域名链路失败")
		return
	}
	writeJSON(w, http.StatusOK, tree)
}

type rootAddError struct {
	Domain  string `json:"domain"`
	Message string `json:"message"`
}

func (s *Server) handleAddRoots(w http.ResponseWriter, r *http.Request) {
	enterpriseID := r.PathValue("id")
	if _, err := s.st.GetEnterprise(enterpriseID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "企业不存在")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "读取企业失败")
		return
	}
	var req struct {
		Domains []string `json:"domains"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Domains) == 0 {
		writeError(w, http.StatusBadRequest, "请输入至少一个根域名")
		return
	}
	if len(req.Domains) > 200 {
		writeError(w, http.StatusBadRequest, "一次最多添加 200 个根域名")
		return
	}

	added := []string{}
	existing := []string{}
	addErrors := []rootAddError{}
	seen := map[string]bool{}

	for _, raw := range req.Domains {
		domain, err := normalizeRootDomainInput(raw)
		if err != nil {
			addErrors = append(addErrors, rootAddError{Domain: strings.TrimSpace(raw), Message: err.Error()})
			continue
		}
		if seen[domain] {
			continue
		}
		seen[domain] = true

		if found, err := s.st.FindRootByDomain(domain); err == nil {
			if found.EnterpriseID == enterpriseID {
				existing = append(existing, domain)
			} else {
				name := "另一企业"
				if other, err := s.st.GetEnterprise(found.EnterpriseID); err == nil {
					name = other.Name
				}
				addErrors = append(addErrors, rootAddError{Domain: domain, Message: "已归属于企业「" + name + "」"})
			}
			continue
		} else if !errors.Is(err, store.ErrNotFound) {
			addErrors = append(addErrors, rootAddError{Domain: domain, Message: "查询根域名失败"})
			continue
		}

		if _, err := s.st.AddEnterpriseRoot(enterpriseID, domain); err != nil {
			if errors.Is(err, store.ErrRootTaken) {
				existing = append(existing, domain)
			} else {
				addErrors = append(addErrors, rootAddError{Domain: domain, Message: "保存失败"})
			}
			continue
		}
		added = append(added, domain)
	}

	writeJSON(w, http.StatusOK, map[string]any{"added": added, "existing": existing, "errors": addErrors})
}

func (s *Server) handleDeleteRoot(w http.ResponseWriter, r *http.Request) {
	err := s.st.DeleteEnterpriseRoot(r.PathValue("id"), r.PathValue("rootId"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "根域名不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "移除根域名失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

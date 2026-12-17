package seed

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"scopelite/internal/engine"
	"scopelite/internal/store"
)

func builtinTemplates() []store.Template {
	now := store.Now()
	mk := func(id, name, desc string, steps ...store.TemplateStep) store.Template {
		return store.Template{ID: id, Name: name, Description: desc, Steps: steps, Builtin: true, CreatedAt: now, UpdatedAt: now}
	}
	return []store.Template{
		mk("builtin-quick", "快速侦察",
			"DNS 解析 → 子域名爆破（使用工具配置中的字典）→ HTTP 探活。适合对一批域名快速摸清资产面貌。",
			store.TemplateStep{Tool: "dns-resolve"},
			store.TemplateStep{Tool: "subdomain-brute"},
			store.TemplateStep{Tool: "http-probe"},
		),
		mk("builtin-standard", "标准扫描",
			"在快速侦察基础上加入常见端口扫描与目录探测，覆盖面更完整，适合日常巡检。",
			store.TemplateStep{Tool: "dns-resolve"},
			store.TemplateStep{Tool: "subdomain-brute"},
			store.TemplateStep{Tool: "tcp-connect", Params: map[string]any{"ports": "web"}},
			store.TemplateStep{Tool: "http-probe"},
			store.TemplateStep{Tool: "dir-probe"},
		),
		mk("builtin-port", "端口与 Web 指纹",
			"DNS 解析 → TCP 端口扫描（top100）→ HTTP 探活与指纹识别，适合已知 IP 或域名的深入探测。",
			store.TemplateStep{Tool: "dns-resolve"},
			store.TemplateStep{Tool: "tcp-connect", Params: map[string]any{"ports": "top100"}},
			store.TemplateStep{Tool: "http-probe"},
		),
		mk("builtin-web", "Web 站点探测",
			"只做 HTTP 探活与目录探测，适合直接输入 URL 目标或已验证存活的站点。",
			store.TemplateStep{Tool: "http-probe"},
			store.TemplateStep{Tool: "dir-probe"},
		),
	}
}

// Run seeds tool rows, built-in templates and the administrator account. It is
// idempotent: existing rows (including user edits) are never overwritten.
func Run(st *store.Store) error {
	for _, t := range engine.Tools() {
		if err := st.EnsureTool(t.Key, true, t.DefaultParams()); err != nil {
			return err
		}
	}
	for _, tpl := range builtinTemplates() {
		if _, err := st.GetTemplate(tpl.ID); err == nil {
			continue
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		t := tpl
		if err := st.CreateTemplate(&t); err != nil {
			return err
		}
	}

	// Older builds seeded the built-in templates with explicit dictionary
	// overrides ("small"), which silently masked the dictionary configured on
	// the tool itself. Drop those legacy overrides so the built-in templates
	// inherit the tool's current dictionary again.
	if err := dropLegacyBuiltinDictOverrides(st); err != nil {
		return err
	}

	username := os.Getenv("SCOPELITE_ADMIN_USER")
	if username == "" {
		username = "admin"
	}
	if _, err := st.GetUser(username); err == nil {
		return nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	password := os.Getenv("SCOPELITE_ADMIN_PASSWORD")
	if password == "" {
		password = "admin123"
		log.Printf("首次启动：已创建管理员账号 %s / %s（请登录后尽快修改密码）", username, password)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return st.CreateUser(username, string(hash))
}

// dropLegacyBuiltinDictOverrides removes dictionary values that early builds
// hard-coded into built-in templates. Only the exact legacy values are
// removed; anything the user changed is left untouched.
func dropLegacyBuiltinDictOverrides(st *store.Store) error {
	fixes := []struct {
		tplID  string
		tool   string
		legacy []string
	}{
		{"builtin-quick", "subdomain-brute", []string{"small", "subdomain-small"}},
		{"builtin-standard", "dir-probe", []string{"small", "dir-small"}},
		{"builtin-web", "dir-probe", []string{"small", "dir-small"}},
	}
	for _, f := range fixes {
		tpl, err := st.GetTemplate(f.tplID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			return err
		}
		changed := false
		for i := range tpl.Steps {
			if tpl.Steps[i].Tool != f.tool || tpl.Steps[i].Params == nil {
				continue
			}
			raw, ok := tpl.Steps[i].Params["wordlist"]
			if !ok {
				continue
			}
			v := strings.TrimSpace(fmt.Sprint(raw))
			for _, legacy := range f.legacy {
				if v == legacy {
					delete(tpl.Steps[i].Params, "wordlist")
					changed = true
					break
				}
			}
			if len(tpl.Steps[i].Params) == 0 {
				tpl.Steps[i].Params = nil
			}
		}
		if changed {
			tpl.UpdatedAt = store.Now()
			if err := st.UpdateTemplate(tpl); err != nil {
				return err
			}
		}
	}
	return nil
}

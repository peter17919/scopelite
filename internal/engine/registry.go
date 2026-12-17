package engine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ParamDef describes one configurable parameter of a tool.
type ParamDef struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // text | textarea | number | boolean | select
	Default     any      `json:"default"`
	Options     []string `json:"options,omitempty"`
	Help        string   `json:"help,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
}

// ToolDef is a built-in scanning tool ("plugin"). Run is not serialized.
type ToolDef struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Module      string     `json:"module"`
	ModuleLabel string     `json:"moduleLabel"`
	Description string     `json:"description"`
	Version     string     `json:"version"`
	Params      []ParamDef `json:"params"`
	// SupportsExternal marks tools that may be replaced by an external binary.
	SupportsExternal bool `json:"supportsExternal"`
	// ExternalHint documents the placeholders available in the argument template.
	ExternalHint string                                            `json:"externalHint,omitempty"`
	Run          func(rc *RunContext, params map[string]any) error `json:"-"`
}

// Modules is the stable ordering/grouping of tool modules.
var Modules = []struct {
	Key   string
	Label string
}{
	{"discover", "资产发现"},
	{"portscan", "端口扫描"},
	{"web", "Web 探测"},
}

var (
	registry     = map[string]*ToolDef{}
	registryKeys []string
)

func register(t *ToolDef) {
	if t.Version == "" {
		t.Version = "1.0.0"
	}
	registry[t.Key] = t
	registryKeys = append(registryKeys, t.Key)
}

// GetTool returns a tool definition by key.
func GetTool(key string) (*ToolDef, bool) {
	t, ok := registry[key]
	return t, ok
}

// Tools returns all tools in registration order.
func Tools() []*ToolDef {
	out := make([]*ToolDef, 0, len(registryKeys))
	for _, k := range registryKeys {
		out = append(out, registry[k])
	}
	return out
}

// DefaultParams returns each parameter's default value.
func (t *ToolDef) DefaultParams() map[string]any {
	out := map[string]any{}
	for _, p := range t.Params {
		out[p.Key] = p.Default
	}
	return out
}

// ParamDef looks up one parameter definition.
func (t *ToolDef) ParamDef(key string) (ParamDef, bool) {
	for _, p := range t.Params {
		if p.Key == key {
			return p, true
		}
	}
	return ParamDef{}, false
}

func coerceParam(p ParamDef, raw any) (any, error) {
	switch p.Type {
	case "number":
		n, err := toFloat(raw)
		if err != nil {
			return nil, fmt.Errorf("参数 %s 必须是数字", p.Label)
		}
		return n, nil
	case "boolean":
		b, err := toBool(raw)
		if err != nil {
			return nil, fmt.Errorf("参数 %s 必须是布尔值", p.Label)
		}
		return b, nil
	case "select":
		s := fmt.Sprint(raw)
		for _, opt := range p.Options {
			if opt == s {
				return s, nil
			}
		}
		return nil, fmt.Errorf("参数 %s 的取值无效", p.Label)
	case "dict":
		s := strings.TrimSpace(fmt.Sprint(raw))
		if s == "" {
			return nil, fmt.Errorf("参数 %s 需要选择一个字典", p.Label)
		}
		return s, nil
	default:
		return fmt.Sprint(raw), nil
	}
}

// NormalizeParams validates and fills a parameter map using the schema. It
// returns a fresh map containing only known keys with coerced values.
func (t *ToolDef) NormalizeParams(in map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, p := range t.Params {
		raw, ok := in[p.Key]
		if !ok || raw == nil {
			out[p.Key] = p.Default
			continue
		}
		v, err := coerceParam(p, raw)
		if err != nil {
			return nil, err
		}
		out[p.Key] = v
	}
	return out, nil
}

// NormalizeOverrides validates a sparse override map (used by template steps).
// Empty strings mean "inherit the tool configuration" and are dropped.
func (t *ToolDef) NormalizeOverrides(in map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for k, raw := range in {
		if raw == nil {
			continue
		}
		if str, ok := raw.(string); ok && strings.TrimSpace(str) == "" {
			continue
		}
		p, ok := t.ParamDef(k)
		if !ok {
			return nil, fmt.Errorf("未知参数：%s", k)
		}
		v, err := coerceParam(p, raw)
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, nil
}

// SortedKeys returns map keys in deterministic order.
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// --- param accessors --------------------------------------------------------

func pstr(params map[string]any, key, def string) string {
	if v, ok := params[key]; ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return def
}

func pint(params map[string]any, key string, def int) int {
	if v, ok := params[key]; ok {
		if n, err := toFloat(v); err == nil {
			return int(n)
		}
	}
	return def
}

func pbool(params map[string]any, key string, def bool) bool {
	if v, ok := params[key]; ok {
		if b, err := toBool(v); err == nil {
			return b
		}
	}
	return def
}

func toFloat(v any) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case float32:
		return float64(n), nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case string:
		return strconv.ParseFloat(strings.TrimSpace(n), 64)
	default:
		return 0, fmt.Errorf("not a number")
	}
}

func toBool(v any) (bool, error) {
	switch b := v.(type) {
	case bool:
		return b, nil
	case string:
		return b == "true" || b == "1" || b == "on", nil
	case float64:
		return b != 0, nil
	default:
		return false, fmt.Errorf("not a boolean")
	}
}

// --- tool registration ------------------------------------------------------

func init() {
	register(&ToolDef{
		Key: "dns-resolve", Name: "DNS 解析", Module: "discover",
		Description: "把目标域名解析为 A/AAAA 记录，沉淀域名与 IP 资产。任何扫描模板都建议把它放在第一步。",
		Params: []ParamDef{
			{Key: "timeout", Label: "解析超时 (ms)", Type: "number", Default: 3000, Help: "单个域名的 DNS 解析超时时间"},
			{Key: "threads", Label: "并发数", Type: "number", Default: 20},
		},
		Run: runDNSResolve,
	})
	register(&ToolDef{
		Key: "subdomain-brute", Name: "子域名爆破", Module: "discover",
		Description: "使用内置字典并发枚举子域名，命中解析即写入资产库并继续进入后续步骤。",
		Params: []ParamDef{
			{Key: "wordlist", Label: "字典", Type: "dict", Default: DictSubdomainCommon, Help: "内置字典或上传的自定义字典"},
			{Key: "exclude_wildcard", Label: "泛域名解析排除", Type: "boolean", Default: true, Help: "先用随机不存在的子域名探测泛解析；与泛解析 IP 完全相同的候选会被跳过，避免字典结果大量误报"},
			{Key: "threads", Label: "并发数", Type: "number", Default: 20},
			{Key: "timeout", Label: "解析超时 (ms)", Type: "number", Default: 2000},
		},
		SupportsExternal: true,
		ExternalHint:     "可用占位符：{targets_file} 目标文件、{wordlist} 字典路径、{threads}、{timeout} 等参数值。",
		Run:              runSubdomainBrute,
	})
	register(&ToolDef{
		Key: "tcp-connect", Name: "TCP 端口扫描", Module: "portscan",
		Description: "对存活 IP 做 TCP 连接探测，发现开放端口并记录为端口服务资产。",
		Params: []ParamDef{
			{Key: "ports", Label: "端口范围", Type: "text", Default: "80,443,8080,8443,8000,8888,22,3306,6379,9200", Placeholder: "80,443,8000-8010", Help: "逗号分隔，支持区间；也可填写预设 web 或 top100"},
			{Key: "threads", Label: "并发数", Type: "number", Default: 60},
			{Key: "timeout", Label: "连接超时 (ms)", Type: "number", Default: 800},
		},
		SupportsExternal: true,
		ExternalHint:     "可用占位符：{targets_file} 目标文件、{ports}、{threads}、{timeout} 等参数值。",
		Run:              runTCPConnect,
	})
	register(&ToolDef{
		Key: "http-probe", Name: "HTTP 探活与指纹", Module: "web",
		Description: "对域名与开放端口发起 HTTP(S) 请求，记录状态码、标题、Server 与常见技术栈指纹。",
		Params: []ParamDef{
			{Key: "timeout", Label: "请求超时 (ms)", Type: "number", Default: 5000},
			{Key: "threads", Label: "并发数", Type: "number", Default: 10},
			{Key: "follow_redirects", Label: "跟随重定向", Type: "boolean", Default: true},
		},
		SupportsExternal: true,
		ExternalHint:     "可用占位符：{targets_file} 目标文件、{timeout}、{threads} 等参数值。",
		Run:              runHTTPProbe,
	})
	register(&ToolDef{
		Key: "dir-probe", Name: "目录与敏感路径探测", Module: "web",
		Description: "对已发现的 Web 站点探测常见路径（管理后台、配置文件、API 文档等），命中后记录为 URL 资产。",
		Params: []ParamDef{
			{Key: "wordlist", Label: "路径字典", Type: "dict", Default: DictDirCommon, Help: "内置字典或上传的自定义字典"},
			{Key: "threads", Label: "并发数", Type: "number", Default: 10},
			{Key: "timeout", Label: "请求超时 (ms)", Type: "number", Default: 4000},
		},
		SupportsExternal: true,
		ExternalHint:     "可用占位符：{targets_file} 目标文件、{wordlist} 字典路径、{threads}、{timeout} 等参数值。",
		Run:              runDirProbe,
	})
}

package store

// Asset is the normalized view of everything scopelite has discovered.
// Four lightweight types are kept: domain, ip, service and url.
type Asset struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Value       string         `json:"value"`
	Host        string         `json:"host,omitempty"`
	IP          string         `json:"ip,omitempty"`
	Port        int            `json:"port,omitempty"`
	Scheme      string         `json:"scheme,omitempty"`
	Service     string         `json:"service,omitempty"`
	StatusCode  int            `json:"statusCode,omitempty"`
	Title       string         `json:"title,omitempty"`
	Server      string         `json:"server,omitempty"`
	Tech        []string       `json:"tech"`
	Project     string         `json:"project,omitempty"`
	TaskID      string         `json:"taskId,omitempty"`
	FirstTaskID string         `json:"firstTaskId,omitempty"`
	TaskName    string         `json:"taskName,omitempty"`
	Source      string         `json:"source,omitempty"`
	Tags        []string       `json:"tags"`
	Raw         map[string]any `json:"raw,omitempty"`
	CreatedAt   string         `json:"createdAt"`
	UpdatedAt   string         `json:"updatedAt"`
}

// AssetInput is what scanners hand to Store.UpsertAsset. Empty fields never
// overwrite previously known values.
type AssetInput struct {
	Type       string
	Value      string
	Host       string
	IP         string
	Port       int
	Scheme     string
	Service    string
	StatusCode int
	Title      string
	Server     string
	Tech       []string
	Project    string
	TaskID     string
	Source     string
	Tags       []string
	Raw        map[string]any
}

// AssetQuery drives the asset table listing.
type AssetQuery struct {
	Type     string
	Q        string
	Project  string
	Task     string
	Page     int
	PageSize int
}

// TaskStep is persisted as JSON inside a task and holds per-step progress.
type TaskStep struct {
	Tool      string         `json:"tool"`
	Module    string         `json:"module"`
	Label     string         `json:"label"`
	Params    map[string]any `json:"params"`
	Status    string         `json:"status"` // pending running done skipped failed
	Total     int            `json:"total"`
	Done      int            `json:"done"`
	Found     int            `json:"found"`
	StartedAt string         `json:"startedAt,omitempty"`
	EndedAt   string         `json:"endedAt,omitempty"`
	Message   string         `json:"message,omitempty"`
	Mode      string         `json:"mode,omitempty"` // builtin | external
	Path      string         `json:"path,omitempty"` // external binary path
	Args      string         `json:"args,omitempty"` // external argument template
}

// Task is a scan run: a target list executed through a template.
type Task struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Targets        string     `json:"targets"`
	Project        string     `json:"project,omitempty"`
	EnterpriseID   string     `json:"enterpriseId,omitempty"`
	EnterpriseName string     `json:"enterpriseName,omitempty"`
	TemplateID     string     `json:"templateId,omitempty"`
	TemplateName   string     `json:"templateName,omitempty"`
	Status         string     `json:"status"` // pending running done stopped failed
	Progress       int        `json:"progress"`
	Stage          string     `json:"stage,omitempty"`
	TargetCount    int        `json:"targetCount"`
	AssetCount     int        `json:"assetCount"`
	Error          string     `json:"error,omitempty"`
	Steps          []TaskStep `json:"steps"`
	Logs           []string   `json:"logs,omitempty"`
	CreatedAt      string     `json:"createdAt"`
	StartedAt      string     `json:"startedAt,omitempty"`
	EndedAt        string     `json:"endedAt,omitempty"`
}

// TemplateStep is a single tool invocation inside a template.
type TemplateStep struct {
	Tool   string         `json:"tool"`
	Params map[string]any `json:"params,omitempty"`
}

// Template is a reusable ordered list of tool steps.
type Template struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Steps       []TemplateStep `json:"steps"`
	Builtin     bool           `json:"builtin"`
	CreatedAt   string         `json:"createdAt"`
	UpdatedAt   string         `json:"updatedAt"`
}

// ToolState is the persisted, user-editable part of a tool's configuration.
type ToolState struct {
	Key         string         `json:"key"`
	Enabled     bool           `json:"enabled"`
	DisplayName string         `json:"displayName,omitempty"`
	Description string         `json:"description,omitempty"`
	Mode        string         `json:"mode"` // builtin | external
	Path        string         `json:"path,omitempty"`
	Args        string         `json:"args,omitempty"`
	Params      map[string]any `json:"params"`
	UpdatedAt   string         `json:"updatedAt"`
}

// Dictionary is an uploaded wordlist usable by tools.
type Dictionary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // subdomain | dir | generic
	Filename  string `json:"filename"`
	Size      int64  `json:"size"`
	Lines     int    `json:"lines"`
	Builtin   bool   `json:"builtin"`
	CreatedAt string `json:"createdAt,omitempty"`
}

// User is the (single) administrator account.
type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
}

// Overview aggregates the dashboard numbers.
type Overview struct {
	AssetTotal   int            `json:"assetTotal"`
	AssetByType  map[string]int `json:"assetByType"`
	TaskTotal    int            `json:"taskTotal"`
	TaskRunning  int            `json:"taskRunning"`
	TaskDone     int            `json:"taskDone"`
	TemplateCnt  int            `json:"templateCount"`
	ToolEnabled  int            `json:"toolEnabled"`
	ToolTotal    int            `json:"toolTotal"`
	RecentTasks  []Task         `json:"recentTasks"`
	RecentAssets []Asset        `json:"recentAssets"`
	Daily        []DailyCount   `json:"daily"`
	Projects     []string       `json:"projects"`
	TypeCounts   map[string]int `json:"typeCounts"`
}

// DailyCount is one bar of the "assets added in the last 7 days" chart.
type DailyCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// Enterprise is a customer/company whose root domains are managed here.
type Enterprise struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	CreatedAt   string           `json:"createdAt"`
	UpdatedAt   string           `json:"updatedAt"`
	Roots       []EnterpriseRoot `json:"roots"`
	Counts      HierarchyCounts  `json:"counts"`
}

// EnterpriseRoot is a root domain registered under an enterprise. Every
// subdomain / IP / port / service under it is attributed to the enterprise
// dynamically, so scanning first and registering later works too.
type EnterpriseRoot struct {
	ID           string          `json:"id"`
	EnterpriseID string          `json:"enterpriseId"`
	RootDomain   string          `json:"rootDomain"`
	CreatedAt    string          `json:"createdAt"`
	Counts       HierarchyCounts `json:"counts"`
}

// HierarchyCounts summarizes an enterprise or a root-domain tree.
type HierarchyCounts struct {
	Subdomains int `json:"subdomains"`
	IPs        int `json:"ips"`
	Ports      int `json:"ports"`
	Services   int `json:"services"`
	URLs       int `json:"urls"`
}

// HierarchyRoot is the root-domain level of the asset hierarchy.
type HierarchyRoot struct {
	RootID         string          `json:"rootId,omitempty"`
	RootDomain     string          `json:"rootDomain"`
	EnterpriseID   string          `json:"enterpriseId,omitempty"`
	EnterpriseName string          `json:"enterpriseName,omitempty"`
	Registered     bool            `json:"registered"`
	CreatedAt      string          `json:"createdAt,omitempty"`
	RootAssetID    string          `json:"rootAssetId,omitempty"`
	Subdomains     []SubdomainNode `json:"subdomains"`
	Counts         HierarchyCounts `json:"counts"`
}

// SubdomainNode is one hostname (the root domain itself is the apex node).
type SubdomainNode struct {
	Host     string   `json:"host"`
	Apex     bool     `json:"apex"`
	AssetID  string   `json:"assetId,omitempty"`
	Source   string   `json:"source,omitempty"`
	LastSeen string   `json:"lastSeen,omitempty"`
	IPs      []IPNode `json:"ips"`
}

// IPNode is a resolved address belonging to a subdomain.
type IPNode struct {
	IP       string     `json:"ip"`
	AssetID  string     `json:"assetId,omitempty"`
	Private  bool       `json:"private"`
	LastSeen string     `json:"lastSeen,omitempty"`
	Ports    []PortNode `json:"ports"`
}

// PortNode is an open port on an IP.
type PortNode struct {
	Port     int           `json:"port"`
	Protocol string        `json:"protocol"`
	Services []ServiceNode `json:"services"`
}

// ServiceNode is a service exposed on a port (http/https/ssh/...). Web
// services carry the URL assets discovered on that port.
type ServiceNode struct {
	Name    string    `json:"name"`
	Scheme  string    `json:"scheme,omitempty"`
	AssetID string    `json:"assetId,omitempty"`
	URLs    []URLNode `json:"urls"`
}

// URLNode is a discovered URL under a web service.
type URLNode struct {
	ID         string   `json:"id"`
	Value      string   `json:"value"`
	StatusCode int      `json:"statusCode,omitempty"`
	Title      string   `json:"title,omitempty"`
	Server     string   `json:"server,omitempty"`
	Tech       []string `json:"tech,omitempty"`
	Source     string   `json:"source,omitempty"`
	UpdatedAt  string   `json:"updatedAt,omitempty"`
}

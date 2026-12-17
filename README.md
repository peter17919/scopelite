# ScopeLite

轻量化的资产测绘与攻击面管理系统。把 ScopeSentry 服务端与扫描端的核心能力合并重写为一套**单机、单二进制、零外部依赖**的系统，只保留四条主线：

**资产管理 · 资产扫描 · 扫描模板 · 工具（插件）配置 · MCP 接入**

资产按 **企业 → 根域名 → 子域名 → IP → 端口 → 服务** 的层级归并展示，并支持通过根域名进入「串式链路」视图，把子域名、IP、端口、服务（含 URL）串起来查看。

界面风格与 lemon 一致：冷钢白背景 + 电光蓝主色、inset 侧边栏 + 圆角内容区、Geist 字体、等宽数字、克制的层级与留白；同样支持深色主题。

![总览](docs/screenshots/dashboard.png)

## 快速开始

```bash
./build.sh            # 构建前端 + 编译单文件（首次需要 Node 18+ / Go 1.25+）
./scopelite           # 打开 http://127.0.0.1:8787
```

首次启动会自动初始化数据库、5 个内置工具、4 个内置模板，以及管理员账号：

```
admin / admin123      # 可用 SCOPELITE_ADMIN_USER / SCOPELITE_ADMIN_PASSWORD 覆盖
```

> 登录后请点击侧边栏底部的钥匙图标修改密码。

| 配置 | 环境变量 | 命令行 | 默认值 |
| --- | --- | --- | --- |
| 监听地址 | `SCOPELITE_ADDR` | `-addr` | `127.0.0.1:8787`（只监听本机） |
| 数据库 | `SCOPELITE_DATABASE_URL` | `-db` | 空（回退到 SQLite 文件 `data/scopelite.db`） |
| 数据目录 | `SCOPELITE_DATA` | `-data` | `./data`（上传的字典、临时文件） |
| 最大并行任务数 | `SCOPELITE_MAX_PARALLEL` | `-parallel` | `2` |

**生产使用 PostgreSQL**（`-db postgres://...`），启动时自动建表 / 增量迁移；本地未配置 `SCOPELITE_DATABASE_URL` 时回退到 SQLite（WAL 模式，便于开发与测试）。

### PostgreSQL 配置与 SQLite 数据迁移

```bash
# 1) 在 PostgreSQL 上创建独立角色和数据库（不要复用其它系统的库）
sudo -u postgres psql -c "CREATE ROLE scopelite LOGIN PASSWORD '<strong-password>';"
sudo -u postgres psql -c "CREATE DATABASE scopelite OWNER scopelite;"
sudo -u postgres psql -d scopelite -c "GRANT ALL ON SCHEMA public TO scopelite;"

# 2) env 中配置（与 lemon 同机的回环地址）
SCOPELITE_DATABASE_URL='postgres://scopelite:<strong-password>@127.0.0.1:5432/scopelite?sslmode=disable'
```

如果已有旧版 SQLite 数据，停止服务后先迁移到**空**的 PostgreSQL 库，再启动：

```bash
systemctl stop scopelite
cp -a /opt/scopelite/data /opt/scopelite/data.backup.$(date +%Y%m%d-%H%M%S)
/opt/scopelite/scopelite -db "$SCOPELITE_DATABASE_URL" \
  -migrate-from /opt/scopelite/data/scopelite.db
systemctl start scopelite
```

迁移会复制 `users / settings / tools / templates / enterprises / enterprise_roots / assets / tasks / scan_schedules / dictionaries / api_keys` 全部表；目标库必须为空，整个导入在一个事务中完成，失败会回滚。上传的字典文件留在 `data/dicts/` 不动。

> 扫描当前采用进程内 goroutine 并发池，瓶颈是 DNS / TCP / HTTP 网络 IO，任务级和工具级并发由 `-parallel` 与工具参数控制；目前不需要 Redis。将来若做多节点/分布式队列，再引入 Redis 或 PostgreSQL 任务队列即可，单机版本不启动 Redis。

## 功能一览

### 总览

资产总量、运行中任务、模板/工具数量，资产分布、近 7 天新增、最近任务与最近发现，全部一屏呈现，8 秒自动刷新。

### 企业资产（默认视图）

资产默认按 **企业 → 根域名 → 子域名 → IP → 端口 → 服务 → URL** 的层级展示与归并。

- **企业**：支持新建、编辑、删除企业（名称不区分大小写唯一）。企业只是归拢根域名的容器；删除企业 / 移除根域名不会删除资产。
- **根域名**：可一次批量加入多个根域名（每行一个，支持 `example.com`、`*.example.com`、`https://example.com`，自动归一化为小写并去掉末尾点）。一个根域名同一时间只归属一个企业，冲突时在对话框里逐条提示。
- **自动归并**：归属关系是动态计算的，无需重新扫描——
  - 根域名及其下子域名（如 `a.example.com`）自动归入该企业；
  - 子域名的解析 IP（来自 DNS 解析的 `raw.ips`）归并到该企业；
  - 这些 IP 上发现的端口与服务（TCP 扫描 / HTTP 探测）归并；
  - 这些域名 / IP / 端口上发现的 URL（含目录探测结果）归并。
  **先扫描、后添加根域名同样立即生效**，之后的新扫描结果也会持续归并。
- **层级树**：每个根域名一张卡片，根域名（apex，默认展开）→ 子域名 → IP（标注内网）→ 端口 / 协议 → 服务（http/https/ssh...）→ URL（状态码、标题、技术栈）。子域名节点可折叠，节点上的「详情」可跳到对应资产。
- **统计数字可点击**：企业卡片上的「根域名 / 子域名 / IP / 端口 / 服务 / URL」六个数字都是按钮，点击后弹出对应列表（支持关键词筛选，点击任意一行跳到该资产详情或根域名链路）。根域名卡片里的一行小字统计同样是可点击的，并且只统计该根域名范围。
- **端口 / 服务按聚合方式展示**：点击「端口」不再平铺 `ip:port` 明细，而是按端口号聚合——例如 `80/tcp` 一组，下面直接列出拥有该端口的域名与 IP、服务名和 URL 数；点击「服务」则按 `http / https / ssh …` 服务名聚合，列出该服务的端口、域名、IP 和 URL 数。分组内的域名 / IP 标签可点击跳到资产详情；弹窗支持按端口号、服务名、域名、IP 筛选。
- **默认全部收起**：进入企业资产页时每个根域名卡片只显示根域名本身一行，子域名全部隐藏，而且根域名行本身也不自动展开（没有任何节点默认展开）。
- **子域名可隐藏，只留根域名**：每个根域名卡片标题栏有「收起子域名 / 展开子域名（N）」按钮——收起后该根域名下的所有子域名行都从列表里隐藏，只剩根域名本身一行；再点即恢复。根域名列表上方还有「收起全部子域名 / 展开全部子域名」，一次作用于当前企业的所有根域名。隐藏时卡片内会显示「已收起 N 个子域名，点击展开」的提示，点它也能立刻恢复。子域名左侧的箭头仍用于展开它自己的 IP / 端口明细。
- **根域名串式链路**：顶部输入框、根域名卡片上的「串式链路」按钮，或点击根域名，都能进入链路视图：把 `子域名 → IP → 端口 → 服务 → URL` 用带箭头的胶囊串成一行一条。未归属企业的根域名同样可以查看，并提供「加入企业」入口。

![企业资产层级](docs/screenshots/assets-hierarchy.png)

![点击统计数字查看列表](docs/screenshots/stats-dialog.png)

![端口按端口号聚合](docs/screenshots/port-aggregated.png)
![服务按服务名聚合](docs/screenshots/service-aggregated.png)

![默认收起，只显示根域名](docs/screenshots/hierarchy-default-collapsed.png)

![展开全部子域名](docs/screenshots/hierarchy-expanded.png)

![根域名串式链路](docs/screenshots/root-chain.png)

非 apex 子域名的串式链路（`127.0.0.1.nip.io` 由公网通配 DNS 解析回本机，扫描目标仍是本机 demo 服务）：

![子域名串式链路](docs/screenshots/root-chain-subdomain.png)

### 资产清单（表格视图）

层级视图右上角的「资产清单」可切回表格视图，保留原来的全部能力：

- 四类轻量资产模型：**域名 / IP / 端口服务 / Web 站点**，用 `(type, value)` 唯一去重，重复发现时合并新字段。
- 标签页按类型切换并显示数量；关键词搜索、项目筛选、来源任务筛选、分页、勾选批量删除。
- 行内详情抽屉：状态码、标题、Server、技术栈、解析 IP/端口/服务、来源工具与任务、原始 JSON。
- 支持手动添加域名 / IP / URL 作为补充。
- 顶栏全局搜索、最近发现与任务详情的资产链接都会跳到这里并打开对应资产详情。

![资产清单](docs/screenshots/assets.png)

![资产详情](docs/screenshots/asset-detail.png)

### 资产扫描

- 新建任务：任务名（可留空自动命名）、**扫描企业**（可选）、扫描目标（域名 / IP / http(s) URL，一行一个，支持 `#` 注释）、扫描模板、项目/分组。
- **选择企业自动带出根域名**：在新建任务里选择企业后，表单会列出该企业当前的全部根域名作为目标（不再显示手动目标输入框）；任务以这批根域名为目标执行，并在详情和任务列表中带上企业标识。企业还没有根域名时会提示并禁止提交。留空「扫描企业」则仍是手动输入目标。
- 企业资产卡片上也有「扫描企业根域名」快捷按钮：一键打开预选了该企业的新建任务面板，然后选一个模板即可开始巡检。
- 任务创建后在后台立即执行；列表每 2.5 秒刷新进度与状态，状态包含 `排队中 / 扫描中 / 已完成 / 失败 / 已停止`。
- 支持**停止、重新运行、删除、查看详情**。详情里有总进度、每一步的执行状态/进度/新发现资产数、实时日志、任务发现的资产。
- 进程重启时，上次未完成的任务会被标记为「失败 · 服务重启，任务已中断」，不会假装还在运行。

![扫描任务](docs/screenshots/tasks.png)

![任务详情](docs/screenshots/task-detail.png)

![选择企业自动带出根域名](docs/screenshots/task-enterprise-create.png)

![企业根域名任务详情](docs/screenshots/task-enterprise-detail.png)

### 计划任务（定时扫描企业资产）

侧边栏「计划任务」按企业配置定时扫描计划：

- 选择**企业** + **扫描模板**，支持三种频率：
  - `hourly`：每 N 小时（1–168）；
  - `daily`：每天固定 `HH:MM`；
  - `weekly`：每周几的固定 `HH:MM`。
- **目标在触发时动态解析**：每次执行时读取企业当时登记的全部根域名，后来新增的根域名会自动纳入下一次扫描，不需要改计划。
- 计划默认启用，可随时停用/启用、编辑、删除；列表显示企业/模板、执行规则、下次执行、上次执行结果。
- 「立即执行」不会改变下一次定时时间，只额外创建一个任务并跳到任务详情；定时触发则按规则推进下次时间。
- 触发后生成普通扫描任务：`定时扫描 · <企业> · <时间>`，任务列表、任务详情、资产归并与手动任务完全一致。
- 如果上一次计划任务仍在排队/运行，本轮触发会跳过并在计划状态里给出原因，避免任务堆积。
- 扫描任务只会按计划在后台创建；服务重启后计划继续生效，错过的执行不会补跑，只按当前时间计算下一次。
- 时间按服务器本地时区计算。

![计划任务](docs/screenshots/schedule-list.png)

### 扫描模板

- 模板 = 按顺序执行的一组工具步骤；可调整步骤顺序、增删步骤、复制内置模板、编辑任意模板。
- 每个步骤只保存**覆盖参数**：留空即继承「工具配置」里的当前值。这样全局调参能自动作用到所有未覆盖它的模板。
- 4 个内置模板：`快速侦察`、`标准扫描`、`端口与 Web 指纹`、`Web 站点探测`。
- **内置模板不再硬编码字典**：`快速侦察 / 标准扫描 / Web 站点探测` 的子域名爆破、目录探测步骤默认留空字典，继承「工具配置」中当前选中的字典（上传的自定义字典也会生效）。旧版本写入内置模板的 `small` 字典覆盖会在升级时自动清理；用户自己改过的其它覆盖值不会被动。
- 内置模板可改可复制但不可删除；自建模板可删。

![扫描模板](docs/screenshots/templates.png)

![模板编辑](docs/screenshots/template-editor.png)

### 工具（插件）配置

- 5 个内置工具，按 `资产发现 / 端口扫描 / Web 探测` 分组。
- 每个工具有独立启停开关；**被禁用的工具会在任务执行时自动跳过**并记录在步骤中。
- 每个工具都可以自定义：**显示名称、描述、默认参数、关联字典**；模板步骤可按需覆盖（覆盖值数量在模板卡片上可见）。
- **更换工具路径 / 外部程序**：除了内置 Go 实现，工具还可切换为「外部程序」执行——
  - 填绝对路径（如 `/usr/local/bin/httpx`），可点「检测」即时校验文件是否存在且可执行；
  - 填参数模板（如 `-f {targets_file} -w {wordlist} -t {threads}`），可用占位符：`{targets_file}` 目标文件、`{targets}` 目标列表、`{wordlist}` / `{dict}` 解析后的字典文件路径，以及任意步骤参数名（`{threads}`、`{timeout}`…）；
  - 扫描时运行该二进制，把它 **stdout 逐行导入**：URL → URL 资产；`ip:port` → 端口服务；裸 IP → IP 资产；主机名 → 域名资产；
  - 外部程序不可用 / 退出异常 / 无输出会被记录为步骤失败或日志，可随时切回「内置实现」或「恢复默认」。
- **字典库**（工具配置页第二个标签）：
  - 内置 4 个字典（子域名字典 小/常用、路径字典 小/常用）；
  - 支持上传自定义 `.txt` 字典（每行一条，最多 8MB、忽略空行与 `#` 注释），记录行数与大小、可删除；
  - 工具的参数 `wordlist` 现在是「字典」类型：内置/上传字典任选；模板步骤也能为字典参数填覆盖值；
  - 删除字典后，仍引用它的工具/模板会在下次保存或扫描时报「字典不存在」，需要重新选择字典；工具/模板保存时也会校验字典引用是否存在。
- 支持切换外部程序的内置工具：子域名爆破、TCP 端口扫描、HTTP 探活与指纹、目录与敏感路径探测（`SupportsExternal`）；DNS 解析目前仅内置实现。所有工具都支持改名、改描述、改参数。

![工具配置](docs/screenshots/tools.png)

![工具参数与执行方式](docs/screenshots/tool-config.png)

![外部程序配置](docs/screenshots/tool-external.png)

![字典库](docs/screenshots/tools-dictionaries.png)

| 工具 | key | 模块 | 做什么 | 默认参数 |
| --- | --- | --- | --- | --- |
| DNS 解析 | `dns-resolve` | 资产发现 | 域名 → A/AAAA → 域名/IP 资产 | `timeout=3000ms`, `threads=20` |
| 子域名爆破 | `subdomain-brute` | 资产发现 | 按所选字典枚举子域名（内置实现或外部程序），默认启用泛域名解析排除 | `wordlist=subdomain-common`, `exclude_wildcard=true`, `threads=20`, `timeout=2000ms` |
| TCP 端口扫描 | `tcp-connect` | 端口扫描 | TCP 连接探测 → 端口服务资产 | `ports=80,443,8080,8443,8000,8888,22,3306,6379,9200`, `threads=60`, `timeout=800ms` |
| HTTP 探活与指纹 | `http-probe` | Web 探测 | 状态码/标题/Server/技术栈 → URL 与 service 资产 | `timeout=5000ms`, `threads=10`, `follow_redirects=true` |
| 目录与敏感路径探测 | `dir-probe` | Web 探测 | 对根 URL 探测管理入口/敏感路径（内置实现或外部程序） | `wordlist=dir-common`, `threads=10`, `timeout=4000ms` |

端口参数还支持 `web`、`top100` 预设与 `8000-8010` 区间写法。

### 登录与外观

- 单管理员账号，HMAC-SHA256 签名 Cookie 会话（7 天），密码 bcrypt 存储。
- 浅色 / 深色主题一键切换并持久化；响应式布局，手机宽度可用。
- 顶栏全局资产搜索（`⌘K` / `Ctrl+K` 聚焦），登录后侧栏可修改密码、退出登录。

### MCP 接入（把资产导入 lemon）

顶部导航「MCP 接入」（`/mcp-access`）把 ScopeLite 暴露成一个 **Streamable HTTP MCP 服务**，供 lemon 的「资产同步 → ScopeSentry」直接拉取资产：

- **端点**：`POST /mcp`（JSON-RPC 2.0； `initialize` / `tools/list` / `tools/call`），无状态、返回 JSON。
- **鉴权**：在「MCP 接入」页面创建 API Key（`slk_...`，只显示一次，DB 只存 SHA-256 哈希与 `slk_` 前缀）。请求带 `X-API-Key: slk_...` 或 `Authorization: Bearer slk_...`；无效/已撤销/无 Key 返回 401。API Key 可随时在页面删除，立即失效。
- **lemon 兼容工具**（前 4 个与 lemon 现有 `sync_scopesentry.go` 完全对接）：
  - `list_projects_data` — 以「项目」形态返回 ScopeLite 企业，**id 就是企业名**，带 AssetCount / 根域名 / 统计；
  - `get_project` — 按企业名（或企业 ID）返回 name + 换行分隔的根域名 `target`（lemon 用来建公司 + 写资产范围）；
  - `list_tasks` — 任务列表（`{list:[...]}`，含 name/progress/status/creatTime/endTime）；
  - `list_assets` — 按 `asset_type` 分页拉资产：`subdomain`（域名 → host/type/value/ip）、`asset`（端口服务 + URL → domain/ip/port/service/url/title/status/products）、`app`（暂无，返回空列表）。
    `filter` 支持按 **企业名**（`enterprise` / `project` / `company`，也兼容企业 ID）或 **任务名**（`task`，也兼容任务 ID）；同一 key 多值为 OR，不同 key 为 AND。
  - `list_enterprises` — 非 lemon 兼容的附加工具，列出企业、根域名与统计。
- **在 lemon 中使用**：lemon「资产同步 → ScopeSentry」数据源 URL 改成 ScopeLite 的 `http://127.0.0.1:9021/mcp`（与 lemon 同机可直接用回环地址；ScopeLite 默认只监听 127.0.0.1）并填入 `slk_...` 后：
  - *项目维度* 的列表即 ScopeLite 企业（按企业名同步；勾选「按项目建立企业并写入资产范围」会用企业名建 lemon 公司并写入根域名 scope）；
  - *任务维度* 的列表即 ScopeLite 扫描任务（按任务名同步该任务的资产）；
  - 同步类型选「子域名 / 服务」（App 当前无对应数据）。
- 调用示例：`tools/call` `list_assets` → `{"asset_type":"subdomain","filter":{"enterprise":["思必驰"]}}` 或 `{"asset_type":"asset","filter":{"task":["某任务名"]}}`。

![MCP 接入](docs/screenshots/mcp.png)

## 扫描引擎

```
模板步骤:  [dns-resolve] → [subdomain-brute] → [tcp-connect] → [http-probe] → [dir-probe]
                                                                   │
             任务目标 ──► RunContext: Hosts / IPs / Services / URLs 共享状态
```

- 任务以目标为粒度执行；每个工具读取并扩展 `RunContext` 里的集合（例如 `tcp-connect` 把开放端口加入 `Services`，`http-probe` 再把响应的 URL 加入 `URLs`）。
- 所有工具内置在 Go 代码中，直接注册到工具注册表（`internal/engine/registry.go`），没有外部二进制、Yaegi 解释器或远程插件市场。
- 工具行为都是纯 Go 实现：DNS 解析、子域名枚举、TCP 连接探测、HTTP(S) 探测与基于响应头/正文的简单指纹、目录探测。`http-probe` 对任意目标使用 `InsecureSkipVerify`（仅用于识别，不信任目标证书）。
- 这是资产测绘工具，不包含漏洞利用、口令爆破或 Nuclei；只应对**你已获授权**的目标使用。
- 并发、超时都通过参数控制；任务被停止时通过 `context` 取消正在进行的网络请求。
- **子域名爆破的泛域名解析排除**（`exclude_wildcard`，默认开启）：扫描每个根域名前先解析 2 个随机不存在的子域名做探测；如果它们能解析出 IP，说明存在泛解析，记录这组 IP。之后字典候选项的解析结果如果**全部落在泛解析 IP 集合中**就跳过、不写入资产；若候选解析出了集合之外的额外 IP 则保留。任务日志会打印「检测到泛域名解析：*.root → IP」与最终跳过的候选数量。该开关是工具参数：可在「工具配置 → 子域名爆破 → 配置」关闭，也可在模板步骤中单独覆盖（`false`）。
- **DNS 瞬时失败重试**：单次解析超时或返回临时 DNS 错误时自动重试一次（超时翻倍），避免在 20k+ 大字典、高并发下偶发漏掉存在的子域名。每次爆破开始的任务日志会写明本次使用的字典名、条数、并发数、超时与泛域名排除开关，便于核对。

### 模板参数优先级

```
工具默认值 (schema)  →  全局「工具配置」当前值  →  模板步骤覆盖值
```

## 架构

```
┌────────────────────────────────────────────────────────────────────┐
│  浏览器 · React 19 SPA (Vite 构建 → go:embed 进二进制)               │
└──────────────────────────────┬─────────────────────────────────────┘
                               │ Cookie 会话 + JSON /api/*
┌──────────────────────────────▼─────────────────────────────────────┐
│  scopelite（单个 Go 进程，默认 127.0.0.1:8787）                      │
│  ├─ internal/api      net/http 路由、认证、资产/任务/模板/工具接口     │
│  ├─ internal/engine   工具注册表、RunContext、扫描工具、TaskManager    │
│  ├─ internal/store    PostgreSQL（pgx） / SQLite 本地回退 + SQL 查询   │
│  └─ internal/seed     内置工具/模板/管理员首次初始化（幂等）            │
└────────────────────────────────────────────────────────────────────┘
```

目录：

```
scopelite/
├── main.go                 // go:embed web/dist + 启动
├── build.sh                // 前端构建 + 单文件编译
├── go.mod / go.sum
├── internal/
│   ├── api/                // server.go auth.go assets.go tasks.go templates.go tools.go overview.go enterprises.go (+ tests)
│   ├── engine/             // registry.go wordlists.go tools.go runner.go (+ tests)
│   ├── seed/               // 内置模板 / 管理员初始化
│   └── store/              // models.go store.go hierarchy.go（企业 + 层级归并）
├── web/                    // React + TypeScript + Tailwind v4 前端
│   ├── src/{pages,components,lib}
│   └── vite.config.ts
├── e2e/                    // demo 目标服务、seed 脚本、Playwright 冒烟检查
└── docs/screenshots/       // README 截图
```

### HTTP API（节选）

所有 `/api/*`（除登录）都需要有效会话 Cookie；未登录返回 `401 {"error": "..."}`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/auth/login` `{username,password}` | 登录并设置 `sl_session` Cookie |
| POST | `/api/auth/logout` / `GET /api/auth/me` / `POST /api/auth/password` | 退出 / 当前用户 / 改密码 |
| GET | `/api/overview` | 仪表盘聚合数据 |
| GET / POST | `/api/enterprises` | 企业列表（含根域名与统计）/ 新建企业 `{name,description}` |
| PUT / DELETE | `/api/enterprises/{id}` | 编辑 / 删除企业（删除只解除归并，不删资产） |
| GET | `/api/enterprises/{id}/tree` | 企业完整层级树：`subdomains → ips → ports → services → urls` |
| POST | `/api/enterprises/{id}/roots` `{domains:[...]}` | 批量添加根域名，返回 `added / existing / errors` |
| DELETE | `/api/enterprises/{id}/roots/{rootId}` | 移除根域名（解除归并） |
| GET | `/api/hierarchy/root?domain=example.com` | 任意根域名的链路树（含是否已归属企业） |
| GET | `/api/assets?type=&q=&project=&task=&page=&pageSize=` | 资产分页 + 类型计数 |
| POST | `/api/assets` `{type,value,project}` | 手动添加资产（domain/ip/url） |
| GET / DELETE | `/api/assets/{id}` | 资产详情 / 删除 |
| POST | `/api/assets/batch-delete` `{ids}` | 批量删除 |
| GET / POST | `/api/tasks` | 任务列表（`?status=`）/ 创建并启动任务 `{name,targets,templateId,project?,enterpriseId?}`；传 `enterpriseId` 时自动以该企业根域名为 targets |
| GET / DELETE | `/api/tasks/{id}` | 任务详情（含步骤、日志、资产）/ 删除 |
| POST | `/api/tasks/{id}/stop` / `/restart` | 停止 / 重置并重新运行 |
| GET / POST | `/api/templates` | 模板列表 / 新建 |
| PUT / DELETE | `/api/templates/{id}` | 更新 / 删除（内置不可删） |
| GET | `/api/tools` | 工具定义 + schema + 当前值 + 执行方式 + 字典列表 |
| PUT | `/api/tools/{key}` `{enabled?,displayName?,description?,mode?,path?,args?,params?}` | 保存工具配置；`mode=external` 需绝对路径 |
| POST | `/api/tools/{key}/check-path` `{path}` | 校验外部程序是否存在且可执行 |
| POST | `/api/tools/{key}/reset` | 恢复默认并启用（含清除外部程序设置） |
| GET | `/api/mcp/meta` | MCP 端点信息与工具清单 |
| GET / POST | `/api/mcp/keys` | API Key 列表 / 新建 `{name}`（返回一次性明文 `key`） |
| DELETE | `/api/mcp/keys/{id}` | 删除 API Key（立即失效） |
| GET | `/api/dictionaries` | 已上传字典 + 内置字典 |
| POST | `/api/dictionaries` | multipart 上传：`name`、`kind`(subdomain/dir/generic)、`file` |
| DELETE | `/api/dictionaries/{id}` | 删除上传字典（被工具引用时拒绝） |
| GET | `/healthz` | 健康检查 |

### 数据模型

核心表：`assets`、`tasks`、`templates`、`tools`、`users`、`settings`、`enterprises`、`enterprise_roots`、`dictionaries`、`api_keys`。生产库为 PostgreSQL；字段类型与查询保持跨 SQLite/PostgreSQL 兼容（时间、JSON 仍以 TEXT 存储）。

- `assets`：`id, type(domain|ip|service|url), value, host, ip, port, scheme, service, status_code, title, server, tech(JSON), project, task_id, first_task_id, source, tags(JSON), raw(JSON), created_at, updated_at`，唯一约束 `(type,value)`；`UpsertAsset` 只合并非空字段，`task_id` 指向最近一次发现它的任务，`first_task_id` 保留首次发现来源。
- `tasks`：`status, progress, stage, target_count, asset_count, enterprise_id, enterprise_name, steps(JSON), logs(JSON), started_at, ended_at, error`。`steps` 记录每一步的 `tool, params, status, total, done, found, message`。选择企业创建时，创建时刻的根域名列表会写进 `targets`（加上 `enterprise_id/enterprise_name` 快照），因此后续企业根域名变动不影响已创建任务的目标；重跑沿用该快照。旧库在启动时通过 `ensureColumn` 自动补上 `enterprise_id/enterprise_name` 两列。
- `templates`：`steps(JSON)` 为 `[{tool, params}]`，`params` 是稀疏覆盖表。
- `tools`：`key, enabled, display_name, description, mode(builtin|external), path, args, params(JSON), updated_at`；展示用的 schema 来自 Go 工具注册表，`display_name/description/mode/path/args` 由用户配置覆盖。旧库启动时自动补列。
- `dictionaries`：`id, name, kind, filename, size, lines, builtin, created_at`；上传的字典文件落在 `<data>/dicts/<id>.txt`。
- `enterprises`：`id, name(唯一，不区分大小写), description, created_at, updated_at`。
- `enterprise_roots`：`id, enterprise_id, root_domain(全局唯一), created_at`。归属关系不冗余写在 `assets` 上，而是在读取企业/根域名层级时由根域名注册表动态计算（子域名后缀匹配 → `raw.ips` → IP → service/url），因此先扫描后加根域名也会立即生效。

## 开发与验证

```bash
# 1) Go 单元/接口测试（引擎真实打本地 httptest 目标；API 全流程）
go test ./...

# 2) 前端开发（代理 /api → 127.0.0.1:8787）
cd web && npm install && npm run dev     # http://127.0.0.1:5173

# 3) 前端类型检查 + 构建
cd web && npm run build

# 4) 浏览器冒烟检查（需要本机 Chrome；先启动服务并灌入 demo 数据）
cd scopelite
node e2e/demo-server.mjs &                 # 127.0.0.1:8080 的本地靶标
node e2e/seed-demo.mjs                     # 通过 API 建模板、跑扫描
cd e2e && npm install && node check.mjs    # 校验 5 个页面/抽屉/暗色/移动端，输出 docs/screenshots
```

已有测试覆盖：目标解析、端口解析、完整扫描流水线（DNS → 端口 → HTTP 探测 → 标题/指纹入库）、子域名爆破泛域名解析排除（默认跳过来自泛解析的候选且保留真实解析，关闭开关后全部保留）、任务停止、模板 CRUD 校验、工具参数校验/重置、资产 CRUD/筛选、任务生命周期（创建→完成→重跑→删除）、鉴权，以及企业 CRUD / 根域名批量添加/冲突/移除 / 层级归并（域名 → IP → 端口 → 服务 → URL）/ 根域名链路接口。浏览器冒烟检查还覆盖了「新建企业 → 添加根域名 → 串式链路 → 删除企业」的完整 UI 流程、「企业页快捷创建扫描任务 → 自动带出根域名 → 选模板执行 → 任务完成并带企业标识 → 手动模式仍可输入目标」的企业根域名扫描流程（`e2e/check-enterprise-task.mjs`），「统计数字可点击且列表条数与数字一致 → 弹窗筛选 → 点击行跳转」「端口 / 服务弹窗按端口号 / 服务名聚合，分组下列出域名与 IP，不再平铺 ip:port」「收起子域名后只剩根域名一行 → 其它根域名不受影响 → 提示条恢复 → 企业级全部收起 / 展开」的层级交互（`e2e/check-stats.mjs`），以及「工具改名/改描述 → 上传字典并绑定到工具字典参数 → 切换外部程序并检测路径 → 恢复默认 → 删除字典」的完整工具配置流程（`e2e/check-tools.mjs`）、「创建 API Key → MCP initialize/tools/list/tools/call → 按企业名与任务名拉取资产 → 删除 Key 后立即失效」的 MCP 流程（`e2e/check-mcp.mjs`），以及「绑定上传字典后，内置模板的字典步骤继承该字典而不是旧的 small 覆盖」的回归测试。计划任务另有 NextRun 时间计算单测、CRUD/立即执行 API 测试，以及「新建每日计划 → 编辑为每周 → 立即执行生成企业任务 → 停用/启用 → 删除」的浏览器流程（`e2e/check-schedules.mjs`），并额外验证了到点后实际自动创建任务。

## 与 ScopeSentry 的关系 / 取舍

| | ScopeSentry（原） | ScopeLite（本仓库） |
| --- | --- | --- |
| 形态 | 服务端 + 独立扫描端 + MongoDB + Redis + 多节点 | 单个 Go 二进制 + PostgreSQL（本地可回退 SQLite）+ 内嵌前端 |
| 资产模型 | 13+ 类（app/mp/IP/crawler/敏感/接管/页面监控…） | 4 类（domain / ip / service / url） |
| 扫描 | 13 级流水线、每级多插件、Yaegi 自定义插件、外部二进制 | 5 个内置 Go 工具，模板按步骤组合 |
| 模板 | 模块 → 插件 hash + 参数 map | 有序步骤 `[{tool, params}]`，参数留空继承全局 |
| 工具配置 | 插件管理/重装/节点一致性/参数列表 | 开关 + 默认参数 + 恢复默认 |
| 项目 | 独立项目页、聚合视图、AssetCount 维护 | 资产与任务的 `project` 标签字段 + 筛选 |
| 账号 | 用户 / 角色 / JWT / API Key / MCP | 单管理员 + HMAC Cookie 会话 + MCP API Key |
| 前端 | Vue3 + Element Plus（多页面、功能全） | React 19 + Tailwind v4 + 自写 shadcn 风格组件（5 个页面，页面轻量化） |
| 部署依赖 | MongoDB、Redis、宿主机网络、节点 daemon | PostgreSQL（或本地 SQLite）；无需 Redis / 节点 daemon |

保留：资产库、扫描任务、计划任务、扫描模板、工具配置核心主线，以及项目标签、任务停止/重跑、日志/进度、技术指纹、URL/目录探测。

未包含（有意精简）：多节点分布式调度、定时任务、POC / 指纹库 / 敏感规则管理、页面监控、APP/小程序采集、子域名接管、多用户 RBAC、Yaegi 自定义插件。外部二进制工具通过「工具配置 → 外部程序」支持；MCP 与 API Key 已支持（见「MCP 接入」）。

## 备注

- 项目根目录已 `git init`。Tailwind v4 的自动源码探测以 git 根为边界；若拷贝到上层存在 `*` 这种 `.gitignore` 的目录，工具类可能不会生成（本环境就是这种情况，已通过初始化 git 仓库 + 在 `index.css` 中显式 `@source` 解决）。
- `go.mod` 指定 `toolchain go1.26.10`、`github.com/jackc/pgx/v5`（PostgreSQL）和 `modernc.org/sqlite`（本地回退/测试）。CI 或构建机没有该工具链时，Go 会自动下载。
- 运行数据与缓存都在 `.gitignore` 中（`data/`、`web/node_modules/`、`web/dist/`、`.gocache/` 等）。

## 以 systemd 部署（Linux）

示例 unit 见 [`deploy/scopelite.service`](deploy/scopelite.service)：监听 `127.0.0.1:9021`（仅本机回环；外网访问请走 SSH 隧道或反向代理），数据目录 `/opt/scopelite/data`，以 `scopelite` 系统用户运行。把 linux/amd64 二进制放到 `/opt/scopelite/scopelite`，创建 `/opt/scopelite/scopelite.env`（`chmod 600`，至少包含 `SCOPELITE_ADMIN_PASSWORD=...` 和 `SCOPELITE_DATABASE_URL=postgres://...`），然后：

```bash
systemctl daemon-reload
systemctl enable --now scopelite
systemctl status scopelite --no-pager
journalctl -u scopelite -f
```

本地交叉编译：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/scopelite-linux-amd64 .`

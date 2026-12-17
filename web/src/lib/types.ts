export type AssetType = 'domain' | 'ip' | 'service' | 'url'

export interface Asset {
  id: string
  type: AssetType | string
  value: string
  host?: string
  ip?: string
  port?: number
  scheme?: string
  service?: string
  statusCode?: number
  title?: string
  server?: string
  tech: string[]
  project?: string
  taskId?: string
  firstTaskId?: string
  taskName?: string
  source?: string
  tags: string[]
  raw?: Record<string, unknown>
  createdAt: string
  updatedAt: string
}

export interface TaskStep {
  tool: string
  module: string
  label: string
  params: Record<string, unknown>
  mode?: 'builtin' | 'external' | string
  path?: string
  args?: string
  status: 'pending' | 'running' | 'done' | 'skipped' | 'failed' | 'stopped' | string
  total: number
  done: number
  found: number
  startedAt?: string
  endedAt?: string
  message?: string
}

export interface Task {
  id: string
  name: string
  targets: string
  project?: string
  enterpriseId?: string
  enterpriseName?: string
  templateId?: string
  templateName?: string
  status: 'pending' | 'running' | 'done' | 'stopped' | 'failed' | string
  progress: number
  stage?: string
  targetCount: number
  assetCount: number
  error?: string
  steps: TaskStep[]
  logs?: string[]
  createdAt: string
  startedAt?: string
  endedAt?: string
}

export interface TemplateStep {
  tool: string
  params?: Record<string, unknown>
}

export interface Template {
  id: string
  name: string
  description: string
  steps: TemplateStep[]
  builtin: boolean
  createdAt: string
  updatedAt: string
}

export interface ParamDef {
  key: string
  label: string
  type: 'text' | 'textarea' | 'number' | 'boolean' | 'select' | string
  default: unknown
  options?: string[]
  help?: string
  placeholder?: string
}

export interface ToolView {
  key: string
  name: string
  displayName: string
  module: string
  moduleLabel: string
  description: string
  version: string
  schema: ParamDef[]
  values: Record<string, unknown>
  enabled: boolean
  supportsExternal: boolean
  externalHint?: string
  mode: 'builtin' | 'external'
  path: string
  args: string
  pathExists: boolean
  updatedAt?: string
}

export interface Dictionary {
  id: string
  name: string
  kind: 'subdomain' | 'dir' | 'generic' | string
  filename: string
  size: number
  lines: number
  builtin: boolean
  createdAt?: string
}

export interface DictionaryResponse {
  items: Dictionary[]
  builtin: Dictionary[]
}

export interface DailyCount {
  date: string
  count: number
}

export interface Overview {
  assetTotal: number
  assetByType: Record<string, number>
  taskTotal: number
  taskRunning: number
  taskDone: number
  templateCount: number
  toolEnabled: number
  toolTotal: number
  recentTasks: Task[]
  recentAssets: Asset[]
  daily: DailyCount[]
  projects: string[]
  typeCounts: Record<string, number>
}

export interface AssetListResponse {
  items: Asset[]
  total: number
  counts: Record<string, number>
  page: number
  pageSize: number
}

export interface TaskListResponse {
  items: Task[]
  statusCounts: Record<string, number>
}

export interface TaskDetailResponse {
  task: Task
  assets: Asset[]
  running: boolean
}

export interface HierarchyCounts {
  subdomains: number
  ips: number
  ports: number
  services: number
  urls: number
}

export interface EnterpriseRoot {
  id: string
  enterpriseId: string
  rootDomain: string
  createdAt: string
  counts: HierarchyCounts
}

export interface Enterprise {
  id: string
  name: string
  description: string
  createdAt: string
  updatedAt: string
  roots: EnterpriseRoot[]
  counts: HierarchyCounts
}

export interface URLNode {
  id: string
  value: string
  statusCode?: number
  title?: string
  server?: string
  tech?: string[]
  source?: string
  updatedAt?: string
}

export interface ServiceNode {
  name: string
  scheme?: string
  assetId?: string
  urls: URLNode[]
}

export interface PortNode {
  port: number
  protocol: string
  services: ServiceNode[]
}

export interface IPNode {
  ip: string
  assetId?: string
  private: boolean
  lastSeen?: string
  ports: PortNode[]
}

export interface SubdomainNode {
  host: string
  apex: boolean
  assetId?: string
  source?: string
  lastSeen?: string
  ips: IPNode[]
}

export interface HierarchyRoot {
  rootId?: string
  rootDomain: string
  enterpriseId?: string
  enterpriseName?: string
  registered: boolean
  createdAt?: string
  rootAssetId?: string
  subdomains: SubdomainNode[]
  counts: HierarchyCounts
}

export interface EnterpriseTreeResponse {
  enterprise: Enterprise
  roots: HierarchyRoot[]
}

export interface AddRootsResponse {
  added: string[]
  existing: string[]
  errors: { domain: string; message: string }[]
}

export interface APIKey {
  id: string
  name: string
  prefix: string
  createdAt: string
  lastUsedAt?: string
}

export interface MCPToolMeta {
  name: string
  description: string
  group: string
  schema: Record<string, unknown>
}

export interface MCPMeta {
  endpoint: string
  transport: string
  auth: string[]
  tools: MCPToolMeta[]
}

export type ScheduleFrequency = 'hourly' | 'daily' | 'weekly'

export interface ScanSchedule {
  id: string
  name: string
  enterpriseId: string
  enterpriseName?: string
  templateId: string
  templateName?: string
  frequency: ScheduleFrequency
  timeOfDay: string
  weekday: number
  intervalHours: number
  enabled: boolean
  nextRunAt?: string
  lastRunAt?: string
  lastStatus?: string
  lastError?: string
  lastTaskId?: string
  createdAt: string
  updatedAt: string
}

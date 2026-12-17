import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import {
  CheckCircle2,
  FileText,
  FolderSearch,
  RefreshCw,
  RotateCcw,
  Settings2,
  Terminal,
  Trash2,
  Upload,
  Wrench,
  XCircle,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, errorMessage } from '../lib/api'
import type { Dictionary, DictionaryResponse, ParamDef, ToolView } from '../lib/types'
import { formatParamValue } from '../lib/utils'
import { moduleIcon } from '../lib/meta'
import { PageHeader, EmptyState, InfoNote } from '../components/layout'
import {
  Badge,
  Button,
  ConfirmDialog,
  Dialog,
  Field,
  Input,
  Select,
  Sheet,
  Skeleton,
  Spinner,
  Switch,
  Tabs,
  Textarea,
  type TabItem,
} from '../components/ui'

const KIND_LABEL: Record<string, string> = { subdomain: '子域名', dir: '目录/路径', generic: '通用' }

function draftFromTool(tool: ToolView): Record<string, string> {
  const out: Record<string, string> = {}
  for (const p of tool.schema) {
    const value = tool.values[p.key] ?? p.default
    out[p.key] = typeof value === 'boolean' ? String(value) : String(value ?? '')
  }
  return out
}

function formatBytes(size: number): string {
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / 1024 / 1024).toFixed(1)} MB`
}

export default function ToolsPage() {
  const [tab, setTab] = useState('tools')
  const [tools, setTools] = useState<ToolView[]>([])
  const [dicts, setDicts] = useState<DictionaryResponse>({ items: [], builtin: [] })
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [togglingKey, setTogglingKey] = useState<string | null>(null)

  // config sheet state
  const [editing, setEditing] = useState<ToolView | null>(null)
  const [draft, setDraft] = useState<Record<string, string>>({})
  const [displayName, setDisplayName] = useState('')
  const [description, setDescription] = useState('')
  const [mode, setMode] = useState<'builtin' | 'external'>('builtin')
  const [path, setPath] = useState('')
  const [args, setArgs] = useState('')
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState('')
  const [pathStatus, setPathStatus] = useState<{ exists: boolean; executable: boolean; message: string } | null>(null)
  const [checkingPath, setCheckingPath] = useState(false)

  // upload dialog
  const [uploadOpen, setUploadOpen] = useState(false)
  const [dictName, setDictName] = useState('')
  const [dictKind, setDictKind] = useState('subdomain')
  const [dictFile, setDictFile] = useState<File | null>(null)
  const [uploading, setUploading] = useState(false)
  const [uploadError, setUploadError] = useState('')
  const fileRef = useRef<HTMLInputElement>(null)
  const [deleteDict, setDeleteDict] = useState<Dictionary | null>(null)
  const [deleting, setDeleting] = useState(false)

  const load = useCallback(async (silent = false) => {
    if (!silent) setRefreshing(true)
    try {
      const [toolRes, dictRes] = await Promise.all([
        api<{ items: ToolView[] }>('/api/tools'),
        api<DictionaryResponse>('/api/dictionaries'),
      ])
      setTools(toolRes.items ?? [])
      setDicts({ items: dictRes.items ?? [], builtin: dictRes.builtin ?? [] })
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }, [])

  useEffect(() => {
    void load(true)
  }, [load])

  const allDicts = useMemo(() => [...dicts.builtin, ...dicts.items], [dicts])

  const groups = useMemo(() => {
    const map = new Map<string, ToolView[]>()
    for (const t of tools) {
      const label = t.moduleLabel || t.module
      if (!map.has(label)) map.set(label, [])
      map.get(label)!.push(t)
    }
    return Array.from(map.entries())
  }, [tools])

  const enabledCount = tools.filter((t) => t.enabled).length
  const externalCount = tools.filter((t) => t.mode === 'external').length

  function replaceTool(updated: ToolView) {
    setTools((prev) => prev.map((t) => (t.key === updated.key ? updated : t)))
  }

  async function toggle(tool: ToolView) {
    setTogglingKey(tool.key)
    try {
      const updated = await api<ToolView>(`/api/tools/${tool.key}`, {
        method: 'PUT',
        body: { enabled: !tool.enabled },
      })
      replaceTool(updated)
      toast.success(`${updated.displayName} 已${updated.enabled ? '启用' : '停用'}`)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setTogglingKey(null)
    }
  }

  function openConfig(tool: ToolView) {
    setEditing(tool)
    setDraft(draftFromTool(tool))
    setDisplayName(tool.displayName)
    setDescription(tool.description)
    setMode(tool.mode === 'external' ? 'external' : 'builtin')
    setPath(tool.path)
    setArgs(tool.args)
    setPathStatus(null)
    setSaveError('')
  }

  async function checkPath() {
    if (!editing || !path.trim()) {
      toast.error('请先填写程序路径')
      return
    }
    setCheckingPath(true)
    try {
      const res = await api<{ exists: boolean; executable: boolean; message: string }>(
        `/api/tools/${editing.key}/check-path`,
        { method: 'POST', body: { path: path.trim() } },
      )
      setPathStatus(res)
      if (res.exists && res.executable) toast.success(res.message)
      else toast.error(res.message)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setCheckingPath(false)
    }
  }

  async function saveConfig(e: FormEvent) {
    e.preventDefault()
    if (!editing) return
    setSaveError('')
    if (mode === 'external') {
      if (!path.trim()) {
        setSaveError('使用外部程序时需要填写可执行文件路径')
        return
      }
      if (!path.trim().startsWith('/')) {
        setSaveError('外部程序路径必须是绝对路径，例如 /usr/local/bin/httpx')
        return
      }
    }
    const params: Record<string, unknown> = {}
    for (const p of editing.schema) {
      const raw = draft[p.key] ?? ''
      if (p.type === 'number') {
        const n = Number(raw)
        if (raw.trim() === '' || !Number.isFinite(n)) {
          setSaveError(`「${p.label}」必须是数字`)
          return
        }
        params[p.key] = n
      } else if (p.type === 'boolean') {
        params[p.key] = raw === 'true'
      } else if (p.type === 'dict') {
        if (!raw) {
          setSaveError(`请为「${p.label}」选择一个字典`)
          return
        }
        params[p.key] = raw
      } else {
        params[p.key] = raw
      }
    }
    setSaving(true)
    try {
      const updated = await api<ToolView>(`/api/tools/${editing.key}`, {
        method: 'PUT',
        body: {
          enabled: editing.enabled,
          displayName: displayName.trim(),
          description: description.trim(),
          mode,
          path: path.trim(),
          args: args.trim(),
          params,
        },
      })
      replaceTool(updated)
      toast.success('工具配置已保存')
      setEditing(null)
    } catch (err) {
      setSaveError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function resetConfig() {
    if (!editing) return
    setSaving(true)
    try {
      const updated = await api<ToolView>(`/api/tools/${editing.key}/reset`, { method: 'POST' })
      replaceTool(updated)
      setEditing(updated)
      setDraft(draftFromTool(updated))
      setDisplayName(updated.displayName)
      setDescription(updated.description)
      setMode('builtin')
      setPath('')
      setArgs('')
      setPathStatus(null)
      setSaveError('')
      toast.success('已恢复默认配置')
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function submitUpload(e: FormEvent) {
    e.preventDefault()
    setUploadError('')
    if (!dictFile) {
      setUploadError('请选择要上传的字典文件')
      return
    }
    const form = new FormData()
    form.append('name', dictName.trim())
    form.append('kind', dictKind)
    form.append('file', dictFile)
    setUploading(true)
    try {
      const res = await fetch('/api/dictionaries', { method: 'POST', body: form, credentials: 'same-origin' })
      const text = await res.text()
      const data = text ? JSON.parse(text) : {}
      if (!res.ok) throw new Error(data.error || `上传失败（${res.status}）`)
      toast.success(`字典「${data.name}」已上传，共 ${data.lines} 行`)
      setUploadOpen(false)
      setDictName('')
      setDictFile(null)
      if (fileRef.current) fileRef.current.value = ''
      await load(true)
    } catch (err) {
      setUploadError(errorMessage(err))
    } finally {
      setUploading(false)
    }
  }

  async function performDelete() {
    if (!deleteDict) return
    setDeleting(true)
    try {
      await api(`/api/dictionaries/${deleteDict.id}`, { method: 'DELETE' })
      toast.success('字典已删除')
      setDeleteDict(null)
      await load(true)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  const tabs: TabItem[] = [
    { key: 'tools', label: '扫描工具', count: tools.length },
    { key: 'dicts', label: '字典库', count: allDicts.length },
  ]

  return (
    <div>
      <PageHeader
        eyebrow="TOOLBOX"
        title="工具配置"
        description="配置内置工具的显示名称、执行方式（内置实现或外部程序）、参数与字典；模板步骤未覆盖的参数将在这里生效。"
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => void load()} disabled={refreshing}>
              <RefreshCw className={`size-3.5 ${refreshing ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            {tab === 'dicts' && (
              <Button size="sm" onClick={() => { setUploadError(''); setUploadOpen(true) }}>
                <Upload className="size-4" />
                上传字典
              </Button>
            )}
          </>
        }
      />

      <div className="mb-4">
        <Tabs items={tabs} value={tab} onChange={setTab} />
      </div>

      {tab === 'tools' ? (
        <>
          {!loading && tools.length > 0 && (
            <InfoNote className="mb-4 flex flex-wrap items-center gap-x-2 gap-y-1">
              <span>
                共 <span className="font-medium text-foreground">{tools.length}</span> 个工具，已启用{' '}
                <span className="font-medium text-foreground">{enabledCount}</span> 个，其中{' '}
                <span className="font-medium text-foreground">{externalCount}</span> 个使用外部程序。
              </span>
              <span>禁用的工具会在扫描任务中被自动跳过；点「配置」可改名、换执行方式、调参数或挂字典。</span>
            </InfoNote>
          )}

          {loading ? (
            <div className="grid gap-3 md:grid-cols-2">
              {[0, 1, 2, 3].map((i) => (
                <Skeleton key={i} className="h-48 rounded-2xl" />
              ))}
            </div>
          ) : tools.length === 0 ? (
            <EmptyState icon={<Wrench className="size-5" />} title="暂无可用工具" description="工具注册表为空。" />
          ) : (
            <div className="space-y-6">
              {groups.map(([label, items]) => {
                const Icon = moduleIcon(items[0]?.module ?? '')
                return (
                  <section key={label}>
                    <div className="mb-2.5 flex items-center gap-2">
                      <span className="flex size-7 items-center justify-center rounded-lg border border-border/70 bg-card">
                        <Icon className="size-3.5 text-muted-foreground" />
                      </span>
                      <h2 className="text-sm font-medium">{label}</h2>
                      <span className="font-mono text-[11px] text-muted-foreground">{items.length}</span>
                    </div>

                    <div className="grid gap-3 md:grid-cols-2">
                      {items.map((tool) => {
                        const ToolIcon = moduleIcon(tool.module)
                        return (
                          <div
                            key={tool.key}
                            className={`flex flex-col rounded-2xl border border-border/70 bg-card p-4 transition-opacity ${
                              tool.enabled ? '' : 'opacity-70'
                            }`}
                          >
                            <div className="flex items-start gap-3">
                              <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                                <ToolIcon className="size-4" />
                              </span>
                              <div className="min-w-0 flex-1">
                                <div className="flex flex-wrap items-center gap-2">
                                  <h3 className="text-sm font-semibold">{tool.displayName}</h3>
                                  <span className="font-mono text-[10px] text-muted-foreground">v{tool.version}</span>
                                  {tool.mode === 'external' ? (
                                    <Badge tone="warning">
                                      <Terminal className="size-3" />
                                      外部程序
                                    </Badge>
                                  ) : (
                                    <Badge tone="primary">内置实现</Badge>
                                  )}
                                  {!tool.enabled && <Badge>已禁用</Badge>}
                                </div>
                                <div className="mt-0.5 font-mono text-[10.5px] text-muted-foreground">{tool.key}</div>
                              </div>
                              <Switch
                                checked={tool.enabled}
                                disabled={togglingKey === tool.key}
                                onCheckedChange={() => void toggle(tool)}
                                ariaLabel={`启用 ${tool.displayName}`}
                              />
                            </div>

                            <p className="mt-2.5 min-h-10 line-clamp-2 text-xs leading-relaxed text-muted-foreground">
                              {tool.description}
                            </p>

                            {tool.mode === 'external' && (
                              <div className="mt-2 flex items-start gap-1.5 rounded-lg border border-border/60 bg-muted/30 px-2 py-1.5">
                                {tool.pathExists ? (
                                  <CheckCircle2 className="mt-0.5 size-3.5 shrink-0 text-emerald-600" />
                                ) : (
                                  <XCircle className="mt-0.5 size-3.5 shrink-0 text-amber-600" />
                                )}
                                <code className="min-w-0 flex-1 truncate font-mono text-[11px]" title={tool.path}>
                                  {tool.path || '未填写路径'}
                                </code>
                              </div>
                            )}

                            <div className="mt-2 grid flex-1 grid-cols-2 gap-x-3 gap-y-1 border-t border-border/60 pt-3">
                              {tool.schema.length === 0 ? (
                                <span className="text-[11px] text-muted-foreground">无参数</span>
                              ) : (
                                tool.schema.slice(0, 4).map((p) => (
                                  <div
                                    key={p.key}
                                    className="min-w-0 truncate text-[11px]"
                                    title={`${p.label}: ${formatParamValue(tool.values[p.key])}`}
                                  >
                                    <span className="text-muted-foreground">{p.label}</span>{' '}
                                    <span className="font-mono text-foreground/80">
                                      {p.type === 'dict'
                                        ? allDicts.find((d) => d.id === tool.values[p.key])?.name ?? formatParamValue(tool.values[p.key])
                                        : formatParamValue(tool.values[p.key])}
                                    </span>
                                  </div>
                                ))
                              )}
                            </div>

                            <div className="mt-3 flex items-center justify-between gap-2">
                              <span className="text-[10px] text-muted-foreground">{tool.schema.length} 个参数</span>
                              <Button variant="outline" size="sm" onClick={() => openConfig(tool)}>
                                <Settings2 className="size-3.5" />
                                配置
                              </Button>
                            </div>
                          </div>
                        )
                      })}
                    </div>
                  </section>
                )
              })}
            </div>
          )}
        </>
      ) : (
        <div className="space-y-6">
          <section>
            <div className="mb-2.5 flex items-center gap-2">
              <span className="flex size-7 items-center justify-center rounded-lg border border-border/70 bg-card">
                <FileText className="size-3.5 text-muted-foreground" />
              </span>
              <h2 className="text-sm font-medium">上传的字典</h2>
              <span className="font-mono text-[11px] text-muted-foreground">{dicts.items.length}</span>
            </div>
            {dicts.items.length === 0 ? (
              <div className="rounded-2xl border border-border/70 bg-card">
                <EmptyState
                  icon={<Upload className="size-5" />}
                  title="还没有上传字典"
                  description="支持 .txt / 纯文本，每行一条；上传后可在工具参数或模板步骤中选用。"
                  action={
                    <Button size="sm" onClick={() => { setUploadError(''); setUploadOpen(true) }}>
                      <Upload className="size-4" />
                      上传字典
                    </Button>
                  }
                />
              </div>
            ) : (
              <div className="overflow-hidden rounded-2xl border border-border/70 bg-card">
                <table className="w-full min-w-[720px] text-left text-sm">
                  <thead>
                    <tr className="border-b border-border/60 text-xs text-muted-foreground">
                      <th className="px-4 py-2.5 font-medium">字典</th>
                      <th className="px-3 py-2.5 font-medium">类型</th>
                      <th className="px-3 py-2.5 font-medium">行数</th>
                      <th className="px-3 py-2.5 font-medium">大小</th>
                      <th className="px-3 py-2.5 font-medium">文件名</th>
                      <th className="px-3 py-2.5 text-right font-medium">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {dicts.items.map((d) => (
                      <tr key={d.id} className="border-b border-border/60 last:border-0 hover:bg-muted/30">
                        <td className="px-4 py-3">
                          <div className="flex items-center gap-2">
                            <FolderSearch className="size-3.5 text-muted-foreground" />
                            <span className="font-medium">{d.name}</span>
                            <Badge>{d.id}</Badge>
                          </div>
                        </td>
                        <td className="px-3 py-3 text-xs text-muted-foreground">{KIND_LABEL[d.kind] ?? d.kind}</td>
                        <td className="px-3 py-3 font-mono text-xs tabular-nums">{d.lines}</td>
                        <td className="px-3 py-3 font-mono text-xs tabular-nums">{formatBytes(d.size)}</td>
                        <td className="px-3 py-3 font-mono text-xs text-muted-foreground">{d.filename}</td>
                        <td className="px-3 py-3 text-right">
                          <Button
                            variant="ghost"
                            size="iconSm"
                            title="删除字典"
                            aria-label={`删除字典 ${d.name}`}
                            onClick={() => setDeleteDict(d)}
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section>
            <div className="mb-2.5 flex items-center gap-2">
              <span className="flex size-7 items-center justify-center rounded-lg border border-border/70 bg-card">
                <FileText className="size-3.5 text-muted-foreground" />
              </span>
              <h2 className="text-sm font-medium">内置字典</h2>
              <span className="font-mono text-[11px] text-muted-foreground">{dicts.builtin.length}</span>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              {dicts.builtin.map((d) => (
                <div key={d.id} className="rounded-2xl border border-border/70 bg-card p-4">
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-medium">{d.name}</span>
                    <Badge tone="primary">内置</Badge>
                  </div>
                  <div className="mt-1 font-mono text-[11px] text-muted-foreground">{d.id}</div>
                  <div className="mt-2 flex items-center gap-3 text-[11px] text-muted-foreground">
                    <span>{KIND_LABEL[d.kind] ?? d.kind}</span>
                    <span>·</span>
                    <span className="font-mono tabular-nums">{d.lines} 行</span>
                  </div>
                </div>
              ))}
            </div>
          </section>
        </div>
      )}

      {/* ------------------------------------------------ config sheet */}
      <Sheet
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
        eyebrow="TOOL"
        title={editing ? editing.displayName : ''}
        description={editing ? `${editing.moduleLabel} · ${editing.key}` : undefined}
        widthClass="max-w-xl"
        footer={
          <>
            <Button variant="ghost" size="sm" className="mr-auto" onClick={() => void resetConfig()} disabled={saving}>
              <RotateCcw className="size-3.5" />
              恢复默认
            </Button>
            <Button variant="outline" onClick={() => setEditing(null)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="tool-form" disabled={saving}>
              {saving && <Spinner className="size-3.5" />}
              保存配置
            </Button>
          </>
        }
      >
        {editing && (
          <form id="tool-form" onSubmit={saveConfig} className="space-y-5">
            <section className="space-y-3">
              <h3 className="text-xs font-medium tracking-wide text-muted-foreground uppercase">基础信息</h3>
              <Field label="显示名称" hint="仅影响界面展示，不影响工具标识">
                <Input value={displayName} onChange={(e) => setDisplayName(e.target.value)} maxLength={40} />
              </Field>
              <Field label="描述">
                <Textarea
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  className="min-h-16 text-[13px]"
                  maxLength={500}
                />
              </Field>
            </section>

            <section className="space-y-3 border-t border-border/60 pt-4">
              <div className="flex items-center justify-between gap-2">
                <h3 className="text-xs font-medium tracking-wide text-muted-foreground uppercase">执行方式</h3>
                {!editing.supportsExternal && <Badge>仅内置实现</Badge>}
              </div>
              <div className="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  disabled={!editing.supportsExternal}
                  onClick={() => setMode('builtin')}
                  className={`flex items-center gap-2 rounded-xl border px-3 py-2.5 text-left text-[13px] transition-colors disabled:opacity-50 ${
                    mode === 'builtin' ? 'border-primary/40 bg-primary/5' : 'border-border/70 hover:bg-muted/40'
                  }`}
                >
                  <Wrench className="size-4 text-muted-foreground" />
                  <span>
                    <span className="block font-medium">内置实现</span>
                    <span className="text-[11px] text-muted-foreground">随程序自带，无需依赖</span>
                  </span>
                </button>
                <button
                  type="button"
                  disabled={!editing.supportsExternal}
                  onClick={() => setMode('external')}
                  className={`flex items-center gap-2 rounded-xl border px-3 py-2.5 text-left text-[13px] transition-colors disabled:opacity-50 ${
                    mode === 'external' ? 'border-primary/40 bg-primary/5' : 'border-border/70 hover:bg-muted/40'
                  }`}
                >
                  <Terminal className="size-4 text-muted-foreground" />
                  <span>
                    <span className="block font-medium">外部程序</span>
                    <span className="text-[11px] text-muted-foreground">调用自定义二进制</span>
                  </span>
                </button>
              </div>

              {mode === 'external' && (
                <div className="space-y-3 rounded-xl border border-border/70 bg-muted/20 p-3">
                  <Field label="程序路径" hint="必须是绝对路径；保存后扫描时按此路径执行">
                    <div className="flex gap-2">
                      <Input
                        value={path}
                        onChange={(e) => { setPath(e.target.value); setPathStatus(null) }}
                        placeholder="/usr/local/bin/httpx"
                        className="font-mono text-[12px]"
                      />
                      <Button variant="outline" onClick={() => void checkPath()} disabled={checkingPath}>
                        {checkingPath ? <Spinner className="size-3.5" /> : '检测'}
                      </Button>
                    </div>
                  </Field>
                  {pathStatus && (
                    <div
                      className={`flex items-center gap-1.5 text-[11px] ${
                        pathStatus.exists && pathStatus.executable ? 'text-emerald-600' : 'text-amber-600'
                      }`}
                    >
                      {pathStatus.exists && pathStatus.executable ? (
                        <CheckCircle2 className="size-3.5" />
                      ) : (
                        <XCircle className="size-3.5" />
                      )}
                      {pathStatus.message}
                    </div>
                  )}
                  <Field
                    label="参数模板"
                    hint={editing.externalHint || '可用占位符：{targets_file}、{targets}、{参数名}'}
                  >
                    <Textarea
                      value={args}
                      onChange={(e) => setArgs(e.target.value)}
                      placeholder="-f {targets_file} -o {output}"
                      className="min-h-16 font-mono text-[12px]"
                    />
                  </Field>
                  <p className="text-[11px] leading-relaxed text-muted-foreground">
                    外部程序的标准输出会按行导入：URL、IP:端口、IP、域名会被自动识别并写入资产库。
                  </p>
                </div>
              )}
            </section>

            <section className="space-y-3 border-t border-border/60 pt-4">
              <h3 className="text-xs font-medium tracking-wide text-muted-foreground uppercase">参数</h3>
              {editing.schema.length === 0 ? (
                <InfoNote>该工具没有可配置参数。</InfoNote>
              ) : (
                editing.schema.map((p) => (
                  <ParamField
                    key={p.key}
                    param={p}
                    value={draft[p.key] ?? ''}
                    dicts={allDicts}
                    onChange={(v) => setDraft((d) => ({ ...d, [p.key]: v }))}
                  />
                ))
              )}
            </section>

            {saveError && (
              <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                {saveError}
              </div>
            )}
          </form>
        )}
      </Sheet>

      {/* ------------------------------------------------ upload dialog */}
      <Dialog
        open={uploadOpen}
        onClose={() => setUploadOpen(false)}
        title="上传字典"
        description="上传后可在工具的字典参数或模板步骤中选用；支持纯文本，每行一条。"
      >
        <form onSubmit={submitUpload} className="space-y-3.5">
          <Field label="字典名称" hint="留空则使用文件名">
            <Input value={dictName} onChange={(e) => setDictName(e.target.value)} placeholder="例如：公司子域字典" maxLength={80} />
          </Field>
          <Field label="字典类型">
            <Select value={dictKind} onChange={(e) => setDictKind(e.target.value)}>
              <option value="subdomain">子域名</option>
              <option value="dir">目录 / 路径</option>
              <option value="generic">通用</option>
            </Select>
          </Field>
          <Field label="文件" required hint="最大 8MB；空行与 # 开头的注释行会被忽略">
            <label className="flex cursor-pointer items-center gap-2 rounded-lg border border-dashed border-input bg-muted/20 px-3 py-3 text-sm hover:bg-muted/40">
              <Upload className="size-4 text-muted-foreground" />
              <span className="min-w-0 flex-1 truncate text-muted-foreground">
                {dictFile ? `${dictFile.name}（${formatBytes(dictFile.size)}）` : '点击选择字典文件…'}
              </span>
              <input
                ref={fileRef}
                type="file"
                accept=".txt,text/plain"
                className="hidden"
                onChange={(e) => setDictFile(e.target.files?.[0] ?? null)}
              />
            </label>
          </Field>
          {uploadError && (
            <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {uploadError}
            </div>
          )}
          <div className="flex justify-end gap-2 pt-1">
            <Button variant="outline" onClick={() => setUploadOpen(false)}>
              取消
            </Button>
            <Button type="submit" disabled={uploading}>
              {uploading && <Spinner className="size-3.5" />}
              上传
            </Button>
          </div>
        </form>
      </Dialog>

      <ConfirmDialog
        open={Boolean(deleteDict)}
        title={`删除字典「${deleteDict?.name ?? ''}」？`}
        description="删除后引用它的工具配置需要重新选择字典。"
        loading={deleting}
        onConfirm={() => void performDelete()}
        onCancel={() => setDeleteDict(null)}
      />
    </div>
  )
}

function ParamField({
  param,
  value,
  dicts,
  onChange,
}: {
  param: ParamDef
  value: string
  dicts: Dictionary[]
  onChange: (value: string) => void
}) {
  if (param.type === 'boolean') {
    return (
      <Field label={param.label} hint={param.help}>
        <Select value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="true">开启</option>
          <option value="false">关闭</option>
        </Select>
      </Field>
    )
  }
  if (param.type === 'dict') {
    return (
      <Field label={param.label} hint={param.help || '内置字典或上传的自定义字典'}>
        <Select value={value} onChange={(e) => onChange(e.target.value)}>
          <option value="">请选择字典</option>
          {dicts.map((d) => (
            <option key={d.id} value={d.id}>
              {d.name}
              {d.builtin ? '（内置）' : ` · ${d.lines} 行`}
            </option>
          ))}
        </Select>
      </Field>
    )
  }
  if (param.type === 'select') {
    return (
      <Field label={param.label} hint={param.help}>
        <Select value={value} onChange={(e) => onChange(e.target.value)}>
          {(param.options ?? []).map((opt) => (
            <option key={opt} value={opt}>
              {opt}
            </option>
          ))}
        </Select>
      </Field>
    )
  }
  if (param.type === 'textarea') {
    return (
      <Field label={param.label} hint={param.help}>
        <Textarea
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={param.placeholder}
          className="font-mono text-[12px]"
        />
      </Field>
    )
  }
  return (
    <Field label={param.label} hint={param.help}>
      <Input
        type={param.type === 'number' ? 'number' : 'text'}
        step={param.type === 'number' ? 'any' : undefined}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={param.placeholder}
        className={param.type === 'text' ? 'font-mono text-[12px]' : undefined}
      />
    </Field>
  )
}

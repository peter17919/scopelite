import { useCallback, useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import {
  ChevronLeft,
  ChevronRight,
  Network,
  Plus,
  RefreshCw,
  Search,
  Trash2,
  X,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, errorMessage } from '../lib/api'
import type { Asset, AssetListResponse, Overview } from '../lib/types'
import { ASSET_TYPES, assetTypeMeta } from '../lib/meta'
import { formatDateTime, timeAgo } from '../lib/utils'
import { PageHeader, Section, EmptyState } from '../components/layout'
import { AssetTypeBadge, StatusCodeBadge } from '../components/badges'
import {
  Badge,
  Button,
  Checkbox,
  ConfirmDialog,
  CopyButton,
  Dialog,
  Field,
  Input,
  Select,
  Sheet,
  Skeleton,
  Spinner,
  Tabs,
  Textarea,
  type TabItem,
} from '../components/ui'

const PAGE_SIZE = 20

function AssetLines({ asset }: { asset: Asset }) {
  const meta = assetTypeMeta(asset.type)
  const Icon = meta.icon
  return (
    <div className="flex min-w-0 items-center gap-2.5">
      <span className="flex size-8 shrink-0 items-center justify-center rounded-lg border border-border/60 bg-muted/40">
        <Icon className={`size-4 ${meta.color}`} />
      </span>
      <div className="min-w-0">
        <div className="max-w-[360px] truncate font-mono text-[12.5px] font-medium" title={asset.value}>
          {asset.value}
        </div>
        <div className="mt-0.5 max-w-[360px] truncate text-[11px] text-muted-foreground">
          {asset.title || asset.host || asset.ip || '—'}
        </div>
      </div>
    </div>
  )
}

function AssetDetailField({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="min-w-0">
      <div className="text-[11px] text-muted-foreground">{label}</div>
      <div className="mt-1 text-sm break-words">{children}</div>
    </div>
  )
}

export default function AssetListPage() {
  const [sp, setSp] = useSearchParams()
  const navigate = useNavigate()
  const type = sp.get('type') || 'all'
  const q = sp.get('q') || ''
  const project = sp.get('project') || ''
  const task = sp.get('task') || ''
  const page = Math.max(1, Number(sp.get('page') || '1') || 1)
  const detailId = sp.get('detail')

  const [search, setSearch] = useState(q)
  const [data, setData] = useState<AssetListResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [projects, setProjects] = useState<string[]>([])
  const [selected, setSelected] = useState<Set<string>>(new Set())

  const [addOpen, setAddOpen] = useState(false)
  const [addType, setAddType] = useState('domain')
  const [addValue, setAddValue] = useState('')
  const [addProject, setAddProject] = useState('')
  const [addBusy, setAddBusy] = useState(false)
  const [addError, setAddError] = useState('')

  const [detailAsset, setDetailAsset] = useState<Asset | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<{ single?: Asset } | null>(null)
  const [deleting, setDeleting] = useState(false)

  const patchParams = useCallback(
    (patch: Record<string, string | undefined>) => {
      setSp(
        (prev) => {
          const next = new URLSearchParams(prev)
          for (const [k, v] of Object.entries(patch)) {
            if (v === undefined || v === '') next.delete(k)
            else next.set(k, v)
          }
          return next
        },
        { replace: true },
      )
    },
    [setSp],
  )

  useEffect(() => {
    setSearch(q)
  }, [q])

  // Debounced search box → URL query.
  useEffect(() => {
    if (search === q) return
    const timer = window.setTimeout(() => {
      patchParams({ q: search.trim() || undefined, page: undefined })
    }, 350)
    return () => window.clearTimeout(timer)
  }, [search, q, patchParams])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const params = new URLSearchParams({ page: String(page), pageSize: String(PAGE_SIZE) })
      if (type !== 'all') params.set('type', type)
      if (q) params.set('q', q)
      if (project) params.set('project', project)
      if (task) params.set('task', task)
      const res = await api<AssetListResponse>(`/api/assets?${params.toString()}`)
      setData(res)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [type, q, project, task, page])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    setSelected(new Set())
  }, [type, q, project, task, page])

  useEffect(() => {
    api<Overview>('/api/overview')
      .then((o) => setProjects(o.projects ?? []))
      .catch(() => {})
  }, [])

  // Detail drawer data.
  useEffect(() => {
    if (!detailId) {
      setDetailAsset(null)
      return
    }
    let alive = true
    setDetailAsset(null)
    api<Asset>(`/api/assets/${detailId}`)
      .then((a) => alive && setDetailAsset(a))
      .catch((err) => {
        toast.error(errorMessage(err))
        if (alive) patchParams({ detail: undefined })
      })
    return () => {
      alive = false
    }
  }, [detailId, patchParams])

  const counts = data?.counts ?? {}
  const tabs: TabItem[] = useMemo(() => {
    const all = Object.values(counts).reduce((a, b) => a + b, 0)
    return [
      { key: 'all', label: '全部', count: data ? all : undefined },
      ...ASSET_TYPES.map((t) => ({
        key: t,
        label: assetTypeMeta(t).label,
        count: data ? (counts[t] ?? 0) : undefined,
      })),
    ]
  }, [counts, data])

  const items = data?.items ?? []
  const total = data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const hasFilters = Boolean(q || project || task)
  const allChecked = items.length > 0 && items.every((a) => selected.has(a.id))

  function toggleAll(checked: boolean) {
    setSelected((prev) => {
      const next = new Set(prev)
      for (const a of items) {
        if (checked) next.add(a.id)
        else next.delete(a.id)
      }
      return next
    })
  }

  function toggleOne(id: string, checked: boolean) {
    setSelected((prev) => {
      const next = new Set(prev)
      if (checked) next.add(id)
      else next.delete(id)
      return next
    })
  }

  function clearFilters() {
    setSearch('')
    patchParams({ q: undefined, project: undefined, task: undefined, page: undefined })
  }

  async function submitAdd(e: FormEvent) {
    e.preventDefault()
    setAddError('')
    setAddBusy(true)
    try {
      await api('/api/assets', {
        method: 'POST',
        body: { type: addType, value: addValue.trim(), project: addProject.trim() },
      })
      toast.success('资产已添加')
      setAddOpen(false)
      setAddValue('')
      setAddProject('')
      await load()
    } catch (err) {
      setAddError(errorMessage(err))
    } finally {
      setAddBusy(false)
    }
  }

  async function performDelete() {
    if (!confirmDelete) return
    setDeleting(true)
    try {
      if (confirmDelete.single) {
        await api(`/api/assets/${confirmDelete.single.id}`, { method: 'DELETE' })
        toast.success('资产已删除')
        if (detailId === confirmDelete.single.id) patchParams({ detail: undefined })
      } else {
        const ids = Array.from(selected)
        const res = await api<{ deleted: number }>('/api/assets/batch-delete', {
          method: 'POST',
          body: { ids },
        })
        toast.success(`已删除 ${res.deleted} 个资产`)
        setSelected(new Set())
      }
      setConfirmDelete(null)
      await load()
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <div>
      <PageHeader
        eyebrow="ASSET INVENTORY"
        title="资产清单"
        description="以表格方式查看全部资产，支持搜索、筛选、批量管理与手动添加。"
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => navigate('/assets')}>
              <Network className="size-3.5" />
              企业层级
            </Button>
            <Button variant="outline" size="sm" onClick={() => void load()} disabled={loading}>
              <RefreshCw className={`size-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button size="sm" onClick={() => { setAddError(''); setAddOpen(true) }}>
              <Plus className="size-4" />
              手动添加
            </Button>
          </>
        }
      />

      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <Tabs
          items={tabs}
          value={type}
          onChange={(key) => patchParams({ type: key === 'all' ? undefined : key, page: undefined })}
        />
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="搜索资产值、IP、标题…"
              className="h-8 w-[220px] pr-7 pl-8 text-[13px]"
              aria-label="搜索资产"
            />
            {search && (
              <button
                type="button"
                aria-label="清空搜索"
                onClick={() => setSearch('')}
                className="absolute top-1/2 right-2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
              >
                <X className="size-3.5" />
              </button>
            )}
          </div>
          <Select
            value={project}
            onChange={(e) => patchParams({ project: e.target.value || undefined, page: undefined })}
            className="h-8 w-[130px] text-[13px]"
            aria-label="按项目筛选"
          >
            <option value="">全部项目</option>
            {projects.map((p) => (
              <option key={p} value={p}>
                {p}
              </option>
            ))}
            {project && !projects.includes(project) && <option value={project}>{project}</option>}
          </Select>
          {task && (
            <Badge tone="primary" className="h-8 gap-1.5 px-2.5 text-xs">
              来源任务 {task.slice(0, 8)}
              <button
                type="button"
                aria-label="移除任务筛选"
                onClick={() => patchParams({ task: undefined, page: undefined })}
                className="rounded-sm hover:bg-primary/15"
              >
                <X className="size-3" />
              </button>
            </Badge>
          )}
          {hasFilters && (
            <Button variant="ghost" size="sm" onClick={clearFilters}>
              清除筛选
            </Button>
          )}
        </div>
      </div>

      <Section>
        {selected.size > 0 && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 bg-primary/5 px-4 py-2 text-xs">
            <span className="text-muted-foreground">
              已选择 <span className="font-medium text-foreground">{selected.size}</span> 项
            </span>
            <div className="flex items-center gap-2">
              <Button variant="ghost" size="sm" onClick={() => setSelected(new Set())}>
                取消选择
              </Button>
              <Button variant="danger" size="sm" onClick={() => setConfirmDelete({})}>
                <Trash2 className="size-3.5" />
                批量删除
              </Button>
            </div>
          </div>
        )}

        {loading && !data ? (
          <div className="space-y-4 p-4">
            {[0, 1, 2, 3, 4].map((i) => (
              <Skeleton key={i} className="h-10" />
            ))}
          </div>
        ) : error && !data ? (
          <EmptyState
            icon={<Network className="size-5" />}
            title="读取资产失败"
            description={error}
            action={
              <Button size="sm" variant="outline" onClick={() => void load()}>
                重试
              </Button>
            }
          />
        ) : items.length === 0 ? (
          hasFilters || type !== 'all' ? (
            <EmptyState
              icon={<Search className="size-5" />}
              title="没有匹配的资产"
              description="尝试调整搜索关键词、切换资产类型或清除筛选条件。"
              action={
                <Button size="sm" variant="outline" onClick={() => { clearFilters(); patchParams({ type: undefined }) }}>
                  清除筛选
                </Button>
              }
            />
          ) : (
            <EmptyState
              icon={<Network className="size-5" />}
              title="还没有资产"
              description="创建一次扫描任务，或手动添加一条资产开始沉淀。"
              action={
                <Button size="sm" onClick={() => setAddOpen(true)}>
                  <Plus className="size-4" />
                  手动添加
                </Button>
              }
            />
          )
        ) : (
          <>
            <div className={`overflow-x-auto transition-opacity ${loading ? 'opacity-60' : ''}`}>
              <table className="w-full min-w-[860px] text-left text-sm">
                <thead>
                  <tr className="border-b border-border/60 text-xs text-muted-foreground">
                    <th className="w-10 px-4 py-2.5">
                      <Checkbox
                        aria-label="全选当前页"
                        checked={allChecked}
                        onChange={(e) => toggleAll(e.target.checked)}
                      />
                    </th>
                    <th className="px-2 py-2.5 font-medium">资产</th>
                    <th className="px-3 py-2.5 font-medium">类型</th>
                    <th className="px-3 py-2.5 font-medium">状态 / 服务</th>
                    <th className="px-3 py-2.5 font-medium">来源</th>
                    <th className="px-3 py-2.5 font-medium">最近更新</th>
                    <th className="w-8 px-2 py-2.5" />
                  </tr>
                </thead>
                <tbody>
                  {items.map((asset) => (
                    <tr
                      key={asset.id}
                      className="cursor-pointer border-b border-border/60 transition-colors last:border-0 hover:bg-muted/40"
                      onClick={() => patchParams({ detail: asset.id })}
                    >
                      <td className="px-4 py-2.5" onClick={(e) => e.stopPropagation()}>
                        <Checkbox
                          aria-label={`选择 ${asset.value}`}
                          checked={selected.has(asset.id)}
                          onChange={(e) => toggleOne(asset.id, e.target.checked)}
                        />
                      </td>
                      <td className="px-2 py-2.5">
                        <AssetLines asset={asset} />
                      </td>
                      <td className="px-3 py-2.5">
                        <AssetTypeBadge type={asset.type} />
                      </td>
                      <td className="px-3 py-2.5">
                        {asset.type === 'url' ? (
                          <div className="flex flex-wrap items-center gap-1.5">
                            <StatusCodeBadge code={asset.statusCode} />
                            {asset.tech.slice(0, 2).map((t) => (
                              <Badge key={t}>{t}</Badge>
                            ))}
                            {asset.tech.length > 2 && <span className="text-[11px] text-muted-foreground">+{asset.tech.length - 2}</span>}
                          </div>
                        ) : asset.type === 'service' ? (
                          <div className="flex items-center gap-1.5">
                            <Badge tone="warning">{asset.service || 'unknown'}</Badge>
                            <span className="font-mono text-xs text-muted-foreground">:{asset.port}</span>
                          </div>
                        ) : asset.type === 'domain' ? (
                          <span className="font-mono text-xs text-muted-foreground">{asset.ip || '未解析'}</span>
                        ) : (
                          <span className="text-xs text-muted-foreground">—</span>
                        )}
                      </td>
                      <td className="px-3 py-2.5">
                        <div className="max-w-[140px] truncate text-xs text-muted-foreground" title={asset.taskName || asset.source}>
                          {asset.taskName || asset.source || '—'}
                        </div>
                      </td>
                      <td className="px-3 py-2.5 text-xs whitespace-nowrap text-muted-foreground">{timeAgo(asset.updatedAt)}</td>
                      <td className="px-2 py-2.5 text-muted-foreground">
                        <ChevronRight className="size-4" />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border/60 px-4 py-2.5 text-xs text-muted-foreground">
              <span>
                共 <span className="font-mono text-foreground tabular-nums">{total}</span> 条
                {data && data.pageSize > 0 ? ` · 每页 ${data.pageSize} 条` : ''}
              </span>
              <div className="flex items-center gap-1.5">
                <Button
                  variant="outline"
                  size="iconSm"
                  disabled={page <= 1}
                  onClick={() => patchParams({ page: String(page - 1) })}
                  aria-label="上一页"
                >
                  <ChevronLeft className="size-4" />
                </Button>
                <span className="px-1 font-mono text-xs tabular-nums">
                  {page} / {totalPages}
                </span>
                <Button
                  variant="outline"
                  size="iconSm"
                  disabled={page >= totalPages}
                  onClick={() => patchParams({ page: String(page + 1) })}
                  aria-label="下一页"
                >
                  <ChevronRight className="size-4" />
                </Button>
              </div>
            </div>
          </>
        )}
      </Section>

      {/* ---------------- Add asset dialog ---------------- */}
      <Dialog
        open={addOpen}
        onClose={() => setAddOpen(false)}
        title="手动添加资产"
        description="适合补充已知目标；扫描发现的资产会自动入库并合并到这里。"
      >
        <form onSubmit={submitAdd} className="space-y-3.5">
          <Field label="资产类型" required>
            <Select value={addType} onChange={(e) => setAddType(e.target.value)}>
              <option value="domain">域名</option>
              <option value="ip">IP 地址</option>
              <option value="url">Web URL</option>
            </Select>
          </Field>
          <Field
            label="资产值"
            required
            hint={
              addType === 'domain'
                ? '例如 example.com 或 admin.example.com'
                : addType === 'ip'
                  ? '例如 192.168.1.10'
                  : '例如 https://example.com/login'
            }
          >
            {addType === 'url' ? (
              <Textarea
                value={addValue}
                onChange={(e) => setAddValue(e.target.value)}
                placeholder="https://example.com/login"
                className="min-h-16 font-mono text-[12.5px]"
                required
              />
            ) : (
              <Input
                value={addValue}
                onChange={(e) => setAddValue(e.target.value)}
                placeholder={addType === 'domain' ? 'example.com' : '192.168.1.10'}
                className="font-mono text-[12.5px]"
                required
              />
            )}
          </Field>
          <Field label="项目 / 分组" hint="可选，用于在资产列表中归类筛选">
            <Input value={addProject} onChange={(e) => setAddProject(e.target.value)} placeholder="例如：生产环境" />
          </Field>
          {addError && (
            <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {addError}
            </div>
          )}
          <div className="flex justify-end gap-2 pt-1">
            <Button variant="outline" onClick={() => setAddOpen(false)}>
              取消
            </Button>
            <Button type="submit" disabled={addBusy}>
              {addBusy && <Spinner className="size-3.5" />}
              添加资产
            </Button>
          </div>
        </form>
      </Dialog>

      {/* ---------------- Asset detail sheet ---------------- */}
      <Sheet
        open={Boolean(detailId)}
        onClose={() => patchParams({ detail: undefined })}
        eyebrow={detailAsset ? assetTypeMeta(detailAsset.type).label : 'ASSET'}
        title={detailAsset ? detailAsset.value : '加载中…'}
        description={detailAsset?.title || undefined}
        widthClass="max-w-xl"
        footer={
          detailAsset ? (
            <>
              <Button
                variant="danger"
                size="sm"
                className="mr-auto"
                onClick={() => setConfirmDelete({ single: detailAsset })}
              >
                <Trash2 className="size-3.5" />
                删除资产
              </Button>
              <Button variant="outline" size="sm" onClick={() => patchParams({ detail: undefined })}>
                关闭
              </Button>
            </>
          ) : undefined
        }
      >
        {!detailAsset ? (
          <div className="flex items-center justify-center py-16">
            <Spinner className="size-5 text-muted-foreground" />
          </div>
        ) : (
          <div className="space-y-5">
            <div className="flex flex-wrap items-center gap-2">
              <AssetTypeBadge type={detailAsset.type} />
              {detailAsset.statusCode ? <StatusCodeBadge code={detailAsset.statusCode} /> : null}
              {detailAsset.project && <Badge tone="primary">{detailAsset.project}</Badge>}
              {detailAsset.tech.map((t) => (
                <Badge key={t}>{t}</Badge>
              ))}
            </div>

            <div className="rounded-xl border border-border/70 bg-muted/30 p-3">
              <div className="flex items-start justify-between gap-2">
                <code className="text-[12.5px] leading-relaxed break-all">{detailAsset.value}</code>
                <CopyButton text={detailAsset.value} />
              </div>
            </div>

            <div className="grid grid-cols-2 gap-x-4 gap-y-4 sm:grid-cols-3">
              <AssetDetailField label="主机名">{detailAsset.host || '—'}</AssetDetailField>
              <AssetDetailField label="IP">{detailAsset.ip || '—'}</AssetDetailField>
              <AssetDetailField label="端口">{detailAsset.port || '—'}</AssetDetailField>
              <AssetDetailField label="协议">{detailAsset.scheme || '—'}</AssetDetailField>
              <AssetDetailField label="服务">{detailAsset.service || '—'}</AssetDetailField>
              <AssetDetailField label="Server">{detailAsset.server || '—'}</AssetDetailField>
              <AssetDetailField label="标题">
                <span className="break-words">{detailAsset.title || '—'}</span>
              </AssetDetailField>
              <AssetDetailField label="来源工具">{detailAsset.source || '—'}</AssetDetailField>
              <AssetDetailField label="来源任务">{detailAsset.taskName || '—'}</AssetDetailField>
              <AssetDetailField label="首次发现">{formatDateTime(detailAsset.createdAt)}</AssetDetailField>
              <AssetDetailField label="最近更新">{formatDateTime(detailAsset.updatedAt)}</AssetDetailField>
            </div>

            {detailAsset.raw && Object.keys(detailAsset.raw).length > 0 && (
              <div>
                <div className="mb-1.5 text-[11px] text-muted-foreground">原始数据</div>
                <pre className="max-h-64 overflow-auto rounded-xl border border-border/70 bg-muted/40 p-3 font-mono text-[11px] leading-relaxed">
                  {JSON.stringify(detailAsset.raw, null, 2)}
                </pre>
              </div>
            )}
          </div>
        )}
      </Sheet>

      <ConfirmDialog
        open={Boolean(confirmDelete)}
        title={confirmDelete?.single ? '删除这个资产？' : `删除选中的 ${selected.size} 个资产？`}
        description="删除后无法恢复；已经结束的扫描记录仍会保留。"
        confirmLabel={deleting ? '删除中…' : '删除'}
        loading={deleting}
        onConfirm={() => void performDelete()}
        onCancel={() => setConfirmDelete(null)}
      />
    </div>
  )
}

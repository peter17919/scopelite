import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import {
  ArrowLeft,
  Building2,
  ChevronRight,
  ChevronsDownUp,
  ChevronsUpDown,
  Globe,
  ListTree,
  Pencil,
  Plus,
  Radar,
  Search,
  Trash2,
  Waypoints,
  X,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, errorMessage } from '../lib/api'
import type {
  AddRootsResponse,
  Enterprise,
  EnterpriseTreeResponse,
  HierarchyRoot,
} from '../lib/types'
import { cn } from '../lib/utils'
import {
  STAT_LABEL,
  statItems,
  aggregatePorts,
  aggregateServices,
  type AssetRef,
  type StatItem,
  type StatKind,
} from '../lib/hierarchy'
import { PageHeader, Section, EmptyState, InfoNote } from '../components/layout'
import { RootTree, RootChain } from '../components/hierarchy'
import {
  Badge,
  Button,
  ConfirmDialog,
  Dialog,
  Field,
  Input,
  Select,
  Skeleton,
  Spinner,
  Textarea,
} from '../components/ui'

function MiniStat({
  label,
  value,
  onClick,
  hint,
}: {
  label: string
  value: number
  onClick?: () => void
  hint?: string
}) {
  const body = (
    <>
      <div className="flex items-center gap-1 text-[11px] text-muted-foreground">
        {label}
        {onClick && <ChevronRight className="size-3 opacity-60" />}
      </div>
      <div className="mt-0.5 font-mono text-lg font-semibold tabular-nums">{value}</div>
    </>
  )
  if (!onClick) {
    return <div className="rounded-xl border border-border/60 bg-background/60 px-3 py-2">{body}</div>
  }
  return (
    <button
      type="button"
      onClick={onClick}
      title={hint ? `${hint}（点击查看${label}列表）` : `查看${label}列表`}
      aria-label={`查看${label}列表，共 ${value} 项`}
      className="rounded-xl border border-border/60 bg-background/60 px-3 py-2 text-left transition-colors hover:border-primary/40 hover:bg-primary/5 focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
    >
      {body}
    </button>
  )
}

function RootCountChip({ label, value, onClick }: { label: string; value: number; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      title={`查看${label}列表`}
      aria-label={`查看${label}列表，共 ${value} 项`}
      className="rounded px-1 py-0.5 font-mono text-[11px] text-muted-foreground tabular-nums transition-colors hover:bg-primary/10 hover:text-primary focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
    >
      {value} {label}
    </button>
  )
}

function RefChip({
  refItem,
  kindLabel,
  onOpenItem,
}: {
  refItem: AssetRef
  kindLabel: string
  onOpenItem: (item: StatItem) => void
}) {
  if (!refItem.assetId && !refItem.rootDomain) {
    return (
      <span className="rounded-md bg-muted/50 px-1.5 py-0.5 font-mono text-[11px] break-all text-muted-foreground">
        {refItem.value}
      </span>
    )
  }
  return (
    <button
      type="button"
      title={`查看${kindLabel} ${refItem.value}`}
      onClick={() =>
        onOpenItem({
          key: `agg-ref:${kindLabel}:${refItem.value}`,
          title: refItem.value,
          assetId: refItem.assetId,
          rootDomain: refItem.rootDomain,
        })
      }
      className="max-w-full rounded-md border border-border/60 bg-background px-1.5 py-0.5 font-mono text-[11px] break-all text-foreground transition-colors hover:border-primary/40 hover:text-primary focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
    >
      {refItem.value}
    </button>
  )
}

function RefRow({
  label,
  refs,
  kindLabel,
  onOpenItem,
}: {
  label: string
  refs: AssetRef[]
  kindLabel: string
  onOpenItem: (item: StatItem) => void
}) {
  if (refs.length === 0) return null
  return (
    <div className="flex items-start gap-2">
      <span className="mt-0.5 w-7 shrink-0 text-[11px] text-muted-foreground">{label}</span>
      <div className="flex min-w-0 flex-1 flex-wrap gap-1">
        {refs.map((refItem) => (
          <RefChip key={refItem.value} refItem={refItem} kindLabel={kindLabel} onOpenItem={onOpenItem} />
        ))}
      </div>
    </div>
  )
}

function StatItemsDialog({
  open,
  kind,
  roots,
  scopeLabel,
  onClose,
  onOpenItem,
}: {
  open: boolean
  kind: StatKind | null
  roots: HierarchyRoot[]
  scopeLabel?: string
  onClose: () => void
  onOpenItem: (item: StatItem) => void
}) {
  const [term, setTerm] = useState('')
  useEffect(() => {
    if (open) setTerm('')
  }, [open, kind])

  const items = useMemo(() => (kind ? statItems(roots, kind) : []), [kind, roots])
  const portBuckets = useMemo(() => (kind === 'ports' ? aggregatePorts(roots) : []), [kind, roots])
  const serviceBuckets = useMemo(() => (kind === 'services' ? aggregateServices(roots) : []), [kind, roots])

  const q = term.trim().toLowerCase()
  const filtered = useMemo(() => {
    if (!q) return items
    return items.filter(
      (item) =>
        item.title.toLowerCase().includes(q) ||
        (item.subtitle ?? '').toLowerCase().includes(q) ||
        (item.badge ?? '').toLowerCase().includes(q),
    )
  }, [items, q])
  const filteredPorts = useMemo(() => {
    if (!q) return portBuckets
    return portBuckets.filter(
      (b) =>
        `${b.port}/${b.protocol}`.includes(q) ||
        b.services.some((s) => s.toLowerCase().includes(q)) ||
        b.domains.some((d) => d.value.toLowerCase().includes(q)) ||
        b.ips.some((i) => i.value.toLowerCase().includes(q)),
    )
  }, [portBuckets, q])
  const filteredServices = useMemo(() => {
    if (!q) return serviceBuckets
    return serviceBuckets.filter(
      (b) =>
        b.name.toLowerCase().includes(q) ||
        b.ports.some((p) => `${p.port}/${p.protocol}`.includes(q)) ||
        b.domains.some((d) => d.value.toLowerCase().includes(q)) ||
        b.ips.some((i) => i.value.toLowerCase().includes(q)),
    )
  }, [serviceBuckets, q])

  const label = kind ? STAT_LABEL[kind] : ''
  const isPort = kind === 'ports'
  const isService = kind === 'services'
  const grouped = isPort || isService
  const groupCount = isPort ? portBuckets.length : serviceBuckets.length

  const description = grouped
    ? `${scopeLabel ? scopeLabel + ' · ' : ''}共 ${items.length} 条 ${
        isPort ? 'IP:端口' : 'IP:端口·服务'
      }记录，按${isPort ? '端口号' : '服务'}聚合为 ${groupCount} 组`
    : scopeLabel
      ? `${scopeLabel} · 共 ${items.length} 项，点击任意一项查看详情`
      : `共 ${items.length} 项，点击任意一项查看详情`

  const emptyBlock = (
    <div className="rounded-xl border border-dashed border-border/70 px-4 py-10 text-center text-xs text-muted-foreground">
      {items.length === 0 ? `该范围内还没有${label}` : '没有匹配的条目'}
    </div>
  )

  return (
    <Dialog
      open={open}
      onClose={onClose}
      size="lg"
      title={isPort ? '端口聚合' : isService ? '服务聚合' : `${label}列表`}
      description={description}
    >
      <div className="space-y-3">
        <div className="relative">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            autoFocus
            value={term}
            onChange={(e) => setTerm(e.target.value)}
            placeholder={
              isPort
                ? '筛选端口、服务、域名或 IP'
                : isService
                  ? '筛选服务、端口、域名或 IP'
                  : `在 ${items.length} 个${label}中筛选`
            }
            aria-label={`筛选${label}`}
            className="h-9 pr-8 pl-8 text-[13px]"
          />
          {term && (
            <button
              type="button"
              aria-label="清空筛选"
              onClick={() => setTerm('')}
              className="absolute top-1/2 right-2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          )}
        </div>

        {isPort ? (
          filteredPorts.length === 0 ? (
            emptyBlock
          ) : (
            <div className="max-h-[58vh] space-y-2 overflow-y-auto">
              {filteredPorts.map((b) => (
                <div key={b.port} className="rounded-xl border border-border/70 bg-card">
                  <div className="flex flex-wrap items-center gap-2 border-b border-border/60 bg-muted/20 px-3 py-2">
                    <Badge tone="warning" className="font-mono text-[12px]">
                      {b.port}/{b.protocol}
                    </Badge>
                    {b.services.map((sv) => (
                      <Badge key={sv} tone="primary">
                        {sv}
                      </Badge>
                    ))}
                    <span className="ml-auto text-[11px] text-muted-foreground tabular-nums">
                      {b.domains.length} 域名 · {b.ips.length} IP
                      {b.urlCount > 0 ? ` · ${b.urlCount} URL` : ''}
                    </span>
                  </div>
                  <div className="space-y-2 px-3 py-2.5">
                    <RefRow label="域名" refs={b.domains} kindLabel="域名" onOpenItem={onOpenItem} />
                    <RefRow label="IP" refs={b.ips} kindLabel="IP" onOpenItem={onOpenItem} />
                  </div>
                </div>
              ))}
            </div>
          )
        ) : isService ? (
          filteredServices.length === 0 ? (
            emptyBlock
          ) : (
            <div className="max-h-[58vh] space-y-2 overflow-y-auto">
              {filteredServices.map((b) => (
                <div key={b.name} className="rounded-xl border border-border/70 bg-card">
                  <div className="flex flex-wrap items-center gap-2 border-b border-border/60 bg-muted/20 px-3 py-2">
                    <Badge tone="primary" className="font-mono text-[12px]">
                      {b.name}
                    </Badge>
                    <span className="flex flex-wrap items-center gap-1">
                      {b.ports.map((p) => (
                        <span
                          key={p.port}
                          className="rounded bg-amber-500/12 px-1.5 py-0.5 font-mono text-[10.5px] text-amber-700 dark:text-amber-400"
                        >
                          {p.port}/{p.protocol}
                        </span>
                      ))}
                    </span>
                    <span className="ml-auto text-[11px] text-muted-foreground tabular-nums">
                      {b.domains.length} 域名 · {b.ips.length} IP
                      {b.urlCount > 0 ? ` · ${b.urlCount} URL` : ''}
                    </span>
                  </div>
                  <div className="space-y-2 px-3 py-2.5">
                    <RefRow label="域名" refs={b.domains} kindLabel="域名" onOpenItem={onOpenItem} />
                    <RefRow label="IP" refs={b.ips} kindLabel="IP" onOpenItem={onOpenItem} />
                  </div>
                </div>
              ))}
            </div>
          )
        ) : filtered.length === 0 ? (
          emptyBlock
        ) : (
          <div className="max-h-[58vh] divide-y divide-border/60 overflow-y-auto rounded-xl border border-border/70">
            {filtered.map((item) => (
              <button
                key={item.key}
                type="button"
                onClick={() => onOpenItem(item)}
                className="flex w-full items-center gap-3 px-3.5 py-2.5 text-left transition-colors hover:bg-muted/40"
              >
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-mono text-[12.5px] font-medium" title={item.title}>
                    {item.title}
                  </span>
                  {item.subtitle && (
                    <span className="mt-0.5 block truncate text-[11px] text-muted-foreground" title={item.subtitle}>
                      {item.subtitle}
                    </span>
                  )}
                </span>
                {item.badge && <Badge className="shrink-0">{item.badge}</Badge>}
                <ChevronRight className="size-4 shrink-0 text-muted-foreground" />
              </button>
            ))}
          </div>
        )}
      </div>
    </Dialog>
  )
}

function AddRootsDialog({
  open,
  enterprises,
  defaultEnterpriseId,
  initialDomain,
  onClose,
  onDone,
}: {
  open: boolean
  enterprises: Enterprise[]
  defaultEnterpriseId?: string
  initialDomain?: string
  onClose: () => void
  onDone: (enterpriseId: string) => void
}) {
  const [entId, setEntId] = useState('')
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [results, setResults] = useState<{ domain: string; message: string }[]>([])

  useEffect(() => {
    if (!open) return
    const preferred =
      defaultEnterpriseId && enterprises.some((e) => e.id === defaultEnterpriseId)
        ? defaultEnterpriseId
        : (enterprises[0]?.id ?? '')
    setEntId(preferred)
    setText(initialDomain ?? '')
    setError('')
    setResults([])
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, defaultEnterpriseId, initialDomain])

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError('')
    setResults([])
    if (!entId) {
      setError('请先创建并选择一个企业')
      return
    }
    const domains = text
      .split(/[\n,;]/)
      .map((s) => s.trim())
      .filter(Boolean)
    if (domains.length === 0) {
      setError('请输入至少一个根域名，每行一个')
      return
    }
    setBusy(true)
    try {
      const res = await api<AddRootsResponse>(`/api/enterprises/${entId}/roots`, {
        method: 'POST',
        body: { domains },
      })
      if (res.added.length > 0) toast.success(`已添加 ${res.added.length} 个根域名`)
      if (res.existing.length > 0) toast.message(`${res.existing.length} 个根域名已存在`)
      if (res.added.length > 0 || res.existing.length > 0) onDone(entId)
      if (res.errors.length > 0) {
        setResults(res.errors)
      } else {
        onClose()
      }
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="添加根域名"
      description="根域名加入企业后，其子域名与关联的 IP、端口、服务会自动归并；之后扫描到的新资产也会持续归入。"
    >
      <form onSubmit={submit} className="space-y-3.5">
        <Field label="所属企业" required>
          <Select value={entId} onChange={(e) => setEntId(e.target.value)} disabled={enterprises.length === 0}>
            {enterprises.length === 0 && <option value="">暂无企业</option>}
            {enterprises.map((ent) => (
              <option key={ent.id} value={ent.id}>
                {ent.name}
              </option>
            ))}
          </Select>
        </Field>
        {enterprises.length === 0 && <InfoNote>还没有企业，请先返回「企业层级」新建一个企业。</InfoNote>}
        <Field
          label="根域名"
          required
          hint="每行一个，支持 example.com、*.example.com 或 https://example.com 写法；一次最多 200 个。"
        >
          <Textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={'example.com\nexample.org'}
            className="min-h-24 font-mono text-[12.5px]"
          />
        </Field>

        {results.length > 0 && (
          <div role="alert" className="space-y-1 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-800 dark:text-amber-300">
            {results.map((item) => (
              <div key={`${item.domain}-${item.message}`}>
                <span className="font-mono">{item.domain || '—'}</span>：{item.message}
              </div>
            ))}
          </div>
        )}
        {error && (
          <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
            {error}
          </div>
        )}

        <div className="flex justify-end gap-2 pt-1">
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button type="submit" disabled={busy || enterprises.length === 0}>
            {busy && <Spinner className="size-3.5" />}
            添加根域名
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

export default function EnterpriseAssetsPage() {
  const [sp, setSp] = useSearchParams()
  const navigate = useNavigate()
  const rootParam = (sp.get('root') || '').trim()
  const selectedParam = sp.get('enterprise') || ''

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

  const [enterprises, setEnterprises] = useState<Enterprise[]>([])
  const [entsLoading, setEntsLoading] = useState(true)
  const [entsError, setEntsError] = useState('')
  const [tree, setTree] = useState<EnterpriseTreeResponse | null>(null)
  const [treeLoading, setTreeLoading] = useState(false)
  const [treeError, setTreeError] = useState('')
  const [treeTick, setTreeTick] = useState(0)
  const [chain, setChain] = useState<HierarchyRoot | null>(null)
  const [chainLoading, setChainLoading] = useState(false)
  const [chainError, setChainError] = useState('')
  const [chainTick, setChainTick] = useState(0)
  const [chainInput, setChainInput] = useState('')

  // enterprise form dialog
  const [entDialogOpen, setEntDialogOpen] = useState(false)
  const [editingEnt, setEditingEnt] = useState<Enterprise | null>(null)
  const [entName, setEntName] = useState('')
  const [entDesc, setEntDesc] = useState('')
  const [entSaving, setEntSaving] = useState(false)
  const [entError, setEntError] = useState('')

  // Stat tiles open a filterable list of the matching resources.
  const [statView, setStatView] = useState<{
    kind: StatKind
    roots: HierarchyRoot[]
    scopeLabel?: string
  } | null>(null)
  // Roots whose subdomain rows are shown. Empty by default, so every root card
  // starts collapsed and only displays the root domain itself.
  const [expandedRoots, setExpandedRoots] = useState<Record<string, boolean>>({})

  const [rootsDialog, setRootsDialog] = useState<{ enterpriseId?: string; initialDomain?: string } | null>(null)
  const [deleteEnt, setDeleteEnt] = useState<Enterprise | null>(null)
  const [deleteRoot, setDeleteRoot] = useState<{ enterpriseId: string; rootId: string; rootDomain: string } | null>(null)
  const [deleting, setDeleting] = useState(false)

  function openStat(kind: StatKind, roots: HierarchyRoot[], scopeLabel?: string) {
    setStatView({ kind, roots, scopeLabel })
  }

  function openStatItem(item: StatItem) {
    setStatView(null)
    if (item.isURL && item.assetId) {
      navigate(`/assets?view=flat&detail=${item.assetId}`)
      return
    }
    if (item.assetId && item.rootDomain) {
      // Prefer the asset detail sheet; the chain view is one click away there.
      navigate(`/assets?view=flat&detail=${item.assetId}`)
      return
    }
    if (item.rootDomain) {
      patchParams({ root: item.rootDomain })
    }
  }

  function setSubdomainsHidden(rootDomains: string[], hidden: boolean) {
    setExpandedRoots((prev) => {
      const next = { ...prev }
      for (const domain of rootDomains) {
        if (hidden) delete next[domain]
        else next[domain] = true
      }
      return next
    })
  }

  const loadEnterprises = useCallback(async (silent = false) => {
    if (!silent) setEntsLoading(true)
    try {
      const res = await api<{ items: Enterprise[] }>('/api/enterprises')
      setEnterprises(res.items ?? [])
      setEntsError('')
    } catch (err) {
      setEntsError(errorMessage(err))
    } finally {
      setEntsLoading(false)
    }
  }, [])

  useEffect(() => {
    void loadEnterprises()
  }, [loadEnterprises])

  const effectiveId = useMemo(() => {
    if (selectedParam && enterprises.some((e) => e.id === selectedParam)) return selectedParam
    return enterprises[0]?.id ?? ''
  }, [selectedParam, enterprises])

  useEffect(() => {
    if (rootParam || !effectiveId) {
      if (!rootParam) setTree(null)
      setTreeLoading(false)
      return
    }
    let alive = true
    setTreeLoading(true)
    api<EnterpriseTreeResponse>(`/api/enterprises/${effectiveId}/tree`)
      .then((res) => {
        if (!alive) return
        setTree(res)
        setTreeError('')
      })
      .catch((err) => {
        if (alive) setTreeError(errorMessage(err))
      })
      .finally(() => {
        if (alive) setTreeLoading(false)
      })
    return () => {
      alive = false
    }
  }, [effectiveId, rootParam, treeTick])

  useEffect(() => {
    if (!rootParam) {
      setChain(null)
      setChainError('')
      setChainLoading(false)
      return
    }
    let alive = true
    setChainLoading(true)
    api<HierarchyRoot>(`/api/hierarchy/root?domain=${encodeURIComponent(rootParam)}`)
      .then((res) => {
        if (!alive) return
        setChain(res)
        setChainError('')
      })
      .catch((err) => {
        if (!alive) return
        setChain(null)
        setChainError(errorMessage(err))
      })
      .finally(() => {
        if (alive) setChainLoading(false)
      })
    return () => {
      alive = false
    }
  }, [rootParam, chainTick])

  const currentTree = tree && tree.enterprise.id === effectiveId ? tree : null

  function refreshAfterChange() {
    void loadEnterprises(true)
    setTreeTick((t) => t + 1)
    setChainTick((t) => t + 1)
  }

  function openCreateEnt() {
    setEditingEnt(null)
    setEntName('')
    setEntDesc('')
    setEntError('')
    setEntDialogOpen(true)
  }

  function openEditEnt(ent: Enterprise) {
    setEditingEnt(ent)
    setEntName(ent.name)
    setEntDesc(ent.description)
    setEntError('')
    setEntDialogOpen(true)
  }

  async function submitEnterprise(e: FormEvent) {
    e.preventDefault()
    setEntError('')
    const name = entName.trim()
    if (!name) {
      setEntError('请输入企业名称')
      return
    }
    setEntSaving(true)
    try {
      if (editingEnt) {
        await api(`/api/enterprises/${editingEnt.id}`, {
          method: 'PUT',
          body: { name, description: entDesc.trim() },
        })
        toast.success('企业已更新')
        setEntDialogOpen(false)
        refreshAfterChange()
      } else {
        const created = await api<Enterprise>('/api/enterprises', {
          method: 'POST',
          body: { name, description: entDesc.trim() },
        })
        toast.success('企业已创建，现在可以添加根域名了')
        setEntDialogOpen(false)
        await loadEnterprises(true)
        patchParams({ enterprise: created.id, root: undefined })
        setTreeTick((t) => t + 1)
      }
    } catch (err) {
      setEntError(errorMessage(err))
    } finally {
      setEntSaving(false)
    }
  }

  async function confirmDeleteEnterprise() {
    if (!deleteEnt) return
    setDeleting(true)
    try {
      await api(`/api/enterprises/${deleteEnt.id}`, { method: 'DELETE' })
      toast.success('企业已删除')
      const wasSelected = selectedParam === deleteEnt.id || effectiveId === deleteEnt.id
      setDeleteEnt(null)
      await loadEnterprises(true)
      if (wasSelected) patchParams({ enterprise: undefined })
      setTreeTick((t) => t + 1)
      setChainTick((t) => t + 1)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  async function confirmDeleteRoot() {
    if (!deleteRoot) return
    setDeleting(true)
    try {
      await api(`/api/enterprises/${deleteRoot.enterpriseId}/roots/${deleteRoot.rootId}`, { method: 'DELETE' })
      toast.success(`已移除根域名 ${deleteRoot.rootDomain}`)
      setDeleteRoot(null)
      refreshAfterChange()
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  function submitChainSearch(e: FormEvent) {
    e.preventDefault()
    const d = chainInput.trim()
    if (!d) {
      toast.error('请输入根域名')
      return
    }
    patchParams({ root: d })
    setChainInput('')
  }

  // ------------------------------------------------------------------ chain view
  const chainView = (
    <div>
      <PageHeader
        eyebrow="ROOT DOMAIN CHAIN"
        title={<span className="font-mono break-all">{rootParam}</span>}
        description="根域名链路：把子域名 → IP → 端口 → 服务 → URL 串起来查看。"
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => navigate('/assets?view=flat')}>
              <ListTree className="size-3.5" />
              资产清单
            </Button>
            <Button variant="outline" size="sm" onClick={() => patchParams({ root: undefined })}>
              <ArrowLeft className="size-3.5" />
              返回企业层级
            </Button>
          </>
        }
      />

      {chainLoading && !chain ? (
        <div className="space-y-3">
          <Skeleton className="h-36 rounded-2xl" />
          <Skeleton className="h-56 rounded-2xl" />
        </div>
      ) : chainError && !chain ? (
        <Section>
          <EmptyState
            icon={<Waypoints className="size-5" />}
            title="读取根域名链路失败"
            description={chainError}
            action={
              <Button size="sm" variant="outline" onClick={() => setChainTick((t) => t + 1)}>
                重试
              </Button>
            }
          />
        </Section>
      ) : chain ? (
        <>
          <div className="rounded-2xl border border-border/70 bg-card p-5">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="flex size-9 shrink-0 items-center justify-center rounded-xl border border-border/60 bg-muted/40">
                    <Globe className="size-4 text-muted-foreground" />
                  </span>
                  <h2 className="font-mono text-lg font-semibold break-all">{chain.rootDomain}</h2>
                  {chain.registered ? (
                    <Badge tone="primary">已归属企业</Badge>
                  ) : (
                    <Badge tone="warning">未归属企业</Badge>
                  )}
                </div>
                <div className="mt-2 text-xs text-muted-foreground">
                  {chain.registered && chain.enterpriseId ? (
                    <>
                      属于{' '}
                      <button
                        type="button"
                        className="font-medium text-primary hover:underline"
                        onClick={() =>
                          patchParams({ root: undefined, enterprise: chain.enterpriseId })
                        }
                      >
                        {chain.enterpriseName}
                      </button>
                      ，点击查看企业层级
                    </>
                  ) : (
                    '把根域名加入企业后，可以按企业集中查看其子域名与关联资产。'
                  )}
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                {!chain.registered && (
                  <Button
                    size="sm"
                    onClick={() =>
                      setRootsDialog({
                        enterpriseId: selectedParam || undefined,
                        initialDomain: chain.rootDomain,
                      })
                    }
                  >
                    <Plus className="size-4" />
                    加入企业
                  </Button>
                )}
                {chain.registered && chain.rootId && chain.enterpriseId && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      setDeleteRoot({
                        enterpriseId: chain.enterpriseId!,
                        rootId: chain.rootId!,
                        rootDomain: chain.rootDomain,
                      })
                    }
                  >
                    <Trash2 className="size-3.5" />
                    移除根域名
                  </Button>
                )}
              </div>
            </div>

            <div className="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-5">
              <MiniStat
                label="子域名"
                value={chain.counts.subdomains}
                onClick={() => openStat('subdomains', [chain], chain.rootDomain)}
              />
              <MiniStat label="IP" value={chain.counts.ips} onClick={() => openStat('ips', [chain], chain.rootDomain)} />
              <MiniStat label="端口" value={chain.counts.ports} onClick={() => openStat('ports', [chain], chain.rootDomain)} />
              <MiniStat
                label="服务"
                value={chain.counts.services}
                onClick={() => openStat('services', [chain], chain.rootDomain)}
              />
              <MiniStat label="URL" value={chain.counts.urls} onClick={() => openStat('urls', [chain], chain.rootDomain)} />
            </div>
          </div>

          {chain.subdomains.some((s) => s.ips.length > 0) ? (
            <Section
              className="mt-4"
              title="串式链路"
              description="子域名 → IP → 端口 → 服务 → URL"
              actions={
                <span className="text-[11px] text-muted-foreground">
                  {chain.counts.ports} 端口 · {chain.counts.services} 服务 · {chain.counts.urls} URL
                </span>
              }
            >
              <div className="p-4 sm:p-5">
                <RootChain root={chain} />
              </div>
            </Section>
          ) : (
            <Section className="mt-4">
              <EmptyState
                icon={<Waypoints className="size-5" />}
                title="还没有可串联的资产"
                description="该根域名暂时没有解析到 IP 的子域名。运行包含 DNS 解析 / 子域名爆破 / 端口扫描的模板后，这里会自动把子域名、IP、端口与服务串起来。"
              />
            </Section>
          )}
        </>
      ) : null}
    </div>
  )

  // ------------------------------------------------------------------ hierarchy view
  const hierarchyView = (
    <div>
      <PageHeader
        eyebrow="ASSET HIERARCHY"
        title="企业资产"
        description="按 企业 → 根域名 → 子域名 → IP → 端口 → 服务 的层级组织资产；把根域名加入企业后，其子域名与关联的 IP、端口、服务会自动归并。"
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => navigate('/assets?view=flat')}>
              <ListTree className="size-3.5" />
              资产清单
            </Button>
            <Button size="sm" onClick={openCreateEnt}>
              <Plus className="size-4" />
              新建企业
            </Button>
          </>
        }
      />

      <form
        onSubmit={submitChainSearch}
        className="mb-4 flex flex-col gap-3 rounded-2xl border border-border/70 bg-card p-4 sm:flex-row sm:items-center"
      >
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
            <Waypoints className="size-4" />
          </span>
          <div className="min-w-0">
            <div className="text-sm font-medium">根域名链路</div>
            <div className="text-[11px] text-muted-foreground">
              输入根域名，用「串式」视图查看它的子域名 → IP → 端口 → 服务
            </div>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <Input
            value={chainInput}
            onChange={(e) => setChainInput(e.target.value)}
            placeholder="例如 example.com"
            aria-label="根域名链路查询"
            className="w-full font-mono text-[12.5px] sm:w-[220px]"
          />
          <Button type="submit" variant="outline">
            查看链路
          </Button>
        </div>
      </form>

      <div className="grid gap-4 lg:grid-cols-[270px_minmax(0,1fr)]">
        {/* enterprise list */}
        <div className="self-start rounded-2xl border border-border/70 bg-card p-3 lg:sticky lg:top-2">
          <div className="flex items-center justify-between px-1.5 pb-2">
            <div className="flex items-center gap-2">
              <Building2 className="size-4 text-muted-foreground" />
              <span className="text-sm font-medium">企业</span>
              <span className="font-mono text-[11px] text-muted-foreground">{enterprises.length}</span>
            </div>
            <Button
              variant="ghost"
              size="iconSm"
              title="新建企业"
              aria-label="新建企业"
              onClick={openCreateEnt}
            >
              <Plus className="size-4" />
            </Button>
          </div>

          {entsLoading ? (
            <div className="space-y-2 px-1">
              <Skeleton className="h-14" />
              <Skeleton className="h-14" />
            </div>
          ) : entsError ? (
            <div className="px-1.5 py-2 text-xs text-destructive">
              {entsError}{' '}
              <button type="button" className="underline" onClick={() => void loadEnterprises()}>
                重试
              </button>
            </div>
          ) : enterprises.length === 0 ? (
            <div className="px-1.5 py-3 text-xs leading-relaxed text-muted-foreground">
              还没有企业。
              <button type="button" className="ml-1 text-primary hover:underline" onClick={openCreateEnt}>
                创建一个
              </button>
            </div>
          ) : (
            <div className="space-y-1">
              {enterprises.map((ent) => {
                const activeEnt = ent.id === effectiveId
                return (
                  <button
                    key={ent.id}
                    type="button"
                    onClick={() => patchParams({ enterprise: ent.id })}
                    className={cn(
                      'block w-full rounded-xl border px-3 py-2.5 text-left transition-colors',
                      activeEnt
                        ? 'border-primary/30 bg-primary/5 shadow-sm'
                        : 'border-transparent hover:bg-muted/50',
                    )}
                  >
                    <div className="flex items-center gap-2">
                      <span className="truncate text-sm font-medium">{ent.name}</span>
                      <span className="ml-auto shrink-0 font-mono text-[10px] text-muted-foreground">
                        {ent.roots.length} 根域名
                      </span>
                    </div>
                    <div className="mt-1 truncate text-[11px] text-muted-foreground">
                      {ent.description || '暂无描述'}
                    </div>
                    <div className="mt-1.5 text-[11px] text-muted-foreground">
                      {ent.counts.subdomains} 子域名 · {ent.counts.ips} IP · {ent.counts.ports} 端口 ·{' '}
                      {ent.counts.services} 服务
                    </div>
                  </button>
                )
              })}
            </div>
          )}
        </div>

        {/* hierarchy detail */}
        <div className="min-w-0">
          {treeError && !currentTree ? (
            <Section>
              <EmptyState
                icon={<Building2 className="size-5" />}
                title="读取企业资产树失败"
                description={treeError}
                action={
                  <Button size="sm" variant="outline" onClick={() => setTreeTick((t) => t + 1)}>
                    重试
                  </Button>
                }
              />
            </Section>
          ) : !effectiveId ? (
            <Section>
              <EmptyState
                icon={<Building2 className="size-5" />}
                title="先创建一个企业"
                description="企业用于归拢根域名，以及其下自动关联的子域名、IP、端口与服务。"
                action={
                  <Button size="sm" onClick={openCreateEnt}>
                    <Plus className="size-4" />
                    新建企业
                  </Button>
                }
              />
            </Section>
          ) : treeLoading && !currentTree ? (
            <div className="space-y-3">
              <Skeleton className="h-40 rounded-2xl" />
              <Skeleton className="h-56 rounded-2xl" />
            </div>
          ) : !currentTree ? (
            <Section>
              <EmptyState
                icon={<Building2 className="size-5" />}
                title="企业资产加载中"
                description="请稍候，或切换到其他企业。"
              />
            </Section>
          ) : (
            <>
              <div className="rounded-2xl border border-border/70 bg-card p-5">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="text-[10px] font-medium tracking-[0.22em] text-muted-foreground/80 uppercase">
                      ENTERPRISE
                    </div>
                    <h2 className="mt-1.5 text-xl font-semibold tracking-tight break-words">
                      {currentTree.enterprise.name}
                    </h2>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {currentTree.enterprise.description || '暂无描述'}
                    </p>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Button
                      size="sm"
                      onClick={() => setRootsDialog({ enterpriseId: currentTree.enterprise.id })}
                    >
                      <Plus className="size-4" />
                      添加根域名
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        navigate(`/tasks?new=1&enterprise=${encodeURIComponent(currentTree.enterprise.id)}`)
                      }
                    >
                      <Radar className="size-3.5" />
                      扫描企业根域名
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => openEditEnt(currentTree.enterprise)}
                    >
                      <Pencil className="size-3.5" />
                      编辑
                    </Button>
                    <Button
                      variant="ghost"
                      size="iconSm"
                      title="删除企业"
                      aria-label="删除企业"
                      onClick={() => setDeleteEnt(currentTree.enterprise)}
                    >
                      <Trash2 className="size-3.5" />
                    </Button>
                  </div>
                </div>

                <div className="mt-4 grid grid-cols-3 gap-2 sm:grid-cols-6">
                  <MiniStat
                    label="根域名"
                    value={currentTree.enterprise.roots.length}
                    onClick={() => openStat('roots', currentTree.roots, currentTree.enterprise.name)}
                  />
                  <MiniStat
                    label="子域名"
                    value={currentTree.enterprise.counts.subdomains}
                    onClick={() => openStat('subdomains', currentTree.roots, currentTree.enterprise.name)}
                  />
                  <MiniStat
                    label="IP"
                    value={currentTree.enterprise.counts.ips}
                    onClick={() => openStat('ips', currentTree.roots, currentTree.enterprise.name)}
                  />
                  <MiniStat
                    label="端口"
                    value={currentTree.enterprise.counts.ports}
                    onClick={() => openStat('ports', currentTree.roots, currentTree.enterprise.name)}
                  />
                  <MiniStat
                    label="服务"
                    value={currentTree.enterprise.counts.services}
                    onClick={() => openStat('services', currentTree.roots, currentTree.enterprise.name)}
                  />
                  <MiniStat
                    label="URL"
                    value={currentTree.enterprise.counts.urls}
                    onClick={() => openStat('urls', currentTree.roots, currentTree.enterprise.name)}
                  />
                </div>
              </div>

              <div className="mt-4 space-y-3">
                {currentTree.roots.length > 0 && (
                  <div className="flex flex-wrap items-center gap-2 px-0.5">
                    <span className="text-xs font-medium text-muted-foreground">
                      根域名 <span className="font-mono">{currentTree.roots.length}</span>
                    </span>
                    <div className="ml-auto flex items-center gap-1">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setSubdomainsHidden(currentTree.roots.map((r) => r.rootDomain), false)}
                      >
                        <ChevronsUpDown className="size-3.5" />
                        展开全部子域名
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setSubdomainsHidden(currentTree.roots.map((r) => r.rootDomain), true)}
                      >
                        <ChevronsDownUp className="size-3.5" />
                        收起全部子域名
                      </Button>
                    </div>
                  </div>
                )}
                {currentTree.roots.length === 0 ? (
                  <Section>
                    <EmptyState
                      icon={<Globe className="size-5" />}
                      title="还没有根域名"
                      description="把根域名加入企业后，其子域名、解析 IP、端口与服务会自动归并到这里；先扫描再加根域名同样适用。"
                      action={
                        <Button
                          size="sm"
                          onClick={() => setRootsDialog({ enterpriseId: currentTree.enterprise.id })}
                        >
                          <Plus className="size-4" />
                          添加根域名
                        </Button>
                      }
                    />
                  </Section>
                ) : (
                  currentTree.roots.map((root) => (
                    <section
                      key={root.rootId || root.rootDomain}
                      className="overflow-hidden rounded-2xl border border-border/70 bg-card"
                    >
                      <header className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-border/60 bg-muted/20 px-4 py-3">
                        <span className="flex size-8 shrink-0 items-center justify-center rounded-lg border border-border/60 bg-card">
                          <Globe className="size-4 text-muted-foreground" />
                        </span>
                        <div className="min-w-0">
                          <button
                            type="button"
                            onClick={() => patchParams({ root: root.rootDomain })}
                            title="查看根域名链路"
                            className="block max-w-full truncate font-mono text-sm font-semibold hover:text-primary"
                          >
                            {root.rootDomain}
                          </button>
                          <div className="mt-1 flex flex-wrap items-center gap-x-1 gap-y-1 text-[11px] text-muted-foreground">
                            <RootCountChip
                              label="子域名"
                              value={root.counts.subdomains}
                              onClick={() => openStat('subdomains', [root], root.rootDomain)}
                            />
                            <span className="text-muted-foreground/40">·</span>
                            <RootCountChip
                              label="IP"
                              value={root.counts.ips}
                              onClick={() => openStat('ips', [root], root.rootDomain)}
                            />
                            <span className="text-muted-foreground/40">·</span>
                            <RootCountChip
                              label="端口"
                              value={root.counts.ports}
                              onClick={() => openStat('ports', [root], root.rootDomain)}
                            />
                            <span className="text-muted-foreground/40">·</span>
                            <RootCountChip
                              label="服务"
                              value={root.counts.services}
                              onClick={() => openStat('services', [root], root.rootDomain)}
                            />
                            <span className="text-muted-foreground/40">·</span>
                            <RootCountChip
                              label="URL"
                              value={root.counts.urls}
                              onClick={() => openStat('urls', [root], root.rootDomain)}
                            />
                          </div>
                        </div>
                        <div className="ml-auto flex flex-wrap items-center gap-1">
                          <Button
                            variant="outline"
                            size="sm"
                            aria-expanded={Boolean(expandedRoots[root.rootDomain])}
                            aria-label={
                              expandedRoots[root.rootDomain]
                                ? `收起 ${root.rootDomain} 的子域名`
                                : `展开 ${root.rootDomain} 的子域名`
                            }
                            onClick={() => setSubdomainsHidden([root.rootDomain], Boolean(expandedRoots[root.rootDomain]))}
                          >
                            {!expandedRoots[root.rootDomain] ? (
                              <>
                                <ChevronsUpDown className="size-3.5" />
                                展开子域名（{root.counts.subdomains}）
                              </>
                            ) : (
                              <>
                                <ChevronsDownUp className="size-3.5" />
                                收起子域名
                              </>
                            )}
                          </Button>
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={() => patchParams({ root: root.rootDomain })}
                          >
                            <Waypoints className="size-3.5" />
                            串式链路
                          </Button>
                          {root.rootId && (
                            <Button
                              variant="ghost"
                              size="iconSm"
                              title="移除根域名"
                              aria-label="移除根域名"
                              onClick={() =>
                                setDeleteRoot({
                                  enterpriseId: currentTree.enterprise.id,
                                  rootId: root.rootId!,
                                  rootDomain: root.rootDomain,
                                })
                              }
                            >
                              <Trash2 className="size-3.5" />
                            </Button>
                          )}
                        </div>
                      </header>
                      <div className="px-2 py-2 sm:px-3">
                        <RootTree
                          root={root}
                          showSubdomains={Boolean(expandedRoots[root.rootDomain])}
                          onExpandSubdomains={() => setSubdomainsHidden([root.rootDomain], false)}
                        />
                      </div>
                    </section>
                  ))
                )}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  )

  return (
    <>
      {rootParam ? chainView : hierarchyView}

      {/* Create / edit enterprise */}
      <Dialog
        open={entDialogOpen}
        onClose={() => setEntDialogOpen(false)}
        title={editingEnt ? '编辑企业' : '新建企业'}
        description={
          editingEnt
            ? '修改企业名称或描述，不会影响已经归并的资产。'
            : '创建企业后，把根域名加入企业即可自动归并其子域名、IP、端口和服务。'
        }
      >
        <form onSubmit={submitEnterprise} className="space-y-3.5">
          <Field label="企业名称" required>
            <Input
              value={entName}
              onChange={(e) => setEntName(e.target.value)}
              placeholder="例如：Acme 集团"
              maxLength={80}
              autoFocus
              required
            />
          </Field>
          <Field label="描述" hint="可选，最多 300 个字符">
            <Textarea
              value={entDesc}
              onChange={(e) => setEntDesc(e.target.value)}
              placeholder="例如：核心生产业务、主要对外域名"
              className="min-h-16"
              maxLength={300}
            />
          </Field>
          {entError && (
            <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {entError}
            </div>
          )}
          <div className="flex justify-end gap-2 pt-1">
            <Button variant="outline" onClick={() => setEntDialogOpen(false)}>
              取消
            </Button>
            <Button type="submit" disabled={entSaving}>
              {entSaving && <Spinner className="size-3.5" />}
              {editingEnt ? '保存修改' : '创建企业'}
            </Button>
          </div>
        </form>
      </Dialog>

      <StatItemsDialog
        open={statView !== null}
        kind={statView?.kind ?? null}
        roots={statView?.roots ?? []}
        scopeLabel={statView?.scopeLabel}
        onClose={() => setStatView(null)}
        onOpenItem={openStatItem}
      />

      <AddRootsDialog
        open={rootsDialog !== null}
        enterprises={enterprises}
        defaultEnterpriseId={rootsDialog?.enterpriseId}
        initialDomain={rootsDialog?.initialDomain}
        onClose={() => setRootsDialog(null)}
        onDone={(entId) => {
          void loadEnterprises(true)
          setTreeTick((t) => t + 1)
          setChainTick((t) => t + 1)
          if (!rootParam && entId !== effectiveId) patchParams({ enterprise: entId })
        }}
      />

      <ConfirmDialog
        open={Boolean(deleteEnt)}
        title={`删除企业「${deleteEnt?.name ?? ''}」？`}
        description="企业下的根域名会解除归属，但域名、IP、端口、服务等资产数据不会被删除。"
        confirmLabel={deleting ? '删除中…' : '删除企业'}
        loading={deleting}
        onConfirm={() => void confirmDeleteEnterprise()}
        onCancel={() => setDeleteEnt(null)}
      />

      <ConfirmDialog
        open={Boolean(deleteRoot)}
        title={`移除根域名「${deleteRoot?.rootDomain ?? ''}」？`}
        description="移除后该根域名及其子域名不再归并到当前企业，资产本身会保留；之后可以重新加入企业。"
        confirmLabel={deleting ? '移除中…' : '移除根域名'}
        loading={deleting}
        onConfirm={() => void confirmDeleteRoot()}
        onCancel={() => setDeleteRoot(null)}
      />
    </>
  )
}

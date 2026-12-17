import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import {
  BookOpen,
  KeyRound,
  Plug,
  Plus,
  RefreshCw,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, errorMessage } from '../lib/api'
import type { APIKey, MCPMeta } from '../lib/types'
import { formatDateTime, timeAgo } from '../lib/utils'
import { PageHeader, Section, EmptyState, InfoNote } from '../components/layout'
import {
  Badge,
  Button,
  ConfirmDialog,
  CopyButton,
  Dialog,
  Field,
  Input,
  Skeleton,
  Spinner,
} from '../components/ui'

export default function McpPage() {
  const [meta, setMeta] = useState<MCPMeta | null>(null)
  const [keys, setKeys] = useState<APIKey[]>([])
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)

  const [createOpen, setCreateOpen] = useState(false)
  const [keyName, setKeyName] = useState('')
  const [creating, setCreating] = useState(false)
  const [createdKey, setCreatedKey] = useState<string | null>(null)
  const [createError, setCreateError] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<APIKey | null>(null)
  const [deleting, setDeleting] = useState(false)

  const load = useCallback(async (silent = false) => {
    if (!silent) setRefreshing(true)
    try {
      const [m, k] = await Promise.all([
        api<MCPMeta>('/api/mcp/meta'),
        api<{ items: APIKey[] }>('/api/mcp/keys'),
      ])
      setMeta(m)
      setKeys(k.items ?? [])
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

  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const endpoint = `${origin}${meta?.endpoint ?? '/mcp'}`

  const groups = useMemo(() => {
    const map = new Map<string, MCPMeta['tools']>()
    for (const t of meta?.tools ?? []) {
      const g = t.group || '工具'
      if (!map.has(g)) map.set(g, [])
      map.get(g)!.push(t)
    }
    return Array.from(map.entries())
  }, [meta])

  function openCreate() {
    setKeyName('')
    setCreatedKey(null)
    setCreateError('')
    setCreateOpen(true)
  }

  function closeCreate() {
    setCreateOpen(false)
    setCreatedKey(null)
    setKeyName('')
    setCreateError('')
  }

  async function submitCreate(e: FormEvent) {
    e.preventDefault()
    setCreateError('')
    setCreating(true)
    try {
      const res = await api<{ key: string; item: APIKey }>('/api/mcp/keys', {
        method: 'POST',
        body: { name: keyName.trim() || 'API Key' },
      })
      setCreatedKey(res.key)
      setKeys((prev) => [res.item, ...prev])
      toast.success('API Key 已创建')
    } catch (err) {
      setCreateError(errorMessage(err))
    } finally {
      setCreating(false)
    }
  }

  async function performDelete() {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await api(`/api/mcp/keys/${deleteTarget.id}`, { method: 'DELETE' })
      toast.success('API Key 已删除')
      setKeys((prev) => prev.filter((k) => k.id !== deleteTarget.id))
      setDeleteTarget(null)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <div>
      <PageHeader
        eyebrow="INTEGRATION"
        title="MCP 接入"
        description="通过 MCP 协议把 ScopeLite 的资产按「企业名」或「任务名」导入 lemon；lemon 的资产同步现在可以直接接入本服务。"
        actions={
          <Button variant="outline" size="sm" onClick={() => void load()} disabled={refreshing}>
            <RefreshCw className={`size-3.5 ${refreshing ? 'animate-spin' : ''}`} />
            刷新
          </Button>
        }
      />

      {loading ? (
        <div className="space-y-4">
          <Skeleton className="h-40 rounded-2xl" />
          <Skeleton className="h-40 rounded-2xl" />
        </div>
      ) : (
        <div className="space-y-4">
          {/* Connection info */}
          <Section
            title="连接信息"
            description="Streamable HTTP MCP 端点（JSON-RPC 2.0），适配 lemon 的 mcphttp 客户端"
          >
            <div className="grid gap-3 p-4 sm:grid-cols-2">
              <div className="rounded-xl border border-border/60 bg-muted/20 p-3">
                <div className="text-[11px] text-muted-foreground">MCP 端点（POST）</div>
                <div className="mt-1.5 flex items-center gap-1.5">
                  <code className="min-w-0 flex-1 font-mono text-[12.5px] break-all">{endpoint}</code>
                  <CopyButton text={endpoint} />
                </div>
                <div className="mt-1 text-[11px] text-muted-foreground">
                  同一台机器上的 lemon 可用 <code className="font-mono">http://127.0.0.1:9021/mcp</code>
                </div>
              </div>
              <div className="rounded-xl border border-border/60 bg-muted/20 p-3">
                <div className="text-[11px] text-muted-foreground">鉴权方式</div>
                <div className="mt-1.5 font-mono text-[12.5px]">X-API-Key: &lt;slk_...&gt;</div>
                <div className="mt-1 font-mono text-[11px] text-muted-foreground">
                  或 Authorization: Bearer &lt;slk_...&gt;
                </div>
                <div className="mt-1 text-[11px] text-muted-foreground">API Key 在下方创建，仅创建时显示一次</div>
              </div>
            </div>
          </Section>

          {/* Lemon instructions */}
          <Section title="在 lemon 中导入资产" description="按企业名或任务名把 ScopeLite 资产拉进 lemon 的公司资产库">
            <div className="space-y-3 p-4">
              <ol className="list-decimal space-y-2 pl-5 text-[13px] leading-relaxed text-muted-foreground">
                <li>
                  在 lemon 打开「<span className="font-medium text-foreground">资产同步 → ScopeSentry</span>」，数据源 URL 填{' '}
                  <code className="font-mono text-foreground">{endpoint}</code>，API Key 填下面创建的{' '}
                  <code className="font-mono text-foreground">slk_...</code> 并启用。
                </li>
                <li>
                  <span className="font-medium text-foreground">按企业名</span>：lemon 的「项目维度」列表就是 ScopeLite
                  的企业，<code className="font-mono">id</code> 即企业名。勾选「按项目建立企业并写入资产范围」后，会用企业名在
                  lemon 建公司并把根域名写入资产范围。
                </li>
                <li>
                  <span className="font-medium text-foreground">按任务名</span>：lemon 的「任务维度」列表就是 ScopeLite
                  的扫描任务，选择任务名后导入该任务关联的资产。
                </li>
                <li>
                  资产类型：<Badge>子域名</Badge> 来自 ScopeLite 的域名资产；<Badge>服务</Badge> 来自端口服务 + URL
                  资产；<Badge>App</Badge> 暂无对应数据（返回空）。
                </li>
              </ol>
              <InfoNote>
                API 调用示例：对 <code className="font-mono">list_assets</code> 传入
                <code className="ml-1 font-mono">{'{"asset_type":"subdomain","filter":{"enterprise":["思必驰"]}}'}</code>
                （企业名）或 <code className="font-mono">{'{"asset_type":"asset","filter":{"task":["某任务名"]}}'}</code>
                （任务名）。
              </InfoNote>
            </div>
          </Section>

          {/* API keys */}
          <Section
            title="API Key"
            description="供 lemon 或其它 MCP 客户端调用 /mcp 端点"
            actions={
              <Button size="sm" onClick={openCreate}>
                <Plus className="size-4" />
                新建 API Key
              </Button>
            }
          >
            {keys.length === 0 ? (
              <EmptyState
                icon={<KeyRound className="size-5" />}
                title="还没有 API Key"
                description="创建一个 API Key，把它填到 lemon 的 ScopeSentry 数据源里。"
                action={
                  <Button size="sm" onClick={openCreate}>
                    <Plus className="size-4" />
                    新建 API Key
                  </Button>
                }
              />
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[640px] text-left text-sm">
                  <thead>
                    <tr className="border-b border-border/60 text-xs text-muted-foreground">
                      <th className="px-4 py-2.5 font-medium">名称</th>
                      <th className="px-3 py-2.5 font-medium">Key 前缀</th>
                      <th className="px-3 py-2.5 font-medium">创建时间</th>
                      <th className="px-3 py-2.5 font-medium">最近使用</th>
                      <th className="px-3 py-2.5 text-right font-medium">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {keys.map((k) => (
                      <tr key={k.id} className="border-b border-border/60 last:border-0 hover:bg-muted/30">
                        <td className="px-4 py-2.5 font-medium">{k.name}</td>
                        <td className="px-3 py-2.5">
                          <code className="rounded bg-muted/70 px-1.5 py-0.5 font-mono text-[11px]">{k.prefix}…</code>
                        </td>
                        <td className="px-3 py-2.5 text-xs text-muted-foreground">{formatDateTime(k.createdAt)}</td>
                        <td className="px-3 py-2.5 text-xs text-muted-foreground">
                          {k.lastUsedAt ? timeAgo(k.lastUsedAt) : '—'}
                        </td>
                        <td className="px-3 py-2.5 text-right">
                          <Button
                            variant="ghost"
                            size="iconSm"
                            title="删除 API Key"
                            aria-label={`删除 API Key ${k.name}`}
                            onClick={() => setDeleteTarget(k)}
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
          </Section>

          {/* MCP tools */}
          <Section
            title="可用 MCP 工具"
            description={`共 ${meta?.tools?.length ?? 0} 个；前 4 个为 lemon 资产同步兼容工具（list_projects_data / get_project / list_tasks / list_assets）`}
          >
            <div className="space-y-4 p-4">
              {groups.map(([group, tools]) => (
                <div key={group}>
                  <div className="mb-1.5 flex items-center gap-2">
                    <Plug className="size-3.5 text-muted-foreground" />
                    <span className="text-xs font-medium text-muted-foreground">{group}</span>
                    <span className="font-mono text-[10px] text-muted-foreground">{tools.length}</span>
                  </div>
                  <div className="grid gap-2 sm:grid-cols-2">
                    {tools.map((t) => (
                      <div key={t.name} className="rounded-xl border border-border/60 bg-card p-3">
                        <code className="font-mono text-[12.5px] font-medium">{t.name}</code>
                        <p className="mt-1 text-[11px] leading-relaxed text-muted-foreground">{t.description}</p>
                      </div>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          </Section>

          <p className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
            <BookOpen className="size-3.5" />
            更多调用细节见 README 的「MCP」章节；端点只接受 API Key，不能使用登录 Cookie。
          </p>
        </div>
      )}

      {/* create key dialog */}
      <Dialog
        open={createOpen}
        onClose={closeCreate}
        title={createdKey ? 'API Key 已创建' : '新建 API Key'}
        description={
          createdKey
            ? '请立即复制并妥善保存。关闭此窗口后将无法再次查看完整 Key（只保留前缀）。'
            : '给这个 Key 起个名字，方便识别使用方（例如 lemon）。'
        }
      >
        {createdKey ? (
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-3">
              <code className="min-w-0 flex-1 font-mono text-[12px] break-all">{createdKey}</code>
              <CopyButton text={createdKey} />
            </div>
            <InfoNote>
              在 lemon「资产同步 → ScopeSentry」的数据源配置里填入该 Key（X-API-Key）。也可以直接调用
              <code className="mx-1 font-mono">POST /api/sync/scopesentry/datasource</code>。
            </InfoNote>
            <div className="flex justify-end">
              <Button onClick={closeCreate}>我已保存</Button>
            </div>
          </div>
        ) : (
          <form onSubmit={submitCreate} className="space-y-3.5">
            <Field label="名称" hint="例如：lemon、测试脚本">
              <Input
                autoFocus
                value={keyName}
                onChange={(e) => setKeyName(e.target.value)}
                placeholder="lemon"
                maxLength={60}
              />
            </Field>
            {createError && (
              <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                {createError}
              </div>
            )}
            <div className="flex justify-end gap-2 pt-1">
              <Button variant="outline" onClick={closeCreate}>
                取消
              </Button>
              <Button type="submit" disabled={creating}>
                {creating && <Spinner className="size-3.5" />}
                创建 API Key
              </Button>
            </div>
          </form>
        )}
      </Dialog>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title={`删除 API Key「${deleteTarget?.name ?? ''}」？`}
        description="删除后使用它的客户端（例如 lemon 的 ScopeSentry 数据源）会立即被拒绝访问。"
        confirmLabel={deleting ? '删除中…' : '删除'}
        loading={deleting}
        onConfirm={() => void performDelete()}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  )
}

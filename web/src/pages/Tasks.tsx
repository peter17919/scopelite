import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import {
  Building2,
  Circle,
  CircleCheck,
  CircleMinus,
  CircleX,
  ChevronRight,
  Plus,
  RotateCcw,
  Square,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, errorMessage } from '../lib/api'
import type { Enterprise, Task, TaskDetailResponse, TaskListResponse, Template, ToolView } from '../lib/types'
import { formatDateTime, formatDuration, timeAgo } from '../lib/utils'
import { toolIcon } from '../lib/meta'
import { PageHeader, Section, EmptyState } from '../components/layout'
import { AssetTypeBadge, StatusCodeBadge, TaskStatusBadge } from '../components/badges'
import {
  Badge,
  Button,
  ConfirmDialog,
  Field,
  Input,
  Progress,
  Select,
  Sheet,
  Skeleton,
  Spinner,
  Tabs,
  Textarea,
  type TabItem,
} from '../components/ui'

function StepIcon({ status }: { status: string }) {
  if (status === 'done') return <CircleCheck className="size-4 text-emerald-600 dark:text-emerald-400" />
  if (status === 'failed') return <CircleX className="size-4 text-destructive" />
  if (status === 'skipped') return <CircleMinus className="size-4 text-muted-foreground" />
  if (status === 'stopped') return <Square className="size-3.5 text-muted-foreground" />
  if (status === 'running') return <Spinner className="size-4 text-primary" />
  return <Circle className="size-4 text-muted-foreground/50" />
}

export default function TasksPage() {
  const [sp, setSp] = useSearchParams()
  const navigate = useNavigate()
  const statusFilter = sp.get('status') || 'all'
  const detailId = sp.get('detail')
  const newParam = sp.get('new') === '1'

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

  const [tasks, setTasks] = useState<Task[]>([])
  const [statusCounts, setStatusCounts] = useState<Record<string, number>>({})
  const [listLoading, setListLoading] = useState(true)
  const [templates, setTemplates] = useState<Template[]>([])
  const [tools, setTools] = useState<ToolView[]>([])
  const [enterprises, setEnterprises] = useState<Enterprise[]>([])
  const [actingId, setActingId] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Task | null>(null)
  const [deleting, setDeleting] = useState(false)

  const loadTasks = useCallback(async () => {
    try {
      const query = statusFilter === 'all' ? '' : `?status=${encodeURIComponent(statusFilter)}`
      const res = await api<TaskListResponse>(`/api/tasks${query}`)
      setTasks(res.items ?? [])
      setStatusCounts(res.statusCounts ?? {})
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setListLoading(false)
    }
  }, [statusFilter])

  useEffect(() => {
    setListLoading(true)
    void loadTasks()
    const timer = window.setInterval(loadTasks, 2500)
    return () => window.clearInterval(timer)
  }, [loadTasks])

  useEffect(() => {
    api<{ items: Template[] }>('/api/templates').then((r) => setTemplates(r.items ?? [])).catch(() => {})
    api<{ items: ToolView[] }>('/api/tools').then((r) => setTools(r.items ?? [])).catch(() => {})
    api<{ items: Enterprise[] }>('/api/enterprises').then((r) => setEnterprises(r.items ?? [])).catch(() => {})
  }, [])

  // ---------------- detail ----------------
  const [detail, setDetail] = useState<TaskDetailResponse | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)

  const fetchDetail = useCallback(async (id: string, silent = false) => {
    if (!silent) setDetailLoading(true)
    try {
      const d = await api<TaskDetailResponse>(`/api/tasks/${id}`)
      setDetail(d)
    } catch (err) {
      if (!silent) toast.error(errorMessage(err))
    } finally {
      if (!silent) setDetailLoading(false)
    }
  }, [])

  useEffect(() => {
    if (!detailId) {
      setDetail(null)
      return
    }
    setDetail(null)
    void fetchDetail(detailId)
  }, [detailId, fetchDetail])

  const detailStatus = detail?.task.status
  useEffect(() => {
    if (!detailId || !detail || detail.task.id !== detailId) return
    if (detailStatus !== 'running' && detailStatus !== 'pending') return
    const timer = window.setInterval(() => {
      void fetchDetail(detailId, true)
      void loadTasks()
    }, 1200)
    return () => window.clearInterval(timer)
  }, [detailId, detail, detailStatus, fetchDetail, loadTasks])

  const logRef = useRef<HTMLDivElement>(null)
  const logCount = detail?.task.logs?.length ?? 0
  useEffect(() => {
    if (logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight
  }, [logCount])

  // ---------------- create ----------------
  const [name, setName] = useState('')
  const [targets, setTargets] = useState('')
  const [templateId, setTemplateId] = useState('')
  const [project, setProject] = useState('')
  const [enterpriseId, setEnterpriseId] = useState('')
  const [creating, setCreating] = useState(false)
  const [createError, setCreateError] = useState('')

  // Entering the create sheet from an enterprise card preselects that company.
  useEffect(() => {
    if (!newParam) return
    const preset = sp.get('enterprise') || ''
    if (preset) setEnterpriseId(preset)
  }, [newParam, sp])

  useEffect(() => {
    if (templates.length === 0 || templateId) return
    const preferred = templates.find((t) => t.id === 'builtin-quick') ?? templates[0]
    setTemplateId(preferred.id)
  }, [templates, templateId])

  const selectedEnterprise = useMemo(
    () => enterprises.find((e) => e.id === enterpriseId) ?? null,
    [enterprises, enterpriseId],
  )

  const selectedTemplate = useMemo(
    () => templates.find((t) => t.id === templateId) ?? null,
    [templates, templateId],
  )
  const toolName = (key: string) => tools.find((t) => t.key === key)?.name ?? key

  function closeCreate() {
    patchParams({ new: undefined, enterprise: undefined })
    setCreateError('')
    setEnterpriseId('')
  }

  async function submitCreate(e: FormEvent) {
    e.preventDefault()
    if (enterpriseId) {
      if (!selectedEnterprise) {
        setCreateError('所选企业不存在，请重新选择')
        return
      }
      if ((selectedEnterprise.roots?.length ?? 0) === 0) {
        setCreateError('该企业还没有根域名，请先在「企业资产」中添加根域名')
        return
      }
    } else if (!targets.trim()) {
      setCreateError('请输入至少一个扫描目标，或选择一个企业')
      return
    }
    if (!templateId) {
      setCreateError('请选择扫描模板')
      return
    }
    setCreating(true)
    setCreateError('')
    try {
      const res = await api<{ id: string }>('/api/tasks', {
        method: 'POST',
        body: {
          name: name.trim(),
          targets: enterpriseId ? '' : targets.trim(),
          templateId,
          project: project.trim(),
          enterpriseId: enterpriseId || undefined,
        },
      })
      toast.success(
        enterpriseId && selectedEnterprise
          ? `任务已创建，将自动扫描「${selectedEnterprise.name}」下的 ${selectedEnterprise.roots.length} 个根域名`
          : '任务已创建并开始扫描',
      )
      setName('')
      setTargets('')
      setProject('')
      setEnterpriseId('')
      setCreateError('')
      await loadTasks()
      // Single navigation: close the create sheet and open the new task's
      // detail sheet at the same time (two rapid patchParams calls can race).
      patchParams({ new: undefined, enterprise: undefined, detail: res.id })
    } catch (err) {
      setCreateError(errorMessage(err))
    } finally {
      setCreating(false)
    }
  }

  // ---------------- row actions ----------------
  async function stopTask(task: Task) {
    setActingId(task.id)
    try {
      await api(`/api/tasks/${task.id}/stop`, { method: 'POST' })
      toast.success('已发送停止指令')
      await loadTasks()
      if (detailId === task.id) await fetchDetail(task.id, true)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setActingId(null)
    }
  }

  async function restartTask(task: Task) {
    setActingId(task.id)
    try {
      await api(`/api/tasks/${task.id}/restart`, { method: 'POST' })
      toast.success('任务已重新开始')
      await loadTasks()
      if (detailId === task.id) await fetchDetail(task.id, true)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setActingId(null)
    }
  }

  async function performDelete() {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await api(`/api/tasks/${deleteTarget.id}`, { method: 'DELETE' })
      toast.success('任务已删除')
      if (detailId === deleteTarget.id) patchParams({ detail: undefined })
      setDeleteTarget(null)
      await loadTasks()
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  const tabs: TabItem[] = [
    { key: 'all', label: '全部', count: Object.values(statusCounts).reduce((a, b) => a + b, 0) },
    { key: 'running', label: '扫描中', count: statusCounts.running ?? 0 },
    { key: 'pending', label: '排队中', count: statusCounts.pending ?? 0 },
    { key: 'done', label: '已完成', count: statusCounts.done ?? 0 },
    { key: 'failed', label: '失败', count: statusCounts.failed ?? 0 },
    { key: 'stopped', label: '已停止', count: statusCounts.stopped ?? 0 },
  ]

  const active = detail ? detail.task.status === 'running' || detail.task.status === 'pending' : false

  return (
    <div>
      <PageHeader
        eyebrow="SCANNING"
        title="扫描任务"
        description="创建扫描、跟踪进度，并查看每一步发现了什么。"
        actions={
          <Button onClick={() => patchParams({ new: '1' })}>
            <Plus className="size-4" />
            新建任务
          </Button>
        }
      />

      <div className="mb-3">
        <Tabs
          items={tabs}
          value={statusFilter}
          onChange={(key) => patchParams({ status: key === 'all' ? undefined : key })}
        />
      </div>

      <Section>
        {listLoading && tasks.length === 0 ? (
          <div className="space-y-4 p-4">
            {[0, 1, 2, 3].map((i) => (
              <Skeleton key={i} className="h-12" />
            ))}
          </div>
        ) : tasks.length === 0 ? (
          <EmptyState
            icon={<Square className="size-5" />}
            title={statusFilter === 'all' ? '还没有扫描任务' : '该状态下没有任务'}
            description={
              statusFilter === 'all'
                ? '输入一个域名、IP 或 URL，选择模板后即可开始第一次资产测绘。'
                : '切换上方状态标签查看其他任务。'
            }
            action={
              statusFilter === 'all' ? (
                <Button size="sm" onClick={() => patchParams({ new: '1' })}>
                  <Plus className="size-4" />
                  新建任务
                </Button>
              ) : undefined
            }
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[900px] text-left text-sm">
              <thead>
                <tr className="border-b border-border/60 text-xs text-muted-foreground">
                  <th className="px-4 py-2.5 font-medium">任务</th>
                  <th className="px-3 py-2.5 font-medium">模板</th>
                  <th className="px-3 py-2.5 font-medium">状态</th>
                  <th className="px-3 py-2.5 font-medium">进度</th>
                  <th className="px-3 py-2.5 font-medium">发现</th>
                  <th className="px-3 py-2.5 font-medium">创建时间</th>
                  <th className="px-3 py-2.5 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody>
                {tasks.map((task) => {
                  const isActive = task.status === 'running' || task.status === 'pending'
                  return (
                    <tr
                      key={task.id}
                      className="cursor-pointer border-b border-border/60 transition-colors last:border-0 hover:bg-muted/40"
                      onClick={() => patchParams({ detail: task.id })}
                    >
                      <td className="px-4 py-3">
                        <div className="max-w-[280px] truncate font-medium">{task.name}</div>
                        <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-muted-foreground">
                          <span className="max-w-[220px] truncate font-mono">
                            {task.targets.replace(/\s+/g, ' ').slice(0, 60)}
                          </span>
                          {task.enterpriseName && (
                            <Badge tone="primary">
                              <Building2 className="size-3" />
                              {task.enterpriseName}
                            </Badge>
                          )}
                          {task.project && <Badge>{task.project}</Badge>}
                        </div>
                      </td>
                      <td className="px-3 py-3 text-xs text-muted-foreground">{task.templateName || '—'}</td>
                      <td className="px-3 py-3">
                        <TaskStatusBadge status={task.status} />
                      </td>
                      <td className="px-3 py-3">
                        <div className="flex items-center gap-2">
                          <Progress value={task.progress} className="w-24" />
                          <span className="w-8 text-right font-mono text-xs text-muted-foreground tabular-nums">
                            {task.progress}%
                          </span>
                        </div>
                        {task.stage && isActive && (
                          <div className="mt-1 max-w-[160px] truncate text-[11px] text-muted-foreground">{task.stage}</div>
                        )}
                      </td>
                      <td className="px-3 py-3 font-mono text-xs tabular-nums">{task.assetCount}</td>
                      <td className="px-3 py-3 text-xs whitespace-nowrap text-muted-foreground">{timeAgo(task.createdAt)}</td>
                      <td className="px-3 py-3" onClick={(e) => e.stopPropagation()}>
                        <div className="flex items-center justify-end gap-0.5">
                          {isActive ? (
                            <Button
                              variant="ghost"
                              size="iconSm"
                              title="停止任务"
                              aria-label="停止任务"
                              disabled={actingId === task.id}
                              onClick={() => void stopTask(task)}
                            >
                              {actingId === task.id ? <Spinner className="size-3.5" /> : <Square className="size-3.5" />}
                            </Button>
                          ) : (
                            <Button
                              variant="ghost"
                              size="iconSm"
                              title="重新运行"
                              aria-label="重新运行"
                              disabled={actingId === task.id}
                              onClick={() => void restartTask(task)}
                            >
                              {actingId === task.id ? <Spinner className="size-3.5" /> : <RotateCcw className="size-3.5" />}
                            </Button>
                          )}
                          <Button
                            variant="ghost"
                            size="iconSm"
                            title="删除任务"
                            aria-label="删除任务"
                            onClick={() => setDeleteTarget(task)}
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      {/* ---------------- Create task sheet ---------------- */}
      <Sheet
        open={newParam}
        onClose={closeCreate}
        eyebrow="NEW TASK"
        title="新建扫描任务"
        description="任务创建后会在后台立即开始，可随时在列表中查看进度。"
        widthClass="max-w-lg"
        footer={
          <>
            <Button variant="outline" onClick={closeCreate}>
              取消
            </Button>
            <Button
              type="submit"
              form="create-task-form"
              disabled={
                creating ||
                templates.length === 0 ||
                Boolean(selectedEnterprise && (selectedEnterprise.roots?.length ?? 0) === 0)
              }
            >
              {creating && <Spinner className="size-3.5" />}
              开始扫描
            </Button>
          </>
        }
      >
        <form id="create-task-form" onSubmit={submitCreate} className="space-y-4">
          <Field label="任务名称" hint="留空将自动按时间命名">
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="例如：官网资产每日巡检" maxLength={100} />
          </Field>

          <Field
            label="扫描企业"
            hint="选择企业后会自动使用该企业下的根域名作为扫描目标；不选择则手动输入目标。"
          >
            <Select value={enterpriseId} onChange={(e) => setEnterpriseId(e.target.value)}>
              <option value="">不选择企业（手动输入目标）</option>
              {enterprises.map((ent) => (
                <option key={ent.id} value={ent.id}>
                  {ent.name}（{ent.roots?.length ?? 0} 个根域名）
                </option>
              ))}
            </Select>
          </Field>

          {selectedEnterprise ? (
            <div className="rounded-xl border border-border/70 bg-muted/30 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-xs font-medium">
                  <Building2 className="size-3.5 text-muted-foreground" />
                  将自动扫描「{selectedEnterprise.name}」下的根域名
                </div>
                <span className="text-[11px] text-muted-foreground">
                  {selectedEnterprise.roots?.length ?? 0} 个根域名
                </span>
              </div>
              {(selectedEnterprise.roots?.length ?? 0) === 0 ? (
                <p className="mt-2 text-xs text-amber-700 dark:text-amber-400">
                  该企业还没有根域名，请先到「资产 → 企业资产」中添加根域名。
                </p>
              ) : (
                <div className="mt-2.5 flex flex-wrap gap-1.5">
                  {selectedEnterprise.roots.map((r) => (
                    <Badge key={r.id} tone="primary" className="font-mono">
                      {r.rootDomain}
                    </Badge>
                  ))}
                </div>
              )}
              <p className="mt-2 text-[11px] leading-relaxed text-muted-foreground">
                创建任务时以企业当前的根域名注册表为准，自动生成扫描目标列表。
              </p>
            </div>
          ) : (
            <Field
              label="扫描目标"
              required
              hint="每行一个目标，支持域名、IP 和 http(s) URL；以 # 开头的行会被忽略。"
            >
              <Textarea
                value={targets}
                onChange={(e) => setTargets(e.target.value)}
                placeholder={'example.com\napi.example.com\n192.168.1.10\nhttps://www.example.com/login'}
                className="min-h-36 font-mono text-[12.5px]"
                required
              />
            </Field>
          )}

          <Field label="扫描模板" required>
            <Select value={templateId} onChange={(e) => setTemplateId(e.target.value)}>
              {templates.length === 0 && <option value="">暂无模板</option>}
              {templates.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                  {t.builtin ? '（内置）' : ''}
                </option>
              ))}
            </Select>
          </Field>

          {selectedTemplate && (
            <div className="rounded-xl border border-border/70 bg-muted/30 p-3">
              <p className="text-xs leading-relaxed text-muted-foreground">{selectedTemplate.description || '暂无描述'}</p>
              <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
                {selectedTemplate.steps.map((step, i) => {
                  const Icon = toolIcon(step.tool)
                  return (
                    <span key={step.tool} className="flex items-center gap-1.5">
                      {i > 0 && <ChevronRight className="size-3 text-muted-foreground/60" />}
                      <Badge>
                        <Icon className="size-3" />
                        {toolName(step.tool)}
                      </Badge>
                    </span>
                  )
                })}
              </div>
            </div>
          )}

          <Field label="项目 / 分组" hint="可选：本次任务发现的资产会带上这个项目标记">
            <Input value={project} onChange={(e) => setProject(e.target.value)} placeholder="例如：生产环境" />
          </Field>

          {createError && (
            <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {createError}
            </div>
          )}

          {templates.length === 0 && (
            <p className="text-xs text-muted-foreground">
              还没有扫描模板，请先到「扫描模板」页面创建。
            </p>
          )}
        </form>
      </Sheet>

      {/* ---------------- Task detail sheet ---------------- */}
      <Sheet
        open={Boolean(detailId)}
        onClose={() => patchParams({ detail: undefined })}
        eyebrow="TASK"
        title={detail?.task.name ?? '加载中…'}
        description={
          detail
            ? [
                detail.task.enterpriseName ? `企业 · ${detail.task.enterpriseName}` : '',
                detail.task.templateName || '未知模板',
                detail.task.project || '',
              ]
                .filter(Boolean)
                .join(' · ')
            : undefined
        }
        widthClass="max-w-2xl"
        footer={
          detail ? (
            <>
              <Button
                variant="danger"
                size="sm"
                className="mr-auto"
                onClick={() => setDeleteTarget(detail.task)}
              >
                <Trash2 className="size-3.5" />
                删除任务
              </Button>
              {active ? (
                <Button variant="outline" size="sm" disabled={actingId === detail.task.id} onClick={() => void stopTask(detail.task)}>
                  {actingId === detail.task.id ? <Spinner className="size-3.5" /> : <Square className="size-3.5" />}
                  停止任务
                </Button>
              ) : (
                <Button size="sm" disabled={actingId === detail.task.id} onClick={() => void restartTask(detail.task)}>
                  {actingId === detail.task.id ? <Spinner className="size-3.5" /> : <RotateCcw className="size-3.5" />}
                  重新运行
                </Button>
              )}
            </>
          ) : undefined
        }
      >
        {detailLoading && !detail ? (
          <div className="space-y-3">
            <Skeleton className="h-20 rounded-xl" />
            <Skeleton className="h-28 rounded-xl" />
            <Skeleton className="h-40 rounded-xl" />
          </div>
        ) : !detail ? (
          <EmptyState icon={<Square className="size-5" />} title="任务不存在" description="它可能已经被删除。" />
        ) : (
          <div className="space-y-5">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <TaskStatusBadge status={detail.task.status} />
                <span className="text-xs text-muted-foreground">{detail.task.stage || '—'}</span>
                <span className="ml-auto font-mono text-2xl font-semibold tracking-tight tabular-nums">
                  {detail.task.progress}%
                </span>
              </div>
              <Progress value={detail.task.progress} className="mt-2 h-2" />
              {detail.task.error && (
                <div role="alert" className="mt-3 rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                  {detail.task.error}
                </div>
              )}
            </div>

            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
              <div className="rounded-xl border border-border/70 bg-card p-3">
                <div className="text-[11px] text-muted-foreground">目标数</div>
                <div className="mt-1 font-mono text-sm font-medium tabular-nums">{detail.task.targetCount}</div>
              </div>
              <div className="rounded-xl border border-border/70 bg-card p-3">
                <div className="text-[11px] text-muted-foreground">发现资产</div>
                <div className="mt-1 font-mono text-sm font-medium tabular-nums">{detail.task.assetCount}</div>
              </div>
              <div className="rounded-xl border border-border/70 bg-card p-3">
                <div className="text-[11px] text-muted-foreground">运行耗时</div>
                <div className="mt-1 font-mono text-sm font-medium tabular-nums">
                  {formatDuration(detail.task.startedAt, detail.task.endedAt)}
                </div>
              </div>
              <div className="rounded-xl border border-border/70 bg-card p-3">
                <div className="text-[11px] text-muted-foreground">创建时间</div>
                <div className="mt-1 truncate text-sm font-medium" title={formatDateTime(detail.task.createdAt)}>
                  {timeAgo(detail.task.createdAt)}
                </div>
              </div>
            </div>

            <div className="rounded-xl border border-border/70 bg-muted/30 px-3 py-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="text-[11px] text-muted-foreground">扫描目标</div>
                {detail.task.enterpriseName && (
                  <Badge tone="primary">
                    <Building2 className="size-3" />
                    企业根域名 · {detail.task.enterpriseName}
                  </Badge>
                )}
              </div>
              <pre className="mt-1 max-h-24 overflow-auto font-mono text-[11.5px] leading-relaxed whitespace-pre-wrap">
                {detail.task.targets}
              </pre>
            </div>

            <div>
              <div className="mb-2 flex items-center justify-between">
                <h3 className="text-sm font-medium">执行步骤</h3>
                <span className="text-[11px] text-muted-foreground">{detail.task.steps.length} 步</span>
              </div>
              <div className="space-y-2">
                {detail.task.steps.map((step, i) => (
                  <div key={`${step.tool}-${i}`} className="rounded-xl border border-border/70 bg-card p-3">
                    <div className="flex items-start gap-2.5">
                      <span className="mt-0.5 shrink-0">
                        <StepIcon status={step.status} />
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                          <span className="text-sm font-medium">{step.label}</span>
                          <code className="text-[11px] text-muted-foreground">{step.tool}</code>
                          <span className="ml-auto text-[11px] text-muted-foreground">
                            {step.status === 'running' && step.total > 0
                              ? `${step.done} / ${step.total}`
                              : step.status === 'done'
                                ? '完成'
                                : step.status === 'pending'
                                  ? '等待中'
                                  : step.status === 'skipped'
                                    ? '已跳过'
                                    : step.status === 'failed'
                                      ? '失败'
                                      : step.status === 'stopped'
                                        ? '已停止'
                                        : step.status}
                          </span>
                        </div>
                        {step.status === 'running' && step.total > 0 && (
                          <Progress value={step.total > 0 ? (step.done / step.total) * 100 : 0} className="mt-2" />
                        )}
                        {(step.found > 0 || step.message) && (
                          <div className="mt-1.5 flex flex-wrap items-center gap-2 text-[11px] text-muted-foreground">
                            {step.found > 0 && (
                              <Badge tone="success">
                                +{step.found} 资产
                              </Badge>
                            )}
                            {step.message && <span className="break-all">{step.message}</span>}
                          </div>
                        )}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div>
              <div className="mb-2 flex items-center justify-between">
                <h3 className="text-sm font-medium">任务日志</h3>
                <span className="text-[11px] text-muted-foreground">{detail.task.logs?.length ?? 0} 行</span>
              </div>
              <div
                ref={logRef}
                className="max-h-56 overflow-y-auto rounded-xl border border-border/70 bg-muted/40 p-3 font-mono text-[11px] leading-relaxed"
              >
                {detail.task.logs && detail.task.logs.length > 0 ? (
                  detail.task.logs.map((line, i) => (
                    <div key={i} className="break-words whitespace-pre-wrap text-muted-foreground">
                      {line}
                    </div>
                  ))
                ) : (
                  <span className="text-muted-foreground/70">暂无日志</span>
                )}
              </div>
            </div>

            <div>
              <div className="mb-2 flex items-center justify-between">
                <h3 className="text-sm font-medium">发现的资产</h3>
                <span className="text-[11px] text-muted-foreground">
                  显示最近 {detail.assets.length} 个
                </span>
              </div>
              {detail.assets.length === 0 ? (
                <div className="rounded-xl border border-dashed border-border/70 px-4 py-5 text-center text-xs text-muted-foreground">
                  任务尚未发现资产
                </div>
              ) : (
                <div className="max-h-64 divide-y divide-border/60 overflow-y-auto rounded-xl border border-border/70">
                  {detail.assets.map((asset) => (
                    <button
                      key={asset.id}
                      type="button"
                      onClick={() => navigate(`/assets?view=flat&detail=${asset.id}`)}
                      className="flex w-full items-center gap-2.5 px-3 py-2 text-left transition-colors hover:bg-muted/40"
                    >
                      <AssetTypeBadge type={asset.type} />
                      <span className="min-w-0 flex-1 truncate font-mono text-[12px]">{asset.value}</span>
                      {asset.type === 'url' && <StatusCodeBadge code={asset.statusCode} />}
                      <ChevronRight className="size-3.5 shrink-0 text-muted-foreground" />
                    </button>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}
      </Sheet>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title="删除这个扫描任务？"
        description="任务记录会被移除，它已经发现的资产仍会保留。若任务正在运行，会先被停止。"
        confirmLabel={deleting ? '删除中…' : '删除任务'}
        loading={deleting}
        onConfirm={() => void performDelete()}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  )
}

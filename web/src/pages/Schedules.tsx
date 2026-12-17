import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import {
  CalendarClock,
  Clock,
  Pencil,
  Play,
  Plus,
  Power,
  PowerOff,
  RefreshCw,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, errorMessage } from '../lib/api'
import type { Enterprise, ScanSchedule, ScheduleFrequency, Template } from '../lib/types'
import { formatDateTime, timeAgo, timeUntil } from '../lib/utils'
import { PageHeader, Section, EmptyState, InfoNote } from '../components/layout'
import {
  Badge,
  Button,
  ConfirmDialog,
  Field,
  Input,
  Select,
  Sheet,
  Skeleton,
  Spinner,
} from '../components/ui'

const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
const FREQUENCY_LABEL: Record<ScheduleFrequency, string> = {
  hourly: '按小时间隔',
  daily: '每天',
  weekly: '每周',
}

function describeRule(s: ScanSchedule) {
  if (s.frequency === 'hourly') return `每 ${s.intervalHours || 1} 小时`
  if (s.frequency === 'weekly') return `每${WEEKDAYS[s.weekday] ?? '周一'} ${s.timeOfDay}`
  return `每天 ${s.timeOfDay}`
}

function statusLabel(s: ScanSchedule) {
  if (!s.lastStatus) return { text: '未执行', tone: 'neutral' as const }
  if (s.lastStatus === 'triggered') return { text: '已触发', tone: 'success' as const }
  if (s.lastStatus === 'failed') return { text: '失败', tone: 'danger' as const }
  if (s.lastStatus === 'skipped') return { text: '已跳过', tone: 'warning' as const }
  return { text: s.lastStatus, tone: 'neutral' as const }
}

type FormState = {
  name: string
  enterpriseId: string
  templateId: string
  frequency: ScheduleFrequency
  timeOfDay: string
  weekday: number
  intervalHours: number
}

export default function SchedulesPage() {
  const navigate = useNavigate()
  const [items, setItems] = useState<ScanSchedule[]>([])
  const [enterprises, setEnterprises] = useState<Enterprise[]>([])
  const [templates, setTemplates] = useState<Template[]>([])
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [actingId, setActingId] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<ScanSchedule | null>(null)
  const [deleting, setDeleting] = useState(false)

  const [sheetOpen, setSheetOpen] = useState(false)
  const [editing, setEditing] = useState<ScanSchedule | null>(null)
  const [form, setForm] = useState<FormState>({
    name: '',
    enterpriseId: '',
    templateId: '',
    frequency: 'daily',
    timeOfDay: '02:00',
    weekday: 1,
    intervalHours: 2,
  })
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')

  const load = useCallback(async (silent = false) => {
    if (!silent) setRefreshing(true)
    try {
      const [s, e, t] = await Promise.all([
        api<{ items: ScanSchedule[] }>('/api/schedules'),
        api<{ items: Enterprise[] }>('/api/enterprises'),
        api<{ items: Template[] }>('/api/templates'),
      ])
      setItems(s.items ?? [])
      setEnterprises(e.items ?? [])
      setTemplates(t.items ?? [])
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

  useEffect(() => {
    const timer = window.setInterval(() => void load(true), 20000)
    return () => window.clearInterval(timer)
  }, [load])

  const selectedEnterprise = useMemo(
    () => enterprises.find((e) => e.id === form.enterpriseId) ?? null,
    [enterprises, form.enterpriseId],
  )
  const selectedTemplate = useMemo(
    () => templates.find((t) => t.id === form.templateId) ?? null,
    [templates, form.templateId],
  )

  function openNew() {
    const firstEnt = enterprises.find((e) => (e.roots?.length ?? 0) > 0) ?? enterprises[0]
    const preferred = templates.find((t) => t.id === 'builtin-quick') ?? templates[0]
    setEditing(null)
    setForm({
      name: '',
      enterpriseId: firstEnt?.id ?? '',
      templateId: preferred?.id ?? '',
      frequency: 'daily',
      timeOfDay: '02:00',
      weekday: 1,
      intervalHours: 2,
    })
    setFormError('')
    setSheetOpen(true)
  }

  function openEdit(s: ScanSchedule) {
    setEditing(s)
    setForm({
      name: s.name,
      enterpriseId: s.enterpriseId,
      templateId: s.templateId,
      frequency: s.frequency,
      timeOfDay: s.timeOfDay || '02:00',
      weekday: s.weekday ?? 1,
      intervalHours: s.intervalHours || 2,
    })
    setFormError('')
    setSheetOpen(true)
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    setFormError('')
    if (!form.enterpriseId) return setFormError('请选择扫描企业')
    if (!form.templateId) return setFormError('请选择扫描模板')
    if (selectedEnterprise && (selectedEnterprise.roots?.length ?? 0) === 0) {
      return setFormError('该企业还没有根域名，请先在「资产 → 企业资产」中添加')
    }
    setSaving(true)
    try {
      const body = {
        name: form.name.trim(),
        enterpriseId: form.enterpriseId,
        templateId: form.templateId,
        frequency: form.frequency,
        timeOfDay: form.timeOfDay,
        weekday: form.weekday,
        intervalHours: form.intervalHours,
      }
      if (editing) {
        await api(`/api/schedules/${editing.id}`, { method: 'PUT', body })
        toast.success('计划任务已更新')
      } else {
        await api('/api/schedules', { method: 'POST', body })
        toast.success('计划任务已创建')
      }
      setSheetOpen(false)
      setEditing(null)
      await load()
    } catch (err) {
      setFormError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function toggle(s: ScanSchedule) {
    setActingId(s.id)
    try {
      await api(`/api/schedules/${s.id}/toggle`, { method: 'POST' })
      toast.success(s.enabled ? '计划任务已停用' : '计划任务已启用')
      await load(true)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setActingId('')
    }
  }

  async function runNow(s: ScanSchedule) {
    setActingId(s.id)
    try {
      const res = await api<{ taskId: string }>(`/api/schedules/${s.id}/run`, { method: 'POST' })
      toast.success('已创建扫描任务，正在打开详情')
      navigate(`/tasks?detail=${encodeURIComponent(res.taskId)}`)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setActingId('')
    }
  }

  async function performDelete() {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await api(`/api/schedules/${deleteTarget.id}`, { method: 'DELETE' })
      toast.success('计划任务已删除')
      setDeleteTarget(null)
      await load(true)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <div>
      <PageHeader
        eyebrow="AUTOMATION"
        title="计划任务"
        description="按企业定时发起资产扫描。每次执行时自动读取企业当前的根域名，新增根域名会纳入下一次扫描。"
        actions={
          <div className="flex items-center gap-2">
            <Button variant="outline" size="sm" onClick={() => void load()} disabled={refreshing}>
              <RefreshCw className={`size-3.5 ${refreshing ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button size="sm" onClick={openNew} disabled={enterprises.length === 0 || templates.length === 0}>
              <Plus className="size-4" />
              新建计划
            </Button>
          </div>
        }
      />

      <Section
        title="定时扫描"
        description={
          items.length
            ? `${items.filter((i) => i.enabled).length} 个启用中 · 共 ${items.length} 个计划 · 时间按服务器本地时区计算`
            : '时间按服务器本地时区计算'
        }
      >
        {loading ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-12 rounded-xl" />
            <Skeleton className="h-12 rounded-xl" />
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            icon={<CalendarClock className="size-5" />}
            title="还没有计划任务"
            description="创建一个计划任务，定时扫描指定企业下的全部根域名。"
            action={
              <Button size="sm" onClick={openNew}>
                <Plus className="size-4" />
                新建计划
              </Button>
            }
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1040px] text-left text-sm">
              <thead>
                <tr className="border-b border-border/60 text-xs text-muted-foreground">
                  <th className="px-4 py-2.5 font-medium">计划</th>
                  <th className="px-3 py-2.5 font-medium">企业 / 模板</th>
                  <th className="px-3 py-2.5 font-medium">执行规则</th>
                  <th className="px-3 py-2.5 font-medium">下次执行</th>
                  <th className="px-3 py-2.5 font-medium">上次执行</th>
                  <th className="px-3 py-2.5 font-medium">状态</th>
                  <th className="px-3 py-2.5 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody>
                {items.map((s) => {
                  const st = statusLabel(s)
                  return (
                    <tr key={s.id} className="border-b border-border/60 last:border-0 hover:bg-muted/30">
                      <td className="px-4 py-3">
                        <div className="font-medium">{s.name}</div>
                        {s.lastError && (
                          <div className="mt-0.5 max-w-[220px] truncate text-[11px] text-destructive" title={s.lastError}>
                            {s.lastError}
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-3">
                        <div className="flex items-center gap-1.5 text-[13px]">
                          <span className="font-medium">{s.enterpriseName || '企业已删除'}</span>
                        </div>
                        <div className="mt-0.5 text-[11px] text-muted-foreground">{s.templateName || s.templateId}</div>
                      </td>
                      <td className="px-3 py-3">
                        <div className="flex items-center gap-1.5 text-[12.5px]">
                          <Clock className="size-3.5 text-muted-foreground" />
                          {describeRule(s)}
                        </div>
                        <div className="mt-0.5 text-[11px] text-muted-foreground">
                          {FREQUENCY_LABEL[s.frequency]}
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        {s.enabled && s.nextRunAt ? (
                          <div>
                            <div className="text-[12.5px]">{formatDateTime(s.nextRunAt)}</div>
                            <div className="text-[11px] text-muted-foreground">{timeUntil(s.nextRunAt)}</div>
                          </div>
                        ) : (
                          <span className="text-xs text-muted-foreground">—</span>
                        )}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        {s.lastRunAt ? (
                          <div>
                            <div className="text-[12.5px]">{timeAgo(s.lastRunAt)}</div>
                            <div className="mt-0.5 flex items-center gap-1.5 text-[11px]">
                              <Badge tone={st.tone}>{st.text}</Badge>
                              {s.lastTaskId && (
                                <Link
                                  to={`/tasks?detail=${encodeURIComponent(s.lastTaskId)}`}
                                  className="text-primary hover:underline"
                                >
                                  查看任务
                                </Link>
                              )}
                            </div>
                          </div>
                        ) : (
                          <span className="text-xs text-muted-foreground">—</span>
                        )}
                      </td>
                      <td className="px-3 py-3">
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={actingId === s.id}
                          onClick={() => void toggle(s)}
                          title={s.enabled ? '停用计划' : '启用计划'}
                        >
                          {s.enabled ? (
                            <>
                              <Power className="size-3.5 text-emerald-600 dark:text-emerald-400" />
                              启用中
                            </>
                          ) : (
                            <>
                              <PowerOff className="size-3.5 text-muted-foreground" />
                              已停用
                            </>
                          )}
                        </Button>
                      </td>
                      <td className="px-3 py-3">
                        <div className="flex items-center justify-end gap-1">
                          <Button
                            variant="outline"
                            size="sm"
                            disabled={actingId === s.id}
                            onClick={() => void runNow(s)}
                            title="立即执行一次"
                          >
                            <Play className="size-3.5" />
                            立即执行
                          </Button>
                          <Button
                            variant="ghost"
                            size="iconSm"
                            onClick={() => openEdit(s)}
                            title="编辑"
                            aria-label={`编辑计划 ${s.name}`}
                          >
                            <Pencil className="size-3.5" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="iconSm"
                            onClick={() => setDeleteTarget(s)}
                            title="删除计划"
                            aria-label={`删除计划 ${s.name}`}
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

      <Sheet
        open={sheetOpen}
        onClose={() => setSheetOpen(false)}
        eyebrow={editing ? 'EDIT SCHEDULE' : 'NEW SCHEDULE'}
        title={editing ? '编辑计划任务' : '新建计划任务'}
        description="定时扫描一个企业当前的全部根域名；执行时自动生成一个普通的扫描任务。"
        widthClass="max-w-lg"
        footer={
          <>
            <Button variant="outline" onClick={() => setSheetOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="schedule-form" disabled={saving}>
              {saving && <Spinner className="size-3.5" />}
              {editing ? '保存修改' : '创建计划'}
            </Button>
          </>
        }
      >
        <form id="schedule-form" onSubmit={submit} className="space-y-4">
          <Field label="计划名称" hint="留空自动按企业命名">
            <Input
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder="例如：核心业务每日巡检"
              maxLength={100}
            />
          </Field>

          <Field label="扫描企业" required hint="每次执行时使用该企业当时登记的全部根域名">
            <Select
              aria-label="扫描企业"
              value={form.enterpriseId}
              onChange={(e) => setForm({ ...form, enterpriseId: e.target.value })}
            >
              <option value="">请选择企业</option>
              {enterprises.map((ent) => (
                <option key={ent.id} value={ent.id}>
                  {ent.name}（{ent.roots?.length ?? 0} 个根域名）
                </option>
              ))}
            </Select>
          </Field>

          {selectedEnterprise && (
            <div className="rounded-xl border border-border/70 bg-muted/30 p-3">
              <div className="flex items-center justify-between gap-2 text-xs">
                <span className="font-medium">当前根域名</span>
                <span className="text-muted-foreground">{selectedEnterprise.roots?.length ?? 0} 个</span>
              </div>
              {(selectedEnterprise.roots?.length ?? 0) === 0 ? (
                <p className="mt-2 text-xs text-amber-700 dark:text-amber-400">
                  该企业还没有根域名，请先到「资产 → 企业资产」中添加后再创建计划。
                </p>
              ) : (
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {selectedEnterprise.roots.map((r) => (
                    <Badge key={r.id} tone="primary" className="font-mono">
                      {r.rootDomain}
                    </Badge>
                  ))}
                </div>
              )}
            </div>
          )}

          <Field label="扫描模板" required>
            <Select
              aria-label="扫描模板"
              value={form.templateId}
              onChange={(e) => setForm({ ...form, templateId: e.target.value })}
            >
              <option value="">请选择模板</option>
              {templates.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                  {t.builtin ? '（内置）' : ''}
                </option>
              ))}
            </Select>
            {selectedTemplate && (
              <p className="mt-1 text-[11px] text-muted-foreground">
                {selectedTemplate.steps.map((s) => s.tool).join(' → ')}
              </p>
            )}
          </Field>

          <Field label="执行频率" required>
            <Select
              aria-label="执行频率"
              value={form.frequency}
              onChange={(e) =>
                setForm({ ...form, frequency: e.target.value as ScheduleFrequency })
              }
            >
              <option value="hourly">按小时间隔</option>
              <option value="daily">每天固定时间</option>
              <option value="weekly">每周固定时间</option>
            </Select>
          </Field>

          {form.frequency === 'hourly' ? (
            <Field label="间隔小时数" required hint="1–168 小时">
              <Input
                type="number"
                aria-label="间隔小时数"
                min={1}
                max={168}
                value={form.intervalHours}
                onChange={(e) => setForm({ ...form, intervalHours: Number(e.target.value) })}
              />
            </Field>
          ) : (
            <div className="grid gap-3 sm:grid-cols-2">
              {form.frequency === 'weekly' && (
                <Field label="星期">
                  <Select
                    aria-label="星期"
                    value={String(form.weekday)}
                    onChange={(e) => setForm({ ...form, weekday: Number(e.target.value) })}
                  >
                    {WEEKDAYS.map((d, i) => (
                      <option key={d} value={i}>
                        {d}
                      </option>
                    ))}
                  </Select>
                </Field>
              )}
              <Field label="执行时间" required hint="服务器本地时区">
                <Input
                  type="time"
                  aria-label="执行时间"
                  value={form.timeOfDay}
                  onChange={(e) => setForm({ ...form, timeOfDay: e.target.value })}
                />
              </Field>
            </div>
          )}

          <InfoNote>
            计划触发后会在任务列表生成「定时扫描 · 企业 · 时间」任务。若上一次计划任务还在运行，本轮会自动跳过并在状态里提示。
          </InfoNote>

          {formError && (
            <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {formError}
            </div>
          )}
        </form>
      </Sheet>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title={`删除计划「${deleteTarget?.name ?? ''}」？`}
        description="已创建的历史扫描任务会保留，但之后不会再自动扫描。"
        confirmLabel={deleting ? '删除中…' : '删除'}
        loading={deleting}
        onConfirm={() => void performDelete()}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  )
}

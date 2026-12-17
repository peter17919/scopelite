import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import {
  ChevronDown,
  ChevronUp,
  Copy,
  LayoutTemplate,
  Pencil,
  Plus,
  Trash2,
  Workflow,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, errorMessage } from '../lib/api'
import type { Dictionary, DictionaryResponse, ParamDef, Template, TemplateStep, ToolView } from '../lib/types'
import { formatParamValue } from '../lib/utils'
import { toolIcon } from '../lib/meta'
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
  Textarea,
} from '../components/ui'

interface DraftStep {
  tool: string
  params: Record<string, string>
}

function toDraftSteps(steps: TemplateStep[]): DraftStep[] {
  return steps.map((s) => ({
    tool: s.tool,
    params: Object.fromEntries(
      Object.entries(s.params ?? {}).map(([k, v]) => [k, typeof v === 'boolean' ? String(v) : String(v)]),
    ),
  }))
}

export default function TemplatesPage() {
  const [templates, setTemplates] = useState<Template[]>([])
  const [tools, setTools] = useState<ToolView[]>([])
  const [dicts, setDicts] = useState<Dictionary[]>([])
  const [loading, setLoading] = useState(true)

  const [editorOpen, setEditorOpen] = useState(false)
  const [editing, setEditing] = useState<Template | null>(null)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [draftSteps, setDraftSteps] = useState<DraftStep[]>([])
  const [editorError, setEditorError] = useState('')
  const [saving, setSaving] = useState(false)

  const [deleteTarget, setDeleteTarget] = useState<Template | null>(null)
  const [deleting, setDeleting] = useState(false)

  const load = useCallback(async () => {
    try {
      const [tplRes, toolRes, dictRes] = await Promise.all([
        api<{ items: Template[] }>('/api/templates'),
        api<{ items: ToolView[] }>('/api/tools'),
        api<DictionaryResponse>('/api/dictionaries'),
      ])
      setTemplates(tplRes.items ?? [])
      setTools(toolRes.items ?? [])
      setDicts([...(dictRes.builtin ?? []), ...(dictRes.items ?? [])])
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const toolByKey = useCallback((key: string) => tools.find((t) => t.key === key), [tools])
  const unusedTools = useMemo(
    () => tools.filter((t) => !draftSteps.some((s) => s.tool === t.key)),
    [tools, draftSteps],
  )

  function openCreate() {
    setEditing(null)
    setName('')
    setDescription('')
    setDraftSteps([])
    setEditorError('')
    setEditorOpen(true)
  }

  function openEdit(tpl: Template) {
    setEditing(tpl)
    setName(tpl.name)
    setDescription(tpl.description)
    setDraftSteps(toDraftSteps(tpl.steps))
    setEditorError('')
    setEditorOpen(true)
  }

  function duplicate(tpl: Template) {
    setEditing(null)
    setName(`${tpl.name} 副本`.slice(0, 60))
    setDescription(tpl.description)
    setDraftSteps(toDraftSteps(tpl.steps))
    setEditorError('')
    setEditorOpen(true)
  }

  function addStep(tool: string) {
    if (!tool) return
    setDraftSteps((prev) => [...prev, { tool, params: {} }])
  }

  function changeTool(index: number, tool: string) {
    setDraftSteps((prev) => prev.map((s, i) => (i === index ? { tool, params: {} } : s)))
  }

  function setParam(index: number, key: string, value: string) {
    setDraftSteps((prev) =>
      prev.map((s, i) => {
        if (i !== index) return s
        const params = { ...s.params }
        if (value === '') delete params[key]
        else params[key] = value
        return { ...s, params }
      }),
    )
  }

  function moveStep(index: number, delta: number) {
    setDraftSteps((prev) => {
      const target = index + delta
      if (target < 0 || target >= prev.length) return prev
      const next = [...prev]
      ;[next[index], next[target]] = [next[target], next[index]]
      return next
    })
  }

  function removeStep(index: number) {
    setDraftSteps((prev) => prev.filter((_, i) => i !== index))
  }

  function serializeSteps(): TemplateStep[] {
    return draftSteps.map((s) => {
      const def = toolByKey(s.tool)
      const params: Record<string, unknown> = {}
      for (const [k, v] of Object.entries(s.params)) {
        if (v === '') continue
        const schema = def?.schema.find((p) => p.key === k)
        if (schema?.type === 'number') {
          const n = Number(v)
          if (!Number.isFinite(n)) {
            throw new Error(`「${def?.name}」的 ${schema.label} 必须是数字`)
          }
          params[k] = n
        } else if (schema?.type === 'boolean') {
          params[k] = v === 'true'
        } else {
          params[k] = v
        }
      }
      return { tool: s.tool, params }
    })
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    setEditorError('')
    if (!name.trim()) {
      setEditorError('请输入模板名称')
      return
    }
    if (draftSteps.length === 0) {
      setEditorError('模板至少需要包含一个工具步骤')
      return
    }
    let steps: TemplateStep[]
    try {
      steps = serializeSteps()
    } catch (err) {
      setEditorError(errorMessage(err))
      return
    }
    setSaving(true)
    try {
      const body = { name: name.trim(), description: description.trim(), steps }
      if (editing) {
        await api(`/api/templates/${editing.id}`, { method: 'PUT', body })
        toast.success('模板已更新')
      } else {
        await api('/api/templates', { method: 'POST', body })
        toast.success('模板已创建')
      }
      setEditorOpen(false)
      await load()
    } catch (err) {
      setEditorError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function performDelete() {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await api(`/api/templates/${deleteTarget.id}`, { method: 'DELETE' })
      toast.success('模板已删除')
      setDeleteTarget(null)
      await load()
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  function overrideCount(step: TemplateStep): number {
    return Object.keys(step.params ?? {}).length
  }

  return (
    <div>
      <PageHeader
        eyebrow="TEMPLATES"
        title="扫描模板"
        description="把工具组合成可复用的扫描流程；参数留空时继承「工具配置」中的默认值。"
        actions={
          <Button onClick={openCreate}>
            <Plus className="size-4" />
            新建模板
          </Button>
        }
      />

      {loading ? (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-64 rounded-2xl" />
          ))}
        </div>
      ) : templates.length === 0 ? (
        <Section>
          <EmptyState
            icon={<LayoutTemplate className="size-5" />}
            title="还没有扫描模板"
            description="新建一个模板：选择要按顺序执行的工具，并为它们设置参数覆盖。"
            action={
              <Button size="sm" onClick={openCreate}>
                <Plus className="size-4" />
                新建模板
              </Button>
            }
          />
        </Section>
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {templates.map((tpl) => (
            <div key={tpl.id} className="flex flex-col rounded-2xl border border-border/70 bg-card p-5">
              <div className="flex items-start gap-3">
                <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <Workflow className="size-4.5" />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="truncate text-[15px] font-semibold tracking-tight">{tpl.name}</h3>
                    {tpl.builtin && <Badge tone="primary">内置</Badge>}
                  </div>
                  <p className="mt-1 line-clamp-2 min-h-8 text-xs leading-relaxed text-muted-foreground">
                    {tpl.description || '暂无描述'}
                  </p>
                </div>
              </div>

              <div className="mt-3 flex-1 space-y-1.5 border-t border-border/60 pt-3">
                {tpl.steps.map((step, i) => {
                  const def = toolByKey(step.tool)
                  const Icon = toolIcon(step.tool)
                  const overrides = overrideCount(step)
                  return (
                    <div key={`${step.tool}-${i}`} className="flex items-center gap-2 text-[13px]">
                      <span className="w-4 shrink-0 text-right font-mono text-[10px] text-muted-foreground">{i + 1}</span>
                      <Icon className="size-3.5 shrink-0 text-muted-foreground" />
                      <span className="min-w-0 flex-1 truncate">{def?.name ?? step.tool}</span>
                      {overrides > 0 && (
                        <span className="shrink-0 text-[10px] text-muted-foreground">覆盖 {overrides} 项</span>
                      )}
                    </div>
                  )
                })}
              </div>

              <div className="mt-4 flex items-center justify-between gap-2 border-t border-border/60 pt-3">
                <span className="text-[11px] text-muted-foreground">{tpl.steps.length} 个步骤</span>
                <div className="flex items-center gap-1">
                  <Button variant="ghost" size="sm" onClick={() => duplicate(tpl)}>
                    <Copy className="size-3.5" />
                    复制
                  </Button>
                  <Button variant="outline" size="sm" onClick={() => openEdit(tpl)}>
                    <Pencil className="size-3.5" />
                    编辑
                  </Button>
                  {!tpl.builtin && (
                    <Button
                      variant="ghost"
                      size="iconSm"
                      title="删除模板"
                      aria-label="删除模板"
                      onClick={() => setDeleteTarget(tpl)}
                    >
                      <Trash2 className="size-3.5" />
                    </Button>
                  )}
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      <Sheet
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        eyebrow="TEMPLATE"
        title={editing ? '编辑模板' : '新建模板'}
        description="按执行顺序组合工具；每个步骤可覆盖工具配置中的默认参数。"
        widthClass="max-w-2xl"
        footer={
          <>
            <Button variant="outline" onClick={() => setEditorOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="template-form" disabled={saving}>
              {saving && <Spinner className="size-3.5" />}
              {editing ? '保存修改' : '创建模板'}
            </Button>
          </>
        }
      >
        <form id="template-form" onSubmit={submit} className="space-y-4">
          {editing?.builtin && (
            <InfoNote>
              这是内置模板，可以直接修改；如果想保留原有流程，先点击卡片上的「复制」再编辑副本。
            </InfoNote>
          )}

          <Field label="模板名称" required>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="例如：生产环境快速巡检" maxLength={60} required />
          </Field>
          <Field label="模板描述">
            <Textarea
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="说明这个模板适合什么场景"
              className="min-h-16"
              maxLength={300}
            />
          </Field>

          <div>
            <div className="mb-2 flex items-center justify-between">
              <span className="text-xs font-medium text-muted-foreground">执行步骤</span>
              <span className="text-[11px] text-muted-foreground">{draftSteps.length} 步</span>
            </div>

            <div className="space-y-2.5">
              {draftSteps.map((step, i) => {
                const def = toolByKey(step.tool)
                const schema = def?.schema ?? []
                return (
                  <div key={`${step.tool}-${i}`} className="rounded-xl border border-border/70 bg-card p-3">
                    <div className="flex items-center gap-1.5">
                      <span className="flex size-6 shrink-0 items-center justify-center rounded-md bg-muted font-mono text-[11px] text-muted-foreground">
                        {i + 1}
                      </span>
                      <Select
                        value={step.tool}
                        onChange={(e) => changeTool(i, e.target.value)}
                        className="h-8 flex-1 text-[13px]"
                        aria-label={`步骤 ${i + 1} 的工具`}
                      >
                        {tools.map((t) => (
                          <option
                            key={t.key}
                            value={t.key}
                            disabled={draftSteps.some((s) => s.tool === t.key && s !== step)}
                          >
                            {t.moduleLabel} · {t.name}
                          </option>
                        ))}
                      </Select>
                      <Button
                        variant="ghost"
                        size="iconSm"
                        aria-label="上移步骤"
                        title="上移"
                        disabled={i === 0}
                        onClick={() => moveStep(i, -1)}
                      >
                        <ChevronUp className="size-3.5" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="iconSm"
                        aria-label="下移步骤"
                        title="下移"
                        disabled={i === draftSteps.length - 1}
                        onClick={() => moveStep(i, 1)}
                      >
                        <ChevronDown className="size-3.5" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="iconSm"
                        aria-label="移除步骤"
                        title="移除"
                        onClick={() => removeStep(i)}
                      >
                        <Trash2 className="size-3.5" />
                      </Button>
                    </div>

                    {def && schema.length > 0 && (
                      <div className="mt-3 grid gap-3 border-t border-border/60 pt-3 sm:grid-cols-2">
                        {schema.map((param) => (
                          <ParamOverrideField
                            key={param.key}
                            param={param}
                            dicts={dicts}
                            value={step.params[param.key] ?? ''}
                            inherited={def.values[param.key] ?? param.default}
                            onChange={(v) => setParam(i, param.key, v)}
                          />
                        ))}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>

            <div className="mt-3 flex items-center gap-2">
              <Select
                value=""
                onChange={(e) => addStep(e.target.value)}
                disabled={unusedTools.length === 0}
                className="h-8 flex-1 text-[13px]"
                aria-label="添加工具步骤"
              >
                <option value="">
                  {unusedTools.length === 0 ? '所有工具都已加入模板' : '+ 添加工具步骤…'}
                </option>
                {unusedTools.map((t) => (
                  <option key={t.key} value={t.key}>
                    {t.moduleLabel} · {t.name}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          {editorError && (
            <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {editorError}
            </div>
          )}
        </form>
      </Sheet>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title={`删除模板「${deleteTarget?.name ?? ''}」？`}
        description="删除后引用它的历史任务仍可查看，但不能再用于创建新任务。"
        loading={deleting}
        onConfirm={() => void performDelete()}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  )
}

function ParamOverrideField({
  param,
  dicts,
  value,
  inherited,
  onChange,
}: {
  param: ParamDef
  dicts: Dictionary[]
  value: string
  inherited: unknown
  onChange: (value: string) => void
}) {
  const inheritedLabel =
    param.type === 'dict'
      ? `继承：${dicts.find((d) => d.id === inherited)?.name ?? formatParamValue(inherited)}`
      : `继承：${formatParamValue(inherited)}`
  const inheritLabel = inheritedLabel
  if (param.type === 'dict') {
    return (
      <Field label={param.label} hint={param.help}>
        <Select value={value} onChange={(e) => onChange(e.target.value)} className="h-8 text-[13px]">
          <option value="">{inheritLabel}</option>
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
  if (param.type === 'boolean') {
    return (
      <Field label={param.label} hint={param.help}>
        <Select value={value} onChange={(e) => onChange(e.target.value)} className="h-8 text-[13px]">
          <option value="">{inheritLabel}</option>
          <option value="true">开启</option>
          <option value="false">关闭</option>
        </Select>
      </Field>
    )
  }
  if (param.type === 'select') {
    return (
      <Field label={param.label} hint={param.help}>
        <Select value={value} onChange={(e) => onChange(e.target.value)} className="h-8 text-[13px]">
          <option value="">{inheritLabel}</option>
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
      <Field label={param.label} hint={param.help} className="sm:col-span-2">
        <Textarea
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={inheritLabel}
          className="min-h-16 font-mono text-[12px]"
        />
      </Field>
    )
  }
  return (
    <Field label={param.label} hint={param.help}>
      <Input
        type={param.type === 'number' ? 'number' : 'text'}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={inheritLabel}
        className="h-8 font-mono text-[12px]"
        step={param.type === 'number' ? 'any' : undefined}
      />
    </Field>
  )
}

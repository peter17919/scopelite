import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Activity,
  ChevronRight,
  LayoutTemplate,
  Network,
  Plus,
  Radar,
  Wrench,
} from 'lucide-react'
import { api, errorMessage } from '../lib/api'
import type { Asset, Overview, Task } from '../lib/types'
import { ASSET_TYPES, assetTypeMeta } from '../lib/meta'
import { formatDateTime, timeAgo } from '../lib/utils'
import { PageHeader, Section, StatCard, EmptyState } from '../components/layout'
import { TaskStatusBadge } from '../components/badges'
import { Button, Progress, Skeleton } from '../components/ui'

function TaskRow({ task, onClick }: { task: Task; onClick: () => void }) {
  return (
    <tr className="cursor-pointer border-b border-border/60 transition-colors last:border-0 hover:bg-muted/40" onClick={onClick}>
      <td className="px-4 py-2.5">
        <div className="max-w-[260px] truncate text-sm font-medium">{task.name}</div>
        <div className="mt-0.5 text-xs text-muted-foreground">{task.templateName || '—'}</div>
      </td>
      <td className="px-4 py-2.5">
        <TaskStatusBadge status={task.status} />
      </td>
      <td className="px-4 py-2.5">
        <div className="flex items-center gap-2">
          <Progress value={task.progress} className="w-20" />
          <span className="w-8 text-right font-mono text-xs text-muted-foreground tabular-nums">{task.progress}%</span>
        </div>
      </td>
      <td className="px-4 py-2.5 font-mono text-xs tabular-nums">{task.assetCount}</td>
      <td className="px-4 py-2.5 text-xs whitespace-nowrap text-muted-foreground">{timeAgo(task.createdAt)}</td>
      <td className="px-2 py-2.5 text-muted-foreground">
        <ChevronRight className="size-4" />
      </td>
    </tr>
  )
}

function RecentAssetRow({ asset, onClick }: { asset: Asset; onClick: () => void }) {
  const meta = assetTypeMeta(asset.type)
  const Icon = meta.icon
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex w-full items-center gap-2.5 border-b border-border/60 px-4 py-2.5 text-left transition-colors last:border-0 hover:bg-muted/40"
    >
      <span className="flex size-7 shrink-0 items-center justify-center rounded-lg border border-border/60 bg-muted/40">
        <Icon className="size-3.5 text-muted-foreground" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate font-mono text-[12.5px]">{asset.value}</span>
        <span className="mt-0.5 flex items-center gap-1.5 text-[11px] text-muted-foreground">
          {meta.label}
          {asset.title ? <span className="truncate">· {asset.title}</span> : null}
        </span>
      </span>
      <span className="shrink-0 text-[11px] whitespace-nowrap text-muted-foreground">{timeAgo(asset.updatedAt)}</span>
    </button>
  )
}

export default function DashboardPage() {
  const navigate = useNavigate()
  const [data, setData] = useState<Overview | null>(null)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    try {
      setData(await api<Overview>('/api/overview'))
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    }
  }, [])

  useEffect(() => {
    void load()
    const timer = window.setInterval(load, 8000)
    return () => window.clearInterval(timer)
  }, [load])

  if (!data) {
    return (
      <div>
        <PageHeader eyebrow="OVERVIEW" title="总览" description="观察资产发现与扫描任务的运行态势。" />
        {error ? (
          <div className="rounded-2xl border border-destructive/25 bg-destructive/5 p-4 text-sm text-destructive">
            {error}{' '}
            <button type="button" className="underline" onClick={() => void load()}>
              重试
            </button>
          </div>
        ) : (
          <div className="space-y-4">
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
              {[0, 1, 2, 3].map((i) => (
                <Skeleton key={i} className="h-[104px] rounded-2xl" />
              ))}
            </div>
            <Skeleton className="h-64 rounded-2xl" />
          </div>
        )}
      </div>
    )
  }

  const maxType = Math.max(1, ...ASSET_TYPES.map((t) => data.assetByType[t] ?? 0))
  const dailyMax = Math.max(1, ...data.daily.map((d) => d.count))
  const newThisWeek = data.daily.reduce((sum, d) => sum + d.count, 0)
  const typeCount = (t: string) => data.assetByType[t] ?? 0

  return (
    <div>
      <PageHeader
        eyebrow="OVERVIEW"
        title="总览"
        description="观察资产发现与扫描任务的运行态势。"
        actions={
          <Button onClick={() => navigate('/tasks?new=1')}>
            <Plus className="size-4" />
            新建扫描任务
          </Button>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="资产总量"
          value={data.assetTotal}
          tone="primary"
          icon={<Network className="size-4" />}
          hint={`${typeCount('domain')} 域名 · ${typeCount('ip')} IP · ${typeCount('service')} 端口 · ${typeCount('url')} 站点`}
        />
        <StatCard
          label="运行中任务"
          value={data.taskRunning}
          tone="warning"
          icon={<Activity className="size-4" />}
          hint={`共 ${data.taskTotal} 个任务，${data.taskDone} 个已完成`}
        />
        <StatCard
          label="扫描模板"
          value={data.templateCount}
          icon={<LayoutTemplate className="size-4" />}
          hint="可复用的扫描流程"
        />
        <StatCard
          label="启用工具"
          value={`${data.toolEnabled} / ${data.toolTotal}`}
          tone="positive"
          icon={<Wrench className="size-4" />}
          hint="内置扫描工具配置"
        />
      </div>

      <div className="mt-4 grid gap-4 xl:grid-cols-3">
        <Section
          className="xl:col-span-2"
          title="最近任务"
          description="最新创建或更新的扫描任务"
          actions={
            <Button variant="ghost" size="sm" onClick={() => navigate('/tasks')}>
              全部任务
              <ChevronRight className="size-3.5" />
            </Button>
          }
        >
          {data.recentTasks.length === 0 ? (
            <EmptyState
              icon={<Radar className="size-5" />}
              title="还没有扫描任务"
              description="从一个域名或 IP 开始，几分钟内就能看到资产沉淀。"
              action={
                <Button size="sm" onClick={() => navigate('/tasks?new=1')}>
                  <Plus className="size-3.5" />
                  新建扫描任务
                </Button>
              }
            />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead>
                  <tr className="border-b border-border/60 text-xs text-muted-foreground">
                    <th className="px-4 py-2 font-medium">任务</th>
                    <th className="px-4 py-2 font-medium">状态</th>
                    <th className="px-4 py-2 font-medium">进度</th>
                    <th className="px-4 py-2 font-medium">发现</th>
                    <th className="px-4 py-2 font-medium">创建时间</th>
                    <th className="w-8 px-2 py-2" />
                  </tr>
                </thead>
                <tbody>
                  {data.recentTasks.map((task) => (
                    <TaskRow key={task.id} task={task} onClick={() => navigate(`/tasks?detail=${task.id}`)} />
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Section>

        <Section title="资产分布" description="按资产类型统计">
          {data.assetTotal === 0 ? (
            <EmptyState icon={<Network className="size-5" />} title="暂无资产" description="扫描或手动添加后会在这里看到分布。" />
          ) : (
            <div className="space-y-4 px-4 py-4">
              {ASSET_TYPES.map((type) => {
                const meta = assetTypeMeta(type)
                const Icon = meta.icon
                const count = typeCount(type)
                return (
                  <div key={type}>
                    <div className="mb-1.5 flex items-center justify-between gap-2">
                      <span className="flex items-center gap-2 text-sm">
                        <Icon className={`size-3.5 ${meta.color}`} />
                        {meta.label}
                      </span>
                      <span className="font-mono text-sm font-medium tabular-nums">{count}</span>
                    </div>
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                      <div
                        className={`h-full rounded-full ${meta.bar} transition-[width] duration-500`}
                        style={{ width: count === 0 ? '0%' : `${Math.max(3, Math.round((count / maxType) * 100))}%` }}
                      />
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </Section>
      </div>

      <div className="mt-4 grid gap-4 xl:grid-cols-3">
        <Section
          className="xl:col-span-2"
          title="近 7 天新增资产"
          description={`共 ${newThisWeek} 个新资产入库`}
        >
          <div className="flex h-44 items-end gap-2 px-4 pt-4 pb-3 sm:gap-3">
            {data.daily.map((d) => (
              <div key={d.date} className="flex min-w-0 flex-1 flex-col items-center justify-end gap-1.5" title={`${d.date} · ${d.count}`}>
                <span className="font-mono text-[11px] text-muted-foreground tabular-nums">{d.count}</span>
                <div className="flex h-24 w-full items-end justify-center">
                  <div
                    className="w-full max-w-10 rounded-t-md bg-gradient-to-t from-primary/80 to-primary/35 transition-[height] duration-500"
                    style={{ height: `${Math.max(d.count > 0 ? 6 : 2, Math.round((d.count / dailyMax) * 100))}%` }}
                  />
                </div>
                <span className="font-mono text-[10px] text-muted-foreground tabular-nums">{d.date.slice(5).replace('-', '/')}</span>
              </div>
            ))}
          </div>
        </Section>

        <Section
          title="最近发现"
          description="最近更新的资产"
          actions={
            <Button variant="ghost" size="sm" onClick={() => navigate('/assets')}>
              全部资产
              <ChevronRight className="size-3.5" />
            </Button>
          }
        >
          {data.recentAssets.length === 0 ? (
            <EmptyState icon={<Network className="size-5" />} title="暂无资产" description="扫描完成后，新资产会第一时间出现在这里。" />
          ) : (
            <div>
              {data.recentAssets.map((asset) => (
                <RecentAssetRow key={asset.id} asset={asset} onClick={() => navigate(`/assets?view=flat&detail=${asset.id}`)} />
              ))}
            </div>
          )}
        </Section>
      </div>

      <p className="mt-6 text-center text-[11px] text-muted-foreground/70">
        数据更新于 {formatDateTime(new Date().toISOString())} · 每 8 秒自动刷新
      </p>
    </div>
  )
}

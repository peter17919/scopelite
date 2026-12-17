import type { AssetType } from '../lib/types'
import { ASSET_TYPE_META, TASK_STATUS_META } from '../lib/meta'
import { cn } from '../lib/utils'
import { Badge } from './ui'

export function AssetTypeBadge({ type, className }: { type: AssetType | string; className?: string }) {
  const meta = ASSET_TYPE_META[type as AssetType]
  if (!meta) return <Badge className={className}>{type}</Badge>
  const Icon = meta.icon
  return (
    <Badge tone={meta.tone} className={className}>
      <Icon className="size-3" />
      {meta.label}
    </Badge>
  )
}

export function TaskStatusBadge({ status }: { status: string }) {
  const meta = TASK_STATUS_META[status] ?? { label: status, tone: 'neutral' as const, icon: null }
  const Icon = meta.icon
  return (
    <Badge tone={meta.tone}>
      {Icon && <Icon className={cn('size-3', meta.spin && 'animate-spin')} />}
      {meta.label}
    </Badge>
  )
}

export function StatusCodeBadge({ code }: { code?: number }) {
  if (!code) return null
  const tone = code >= 500 ? 'danger' : code >= 400 ? 'warning' : code >= 300 ? 'neutral' : 'success'
  return <Badge tone={tone}>{code}</Badge>
}

import {
  Activity,
  CircleCheck,
  CircleDot,
  CircleX,
  Clock3,
  Globe,
  Link2,
  Network,
  Radar,
  Server,
  ShieldQuestion,
  Square,
  Wrench,
  type LucideIcon,
} from 'lucide-react'
import type { AssetType } from './types'

export type Tone = 'neutral' | 'primary' | 'success' | 'warning' | 'danger' | 'violet' | 'cyan'

export interface AssetTypeMeta {
  label: string
  plural: string
  icon: LucideIcon
  tone: Tone
  /** tailwind class for little dots/bars */
  color: string
  bar: string
}

export const ASSET_TYPES: AssetType[] = ['domain', 'ip', 'service', 'url']

export const ASSET_TYPE_META: Record<AssetType, AssetTypeMeta> = {
  domain: {
    label: '域名',
    plural: '域名',
    icon: Globe,
    tone: 'primary',
    color: 'text-sky-600 dark:text-sky-400',
    bar: 'bg-sky-500/80',
  },
  ip: {
    label: 'IP',
    plural: 'IP 地址',
    icon: Network,
    tone: 'violet',
    color: 'text-violet-600 dark:text-violet-400',
    bar: 'bg-violet-500/80',
  },
  service: {
    label: '端口服务',
    plural: '端口服务',
    icon: Server,
    tone: 'warning',
    color: 'text-amber-600 dark:text-amber-400',
    bar: 'bg-amber-500/80',
  },
  url: {
    label: 'Web 站点',
    plural: 'Web 站点',
    icon: Link2,
    tone: 'success',
    color: 'text-emerald-600 dark:text-emerald-400',
    bar: 'bg-emerald-500/80',
  },
}

export function assetTypeMeta(type: string): AssetTypeMeta {
  return ASSET_TYPE_META[type as AssetType] ?? {
    label: type || '未知',
    plural: type || '未知',
    icon: ShieldQuestion,
    tone: 'neutral',
    color: 'text-muted-foreground',
    bar: 'bg-muted-foreground/50',
  }
}

export const TASK_STATUS_META: Record<string, { label: string; tone: Tone; icon: LucideIcon; spin?: boolean }> = {
  pending: { label: '排队中', tone: 'neutral', icon: Clock3 },
  running: { label: '扫描中', tone: 'primary', icon: Activity, spin: true },
  done: { label: '已完成', tone: 'success', icon: CircleCheck },
  stopped: { label: '已停止', tone: 'neutral', icon: Square },
  failed: { label: '失败', tone: 'danger', icon: CircleX },
}

export function taskStatusMeta(status: string) {
  return TASK_STATUS_META[status] ?? { label: status, tone: 'neutral' as Tone, icon: CircleDot }
}

export const STEP_STATUS_LABEL: Record<string, string> = {
  pending: '等待中',
  running: '执行中',
  done: '完成',
  skipped: '已跳过',
  failed: '失败',
  stopped: '已停止',
}

export const MODULE_ICON: Record<string, LucideIcon> = {
  discover: Radar,
  portscan: Wrench,
  web: Globe,
}

export function moduleIcon(module: string): LucideIcon {
  return MODULE_ICON[module] ?? CircleDot
}

export const TOOL_ICON: Record<string, LucideIcon> = {
  'dns-resolve': Radar,
  'subdomain-brute': Globe,
  'tcp-connect': Wrench,
  'http-probe': Link2,
  'dir-probe': Network,
}

export function toolIcon(key: string): LucideIcon {
  return TOOL_ICON[key] ?? Wrench
}

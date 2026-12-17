import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function formatDateTime(value?: string): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function timeAgo(value?: string): string {
  if (!value) return '—'
  const t = new Date(value).getTime()
  if (Number.isNaN(t)) return value
  const diff = Date.now() - t
  if (diff < 0) return '刚刚'
  const min = Math.floor(diff / 60000)
  if (min < 1) return '刚刚'
  if (min < 60) return `${min} 分钟前`
  const h = Math.floor(min / 60)
  if (h < 24) return `${h} 小时前`
  const d = Math.floor(h / 24)
  if (d < 30) return `${d} 天前`
  return formatDateTime(value)
}

/** Human-readable time until a future timestamp (for scheduled jobs). */
export function timeUntil(value?: string): string {
  if (!value) return '—'
  const diff = new Date(value).getTime() - Date.now()
  if (Number.isNaN(diff)) return value
  if (diff <= 0) return '即将执行'
  const min = Math.floor(diff / 60000)
  if (min < 1) return '即将执行'
  if (min < 60) return `${min} 分钟后`
  const h = Math.floor(min / 60)
  if (h < 24) return `${h} 小时后`
  const d = Math.floor(h / 24)
  if (d < 30) return `${d} 天后`
  return formatDateTime(value)
}

export function formatDuration(start?: string, end?: string): string {
  if (!start) return '—'
  const s = new Date(start).getTime()
  const e = end ? new Date(end).getTime() : Date.now()
  if (Number.isNaN(s) || Number.isNaN(e)) return '—'
  const sec = Math.max(0, Math.floor((e - s) / 1000))
  if (sec < 60) return `${sec} 秒`
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min} 分 ${sec % 60} 秒`
  return `${Math.floor(min / 60)} 时 ${min % 60} 分`
}

export function truncate(text: string, max = 60): string {
  if (text.length <= max) return text
  return text.slice(0, max - 1) + '…'
}

export function formatParamValue(value: unknown): string {
  if (typeof value === 'boolean') return value ? '开启' : '关闭'
  if (value === null || value === undefined) return '—'
  return String(value)
}

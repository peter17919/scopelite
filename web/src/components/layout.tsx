import type { ReactNode } from 'react'
import { cn } from '../lib/utils'

export function PageHeader({
  eyebrow,
  title,
  description,
  actions,
}: {
  eyebrow?: ReactNode
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
}) {
  return (
    <div className="flex flex-col gap-3 pb-5 sm:flex-row sm:items-end sm:justify-between sm:gap-6">
      <div className="min-w-0 space-y-1.5">
        {eyebrow && (
          <div className="text-[10px] font-medium tracking-[0.22em] text-muted-foreground/80 uppercase">
            {eyebrow}
          </div>
        )}
        <h1 className="truncate text-xl font-semibold tracking-tight sm:text-2xl">{title}</h1>
        {description && (
          <p className="max-w-3xl text-sm leading-relaxed text-muted-foreground">{description}</p>
        )}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

export function Section({
  title,
  description,
  actions,
  children,
  className,
  bodyClassName,
}: {
  title?: ReactNode
  description?: ReactNode
  actions?: ReactNode
  children: ReactNode
  className?: string
  bodyClassName?: string
}) {
  return (
    <section className={cn('overflow-hidden rounded-2xl border border-border/70 bg-card', className)}>
      {(title || actions) && (
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border/60 bg-muted/25 px-4 py-3">
          <div className="min-w-0">
            {title && <h2 className="truncate text-sm font-medium">{title}</h2>}
            {description && <p className="mt-0.5 truncate text-xs text-muted-foreground">{description}</p>}
          </div>
          {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
        </header>
      )}
      <div className={bodyClassName}>{children}</div>
    </section>
  )
}

type StatTone = 'default' | 'positive' | 'primary' | 'warning' | 'danger'

const statRing: Record<StatTone, string> = {
  default: 'border-border/70',
  positive: 'border-emerald-500/30',
  primary: 'border-primary/25',
  warning: 'border-amber-500/30',
  danger: 'border-destructive/30',
}

const statIcon: Record<StatTone, string> = {
  default: 'bg-muted/70 text-muted-foreground',
  positive: 'bg-emerald-500/12 text-emerald-600 dark:text-emerald-400',
  primary: 'bg-primary/10 text-primary',
  warning: 'bg-amber-500/12 text-amber-600 dark:text-amber-400',
  danger: 'bg-destructive/10 text-destructive',
}

export function StatCard({
  label,
  value,
  hint,
  icon,
  tone = 'default',
}: {
  label: ReactNode
  value: ReactNode
  hint?: ReactNode
  icon?: ReactNode
  tone?: StatTone
}) {
  return (
    <div className={cn('rounded-2xl border bg-card p-4', statRing[tone])}>
      <div className="flex items-start justify-between gap-3">
        <span className="text-xs font-medium text-muted-foreground">{label}</span>
        {icon && (
          <span className={cn('flex size-7 shrink-0 items-center justify-center rounded-lg', statIcon[tone])}>
            {icon}
          </span>
        )}
      </div>
      <div className="mt-2 font-mono text-2xl font-semibold tracking-tight tabular-nums">{value}</div>
      {hint && <div className="mt-1 text-xs text-muted-foreground">{hint}</div>}
    </div>
  )
}

export function EmptyState({
  icon,
  title,
  description,
  action,
  className,
}: {
  icon?: ReactNode
  title: ReactNode
  description?: ReactNode
  action?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-col items-center justify-center px-4 py-14 text-center', className)}>
      {icon && (
        <div className="mb-3 flex size-11 items-center justify-center rounded-xl border border-border/70 bg-muted/50 text-muted-foreground">
          {icon}
        </div>
      )}
      <div className="text-sm font-medium">{title}</div>
      {description && <div className="mt-1 max-w-sm text-xs leading-relaxed text-muted-foreground">{description}</div>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  )
}

export function InfoNote({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div
      className={cn(
        'rounded-xl border border-border/70 bg-muted/30 px-3.5 py-2.5 text-xs leading-relaxed text-muted-foreground',
        className,
      )}
    >
      {children}
    </div>
  )
}

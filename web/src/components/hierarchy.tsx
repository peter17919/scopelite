import type { ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import { ArrowRight, ChevronRight, ChevronsUpDown, Globe, Network } from 'lucide-react'
import type { HierarchyRoot, IPNode, PortNode, SubdomainNode, URLNode } from '../lib/types'
import { cn } from '../lib/utils'
import { Badge } from './ui'
import { StatusCodeBadge } from './badges'

function useOpenAsset() {
  const navigate = useNavigate()
  return (id?: string) => {
    if (id) navigate(`/assets?view=flat&detail=${id}`)
  }
}

// ---------------------------------------------------------------------------
// Tree view: subdomain → IP → port → service → URL
// ---------------------------------------------------------------------------

/**
 * Tree for one root domain. `showSubdomains === false` hides every non-apex
 * node so the card only shows the root domain itself (the apex row stays
 * visible and keeps its own IP / port details collapsible).
 */
export function RootTree({
  root,
  showSubdomains = true,
  onExpandSubdomains,
}: {
  root: HierarchyRoot
  showSubdomains?: boolean
  onExpandSubdomains?: () => void
}) {
  const visible = showSubdomains ? root.subdomains : root.subdomains.filter((sub) => sub.apex)
  const hiddenCount = root.subdomains.length - visible.length
  return (
    <div className="space-y-0.5">
      {visible.map((sub) => (
        // Every node starts collapsed — including the apex/root row.
        <SubdomainBlock key={sub.host} sub={sub} defaultOpen={false} />
      ))}
      {hiddenCount > 0 && (
        <button
          type="button"
          onClick={onExpandSubdomains}
          className="ml-2 mt-1 inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-[11px] text-muted-foreground transition-colors hover:bg-muted/50 hover:text-foreground"
        >
          <ChevronsUpDown className="size-3" />
          已收起 {hiddenCount} 个子域名，点击展开
        </button>
      )}
    </div>
  )
}

function SubdomainBlock({ sub, defaultOpen }: { sub: SubdomainNode; defaultOpen: boolean }) {
  const openAsset = useOpenAsset()
  return (
    <details open={defaultOpen} className="group/sub">
      <summary className="flex cursor-pointer list-none items-center gap-2 rounded-lg px-2 py-1.5 transition-colors hover:bg-muted/40 [&::-webkit-details-marker]:hidden">
        <ChevronRight className="size-3.5 shrink-0 text-muted-foreground transition-transform group-open/sub:rotate-90" />
        <span className="min-w-0 font-mono text-[13px] font-medium break-all">{sub.host}</span>
        {sub.apex ? <Badge tone="primary">根域名</Badge> : <Badge>子域名</Badge>}
        <span className="ml-auto shrink-0 text-[11px] text-muted-foreground">{sub.ips.length} IP</span>
        {sub.assetId && (
          <button
            type="button"
            title="查看域名资产详情"
            aria-label="查看域名资产详情"
            className="shrink-0 rounded px-1 text-[11px] text-primary hover:underline"
            onClick={(e) => {
              e.preventDefault()
              e.stopPropagation()
              openAsset(sub.assetId)
            }}
          >
            详情
          </button>
        )}
      </summary>

      <div className="ml-3.5 border-l border-border/70 pb-1 pl-4">
        {sub.ips.length === 0 ? (
          <p className="py-1.5 text-xs text-muted-foreground">未解析到 IP</p>
        ) : (
          sub.ips.map((ip) => <IPBlock key={ip.ip} ip={ip} />)
        )}
      </div>
    </details>
  )
}

function IPBlock({ ip }: { ip: IPNode }) {
  const openAsset = useOpenAsset()
  return (
    <div className="py-1.5">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Network className="size-3.5 text-muted-foreground" />
        <span className="font-mono text-[13px]">{ip.ip}</span>
        {ip.private && <Badge>内网</Badge>}
        <span className="text-[11px] text-muted-foreground">
          {ip.ports.length > 0 ? `${ip.ports.length} 个端口` : '未发现开放端口'}
        </span>
        {ip.assetId && (
          <button
            type="button"
            className="text-[11px] text-primary hover:underline"
            onClick={() => openAsset(ip.assetId)}
          >
            详情
          </button>
        )}
      </div>

      {ip.ports.length > 0 && (
        <div className="mt-1.5 ml-1.5 space-y-2 border-l border-border/60 pl-4">
          {ip.ports.map((port) => (
            <PortBlock key={port.port} port={port} />
          ))}
        </div>
      )}
    </div>
  )
}

function PortBlock({ port }: { port: PortNode }) {
  return (
    <div className="rounded-xl border border-border/60 bg-muted/20 px-3 py-2">
      <div className="flex flex-wrap items-center gap-2">
        <Badge tone="warning" className="font-mono">
          {port.port}/{port.protocol}
        </Badge>
        <span className="text-muted-foreground">→</span>
        {port.services.length === 0 ? (
          <span className="text-[11px] text-muted-foreground">未知服务</span>
        ) : (
          port.services.map((service) => (
            <Badge key={`${service.name}-${service.scheme ?? ''}`} tone="primary">
              {service.name}
            </Badge>
          ))
        )}
      </div>

      {port.services.some((s) => s.urls.length > 0) && (
        <div className="mt-2 space-y-1.5">
          {port.services.map((service) =>
            service.urls.map((url) => <URLRow key={url.id} url={url} />),
          )}
        </div>
      )}
    </div>
  )
}

function URLRow({ url }: { url: URLNode }) {
  const openAsset = useOpenAsset()
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[12px]">
      <StatusCodeBadge code={url.statusCode} />
      <button
        type="button"
        onClick={() => openAsset(url.id)}
        title="查看 URL 资产详情"
        className="font-mono text-[11.5px] break-all text-foreground hover:text-primary hover:underline"
      >
        {url.value}
      </button>
      {url.title && <span className="text-[11px] text-muted-foreground">· {url.title}</span>}
      {(url.tech ?? []).slice(0, 3).map((t) => (
        <Badge key={t}>{t}</Badge>
      ))}
    </div>
  )
}

// ---------------------------------------------------------------------------
// Chain view: one connected "string" per service / URL
// ---------------------------------------------------------------------------

function ChainPill({
  children,
  assetId,
  className,
  title,
}: {
  children: ReactNode
  assetId?: string
  className?: string
  title?: string
}) {
  const openAsset = useOpenAsset()
  const base = 'inline-flex items-center gap-1.5 rounded-lg border px-2 py-1 text-xs'
  if (assetId) {
    return (
      <button
        type="button"
        title={title ?? '查看资产详情'}
        onClick={() => openAsset(assetId)}
        className={cn(base, 'border-border/70 bg-card transition-colors hover:border-primary/40 hover:text-primary', className)}
      >
        {children}
      </button>
    )
  }
  return <span className={cn(base, 'border-border/70 bg-card', className)}>{children}</span>
}

function ChainArrow() {
  return <ArrowRight aria-hidden className="size-3.5 shrink-0 text-muted-foreground/60" />
}

export function RootChain({ root }: { root: HierarchyRoot }) {
  const rows: ReactNode[] = []

  for (const sub of root.subdomains) {
    const subPill = (
      <ChainPill key="sub" assetId={sub.assetId} title="查看域名资产详情" className="font-mono">
        <Globe className="size-3.5 text-sky-500" />
        {sub.host}
        {sub.apex && <span className="text-[10px] text-muted-foreground">apex</span>}
      </ChainPill>
    )

    if (sub.ips.length === 0) {
      rows.push(
        <div key={`${sub.host}-none`} className="flex flex-wrap items-center gap-1.5 rounded-xl border border-border/60 bg-card/60 px-3 py-2">
          {subPill}
          <ChainArrow />
          <span className="text-[11px] text-muted-foreground">未解析到 IP</span>
        </div>,
      )
      continue
    }

    for (const ip of sub.ips) {
      const ipPill = (
        <ChainPill key="ip" assetId={ip.assetId} className="font-mono">
          <Network className="size-3.5 text-violet-500" />
          {ip.ip}
          {ip.private && <span className="text-[10px] text-muted-foreground">内网</span>}
        </ChainPill>
      )

      if (ip.ports.length === 0) {
        rows.push(
          <div key={`${sub.host}-${ip.ip}-none`} className="flex flex-wrap items-center gap-1.5 rounded-xl border border-border/60 bg-card/60 px-3 py-2">
            {subPill}
            <ChainArrow />
            {ipPill}
            <ChainArrow />
            <span className="text-[11px] text-muted-foreground">未发现开放端口</span>
          </div>,
        )
        continue
      }

      for (const port of ip.ports) {
        for (const service of port.services) {
          const head = (
            <>
              {subPill}
              <ChainArrow />
              {ipPill}
              <ChainArrow />
              <ChainPill key="port" assetId={service.assetId} className="font-mono">
                <span className="rounded bg-amber-500/12 px-1 py-0.5 text-[11px] text-amber-700 dark:text-amber-400">
                  {port.port}/{port.protocol}
                </span>
              </ChainPill>
              <ChainArrow />
              <ChainPill key="svc" assetId={service.assetId} className="font-medium">
                {service.name}
              </ChainPill>
            </>
          )

          if (service.urls.length === 0) {
            rows.push(
              <div key={`${sub.host}|${ip.ip}|${port.port}|${service.name}|none`} className="flex flex-wrap items-center gap-1.5 rounded-xl border border-border/60 bg-card/60 px-3 py-2">
                {head}
              </div>,
            )
            continue
          }

          for (const url of service.urls) {
            rows.push(
              <div key={`${sub.host}|${ip.ip}|${port.port}|${service.name}|${url.id}`} className="flex flex-wrap items-center gap-1.5 rounded-xl border border-border/60 bg-card/60 px-3 py-2">
                {head}
                <ChainArrow />
                <StatusCodeBadge code={url.statusCode} />
                <ChainPill assetId={url.id} className="font-mono text-[11.5px]">
                  {url.value}
                </ChainPill>
                {url.title && <span className="max-w-[280px] truncate text-[11px] text-muted-foreground" title={url.title}>— {url.title}</span>}
                {(url.tech ?? []).slice(0, 3).map((t) => (
                  <Badge key={t}>{t}</Badge>
                ))}
              </div>,
            )
          }
        }
      }
    }
  }

  if (rows.length === 0) return null
  return <div className="space-y-2">{rows}</div>
}


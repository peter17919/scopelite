import type { HierarchyCounts, HierarchyRoot } from './types'

export type StatKind = 'roots' | 'subdomains' | 'ips' | 'ports' | 'services' | 'urls'

export interface StatItem {
  key: string
  title: string
  subtitle?: string
  badge?: string
  assetId?: string
  /** root domain this item belongs to (used for chain deep links) */
  rootDomain?: string
  /** open the URL asset detail instead of the chain view */
  isURL?: boolean
}

export const STAT_LABEL: Record<StatKind, string> = {
  roots: '根域名',
  subdomains: '子域名',
  ips: 'IP',
  ports: '端口',
  services: '服务',
  urls: 'URL',
}

/**
 * Flattens one or more root-domain trees into the list shown when a stat tile
 * is clicked. The same aggregation rules as the backend (apex is not counted as
 * a subdomain) are used so the list length always equals the tile number.
 */
export function statItems(roots: HierarchyRoot[], kind: StatKind): StatItem[] {
  const out: StatItem[] = []
  const seen = new Set<string>()
  const push = (item: StatItem) => {
    if (seen.has(item.key)) return
    seen.add(item.key)
    out.push(item)
  }

  for (const root of roots) {
    if (kind === 'roots') {
      push({
        key: `root:${root.rootDomain}`,
        title: root.rootDomain,
        subtitle: `${root.counts.subdomains} 子域名 · ${root.counts.ips} IP · ${root.counts.ports} 端口`,
        badge: root.registered ? '已归属' : '未归属',
        rootDomain: root.rootDomain,
      })
      continue
    }

    for (const sub of root.subdomains) {
      if (kind === 'subdomains') {
        if (sub.apex) continue
        push({
          key: `sub:${sub.host}`,
          title: sub.host,
          subtitle: `${root.rootDomain} · ${sub.ips.length} 个 IP`,
          badge: sub.source,
          assetId: sub.assetId,
          rootDomain: root.rootDomain,
        })
        continue
      }

      for (const ip of sub.ips) {
        if (kind === 'ips') {
          push({
            key: `ip:${ip.ip}`,
            title: ip.ip,
            subtitle: `${sub.host} · ${ip.ports.length} 个端口`,
            badge: ip.private ? '内网' : undefined,
            assetId: ip.assetId,
            rootDomain: root.rootDomain,
          })
          continue
        }

        for (const port of ip.ports) {
          const svcNames = port.services.map((s) => s.name).join(' / ')
          if (kind === 'ports') {
            push({
              key: `port:${ip.ip}:${port.port}`,
              title: `${ip.ip}:${port.port}/${port.protocol}`,
              subtitle: `${sub.host} · ${svcNames || '未知服务'}`,
              assetId: port.services.find((s) => s.assetId)?.assetId,
              rootDomain: root.rootDomain,
            })
            continue
          }

          for (const svc of port.services) {
            if (kind === 'services') {
              push({
                key: `svc:${ip.ip}:${port.port}:${svc.name}`,
                title: `${ip.ip}:${port.port} · ${svc.name}`,
                subtitle: sub.host,
                badge: svc.urls.length > 0 ? `${svc.urls.length} 个 URL` : undefined,
                assetId: svc.assetId,
                rootDomain: root.rootDomain,
              })
              continue
            }

            for (const url of svc.urls) {
              push({
                key: `url:${url.id}`,
                title: url.value,
                subtitle: [url.statusCode ? String(url.statusCode) : '', url.title || '', sub.host]
                  .filter(Boolean)
                  .join(' · '),
                badge: (url.tech ?? [])[0],
                assetId: url.id,
                rootDomain: root.rootDomain,
                isURL: true,
              })
            }
          }
        }
      }
    }
  }

  return out
}

/** Sums counts across roots without double counting shared IPs. */
export function totalCounts(roots: HierarchyRoot[]): HierarchyCounts {
  const subdomains = new Set<string>()
  const ips = new Set<string>()
  const ports = new Set<string>()
  const services = new Set<string>()
  const urls = new Set<string>()
  for (const root of roots) {
    for (const sub of root.subdomains) {
      if (!sub.apex) subdomains.add(sub.host)
      for (const ip of sub.ips) {
        ips.add(ip.ip)
        for (const port of ip.ports) {
          const portKey = `${ip.ip}:${port.port}`
          ports.add(portKey)
          for (const svc of port.services) {
            services.add(`${portKey}:${svc.name}`)
            for (const url of svc.urls) urls.add(url.id)
          }
        }
      }
    }
  }
  return {
    subdomains: subdomains.size,
    ips: ips.size,
    ports: ports.size,
    services: services.size,
    urls: urls.size,
  }
}


// ---------------------------------------------------------------------------
// Aggregated views for the 端口 / 服务 stat dialogs
// ---------------------------------------------------------------------------

export interface AssetRef {
  value: string
  assetId?: string
  rootDomain?: string
}

export interface PortBucket {
  port: number
  protocol: string
  services: string[]
  domains: AssetRef[]
  ips: AssetRef[]
  urlCount: number
}

export interface ServiceBucket {
  name: string
  ports: { port: number; protocol: string }[]
  domains: AssetRef[]
  ips: AssetRef[]
  urlCount: number
}

function addRef(map: Map<string, AssetRef>, value: string, assetId?: string, rootDomain?: string) {
  const existing = map.get(value)
  if (existing) {
    if (!existing.assetId && assetId) existing.assetId = assetId
    return
  }
  map.set(value, { value, assetId: assetId || undefined, rootDomain })
}

function sortedRefs(map: Map<string, AssetRef>): AssetRef[] {
  return Array.from(map.values()).sort((a, b) => a.value.localeCompare(b.value))
}

/**
 * Groups the hierarchy by PORT NUMBER (e.g. all `80/tcp` records together),
 * collecting the domains and IPs that own that port. This is the list shown
 * when the 端口 stat tile is clicked — not a flat ip:port dump.
 */
export function aggregatePorts(roots: HierarchyRoot[]): PortBucket[] {
  const buckets = new Map<
    number,
    {
      port: number
      protocol: string
      services: Set<string>
      domains: Map<string, AssetRef>
      ips: Map<string, AssetRef>
      urlCount: number
    }
  >()
  for (const root of roots) {
    for (const sub of root.subdomains) {
      for (const ip of sub.ips) {
        for (const p of ip.ports) {
          let b = buckets.get(p.port)
          if (!b) {
            b = {
              port: p.port,
              protocol: p.protocol || 'tcp',
              services: new Set(),
              domains: new Map(),
              ips: new Map(),
              urlCount: 0,
            }
            buckets.set(p.port, b)
          }
          addRef(b.domains, sub.host, sub.assetId, root.rootDomain)
          addRef(b.ips, ip.ip, ip.assetId, root.rootDomain)
          for (const svc of p.services) {
            b.services.add(svc.name)
            b.urlCount += svc.urls.length
          }
        }
      }
    }
  }
  return Array.from(buckets.values())
    .map((b) => ({
      port: b.port,
      protocol: b.protocol,
      services: Array.from(b.services).sort(),
      domains: sortedRefs(b.domains),
      ips: sortedRefs(b.ips),
      urlCount: b.urlCount,
    }))
    .sort((a, b) => a.port - b.port)
}

/**
 * Groups the hierarchy by SERVICE NAME (http / https / ssh …), collecting the
 * ports, domains and IPs that expose that service.
 */
export function aggregateServices(roots: HierarchyRoot[]): ServiceBucket[] {
  const buckets = new Map<
    string,
    {
      name: string
      ports: Map<number, { port: number; protocol: string }>
      domains: Map<string, AssetRef>
      ips: Map<string, AssetRef>
      urlCount: number
    }
  >()
  for (const root of roots) {
    for (const sub of root.subdomains) {
      for (const ip of sub.ips) {
        for (const p of ip.ports) {
          for (const svc of p.services) {
            const key = svc.name.toLowerCase()
            let b = buckets.get(key)
            if (!b) {
              b = {
                name: svc.name,
                ports: new Map(),
                domains: new Map(),
                ips: new Map(),
                urlCount: 0,
              }
              buckets.set(key, b)
            }
            b.ports.set(p.port, { port: p.port, protocol: p.protocol || 'tcp' })
            addRef(b.domains, sub.host, sub.assetId, root.rootDomain)
            addRef(b.ips, ip.ip, ip.assetId, root.rootDomain)
            b.urlCount += svc.urls.length
          }
        }
      }
    }
  }
  return Array.from(buckets.values())
    .map((b) => ({
      name: b.name,
      ports: Array.from(b.ports.values()).sort((x, y) => x.port - y.port),
      domains: sortedRefs(b.domains),
      ips: sortedRefs(b.ips),
      urlCount: b.urlCount,
    }))
    .sort((a, b) => a.name.localeCompare(b.name))
}

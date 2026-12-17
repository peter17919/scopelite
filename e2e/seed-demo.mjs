// Populates a running scopelite instance with a demo template + scan against the
// loopback demo target. Usage: node seed-demo.mjs [baseUrl]
const base = process.argv[2] || 'http://127.0.0.1:8787'

let cookie = ''
async function call(method, path, body) {
  const res = await fetch(base + path, {
    method,
    headers: {
      ...(body ? { 'Content-Type': 'application/json' } : {}),
      ...(cookie ? { Cookie: cookie } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  const setCookie = res.headers.getSetCookie?.() || []
  if (setCookie.length) cookie = setCookie.map((c) => c.split(';')[0]).join('; ')
  const text = await res.text()
  let data = null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = text
  }
  if (!res.ok) throw new Error(`${method} ${path} → ${res.status}: ${text}`)
  return data
}

await call('POST', '/api/auth/login', { username: 'admin', password: 'admin123' })
console.log('logged in')

const existing = await call('GET', '/api/templates')
let tpl = existing.items.find((t) => t.name === '本地验收模板')
if (!tpl) {
  tpl = await call('POST', '/api/templates', {
    name: '本地验收模板',
    description: 'DNS 解析 → 端口 8080 → HTTP 探活 → 小字典目录探测，用于本地循环验证。',
    steps: [
      { tool: 'dns-resolve' },
      { tool: 'tcp-connect', params: { ports: '8080' } },
      { tool: 'http-probe' },
      { tool: 'dir-probe', params: { wordlist: 'small' } },
    ],
  })
  console.log('template created', tpl.id)
}

const tasks = await call('GET', '/api/tasks')
let existingTask = tasks.items.find((t) => t.name === '本地验收扫描 · Acme Intranet' && t.status === 'done')
let taskId = existingTask?.id
if (!taskId) {
  const task = await call('POST', '/api/tasks', {
    name: '本地验收扫描 · Acme Intranet',
    targets: 'localhost',
    templateId: tpl.id,
    project: '验收项目',
  })
  taskId = task.id
  console.log('task created', taskId)
  for (let i = 0; i < 120; i++) {
    const detail = await call('GET', `/api/tasks/${taskId}`)
    if (['done', 'failed', 'stopped'].includes(detail.task.status)) break
    await new Promise((r) => setTimeout(r, 250))
  }
}

const detail = await call('GET', `/api/tasks/${taskId}`)
console.log('task status', detail.task.status, 'progress', detail.task.progress, 'assets', detail.task.assetCount)
if (detail.task.status !== 'done') {
  console.error(detail.task.error, detail.task.logs)
  process.exit(1)
}

// A realistic subdomain demo: 127.0.0.1.nip.io is public wildcard DNS that
// resolves to loopback, so the scan stays local while producing a real
// non-apex subdomain → IP → port → service → URL chain under root "nip.io".
async function waitTask(id) {
  for (let i = 0; i < 160; i++) {
    const d = await call('GET', `/api/tasks/${id}`)
    if (['done', 'failed', 'stopped'].includes(d.task.status)) return d
    await new Promise((r) => setTimeout(r, 250))
  }
  return call('GET', `/api/tasks/${id}`)
}
const tasks2 = await call('GET', '/api/tasks')
let subTask = tasks2.items.find((t) => t.name === '子域名演示 · nip.io' && t.status === 'done')
if (!subTask) {
  subTask = await call('POST', '/api/tasks', {
    name: '子域名演示 · nip.io',
    targets: '127.0.0.1.nip.io',
    templateId: tpl.id,
    project: '验收项目',
  })
  console.log('subdomain task created', subTask.id)
  const done = await waitTask(subTask.id)
  console.log('subdomain task status', done.task.status, 'assets', done.task.assetCount)
  if (done.task.status !== 'done') {
    console.error(done.task.error, done.task.logs)
    process.exit(1)
  }
}

const assets = await call('GET', '/api/assets?pageSize=100')
console.log('assets total', assets.total, assets.counts)
for (const a of assets.items) console.log(' -', a.type.padEnd(8), a.value, a.statusCode || '', a.title || '')

// Enterprise demo: create one, register localhost as its root domain, then watch
// already-discovered assets get attributed automatically (scan-first flow).
const ents = await call('GET', '/api/enterprises')
let ent = ents.items.find((e) => e.name === 'Acme 集团')
if (!ent) {
  ent = await call('POST', '/api/enterprises', {
    name: 'Acme 集团',
    description: '演示企业：根域名 localhost 及其自动归并的资产',
  })
  console.log('enterprise created', ent.id)
}
const missingRoots = ['localhost', 'nip.io'].filter((r) => !ent.roots?.some((er) => er.rootDomain === r))
if (missingRoots.length > 0) {
  const res = await call('POST', `/api/enterprises/${ent.id}/roots`, { domains: missingRoots })
  console.log('roots added', JSON.stringify(res))
}
const tree = await call('GET', `/api/enterprises/${ent.id}/tree`)
console.log('enterprise tree counts', JSON.stringify(tree.enterprise.counts))
for (const root of tree.roots) {
  console.log('root', root.rootDomain, JSON.stringify(root.counts))
  for (const sub of root.subdomains) {
    console.log('  sub', sub.host, sub.apex ? '(apex)' : '', 'ips:', sub.ips.map((i) => i.ip).join(','))
    for (const ip of sub.ips) for (const port of ip.ports) {
      console.log('    ', ip.ip + ':' + port.port, port.services.map((sv) => sv.name + ' x' + sv.urls.length).join(', '))
    }
  }
}

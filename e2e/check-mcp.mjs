// Browser + protocol check for the MCP integration.
// Requires the seeded demo data (enterprise "Acme 集团" with roots localhost/nip.io).
import { chromium } from 'playwright-core'
import fs from 'node:fs'
import path from 'node:path'

const base = process.argv[2] || 'http://127.0.0.1:8787'
const outDir = path.resolve('../docs/screenshots')
fs.mkdirSync(outDir, { recursive: true })
const CHROME = '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'

const failures = []
const consoleErrors = []
function check(cond, message) {
  if (cond) console.log('  ✓', message)
  else {
    console.log('  ✗', message)
    failures.push(message)
  }
}

const browser = await chromium.launch({ executablePath: CHROME, headless: true })
const context = await browser.newContext({ viewport: { width: 1440, height: 1000 }, locale: 'zh-CN' })
const page = await context.newPage()
page.on('console', (m) => {
  // intentional 401 responses (no-key / deleted-key protocol assertions) are logged by the browser
  if (m.type() === 'error' && !m.text().includes('status of 401')) consoleErrors.push(m.text())
})
page.on('pageerror', (err) => consoleErrors.push(err.message))

await page.goto(base + '/login', { waitUntil: 'networkidle' })
await page.fill('input[autocomplete="username"]', 'admin')
await page.fill('input[type="password"]', 'admin123')
await page.click('button[type="submit"]')
await page.waitForURL('**/dashboard', { timeout: 10000 })

// Remove leftover keys from interrupted runs.
await page.evaluate(async () => {
  const res = await fetch('/api/mcp/keys')
  const data = await res.json()
  for (const k of data.items || []) if (k.name === 'e2e-mcp') await fetch(`/api/mcp/keys/${k.id}`, { method: 'DELETE' })
})

await page.goto(base + '/mcp-access', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(800)
check((await page.locator('h1').innerText()) === 'MCP 接入', 'MCP page loads')
const body = await page.locator('body').innerText()
for (const text of ['连接信息', '在 lemon 中导入资产', 'API Key', 'list_projects_data', 'get_project', 'list_tasks', 'list_assets', 'list_enterprises']) {
  check(body.includes(text), `MCP page mentions "${text}"`)
}
await page.screenshot({ path: path.join(outDir, 'mcp.png') })

// Create an API key via the UI.
await page.getByRole('button', { name: '新建 API Key' }).first().click()
await page.getByRole('dialog').waitFor()
await page.getByPlaceholder('lemon').fill('e2e-mcp')
await page.getByRole('dialog').getByRole('button', { name: '创建 API Key' }).click()
await page.waitForSelector('text=API Key 已创建', { timeout: 5000 })
const rawKey = (await page.getByRole('dialog').locator('code').first().innerText()).trim()
check(rawKey.startsWith('slk_') && rawKey.length > 30, 'raw API key is shown once after creation')
await page.screenshot({ path: path.join(outDir, 'mcp-key-created.png') })
await page.getByRole('dialog').getByRole('button', { name: '我已保存' }).click()
await page.waitForTimeout(600)
check((await page.locator('body').innerText()).includes('e2e-mcp'), 'new API key appears in the list')
check(!(await page.locator('body').innerText()).includes(rawKey), 'raw key is not shown in the list')

// ---- MCP protocol calls from the browser context (same endpoint the lemon client uses)
const result = await page.evaluate(async ({ rawKey }) => {
  const call = async (key, method, params, id = 1) => {
    const res = await fetch('/mcp', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...(key ? { 'X-API-Key': key } : {}) },
      body: JSON.stringify({ jsonrpc: '2.0', id, method, ...(params ? { params } : {}) }),
    })
    const text = await res.text()
    let data = null
    try {
      data = text ? JSON.parse(text) : null
    } catch {
      data = text
    }
    return { status: res.status, data }
  }
  const tool = async (name, args) => {
    const res = await call(rawKey, 'tools/call', { name, arguments: args })
    const out = res.data.result
    return { isError: !!out.isError, data: JSON.parse(out.content[0].text) }
  }

  const noAuth = await call('', 'initialize', { protocolVersion: '2025-06-18' })
  const init = await call(rawKey, 'initialize', {
    protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'lemon', version: '0.2' },
  })
  const notified = await fetch('/mcp', {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-API-Key': rawKey },
    body: JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized', params: {} }),
  })
  const listed = await call(rawKey, 'tools/list', {})
  const toolNames = (listed.data.result?.tools || []).map((t) => t.name)
  const projects = await tool('list_projects_data', { pageIndex: 1, pageSize: 50 })
  const project = await tool('get_project', { id: 'Acme 集团' })
  const tasks = await tool('list_tasks', { search: '本地验收', pageIndex: 1, pageSize: 20 })
  const subs = await tool('list_assets', {
    asset_type: 'subdomain', filter: { project: ['Acme 集团'] }, pageIndex: 1, pageSize: 100,
  })
  const assets = await tool('list_assets', {
    asset_type: 'asset', filter: { enterprise: ['Acme 集团'] }, pageIndex: 1, pageSize: 100,
  })
  const byTask = await tool('list_assets', {
    asset_type: 'subdomain', filter: { task: ['本地验收扫描 · Acme Intranet'] }, pageIndex: 1, pageSize: 100,
  })
  return {
    noAuthStatus: noAuth.status, init, notifiedStatus: notified.status, toolNames,
    projects, project, tasks, subs, assets, byTask,
  }
}, { rawKey })

check(result.noAuthStatus === 401, 'MCP without API key is rejected (401)')
check(result.init.status === 200 && result.init.data.result.serverInfo.name === 'scopelite', 'initialize handshake works')
check(result.notifiedStatus === 202, 'notifications/initialized returns 202')
check(['list_projects_data', 'get_project', 'list_tasks', 'list_assets'].every((n) => result.toolNames.includes(n)), 'tools/list exposes lemon-compatible tools')
check(!result.projects.isError && result.projects.data.result.All.some((p) => p.id === 'Acme 集团'), 'list_projects_data exposes enterprises by name')
check(!result.project.isError && result.project.data.name === 'Acme 集团' && result.project.data.target.includes('localhost'), 'get_project returns enterprise roots')
check(!result.tasks.isError && result.tasks.data.list.some((t) => t.name === '本地验收扫描 · Acme Intranet'), 'list_tasks returns the task name')
check(!result.subs.isError && result.subs.data.list.length > 0 && result.subs.data.list[0].host, 'list_assets subdomain by enterprise name works')
check(result.assets.data.list.length > 0 && result.assets.data.list.some((a) => a.url), 'list_assets asset by enterprise name returns service records')
check(!result.byTask.isError && result.byTask.data.list.length > 0, 'list_assets by task name works')

// Reload to confirm the key list persists, then delete via UI.
await page.reload({ waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(600)
check((await page.locator('body').innerText()).includes('e2e-mcp'), 'API key persists after reload')
await page.getByRole('button', { name: '删除 API Key e2e-mcp' }).click()
await page.getByRole('dialog').waitFor()
await page.getByRole('dialog').getByRole('button', { name: '删除' }).click()
await page.waitForTimeout(700)
check(!(await page.locator('body').innerText()).includes('e2e-mcp'), 'API key is removed after delete')

const afterDelete = await page.evaluate(async ({ rawKey }) => {
  const res = await fetch('/mcp', {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-API-Key': rawKey },
    body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'ping' }),
  })
  return res.status
}, { rawKey })
check(afterDelete === 401, 'deleted API key is rejected immediately')

await browser.close()

console.log('\nconsole errors:', consoleErrors.length ? consoleErrors : 'none')
if (consoleErrors.length) failures.push('console errors: ' + consoleErrors.join(' | '))
if (failures.length) {
  console.error('\nFAILED:', failures)
  process.exit(1)
}
console.log('\nALL MCP CHECKS PASSED')

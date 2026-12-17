// Headless browser smoke test for the embedded UI.
// Requires the scopelite server on :8787 with seeded demo data (seed-demo.mjs).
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
const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, locale: 'zh-CN' })
const page = await context.newPage()
page.on('console', (msg) => {
  if (msg.type() === 'error') consoleErrors.push(msg.text())
})
page.on('pageerror', (err) => consoleErrors.push('pageerror: ' + err.message))

// ---------------- login ----------------
console.log('login')
await page.goto(base + '/login', { waitUntil: 'networkidle' })
await page.screenshot({ path: path.join(outDir, 'login.png') })
await page.fill('input[autocomplete="username"]', 'admin')
await page.fill('input[type="password"]', 'admin123')
await page.click('button[type="submit"]')
await page.waitForURL('**/dashboard', { timeout: 10000 })
await page.waitForSelector('h1')
check((await page.locator('h1').innerText()) === '总览', 'login lands on dashboard')

async function checkPage(route, title, mustContain, shot) {
  await page.goto(base + route, { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('h1', { timeout: 10000 })
  await page.waitForTimeout(900)
  const heading = await page.locator('h1').innerText()
  check(heading === title, `${route} heading = ${title} (got ${heading})`)
  const body = await page.locator('body').innerText()
  for (const text of mustContain) check(body.includes(text), `${route} shows "${text}"`)
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  check(overflow <= 1, `${route} has no horizontal overflow (${overflow}px)`)
  if (shot) await page.screenshot({ path: path.join(outDir, shot), fullPage: false })
}

console.log('dashboard')
await checkPage('/dashboard', '总览', ['资产总量', '运行中任务', '最近任务', '资产分布', '近 7 天新增资产', '本地验收扫描'], 'dashboard.png')

// ---------------- enterprise hierarchy (default asset view) ----------------
console.log('enterprise hierarchy')
await checkPage(
  '/assets',
  '企业资产',
  ['Acme 集团', '根域名链路', 'localhost', '子域名', '已收起'],
  'assets-hierarchy.png',
)
const hierBody = await page.locator('body').innerText()
for (const text of ['根域名', '子域名', '端口', '服务', 'URL', '1 端口']) {
  check(hierBody.includes(text), `/assets hierarchy shows "${text}"`)
}
check(await page.locator('section details summary').count() <= 2, 'hierarchy starts collapsed (only root rows)')

// Expand all subdomains and open each root row to assert the nested data.
await page.getByRole('button', { name: '展开全部子域名' }).click()
await page.waitForTimeout(500)
for (const summary of await page.locator('section details summary').all()) {
  if (!(await summary.evaluate((el) => el.parentElement?.hasAttribute('open')))) {
    await summary.click()
    await page.waitForTimeout(120)
  }
}
await page.waitForTimeout(400)
const expandedBody = await page.locator('body').innerText()
for (const text of ['127.0.0.1.nip.io', '8080/tcp', 'Acme Intranet Portal']) {
  check(expandedBody.includes(text), `/assets hierarchy (expanded) shows "${text}"`)
}
await page.screenshot({ path: path.join(outDir, 'assets-hierarchy-expanded.png') })

// Create an enterprise, add a root domain, open its (empty) chain, then clean up.
console.log('enterprise create + add root + chain + delete')
await page.getByRole('button', { name: '新建企业' }).first().click()
await page.getByRole('dialog').waitFor()
await page.getByPlaceholder('例如：Acme 集团').fill('E2E 验收企业')
await page.getByPlaceholder('例如：核心生产业务、主要对外域名').fill('自动化检查用，随后删除')
await page.getByRole('dialog').getByRole('button', { name: '创建企业' }).click()
await page.waitForSelector('text=E2E 验收企业', { timeout: 8000 })
await page.waitForTimeout(600)
check((await page.locator('body').innerText()).includes('还没有根域名'), 'new enterprise shows empty roots state')

await page.getByRole('button', { name: '添加根域名' }).first().click()
await page.getByRole('dialog').waitFor()
await page.getByPlaceholder('example.com\nexample.org').fill('e2e.example')
await page.getByRole('dialog').getByRole('button', { name: '添加根域名' }).click()
await page.getByRole('dialog').waitFor({ state: 'detached', timeout: 8000 })
await page.waitForTimeout(700)
const afterAdd = await page.locator('body').innerText()
check(afterAdd.includes('e2e.example'), 'added root domain appears in the enterprise tree')

await page.getByRole('button', { name: 'e2e.example', exact: true }).click()
await page.waitForURL('**/assets?*root=e2e.example*', { timeout: 5000 })
await page.waitForTimeout(700)
check((await page.locator('h1').innerText()) === 'e2e.example', 'root chain header shows the root domain')
check((await page.locator('body').innerText()).includes('还没有可串联的资产'), 'unscanned root chain shows empty state')
await page.screenshot({ path: path.join(outDir, 'root-chain-empty.png') })
await page.getByRole('button', { name: '返回企业层级' }).click()
await page.waitForSelector('h1')
await page.waitForTimeout(700)
check((await page.locator('h1').innerText()) === '企业资产', 'back button returns to hierarchy view')

await page.getByRole('button', { name: '删除企业', exact: true }).click()
await page.getByRole('dialog').waitFor()
await page.getByRole('dialog').getByRole('button', { name: '删除企业' }).click()
await page.waitForTimeout(900)
const afterDelete = await page.locator('body').innerText()
check(!afterDelete.includes('E2E 验收企业'), 'deleted enterprise disappears from the list')
check(afterDelete.includes('Acme 集团'), 'falls back to the other enterprise after delete')

// ---------------- root chain for the seeded root ----------------
console.log('root domain chain')
await page.goto(base + '/assets', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(700)
await page.getByRole('button', { name: '串式链路' }).first().click()
await page.waitForURL('**/assets?*root=localhost*', { timeout: 5000 })
await page.waitForSelector('text=串式链路', { timeout: 5000 })
await page.waitForTimeout(600)
const chainBody = await page.locator('body').innerText()
for (const text of ['localhost', '127.0.0.1', '8080/tcp', 'http', 'Acme Intranet Portal', 'Acme 集团', '已归属企业']) {
  check(chainBody.includes(text), `root chain shows "${text}"`)
}
let chainOverflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
check(chainOverflow <= 1, `root chain has no horizontal overflow (${chainOverflow}px)`)
await page.screenshot({ path: path.join(outDir, 'root-chain.png') })

// a real non-apex subdomain chain: 127.0.0.1.nip.io belongs to root nip.io
await page.goto(base + '/assets?root=nip.io', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(800)
const nipBody = await page.locator('body').innerText()
for (const text of ['nip.io', '127.0.0.1.nip.io', '127.0.0.1', '8080/tcp', 'http']) {
  check(nipBody.includes(text), `nip.io chain shows "${text}"`)
}
await page.screenshot({ path: path.join(outDir, 'root-chain-subdomain.png') })

// direct query for an unregistered root
await page.goto(base + '/assets?root=not-registered.example', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(700)
const unregBody = await page.locator('body').innerText()
check(unregBody.includes('未归属企业'), 'unregistered root is marked as unassigned')
check(unregBody.includes('加入企业'), 'unregistered root offers a join-enterprise action')
await page.screenshot({ path: path.join(outDir, 'root-chain-unregistered.png') })

// ---------------- flat asset list ----------------
console.log('flat asset list')
await checkPage('/assets?view=flat', '资产清单', ['端口服务', 'Web 站点', '企业层级'], 'assets.png')
check((await page.locator('tbody tr').count()) >= 5, 'assets table has rows')

// Search keeps this assertion stable no matter how many newer assets exist on page 1.
await page.goto(base + '/assets?view=flat&q=127.0.0.1', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(700)
const filteredText = await page.locator('body').innerText()
check(filteredText.includes('Acme Intranet Portal'), 'asset search finds the demo URL asset')
check(filteredText.includes('127.0.0.1:8080'), 'asset search finds the demo service asset')

await page.getByText('Acme Intranet Portal', { exact: false }).first().click()
await page.waitForSelector('text=原始数据', { timeout: 5000 })
await page.waitForTimeout(300)
await page.screenshot({ path: path.join(outDir, 'asset-detail.png') })
await page.keyboard.press('Escape')

await page.getByRole('button', { name: '手动添加' }).click()
await page.waitForSelector('text=资产类型')
await page.screenshot({ path: path.join(outDir, 'asset-add.png') })
await page.keyboard.press('Escape')

// ---------------- tasks ----------------
console.log('tasks')
await checkPage('/tasks', '扫描任务', ['本地验收扫描', '本地验收模板', '已完成'], 'tasks.png')
await page.getByText('本地验收扫描', { exact: false }).first().click()
await page.waitForSelector('text=执行步骤', { timeout: 5000 })
await page.waitForTimeout(500)
await page.screenshot({ path: path.join(outDir, 'task-detail.png') })
await page.keyboard.press('Escape')

await page.getByRole('button', { name: '新建任务' }).click()
await page.waitForSelector('text=扫描目标')
await page.waitForTimeout(300)
await page.screenshot({ path: path.join(outDir, 'task-create.png') })
await page.keyboard.press('Escape')

// ---------------- templates ----------------
console.log('templates')
await checkPage('/templates', '扫描模板', ['快速侦察', '标准扫描', '本地验收模板', '内置'], 'templates.png')
await page.getByRole('button', { name: '新建模板' }).click()
await page.waitForSelector('text=模板描述')
await page.waitForTimeout(300)
await page.screenshot({ path: path.join(outDir, 'template-editor.png') })
await page.keyboard.press('Escape')

// ---------------- tools ----------------
console.log('tools')
await checkPage('/tools', '工具配置', ['DNS 解析', '子域名爆破', 'TCP 端口扫描', 'HTTP 探活与指纹', '目录与敏感路径探测'], 'tools.png')
await page.getByRole('button', { name: '配置', exact: true }).first().click()
await page.waitForSelector('text=恢复默认')
await page.waitForTimeout(300)
await page.screenshot({ path: path.join(outDir, 'tool-config.png') })
await page.keyboard.press('Escape')

// ---------------- dark mode ----------------
console.log('dark mode')
await page.goto(base + '/dashboard', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(500)
await page.getByRole('button', { name: '切换主题' }).click()
await page.waitForTimeout(400)
check(await page.evaluate(() => document.documentElement.classList.contains('dark')), 'dark class applied')
await page.screenshot({ path: path.join(outDir, 'dashboard-dark.png') })
await page.reload({ waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(300)
check(await page.evaluate(() => document.documentElement.classList.contains('dark')), 'dark preference persists after reload')
await page.getByRole('button', { name: '切换主题' }).click()

// ---------------- mobile ----------------
console.log('mobile')
const mobile = await browser.newContext({ viewport: { width: 390, height: 844 }, locale: 'zh-CN', storageState: await context.storageState() })
const mp = await mobile.newPage()
mp.on('console', (msg) => {
  if (msg.type() === 'error') consoleErrors.push('mobile: ' + msg.text())
})
await mp.goto(base + '/dashboard', { waitUntil: 'domcontentloaded' })
await mp.waitForSelector('h1')
await mp.waitForTimeout(700)
let mOverflow = await mp.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
check(mOverflow <= 1, `mobile dashboard has no horizontal overflow (${mOverflow}px)`)
check(await mp.getByRole('button', { name: '打开菜单' }).isVisible(), 'mobile menu button visible')
await mp.screenshot({ path: path.join(outDir, 'mobile-dashboard.png') })
await mp.goto(base + '/assets', { waitUntil: 'domcontentloaded' })
await mp.waitForSelector('h1')
await mp.waitForTimeout(900)
mOverflow = await mp.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
check(mOverflow <= 1, `mobile hierarchy has no horizontal overflow (${mOverflow}px)`)
await mp.screenshot({ path: path.join(outDir, 'mobile-hierarchy.png') })
await mp.goto(base + '/assets?view=flat', { waitUntil: 'domcontentloaded' })
await mp.waitForSelector('h1')
await mp.waitForTimeout(700)
mOverflow = await mp.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
check(mOverflow <= 1, `mobile flat assets has no horizontal overflow (${mOverflow}px)`)
await mp.screenshot({ path: path.join(outDir, 'mobile-assets.png') })
await mobile.close()

await browser.close()

console.log('\nconsole errors:', consoleErrors.length ? consoleErrors : 'none')
if (consoleErrors.length) failures.push('console errors: ' + consoleErrors.join(' | '))
if (failures.length) {
  console.error('\nFAILED:', failures)
  process.exit(1)
}
console.log('\nALL UI CHECKS PASSED')

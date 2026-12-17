// Browser check for the "scan an enterprise's root domains" flow.
// Requires the seeded demo data (seed-demo.mjs): enterprise "Acme 集团" with roots
// localhost + nip.io, and the custom template "本地验收模板".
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
page.on('console', (m) => {
  if (m.type() === 'error') consoleErrors.push(m.text())
})
page.on('pageerror', (err) => consoleErrors.push(err.message))

// login
await page.goto(base + '/login', { waitUntil: 'networkidle' })
await page.fill('input[autocomplete="username"]', 'admin')
await page.fill('input[type="password"]', 'admin123')
await page.click('button[type="submit"]')
await page.waitForURL('**/dashboard', { timeout: 10000 })

// Open the enterprise and use the shortcut button on its header.
await page.goto(base + '/assets', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(800)
check((await page.locator('body').innerText()).includes('Acme 集团'), 'demo enterprise is visible')
await page.getByRole('button', { name: '扫描企业根域名' }).click()
await page.waitForURL('**/tasks?*new=1*enterprise=*', { timeout: 5000 })
const entId = new URL(page.url()).searchParams.get('enterprise')
check(Boolean(entId), 'shortcut opens the create sheet with enterprise preselected')
await page.waitForSelector('text=将自动扫描', { timeout: 5000 })
await page.waitForTimeout(400)

const dialog = page.getByRole('dialog')
const sheetText = await dialog.innerText()
check(sheetText.includes('将自动扫描「Acme 集团」下的根域名'), 'sheet explains the selected enterprise will be scanned')
check(sheetText.includes('localhost') && sheetText.includes('nip.io'), 'enterprise roots are automatically selected as targets')
check((await page.getByPlaceholder(/192\.168\.1\.10/).count()) === 0, 'manual target textarea is hidden when an enterprise is selected')
const enterpriseSelect = dialog.locator('select').first()
check((await enterpriseSelect.inputValue()) === entId, 'enterprise select holds the preselected id')
await page.screenshot({ path: path.join(outDir, 'task-enterprise-create.png') })

// Choose the loopback-friendly template so the full scan finishes quickly.
await dialog.locator('select').nth(1).selectOption({ label: '本地验收模板' })
await page.waitForTimeout(300)
await page.getByRole('button', { name: '开始扫描' }).click()
await page.waitForSelector('text=执行步骤', { timeout: 10000 })
const taskId = new URL(page.url()).searchParams.get('detail')
check(Boolean(taskId), 'task detail sheet opens after creation')

// Wait for the background task to finish, then inspect the structured result.
let detail = null
for (let i = 0; i < 60; i++) {
  detail = await page.evaluate(async (id) => (await fetch(`/api/tasks/${id}`)).json(), taskId)
  if (['done', 'failed', 'stopped'].includes(detail.task.status)) break
  await page.waitForTimeout(500)
}
check(detail.task.status === 'done', `enterprise task completed (status=${detail.task.status}, error=${detail.task.error || ''})`)
check(detail.task.enterpriseId === entId, 'task.enterpriseId is stored')
check(detail.task.enterpriseName === 'Acme 集团', 'task.enterpriseName snapshot is stored')
check(detail.task.targets === 'localhost\nnip.io', `task targets are the enterprise roots (got ${JSON.stringify(detail.task.targets)})`)
check(detail.task.targetCount === 2, 'targetCount equals the number of enterprise roots')
check(detail.task.templateName === '本地验收模板', 'chosen template is recorded')
check(detail.task.assetCount > 0, `enterprise scan discovered assets (${detail.task.assetCount})`)

await page.waitForTimeout(1200)
const detailText = await page.getByRole('dialog').innerText()
check(detailText.includes('企业根域名 · Acme 集团'), 'detail sheet shows the enterprise-root-domain badge')
check(detailText.includes('localhost') && detailText.includes('nip.io'), 'detail sheet lists the auto-selected roots')
check(detailText.includes('已完成'), 'detail sheet reflects completion')
await page.screenshot({ path: path.join(outDir, 'task-enterprise-detail.png') })

// Back to the task list: the row should carry the enterprise badge.
await page.keyboard.press('Escape')
await page.goto(base + '/tasks', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(900)
const listText = await page.locator('body').innerText()
check(listText.includes('Acme 集团'), 'task list row shows the enterprise badge')
await page.screenshot({ path: path.join(outDir, 'task-enterprise-list.png') })

// Manual mode still shows the free-form targets textarea.
await page.goto(base + '/tasks?new=1', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('text=扫描目标')
check(await page.getByPlaceholder(/192\.168\.1\.10/).isVisible(), 'manual mode still shows the free-form targets textarea')
check((await page.getByRole('dialog').locator('select').first().inputValue()) === '', 'manual mode starts with no enterprise selected')
await page.keyboard.press('Escape')

// Cleanup: remove the verification task via the API (assets stay).
const delStatus = await page.evaluate(async (id) => (await fetch(`/api/tasks/${id}`, { method: 'DELETE' })).status, taskId)
check(delStatus === 200, 'verification task cleaned up')

await browser.close()

console.log('\nconsole errors:', consoleErrors.length ? consoleErrors : 'none')
if (consoleErrors.length) failures.push('console errors: ' + consoleErrors.join(' | '))
if (failures.length) {
  console.error('\nFAILED:', failures)
  process.exit(1)
}
console.log('\nALL ENTERPRISE TASK CHECKS PASSED')

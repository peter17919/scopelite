// Plan task (scheduled enterprise scan) UI + API smoke test.
import { chromium } from 'playwright-core'
import fs from 'node:fs'
import path from 'node:path'

const base = process.argv[2] || 'http://127.0.0.1:8899'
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
  if (m.type() === 'error') consoleErrors.push(m.text())
})
page.on('pageerror', (err) => consoleErrors.push(err.message))

await page.goto(base + '/login', { waitUntil: 'networkidle' })
await page.fill('input[type="password"]', 'admin123')
await page.click('button[type="submit"]')
await page.waitForURL('**/dashboard', { timeout: 10000 })

// Clean plans left by an interrupted previous run.
await page.evaluate(async () => {
  const res = await fetch('/api/schedules')
  const data = await res.json()
  for (const s of data.items || []) {
    if (s.name === 'E2E 每日巡检' || s.name === 'E2E 每周巡检') {
      await fetch(`/api/schedules/${s.id}`, { method: 'DELETE' })
    }
  }
})

await page.goto(base + '/schedules', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(700)
check((await page.locator('h1').innerText()) === '计划任务', 'schedules page loads')
check((await page.locator('body').innerText()).includes('还没有计划任务'), 'empty state is shown initially')

await page.getByRole('button', { name: '新建计划' }).first().click()
const sheet = page.getByRole('dialog')
await sheet.waitFor()
await sheet.locator('input[placeholder="例如：核心业务每日巡检"]').fill('E2E 每日巡检')
await sheet.getByLabel('扫描企业').selectOption({ index: 1 })
await sheet.getByLabel('扫描模板').selectOption('builtin-quick')
await sheet.getByLabel('执行频率').selectOption('daily')
await sheet.getByLabel('执行时间').fill('03:15')
await page.screenshot({ path: path.join(outDir, 'schedule-new.png') })
await sheet.getByRole('button', { name: '创建计划' }).click()
await page.waitForTimeout(900)
let body = await page.locator('body').innerText()
check(body.includes('E2E 每日巡检'), 'created plan appears in the list')
check(body.includes('每天 03:15'), 'daily rule is rendered')
check(body.includes('Acme 集团') && body.includes('快速侦察'), 'enterprise and template are rendered')
check(body.includes('启用中'), 'new plan is enabled by default')
await page.screenshot({ path: path.join(outDir, 'schedule-list.png') })

// Edit to weekly.
await page.getByRole('button', { name: '编辑计划 E2E 每日巡检' }).click()
await sheet.waitFor()
await sheet.locator('input[placeholder="例如：核心业务每日巡检"]').fill('E2E 每周巡检')
await sheet.getByLabel('执行频率').selectOption('weekly')
await sheet.getByLabel('星期').selectOption('1')
await sheet.getByLabel('执行时间').fill('04:20')
await sheet.getByRole('button', { name: '保存修改' }).click()
await page.waitForTimeout(800)
body = await page.locator('body').innerText()
check(body.includes('E2E 每周巡检'), 'edited plan name is rendered')
check(body.includes('每周一 04:20') || body.includes('每周一 04:20'), 'weekly rule is rendered')

// Run now -> navigate to the generated task detail.
await page.getByRole('button', { name: '立即执行' }).first().click()
await page.waitForURL('**/tasks?detail=*', { timeout: 15000 })
check(page.url().includes('/tasks?detail='), 'run now opens the generated task')
await page.waitForTimeout(1200)
check((await page.locator('body').innerText()).includes('定时扫描'), 'generated task is named 定时扫描')

// Back to schedules: toggle off/on and delete.
await page.goto(base + '/schedules', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(600)
await page.getByRole('button', { name: /启用中/ }).first().click()
await page.waitForTimeout(700)
check((await page.locator('body').innerText()).includes('已停用'), 'plan can be disabled')
await page.getByRole('button', { name: /已停用/ }).first().click()
await page.waitForTimeout(700)
check((await page.locator('body').innerText()).includes('启用中'), 'plan can be enabled again')

await page.getByRole('button', { name: '删除计划 E2E 每周巡检' }).click()
await page.getByRole('dialog').getByRole('button', { name: '删除', exact: true }).click()
await page.waitForTimeout(800)
check(!(await page.locator('body').innerText()).includes('E2E 每周巡检'), 'plan is deleted')

await browser.close()
console.log('\nconsole errors:', consoleErrors.length ? consoleErrors : 'none')
if (consoleErrors.length) failures.push('console errors: ' + consoleErrors.join(' | '))
if (failures.length) {
  console.error('\nFAILED:', failures)
  process.exit(1)
}
console.log('\nALL SCHEDULE CHECKS PASSED')

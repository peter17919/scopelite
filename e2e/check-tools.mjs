// Browser check for tool configuration + dictionary upload.
//   · built-in tools expose display name / description / params editing
//   · dictionaries can be uploaded, bound to a tool param and deleted
//   · a tool can switch to an external binary with path validation
import { chromium } from 'playwright-core'
import fs from 'node:fs'
import os from 'node:os'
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

// Fake external scanner: prints one URL and one host:port line.
const scriptPath = path.join(os.tmpdir(), `scopelite-fake-${Date.now()}.sh`)
fs.writeFileSync(scriptPath, "#!/bin/sh\nprintf 'http://ext.example.com\\n203.0.113.55:8443\\n'\n", { mode: 0o755 })

const browser = await chromium.launch({ executablePath: CHROME, headless: true })
const context = await browser.newContext({ viewport: { width: 1440, height: 1000 }, locale: 'zh-CN' })
const page = await context.newPage()
page.on('console', (m) => {
  if (m.type() === 'error') consoleErrors.push(m.text())
})
page.on('pageerror', (err) => consoleErrors.push(err.message))

await page.goto(base + '/login', { waitUntil: 'networkidle' })
await page.fill('input[autocomplete="username"]', 'admin')
await page.fill('input[type="password"]', 'admin123')
await page.click('button[type="submit"]')
await page.waitForURL('**/dashboard', { timeout: 10000 })

// ---------------------------------------------------------------- tools tab
// Remove leftovers from a previous interrupted run before starting.
await page.evaluate(async () => {
  const res = await fetch('/api/dictionaries')
  const data = await res.json()
  for (const d of data.items || []) {
    if (d.name === 'E2E 子域字典' || d.filename === 'e2e-subs.txt') {
      await fetch(`/api/dictionaries/${d.id}`, { method: 'DELETE' })
    }
  }
  await fetch('/api/tools/subdomain-brute', {
    method: 'PUT', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ mode: 'builtin', displayName: '', description: '' }),
  })
})

await page.goto(base + '/tools', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('h1')
await page.waitForTimeout(900)
check((await page.locator('h1').innerText()) === '工具配置', 'tools page loads')
const toolBody = await page.locator('body').innerText()
for (const text of ['内置实现', 'DNS 解析', '子域名爆破', 'TCP 端口扫描', 'HTTP 探活与指纹', '目录与敏感路径探测']) {
  check(toolBody.includes(text), `tools page shows "${text}"`)
}
await page.screenshot({ path: path.join(outDir, 'tools.png') })

// ---------------------------------------------------------------- dictionary upload
await page.getByRole('tab', { name: /字典库/ }).click()
await page.waitForTimeout(400)
check((await page.locator('body').innerText()).includes('内置字典'), 'dictionary tab lists builtin dictionaries')
await page.getByRole('button', { name: '上传字典' }).first().click()
await page.getByRole('dialog').waitFor()
await page.getByPlaceholder('例如：公司子域字典').fill('E2E 子域字典')
await page.locator('input[type="file"]').setInputFiles({
  name: 'e2e-subs.txt',
  mimeType: 'text/plain',
  buffer: Buffer.from('www\napi\nmail\n# comment\n'),
})
await page.getByRole('dialog').getByRole('button', { name: '上传' }).click()
await page.waitForSelector('text=E2E 子域字典', { timeout: 8000 })
await page.waitForTimeout(500)
const dictBody = await page.locator('body').innerText()
check(dictBody.includes('e2e-subs.txt'), 'uploaded dictionary row shows the original filename')
check(/3/.test(dictBody), 'uploaded dictionary reports its line count')
await page.screenshot({ path: path.join(outDir, 'tools-dictionaries.png') })

// ---------------------------------------------------------------- configure a tool
await page.getByRole('tab', { name: /扫描工具/ }).click()
await page.waitForTimeout(400)
const bruteCard = page.locator('div').filter({ has: page.getByRole('heading', { name: '子域名爆破' }) }).filter({ has: page.getByRole('button', { name: '配置' }) }).last()
await bruteCard.getByRole('button', { name: '配置' }).click()
await page.getByRole('dialog').waitFor()
await page.waitForTimeout(300)
const sheet = page.getByRole('dialog')
check((await sheet.innerText()).includes('执行方式'), 'config sheet exposes execution mode')
check((await sheet.innerText()).includes('泛域名解析排除'), 'subdomain brute exposes the wildcard exclusion parameter')
await sheet.getByLabel('显示名称').fill('子域名爆破（自定义）')
await sheet.getByLabel('描述').fill('E2E 自定义描述')
// dictionary select is the one containing the uploaded dictionary option
const dictSelect = sheet.locator('select').filter({ has: page.locator('option', { hasText: 'E2E 子域字典' }) })
const dictValue = await dictSelect.locator('option').filter({ hasText: 'E2E 子域字典' }).first().getAttribute('value')
await dictSelect.selectOption(dictValue)
await page.screenshot({ path: path.join(outDir, 'tool-config.png') })
await sheet.getByRole('button', { name: '保存配置' }).click()
await page.waitForTimeout(900)
const afterSave = await page.locator('body').innerText()
check(afterSave.includes('子域名爆破（自定义）'), 'custom display name is persisted')
check(afterSave.includes('E2E 子域字典'), 'tool card shows the bound custom dictionary')

// ---------------------------------------------------------------- external mode
const probeCard = page.locator('div').filter({ has: page.getByRole('heading', { name: 'HTTP 探活与指纹' }) }).filter({ has: page.getByRole('button', { name: '配置' }) }).last()
await probeCard.getByRole('button', { name: '配置' }).click()
await page.getByRole('dialog').waitFor()
await page.waitForTimeout(300)
const sheet2 = page.getByRole('dialog')
await sheet2.getByRole('button', { name: /外部程序/ }).click()
await sheet2.getByPlaceholder('/usr/local/bin/httpx').fill(scriptPath)
await sheet2.getByRole('button', { name: '检测' }).click()
await page.waitForTimeout(600)
check((await sheet2.innerText()).includes('文件存在且可执行'), 'path check reports an executable file')
await sheet2.getByPlaceholder('-f {targets_file} -o {output}').fill('-f {targets_file}')
await page.screenshot({ path: path.join(outDir, 'tool-external.png') })
await sheet2.getByRole('button', { name: '保存配置' }).click()
await page.waitForTimeout(900)
const externalBody = await page.locator('body').innerText()
check(externalBody.includes('外部程序'), 'tool card is marked as external')
check(externalBody.includes(scriptPath), 'tool card shows the configured binary path')

// ---------------------------------------------------------------- cleanup
await probeCard.getByRole('button', { name: '配置' }).click()
await page.getByRole('dialog').waitFor()
await page.waitForTimeout(250)
await page.getByRole('dialog').getByRole('button', { name: '恢复默认' }).click()
await page.waitForTimeout(700)
await page.keyboard.press('Escape')
await page.waitForTimeout(300)

await page.getByRole('tab', { name: /字典库/ }).click()
await page.waitForTimeout(400)
await page.getByRole('button', { name: '删除字典 E2E 子域字典' }).click()
await page.getByRole('dialog').waitFor()
await page.getByRole('dialog').getByRole('button', { name: '删除' }).click()
await page.waitForTimeout(800)
check(!(await page.locator('body').innerText()).includes('e2e-subs.txt'), 'dictionary is removed after delete')

// reset the renamed tool
await page.getByRole('tab', { name: /扫描工具/ }).click()
await page.waitForTimeout(400)
const bruteCard2 = page.locator('div').filter({ has: page.getByRole('heading', { name: '子域名爆破（自定义）' }) }).filter({ has: page.getByRole('button', { name: '配置' }) }).last()
await bruteCard2.getByRole('button', { name: '配置' }).click()
await page.getByRole('dialog').waitFor()
await page.waitForTimeout(250)
await page.getByRole('dialog').getByRole('button', { name: '恢复默认' }).click()
await page.waitForTimeout(700)
await page.keyboard.press('Escape')

fs.rmSync(scriptPath, { force: true })

await browser.close()

console.log('\nconsole errors:', consoleErrors.length ? consoleErrors : 'none')
if (consoleErrors.length) failures.push('console errors: ' + consoleErrors.join(' | '))
if (failures.length) {
  console.error('\nFAILED:', failures)
  process.exit(1)
}
console.log('\nALL TOOL / DICTIONARY CHECKS PASSED')

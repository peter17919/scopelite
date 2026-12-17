// Browser check for the enterprise hierarchy interactions:
//   · stat tiles are clickable and open a filterable list with the same count
//   · clicking a row navigates to the asset detail / chain view
//   · root-domain subdomain trees expand/collapse (per root and for the whole
//     enterprise), and root-level count chips are clickable.
// Seeds a few hostnames under the demo root through the API and removes them again.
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

await page.goto(base + '/login', { waitUntil: 'networkidle' })
await page.fill('input[autocomplete="username"]', 'admin')
await page.fill('input[type="password"]', 'admin123')
await page.click('button[type="submit"]')
await page.waitForURL('**/dashboard', { timeout: 10000 })

// ---------------------------------------------------------------- seed data
const seed = await page.evaluate(async () => {
  const call = async (method, p, body) => {
    const res = await fetch(p, {
      method,
      headers: body ? { 'Content-Type': 'application/json' } : {},
      body: body ? JSON.stringify(body) : undefined,
    })
    const text = await res.text()
    let data = null
    try {
      data = text ? JSON.parse(text) : null
    } catch {
      data = text
    }
    if (!res.ok) throw new Error(`${method} ${p} → ${res.status} ${text}`)
    return data
  }
  for (const host of ['www.localhost', 'api.localhost', 'mail.localhost']) {
    await call('POST', '/api/assets', { type: 'domain', value: host, project: 'e2e' })
  }
  const assets = await call('GET', '/api/assets?project=e2e&pageSize=200')
  return { created: assets.items.map((a) => a.id) }
})

// ---------------------------------------------------------------- helpers
async function openEnterprise(name) {
  await page.goto(base + '/assets', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('h1')
  await page.waitForTimeout(700)
  await page.getByRole('button', { name: new RegExp(name) }).first().click()
  await page.waitForTimeout(700)
}

const tileCount = (label) =>
  page.evaluate((l) => {
    const btn = [...document.querySelectorAll('button[aria-label]')].find((b) =>
      (b.getAttribute('aria-label') || '').startsWith(`查看${l}列表`),
    )
    return btn ? Number((btn.getAttribute('aria-label').match(/共 (\d+) 项/) || [])[1] || 0) : null
  }, label)

// ---------------------------------------------------------------- stat tiles
await openEnterprise('Acme 集团')

const subCount = await tileCount('子域名')
const ipCount = await tileCount('IP')
const portCount = await tileCount('端口')
const urlCount = await tileCount('URL')
check(subCount !== null, `subdomain tile is a clickable button (${subCount})`)
check(ipCount !== null && ipCount > 0, `ip tile is a clickable button (${ipCount})`)
check(portCount !== null && portCount > 0, `port tile is a clickable button (${portCount})`)
check(urlCount !== null && urlCount > 0, `url tile is a clickable button (${urlCount})`)

await page.getByRole('button', { name: /^查看子域名列表/ }).first().click()
await page.getByRole('dialog').waitFor()
await page.waitForTimeout(300)
const dialogText = await page.getByRole('dialog').innerText()
check(dialogText.includes('子域名列表'), 'subdomain tile opens the 子域名列表 dialog')
check(dialogText.includes(`${subCount} 项`), `dialog header reports the tile count (${subCount})`)
const rowCount = await page.locator('[role="dialog"] .divide-y > button').count()
check(rowCount === subCount, `dialog lists ${subCount} rows (got ${rowCount})`)
check(subCount >= 2, `seeded root has multiple subdomains for filtering (${subCount})`)
await page.screenshot({ path: path.join(outDir, 'stats-dialog.png') })

await page.getByRole('dialog').getByRole('textbox').fill('api')
await page.waitForTimeout(250)
const filteredRows = await page.locator('[role="dialog"] .divide-y > button').count()
check(filteredRows === 1 && filteredRows < subCount, `filter narrows the list (${filteredRows} < ${subCount})`)
await page.getByRole('dialog').getByRole('textbox').fill('')
await page.waitForTimeout(200)

const firstRow = page.locator('[role="dialog"] .divide-y > button').first()
const rowLabel = (await firstRow.innerText()).split('\n')[0]
await firstRow.click()
await page.waitForTimeout(700)
const afterRowClick = page.url()
check(
  afterRowClick.includes('view=flat') || afterRowClick.includes('root='),
  `clicking a row opens the item (${rowLabel} → ${afterRowClick.replace(base, '')})`,
)
check((await page.getByRole('dialog').filter({ hasText: '列表' }).count()) === 0, 'the list dialog closes after clicking a row')

// ---------------------------------------------------------------- aggregated port / service dialogs
await openEnterprise('Acme 集团')
{
  const dialogLoc = page.getByRole('dialog')
  await page.getByRole('button', { name: /^查看端口列表/ }).first().click()
  await dialogLoc.waitFor()
  await page.waitForTimeout(350)
  const t = await dialogLoc.innerText()
  check(t.includes('端口聚合'), 'port tile opens the aggregated 端口聚合 dialog')
  const m = t.match(/共 (\d+) 条 IP:端口记录，按端口号聚合为 (\d+) 组/)
  check(Boolean(m) && Number(m[2]) > 0 && Number(m[2]) <= Number(m[1]), `port records are grouped by port number (${m ? m[1] + ' → ' + m[2] : 'no summary'})`)
  check(t.includes('域名') && t.includes('IP') && /\d+\/(tcp|udp)/.test(t), 'each port group lists its domains and IPs')
  check(!/127\.0\.0\.1:\d+/.test(t), 'port dialog no longer dumps ip:port entries')
  await page.screenshot({ path: path.join(outDir, 'port-aggregated.png') })

  await dialogLoc.getByRole('textbox').fill('8080')
  await page.waitForTimeout(250)
  const ft = await dialogLoc.innerText()
  check(ft.includes('8080/') && !ft.includes('443/tcp'), 'port dialog filter matches port number and domains/IPs')
  await dialogLoc.getByRole('textbox').fill('no-such-port-xyz')
  await page.waitForTimeout(250)
  check((await dialogLoc.innerText()).includes('没有匹配的条目'), 'port dialog shows empty state for unmatched filter')
  await page.keyboard.press('Escape')
  await page.waitForTimeout(250)

  await page.getByRole('button', { name: /^查看服务列表/ }).first().click()
  await dialogLoc.waitFor()
  await page.waitForTimeout(350)
  const st = await dialogLoc.innerText()
  check(st.includes('服务聚合'), 'service tile opens the aggregated 服务聚合 dialog')
  check(/按服务聚合为 \d+ 组/.test(st), 'service dialog summary mentions service grouping')
  check(/http|https|ssh|mysql|redis/i.test(st), 'service groups use service names')
  check(st.includes('域名') && st.includes('IP') && /\d+\/tcp/.test(st), 'service group lists ports, domains and IPs')
  check(!st.includes('127.0.0.1:8080'), 'service dialog no longer dumps ip:port · service strings')
  await page.screenshot({ path: path.join(outDir, 'service-aggregated.png') })

  // An IP chip inside a group opens the asset detail.
  const ipChip = dialogLoc.getByRole('button', { name: /^查看IP / }).first()
  if ((await ipChip.count()) > 0) {
    await ipChip.click()
    await page.waitForTimeout(600)
    check(page.url().includes('view=flat'), 'clicking an IP chip opens the asset detail')
    check((await dialogLoc.filter({ hasText: '聚合' }).count()) === 0, 'aggregated dialog closes after opening an item')
  }
}

// ---------------------------------------------------------------- subdomain show/hide
await openEnterprise('Acme 集团')
const rootCards = page.locator('section').filter({ has: page.getByRole('button', { name: '串式链路' }) })
const cardCount = await rootCards.count()
check(cardCount >= 2, `root domain cards are rendered (${cardCount})`)

// 1) default state: every root card is collapsed to just the root domain row
const initialSummaries = await page.locator('section details summary').count()
check(initialSummaries === cardCount, `default: only one row per root card (${initialSummaries} = ${cardCount})`)
const initialDetailsOpen = await page.locator('section details[open]').count()
check(initialDetailsOpen === 0, `default: no node is expanded, not even the first subdomain (${initialDetailsOpen} open)`)
const initialBody = await page.locator('body').innerText()
check(!initialBody.includes('www.localhost') && !initialBody.includes('api.localhost'), 'default: subdomain rows are hidden')
check(/已收起 \d+ 个子域名/.test(initialBody), 'default: collapsed cards show the "已收起 N 个子域名" hint')
await page.screenshot({ path: path.join(outDir, 'hierarchy-default-collapsed.png') })

const rootNames = await page.evaluate(() => {
  const secs = [...document.querySelectorAll('section')].filter((s) => s.textContent?.includes('串式链路'))
  return secs.map((s) => {
    const btn = [...s.querySelectorAll('button')].find((b) => /^[a-z0-9.-]+$/i.test((b.textContent || '').trim()))
    return btn ? (btn.textContent || '').trim() : ''
  })
})
const localhostIdx = rootNames.indexOf('localhost')
check(localhostIdx >= 0, `found the localhost root card (${rootNames.join(', ')})`)
const localhostCard = rootCards.nth(localhostIdx)

// 2) expanding one root shows its rows but keeps every node collapsed
await localhostCard.getByRole('button', { name: /^展开 localhost 的子域名$/ }).click()
await page.waitForTimeout(400)
const expandedRows = await localhostCard.locator('summary').count()
check(expandedRows > 1, `展开子域名 shows the subdomain rows (${expandedRows} rows)`)
const expandedOpen = await localhostCard.locator('details[open]').count()
check(expandedOpen === 0, `subdomain nodes stay collapsed after expanding the list (${expandedOpen} open)`)
const expandedText = await localhostCard.innerText()
check(expandedText.includes('www.localhost') || expandedText.includes('api.localhost'), 'expanded list shows real subdomains')
await page.screenshot({ path: path.join(outDir, 'hierarchy-expanded.png') })

// 3) per-root collapse hides them again
await localhostCard.getByRole('button', { name: /^收起 localhost 的子域名$/ }).click()
await page.waitForTimeout(350)
check((await localhostCard.locator('summary').count()) === 1, '收起子域名 leaves only the root domain row')

// 4) enterprise-level expand / collapse
await page.getByRole('button', { name: '展开全部子域名' }).click()
await page.waitForTimeout(500)
const allRows = await page.locator('section details summary').count()
check(allRows > cardCount, `展开全部子域名 shows every subdomain (${allRows})`)
check((await page.locator('section details[open]').count()) === 0, 'expanding all still leaves every node collapsed')
await page.screenshot({ path: path.join(outDir, 'hierarchy-expanded-all.png') })

await page.getByRole('button', { name: '收起全部子域名' }).click()
await page.waitForTimeout(450)
check((await page.locator('section details summary').count()) === cardCount, `收起全部子域名 keeps one root row per card (${cardCount})`)

// 5) opening one subdomain works and does not auto-open the others
await localhostCard.getByRole('button', { name: /^展开 localhost 的子域名$/ }).click()
await page.waitForTimeout(400)
await localhostCard.locator('summary').first().click()
await page.waitForTimeout(250)
check((await localhostCard.locator('details[open]').count()) === 1, 'clicking one summary opens only that node')
await page.screenshot({ path: path.join(outDir, 'hierarchy-collapsed.png') })

// 6) root-level count chip still opens the scoped list
const chip = localhostCard.getByRole('button', { name: /^查看(子域名|IP|端口|服务|URL)列表/ }).first()
const chipLabel = (await chip.getAttribute('aria-label')) || ''
const chipCount = Number((chipLabel.match(/共 (\d+) 项/) || [])[1] || -1)
await chip.click()
await page.getByRole('dialog').waitFor()
await page.waitForTimeout(300)
const scopedRowCount = await page.locator('[role="dialog"] .divide-y > button').count()
check(chipCount === scopedRowCount, `root chip opens a scoped list matching its count (${chipCount} = ${scopedRowCount})`)
await page.keyboard.press('Escape')
await page.waitForTimeout(200)

// ---------------------------------------------------------------- cleanup
await page.evaluate(async (ids) => {
  for (const id of ids) await fetch(`/api/assets/${id}`, { method: 'DELETE' })
}, seed.created)

await browser.close()

console.log('\nconsole errors:', consoleErrors.length ? consoleErrors : 'none')
if (consoleErrors.length) failures.push('console errors: ' + consoleErrors.join(' | '))
if (failures.length) {
  console.error('\nFAILED:', failures)
  process.exit(1)
}
console.log('\nALL STAT / EXPAND CHECKS PASSED')

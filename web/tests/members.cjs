// Run from web/ after npm run build. All requests are intercepted in a fresh Chrome context.
const assert = require('node:assert/strict')
const path = require('node:path')
const { chromium } = require('playwright')
const dist = path.resolve(process.env.ORBIT_DIST || path.join(__dirname, '../dist'))
const network = { nwid: 'abc123def0000001', name: 'Lab', private: true, routes: [] }
const controller = network.nwid.slice(0, 10)

function devices(count) {
  return Array.from({ length: count }, (_, i) => ({
    name: 'Device ' + (i + 1), address: (i + 1).toString(16).padStart(10, '0'),
    authorized: true, activeBridge: false,
    ipAssignments: ['10.0.' + Math.floor(i / 250) + '.' + (2 + i % 250)],
    peer: { versionMajor: 1, latency: 1 + i % 75, paths: [{ active: true, expired: false }] },
  }))
}

async function setup(browser, reply, locale = 'ru-RU', mockClock = false, failFirstStatus = false) {
  const page = await browser.newPage({ locale, viewport: { width: 1366, height: 840 } })
  page.setDefaultTimeout(10000)
  if (mockClock) await page.clock.install()
  const errors = []
  page.on('pageerror', err => errors.push(err.message))
  const responses = {
    '/api/setup/status': { needsSetup: false },
    '/api/me': { username: 'tester', role: 'owner', version: '0.1.21' },
    '/api/status': { address: controller, online: true },
    '/api/organizations': [],
    ['/api/networks/' + network.nwid]: network,
  }
  await page.route('**/*', async route => {
    const { hostname, pathname } = new URL(route.request().url())
    if (hostname !== 'orbit.test') return route.abort()
    if (pathname.startsWith('/api/')) {
      if (pathname === '/api/status' && failFirstStatus) {
        failFirstStatus = false
        return route.fulfill({ status: 502, json: { error: 'test outage' } })
      }
      if (pathname.endsWith('/members')) return reply(route)
      if (Object.hasOwn(responses, pathname)) return route.fulfill({ json: responses[pathname] })
      return route.fulfill({ status: 404, json: { error: 'unexpected request' } })
    }
    const asset = pathname.startsWith('/networks/') ? '/index.html' : pathname
    return route.fulfill({ path: path.join(dist, asset) })
  })
  const expectRetry = failFirstStatus
  await page.goto('http://orbit.test/networks/' + network.nwid)
  if (expectRetry) {
    const warning = page.locator('.zp-page .zp-empty[role=alert]')
    await warning.waitFor()
    assert.match(await warning.innerText(), /Не удалось загрузить сеть/)
    await warning.getByRole('button', { name: 'Повторить' }).click()
  }
  await page.getByRole('tab').nth(1).click()
  await page.locator('.members-header').waitFor()
  return { page, errors }
}

async function benchmark(browser, count) {
  const body = JSON.stringify(devices(count))
  let requests = 0
  let release
  const gate = new Promise(resolve => { release = resolve })
  const { page, errors } = await setup(browser, async route => {
    requests++
    await gate
    await route.fulfill({ contentType: 'application/json', body }).catch(() => {})
  })
  try {
    // Drop page startup and the navigation delay. Include JSON parsing, Vue, layout and a frame.
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => {
      const table = document.querySelector('.members-header').parentElement
      const observer = new MutationObserver(() => {
        if (!table.querySelector('tbody tr')) return
        observer.disconnect()
        requestAnimationFrame(() => requestAnimationFrame(() => {
          window.measured = {
            ms: performance.now() - start,
            rows: table.querySelectorAll('tbody tr').length,
            header: table.querySelector('.members-header').innerText,
          }
        }))
      })
      observer.observe(table, { childList: true, subtree: true })
      const start = performance.now()
      resolve()
    }))))
    const crash = new Promise((_, reject) => page.once('crash', () => reject(new Error('renderer crashed'))))
    release()
    await Promise.race([crash, page.waitForFunction(() => window.measured, null, { timeout: 45000 })])
    const { ms, rows, header } = await page.evaluate(() => window.measured)
    assert(header.includes('(' + count + ')'))
    assert.deepEqual(errors, [])
    console.log(JSON.stringify({ count, ms: +ms.toFixed(1), rows, requests, bytes: Buffer.byteLength(body) }))
  } catch (err) {
    console.error(count, err.message)
    throw err
  } finally { await page.close() }
}

async function scenarios(browser) {
  const members = devices(100)
  members[1].peer.paths = []
  delete members[2].peer
  members[3].peer.paths = [{ active: true, expired: true }]
  members[4].authorized = false
  members[5].address = controller
  members[6].peer.paths = [{ active: false, expired: false }]
  members[7].peer = { versionMajor: -1, latency: 7 }
  members[8].peer.tunneled = true
  members[9].peer.paths = [null]
  members[10].peer.latency = -1
  let mode = 'ok'
  let calls = 0
  let releaseRetry
  async function reply(route) {
    calls++
    if (mode === 'hold') await new Promise(resolve => { releaseRetry = resolve })
    if (mode === 'error') return route.fulfill({ status: 502, json: { error: 'test outage' } })
    if (mode === 'disconnect') return route.abort('connectionfailed')
    if (mode === 'no peers') return route.fulfill({ json: members.map(m => ({ ...m, peer: undefined, peerUnavailable: true })) })
    return route.fulfill({ json: members })
  }
  const { page, errors } = await setup(browser, reply, 'ru-RU', true)
  const rows = page.locator('.members-header').locator('..').locator('tbody tr')
  const notice = page.locator('.status-notice')
  const retry = notice.getByRole('button', { name: 'Повторить' })
  const tabs = page.getByRole('tab')
  async function checkStale() {
    await notice.waitFor()
    assert.match(await notice.innerText(), /Последнее успешное обновление \d\d:\d\d:\d\d/)
    assert.equal(await rows.count(), 25)
    assert.equal(await rows.locator('.online,.offline,.relay').count(), 0)
    assert.equal(await rows.locator('.unknown').count(), 23)
    assert.equal(await rows.first().locator('.unknown').innerText(), 'Нет данных')
  }
  try {
    await rows.nth(24).waitFor()
    assert.equal(calls, 1)
    assert.equal(await rows.count(), 25)
    const status = await rows.locator('td:nth-child(5)').allInnerTexts()
    assert.deepEqual(status.slice(0, 11), [
      'В сети · 1 мс', 'Через ретранслятор', 'Не в сети', 'Нет данных', 'Ждёт одобрения',
      'Контроллер', 'Нет данных', 'Нет данных', 'Через ретранслятор', 'Нет данных', 'В сети',
    ])
    await tabs.nth(0).click()
    assert.equal(await page.locator('.devices .online').count(), 1)
    assert.equal(await page.locator('.devices .offline').count(), 1)
    assert.equal(await page.locator('.devices .unknown').count(), 2)
    await tabs.nth(1).click()
    const buttons = page.locator('.member-pages button')
    for (let i = 0; i < 3; i++) await buttons.last().click()
    assert.equal(await rows.last().locator('input[type=text]').inputValue(), 'Device 100')
    await buttons.first().click()
    const search = page.getByRole('searchbox')
    for (const term of ['10.0.0.101', 'device 100', '0000000064']) {
      await search.fill(term)
      assert.equal(await rows.count(), 1)
      assert.equal(await rows.first().locator('input[type=text]').inputValue(), 'Device 100')
    }
    await search.fill('absent')
    await page.getByText('Устройства не найдены').waitFor()
    await search.fill('')
    assert.equal(calls, 1)

    mode = 'no peers'
    await page.clock.fastForward(31000)
    await checkStale()
    assert.equal(calls, 2)
    await tabs.nth(0).click()
    assert.equal(await page.locator('.devices .unknown').count(), 5)
    assert.equal(await page.locator('.links .online').count(), 0)
    await tabs.nth(1).click()
    mode = 'hold'
    const position = await retry.boundingBox()
    await retry.click()
    await page.waitForFunction(() => document.querySelector('.status-notice button')?.disabled)
    for (const delay of [16, 64, 120]) {
      await page.clock.fastForward(delay)
      assert.deepEqual(await retry.boundingBox(), position)
    }
    mode = 'ok'
    releaseRetry()
    await notice.waitFor({ state: 'hidden' })
    await rows.first().locator('.online').waitFor()
    for (const failure of ['error', 'disconnect']) {
      mode = failure
      await page.clock.fastForward(31000)
      await checkStale()
      mode = 'ok'
      await retry.click()
      await notice.waitFor({ state: 'hidden' })
      await rows.first().locator('.online').waitFor()
    }
    const beforeHide = calls
    await page.evaluate(() => Object.defineProperty(document, 'hidden', { configurable: true, value: true }))
    await page.clock.fastForward(61000)
    await checkStale()
    assert.equal(calls, beforeHide)
    await page.evaluate(() => {
      delete document.hidden
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await notice.waitFor({ state: 'hidden' })
    await rows.first().locator('.online').waitFor()
    assert.equal(calls, beforeHide + 1)
    assert.deepEqual(errors, [])
    console.log('RU: shared status, paging, search, partial failure, outage, expiry and recovery OK')
  } finally { await page.close() }

  mode = 'error'
  const first = await setup(browser, reply, 'en-US')
  try {
    const warning = first.page.locator('.status-notice')
    await warning.waitFor()
    assert.match(await warning.innerText(), /Could not load members/)
    assert.doesNotMatch(await warning.innerText(), /Last successful update/)
    assert.equal(await first.page.getByText(/No members yet/).count(), 0)
    mode = 'ok'
    await warning.getByRole('button', { name: 'Retry' }).click()
    await warning.waitFor({ state: 'hidden' })
    await first.page.locator('tbody .online').first().waitFor()
    assert.deepEqual(first.errors, [])
    console.log('EN: first request failure and retry OK')
  } finally { await first.page.close() }

  let down = false
  const twelve = devices(12)
  delete twelve[11].peer
  const test = await setup(browser, route => down ? route.abort('connectionfailed') :
    route.fulfill({ json: twelve }), 'ru-RU', true, true)
  try {
    const table = test.page.locator('.members-header').locator('..').locator('tbody')
    await table.locator('.offline').waitFor()
    assert.equal(await table.locator('.online').count(), 11)
    assert.equal(await test.page.locator('.member-search,.member-pages').count(), 0)
    down = true
    await test.page.clock.fastForward(31000)
    await test.page.locator('.status-notice').waitFor()
    assert.equal(await table.locator('tr').count(), 12)
    assert.equal(await table.locator('.unknown').count(), 12)
    down = false
    await test.page.clock.fastForward(31000)
    await table.locator('.offline').waitFor()
    assert.equal(await table.locator('.online').count(), 11)
    assert.deepEqual(test.errors, [])
    console.log('RU: initial controller outage, 12 devices retained, automatic recovery OK')
  } finally { await test.page.close() }
}

async function main() {
  const browser = await chromium.launch({ channel: 'chrome', headless: true,
    args: ['--js-flags=--max-old-space-size=512'] })
  console.log('Chrome', browser.version())
  try {
    if (process.argv[2] === '--check') {
      await scenarios(browser)
      return
    }
    for (const n of process.argv.length > 2 ? process.argv.slice(2).map(Number) : [100, 1000, 10000]) {
      for (let i = 0; i < 3; i++) {
        const watchdog = setTimeout(() => {
          console.error(n, 'benchmark exceeded 60 seconds')
          process.exit(1)
        }, 60000)
        try { await benchmark(browser, n) }
        finally { clearTimeout(watchdog) }
      }
    }
  } finally { await browser.close() }
}
main().catch(err => { console.error(err); process.exitCode = 1 })

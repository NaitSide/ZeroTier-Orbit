// Run with a freshly built local Orbit binary. Only the controller is simulated.
const assert = require('node:assert/strict')
const http = require('node:http')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { once } = require('node:events')
const { spawn } = require('node:child_process')
const { chromium } = require('playwright')

const networks = ['Alpha network', 'Beta network', 'Personal'].map((name, i) => ({
  nwid: 'abc123def000000' + (i + 1), name, private: true, routes: [{ target: '10.0.' + i + '.0/24' }],
}))
const member = { name: 'Lab device', address: '0000000001', authorized: true, ipAssignments: ['10.0.0.2'] }
const mock = http.createServer((req, res) => {
  const net = networks.find(n => req.url.startsWith('/controller/network/' + n.nwid))
  let body
  if (req.url === '/status') body = { address: 'abc123def0', online: true }
  else if (req.url === '/controller/network') body = networks.map(n => n.nwid)
  else if (req.url === '/peer') body = [{ address: member.address, latency: 4, paths: [{ active: true }] }]
  else if (net && req.url.endsWith('/member')) body = { [member.address]: 1 }
  else if (net && req.url.endsWith('/' + member.address)) body = member
  else if (net) body = net
  res.writeHead(body && req.method === 'GET' ? 200 : 404, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(body ?? {}))
})

async function listen(server) {
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  return '127.0.0.1:' + server.address().port
}

async function check(browser, baseURL) {
  const page = await browser.newPage({ baseURL, locale: 'ru-RU' })
  page.setDefaultTimeout(10000)
  const errors = []
  page.on('pageerror', err => errors.push(err.message))
  await page.route('**/*', route =>
    new URL(route.request().url()).origin === baseURL ? route.continue() : route.abort())
  const admin = await browser.newContext({ baseURL })
  const post = async (client, url, data) => {
    const response = await client.request.post('/api/' + url, { data })
    assert(response.ok(), url + ' returned ' + response.status())
    return response
  }
  const credentials = { username: 'owner', password: 'owner-fixture' }
  await post(page, 'setup', credentials)
  await post(admin, 'login', credentials)
  await post(admin, 'users', { name: 'reader', password: 'reader-fixture' })
  const orgs = []
  for (const [i, name] of ['Alpha', 'Beta'].entries()) {
    const org = await (await post(admin, 'organizations', { name })).json()
    orgs.push(org.id)
    await post(admin, 'organizations/' + org.id + '/networks/' + networks[i].nwid)
  }

  await page.goto('/')
  const table = page.locator('.zp-page tbody')
  await table.getByText('Personal').waitFor()
  assert.equal(await table.locator('tr').count(), 3)
  await page.locator('.sidebar').getByText('Alpha', { exact: true }).click()
  await page.getByRole('tab', { name: 'Участники' }).click()
  await page.getByRole('button', { name: 'Добавить участника' }).click()
  await page.locator('#newMemberName').fill('reader')
  await page.getByRole('dialog').getByRole('button', { name: 'Добавить', exact: true }).click()
  await table.getByText('reader').waitFor({ state: 'attached' })
  await page.getByRole('tab', { name: 'Участники' }).click()
  await table.getByText('reader').waitFor()
  await table.getByText('Только просмотр').waitFor()
  await page.locator('.user-button').click()
  await page.getByText('Выйти', { exact: true }).click()
  await page.locator('#username').fill('reader')
  await page.locator('#password').fill('reader-fixture')
  await page.getByRole('button', { name: 'Войти' }).click()
  await page.locator('#profile-currentPassword').waitFor()
  await page.goto('/users')
  await page.locator('#profile-currentPassword').fill('reader-fixture')
  await page.locator('#profile-newPassword').fill('updated-fixture')
  await page.locator('#profile-confirmPassword').fill('updated-fixture')
  await page.getByRole('button', { name: 'Сменить пароль' }).click()
  await table.getByText('Alpha network').waitFor()
  assert.equal(await table.locator('tr').count(), 1)
  assert.equal(await page.locator('.nav-add,.sidebar a[href="/users"],.sidebar a[href="/moons"],.sidebar a[href="/activity"]').count(), 0)
  assert.doesNotMatch(await page.locator('body').innerText(), /Beta|Personal|Добавить сеть/)
  await page.goto('/organizations/' + orgs[0])
  await table.getByText('Alpha network').click()
  await page.getByRole('tab', { name: 'Участники' }).click()
  await page.locator('.members-header').locator('..').getByText('Lab device').waitFor()
  assert.equal(await page.getByRole('tab').count(), 2)
  assert.equal(await page.locator('.members-header button,tbody input,tbody button,.network-title button').count(), 0)
  assert.match(await page.locator('tbody').innerText(), /4 мс/)
  // Remove membership in a separate owner session while the card remains open.
  const removed = await admin.request.delete('/api/organizations/' + orgs[0] + '/members/reader')
  assert.equal(removed.status(), 200)
  await page.getByRole('tab', { name: 'Обзор' }).click()
  await page.getByRole('button', { name: 'Обновить' }).click()
  await page.getByText('Нет доступа', { exact: false }).waitFor()
  assert.doesNotMatch(await page.locator('body').innerText(), /Lab device|Alpha network/)
  await page.goto('/networks/' + networks[1].nwid)
  await page.getByText('Нет доступа', { exact: false }).waitFor()
  for (const route of ['/users', '/moons', '/activity']) {
    await page.goto(route)
    await page.getByText(/Пока нет доступных сетей/).waitFor()
    assert.equal(new URL(page.url()).pathname, '/')
    assert.equal(await page.getByRole('dialog').count(), 0)
  }
  await page.goto('/account')
  await page.locator('#profile-currentPassword').waitFor()
  assert.doesNotMatch(await page.locator('body').innerText(), /API tokens/)
  assert.deepEqual(errors, [])
  console.log('Owner, viewer, first password change, account switch, organization removal and direct links OK')
}

async function main() {
  assert(process.argv[2], 'Pass the path to the locally built Orbit executable')
  const binary = fs.realpathSync(process.argv[2])
  const temp = fs.realpathSync(os.tmpdir())
  const dir = fs.mkdtempSync(path.join(temp, 'orbit-access-test-'))
  let browser, child
  try {
    const token = path.join(dir, 'fixture')
    fs.writeFileSync(token, 'test-only')
    const controller = await listen(mock)
    const reservation = http.createServer()
    const address = await listen(reservation)
    await new Promise(resolve => reservation.close(resolve))
    const baseURL = 'http://' + address
    child = spawn(binary, [], {
      cwd: dir, windowsHide: true, stdio: 'ignore',
      env: { ...process.env, ORBIT_DATA_DIR: dir, ORBIT_ZT_AUTHTOKEN: token, ORBIT_LISTEN: address,
        ORBIT_ZT_URL: 'http://' + controller, ORBIT_GATEWAY_SOCKET: '', ORBIT_OWNER: '' },
    })
    for (let i = 0; i < 100; i++) {
      if (child.exitCode != null) throw new Error('Orbit stopped before the test')
      if (await fetch(baseURL + '/healthz').then(r => r.ok).catch(() => false)) break
      if (i === 99) throw new Error('Orbit failed to start')
      await new Promise(resolve => setTimeout(resolve, 100))
    }
    browser = await chromium.launch({ channel: 'chrome', headless: true })
    await check(browser, baseURL)
  } finally {
    if (browser) await browser.close()
    if (child && child.exitCode == null && child.pid) {
      const closed = once(child, 'close')
      child.kill()
      await closed
    }
    mock.close()
    if (path.dirname(dir) === temp && fs.realpathSync(dir) === dir && path.basename(dir).startsWith('orbit-access-test-')) {
      fs.rmSync(dir, { recursive: true, force: true })
    }
  }
}

main().catch(error => { console.error(error); process.exitCode = 1 })

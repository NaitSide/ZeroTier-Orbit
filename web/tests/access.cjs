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
  if (net && req.method === 'DELETE' && req.url === '/controller/network/' + net.nwid) {
    networks.splice(networks.indexOf(net), 1)
    res.writeHead(200, { 'Content-Type': 'application/json' })
    res.end('{}')
    return
  }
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
  await page.goto('/')
  const table = page.locator('.zp-page tbody')
  await table.getByText('Personal').waitFor()
  assert.equal(await table.locator('tr').count(), 3)
  const row = table.getByRole('row').filter({ hasText: 'Personal' })
  const personalActions = () => row.getByRole('button').click()
  const dialog = page.getByRole('dialog')
  assert.equal(await page.locator('.sidebar').getByText('Группы сетей').count(), 0)
  assert.equal(await page.getByRole('columnheader', { name: 'Группа' }).count(), 0)
  await personalActions()
  await page.getByText('Создать группу', { exact: true }).click()
  await page.locator('#group-name').fill('Test folder')
  await dialog.getByRole('button', { name: 'Создать группу' }).click()
  await row.getByText('Test folder').waitFor()
  await table.getByRole('row').filter({ hasText: 'Alpha network' }).getByText('—', { exact: true }).first().waitFor()
  await personalActions()
  await page.getByText('Убрать из группы', { exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Убрать' }).click()
  await page.getByRole('columnheader', { name: 'Группа' }).waitFor({ state: 'detached' })
  await page.locator('.sidebar').getByText('Test folder').click()
  await page.getByRole('tab', { name: 'Настройки' }).click()
  await page.getByRole('button', { name: 'Удалить группу' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Удалить', exact: true }).click()
  await table.getByText('Personal').waitFor()
  console.log('First group and conditional sidebar/column OK')
  await page.evaluate(() => localStorage.setItem('orbit.language', 'en'))
  await page.reload()
  await table.getByText('Personal').waitFor()
  await personalActions()
  await page.getByText('Create group', { exact: true }).waitFor()
  await page.keyboard.press('Escape')
  await page.evaluate(() => localStorage.setItem('orbit.language', 'ru'))
  const orgs = []
  for (const [i, name] of ['Alpha', 'Beta'].entries()) {
    const org = await (await post(admin, 'organizations', { name })).json()
    orgs.push(org.id)
    await post(admin, 'organizations/' + org.id + '/networks/' + networks[i].nwid)
  }

  await page.reload()
  await table.getByText('Alpha network').waitFor()
  await personalActions()
  await page.getByText('Добавить в группу', { exact: true }).click()
  await dialog.getByRole('combobox').click()
  await page.getByRole('option', { name: 'Alpha' }).click()
  await dialog.locator('.group-access').waitFor()
  const gap = await dialog.evaluate(el => el.querySelector('.group-access').getBoundingClientRect().top - el.querySelector('.p-select').getBoundingClientRect().bottom)
  assert(Math.abs(gap - 12) < 0.1)
  assert.match(await dialog.locator('.group-access').innerText(), /^Alpha — участники/)
  await dialog.getByRole('button', { name: 'Добавить', exact: true }).click()
  await row.getByText('Alpha').waitFor()

  await personalActions()
  await page.getByText('Убрать из группы', { exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Убрать' }).click()
  await row.getByText('Alpha').waitFor({ state: 'detached' })
  await page.locator('.sidebar').getByText('Alpha', { exact: true }).click()
  const nav = name => page.locator('.sidebar').getByText(name, { exact: true })
  const title = name => page.getByRole('heading', { name, exact: true }).waitFor()
  const tab = name => page.getByRole('tab', { name, exact: true }).click()
  const button = name => page.getByRole('button', { name, exact: true })
  const actions = () => page.locator('button[aria-label^="Действия с сетью"]').first().click()
  await title('Alpha')
  await table.getByText('Alpha network').waitFor()
  await button('Добавить сеть').click()
  await page.locator('.group-add-menu').waitFor()
  await page.waitForFunction(() => {
    const menu = document.querySelector('.group-add-menu').getBoundingClientRect()
    const anchor = [...document.querySelectorAll('button')].find(item => item.innerText.trim() === 'Добавить сеть').getBoundingClientRect()
    return Math.abs(Math.max(menu.top - anchor.bottom, anchor.top - menu.bottom) - 4) < 0.1
  })
  await page.getByText('Выбрать существующую', { exact: true }).click()
  await dialog.getByRole('combobox').click()
  assert.equal(await page.getByRole('option').count(), 1)
  await page.getByRole('option', { name: /Personal/ }).click()
  await dialog.getByRole('button', { name: 'Добавить', exact: true }).click()
  await table.getByText('Personal').waitFor()
  await table.getByRole('row').filter({ hasText: 'Personal' }).getByRole('button').click()
  await page.getByText('Убрать из группы', { exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Убрать' }).click()
  await table.getByText('Personal').waitFor({ state: 'detached' })
  console.log('Assign personal network from both views OK')
  await title('Alpha')
  await nav('Beta').click()
  await title('Beta')
  assert.equal(await page.locator('.sidebar a[aria-current=page]').innerText().then(s => s.trim()), 'Beta')
  await nav('Alpha').click()
  await title('Alpha')
  await page.goBack()
  await title('Beta')
  await page.goForward()
  await title('Alpha')
  await tab('Настройки')
  assert.equal(await page.locator('#org-name').count(), 0)
  await button('Переименовать группу').click()
  await page.locator('#org-name:focus').waitFor()
  await page.setViewportSize({ width: 390, height: 844 })
  assert(await page.locator('.group-settings').evaluate(el => el.scrollWidth <= el.clientWidth))
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.locator('#org-name').fill('Cancelled')
  await page.locator('#org-name').press('Escape')
  await title('Alpha')
  await button('Переименовать группу').click()
  await page.locator('#org-name').fill('Alpha edited')
  await button('Сохранить название').click()
  await title('Alpha edited')
  await nav('Alpha edited').waitFor()
  await actions()
  await page.getByText('Переместить в другую группу', { exact: true }).click()
  await page.getByRole('dialog').getByRole('combobox').click()
  await page.getByRole('option', { name: 'Beta' }).click()
  await button('Переместить').click()
  await table.getByText('Alpha network').waitFor({ state: 'detached' })
  await nav('Beta').click()
  await table.getByText('Alpha network').waitFor()
  await table.getByText('Beta network').waitFor()
  await post(admin, 'organizations/' + orgs[0] + '/networks/' + networks[0].nwid)
  await nav('Alpha edited').click()
  await table.getByText('Alpha network').waitFor()
  await tab('Настройки')
  await button('Переименовать группу').click()
  await page.locator('#org-name').fill('Alpha')
  await button('Сохранить название').click()
  await title('Alpha')
  await page.setViewportSize({ width: 390, height: 844 })
  const mobileIcon = page.locator('header a[href="/"] img').first()
  await mobileIcon.waitFor()
  assert(await mobileIcon.evaluate(img => img.naturalWidth > 0 && img.clientWidth === 24))
  await page.setViewportSize({ width: 1280, height: 800 })
  await nav('Alpha').waitFor()
  await page.getByText('Alpha network', { exact: true }).waitFor()
  assert(await page.locator('.sidebar img').first().evaluate(img => img.naturalWidth > 0))
  assert.equal(await page.locator('link[rel=icon]').getAttribute('href'), '/favicon.svg')
  assert.equal(await page.locator('.sidebar a[aria-current=page]').innerText().then(s => s.trim()), 'Alpha')
  await button('Добавить сеть').click()
  await page.getByText('Создать сеть', { exact: true }).click()
  await page.locator('.sidebar').getByText('Beta', { exact: true }).evaluate(link => link.click())
  await title('Beta')
  await page.getByRole('dialog').waitFor({ state: 'detached' })
  await nav('Alpha').click()
  await title('Alpha')
  // The dialog belongs to Alpha even when the response arrives after navigation.
  await page.route('**/api/subnet-suggestion', route => route.fulfill({ json: { subnet: '10.77.9.0/24' } }), { times: 1 })
  // The fake controller reuses Alpha's fixture as the new, initially free network.
  const alphaBinding = '/api/organizations/' + orgs[0] + '/networks/' + networks[0].nwid
  assert.equal((await admin.request.delete(alphaBinding)).status(), 200)
  let finishCreate
  const created = new Promise(resolve => { finishCreate = resolve })
  await page.route('**/api/networks', async route => {
    await created
    await route.fulfill({ status: 201, json: networks[0] })
  }, { times: 1 })
  await button('Добавить сеть').click()
  await page.getByText('Создать сеть', { exact: true }).click()
  const pendingCreate = page.waitForRequest(req => req.method() === 'POST' && req.url().endsWith('/api/networks'))
  await button('Создать').click()
  await pendingCreate
  await nav('Beta').evaluate(el => el.click())
  await title('Beta')
  const assigned = page.waitForResponse(resp => new URL(resp.url()).pathname.endsWith('/organizations/' + orgs[0] + '/networks/' + networks[0].nwid))
  finishCreate()
  assert.equal((await assigned).status(), 200)
  await table.getByText('Beta network').waitFor()
  assert.equal(await table.getByText('Alpha network').count(), 0)
  await nav('Alpha').click()
  await title('Alpha')
  const betaURL = '**/api/organizations/' + orgs[1]
  await page.route(betaURL, async route => {
    await new Promise(resolve => setTimeout(resolve, 450))
    await route.continue().catch(() => {})
  }, { times: 1 })
  const pendingBeta = page.waitForRequest(req => req.url().endsWith('/api/organizations/' + orgs[1]))
  await nav('Beta').click()
  await pendingBeta
  await nav('Alpha').click()
  await title('Alpha')
  await page.waitForTimeout(600)
  await table.getByText('Alpha network').waitFor()
  await page.route(betaURL, route => route.fulfill({ status: 503, json: {} }), { times: 1 })
  await nav('Beta').click()
  await button('Повторить').click()
  await title('Beta')
  await page.reload()
  await title('Beta')
  await table.getByText('Beta network').waitFor()
  await actions()
  await page.getByText('Убрать из группы', { exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Убрать' }).click()
  await table.getByText('Beta network').waitFor({ state: 'detached' })
  await post(admin, 'organizations/' + orgs[1] + '/networks/' + networks[1].nwid)
  await page.reload()
  await table.getByText('Beta network').waitFor()
  await tab('Настройки')
  await button('Удалить группу').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Удалить', exact: true }).click()
  await page.waitForURL('/')
  await table.getByText('Beta network').waitFor()
  await nav('Beta').waitFor({ state: 'detached' })
  orgs[1] = (await (await post(admin, 'organizations', { name: 'Beta' })).json()).id
  await post(admin, 'organizations/' + orgs[1] + '/networks/' + networks[1].nwid)
  const disposable = networks[2]
  await post(admin, 'organizations/' + orgs[1] + '/networks/' + disposable.nwid)
  await page.goto('/organizations/' + orgs[1])
  const disposableMenu = table.getByRole('row').filter({ hasText: disposable.name }).getByRole('button')
  await disposableMenu.click()
  await page.getByText('Удалить сеть', { exact: true }).click()
  const confirmation = page.getByRole('alertdialog')
  assert((await confirmation.innerText()).includes(disposable.nwid))
  await confirmation.getByRole('button', { name: 'Отмена' }).click()
  await disposableMenu.click()
  await page.getByText('Удалить сеть', { exact: true }).click()
  await confirmation.getByRole('button', { name: 'Удалить', exact: true }).click()
  await table.getByText(disposable.name).waitFor({ state: 'detached' })
  assert.equal(networks.length, 2)
  console.log('Navigation, rename, move, detach, delete organization OK')
  for (const theme of ['light', 'dark']) {
    await page.evaluate(value => localStorage.setItem('orbit.theme', value), theme)
    await page.goto('/users')
    const icons = page.locator('tbody tr').first().locator('button svg')
    await icons.nth(1).waitFor()
    const [key, trash] = await Promise.all([icons.first().boundingBox(), icons.nth(1).boundingBox()])
    assert.equal(key.height, 18)
    assert.equal(trash.height, 19)
    assert(Math.abs(key.y + key.height / 2 - trash.y - trash.height / 2) <= 0.5)
    await button('Добавить пользователя').click()
    await page.locator('#newUserName').fill('qa')
    await page.locator('#newUserPassword').fill('test-password')
    assert.equal(await page.locator('html.zp-dark').count(), Number(theme === 'dark'))
    await page.goto('/activity')
    await title('Журнал')
  }
  await page.goto('/activity')
  await page.getByText('Группа переименована', { exact: true }).first().waitFor()
  await page.context().clearCookies()
  await page.reload()
  await page.locator('#username').fill(credentials.username)
  await page.locator('#password').fill(credentials.password)
  await button('Войти').click()
  await page.waitForURL('/activity')
  await title('Журнал')
  console.log('Both themes, users, expired session and audit translation OK')
  assert.deepEqual(await page.locator('.sidebar a[href^="/organizations/"]').allTextContents().then(labels => labels.map(label => label.trim())), ['Alpha', 'Beta'])
  await page.goto('/moons')
  let finishRefresh
  const refreshPending = new Promise(resolve => { finishRefresh = resolve })
  let firstMoonRequest = true
  await page.route('**/api/moons', async route => {
    if (!firstMoonRequest) await refreshPending
    firstMoonRequest = false
    await route.fulfill({ json: [{ id: '0000000001', endpoint: '192.0.2.1/9993', file: 'AA==' }] })
  })
  await page.reload()
  const moon = page.getByText('0000000001', { exact: true }).first()
  await moon.waitFor()
  const initial = await moon.boundingBox()
  await button('Обновить').click()
  for (const delay of [60, 120, 140]) {
    await page.waitForTimeout(delay)
    assert.deepEqual(await moon.boundingBox(), initial)
  }
  finishRefresh()
  await page.locator('.p-button-loading').waitFor({ state: 'hidden' })
  assert.deepEqual(await moon.boundingBox(), initial)
  await page.unroute('**/api/moons')
  await page.goto('/organizations/' + orgs[0])
  await page.getByRole('tab', { name: 'Участники' }).click()
  await page.getByRole('button', { name: 'Добавить участника' }).click()
  await page.locator('#newMemberName').click()
  assert.deepEqual(await page.getByRole('option').allTextContents(), ['reader'])
  await page.getByRole('option', { name: 'reader' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Добавить', exact: true }).click()
  await table.getByText('reader').waitFor({ state: 'attached' })
  await page.getByRole('tab', { name: 'Участники' }).click()
  await table.getByText('reader').waitFor()
  await table.getByText('Только просмотр').waitFor()
  await button('Добавить участника').click()
  await page.getByRole('dialog').getByText('Нет доступных пользователей', { exact: true }).first().waitFor()
  assert(await page.getByRole('dialog').getByRole('button', { name: 'Добавить', exact: true }).isDisabled())
  await page.getByRole('dialog').getByRole('button', { name: 'Отмена' }).click()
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
  await table.getByText(networks[0].nwid).waitFor()
  await table.getByText('Alpha', { exact: true }).waitFor()
  assert.equal(await page.locator('.nav-add,.sidebar a[href="/users"],.sidebar a[href="/moons"],.sidebar a[href="/activity"]').count(), 0)
  assert.doesNotMatch(await page.locator('body').innerText(), /Beta|Personal|Создать сеть/)
  assert.equal(await page.locator('button[aria-haspopup=menu].p-button').count(), 0)
  await page.goto('/organizations/' + orgs[0])
  assert.equal(await page.getByRole('button', { name: 'Добавить сеть' }).count(), 0)
  await table.getByText('Alpha network').click()
  await page.getByRole('tab', { name: 'Участники' }).click()
  await page.locator('.members-header').locator('..').getByText('Lab device').waitFor()
  assert.equal(await page.getByRole('tab').count(), 2)
  assert.equal(await page.locator('.members-header button,tbody input,tbody button,.network-title button').count(), 0)
  assert.match(await page.locator('tbody').innerText(), /4 мс/)
  // Remove membership in a separate owner session while the card remains open.
  // The same observer session must see a new binding and lose it on detach.
  const bindingURL = '/api/organizations/' + orgs[0] + '/networks/' + networks[1].nwid
  const networkURLForViewer = '/api/networks/' + networks[1].nwid
  assert.equal((await page.request.get(networkURLForViewer)).status(), 403)
  assert.equal((await page.request.post(bindingURL + '?from=')).status(), 403)
  assert.equal((await admin.request.post(bindingURL + '?from=' + orgs[1])).status(), 200)
  assert.equal((await page.request.get(networkURLForViewer)).status(), 200)
  assert.equal((await admin.request.delete(bindingURL)).status(), 200)
  assert.equal((await page.request.get(networkURLForViewer)).status(), 403)
  console.log('Same viewer session: hidden, shared, revoked OK')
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

async function checkAwg(browser, baseURL, mode) {
  const page = await browser.newPage({ baseURL, locale: 'ru-RU' })
  page.setDefaultTimeout(7500)
  const errors = []
  page.on('pageerror', err => errors.push(err.message))
  const setup = await page.request.post('/api/setup', { data: { username: 'owner', password: 'owner-fixture' } })
  assert.equal(setup.status(), 201)
  await page.goto('/')
  const dialog = page.getByRole('dialog')
  if (mode === 'both') {
    await page.getByText('Personal', { exact: true }).waitFor()
    await page.getByRole('button', { name: 'Создать сеть' }).click()
    await dialog.locator('#wizard-engine').click()
    await page.getByRole('option', { name: 'AmneziaWG' }).click()
  } else {
    await dialog.waitFor()
    assert.equal(await page.locator('#wizard-engine, a[href="/moons"]').count(), 0)
  }
  await dialog.locator('#wizard-name').fill('AWG lab')
  await dialog.getByText('10.0.77.1 – 10.0.77.254', { exact: true }).waitFor()
  await dialog.getByRole('button', { name: 'Создать', exact: true }).click()
  await page.getByText('Активность сети', { exact: true }).waitFor()
  await page.getByText(/Пакетов получено/).waitFor()
  await page.getByRole('tab', { name: 'Участники' }).click()
  await page.getByRole('button', { name: 'Добавить устройство' }).click()
  await dialog.locator('#device-name').fill('station')
  await dialog.locator('#device-ip').fill('10.0.77.1')
  assert.equal(await dialog.locator('#device-monitor').count(), 0)
  const file = page.waitForEvent('download')
  await dialog.getByRole('button', { name: 'Создать и скачать профиль' }).click()
  const download = await file
  assert.match(download.suggestedFilename(), /^orbit-[a-f0-9]{8}\.conf$/)
  const text = fs.readFileSync(await download.path(), 'utf8')
  assert(text.includes('Address = 10.0.77.1/32') && text.includes('AllowedIPs = 10.0.77.0/24'))
  if (process.env.ORBIT_TEST_AWG_SOCKET) {
    assert(text.includes('HeaderProtectionKey = ') && text.includes('RandomTrailers = on'))
    assert(!text.includes('DNS =') && !text.includes('0.0.0.0/0'))
  }
  await download.delete()
  await page.reload()
  const row = page.getByRole('row').filter({ hasText: 'station' })
  await page.locator('.map button').filter({ hasText: 'station' }).click()
  await row.getByText('Не в сети').waitFor()
  await row.getByText('Нет с запуска сервера').waitFor()
  await row.getByRole('button', { name: 'Отозвать доступ' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Отозвать доступ' }).click()
  await row.waitFor({ state: 'detached' })
  await page.goto('/')
  await page.getByText('AWG lab').waitFor()
  if (mode === 'both') await page.getByText('Personal', { exact: true }).waitFor()
  assert.deepEqual(errors, [])
  console.log(mode, 'wizard, static .1, profile download, persisted device, revocation OK')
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
    const mode = process.argv[3] || 'zerotier'
    const socket = process.env.ORBIT_TEST_AWG_SOCKET || ''
    let endpoint = socket ? process.env.ORBIT_TEST_AWG_ENDPOINT : ''
    if (mode !== 'zerotier' && !socket) {
      const udp = require('node:dgram').createSocket('udp4')
      udp.bind(0, '127.0.0.1')
      await once(udp, 'listening')
      endpoint = '127.0.0.1:' + udp.address().port
      await new Promise(resolve => udp.close(resolve))
    }
    child = spawn(binary, [], {
      cwd: dir, windowsHide: true, stdio: 'ignore',
      env: { ...process.env, ORBIT_DATA_DIR: dir, ORBIT_ENGINES: mode, ORBIT_AWG_ENDPOINT: endpoint, ORBIT_AWG_SOCKET: socket,
        ORBIT_ZT_AUTHTOKEN: mode === 'amneziawg' ? path.join(dir, 'absent') : token, ORBIT_LISTEN: address,
        ORBIT_ZT_URL: 'http://' + controller, ORBIT_GATEWAY_SOCKET: '', ORBIT_OWNER: '' },
    })
    for (let i = 0; i < 100; i++) {
      if (child.exitCode != null) throw new Error('Orbit stopped before the test')
      if (await fetch(baseURL + '/healthz').then(r => r.ok).catch(() => false)) break
      if (i === 99) throw new Error('Orbit failed to start')
      await new Promise(resolve => setTimeout(resolve, 100))
    }
    browser = await chromium.launch({ channel: 'chrome', headless: true })
    if (mode === 'zerotier') await check(browser, baseURL)
    else await checkAwg(browser, baseURL, mode)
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

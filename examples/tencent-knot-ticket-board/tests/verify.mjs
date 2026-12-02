import assert from 'node:assert/strict'
import { mkdir, writeFile } from 'node:fs/promises'
import { execFileSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'

const mode = process.argv[2]
assert.ok(['backend', 'frontend', 'fullstack'].includes(mode), 'Pass backend, frontend, or fullstack')
const origin = new URL(process.env.TICKET_URL || 'http://127.0.0.1:8787').origin
const output = process.env.TICKET_EVIDENCE || 'evidence'
const unique = randomUUID().slice(0, 8)
const results = { mode, assertions: [] }
await mkdir(output, { recursive: true })

async function http(path, method = 'GET', data) {
  const response = await fetch(origin + '/api' + path, {
    method,
    headers: data ? { 'Content-Type': 'application/json' } : {},
    body: data ? JSON.stringify(data) : undefined,
  })
  return { status: response.status, data: await response.json() }
}

function readRow(id) {
  assert.ok(Number.isSafeInteger(id) && id > 0)
  const sql = 'SELECT id, title, priority, status FROM tickets WHERE id = ' + id
  const mysql = 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --default-character-set=utf8mb4 -N -B -u "$MYSQL_USER" "$MYSQL_DATABASE" -e "$1"'
  const result = execFileSync('docker', ['compose', 'exec', '-T', 'mysql', 'sh', '-c', mysql, 'mysql', sql], { encoding: 'utf8' })
  const [ticketId, title, priority, status] = result.trim().split('\t')
  return { id: Number(ticketId), title, priority, status }
}

async function verifyBackend() {
  assert.deepEqual(await http('/health'), { status: 200, data: { status: 'ok' } })
  assert.equal((await http('/ready')).status, 200)
  const body = { title: '接口校验 ' + unique, description: '虚构工单', submitter: '演示客服' }
  const invalid = await http('/tickets', 'POST', { ...body, title: ' ' })
  assert.equal(invalid.status, 400)
  assert.equal(invalid.data.field, 'title')
  const created = await http('/tickets', 'POST', body)
  assert.equal(created.status, 201)
  assert.ok(created.data.createdAt)
  const path = '/tickets/' + created.data.id
  assert.equal((await http(path)).data.status, '待处理')
  assert.equal((await http('/tickets/9007199254740991')).status, 404)
  const list = await http('/tickets?' + new URLSearchParams({ status: '待处理', priority: '中', page: '1', pageSize: '20' }))
  assert.equal(list.status, 200)
  assert.ok(list.data.items.some(row => row.id === created.data.id))
  for (const [method, suffix] of [['POST', '/transition'], ['PATCH', '/status']]) {
    assert.equal((await http(path + suffix, method, { status: '已解决' })).status, 409)
  }
  assert.equal((await http(path + '/transition', 'POST', { status: '处理中' })).data.status, '处理中')
  assert.equal((await http(path + '/status', 'PATCH', { status: '已解决' })).data.status, '已解决')
  assert.equal((await http(path + '/transition', 'POST', { status: '待处理' })).status, 409)
  assert.deepEqual(readRow(created.data.id), { id: created.data.id, title: body.title, priority: '中', status: '已解决' })
  results.assertions.push('健康和就绪检查', '201 / 400 / 404 / 409', '筛选分页', '两种流转入口使用同一状态机', '真实 MySQL 读回')
}

async function verifyBrowser() {
  const { chromium } = await import('playwright')
  const browser = await chromium.launch({ executablePath: process.env.CHROME_PATH || undefined })
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 850 } })
    const faults = []
    page.on('pageerror', err => faults.push(err.message))
    await page.goto(origin)
    await page.getByRole('heading', { name: '客户工单看板' }).waitFor()
    await page.locator('header').getByRole('button', { name: '新建工单' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: '提交', exact: true }).click()
    assert.equal(await dialog.locator('#ticket-title').getAttribute('aria-invalid'), 'true')
    assert.equal(await dialog.locator('#ticket-description').getAttribute('aria-invalid'), 'true')
    assert.equal(await dialog.locator('#ticket-submitter').getAttribute('aria-invalid'), 'true')
    const title = '浏览器工单 ' + unique
    await page.getByLabel('标题').fill(title)
    await page.getByLabel('描述').fill('由浏览器填写的虚构演示记录')
    await page.getByLabel('提交人').fill('演示客服')
    await page.getByLabel('优先级').selectOption('high')
    await page.screenshot({ path: output + '/create.png' })
    let created
    if (mode === 'fullstack') {
      created = page.waitForResponse(r => r.url() === origin + '/api/tickets' && r.request().method() === 'POST')
    }
    await dialog.getByRole('button', { name: '提交', exact: true }).click()
    const row = page.getByRole('button', { name: new RegExp(title) })
    await row.waitFor()
    await page.screenshot({ path: output + '/board.png' })
    let id
    if (created) {
      const response = await created
      assert.equal(response.status(), 201)
      id = (await response.json()).id
      assert.deepEqual(readRow(id), { id, title, priority: '高', status: '待处理' })
    }
    await row.click()
    await dialog.getByText(title, { exact: true }).waitFor()
    await page.screenshot({ path: output + '/detail.png' })
    for (const status of ['处理中', '已解决']) {
      if (id) {
        const path = '/tickets/' + id + '/transition'
        const seen = page.waitForResponse(r => r.url() === origin + '/api' + path && r.request().method() === 'POST')
        await dialog.getByRole('button', { name: '推进到下一状态' }).click()
        assert.equal((await seen).status(), 200)
        assert.equal((await http('/tickets/' + id)).data.status, status)
        assert.deepEqual(readRow(id), { id, title, priority: '高', status })
      } else {
        await dialog.getByRole('button', { name: '推进到下一状态' }).click()
      }
      await dialog.waitFor({ state: 'hidden' })
      await page.getByRole('navigation', { name: '状态分栏' }).getByRole('button', { name: new RegExp(status) }).click()
      await row.click()
      await dialog.getByText(status, { exact: true }).waitFor()
    }
    assert.equal(await dialog.getByRole('button', { name: '推进到下一状态' }).count(), 0)
    await dialog.getByRole('button', { name: '关闭抽屉' }).click()
    await page.getByRole('navigation', { name: '状态分栏' }).getByRole('button', { name: /已解决/ }).click()
    await row.waitFor()
    await page.setViewportSize({ width: 900, height: 840 })
    const fits = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)
    assert.equal(fits, true)
    const sidebar = await page.getByRole('navigation', { name: '状态分栏' }).boundingBox()
    const listPanel = await page.getByRole('region', { name: '工单列表' }).boundingBox()
    assert.ok(sidebar && listPanel && listPanel.y >= sidebar.y + sidebar.height - 1)
    if (mode === 'fullstack') {
      // Trigger the UI's recovery path with a single simulated network failure, then reconnect to the real API.
      const match = (url) => url.pathname === '/api/tickets' && url.searchParams.get('pageSize') === '20'
      await page.route(match, route => route.abort(), { times: 1 })
      await page.getByRole('button', { name: '刷新' }).click()
      await page.getByRole('button', { name: '重试' }).click()
      await page.getByRole('button', { name: '重试' }).waitFor({ state: 'hidden' })
      await row.waitFor()
      results.assertions.push('浏览器模拟一次网络失败后恢复真实 API', '同一工单在创建和两次状态流转后，HTTP 与 MySQL 一致')
      results.browserTicket = readRow(id)
    }
    assert.deepEqual(faults, [])
    results.assertions.push('空标题校验', '创建、列表、详情、流转与终态按钮', '900px 布局', '浏览器无脚本异常')
  } finally {
    await browser.close()
  }
}

if (mode !== 'frontend') await verifyBackend()
if (mode !== 'backend') await verifyBrowser()
const summary = JSON.stringify(results, null, 2)
await writeFile(output + '/' + mode + '.json', summary + '\n')
console.log(summary)

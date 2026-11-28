// The one e2e: the real hub binary (UI built in), a stub relay, headless Chromium, the real CSP.
// Needs a built UI in hub/internal/api/admin_dist (pnpm hub); it runs that itself when the directory has none.
import { execFileSync, spawn, type ChildProcess } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { expect, test, type Page } from '@playwright/test'

const ui = resolve(import.meta.dirname, '..')
const hubDir = resolve(ui, '..')
const PASSWORD = 'correct-horse-battery'

let tmp = ''
const procs: ChildProcess[] = []
let base = ''
let origin = ''
let hubLog = ''

const freePort = () => new Promise<number>((ok, fail) => {
  const s = createServer()
  s.listen(0, '127.0.0.1', () => { const p = (s.address() as { port: number }).port; s.close(() => ok(p)) })
  s.on('error', fail)
})
const until = async (what: string, fn: () => Promise<boolean> | boolean, ms = 30_000) => {
  const end = Date.now() + ms
  while (Date.now() < end) { if (await fn()) return; await new Promise(r => setTimeout(r, 100)) }
  throw new Error('timed out waiting for ' + what)
}

test.beforeAll(async () => {
  tmp = mkdtempSync(join(tmpdir(), 'hansho-e2e-'))
  if (!existsSync(join(hubDir, 'internal/api/admin_dist/index.html.br'))) execFileSync('pnpm', ['hub'], { cwd: ui, stdio: 'inherit' })
  const env = { ...process.env, CGO_ENABLED: '0' }
  execFileSync('go', ['build', '-o', join(tmp, 'hub'), './cmd/hub'], { cwd: hubDir, env, stdio: 'inherit' })
  execFileSync('go', ['build', '-o', join(tmp, 'stubrelay'), 'main.go'], { cwd: resolve(hubDir, '../sdk/scripts/stubrelay'), env, stdio: 'inherit' })

  let relayLog = ''
  const relay = spawn(join(tmp, 'stubrelay'), ['127.0.0.1:0'])
  procs.push(relay)
  relay.stdout.on('data', d => { relayLog += d })
  relay.stderr.on('data', d => { relayLog += d })
  await until('the stub relay', () => /^listening /m.test(relayLog))
  const relayAddr = /^listening (\S+)/m.exec(relayLog)![1]

  const port = await freePort()
  origin = 'http://localhost:' + port
  base = origin + '/admin/'
  const hub = spawn(join(tmp, 'hub'), ['serve'], {
    env: {
      PATH: process.env.PATH ?? '', HOME: tmp,
      HUB_ID: 'hub_e2e', HUB_RELAY_URL: 'http://' + relayAddr, HUB_ADMIN: 'true', HUB_ADMIN_SPA: 'true', HUB_ADMIN_PASSWORD: PASSWORD,
      HUB_MASTER_KEY: Buffer.from('e2e-master-key-0123456789abcdef!').toString('base64'), HUB_DISPLAY_NAME: 'E2E Hub',
      HUB_PUBLIC_URL: 'https://localhost:' + port, HUB_ADDR: '127.0.0.1:' + port,
      HUB_DB_PATH: join(tmp, 'hub.db'), HUB_KEY_PATH: join(tmp, 'hub.key'),
    },
  })
  procs.push(hub)
  hub.stdout.on('data', d => { hubLog += d })
  hub.stderr.on('data', d => { hubLog += d })
  await until('the hub', async () => (await fetch(origin + '/device/v1/hub').catch(() => null))?.ok === true)
})

test.afterAll(() => {
  for (const p of procs) p.kill()
  if (tmp) rmSync(tmp, { recursive: true, force: true })
})

// The sender API, as a script (or Terraform) would call it.
const sender = (key: string) => async (method: string, path: string, body: unknown, headers: Record<string, string> = {}) => {
  const r = await fetch(origin + '/api/v1' + path, { method, headers: { authorization: 'Bearer ' + key, 'content-type': 'application/json', ...headers }, body: JSON.stringify(body) })
  if (!r.ok) throw new Error(method + ' ' + path + ' -> ' + r.status + ' ' + (await r.text()))
}

function watch(page: Page) {
  const bad: string[] = []
  page.on('console', m => { if (m.type() === 'error') bad.push('console.error: ' + m.text()) })
  page.on('pageerror', e => bad.push('pageerror: ' + e.message))
  page.on('request', r => { if (/^https?:/.test(r.url()) && new URL(r.url()).origin !== origin) bad.push('cross-origin request: ' + r.url()) })
  return bad
}

test('the admin works under the real CSP', async ({ page }) => {
  const bad = watch(page)
  await page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (e) => {
      const w = window as unknown as { __csp?: string[] }
      ;(w.__csp ??= []).push(e.violatedDirective + ' ' + e.blockedURI)
      console.error('CSP violation: ' + e.violatedDirective + ' ' + e.blockedURI)
    })
  })
  const heading = (name: string | RegExp) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
  const toast = (text: string) => expect(page.getByText(text).first()).toBeAttached()

  // 1. Sign in. A wrong password first. The 401 of the signed-out session probe is the browser's own console line.
  await page.goto(base)
  await expect(page).toHaveURL(/\/admin\/login/)
  await page.getByLabel('Password').fill('not-the-password')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('alert')).toBeVisible()
  await page.getByLabel('Password').fill(PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await heading(/./)
  await expect(page).not.toHaveURL(/login/)

  // 2. Every page once.
  const pages: [string, string | RegExp][] = [
    ['', /./], ['pair', 'Pair a person'], ['people', 'People'], ['keys', 'API keys'], ['settings', 'Settings'], ['send', 'Send a test message'],
    ['channels', 'Channels'], ['channels/new', 'New channel'], ['groups', 'Groups'], ['groups/new', 'New group'],
    ['templates', 'Templates'], ['templates/new', /./], ['sounds', 'Sounds'], ['feeds', 'Feeds'],
  ]
  for (const [path, h] of pages) {
    await page.goto(base + path)
    await heading(h)
  }

  // A key for the "software" side, from the UI. The confirm Dialog of the revoke comes with a second key.
  await page.goto(base + 'keys')
  await page.getByLabel('What is it for?').fill('e2e script')
  await page.getByRole('button', { name: 'Make key' }).click()
  const key = await page.locator('#secret').inputValue()
  expect(key.length).toBeGreaterThan(20)
  await page.getByLabel('What is it for?').fill('to revoke')
  await page.getByRole('button', { name: 'Make key' }).click()
  await page.getByRole('button', { name: 'Revoke to revoke' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Yes, revoke it' }).click()
  await expect(page.getByText(/Switched off/)).toBeVisible()
  await toast('Revoked to revoke')
  const send = sender(key)

  // 3. A channel with a button.
  await page.goto(base + 'channels/new')
  await page.getByLabel('Id', { exact: true }).fill('alerts')
  await page.getByLabel('Name', { exact: true }).fill('Alerts')
  await page.getByRole('button', { name: 'Add a button' }).click()
  await page.locator('#a0_id').fill('open')
  await page.locator('#a0_title').fill('Open')
  await page.getByRole('button', { name: 'Save channel' }).click()
  await expect(page).toHaveURL(/\/admin\/channels$/)
  await toast('Channel saved')
  await expect(page.getByText('Alerts').first()).toBeVisible()
  await page.goto(base + 'channels/alerts')
  await heading('Edit channel')
  await expect(page.locator('#a0_title')).toHaveValue('Open')

  // 4. A template from the first starter (it has an image node with an https URL): the preview is drawn, nothing is fetched.
  await page.goto(base + 'templates/new')
  await page.getByLabel('Id', { exact: true }).fill('starter')
  await expect(page.getByText(/This template is valid/)).toBeVisible()
  await expect(page.locator('.preview')).toBeVisible()
  await page.getByRole('tab', { name: 'Sample data' }).click()
  await expect(page.getByRole('textbox', { name: 'Sample data' })).toBeVisible()
  await page.getByRole('tab', { name: 'Template' }).click()
  expect(await page.locator('.preview img, .preview [src]').count()).toBe(0)
  await page.getByRole('button', { name: 'Save template' }).last().click()
  await expect(page).toHaveURL(/\/admin\/templates\/starter$/)
  await toast('Template saved')
  await expect(page.locator('.preview')).toBeVisible()

  // 5. A group the sender marks with the header: badge, then the take-over AlertDialog.
  await send('PUT', '/groups/oncall', { members: ['ada'] }, { 'x-hansho-managed-by': 'terraform' })
  await page.goto(base + 'groups')
  await expect(page.getByText('Managed by Terraform')).toBeVisible()
  await page.goto(base + 'groups/oncall')
  await page.getByRole('button', { name: 'Take over in the admin' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Take over' }).click()
  await toast('Taken over')
  await expect(page.getByText('Managed by Terraform')).toHaveCount(0)
  await page.getByLabel('People in the group').fill('ada\nbob')
  await page.getByRole('button', { name: 'Save group' }).click()
  await expect(page).toHaveURL(/\/admin\/groups$/)
  // The group's confirm Dialog, cancelled.
  await page.getByRole('button', { name: 'Delete oncall' }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()

  // 6. Override a feed the software published.
  await send('PUT', '/feeds/deploys', { title: 'Deploys', data: { value: 3 } })
  await page.goto(base + 'feeds')
  await expect(page.getByText('deploys').first()).toBeVisible()
  await page.getByRole('link', { name: 'Change deploys' }).click()
  await page.getByLabel('Use a name set here').check()
  await page.getByLabel('Name', { exact: true }).fill('Releases')
  await page.getByRole('button', { name: 'Save feed' }).click()
  await toast('Feed saved')
  await page.goto(base + 'feeds')
  await expect(page.getByText('Releases')).toBeVisible()
  await expect(page.getByText('Changed here')).toBeVisible()

  // 7. A test message and its status.
  await page.goto(base + 'send')
  await page.getByLabel('Or type a name').fill('ada')
  await page.getByRole('button', { name: 'Next' }).click()
  await page.getByLabel('Title').fill('Hello')
  await page.getByLabel('Message').fill('From the e2e')
  await page.getByRole('button', { name: 'Send message' }).click()
  await expect(page).toHaveURL(/\/admin\/messages\/msg_/)
  await heading(/./)

  // 8. Sign out.
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/admin\/login/)
  await page.goto(base + 'channels')
  await expect(page).toHaveURL(/login/)

  const csp = await page.evaluate(() => (window as unknown as { __csp?: string[] }).__csp ?? [])
  expect(csp).toEqual([])
  // The 401 of the session probe before sign-in is the browser logging a failed load, not a script error.
  const rest = bad.filter(m => !/status of 401/.test(m))
  expect(rest, hubLog.slice(-2000)).toEqual([])
})

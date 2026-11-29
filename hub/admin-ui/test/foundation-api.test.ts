import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { useNuxtApp } from '#app'
import authMiddleware from '../app/middleware/auth.global'
import Login from '../app/pages/login.vue'
import ManagedBadge from '../app/components/ManagedBadge.vue'

const { navigateTo } = vi.hoisted(() => ({ navigateTo: vi.fn() }))
mockNuxtImport('navigateTo', () => navigateTo)

const fetchMock = vi.fn()
const reject = (status: number, data: object) => Object.assign(new Error('fetch failed'), { status, data })
const signedIn = (csrf = 'tok') => { useSession().value = { hub: 'Acme', csrf, expiresAt: '2026-11-28T14:03:00Z' } }
const inApp = <T>(fn: () => T): T => useNuxtApp().runWithContext(fn) as T

beforeEach(() => {
  fetchMock.mockReset()
  navigateTo.mockReset()
  vi.stubGlobal('$fetch', fetchMock)
  inApp(() => { useSession().value = null })
})

describe('useApi', () => {
  it('sends the CSRF token on writes only', async () => {
    inApp(() => signedIn('tok'))
    fetchMock.mockResolvedValue({ ok: true })
    const api = inApp(() => useApi())
    await api.get('/people')
    await api.post('/keys', { name: 'ci' })
    expect(fetchMock.mock.calls[0]![0]).toBe('/admin/api/people')
    expect(fetchMock.mock.calls[0]![1].headers['X-CSRF-Token']).toBeUndefined()
    expect(fetchMock.mock.calls[1]![1].headers['X-CSRF-Token']).toBe('tok')
    expect(fetchMock.mock.calls[1]![1].body).toEqual({ name: 'ci' })
  })

  it('goes to /login on 401, after the draft hooks ran', async () => {
    inApp(() => signedIn())
    fetchMock.mockRejectedValue(reject(401, { error: 'signed_out', message: 'Sign in again.' }))
    const hook = vi.fn()
    const off = onSignedOut(hook)
    const api = inApp(() => useApi())
    await expect(api.get('/people')).rejects.toMatchObject({ name: 'ApiError', status: 401, error: 'signed_out' })
    off()
    expect(hook).toHaveBeenCalledOnce()
    expect(navigateTo).toHaveBeenCalledWith(expect.objectContaining({ path: '/login' }))
    expect(inApp(() => useSession().value)).toBeNull()
  })

  it('refetches the session once on bad_csrf and retries once', async () => {
    inApp(() => signedIn('old'))
    fetchMock
      .mockRejectedValueOnce(reject(403, { error: 'bad_csrf', message: 'Reload.' }))
      .mockResolvedValueOnce({ hub: { display_name: 'Acme' }, csrf: 'new', expires_at: '2026-11-28T14:03:00Z' })
      .mockResolvedValueOnce({ removed: 1 })
    const api = inApp(() => useApi())
    expect(await api.post('/people/remove', { person: 'alex' })).toEqual({ removed: 1 })
    expect(fetchMock.mock.calls[1]![0]).toBe('/admin/api/session')
    expect(fetchMock.mock.calls[2]![1].headers['X-CSRF-Token']).toBe('new')
  })

  it('does not retry twice', async () => {
    inApp(() => signedIn('old'))
    const csrf = reject(403, { error: 'bad_csrf', message: 'Reload.' })
    fetchMock
      .mockRejectedValueOnce(csrf)
      .mockResolvedValueOnce({ hub: { display_name: 'Acme' }, csrf: 'new', expires_at: 'x' })
      .mockRejectedValueOnce(csrf)
    const api = inApp(() => useApi())
    await expect(api.post('/x')).rejects.toMatchObject({ error: 'bad_csrf' })
    expect(fetchMock).toHaveBeenCalledTimes(3)
  })

  it('keeps the extra keys of an error body', async () => {
    inApp(() => signedIn())
    fetchMock.mockRejectedValue(reject(409, { error: 'version_conflict', message: 'Changed.', version: 4 }))
    const api = inApp(() => useApi())
    await expect(api.put('/templates/a', {})).rejects.toMatchObject({ status: 409, error: 'version_conflict', version: 4 })
  })

  it('names a network failure', async () => {
    inApp(() => signedIn())
    fetchMock.mockRejectedValue(new Error('offline'))
    const api = inApp(() => useApi())
    await expect(api.get('/people')).rejects.toMatchObject({ status: 0, message: expect.stringContaining('Could not reach the hub') })
  })
})

describe('auth middleware', () => {
  const run = (path: string) => inApp(() => authMiddleware({ path, fullPath: path } as never, {} as never))

  it('sends a signed-in visit to /login to /', async () => {
    inApp(() => signedIn())
    await run('/login')
    expect(navigateTo).toHaveBeenCalledWith('/')
  })
  it('sends a signed-out visit to /login with next', async () => {
    fetchMock.mockRejectedValue(reject(401, { error: 'signed_out' }))
    await run('/channels/a')
    expect(navigateTo).toHaveBeenCalledWith({ path: '/login', query: { next: '/channels/a' } })
  })
  it('lets a signed-out visit to /login through', async () => {
    fetchMock.mockRejectedValue(reject(401, { error: 'signed_out' }))
    expect(await run('/login')).toBeUndefined()
  })
})

describe('login page', () => {
  const submit = async (password: string) => {
    const w = await mountSuspended(Login, { route: '/login' })
    await w.find('input[name=password]').setValue(password)
    await w.find('form').trigger('submit')
    await flushPromises()
    return w
  }

  it('shows the wrong-password message', async () => {
    fetchMock.mockRejectedValue(reject(401, { error: 'wrong_password', message: 'That password is not right.' }))
    const w = await submit('nope')
    expect(w.find('[role=alert]').text()).toBe('That password is not right.')
    expect(navigateTo).not.toHaveBeenCalled()
  })
  it('shows the lockout message', async () => {
    fetchMock.mockRejectedValue(reject(429, { error: 'locked', message: 'Try again in 30 seconds.', retry_after: 30 }))
    const w = await submit('nope')
    expect(w.find('[role=alert]').text()).toBe('Try again in 30 seconds.')
  })
  it('signs in and goes to the home page', async () => {
    fetchMock
      .mockResolvedValueOnce({ hub: { display_name: 'Acme' }, csrf: 'tok', expires_at: 'x' })
      .mockResolvedValueOnce({ hub: { display_name: 'Acme' }, csrf: 'tok', expires_at: 'x' })
    await submit('correct-horse-battery')
    expect(fetchMock.mock.calls[0]![0]).toBe('/admin/api/login')
    expect(fetchMock.mock.calls[0]![1]).toMatchObject({ method: 'POST', body: { password: 'correct-horse-battery' } })
    expect(navigateTo).toHaveBeenCalledWith('/')
  })
})

describe('ManagedBadge', () => {
  it('shows the soft note when nothing marks the object', async () => {
    const w = await mountSuspended(ManagedBadge, { props: { managedBy: '', endpoint: '/groups/oncall' } })
    expect(w.text()).toContain('the next apply that finds a difference overwrites')
    expect(w.find('.badge').exists()).toBe(false)
  })
  it('makes the form read-only while the object is marked', async () => {
    const slot = '<input id="in"><button id="go">Save</button>'
    const marked = await mountSuspended(ManagedBadge, { props: { managedBy: 'terraform', endpoint: '/groups/oncall' }, slots: { default: slot } })
    const fieldset = marked.find('fieldset.managed')
    expect(fieldset.attributes('disabled')).toBeDefined()
    expect(fieldset.attributes('aria-readonly')).toBe('true')
    expect(marked.find('fieldset.managed #in').exists()).toBe(true) // the browser disables what a disabled fieldset holds
    const free = await mountSuspended(ManagedBadge, { props: { managedBy: '', endpoint: '/groups/oncall' }, slots: { default: slot } })
    expect(free.find('fieldset.managed').attributes('disabled')).toBeUndefined()
  })
  it('asks before taking over, then calls the endpoint', async () => {
    inApp(() => signedIn('tok'))
    fetchMock.mockResolvedValue({})
    const w = await mountSuspended(ManagedBadge, { props: { managedBy: 'terraform', endpoint: '/groups/oncall' }, attachTo: document.body })
    expect(w.find('.badge').text()).toBe('Managed by Terraform')
    await w.find('button').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('terraform state rm')
    expect(fetchMock).not.toHaveBeenCalled()
    const confirm = [...document.body.querySelectorAll('.dialog button')].find(b => b.textContent === 'Take over') as HTMLButtonElement
    confirm.click()
    await flushPromises()
    expect(fetchMock.mock.calls[0]![0]).toBe('/admin/api/groups/oncall/take-over')
    expect(fetchMock.mock.calls[0]![1].method).toBe('POST')
    expect(w.emitted('taken')).toHaveLength(1)
    w.unmount()
  })
})

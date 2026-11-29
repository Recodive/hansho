import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended as mountS } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { useNuxtApp } from '#app'
import Pair from '../app/pages/pair.vue'
import People from '../app/pages/people.vue'
import Keys from '../app/pages/keys.vue'
import Send from '../app/pages/send.vue'
import Message from '../app/pages/messages/[id].vue'
import Settings from '../app/pages/settings.vue'
import peopleList from '../../internal/api/testdata/admin/people-list.json'
import pairGolden from '../../internal/api/testdata/admin/people-pair.json'
import keysGolden from '../../internal/api/testdata/admin/people-keys.json'
import keyCreated from '../../internal/api/testdata/admin/people-key-created.json'
import sendOptions from '../../internal/api/testdata/admin/people-send-options.json'
import sendGolden from '../../internal/api/testdata/admin/people-send.json'
import messageGolden from '../../internal/api/testdata/admin/people-message.json'
import settingsGolden from '../../internal/api/testdata/admin/people-settings.json'

const { navigateTo } = vi.hoisted(() => ({ navigateTo: vi.fn() }))
mockNuxtImport('navigateTo', () => navigateTo)

// Every wrapper is unmounted after its test: a left-over page would react to the next test's route and eat its mocked answers.
const wrappers: { unmount(): void }[] = []
const mountSuspended = async (...a: Parameters<typeof mountS>) => {
  const w = await mountS(...a)
  wrappers.push(w)
  return w
}
afterEach(() => { while (wrappers.length) wrappers.pop()!.unmount() })

const fetchMock = vi.fn()
const reject = (status: number, data: object) => Object.assign(new Error('fetch failed'), { status, data })
const inApp = <T>(fn: () => T): T => useNuxtApp().runWithContext(fn) as T
const calls = () => fetchMock.mock.calls.map(c => [c[1].method, c[0], c[1].body, c[1].query] as const)

beforeEach(() => {
  fetchMock.mockReset()
  navigateTo.mockReset()
  vi.stubGlobal('$fetch', fetchMock)
  inApp(() => { useSession().value = { hub: 'Acme', csrf: 'tok', expiresAt: '2026-11-28T14:03:00Z' } })
  document.body.replaceChildren()
})

const click = async (label: string) => {
  const b = [...document.body.querySelectorAll('button')].find(x => x.textContent === label) as HTMLButtonElement
  b.click()
  await flushPromises()
}

describe('pair page', () => {
  it('makes a code, draws the QR from the path and keeps nothing in the URL', async () => {
    fetchMock.mockResolvedValue({ ...pairGolden, qr: { size: 33, path: 'M4 4h1v1H4z' } })
    const w = await mountSuspended(Pair)
    await w.find('input#name').setValue(' Alex ')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(calls()).toEqual([['POST', '/admin/api/pair', { name: 'Alex' }, undefined]])
    expect(w.find('svg.qr').attributes('viewBox')).toBe('0 0 33 33')
    expect((w.find('input#link').element as HTMLInputElement).value).toBe(pairGolden.link)
    expect(navigateTo).not.toHaveBeenCalled()
  })
  it('shows the field error and no code', async () => {
    fetchMock.mockRejectedValue(reject(400, { error: 'invalid_request', message: 'No pair code was made.', fields: { name: 'Enter a name for this person.' } }))
    const w = await mountSuspended(Pair)
    await w.find('input#name').setValue('x')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('#name-err').text()).toBe('Enter a name for this person.')
    expect(w.find('[role=alert]').text()).toBe('No pair code was made.')
    expect(w.find('svg').exists()).toBe(false)
  })
})

describe('people page', () => {
  it('lists people with their devices, names escaped', async () => {
    fetchMock.mockResolvedValue(peopleList)
    const w = await mountSuspended(People)
    expect(w.findAll('.person h2').map(h => h.text())).toEqual(['alice', 'bob', 'carl', 'Zed'])
    expect(w.text()).toContain('Bob <b>phone</b>')
    expect(w.find('.person b').exists()).toBe(false)
  })
  it('saves a display name and shows a server error under the field', async () => {
    fetchMock.mockResolvedValueOnce(peopleList).mockRejectedValueOnce(reject(400, { error: 'invalid_request', message: 'x', fields: { display_name: 'Too long.' } }))
    const w = await mountSuspended(People)
    await w.find('input[id="dn-alice"]').setValue('Alice M.')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(calls()[1]).toEqual(['POST', '/admin/api/people/display-name', { person: 'alice', display_name: 'Alice M.' }, undefined])
    expect(w.find('#dn-alice-err').text()).toBe('Too long.')
  })
  it('asks before removing, then removes and reloads', async () => {
    fetchMock.mockResolvedValueOnce(peopleList).mockResolvedValueOnce({ removed: 2 }).mockResolvedValueOnce({ display_name_edit: false, people: [] })
    const w = await mountSuspended(People, { attachTo: document.body })
    await w.find('button[aria-label="Remove alice"]').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('alice stops receiving messages from Acme on 2 devices')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    await click('Yes, remove alice')
    expect(calls()[1]).toEqual(['POST', '/admin/api/people/remove', { person: 'alice' }, undefined])
    expect(w.find('.empty').exists()).toBe(true)
  })
})

describe('keys page', () => {
  it('makes a key and shows its secret once', async () => {
    fetchMock.mockResolvedValueOnce(keysGolden).mockResolvedValueOnce(keyCreated).mockResolvedValueOnce(keysGolden)
    const w = await mountSuspended(Keys)
    await w.find('input#name').setValue('ci')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(calls()[1]).toEqual(['POST', '/admin/api/keys', { name: 'ci' }, undefined])
    expect((w.find('input#secret').element as HTMLInputElement).value).toBe(keyCreated.secret)
    await w.find('section button.ghost').trigger('click')
    expect(w.find('input#secret').exists()).toBe(false)
  })
  it('revokes after a confirm, and treats already_revoked as done', async () => {
    fetchMock.mockResolvedValueOnce(keysGolden).mockRejectedValueOnce(reject(409, { error: 'already_revoked', message: 'x', revoked_at: 't' })).mockResolvedValueOnce(keysGolden)
    const w = await mountSuspended(Keys, { attachTo: document.body })
    await w.find('button[aria-label="Revoke ci"]').trigger('click')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    await click('Yes, revoke it')
    expect(calls()[1]![0]).toBe('DELETE')
    expect(calls()[1]![1]).toBe('/admin/api/keys/2')
    expect(w.find('[role=alert]').exists()).toBe(false)
  })
})

describe('send page', () => {
  it('goes to the options of the typed name, which wins over the select', async () => {
    fetchMock.mockResolvedValue(peopleList)
    const w = await mountSuspended(Send, { route: '/send' })
    await w.find('select#who').setValue('alice')
    await w.find('input#other').setValue(' bob ')
    await w.find('form').trigger('submit')
    expect(navigateTo).toHaveBeenCalledWith({ path: '/send', query: { person: 'bob' } })
  })
  it('lists the channels the person may use and sends the form', async () => {
    fetchMock.mockResolvedValueOnce(sendOptions).mockResolvedValueOnce(sendGolden)
    const w = await mountSuspended(Send, { route: '/send?person=alex' })
    expect(calls()[0]).toEqual(['GET', '/admin/api/send/options', undefined, { person: 'alex' }])
    expect(w.findAll('select#channel option').map(o => o.text())[0]).toBe('Alerts (alerts), up to Critical')
    await w.find('input#title').setValue('T')
    await w.find('textarea#body').setValue('B')
    await w.find('textarea#data').setValue('{"a": 1}')
    await w.find('input#interval').setValue('30')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(calls()[1]![2]).toEqual({ person: 'alex', channel: 'alerts', level: null, title: 'T', body: 'B', data: { a: 1 }, page: { interval_s: 30, max_retries: null } })
    expect(navigateTo).toHaveBeenCalledWith({ path: '/messages/msg_…', query: { sent: '1' } })
  })
  it('refuses bad data and numbers without sending', async () => {
    fetchMock.mockResolvedValueOnce(sendOptions)
    const w = await mountSuspended(Send, { route: '/send?person=alex' })
    await w.find('textarea#data').setValue('[1]')
    await w.find('input#retries').setValue('abc')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(w.find('#data-err').text()).toContain('JSON object')
    expect(w.find('#retries-err').text()).toContain('0 to 100')
  })
  it('puts server field errors next to the controls, and passes the lowered level on', async () => {
    fetchMock.mockResolvedValueOnce(sendOptions).mockRejectedValueOnce(reject(400, { error: 'invalid_request', message: 'The message was not sent.', fields: { title: 'Enter a title.', 'page.interval_s': 'Enter seconds.' } }))
    const w = await mountSuspended(Send, { route: '/send?person=alex' })
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('#title-err').text()).toBe('Enter a title.')
    expect(w.find('#interval-err').text()).toBe('Enter seconds.')
    expect(w.find('input#title').attributes('aria-invalid')).toBe('true')
  })
  it('says so when nothing is allowed and when no device is paired', async () => {
    fetchMock.mockResolvedValueOnce({ person: 'zoe', devices: 0, channels: [] })
    const w = await mountSuspended(Send, { route: '/send?person=zoe' })
    expect(w.text()).toContain('No device is paired for zoe.')
    expect(w.text()).toContain('zoe cannot use any channel yet.')
    expect(w.find('form').exists()).toBe(false)
  })
})

describe('message page', () => {
  it('shows the facts and refreshes', async () => {
    fetchMock.mockResolvedValue(messageGolden)
    const w = await mountSuspended(Message, { route: '/messages/msg_x' })
    expect(calls()[0]![1]).toBe('/admin/api/messages/msg_x')
    expect(w.text()).toContain('delivered: Sent to the')
    expect(w.text()).toContain('Time-sensitive. Breaks through Focus')
    expect(w.find('h1').text()).toBe('Message status')
    await w.find('button').trigger('click')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
  it('after a send, says what was lowered, for a known level only', async () => {
    fetchMock.mockResolvedValue(messageGolden)
    const w = await mountSuspended(Message, { route: '/messages/msg_x?sent=1&asked=page' })
    expect(w.find('h1').text()).toBe('Message sent')
    expect(w.find('.warn').text()).toContain('You asked for Page, but this channel never goes above Time-sensitive')
    const x = await mountSuspended(Message, { route: '/messages/msg_x?sent=1&asked=<b>' })
    expect(x.find('.warn').exists()).toBe(false)
  })
  it('shows a delivery error', async () => {
    fetchMock.mockResolvedValue({ ...messageGolden, deliveries: [{ device_id: 'd1', status: 'failed', error: 'gone' }] })
    const w = await mountSuspended(Message, { route: '/messages/msg_x' })
    expect(w.find('.plain').text()).toBe('d1: failed (gone)')
  })
})

describe('settings page', () => {
  it('lists every setting with its variables and no logo when none is set', async () => {
    fetchMock.mockResolvedValue(settingsGolden)
    const w = await mountSuspended(Settings)
    expect(w.findAll('dt')).toHaveLength(settingsGolden.settings.length)
    expect(w.text()).toContain('Changed with HUB_LOGO_FILE or HUB_LOGO_URL')
    expect(w.find('img.logo').exists()).toBe(false)
  })
  it('shows the logo when the hub has one', async () => {
    fetchMock.mockResolvedValue({ ...settingsGolden, logo: true })
    const w = await mountSuspended(Settings)
    expect(w.find('img.logo').attributes('src')).toBe('/_hub/logo.png')
  })
})

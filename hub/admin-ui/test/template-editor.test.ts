import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { useNuxtApp } from '#app'
import TemplateEditor from '../app/pages/templates/-TemplateEditor.vue'
import { bodyOf, clearDraft, loadDraft, saveDraft } from '../app/pages/templates/-editor'
import TplPhone from '../app/template/TplPhone.vue'
import TplSurface from '../app/template/TplSurface.vue'
import { bind } from '../app/template/template.ts'
import type { Template } from '../app/api/contract'

const { navigateTo } = vi.hoisted(() => ({ navigateTo: vi.fn() }))
mockNuxtImport('navigateTo', () => navigateTo)

const fetchMock = vi.fn()
const reject = (status: number, data: object) => Object.assign(new Error('fetch failed'), { status, data })
const inApp = <T>(fn: () => T): T => useNuxtApp().runWithContext(fn) as T

const body = { type: 'vstack', children: [{ type: 'text', style: 'title', text: 'Hello {{name}}' }] }
const tpl: Template = { id: 'status', version: 2, nodes: 2, used_by: [], managed_by: '', body }

beforeEach(() => {
  fetchMock.mockReset()
  navigateTo.mockReset()
  sessionStorage.clear()
  vi.stubGlobal('$fetch', fetchMock)
  inApp(() => { useSession().value = { hub: 'Acme', csrf: 'tok', expiresAt: '2026-11-28T14:03:00Z' } })
})

const setText = (w: Awaited<ReturnType<typeof mountSuspended>>, v: string) => w.find('#body').setValue(v)

describe('bodyOf', () => {
  it('turns CRLF into LF before parsing and returns the object', () => {
    expect(bodyOf('{\r\n"type": "vstack",\r\n"children": []\r\n}')).toEqual({ type: 'vstack', children: [] })
  })
  it('refuses text that is not an object', () => {
    expect(() => bodyOf('[1]')).toThrow()
    expect(() => bodyOf('{')).toThrow(SyntaxError)
  })
})

describe('draft', () => {
  it('round-trips through sessionStorage and ignores junk', () => {
    saveDraft('/templates/a', { id: 'a', text: 't', data: 'd', base_version: 3 })
    expect(loadDraft('/templates/a')).toEqual({ id: 'a', text: 't', data: 'd', base_version: 3 })
    expect(loadDraft('/templates/b')).toBeNull()
    sessionStorage.setItem('admin:draft:/x', '{"id":1}')
    expect(loadDraft('/x')).toBeNull()
    clearDraft('/templates/a')
    expect(loadDraft('/templates/a')).toBeNull()
  })
})

describe('TemplateEditor', () => {
  it('asks for a template when the text is empty or only whitespace, in the status and on Save', async () => {
    const w = await mountSuspended(TemplateEditor)
    await setText(w, ' \n\t ')
    expect(w.find('#body-status').text()).toContain('Write or paste the template first.')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('[role=alert]').text()).toBe('Write or paste the template first.')
    expect(fetchMock).not.toHaveBeenCalled()
  })
  it('shows a valid starter with a live check and a preview', async () => {
    const w = await mountSuspended(TemplateEditor)
    expect(w.find('#body-status').text()).toContain('This template is valid')
    expect(w.find('.tplb-card').exists()).toBe(true)
  })

  it('keeps the last valid preview, dimmed, while the text is invalid, and never draws the invalid tree', async () => {
    const w = await mountSuspended(TemplateEditor, { props: { template: tpl } })
    await w.find('#sample').exists() // the data tab is closed: only the template textarea is there
    const before = w.find('.tplb-card').html()
    expect(before).toContain('Hello')
    await setText(w, '{"type":"vstack","children":[{"type":"nope"}]}')
    expect(w.find('#body-status').text()).toContain('children[0].type: unknown component nope')
    expect(w.find('.preview').classes()).toContain('dim')
    expect(w.text()).toContain('Showing the last valid version')
    expect(w.find('.tplb-card').html()).toBe(before)
    await setText(w, '{"type":"vstack","children":[{"type":"text","style":"title","text":"Bye"}]}')
    expect(w.find('.preview').classes()).not.toContain('dim')
    expect(w.find('.tplb-card').text()).toContain('Bye')
  })

  it('shows an empty state when there never was a valid version', async () => {
    const w = await mountSuspended(TemplateEditor, { props: { template: { ...tpl, body: { type: 'nope' } } } })
    expect(w.find('.preview').exists()).toBe(false)
    expect(w.text()).toContain('There is nothing to show yet')
  })

  it('renders an image node as a placeholder, never an <img>', async () => {
    const t = { type: 'vstack', children: [{ type: 'image', url: 'https://example.com/a.png' }] }
    const w = await mountSuspended(TemplateEditor, { props: { template: { ...tpl, body: t } } })
    expect(w.find('.tplb-photo').exists()).toBe(true)
    expect(w.find('img').exists()).toBe(false)
  })

  it('saves with base_version and reports the new version', async () => {
    fetchMock.mockResolvedValue({ ...tpl, version: 3, changed: true })
    const w = await mountSuspended(TemplateEditor, { props: { template: tpl } })
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(fetchMock.mock.calls[0]![0]).toBe('/admin/api/templates/status')
    expect(fetchMock.mock.calls[0]![1].method).toBe('PUT')
    expect(fetchMock.mock.calls[0]![1].body).toEqual({ base_version: 2, body })
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('offers both ways out of a version conflict', async () => {
    fetchMock.mockRejectedValueOnce(reject(409, { error: 'version_conflict', message: 'Someone saved this template while you were editing it.', version: 5 }))
    const w = await mountSuspended(TemplateEditor, { props: { template: tpl } })
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.text()).toContain('now at version 5')
    fetchMock.mockResolvedValueOnce({ ...tpl, version: 6, changed: true })
    await w.findAll('button').find(b => b.text() === 'Save mine over it')!.trigger('click')
    await flushPromises()
    expect(fetchMock.mock.calls[1]![1].body.base_version).toBe(5)
    expect(w.text()).not.toContain('now at version 5')
  })

  it('stores the draft when a save meets a 401, and restores it with a way to discard', async () => {
    fetchMock.mockRejectedValue(reject(401, { error: 'signed_out', message: 'Sign in again.' }))
    const w = await mountSuspended(TemplateEditor, { props: { template: tpl } })
    await setText(w, '{"type":"vstack","children":[]}')
    await w.find('form').trigger('submit')
    await flushPromises()
    const d = loadDraft(inApp(() => useRoute().path))
    expect(d).toMatchObject({ text: '{"type":"vstack","children":[]}', base_version: 2 })
    w.unmount()
    const again = await mountSuspended(TemplateEditor, { props: { template: tpl } })
    expect((again.find('#body').element as HTMLTextAreaElement).value).toBe('{"type":"vstack","children":[]}')
    expect(again.text()).toContain('Your unsaved changes were restored')
    await again.findAll('button').find(b => b.text() === 'Discard them')!.trigger('click')
    expect((again.find('#body').element as HTMLTextAreaElement).value).toContain('Hello')
    expect(loadDraft(inApp(() => useRoute().path))).toBeNull()
  })

  it('shows the first problem the hub reports for a body it refuses', async () => {
    fetchMock.mockRejectedValue(reject(400, { error: 'invalid_template', message: 'The template was not saved.', fields: { 'body.children[0].type': 'body.children[0].type: unknown component nope' } }))
    const w = await mountSuspended(TemplateEditor, { props: { template: tpl } })
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('[role=alert]').text()).toContain('unknown component nope')
  })
})

describe('renderer', () => {
  const bound = bind({ type: 'vstack', children: [{ type: 'text', style: 'body', text: '{{who}}' }] }, { who: 'Bob <b>phone</b>' })!
  it('renders user text as text, never as markup', async () => {
    const w = await mountSuspended(TplSurface, { props: { bound, scheme: 'dark', surface: 'notification', now: 0 } })
    expect(w.find('.tplb-text').text()).toBe('Bob <b>phone</b>')
    expect(w.find('.tplb-text b').exists()).toBe(false)
  })
  const img = bind({ type: 'vstack', children: [{ type: 'image', url: 'https://example.com/a.png' }] }, {})!
  it('draws an image only when the page says so', async () => {
    const off = await mountSuspended(TplPhone, { props: { scheme: 'dark', surface: 'widget' }, slots: { default: () => h(TplSurface, { bound: img, scheme: 'dark', surface: 'widget', now: 0 }) } })
    expect(off.find('img').exists()).toBe(false)
    expect(off.find('.tplb-photo').exists()).toBe(true)
    const on = await mountSuspended(TplPhone, { props: { scheme: 'dark', surface: 'widget', images: true }, slots: { default: () => h(TplSurface, { bound: img, scheme: 'dark', surface: 'widget', now: 0 }) } })
    expect(on.find('img').attributes('src')).toBe('https://example.com/a.png')
  })
  it('draws a symbol from structured elements, with no markup injected', async () => {
    const b = bind({ type: 'vstack', children: [{ type: 'symbol', name: 'bell' }, { type: 'symbol', name: '<svg onload=x>' }] }, {})!
    const w = await mountSuspended(TplSurface, { props: { bound: b, scheme: 'dark', surface: 'notification', now: 0 } })
    expect(w.find('.tplb-icon path').exists()).toBe(true)
    expect(w.find('[onload]').exists()).toBe(false)
  })
})

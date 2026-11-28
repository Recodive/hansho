import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { clickBody, fail, mockApi, signIn } from './catalog-helpers'
import Sounds from '../app/pages/sounds.vue'
import list from '../../internal/api/testdata/admin/catalog-sounds-list.json'
import invalid from '../../internal/api/testdata/admin/catalog-sounds-invalid.json'
import inUse from '../../internal/api/testdata/admin/catalog-sounds-delete-in-use.json'

const ding = list.sounds[0]!
beforeEach(() => { vi.restoreAllMocks(); signIn() })

describe('sounds', () => {
  it('lists type, size, fingerprint and use', async () => {
    mockApi({ 'GET /admin/api/sounds': { sounds: [ding, { ...ding, id: 'ring', content_type: 'audio/wav', size: 32051, used_by: [{ kind: 'channel', id: 'a', name: 'A' }] }] } })
    const w = await mountSuspended(Sounds, { route: '/sounds' })
    const text = w.text()
    expect(text).toContain('CAF file, 72 bytes')
    expect(text).toContain('Fingerprint 2d28d9149d0e')
    expect(text).toContain('No channel uses it yet')
    expect(text).toContain('WAV file, 31.3 KB')
    expect(text).toContain('Used by 1 channel')
  })
  it('uploads a multipart body with one file part, and no content type of its own', async () => {
    const api = mockApi({ 'GET /admin/api/sounds': list, 'PUT /admin/api/sounds/chime': ding })
    const w = await mountSuspended(Sounds, { route: '/sounds' })
    const file = new File(['x'], 'client-name.caf', { type: 'audio/x-caf' })
    const input = w.find('#file')
    Object.defineProperty(input.element, 'files', { value: [file] })
    await input.trigger('change')
    await w.find('#id').setValue(' chime ')
    await w.find('form').trigger('submit')
    await flushPromises()
    const put = api.writes()[0]!
    expect(put.url).toBe('/admin/api/sounds/chime')
    expect(put.body).toBeInstanceOf(FormData)
    expect((put.body as FormData).get('file')).toBeInstanceOf(File)
    expect(Object.keys(put.headers).map(h => h.toLowerCase())).not.toContain('content-type')
    expect(put.headers['X-CSRF-Token']).toBe('tok')
    expect((w.find('#id').element as HTMLInputElement).value).toBe('')
  })
  it('encodes the id in the path and refuses a blank one', async () => {
    const api = mockApi({ 'GET /admin/api/sounds': list, 'PUT /admin/api/sounds/a%2Fb': ding })
    const w = await mountSuspended(Sounds, { route: '/sounds' })
    const input = w.find('#file')
    Object.defineProperty(input.element, 'files', { value: [new File(['x'], 'a.caf')] })
    await input.trigger('change')
    await w.find('#id').setValue('   ')
    await w.find('form').trigger('submit')
    expect(w.find('#id-err').exists()).toBe(true)
    expect(api.writes()).toHaveLength(0)
    await w.find('#id').setValue('a/b')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(api.writes()[0]!.url).toBe('/admin/api/sounds/a%2Fb')
  })
  it('asks for a file before sending anything', async () => {
    const api = mockApi({ 'GET /admin/api/sounds': list })
    const w = await mountSuspended(Sounds, { route: '/sounds' })
    await w.find('#id').setValue('chime')
    await w.find('form').trigger('submit')
    expect(w.find('#file-err').text()).toBe('Choose a sound file.')
    expect(api.writes()).toHaveLength(0)
  })
  it('shows the sentence of the hub next to the file', async () => {
    mockApi({ 'GET /admin/api/sounds': list, 'PUT /admin/api/sounds/chime': fail(400, invalid) })
    const w = await mountSuspended(Sounds, { route: '/sounds' })
    const input = w.find('#file')
    Object.defineProperty(input.element, 'files', { value: [new File(['x'], 'a.txt')] })
    await input.trigger('change')
    await w.find('#id').setValue('chime')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('#file-err').text()).toBe(invalid.fields.file)
  })
  it('deletes an unused sound after a confirm', async () => {
    const api = mockApi({ 'GET /admin/api/sounds': list, 'DELETE /admin/api/sounds/ding': null })
    const w = await mountSuspended(Sounds, { route: '/sounds' })
    await w.find('button[aria-label="Delete ding"]').trigger('click')
    await flushPromises()
    clickBody('Yes, delete it')
    await flushPromises()
    expect(api.writes().map(c => c.url)).toEqual(['/admin/api/sounds/ding'])
    expect(w.findAll('li.person')).toHaveLength(0)
    w.unmount()
  })
  it('refuses up front when a channel uses the sound, and names the channels', async () => {
    const api = mockApi({ 'GET /admin/api/sounds': { sounds: [{ ...ding, used_by: inUse.used_by }] } })
    const w = await mountSuspended(Sounds, { route: '/sounds' })
    await w.find('button[aria-label="Delete ding"]').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('Ringing')
    expect(document.body.textContent).toContain('cannot be deleted while a channel uses it')
    const confirm = Array.from(document.body.querySelectorAll('button')).find(b => b.textContent === 'Yes, delete it') as HTMLButtonElement
    expect(confirm.disabled).toBe(true)
    expect(api.writes()).toHaveLength(0)
    w.unmount()
  })
  it('learns the channels from a 409 in_use', async () => {
    mockApi({ 'GET /admin/api/sounds': list, 'DELETE /admin/api/sounds/ding': fail(409, inUse) })
    const w = await mountSuspended(Sounds, { route: '/sounds' })
    await w.find('button[aria-label="Delete ding"]').trigger('click')
    await flushPromises()
    clickBody('Yes, delete it')
    await flushPromises()
    expect(document.body.textContent).toContain('Ringing')
    w.unmount()
  })
})

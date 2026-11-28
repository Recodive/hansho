import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { clickBody, fail, mockApi, people, signIn } from './catalog-helpers'
import Index from '../app/pages/channels/index.vue'
import Edit from '../app/pages/channels/[id].vue'
import New from '../app/pages/channels/new.vue'
import list from '../../internal/api/testdata/admin/catalog-channels-list.json'
import invalid from '../../internal/api/testdata/admin/catalog-channels-create-invalid.json'
import groupsGolden from '../../internal/api/testdata/admin/catalog-groups-get.json'
import soundsGolden from '../../internal/api/testdata/admin/catalog-sounds-list.json'
import templatesGolden from '../../internal/api/testdata/admin/catalog-templates-list.json'

const { navigateTo } = vi.hoisted(() => ({ navigateTo: vi.fn() }))
mockNuxtImport('navigateTo', () => navigateTo)

const stored = list.channels[0]!
const sidecars = {
  'GET /admin/api/people': people,
  'GET /admin/api/groups': { groups: [groupsGolden] },
  'GET /admin/api/sounds': soundsGolden,
  'GET /admin/api/templates': templatesGolden,
}

beforeEach(() => { navigateTo.mockReset(); signIn() })

describe('channels list', () => {
  it('shows each channel, its levels and who may use it', async () => {
    mockApi({ 'GET /admin/api/channels': list })
    const w = await mountSuspended(Index, { route: '/channels' })
    expect(w.findAll('li.person')).toHaveLength(2)
    expect(w.text()).toContain('Starts at Active, never above Critical')
    expect(w.text()).toContain('Who may use it: Only alex, bob, oncall')
  })
  it('deletes after a confirm and drops the row', async () => {
    const api = mockApi({ 'GET /admin/api/channels': list, 'DELETE /admin/api/channels/alerts': null })
    const w = await mountSuspended(Index, { route: '/channels' })
    await w.find('button[aria-label="Delete Alerts"]').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('Delete Alerts?')
    expect(api.writes()).toHaveLength(0)
    clickBody('Yes, delete it')
    await flushPromises()
    expect(api.writes().map(c => `${c.method} ${c.url}`)).toEqual(['DELETE /admin/api/channels/alerts'])
    expect(api.writes()[0]!.headers['X-CSRF-Token']).toBe('tok')
    expect(w.findAll('li.person')).toHaveLength(1)
    w.unmount()
  })
  it('offers no delete for a marked channel, and its take-over asks first', async () => {
    const marked = { channels: [{ ...stored, managed_by: 'terraform' }] }
    const api = mockApi({ 'GET /admin/api/channels': marked, 'POST /admin/api/channels/alerts/take-over': { ...stored } })
    const w = await mountSuspended(Index, { route: '/channels' })
    expect(w.find('button[aria-label="Delete Alerts"]').exists()).toBe(false)
    expect(w.text()).toContain('Managed by Terraform')
    await w.find('button.ghost').trigger('click')
    await flushPromises()
    expect(api.writes()).toHaveLength(0)
    w.unmount()
  })
})

describe('channel form', () => {
  it('loads the stored channel and saves it back without id and managed_by, dropping blank buttons', async () => {
    const api = mockApi({ ...sidecars, 'GET /admin/api/channels/alerts': stored, 'PUT /admin/api/channels/alerts': stored })
    const w = await mountSuspended(Edit, { route: '/channels/alerts' })
    expect((w.find('#name').element as HTMLInputElement).value).toBe('Alerts')
    expect(w.text()).toContain("This channel's id is alerts")
    await w.find('#name').setValue('  Alerts 2  ')
    await w.findAll('button').find(b => b.text() === 'Add a button')!.trigger('click') // a blank row stays out of the request
    await w.find('form').trigger('submit')
    await flushPromises()
    const put = api.writes()[0]!
    expect(put.url).toBe('/admin/api/channels/alerts')
    expect(put.body).toEqual({
      name: 'Alerts 2', default_level: 'active', max_level: 'critical', sound: '', template_id: '', thread: '',
      actions: stored.actions, audience: stored.audience,
    })
    expect(navigateTo).toHaveBeenCalledWith('/channels')
  })
  it('shows the stored object as the API call, not the form state', async () => {
    mockApi({ ...sidecars, 'GET /admin/api/channels/alerts': stored })
    const w = await mountSuspended(Edit, { route: '/channels/alerts' })
    await w.find('#name').setValue('Typed but not saved')
    const text = (w.find('#apicall-curl').element as HTMLTextAreaElement).value
    expect(text).toContain('/api/v1/channels/alerts')
    expect(text).toContain('"name": "Alerts"')
    expect(text).not.toContain('managed_by')
  })
  it('keeps an action the sender stored without every key', async () => {
    const odd = list.channels[1]!
    const api = mockApi({ ...sidecars, 'GET /admin/api/channels/api-set': odd, 'PUT /admin/api/channels/api-set': odd })
    const w = await mountSuspended(Edit, { route: '/channels/api-set' })
    await w.find('form').trigger('submit')
    await flushPromises()
    expect((w.find('#a0_url').element as HTMLInputElement).value).toBe('')
    expect((api.writes()[0]!.body as { actions: unknown[] }).actions).toEqual([{ ack: false, id: 'x', kind: 'custom', title: 'X' }])
  })
  it('creates with the id, and shows the field errors of the hub', async () => {
    const api = mockApi({ ...sidecars, 'POST /admin/api/channels': fail(400, invalid) })
    const w = await mountSuspended(New, { route: '/channels/new' })
    await w.find('#id').setValue('Bad id!')
    await w.find('#name').setValue('X')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect((api.writes()[0]!.body as { id: string }).id).toBe('Bad id!')
    expect(w.find('#id-err').text()).toBe(invalid.fields.id)
    expect(w.find('#id').attributes('aria-invalid')).toBe('true')
    expect(w.find('#audience-err').text()).toBe(invalid.fields.audience)
    expect(w.find('[role=alert]').text()).toContain('The channel was not saved.')
    expect(navigateTo).not.toHaveBeenCalled()
  })
  it('puts the error of a duplicate id on the id field', async () => {
    mockApi({ ...sidecars, 'POST /admin/api/channels': fail(409, { error: 'exists', message: 'A channel with this id exists.' }) })
    const w = await mountSuspended(New, { route: '/channels/new' })
    await w.find('#id').setValue('alerts')
    await w.find('#name').setValue('X')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('#id-err').text()).toBe('A channel with this id exists.')
  })
  it('is read-only while Terraform marks the channel, and editable after the take-over', async () => {
    let marked = true
    const api = mockApi({
      ...sidecars,
      'GET /admin/api/channels/alerts': () => ({ ...stored, managed_by: marked ? 'terraform' : '' }),
      'POST /admin/api/channels/alerts/take-over': () => { marked = false; return { ...stored } },
    })
    const w = await mountSuspended(Edit, { route: '/channels/alerts' })
    expect(w.find('fieldset.managed').attributes('disabled')).toBeDefined()
    await w.find('button.ghost').trigger('click')
    await flushPromises()
    clickBody('Take over')
    await flushPromises()
    expect(api.writes().map(c => c.url)).toEqual(['/admin/api/channels/alerts/take-over'])
    expect(w.find('fieldset.managed').attributes('disabled')).toBeUndefined()
    w.unmount()
  })
  it('says so when the channel does not exist', async () => {
    mockApi({ ...sidecars })
    const w = await mountSuspended(Edit, { route: '/channels/nope' })
    expect(w.text()).toContain('This channel does not exist')
  })
})

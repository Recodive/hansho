import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { clickBody, fail, mockApi, signIn } from './catalog-helpers'
import Index from '../app/pages/groups/index.vue'
import Edit from '../app/pages/groups/[id].vue'
import New from '../app/pages/groups/new.vue'
import used from '../../internal/api/testdata/admin/catalog-groups-get.json'
import marked from '../../internal/api/testdata/admin/catalog-groups-managed.json'
import invalid from '../../internal/api/testdata/admin/catalog-groups-create-invalid.json'

const { navigateTo } = vi.hoisted(() => ({ navigateTo: vi.fn() }))
mockNuxtImport('navigateTo', () => navigateTo)

const unused = { id: 'solo', managed_by: '', members: ['alex'], used_by: [] }
beforeEach(() => { navigateTo.mockReset(); signIn() })

describe('groups list', () => {
  it('summarises the members', async () => {
    mockApi({ 'GET /admin/api/groups': { groups: [used, unused] } })
    const w = await mountSuspended(Index, { route: '/groups' })
    expect(w.text()).toContain('2 people: alex, bob')
    expect(w.text()).toContain('1 person: alex')
  })
  it('lists the channels that use a group, with what deleting does to each', async () => {
    const api = mockApi({ 'GET /admin/api/groups': { groups: [used] }, 'DELETE /admin/api/groups/team': null })
    const w = await mountSuspended(Index, { route: '/groups' })
    await w.find('button[aria-label="Delete team"]').trigger('click')
    await flushPromises()
    const text = document.body.textContent!
    expect(text).toContain('Channels still use this group.')
    expect(text).toContain('Pages. Everyone except the listed people may use it')
    expect(text).toContain('Feeds can name a group too.')
    clickBody('Yes, delete it')
    await flushPromises()
    expect(api.writes().map(c => c.url)).toEqual(['/admin/api/groups/team'])
    expect(w.findAll('li.person')).toHaveLength(0)
    w.unmount()
  })
  it('says so when no channel uses the group', async () => {
    mockApi({ 'GET /admin/api/groups': { groups: [unused] } })
    const w = await mountSuspended(Index, { route: '/groups' })
    await w.find('button[aria-label="Delete solo"]').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('No channel uses this group.')
    w.unmount()
  })
  it('hides delete for a marked group', async () => {
    mockApi({ 'GET /admin/api/groups': { groups: [marked] } })
    const w = await mountSuspended(Index, { route: '/groups' })
    expect(w.find('button[aria-label="Delete ops"]').exists()).toBe(false)
    expect(w.text()).toContain('Managed by Terraform')
  })
})

describe('group form', () => {
  it('keeps the shared form components out of the routes', async () => {
    mockApi({})
    await mountSuspended(New, { route: '/groups/new' })
    const paths = useRouter().getRoutes().map(r => r.path)
    expect(paths).toContain('/groups/new')
    expect(paths.filter(p => p.includes('Form'))).toEqual([])
  })
  it('turns the lines into a trimmed, deduplicated list', async () => {
    const api = mockApi({ 'POST /admin/api/groups': { id: 'ops', managed_by: '', members: [], used_by: [] } })
    const w = await mountSuspended(New, { route: '/groups/new' })
    await w.find('#id').setValue(' ops ')
    await w.find('#members').setValue('alex\n  bob \n\nalex\n')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(api.writes()[0]!.body).toEqual({ id: 'ops', members: ['alex', 'bob'] })
    expect(navigateTo).toHaveBeenCalledWith('/groups')
  })
  it('shows the field errors of the hub', async () => {
    mockApi({ 'POST /admin/api/groups': fail(400, invalid) })
    const w = await mountSuspended(New, { route: '/groups/new' })
    await w.find('#id').setValue('Bad id!')
    await w.find('form').trigger('submit')
    await flushPromises()
    for (const [field, text] of Object.entries(invalid.fields)) expect(w.find(`#${field}-err`).text()).toBe(text)
    expect(w.find('#id').attributes('aria-invalid')).toBe('true')
  })
  it('loads the members and sends only members on a change', async () => {
    const api = mockApi({ 'GET /admin/api/groups/team': used, 'PUT /admin/api/groups/team': used })
    const w = await mountSuspended(Edit, { route: '/groups/team' })
    expect((w.find('#members').element as HTMLTextAreaElement).value).toBe('alex\nbob')
    await w.find('#members').setValue('alex')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(api.writes()[0]).toMatchObject({ method: 'PUT', url: '/admin/api/groups/team', body: { members: ['alex'] } })
  })
  it('reloads read-only when the hub says a save hit a marked group', async () => {
    let managed = ''
    mockApi({
      'GET /admin/api/groups/ops': () => ({ ...marked, managed_by: managed }),
      'PUT /admin/api/groups/ops': () => { managed = 'terraform'; return fail(409, { error: 'managed', managed_by: 'terraform', message: 'This was set by terraform. Take it over to edit it here.' }) },
    })
    const w = await mountSuspended(Edit, { route: '/groups/ops' })
    expect(w.find('fieldset.managed').attributes('disabled')).toBeUndefined()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('[role=alert]').text()).toContain('Take it over')
    expect(w.find('fieldset.managed').attributes('disabled')).toBeDefined()
  })
})

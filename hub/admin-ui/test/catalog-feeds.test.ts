import { beforeEach, describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { fail, mockApi, people, signIn } from './catalog-helpers'
import Index from '../app/pages/feeds/index.vue'
import Detail from '../app/pages/feeds/[id].vue'
import list from '../../internal/api/testdata/admin/catalog-feeds-list.json'
import republished from '../../internal/api/testdata/admin/catalog-feeds-get-republished.json'
import personal from '../../internal/api/testdata/admin/catalog-feeds-get-personal.json'
import partial from '../../internal/api/testdata/admin/catalog-feeds-override-partial.json'
import invalid from '../../internal/api/testdata/admin/catalog-feeds-override-invalid.json'
import templatesGolden from '../../internal/api/testdata/admin/catalog-templates-list.json'

const plain = list.feeds[1]! // published by software, not overridden
const sidecars = {
  'GET /admin/api/people': people,
  'GET /admin/api/groups': { groups: [{ id: 'oncall', managed_by: '', members: [], used_by: [] }] },
  'GET /admin/api/templates': templatesGolden, // has "status"
}
beforeEach(() => signIn())

describe('feeds list', () => {
  it('shows the effective values, and marks a feed changed here', async () => {
    mockApi({ 'GET /admin/api/feeds': { feeds: [...list.feeds, republished] } })
    const w = await mountSuspended(Index, { route: '/feeds' })
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.text()).toContain('for alice')
    expect(rows[0]!.text()).toContain('Not named')
    expect(rows[1]!.text()).toContain('Everyone')
    expect(rows[1]!.text()).not.toContain('Changed here')
    expect(rows[2]!.text()).toContain('Changed here')
    expect(rows[2]!.text()).toContain('Only alice')
  })
  it('links to the feed with its person', async () => {
    mockApi({ 'GET /admin/api/feeds': list })
    const w = await mountSuspended(Index, { route: '/feeds' })
    const hrefs = w.findAll('a[aria-label^="Change"]').map(a => a.attributes('href'))
    expect(hrefs).toEqual(['/admin/feeds/mine?external_user_id=alice', '/admin/feeds/news']) // baseURL /admin/
  })
  it('says so when there are none', async () => {
    mockApi({ 'GET /admin/api/feeds': { feeds: [] } })
    expect((await mountSuspended(Index, { route: '/feeds' })).text()).toContain('has not published any feeds')
  })
})

describe('feed page', () => {
  it('sends all three keys, null for what the software publishes', async () => {
    const api = mockApi({ ...sidecars, 'GET /admin/api/feeds/news': plain, 'PUT /admin/api/feeds/news/override': partial })
    const w = await mountSuspended(Detail, { route: '/feeds/news' })
    expect(w.text()).toContain('Name: News')
    await w.find('input[name=tpl-from][value=true]').setValue(true)
    await w.find('#template_id').setValue('')
    await w.find('form').trigger('submit')
    await flushPromises()
    const put = api.writes()[0]!
    expect(put.url).toBe('/admin/api/feeds/news/override')
    expect(put.query).toBeUndefined()
    expect(put.body).toEqual({ title: null, template_id: '', audience: null })
    expect(w.text()).toContain('Other') // the saved object is shown
  })
  it('sends a name and an audience set here', async () => {
    const api = mockApi({ ...sidecars, 'GET /admin/api/feeds/news': plain, 'PUT /admin/api/feeds/news/override': republished })
    const w = await mountSuspended(Detail, { route: '/feeds/news' })
    await w.find('input[name=title-from][value=true]').setValue(true)
    await w.find('#title').setValue('  Ops news ')
    await w.find('input[name=aud-from][value=true]').setValue(true)
    await w.find('input[value=only]').setValue()
    await w.find('input[type=checkbox]').setValue(true) // alex
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(api.writes()[0]!.body).toEqual({ title: 'Ops news', template_id: null, audience: { mode: 'only', users: ['alex'], groups: [] } })
  })
  it('resets with three nulls', async () => {
    const api = mockApi({ ...sidecars, 'GET /admin/api/feeds/news': republished, 'PUT /admin/api/feeds/news/override': plain })
    const w = await mountSuspended(Detail, { route: '/feeds/news' })
    expect((w.find('#title').element as HTMLInputElement).value).toBe('Ops news')
    await w.findAll('button').find(b => b.text().startsWith('Use what my software'))!.trigger('click')
    await flushPromises()
    expect(api.writes()[0]!.body).toEqual({ title: null, template_id: null, audience: null })
    expect((w.find('input[name=title-from][value=false]').element as HTMLInputElement).checked).toBe(true)
  })
  it('has no audience control on a personal feed, and carries the person in the query', async () => {
    const api = mockApi({ ...sidecars, 'GET /admin/api/feeds/mine': personal, 'PUT /admin/api/feeds/mine/override': personal })
    const w = await mountSuspended(Detail, { route: '/feeds/mine?external_user_id=alice' })
    expect(api.calls.find(c => c.url === '/admin/api/feeds/mine')!.query).toEqual({ external_user_id: 'alice' })
    expect(w.find('input[name=aud-from]').exists()).toBe(false)
    expect(w.text()).toContain('only for its person')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(api.writes()[0]).toMatchObject({ query: { external_user_id: 'alice' }, body: { title: null, template_id: null, audience: null } })
  })
  it('shows the field errors of the hub', async () => {
    mockApi({ ...sidecars, 'GET /admin/api/feeds/news': plain, 'PUT /admin/api/feeds/news/override': fail(400, invalid) })
    const w = await mountSuspended(Detail, { route: '/feeds/news' })
    await w.find('input[name=title-from][value=true]').setValue(true)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('#title-err').text()).toBe(invalid.fields.title)
    expect(w.find('#template_id-err').text()).toBe(invalid.fields.template_id)
    expect(w.find('[role=alert]').text()).toContain('The feed was not saved.')
  })
  it('says when the template of a feed is gone', async () => {
    mockApi({ ...sidecars, 'GET /admin/api/feeds/news': { ...plain, effective: { ...plain.effective, template_id: 'deleted-one' } } })
    const w = await mountSuspended(Detail, { route: '/feeds/news' })
    expect(w.text()).toContain('Template deleted-one no longer exists')
  })
  it('says so when the feed does not exist', async () => {
    mockApi({ ...sidecars })
    expect((await mountSuspended(Detail, { route: '/feeds/nope' })).text()).toContain('This feed does not exist')
  })
})

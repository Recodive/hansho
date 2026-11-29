import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import FormField from '../app/components/FormField.vue'
import ActionRows from '../app/components/ActionRows.vue'
import AudiencePicker from '../app/components/AudiencePicker.vue'
import LevelSelect from '../app/components/LevelSelect.vue'
import QrCode from '../app/components/QrCode.vue'

describe('FormField', () => {
  it('links the label, hint and error to the control', async () => {
    const w = await mountSuspended(FormField, {
      props: { id: 'name', label: 'Name', hint: 'What people see.', error: 'Enter a name.' },
      slots: { default: '<template #default="s"><input v-bind="s"></template>' },
    })
    const input = w.find('input')
    expect(input.attributes('id')).toBe('name')
    expect(input.attributes('aria-invalid')).toBe('true')
    expect(input.attributes('aria-describedby')).toBe('name-hint name-err')
    expect(w.find('label').attributes('for')).toBe('name')
    expect(w.find('#name-err').text()).toBe('Enter a name.')
  })
  it('has no aria-invalid without an error', async () => {
    const w = await mountSuspended(FormField, { props: { id: 'x', label: 'X' }, slots: { default: '<template #default="s"><input v-bind="s"></template>' } })
    expect(w.find('input').attributes('aria-invalid')).toBeUndefined()
    expect(w.find('input').attributes('aria-describedby')).toBeUndefined()
  })
})

describe('ActionRows', () => {
  const row = (id: string, title = '') => ({ id, title, kind: '', url: '', ack: false })
  it('adds and removes rows', async () => {
    const w = await mountSuspended(ActionRows, { props: { modelValue: [row('a', 'A')] } })
    await w.find('button.ghost').trigger('click')
    expect((w.emitted('update:modelValue')![0]![0] as unknown[]).length).toBe(2)
    await w.find('button.danger').trigger('click')
    expect((w.emitted('update:modelValue')![1]![0] as unknown[]).length).toBe(1)
  })
  it('edits one row and keeps the other keys of its action', async () => {
    const w = await mountSuspended(ActionRows, { props: { modelValue: [{ ...row('a', 'A'), future: 7 }] } })
    await w.find('#a0_title').setValue('B')
    expect(w.emitted('update:modelValue')![0]![0]).toEqual([{ id: 'a', title: 'B', kind: '', url: '', ack: false, future: 7 }])
  })
  it('puts a field error on the visible row, not the wire index', async () => {
    // Visible rows: blank, "a", blank, "b". The wire has two actions, so actions[1] is the fourth visible row.
    const w = await mountSuspended(ActionRows, { props: { modelValue: [row(''), row('a', 'A'), row(''), row('b', 'B')], errors: { 'actions[1].url': 'A link button needs a link that starts with https://' } } })
    expect(w.find('#a3_url-err').text()).toContain('https://')
    expect(w.find('#a3_url').attributes('aria-invalid')).toBe('true')
    expect(w.find('#a1_url-err').exists()).toBe(false)
  })
})

describe('AudiencePicker', () => {
  it('keeps names that are gone, with a note', async () => {
    const w = await mountSuspended(AudiencePicker, {
      props: { people: ['alex'], groups: ['oncall'], modelValue: { mode: 'only', users: ['alex', 'bob'], groups: ['oncall', 'old'] } },
    })
    const text = w.text()
    expect(text).toContain('bob (not paired yet)')
    expect(text).toContain('old (no longer exists)')
    expect(w.findAll('input[type=checkbox]').every(c => (c.element as HTMLInputElement).checked)).toBe(true)
  })
  it('adds extra lines once each', async () => {
    const w = await mountSuspended(AudiencePicker, { props: { people: ['alex'], groups: [], modelValue: { mode: 'only', users: ['alex'], groups: [] } } })
    await w.find('textarea').setValue('carol\n  carol \n\nalex\ndave')
    const last = w.emitted('update:modelValue')!.at(-1)![0] as { users: string[] }
    expect(last.users).toEqual(['alex', 'carol', 'dave'])
  })
  it('does not untick a person while their name is typed in the extra lines', async () => {
    const w = await mountSuspended(AudiencePicker, { props: { people: ['alex'], groups: [], modelValue: { mode: 'only', users: ['alex'], groups: [] } } })
    await w.find('textarea').setValue('alexander')
    await w.find('textarea').setValue('alexande')
    const users = (w.emitted('update:modelValue')!.at(-1)![0] as { users: string[] }).users
    expect(users).toContain('alex')
    expect(users).toContain('alexande')
    expect(users).not.toContain('alexander')
  })
  it('switches mode and toggles a person', async () => {
    const w = await mountSuspended(AudiencePicker, { props: { people: ['alex'], groups: [], modelValue: { mode: 'everyone', users: [], groups: [] } } })
    await w.find('input[value=except]').setValue()
    expect((w.emitted('update:modelValue')![0]![0] as { mode: string }).mode).toBe('except')
    await w.find('input[type=checkbox]').setValue(true)
    expect((w.emitted('update:modelValue')!.at(-1)![0] as { users: string[] }).users).toEqual(['alex'])
  })
})

describe('LevelSelect and QrCode', () => {
  it('explains the chosen level', async () => {
    const w = await mountSuspended(LevelSelect, { props: { id: 'lvl', modelValue: 'critical', usual: "The channel's usual level" } })
    expect(w.find('#lvl-help').text()).toContain('silent')
    expect(w.findAll('option').length).toBe(6)
  })
  it('draws the path without v-html', async () => {
    const w = await mountSuspended(QrCode, { props: { size: 33, path: 'M4 4h1v1H4z' } })
    expect(w.find('svg').attributes('viewBox')).toBe('0 0 33 33')
    expect(w.find('path').attributes('d')).toBe('M4 4h1v1H4z')
  })
})

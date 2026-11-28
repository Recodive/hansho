<script setup lang="ts">
// The buttons of a channel. The page sends dropBlankActions(rows).actions, so a server error "actions[i]…" names the i-th
// non-blank row; this maps it back to the row the person sees.
import type { ChannelAction } from '../api/contract'

const props = defineProps<{ errors?: Record<string, string> }>()
const rows = defineModel<ChannelAction[]>({ default: () => [] })
const MAX = 20
const URL_HINT = 'Only for a button that opens a link. It must start with https://'

const KINDS = [
  { value: '', label: 'Plain button (your software is told when it is pressed)' },
  { value: 'url', label: 'Opens a link' },
  { value: 'text', label: 'Asks for a typed reply' },
]

// Errors by visible row: { row: { id?, title?, kind?, url?, row? } }
const byRow = computed(() => {
  const { index } = dropBlankActions(rows.value)
  const out: Record<number, Record<string, string>> = {}
  for (const [path, text] of Object.entries(props.errors ?? {})) {
    const m = /^actions\[(\d+)\](?:\.(\w+))?$/.exec(path)
    if (!m) continue
    const row = index[Number(m[1])]
    if (row === undefined) continue
    ;(out[row] ??= {})[m[2] ?? 'row'] = text
  }
  return out
})

const patch = (i: number, p: Partial<ChannelAction>) => { rows.value = rows.value.map((r, j) => (j === i ? { ...r, ...p } : r)) }
const add = () => { rows.value = [...rows.value, { id: '', title: '', kind: '', url: '', ack: false }] }
const remove = (i: number) => { rows.value = rows.value.filter((_, j) => j !== i) }
const err = (i: number, k: string) => byRow.value[i]?.[k]
</script>

<template>
  <fieldset>
    <legend class="label">Buttons</legend>
    <p class="hint">Buttons appear under the message. Leave this empty for none. A row with nothing in it is ignored.</p>
    <div v-for="(row, i) in rows" :key="i" class="action">
      <h3>Button {{ i + 1 }}</h3>
      <p v-if="err(i, 'row')" class="field-error" role="alert">{{ err(i, 'row') }}</p>
      <FormField :id="`a${i}_id`" label="Id" :error="err(i, 'id')">
        <template #default="s"><input v-bind="s" type="text" :value="row.id" autocomplete="off" spellcheck="false" @input="patch(i, { id: ($event.target as HTMLInputElement).value })"></template>
      </FormField>
      <FormField :id="`a${i}_title`" label="Label" :error="err(i, 'title')">
        <template #default="s"><input v-bind="s" type="text" :value="row.title" autocomplete="off" @input="patch(i, { title: ($event.target as HTMLInputElement).value })"></template>
      </FormField>
      <FormField :id="`a${i}_kind`" label="What it does" :error="err(i, 'kind')">
        <template #default="s">
          <select v-bind="s" :value="row.kind ?? ''" @change="patch(i, { kind: ($event.target as HTMLSelectElement).value })">
            <option v-for="k in KINDS" :key="k.value" :value="k.value">{{ k.label }}</option>
            <option v-if="row.kind && !KINDS.some(k => k.value === row.kind)" :value="row.kind">{{ row.kind }}</option>
          </select>
        </template>
      </FormField>
      <FormField :id="`a${i}_url`" label="Link" :hint="URL_HINT" :error="err(i, 'url')">
        <template #default="s"><input v-bind="s" type="text" :value="row.url ?? ''" autocomplete="off" spellcheck="false" @input="patch(i, { url: ($event.target as HTMLInputElement).value })"></template>
      </FormField>
      <label class="opt"><input type="checkbox" :checked="!!row.ack" @change="patch(i, { ack: ($event.target as HTMLInputElement).checked })"> Pressing it acknowledges the message (this stops a page from repeating)</label>
      <div><button type="button" class="btn danger" @click="remove(i)">Remove button {{ i + 1 }}</button></div>
    </div>
    <div v-if="rows.length < MAX"><button type="button" class="btn ghost" @click="add">Add a button</button></div>
  </fieldset>
</template>

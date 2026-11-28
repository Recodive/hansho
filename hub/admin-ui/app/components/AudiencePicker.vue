<script setup lang="ts">
// Who may use something: Everyone, Only, or Everyone except, with people and groups to tick. A name that is no longer in the
// list (a person not paired yet, a group that is gone) stays ticked, with a note. One extra name per line adds people who
// have not paired yet; lines are trimmed and deduplicated.
import type { Audience } from '../api/contract'

const props = defineProps<{ people: string[]; groups: string[]; error?: string; id?: string }>()
const model = defineModel<Audience>({ default: () => ({ mode: 'everyone', users: [], groups: [] }) })
const id = props.id ?? 'audience'

const extra = ref('')
const uniq = (xs: string[]) => [...new Set(xs.map(x => x.trim()).filter(Boolean))]

const peopleList = computed(() => [
  ...props.people.map(name => ({ name, label: name })),
  ...uniq(model.value.users).filter(u => !props.people.includes(u)).map(name => ({ name, label: `${name} (not paired yet)` })),
])
const groupList = computed(() => [
  ...props.groups.map(name => ({ name, label: name })),
  ...uniq(model.value.groups).filter(g => !props.groups.includes(g)).map(name => ({ name, label: `${name} (no longer exists)` })),
])

function toggle(key: 'users' | 'groups', name: string, on: boolean) {
  const cur = model.value[key].filter(x => x !== name)
  model.value = { ...model.value, [key]: on ? [...cur, name] : cur }
}
function setExtra(text: string) {
  const before = uniq(extra.value.split('\n'))
  extra.value = text
  const lines = uniq(text.split('\n'))
  // A name with a checkbox of its own is never dropped by editing the lines (typing "alexander" passes through "alex").
  const kept = model.value.users.filter(u => props.people.includes(u) || (!before.includes(u) && !lines.includes(u)))
  model.value = { ...model.value, users: uniq([...kept, ...lines]) }
}
const setMode = (mode: Audience['mode']) => { model.value = { ...model.value, mode } }
</script>

<template>
  <fieldset :aria-describedby="error ? `${id}-err` : undefined">
    <legend class="label">Who may use this</legend>
    <p v-if="error" :id="`${id}-err`" class="field-error" role="alert">{{ error }}</p>
    <label class="opt"><input type="radio" :name="`${id}-mode`" value="everyone" :checked="model.mode === 'everyone'" @change="setMode('everyone')"> Everyone who is paired</label>
    <label class="opt"><input type="radio" :name="`${id}-mode`" value="only" :checked="model.mode === 'only'" @change="setMode('only')"> Only the people and groups I tick below</label>
    <label class="opt"><input type="radio" :name="`${id}-mode`" value="except" :checked="model.mode === 'except'" @change="setMode('except')"> Everyone except the people and groups I tick below</label>
    <div class="choices">
      <p class="sub">People</p>
      <label v-for="p in peopleList" :key="p.name" class="opt"><input type="checkbox" :checked="model.users.includes(p.name)" @change="toggle('users', p.name, ($event.target as HTMLInputElement).checked)"> {{ p.label }}</label>
      <p v-if="!peopleList.length" class="hint">No one is paired yet.</p>
    </div>
    <div class="choices">
      <p class="sub">Groups</p>
      <label v-for="g in groupList" :key="g.name" class="opt"><input type="checkbox" :checked="model.groups.includes(g.name)" @change="toggle('groups', g.name, ($event.target as HTMLInputElement).checked)"> {{ g.label }}</label>
      <p v-if="!groupList.length" class="hint">There are no groups yet. You can make one on the <NuxtLink to="/groups">Groups page</NuxtLink>.</p>
    </div>
    <div class="field">
      <label :for="`${id}-extra`">Someone who has not paired yet</label>
      <p :id="`${id}-extra-hint`" class="hint">Type their name, one per line. It works as soon as they pair with that name.</p>
      <textarea :id="`${id}-extra`" rows="3" autocomplete="off" :aria-describedby="`${id}-extra-hint`" :value="extra" @input="setExtra(($event.target as HTMLTextAreaElement).value)" />
    </div>
  </fieldset>
</template>

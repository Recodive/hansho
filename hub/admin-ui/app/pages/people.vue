<script setup lang="ts">
import type { PeopleResponse, Person, RemovePersonResponse } from '../api/contract'
import { ApiError } from '../composables/useApi'

useHead({ title: 'People' })
const api = useApi()
const session = useSession()
const { push } = useToasts()
const data = ref<PeopleResponse | null>(null)
const message = ref('')
const errors = ref<Record<string, string>>({})
const names = ref<Record<string, string>>({})
const removing = ref<Person | null>(null)
const busy = ref(false)

async function load() {
  data.value = await api.get<PeopleResponse>('/people')
  names.value = Object.fromEntries(data.value.people.map(p => [p.name, p.display_name]))
}

async function save(p: Person) {
  errors.value = {}
  message.value = ''
  try {
    await api.post('/people/display-name', { person: p.name, display_name: names.value[p.name] ?? '' })
    p.display_name = names.value[p.name] ?? ''
    push(`Saved the display name of ${p.name}`)
  }
  catch (e) {
    if (!(e instanceof ApiError)) throw e
    errors.value = { [p.name]: e.fields?.display_name ?? e.message }
  }
}

async function remove() {
  const p = removing.value
  if (!p) return
  busy.value = true
  message.value = ''
  try {
    const r = await api.post<RemovePersonResponse>('/people/remove', { person: p.name })
    push(r.removed ? `${p.name} was removed` : `${p.name} was not paired any more`)
    removing.value = null
    await load()
  }
  catch (e) {
    if (!(e instanceof ApiError)) throw e
    message.value = e.message
    removing.value = null
  }
  finally {
    busy.value = false
  }
}

const open = computed({ get: () => removing.value !== null, set: (v) => { if (!v) removing.value = null } })
await load()
</script>

<template>
  <h1>People</h1>
  <p class="lead">Everyone who has paired the Hansho app with {{ session?.hub }}, including people your own software paired.</p>
  <p v-if="message" class="error" role="alert">{{ message }}</p>
  <ul v-if="data?.people.length" class="people">
    <li v-for="p in data.people" :key="p.name" class="person">
      <div class="head">
        <h2>{{ p.name }}</h2>
        <button type="button" class="btn danger" :aria-label="`Remove ${p.name}`" @click="removing = p">Remove</button>
      </div>
      <p class="meta">Paired {{ formatTime(p.paired_at) }}</p>
      <form class="row fields" @submit.prevent="save(p)">
        <FormField :id="`dn-${p.name}`" label="Display name" :hint="data.display_name_edit ? 'People can also change this in the app.' : undefined" :error="errors[p.name]">
          <template #default="f"><input v-bind="f" v-model="names[p.name]" type="text" maxlength="160" :placeholder="`Shown to others instead of ${p.name}`"></template>
        </FormField>
        <button class="btn">Save</button>
      </form>
      <div class="tablewrap" role="region" :aria-label="`Devices of ${p.name}`" tabindex="0"><table>
        <caption class="sr">Devices of {{ p.name }}</caption>
        <thead><tr><th scope="col">Device</th><th scope="col">Kind</th><th scope="col">Added</th></tr></thead>
        <tbody><tr v-for="(d, i) in p.devices" :key="i"><td>{{ d.name }}</td><td>{{ d.platform }}</td><td>{{ formatTime(d.joined_at) }}</td></tr></tbody>
      </table></div>
    </li>
  </ul>
  <p v-else-if="data" class="empty">No one is paired yet. <NuxtLink to="/pair">Pair a person</NuxtLink> to get started.</p>
  <ConfirmDialog
    v-model:open="open" :title="`Remove ${removing?.name}?`" :confirm-label="`Yes, remove ${removing?.name}`" :busy="busy"
    :description="`${removing?.name} stops receiving messages from ${session?.hub} on ${removing?.devices.length} device${removing?.devices.length === 1 ? '' : 's'}, and the app tells them so. To get back in, they need a new pair code.`"
    @confirm="remove"
  >
    <ul class="plain"><li v-for="(d, i) in removing?.devices" :key="i">{{ d.name }} ({{ d.platform }})</li></ul>
  </ConfirmDialog>
</template>

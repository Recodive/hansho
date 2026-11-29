<script setup lang="ts">
import type { ApiKey, CreateKeyResponse, KeysResponse } from '../api/contract'
import { ApiError } from '../composables/useApi'

useHead({ title: 'API keys' })
const api = useApi()
const session = useSession()
const { push } = useToasts()
const keys = ref<ApiKey[]>([])
const name = ref('')
const errors = ref<Record<string, string>>({})
const message = ref('')
const busy = ref(false)
// The secret is shown once, from this response only; it is never stored or put in the URL.
const made = ref<CreateKeyResponse | null>(null)
const revoking = ref<ApiKey | null>(null)

async function load() {
  keys.value = (await api.get<KeysResponse>('/keys')).keys
}

async function create() {
  busy.value = true
  errors.value = {}
  message.value = ''
  try {
    made.value = await api.post<CreateKeyResponse>('/keys', { name: name.value.trim() })
    name.value = ''
    await load()
  }
  catch (e) {
    if (!(e instanceof ApiError)) throw e
    errors.value = e.fields ?? {}
    message.value = e.message
  }
  finally {
    busy.value = false
  }
}

async function revoke() {
  const k = revoking.value
  if (!k) return
  busy.value = true
  message.value = ''
  try {
    await api.del(`/keys/${k.id}`)
    push(`Revoked ${k.name}`)
  }
  catch (e) {
    if (!(e instanceof ApiError)) throw e
    if (e.error !== 'already_revoked') message.value = e.message
  }
  finally {
    busy.value = false
    revoking.value = null
    await load()
  }
}

const open = computed({ get: () => revoking.value !== null, set: (v) => { if (!v) revoking.value = null } })
await load()
</script>

<template>
  <h1>API keys</h1>
  <p class="lead">An API key lets your own software send messages through {{ session?.hub }}. Give each piece of software its own key, so you can switch one off without breaking the others.</p>
  <p v-if="message" class="error" role="alert">{{ message }}</p>
  <section v-if="made" aria-labelledby="made-h">
    <h2 id="made-h">Key made: {{ made.key.name }}</h2>
    <p class="warn" role="note"><strong>Copy it now.</strong> The hub does not keep the key itself, so it cannot show it again. If you lose it, revoke it and make a new one.</p>
    <div class="field">
      <label for="secret">API key</label>
      <input id="secret" type="text" :value="made.secret" readonly autocomplete="off" spellcheck="false" @focus="($event.target as HTMLInputElement).select()">
      <div><CopyButton :text="made.secret" what="key" /></div>
    </div>
    <p>Your software sends it with every request as <code>Authorization: Bearer</code> followed by the key. Keep it secret, like a password.</p>
    <button type="button" class="btn ghost" @click="made = null">Done</button>
  </section>
  <div v-if="keys.length" class="tablewrap" role="region" aria-label="API keys" tabindex="0"><table class="keys">
    <caption class="sr">API keys</caption>
    <thead><tr><th scope="col">Name</th><th scope="col">Made</th><th scope="col">Status</th><th scope="col"><span class="sr">Action</span></th></tr></thead>
    <tbody>
      <tr v-for="k in keys" :key="k.id">
        <td>{{ k.name }}</td>
        <td>{{ formatTime(k.created_at) }}</td>
        <template v-if="k.revoked_at"><td>Switched off {{ formatTime(k.revoked_at) }}</td><td /></template>
        <template v-else><td>Working</td><td><button type="button" class="btn danger" :aria-label="`Revoke ${k.name}`" @click="revoking = k">Revoke</button></td></template>
      </tr>
    </tbody>
  </table></div>
  <p v-else class="empty">There are no keys yet.</p>
  <h2>Make a new key</h2>
  <form class="stack" @submit.prevent="create">
    <FormField id="name" label="What is it for?" hint="For example &quot;billing backend&quot;. You will see this name in the list." :error="errors.name">
      <template #default="f"><input v-bind="f" v-model="name" type="text" maxlength="256" required autocomplete="off"></template>
    </FormField>
    <div><button class="btn" :disabled="busy">Make key</button></div>
  </form>
  <ConfirmDialog
    v-model:open="open" :title="`Revoke ${revoking?.name}?`" confirm-label="Yes, revoke it" :busy="busy"
    description="Software using this key is refused straight away. This cannot be undone: you would need to make a new key and put it into that software."
    @confirm="revoke"
  />
</template>

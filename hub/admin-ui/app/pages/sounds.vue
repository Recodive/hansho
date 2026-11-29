<script setup lang="ts">
import type { Sound, SoundsResponse, Use } from '../api/contract'
import { ApiError } from '../composables/useApi'

useHead({ title: 'Sounds' })
const api = useApi()
const { push } = useToasts()
const list = ref((await api.get<SoundsResponse>('/sounds')).sounds)
const reload = async () => { list.value = (await api.get<SoundsResponse>('/sounds')).sounds }

const typeName = (ct: string) => (ct.includes('caf') ? 'CAF' : ct.includes('wav') ? 'WAV' : ct.includes('aif') ? 'AIFF' : ct)
const usedBy = (u: Use[]) => (u.length ? `Used by ${u.length} ${u.length === 1 ? 'channel' : 'channels'}` : 'No channel uses it yet')

// Upload
const formEl = ref<HTMLFormElement>()
const id = ref('')
const file = ref<File | null>(null)
const errors = ref<Record<string, string>>({})
const top = ref('')
const busy = ref(false)

async function upload() {
  errors.value = {}
  top.value = ''
  if (!file.value) { errors.value = { file: 'Choose a sound file.' }; top.value = 'The sound was not saved. Fix what is marked below and try again.'; return }
  const sid = id.value.trim()
  if (!sid) { errors.value = { id: 'Enter an id for the sound.' }; top.value = 'The sound was not saved. Fix what is marked below and try again.'; return }
  busy.value = true
  try {
    // multipart: the browser sets the content type, with its boundary
    const body = new FormData()
    body.append('file', file.value)
    await api.put<Sound>(`/sounds/${encodeURIComponent(sid)}`, body)
    push('Sound saved')
    formEl.value?.reset()
    id.value = ''
    file.value = null
    await reload()
  }
  catch (e) {
    if (!(e instanceof ApiError)) throw e
    errors.value = e.fields ?? {}
    top.value = e.fields ? `${e.message} Fix what is marked below and try again.` : e.message
    if (e.error === 'managed') await reload()
  }
  finally {
    busy.value = false
  }
}

// Delete
const target = ref<Sound | null>(null)
const open = computed({ get: () => !!target.value, set: (v: boolean) => { if (!v) target.value = null } })
const error = ref('')

async function remove() {
  const s = target.value
  if (!s) return
  busy.value = true
  error.value = ''
  try {
    await api.del(`/sounds/${s.id}`)
    list.value = list.value.filter(x => x.id !== s.id)
    push('Sound deleted')
    target.value = null
  }
  catch (e) {
    if (e instanceof ApiError && e.error === 'in_use') s.used_by = e.used_by ?? s.used_by // a channel started using it meanwhile
    else { error.value = (e as Error).message; target.value = null; await reload() }
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <h1>Sounds</h1>
  <p class="lead">A sound is what plays when a notification arrives. Upload a sound here, then choose it for a channel.</p>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <ul v-if="list.length" class="people">
    <li v-for="s in list" :key="s.id" class="person">
      <div class="head">
        <h2>{{ s.id }}</h2>
        <div class="row"><button v-if="!s.managed_by" type="button" class="btn danger" :aria-label="`Delete ${s.id}`" @click="target = s">Delete</button></div>
      </div>
      <p class="meta">{{ typeName(s.content_type) }} file, {{ formatSize(s.size) }}</p>
      <p class="meta">Fingerprint <code>{{ s.sha256_prefix }}</code></p>
      <p class="meta">{{ usedBy(s.used_by) }}</p>
      <ManagedBadge v-if="s.managed_by" :managed-by="s.managed_by" :endpoint="`/sounds/${s.id}`" @taken="reload" />
    </li>
  </ul>
  <p v-else class="empty">There are no sounds yet.</p>

  <h2>Upload a sound</h2>
  <p v-if="top" class="error" role="alert">{{ top }}</p>
  <form ref="formEl" class="stack wide" @submit.prevent="upload">
    <FormField id="id" label="Id" hint="A short word to name the sound, such as chime. Letters, numbers, dashes and underscores. Using the id of a sound that exists replaces that sound." :error="errors.id">
      <template #default="s"><input v-bind="s" v-model="id" type="text" maxlength="64" required autocomplete="off" spellcheck="false"></template>
    </FormField>
    <FormField id="file" label="Sound file" hint="A CAF, WAV or AIFF file of at most 1 MB. A WAV or AIFF must be shorter than 30 seconds." :error="errors.file">
      <template #default="s"><input v-bind="s" type="file" accept=".caf,.wav,.aif,.aiff,.aifc,audio/x-caf,audio/wav,audio/aiff" required @change="file = ($event.target as HTMLInputElement).files?.[0] ?? null"></template>
    </FormField>
    <div><button class="btn" :disabled="busy">Upload sound</button></div>
  </form>

  <ConfirmDialog v-model:open="open" :title="`Delete ${target?.id}?`" :description="target?.used_by.length ? 'A sound cannot be deleted while a channel uses it, because that channel would be left pointing at nothing.' : 'The sound is removed from the hub and the apps stop downloading it. You can upload a sound with the same id again later.'" confirm-label="Yes, delete it" :busy="busy || !!target?.used_by.length" @confirm="remove">
    <template v-if="target?.used_by.length">
      <p>These channels use it:</p>
      <ul class="uses">
        <li v-for="u in target.used_by" :key="u.id"><NuxtLink :to="`/channels/${u.id}`">{{ u.name }}</NuxtLink> (<code>{{ u.id }}</code>)</li>
      </ul>
      <p>Change those channels to another sound, or to the app's default, then come back here.</p>
    </template>
  </ConfirmDialog>
</template>

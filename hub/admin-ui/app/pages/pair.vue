<script setup lang="ts">
import type { PairResponse } from '../api/contract'
import { ApiError } from '../composables/useApi'

useHead({ title: 'Pair a person' })
const api = useApi()
const session = useSession()
const name = ref('')
const errors = ref<Record<string, string>>({})
const message = ref('')
const busy = ref(false)
// The pair code lives in component state only, never in the URL or storage (2.3).
const result = ref<PairResponse | null>(null)
const minutes = computed(() => result.value ? Math.max(1, Math.round((Date.parse(result.value.expires_at) - Date.now()) / 60000)) : 0)

async function submit() {
  busy.value = true
  errors.value = {}
  message.value = ''
  try {
    result.value = await api.post<PairResponse>('/pair', { name: name.value.trim() })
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
function again() {
  result.value = null
  name.value = ''
}
</script>

<template>
  <template v-if="result">
    <h1>Pair code for {{ result.name }}</h1>
    <p class="lead">Ask {{ result.name }} to open the Hansho app, tap to add a hub and scan this code. Or send the link below to their phone and open it there.</p>
    <QrCode v-if="result.qr" :size="result.qr.size" :path="result.qr.path" :label="`Pair code for ${result.name}`" />
    <div class="field">
      <label for="link">Pair link</label>
      <input id="link" type="text" :value="result.link" readonly @focus="($event.target as HTMLInputElement).select()">
      <div><CopyButton :text="result.link" what="pair link" /></div>
    </div>
    <dl class="facts">
      <div><dt>Valid until</dt><dd><time :datetime="result.expires_at">{{ formatTime(result.expires_at) }}</time> ({{ minutes }} minutes from now)</dd></div>
      <div><dt>Use</dt><dd>One person, one time. Once it has been scanned or has run out, make a new one.</dd></div>
    </dl>
    <p>This code is not saved anywhere you can look at it later. <a href="#" @click.prevent="again">Pair someone else</a> or <NuxtLink to="/people">see who is paired</NuxtLink>.</p>
  </template>
  <template v-else>
    <h1>Pair a person</h1>
    <p class="lead">Type the person's name. The hub makes a pair code that works once and only for {{ session?.hub }}. The person then scans it with the Hansho app.</p>
    <p v-if="message" class="error" role="alert">{{ message }}</p>
    <form class="stack" @submit.prevent="submit">
      <FormField id="name" label="Name" hint="This is how you find the person later, for example a name or an email address. Your own software uses the same name to send them messages." :error="errors.name">
        <template #default="f"><input v-bind="f" v-model="name" type="text" maxlength="256" required autocomplete="off"></template>
      </FormField>
      <div><button class="btn" :disabled="busy">Make pair code</button></div>
    </form>
  </template>
</template>

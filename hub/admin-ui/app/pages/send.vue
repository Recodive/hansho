<script setup lang="ts">
import type { PeopleResponse, SendOptions, SendRequest, SendResponse } from '../api/contract'
import { ApiError } from '../composables/useApi'

useHead({ title: 'Send a test message' })
const route = useRoute()
const api = useApi()
const person = computed(() => (typeof route.query.person === 'string' ? route.query.person.trim() : ''))

// Step 1: who gets it.
const people = ref<string[]>([])
const who = ref('')
const other = ref('')
const whoError = ref('')
// Step 2: the form, for the channels that person may use.
const options = ref<SendOptions | null>(null)
const f = reactive({ channel: '', level: '', title: '', body: '', data: '', interval: '', retries: '' })
const errors = ref<Record<string, string>>({})
const message = ref('')
const busy = ref(false)

async function load() {
  if (!person.value) {
    people.value = (await api.get<PeopleResponse>('/people')).people.map(p => p.name)
    return
  }
  try {
    options.value = await api.get<SendOptions>('/send/options', { person: person.value })
    f.channel = options.value.channels[0]?.id ?? ''
  }
  catch (e) {
    if (!(e instanceof ApiError) || e.status !== 400) throw e
    whoError.value = e.fields?.person ?? e.message
    await navigateTo('/send')
  }
}

async function choose() {
  const name = other.value.trim() || who.value
  if (!name) {
    whoError.value = 'Choose a person, or type a name of at most 256 bytes.'
    return
  }
  await navigateTo({ path: '/send', query: { person: name } })
}

// Whole numbers only; an empty box means "the usual".
function whole(v: string, key: string, text: string): number | null | undefined {
  const t = v.trim()
  if (!t) return null
  if (/^\d+$/.test(t)) return Number(t)
  errors.value[key] = text
  return undefined
}

async function submit() {
  errors.value = {}
  message.value = ''
  let data: Record<string, unknown> | null = null
  if (f.data.trim()) {
    try {
      const v: unknown = JSON.parse(f.data.replaceAll('\r\n', '\n'))
      if (typeof v !== 'object' || v === null || Array.isArray(v)) throw new Error('not an object')
      data = v as Record<string, unknown>
    }
    catch {
      errors.value.data = 'This must be a JSON object such as {"name": "Ada"}, or empty.'
    }
  }
  const interval_s = whole(f.interval, 'page.interval_s', 'Enter a number of seconds from 1 to 86400, or leave this empty.')
  const max_retries = whole(f.retries, 'page.max_retries', 'Enter a number from 0 to 100, or leave this empty.')
  if (Object.keys(errors.value).length) {
    message.value = 'The message was not sent. Fix what is marked below and try again.'
    return
  }
  const body: SendRequest = {
    person: person.value, channel: f.channel, level: f.level || null, title: f.title, body: f.body, data,
    page: { interval_s: interval_s ?? null, max_retries: max_retries ?? null },
  }
  busy.value = true
  try {
    const r = await api.post<SendResponse>('/send', body)
    await navigateTo({ path: `/messages/${r.message.id}`, query: { sent: '1', ...(r.lowered_from ? { asked: r.lowered_from } : {}) } })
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

watch(person, () => {
  options.value = null
  load()
})
await load()
</script>

<template>
  <h1>Send a test message</h1>
  <template v-if="!person">
    <p class="lead">Check that a channel reaches someone. First choose who gets the message.</p>
    <p v-if="whoError" class="error" role="alert">{{ whoError }}</p>
    <form class="stack" @submit.prevent="choose">
      <div class="field">
        <label for="who">A person who is paired</label>
        <select id="who" v-model="who">
          <option value="">Choose a person</option>
          <option v-for="p in people" :key="p" :value="p">{{ p }}</option>
        </select>
      </div>
      <FormField id="other" label="Or type a name" hint="If you type a name, it is used instead of the person above.">
        <template #default="s"><input v-bind="s" v-model="other" type="text" maxlength="256" autocomplete="off"></template>
      </FormField>
      <div><button class="btn">Next</button></div>
    </form>
  </template>
  <template v-else-if="options">
    <p class="lead">To <strong>{{ person }}</strong>. <NuxtLink to="/send">Choose someone else</NuxtLink></p>
    <p v-if="options.devices === 0" class="warn" role="note"><strong>No device is paired for {{ person }}.</strong> The message can still be sent, but it is marked as not deliverable.</p>
    <form v-if="options.channels.length" class="stack wide" @submit.prevent="submit">
      <p v-if="message" class="error" role="alert">{{ message }}</p>
      <FormField id="channel" label="Channel" :hint="`Only channels ${person} may use are listed.`" :error="errors.channel">
        <template #default="s">
          <select v-bind="s" v-model="f.channel">
            <option v-for="c in options.channels" :key="c.id" :value="c.id">{{ c.name }} ({{ c.id }}), up to {{ levelLabel(c.max_level) }}</option>
          </select>
        </template>
      </FormField>
      <FormField id="level" label="Level" hint="A message never goes above its channel's highest level, shown next to the channel. The next page says which level it went out at." :error="errors.level">
        <template #default="s"><LevelSelect :id="s.id" v-model="f.level" usual="The channel's usual level" :describedby="s['aria-describedby']" :invalid="!!errors.level" /></template>
      </FormField>
      <FormField id="title" label="Title" :error="errors.title">
        <template #default="s"><input v-bind="s" v-model="f.title" type="text" required autocomplete="off"></template>
      </FormField>
      <FormField id="body" label="Message" :error="errors.body">
        <template #default="s"><textarea v-bind="s" v-model="f.body" rows="4" required /></template>
      </FormField>
      <FormField id="data" label="Template data (optional)" hint="Only if the channel has a template that needs values. Write it as JSON, for example {&quot;name&quot;: &quot;Ada&quot;}." :error="errors.data">
        <template #default="s"><textarea v-bind="s" v-model="f.data" rows="3" spellcheck="false" autocomplete="off" /></template>
      </FormField>
      <fieldset>
        <legend class="label">If it goes out as a page</legend>
        <p class="hint">A page repeats until someone acknowledges it. Leave these empty to use the usual 120 seconds and 5 repeats.</p>
        <FormField id="interval" label="Repeat every (seconds)" :error="errors['page.interval_s']">
          <template #default="s"><input v-bind="s" v-model="f.interval" type="text" inputmode="numeric" autocomplete="off"></template>
        </FormField>
        <FormField id="retries" label="Repeat at most (times)" :error="errors['page.max_retries']">
          <template #default="s"><input v-bind="s" v-model="f.retries" type="text" inputmode="numeric" autocomplete="off"></template>
        </FormField>
      </fieldset>
      <div class="row"><button class="btn" :disabled="busy">Send message</button><NuxtLink class="btn ghost" to="/send">Cancel</NuxtLink></div>
    </form>
    <p v-else class="empty">{{ person }} cannot use any channel yet. Make one on the <NuxtLink to="/channels">Channels page</NuxtLink>, or change who may use an existing one.</p>
  </template>
</template>

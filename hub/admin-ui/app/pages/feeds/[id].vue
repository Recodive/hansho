<script setup lang="ts">
import type { Audience, Feed, FeedOverrideRequest, GroupsResponse, PeopleResponse, TemplatesResponse } from '../../api/contract'
import { ApiError } from '../../composables/useApi'

useHead({ title: 'Feed' })
const route = useRoute()
const api = useApi()
const { push } = useToasts()
const id = String(route.params.id)
const eu = String(route.query.external_user_id ?? '')
const query = eu ? { external_user_id: eu } : undefined
const path = `/feeds/${id}`

const [people, groups, templates, first] = await Promise.all([
  api.get<PeopleResponse>('/people'),
  api.get<GroupsResponse>('/groups'),
  api.get<TemplatesResponse>('/templates'),
  api.get<Feed>(path, query).catch((e) => { if ((e as { status?: number }).status === 404) return null; throw e }),
])
const feed = ref<Feed | null>(first)
const personal = eu !== ''

// Per setting: "own" is false while the publisher's value applies (the override is null).
const form = reactive({
  titleOwn: false, title: '', tplOwn: false, tpl: '', audOwn: false,
  aud: { mode: 'everyone', users: [], groups: [] } as Audience,
})
function fill(f: Feed) {
  const o = f.override ?? { title: null, template_id: null, audience: null }
  const a = o.audience ?? f.effective.audience
  Object.assign(form, {
    titleOwn: o.title !== null, title: o.title ?? f.published.title,
    tplOwn: o.template_id !== null, tpl: o.template_id ?? f.published.template_id,
    audOwn: o.audience !== null, aud: { mode: a.mode, users: [...a.users], groups: [...a.groups] },
  })
}
if (first) fill(first)

const errors = ref<Record<string, string>>({})
const top = ref('')
const busy = ref(false)
const audienceError = computed(() => Object.entries(errors.value).find(([k]) => k.startsWith('audience'))?.[1])
const templateIds = computed(() => {
  const ids = templates.templates.map(t => t.id)
  return !form.tpl || ids.includes(form.tpl) ? ids : [...ids, form.tpl]
})
const gone = computed(() => !!feed.value?.effective.template_id && !templates.templates.some(t => t.id === feed.value!.effective.template_id))
const FROM: Record<Feed['effective']['audience_from'], string> = {
  admin: 'Set here', feed: 'Set by your software', channel: "The feed's channel decides", everyone: 'No restriction', person: 'Its person only',
}

async function send(body: FeedOverrideRequest, done: string) {
  busy.value = true
  errors.value = {}
  top.value = ''
  try {
    feed.value = await api.put<Feed>(`${path}/override`, body, query)
    fill(feed.value)
    push(done)
  }
  catch (e) {
    if (!(e instanceof ApiError)) throw e
    errors.value = e.fields ?? {}
    top.value = e.fields ? `${e.message} Fix what is marked below and try again.` : e.message
  }
  finally {
    busy.value = false
  }
}
// All three keys are always sent: null is "use what the software publishes", "" is a real (empty) value.
const save = () => send({
  title: form.titleOwn ? form.title.trim() : null,
  template_id: form.tplOwn ? form.tpl : null,
  audience: !personal && form.audOwn ? form.aud : null,
}, 'Feed saved')
const reset = () => send({ title: null, template_id: null, audience: null }, 'Feed reset')
</script>

<template>
  <p v-if="!feed" class="empty">This feed does not exist (any more). <NuxtLink to="/feeds">Back to feeds</NuxtLink></p>
  <template v-else>
    <h1>Feed <code>{{ id }}</code><template v-if="personal"> for {{ eu }}</template></h1>
    <p class="lead">Your software publishes this feed. What you set here stays when it publishes again, and you can go back to what it publishes at any time.</p>
    <p v-if="top" class="error" role="alert">{{ top }}</p>
    <h2>What the app uses now</h2>
    <p class="meta">Name: {{ feed.effective.title || 'Not named (the app shows the id)' }}</p>
    <p class="meta">Template: {{ feed.effective.template_id || 'Automatic layout' }}</p>
    <p class="meta">Who sees it: {{ audienceText(feed.effective.audience) }} ({{ FROM[feed.effective.audience_from] }})</p>
    <p class="meta">Last updated {{ formatTime(feed.updated_at) }}</p>
    <p v-if="gone" class="warn" role="note">Template {{ feed.effective.template_id }} no longer exists. The app shows the automatic layout.</p>

    <form class="stack wide" @submit.prevent="save">
      <fieldset>
        <legend class="label">Name in the app</legend>
        <label class="opt"><input v-model="form.titleOwn" type="radio" name="title-from" :value="false"><span>Use what your software publishes (<code>{{ feed.published.title || 'no name' }}</code>)</span></label>
        <label class="opt"><input v-model="form.titleOwn" type="radio" name="title-from" :value="true"><span>Use a name set here</span></label>
        <FormField id="title" label="Name" hint="At most 64 bytes. Empty shows the feed's id." :error="errors.title">
          <template #default="s"><input v-bind="s" v-model="form.title" type="text" maxlength="64" autocomplete="off" :disabled="!form.titleOwn"></template>
        </FormField>
      </fieldset>
      <fieldset>
        <legend class="label">Template</legend>
        <label class="opt"><input v-model="form.tplOwn" type="radio" name="tpl-from" :value="false"><span>Use what your software publishes (<code>{{ feed.published.template_id || 'automatic layout' }}</code>)</span></label>
        <label class="opt"><input v-model="form.tplOwn" type="radio" name="tpl-from" :value="true"><span>Use a template set here</span></label>
        <FormField id="template_id" label="Template" :error="errors.template_id">
          <template #default="s">
            <select v-bind="s" v-model="form.tpl" :disabled="!form.tplOwn">
              <option value="">Automatic layout (no template)</option>
              <option v-for="x in templateIds" :key="x" :value="x">{{ x }}</option>
            </select>
          </template>
        </FormField>
      </fieldset>
      <p v-if="personal" class="hint">A personal feed is only for its person, so who sees it cannot be changed.</p>
      <fieldset v-else>
        <legend class="label">Who sees it</legend>
        <label class="opt"><input v-model="form.audOwn" type="radio" name="aud-from" :value="false"><span>Use what your software publishes ({{ feed.published.audience ? audienceText(feed.published.audience) : "nothing, so the channel's audience or everyone applies" }})</span></label>
        <label class="opt"><input v-model="form.audOwn" type="radio" name="aud-from" :value="true"><span>Use an audience set here</span></label>
        <div v-if="form.audOwn">
          <AudiencePicker v-model="form.aud" id="feed-audience" :people="people.people.map(p => p.name)" :groups="groups.groups.map(g => g.id)" :error="audienceError" />
        </div>
      </fieldset>
      <div class="row">
        <button class="btn" :disabled="busy">Save feed</button>
        <button type="button" class="btn ghost" :disabled="busy" @click="reset">Use what my software publishes</button>
        <NuxtLink class="btn ghost" to="/feeds">Back to feeds</NuxtLink>
      </div>
    </form>
  </template>
</template>

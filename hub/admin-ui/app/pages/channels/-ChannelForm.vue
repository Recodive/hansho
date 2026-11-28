<script setup lang="ts">
// The channel form, for /channels/new (no id) and /channels/<id>. The leading "-" keeps it out of the routes.
import type { Audience, Channel, ChannelAction, ChannelInput, GroupsResponse, Level, PeopleResponse, SoundsResponse, TemplatesResponse } from '../../api/contract'
import { ApiError } from '../../composables/useApi'

const props = defineProps<{ id?: string }>()
const api = useApi()
const { push } = useToasts()
const isNew = !props.id
useHead({ title: isNew ? 'New channel' : 'Edit channel' })

const missing = (e: unknown) => { if ((e as { status?: number }).status === 404) return null; throw e }
const [people, groups, sounds, templates, first] = await Promise.all([
  api.get<PeopleResponse>('/people'),
  api.get<GroupsResponse>('/groups'),
  api.get<SoundsResponse>('/sounds'),
  api.get<TemplatesResponse>('/templates'),
  isNew ? null : api.get<Channel>(`/channels/${props.id}`).catch(missing),
])
const channel = ref<Channel | null>(first)

const form = reactive({
  id: '', name: '', default_level: 'active' as Level, max_level: 'time-sensitive' as Level, sound: '', template_id: '', thread: '',
  actions: [] as ChannelAction[], audience: { mode: 'everyone', users: [], groups: [] } as Audience,
})
function fill(c: Channel) {
  Object.assign(form, {
    id: c.id, name: c.name, default_level: c.default_level, max_level: c.max_level, sound: c.sound, template_id: c.template_id, thread: c.thread,
    // An action stored without some keys (a sender wrote it) still gets a full row to edit.
    actions: c.actions.map(a => Object.assign({ kind: '', url: '', ack: false }, a) as ChannelAction),
    audience: { mode: c.audience.mode, users: [...c.audience.users], groups: [...c.audience.groups] },
  })
}
if (first) fill(first)

const errors = ref<Record<string, string>>({})
const top = ref('')
const busy = ref(false)
const audienceError = computed(() => Object.entries(errors.value).find(([k]) => k.startsWith('audience'))?.[1])
const withCurrent = (ids: string[], cur: string) => (!cur || ids.includes(cur) ? ids : [...ids, cur])
const soundIds = computed(() => withCurrent(sounds.sounds.map(s => s.id), form.sound))
const templateIds = computed(() => withCurrent(templates.templates.map(t => t.id), form.template_id))
// The stored object without id and managed_by is what a script would send, so that is what "Copy as API call" shows.
const call = computed(() => {
  if (!channel.value) return null
  const { id: _id, managed_by: _m, ...body } = channel.value
  return body
})

async function reload() {
  channel.value = await api.get<Channel>(`/channels/${props.id}`).catch(missing)
  if (channel.value) fill(channel.value)
}

async function save() {
  busy.value = true
  errors.value = {}
  top.value = ''
  const body: ChannelInput = {
    name: form.name.trim(), default_level: form.default_level, max_level: form.max_level, sound: form.sound, template_id: form.template_id,
    thread: form.thread.trim(), actions: dropBlankActions(form.actions).actions, audience: form.audience,
  }
  try {
    if (isNew) await api.post<Channel>('/channels', { id: form.id.trim(), ...body })
    else await api.put<Channel>(`/channels/${props.id}`, body)
    push('Channel saved')
    await navigateTo('/channels')
  }
  catch (e) {
    if (!(e instanceof ApiError)) throw e
    errors.value = e.fields ?? (e.error === 'exists' ? { id: e.message } : {})
    top.value = e.fields ? `${e.message} Fix what is marked below and try again.` : e.message
    if (e.error === 'managed') await reload()
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <p v-if="!isNew && !channel" class="empty">This channel does not exist (any more). <NuxtLink to="/channels">Back to channels</NuxtLink></p>
  <template v-else>
    <h1>{{ isNew ? 'New channel' : 'Edit channel' }}</h1>
    <p class="lead">Choose how loud messages on this channel may get, who may receive them, and what they look and sound like.</p>
    <p v-if="top" class="error" role="alert">{{ top }}</p>
    <ManagedBadge :managed-by="channel?.managed_by ?? ''" :endpoint="`/channels/${id}`" @taken="reload">
      <form class="stack wide" @submit.prevent="save">
        <FormField v-if="isNew" id="id" label="Id" hint="A short word your software uses to send to this channel, such as billing. Letters, numbers, dots, dashes and underscores. You cannot change it later." :error="errors.id">
          <template #default="s"><input v-bind="s" v-model="form.id" type="text" maxlength="64" required autocomplete="off" spellcheck="false"></template>
        </FormField>
        <div v-else class="field"><span class="label">Id</span><p class="hint">This channel's id is <code>{{ id }}</code>. It cannot be changed.</p></div>
        <FormField id="name" label="Name" hint="What people see in the app, for example &quot;Billing alerts&quot;." :error="errors.name">
          <template #default="s"><input v-bind="s" v-model="form.name" type="text" maxlength="256" required autocomplete="off"></template>
        </FormField>
        <FormField id="default_level" label="Starting level" hint="How a message is sent when the sender does not ask for a level." :error="errors.default_level">
          <template #default="s"><LevelSelect id="default_level" v-model="form.default_level" :describedby="s['aria-describedby']" :invalid="!!errors.default_level" /></template>
        </FormField>
        <FormField id="max_level" label="Highest level" hint="The loudest a message on this channel may be. A message that asks for more is sent at this level." :error="errors.max_level">
          <template #default="s"><LevelSelect id="max_level" v-model="form.max_level" :describedby="s['aria-describedby']" :invalid="!!errors.max_level" /></template>
        </FormField>
        <FormField id="sound" label="Sound" :error="errors.sound">
          <template #default="s">
            <select v-bind="s" v-model="form.sound">
              <option value="">The app's default sound</option>
              <option v-for="x in soundIds" :key="x" :value="x">{{ x }}</option>
            </select>
          </template>
        </FormField>
        <FormField id="template_id" label="Template" hint="A template changes how the message looks in the app." :error="errors.template_id">
          <template #default="s">
            <select v-bind="s" v-model="form.template_id">
              <option value="">No template (a plain notification)</option>
              <option v-for="x in templateIds" :key="x" :value="x">{{ x }}</option>
            </select>
          </template>
        </FormField>
        <FormField id="thread" label="Thread" hint="Messages with the same thread are grouped together on the lock screen. Leave it empty to use the channel's id." :error="errors.thread">
          <template #default="s"><input v-bind="s" v-model="form.thread" type="text" maxlength="256" autocomplete="off"></template>
        </FormField>
        <ActionRows v-model="form.actions" :errors="errors" />
        <AudiencePicker v-model="form.audience" :people="people.people.map(p => p.name)" :groups="groups.groups.map(g => g.id)" :error="audienceError" />
        <div class="row"><button class="btn" :disabled="busy">Save channel</button><NuxtLink class="btn ghost" to="/channels">Cancel</NuxtLink></div>
      </form>
    </ManagedBadge>
    <ApiCall v-if="call" :path="`/api/v1/channels/${id}`" :body="call" />
  </template>
</template>

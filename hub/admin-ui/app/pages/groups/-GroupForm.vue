<script setup lang="ts">
// The group form, for /groups/new (no id) and /groups/<id>. The leading "-" keeps it out of the routes.
import type { Group, GroupCreate, GroupInput } from '../../api/contract'
import { ApiError } from '../../composables/useApi'

const props = defineProps<{ id?: string }>()
const api = useApi()
const { push } = useToasts()
const isNew = !props.id
useHead({ title: isNew ? 'New group' : 'Edit group' })

const missing = (e: unknown) => { if ((e as { status?: number }).status === 404) return null; throw e }
const group = ref<Group | null>(isNew ? null : await api.get<Group>(`/groups/${props.id}`).catch(missing))
const form = reactive({ id: '', members: '' })
const fill = (g: Group) => Object.assign(form, { id: g.id, members: g.members.join('\n') })
if (group.value) fill(group.value)

const errors = ref<Record<string, string>>({})
const top = ref('')
const busy = ref(false)
// One name per line; blanks dropped and repeats removed (the hub does the same).
const members = () => [...new Set(form.members.split('\n').map(m => m.trim()).filter(Boolean))]

async function reload() {
  group.value = await api.get<Group>(`/groups/${props.id}`).catch(missing)
  if (group.value) fill(group.value)
}

async function save() {
  busy.value = true
  errors.value = {}
  top.value = ''
  try {
    if (isNew) await api.post('/groups', { id: form.id.trim(), members: members() } satisfies GroupCreate)
    else await api.put(`/groups/${props.id}`, { members: members() } satisfies GroupInput)
    push('Group saved')
    await navigateTo('/groups')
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
  <p v-if="!isNew && !group" class="empty">This group does not exist (any more). <NuxtLink to="/groups">Back to groups</NuxtLink></p>
  <template v-else>
    <h1>{{ isNew ? 'New group' : 'Edit group' }}</h1>
    <p class="lead">A group is a list of people. People do not have to be paired yet.</p>
    <p v-if="top" class="error" role="alert">{{ top }}</p>
    <ManagedBadge :managed-by="group?.managed_by ?? ''" :endpoint="`/groups/${id}`" @taken="reload">
      <form class="stack wide" @submit.prevent="save">
        <FormField v-if="isNew" id="id" label="Id" hint="A short word to call the group, such as oncall. Letters, numbers, dashes and underscores. You cannot change it later." :error="errors.id">
          <template #default="s"><input v-bind="s" v-model="form.id" type="text" maxlength="64" required autocomplete="off" spellcheck="false"></template>
        </FormField>
        <div v-else class="field"><span class="label">Id</span><p class="hint">This group's id is <code>{{ id }}</code>. It cannot be changed.</p></div>
        <FormField id="members" label="People in the group" hint="One name per line, the same names as on the People page." :error="errors.members">
          <template #default="s"><textarea v-bind="s" v-model="form.members" rows="8" autocomplete="off" spellcheck="false" /></template>
        </FormField>
        <div class="row"><button class="btn" :disabled="busy">Save group</button><NuxtLink class="btn ghost" to="/groups">Cancel</NuxtLink></div>
      </form>
    </ManagedBadge>
    <ApiCall v-if="group" :path="`/api/v1/groups/${id}`" :body="{ members: group.members }" />
  </template>
</template>

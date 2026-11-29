<script setup lang="ts">
import type { Group, GroupsResponse } from '../../api/contract'

useHead({ title: 'Groups' })
const api = useApi()
const { push } = useToasts()
const list = ref((await api.get<GroupsResponse>('/groups')).groups)
const target = ref<Group | null>(null)
const open = computed({ get: () => !!target.value, set: (v: boolean) => { if (!v) target.value = null } })
const error = ref('')
const busy = ref(false)

const reload = async () => { list.value = (await api.get<GroupsResponse>('/groups')).groups }
const summary = (n: number) => `${n} ${n === 1 ? 'person' : 'people'}`

async function remove() {
  const g = target.value
  if (!g) return
  busy.value = true
  error.value = ''
  try {
    await api.del(`/groups/${g.id}`)
    list.value = list.value.filter(x => x.id !== g.id)
    push('Group deleted')
  }
  catch (e) {
    error.value = (e as Error).message
    await reload()
  }
  finally {
    busy.value = false
    target.value = null
  }
}
</script>

<template>
  <h1>Groups</h1>
  <p class="lead">A group is a named list of people, such as "on-call". Use it to let a channel include or leave out a whole team at once.</p>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <ul v-if="list.length" class="people">
    <li v-for="g in list" :key="g.id" class="person">
      <div class="head">
        <h2>{{ g.id }}</h2>
        <div class="row">
          <NuxtLink class="btn ghost" :to="`/groups/${g.id}`" :aria-label="`Edit ${g.id}`">Edit</NuxtLink>
          <button v-if="!g.managed_by" type="button" class="btn danger" :aria-label="`Delete ${g.id}`" @click="target = g">Delete</button>
        </div>
      </div>
      <p class="meta">{{ summary(g.members.length) }}<template v-if="g.members.length">: {{ g.members.join(', ') }}</template></p>
      <ManagedBadge v-if="g.managed_by" :managed-by="g.managed_by" :endpoint="`/groups/${g.id}`" @taken="reload" />
    </li>
  </ul>
  <p v-else class="empty">There are no groups yet.</p>
  <p><NuxtLink class="btn" to="/groups/new">Make a group</NuxtLink></p>
  <ConfirmDialog v-model:open="open" :title="`Delete ${target?.id}?`" :description="`The group has ${summary(target?.members.length ?? 0)}. Deleting it does not remove them from the hub.`" confirm-label="Yes, delete it" :busy="busy" @confirm="remove">
    <template v-if="target">
      <template v-if="target.used_by.length">
        <p class="warn" role="note"><strong>Channels still use this group.</strong> They keep working, but the group counts as empty, so who may use them changes:</p>
        <ul class="plain uses">
          <li v-for="u in target.used_by" :key="u.id"><NuxtLink :to="`/channels/${u.id}`">{{ u.name }}</NuxtLink>. {{ groupEffect(u.mode) }}</li>
        </ul>
      </template>
      <p v-else>No channel uses this group.</p>
      <p class="hint">Feeds can name a group too. This page cannot list them, and they change the same way.</p>
    </template>
  </ConfirmDialog>
</template>

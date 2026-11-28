<script setup lang="ts">
import type { Channel, ChannelsResponse } from '../../api/contract'

useHead({ title: 'Channels' })
const api = useApi()
const { push } = useToasts()
const list = ref((await api.get<ChannelsResponse>('/channels')).channels)
const target = ref<Channel | null>(null)
const open = computed({ get: () => !!target.value, set: (v: boolean) => { if (!v) target.value = null } })
const error = ref('')
const busy = ref(false)

const reload = async () => { list.value = (await api.get<ChannelsResponse>('/channels')).channels }

async function remove() {
  const c = target.value
  if (!c) return
  busy.value = true
  error.value = ''
  try {
    await api.del(`/channels/${c.id}`)
    list.value = list.value.filter(x => x.id !== c.id)
    push('Channel deleted')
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
  <h1>Channels</h1>
  <p class="lead">A channel is a stream of messages, such as "Billing alerts". It decides how loud its messages may get and who may receive them.</p>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <ul v-if="list.length" class="people">
    <li v-for="c in list" :key="c.id" class="person">
      <div class="head">
        <h2>{{ c.name }}</h2>
        <div class="row">
          <NuxtLink class="btn ghost" :to="`/channels/${c.id}`" :aria-label="`Edit ${c.name}`">Edit</NuxtLink>
          <button v-if="!c.managed_by" type="button" class="btn danger" :aria-label="`Delete ${c.name}`" @click="target = c">Delete</button>
        </div>
      </div>
      <p class="meta">Id <code>{{ c.id }}</code></p>
      <p class="meta">Starts at {{ levelLabel(c.default_level) }}, never above {{ levelLabel(c.max_level) }}</p>
      <p class="meta">Who may use it: {{ audienceText(c.audience) }}</p>
      <ManagedBadge v-if="c.managed_by" :managed-by="c.managed_by" :endpoint="`/channels/${c.id}`" @taken="reload" />
    </li>
  </ul>
  <p v-else class="empty">There are no channels yet.</p>
  <p><NuxtLink class="btn" to="/channels/new">Make a channel</NuxtLink></p>
  <ConfirmDialog v-model:open="open" :title="`Delete ${target?.name}?`" description="Your software can no longer send messages to this channel, and the app stops listing it. Messages already sent stay where they are. You can make a channel with the same id again later." confirm-label="Yes, delete it" :busy="busy" @confirm="remove">
    <p v-if="target" class="meta">Id <code>{{ target.id }}</code>. Who may use it: {{ audienceText(target.audience) }}.</p>
  </ConfirmDialog>
</template>

<script setup lang="ts">
import type { Message } from '../../api/contract'

useHead({ title: 'Message status' })
const route = useRoute()
const api = useApi()
const id = String(route.params.id)
const message = ref<Message>(await api.get<Message>(`/messages/${encodeURIComponent(id)}`))
const busy = ref(false)
// Set by the send page, which knows what was asked. Only a known level is ever printed.
const sent = route.query.sent === '1'
const asked = computed(() => LEVELS.find(l => l.value === route.query.asked)?.label)

async function refresh() {
  busy.value = true
  try {
    message.value = await api.get<Message>(`/messages/${encodeURIComponent(id)}`)
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <h1>{{ sent ? 'Message sent' : 'Message status' }}</h1>
  <p v-if="sent" class="lead">The hub accepted the message for {{ message.person }} on channel <code>{{ message.channel }}</code>.</p>
  <p v-else class="lead">This is where the message is now. Use Refresh to look again.</p>
  <p v-if="sent && asked" class="warn" role="note">You asked for {{ asked }}, but this channel never goes above {{ levelLabel(message.level) }}, so it was sent as {{ levelLabel(message.level) }}.</p>
  <dl class="facts">
    <div><dt>Message</dt><dd><code>{{ message.id }}</code></dd></div>
    <div><dt>Status</dt><dd>{{ message.status }}: {{ statusText(message.status) }}</dd></div>
    <div><dt>Level</dt><dd>{{ levelLabel(message.level) }}. {{ levelHelp(message.level) }}</dd></div>
    <div><dt>Repeats so far</dt><dd>{{ message.attempts }} (only a page repeats)</dd></div>
    <div v-if="message.acked_at"><dt>Acknowledged</dt><dd>{{ formatTime(message.acked_at) }}<template v-if="message.acked_by"> by {{ message.acked_by }}</template></dd></div>
    <div>
      <dt>Devices</dt>
      <dd>
        <ul v-if="message.deliveries.length" class="plain"><li v-for="d in message.deliveries" :key="d.device_id"><code>{{ d.device_id }}</code>: {{ d.status }}<template v-if="d.error"> ({{ d.error }})</template></li></ul>
        <template v-else>None. No device could be reached.</template>
      </dd>
    </div>
  </dl>
  <div class="row">
    <button type="button" class="btn" :disabled="busy" @click="refresh">Refresh</button>
    <NuxtLink class="btn ghost" :to="sent ? { path: '/send', query: { person: message.person } } : '/send'">{{ sent ? 'Send another' : 'Send a test message' }}</NuxtLink>
  </div>
</template>

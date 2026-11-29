<script setup lang="ts">
import type { FeedsResponse } from '../../api/contract'

useHead({ title: 'Feeds' })
const api = useApi()
const feeds = (await api.get<FeedsResponse>('/feeds')).feeds
const changed = (o: { title: string | null; template_id: string | null; audience: unknown } | null) => !!o && (o.title !== null || o.template_id !== null || o.audience !== null)
const link = (f: { id: string; external_user_id: string }) => ({ path: `/feeds/${f.id}`, query: f.external_user_id ? { external_user_id: f.external_user_id } : {} })
</script>

<template>
  <h1>Feeds</h1>
  <p class="lead">A feed is live data, such as the state of your deploys, that the app shows as a widget. Your own software publishes it through the API. Here you can rename a feed, give it another template, or change who sees it.</p>
  <div v-if="feeds.length" class="tablewrap" role="region" aria-label="Feeds" tabindex="0"><table class="feeds">
    <caption class="sr">Feeds</caption>
    <thead><tr><th scope="col">Feed</th><th scope="col">Name in the app</th><th scope="col">Template</th><th scope="col">Who sees it</th><th scope="col">Last updated</th><th scope="col"><span class="sr">Change</span></th></tr></thead>
    <tbody>
      <tr v-for="f in feeds" :key="f.id + '/' + f.external_user_id">
        <td><code>{{ f.id }}</code><template v-if="f.external_user_id"> for {{ f.external_user_id }}</template> <span v-if="changed(f.override)" class="badge">Changed here</span></td>
        <td>{{ f.effective.title || 'Not named' }}</td>
        <td>{{ f.effective.template_id || 'Automatic layout' }}</td>
        <td>{{ audienceText(f.effective.audience) }}</td>
        <td>{{ formatTime(f.updated_at) }}</td>
        <td><NuxtLink class="btn ghost" :to="link(f)" :aria-label="`Change ${f.id}`">Change</NuxtLink></td>
      </tr>
    </tbody>
  </table></div>
  <p v-else class="empty">Your software has not published any feeds yet.</p>
</template>

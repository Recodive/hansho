<script setup lang="ts">
import type { TemplatesResponse } from '../../api/contract'

useHead({ title: 'Templates' })
const api = useApi()
const { data, error } = await useAsyncData('templates', () => api.get<TemplatesResponse>('/templates'))
const usedText = (n: number) => (n ? 'Used by ' + n + (n === 1 ? ' channel or feed' : ' channels or feeds') : 'Nothing uses it yet')
</script>

<template>
  <h1>Templates</h1>
  <p class="lead">A template decides how a message looks in the app: which text, symbols and bars it shows, and where. A channel can use a template for all its messages. Without one, a message is a plain notification.</p>
  <p v-if="error" class="error" role="alert">{{ error.message }}</p>
  <ul v-else-if="data?.templates.length" class="people">
    <li v-for="t in data.templates" :key="t.id" class="person">
      <div class="head">
        <h2>{{ t.id }}</h2>
        <NuxtLink class="btn ghost" :to="'/templates/' + t.id" :aria-label="'Open ' + t.id">Open</NuxtLink>
      </div>
      <p class="meta">
        Version {{ t.version }}<template v-if="t.nodes">, {{ t.nodes }} {{ t.nodes === 1 ? 'part' : 'parts' }}</template>
        <span v-if="t.managed_by" class="badge">Managed by {{ t.managed_by === 'terraform' ? 'Terraform' : t.managed_by }}</span>
      </p>
      <p class="meta">{{ usedText(t.used_by.length) }}</p>
    </li>
  </ul>
  <p v-else-if="data" class="empty">There are no templates yet.</p>
  <p><NuxtLink class="btn" to="/templates/new">Make a template</NuxtLink></p>
</template>

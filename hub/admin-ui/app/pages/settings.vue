<script setup lang="ts">
import type { SettingsResponse } from '../api/contract'

useHead({ title: 'Settings' })
const LOGO = '/_hub/logo.png' // the hub's own route; a variable keeps the bundler from resolving it
const data = await useApi().get<SettingsResponse>('/settings')
</script>

<template>
  <h1>Settings</h1>
  <p class="lead">This is what the hub is using right now. These are set where the hub is deployed (environment variables or Helm values). Ask whoever manages the hub to change them.</p>
  <dl class="facts settings">
    <div v-for="s in data.settings" :key="s.name">
      <dt>{{ s.name }}</dt>
      <dd>
        {{ s.value }}
        <template v-if="data.logo && s.env.includes('HUB_LOGO_FILE')"><br><img class="logo" :src="LOGO" alt="The hub's logo" width="64" height="64"></template>
      </dd>
      <dd v-if="s.note" class="hint">{{ s.note }}</dd>
      <dd v-if="s.env.length" class="hint">Changed with <template v-for="(e, i) in s.env" :key="e"><template v-if="i"> or </template><code>{{ e }}</code></template></dd>
    </div>
  </dl>
</template>

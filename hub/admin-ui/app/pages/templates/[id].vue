<script setup lang="ts">
import type { Template, TemplateSaved } from '../../api/contract'
import { ApiError } from '../../composables/useApi'
import TemplateEditor from './-TemplateEditor.vue'

const route = useRoute()
const api = useApi()
const { push } = useToasts()
const id = computed(() => String(route.params.id))
useHead({ title: computed(() => 'Template ' + id.value) })
const { data: t, error, refresh } = await useAsyncData(() => 'template-' + id.value, () => api.get<Template>('/templates/' + encodeURIComponent(id.value)))

const notFound = computed(() => { const e = error.value as { status?: number; statusCode?: number } | undefined; return (e?.status ?? e?.statusCode) === 404 })
const confirmOpen = ref(false)
const busy = ref(false)
const refused = ref('')
const linkOf = (u: Template['used_by'][number]) => (u.kind === 'channel' ? '/channels/' + u.id : { path: '/feeds/' + u.id, query: u.external_user_id ? { external_user_id: u.external_user_id } : {} })

function saved(r: TemplateSaved) {
  t.value = r
}

async function remove() {
  busy.value = true
  refused.value = ''
  try {
    await api.del('/templates/' + encodeURIComponent(id.value))
    push('Template deleted')
    await navigateTo('/templates')
  }
  catch (e) {
    if (!(e instanceof ApiError) || e.status === 401) return
    confirmOpen.value = false
    refused.value = e.message
    await refresh()
    if (e.used_by && t.value) t.value = { ...t.value, used_by: e.used_by }
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <template v-if="t">
    <h1>Template {{ t.id }}</h1>
    <p class="lead">Edit the template, see how it looks, and save it as the next version.</p>
    <p v-if="refused" class="error" role="alert">{{ refused }}</p>
    <TemplateEditor :key="t.id + ':' + t.managed_by" :template="t" @saved="saved" @reload="refresh" />

    <section aria-labelledby="uses-h">
      <h2 id="uses-h">Where it is used</h2>
      <ul v-if="t.used_by.length" class="uses">
        <li v-for="u in t.used_by" :key="u.kind + u.id + (u.kind === 'feed' ? u.external_user_id : '')">
          <NuxtLink :to="linkOf(u)">{{ u.name }}</NuxtLink> (<code>{{ u.id }}</code>, {{ u.kind }})
        </li>
      </ul>
      <p v-else class="hint">Nothing uses this template yet.</p>
    </section>

    <section aria-labelledby="delete-h">
      <h2 id="delete-h">Delete</h2>
      <p v-if="t.used_by.length" class="hint">A template cannot be deleted while a channel or feed uses it, because it would be left pointing at nothing. Change those to another template, or to none, then come back here.</p>
      <p v-else-if="t.managed_by" class="hint">Terraform owns this template. Take it over above to delete it here.</p>
      <template v-else>
        <p class="hint">The template is removed from the hub and the apps stop receiving it. Messages already sent stay as they are. You can make a template with the same id again later.</p>
        <p><button type="button" class="btn danger" @click="confirmOpen = true">Delete {{ t.id }}</button></p>
      </template>
      <ConfirmDialog v-model:open="confirmOpen" :title="'Delete ' + t.id + '?'" confirm-label="Yes, delete it" :busy="busy" @confirm="remove" />
    </section>
  </template>
  <template v-else-if="error">
    <h1>Template not found</h1>
    <p class="error" role="alert">{{ notFound ? 'The hub has no template ' + id + '.' : error.message }}</p>
    <p><NuxtLink class="btn ghost" to="/templates">Back to templates</NuxtLink></p>
  </template>
</template>

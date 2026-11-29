<script setup lang="ts">
// The template editor of new.vue and [id].vue: the JSON, the sample data, a live check and a preview on a phone.
// The preview draws only a body that passed check(); an invalid one keeps the last valid render, dimmed.
import type { Template, TemplateSaved } from '../../api/contract'
import { ApiError, onSignedOut } from '../../composables/useApi'
import { bind, check } from '../../template/template.ts'
import type { BoundNode, BoundTemplate } from '../../template/template.ts'
import { examples } from '../../template/examples.ts'
import { aiPrompt } from '../../template/aiPrompt.ts'
import TplPhone from '../../template/TplPhone.vue'
import TplSurface from '../../template/TplSurface.vue'
import { bodyOf, clearDraft, loadDraft, saveDraft } from './-editor.ts'

const props = defineProps<{ template?: Template }>()
const emit = defineEmits<{ saved: [t: TemplateSaved]; reload: [] }>()
const api = useApi()
const route = useRoute()
const { push } = useToasts()

const pretty = (t: string) => { try { return JSON.stringify(JSON.parse(t), null, 2) } catch { return t } }
const first = examples[0]!
const startText = props.template ? JSON.stringify(props.template.body, null, 2) : pretty(first.template)
const startData = props.template ? '{}' : (first.liveData ? first.liveData(Math.floor(Date.now() / 1000)) : first.data)
const draft = loadDraft(route.path)
const restored = ref(!!draft)
const id = ref(props.template?.id ?? draft?.id ?? '')
const text = ref(draft?.text ?? startText)
const data = ref(draft?.data ?? startData)
const baseVersion = ref(draft?.base_version ?? props.template?.version ?? 0)
const starter = ref(first.id)
const tab = ref('template')
const surface = ref<'notification' | 'activity' | 'widget'>('notification')
const scheme = ref<'light' | 'dark'>('dark')
const busy = ref(false)
const formError = ref('')
const fieldErrors = ref<Record<string, string>>({})
const conflict = ref<number | null>(null)

const off = onSignedOut(() => saveDraft(route.path, { id: id.value, text: text.value, data: data.value, base_version: baseVersion.value }))
const now = ref<number | null>(null)
let tick: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  now.value = Date.now()
  tick = setInterval(() => { now.value = Date.now() }, 1000)
})
onBeforeUnmount(() => { off(); clearInterval(tick) })

const EMPTY = 'Write or paste the template first.'
const empty = computed(() => !text.value.trim())
const checked = computed(() => check(text.value))
const sample = computed<{ ok: true, value: unknown } | { ok: false }>(() => {
  try { return { ok: true, value: JSON.parse(data.value.trim() || '{}') } }
  catch { return { ok: false } }
})
const fresh = computed<BoundTemplate | null>(() => (!checked.value.error && sample.value.ok ? bind(checked.value.parsed, sample.value.value) : null))
const lastValid = shallowRef<BoundTemplate | null>(null)
watch(fresh, (b) => { if (b) lastValid.value = b }, { immediate: true })
const shown = computed(() => fresh.value ?? lastValid.value)
const problem = computed(() => empty.value ? EMPTY : checked.value.error && (checked.value.error.path ? checked.value.error.path + ': ' : '') + checked.value.error.msg)
const prompt = computed(() => aiPrompt({ template: text.value, data: data.value, error: problem.value || undefined, example: first }))

const about = computed(() => examples.find(x => x.id === starter.value)?.about ?? '')
// A card with nothing visible in it: every stack in it is empty and it has no text, icon, image or other leaf.
const hollow = (n: BoundNode): boolean => n.t === 'spacer' || (n.t === 'text' && !n.text.trim()) || ((n.t === 'vstack' || n.t === 'hstack') && n.children.every(hollow))
const blank = computed(() => !!shown.value && hollow(shown.value.root))

function useStarter() {
  const e = examples.find(x => x.id === starter.value)
  if (!e) return
  text.value = pretty(e.template)
  data.value = e.liveData ? e.liveData(Math.floor(Date.now() / 1000)) : e.data
  restored.value = false
}

function discard() {
  clearDraft(route.path)
  text.value = startText
  data.value = startData
  id.value = props.template?.id ?? ''
  baseVersion.value = props.template?.version ?? 0
  restored.value = false
}

async function save(over?: number) {
  formError.value = ''
  fieldErrors.value = {}
  if (empty.value) { formError.value = EMPTY; return }
  let body: Record<string, unknown>
  try { body = bodyOf(text.value) }
  catch (e) {
    formError.value = e instanceof SyntaxError ? 'The template is not valid JSON.' : (e as Error).message
    return
  }
  busy.value = true
  try {
    if (props.template) {
      const r = await api.put<TemplateSaved>('/templates/' + props.template.id, { base_version: over ?? baseVersion.value, body })
      baseVersion.value = r.version
      conflict.value = null
      clearDraft(route.path)
      restored.value = false
      push(r.changed ? 'Saved as version ' + r.version : 'Nothing to save', r.changed ? undefined : 'It is the same as the saved template.')
      emit('saved', r)
    }
    else {
      const r = await api.post<Template>('/templates', { id: id.value.trim(), body })
      clearDraft(route.path)
      push('Template saved')
      await navigateTo('/templates/' + r.id)
    }
  }
  catch (e) {
    if (!(e instanceof ApiError) || e.status === 401) return
    if (e.error === 'version_conflict') { conflict.value = e.version ?? null; return }
    fieldErrors.value = e.fields ?? {}
    formError.value = e.error === 'invalid_template' ? 'The template was not saved. First problem: ' + (Object.values(e.fields ?? {})[0] ?? e.message) : e.message
    if (e.error === 'managed') emit('reload')
  }
  finally {
    busy.value = false
  }
}

async function loadTheirs() {
  try {
    const t = await api.get<Template>('/templates/' + props.template!.id)
    text.value = JSON.stringify(t.body, null, 2)
    baseVersion.value = t.version
    conflict.value = null
    push('Loaded their version')
  }
  catch (e) {
    if (e instanceof ApiError && e.status !== 401) formError.value = e.message
  }
}
</script>

<template>
  <ManagedBadge :managed-by="template?.managed_by ?? ''" :endpoint="template ? '/templates/' + template.id : ''" @taken="emit('reload')">
    <form class="stack wide" @submit.prevent="save()">
      <button class="sr" tabindex="-1">Save template</button>
      <p v-if="restored" class="warn" role="status">
        Your unsaved changes were restored. <button type="button" class="btn ghost" @click="discard">Discard them</button>
      </p>
      <p v-if="formError" class="error" role="alert">{{ formError }}</p>
      <div v-if="conflict !== null" class="warn" role="alert">
        <p>Someone saved this template while you were editing it. It is now at version {{ conflict }}.</p>
        <div class="row">
          <button type="button" class="btn ghost" @click="loadTheirs">Load their version</button>
          <button type="button" class="btn danger" :disabled="busy" @click="save(conflict!)">Save mine over it</button>
        </div>
      </div>

      <FormField v-if="!template" id="id" label="Id" hint="A short word your software and channels use to name this template, such as deploys. Letters, numbers, dashes and underscores. You cannot change it later." :error="fieldErrors.id">
        <template #default="a"><input v-bind="a" v-model="id" name="id" type="text" maxlength="64" required autocomplete="off" spellcheck="false"></template>
      </FormField>
      <div v-else class="field"><span class="label">Id</span><p class="hint">This template's id is <code>{{ template.id }}</code>. It cannot be changed. It is at version {{ baseVersion }}; saving a change makes the next version by itself.</p></div>

      <div class="field">
        <label for="starter">Start from an example</label>
        <p id="starter-hint" class="hint">Choosing one replaces the template and the sample data.</p>
        <select id="starter" v-model="starter" aria-describedby="starter-hint">
          <option v-for="e in examples" :key="e.id" :value="e.id">{{ e.label }}</option>
        </select>
        <p class="hint">{{ about }}</p>
        <div><button type="button" class="btn ghost" @click="useStarter">Use this example</button></div>
      </div>

      <TabsRoot v-model="tab">
        <TabsList class="tabs-list" aria-label="Editor">
          <TabsTrigger class="tab" value="template">Template</TabsTrigger>
          <TabsTrigger class="tab" value="data">Sample data</TabsTrigger>
        </TabsList>
        <TabsContent value="template">
          <div class="field">
            <label for="body">The template</label>
            <p id="body-hint" class="hint">The JSON of the template. It is not saved until you press Save.</p>
            <textarea id="body" v-model="text" class="code" rows="22" spellcheck="false" autocomplete="off" aria-describedby="body-hint body-status" :aria-invalid="checked.error || empty ? 'true' : undefined" />
          </div>
        </TabsContent>
        <TabsContent value="data">
          <div class="field">
            <label for="sample">Sample data</label>
            <p id="sample-hint" class="hint">The data of a message, as JSON. The preview fills the template's placeholders from it. It is never saved.</p>
            <p v-if="!sample.ok" class="field-error">The sample data is not valid JSON.</p>
            <textarea id="sample" v-model="data" class="code" rows="22" spellcheck="false" autocomplete="off" aria-describedby="sample-hint" :aria-invalid="sample.ok ? undefined : 'true'" />
          </div>
        </TabsContent>
      </TabsRoot>
      <p id="body-status" role="status" :class="checked.error || empty ? 'field-error' : 'ok'">
        <template v-if="checked.error || empty">The template is not valid. First problem: <code>{{ problem }}</code></template>
        <template v-else>This template is valid ({{ checked.nodes }} {{ checked.nodes === 1 ? 'part' : 'parts' }}). It is not saved yet.</template>
      </p>

      <div class="row">
        <button class="btn" :disabled="busy">Save template</button>
        <NuxtLink class="btn ghost" to="/templates">Cancel</NuxtLink>
      </div>
    </form>
  </ManagedBadge>

  <section aria-labelledby="preview-h">
    <h2 id="preview-h">Preview</h2>
    <p class="hint">How the template looks in the app, drawn here from the sample data. Images are shown as a placeholder; nothing is fetched.</p>
    <div class="row">
      <div class="field">
        <label for="surface">Where</label>
        <select id="surface" v-model="surface">
          <option value="notification">Notification</option>
          <option value="activity">Live Activity</option>
          <option value="widget">Widget</option>
        </select>
      </div>
      <div class="field">
        <label for="scheme">Appearance</label>
        <select id="scheme" v-model="scheme">
          <option value="dark">Dark</option>
          <option value="light">Light</option>
        </select>
      </div>
    </div>
    <p v-if="!fresh && shown" role="status" class="hint">Showing the last valid version</p>
    <p v-if="blank" role="status" class="warn">Nothing shows with this sample data. Check the <strong>Sample data</strong> tab: the template's placeholders need values there.</p>
    <div v-if="shown" class="preview" :class="{ dim: !fresh }">
      <TplPhone :scheme="scheme" :surface="surface" whole>
        <TplSurface :bound="shown" :scheme="scheme" :surface="surface" :now="now" :clock="false" />
      </TplPhone>
    </div>
    <p v-else class="empty">There is nothing to show yet. Fix the template and the preview appears.</p>
  </section>

  <section aria-labelledby="ai-h">
    <h2 id="ai-h">Ask an AI to write it</h2>
    <p class="hint">Copy this text into an AI assistant such as Claude or ChatGPT. It explains the rules of templates and includes the template above and the problem found in it. Finish the last line to say what you want, then paste the answer into the box above.</p>
    <div class="field">
      <label for="ai-prompt">Prompt to copy</label>
      <textarea id="ai-prompt" rows="12" readonly spellcheck="false" autocomplete="off" :value="prompt" @focus="($event.target as HTMLTextAreaElement).select()" />
      <div><CopyButton :text="prompt" what="prompt" /></div>
    </div>
  </section>

  <ApiCall v-if="template" :path="'/api/v1/templates/' + template.id" :body="{ version: template.version + 1, body: template.body }" />
  <p v-if="template" class="hint">The hub only accepts a version higher than the one it has stored (now {{ template.version }}), so this call uses the next one.</p>
</template>

<style scoped>
.preview { overflow: hidden; padding-bottom: 8px }
.preview.dim { opacity: .45 }
</style>

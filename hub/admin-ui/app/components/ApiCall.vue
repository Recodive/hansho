<script setup lang="ts">
// "Copy as API call": the curl command and the JSON body of the stored object (built from what the hub returned, never from form state).
const props = defineProps<{ path: string; body: unknown }>()
const call = computed(() => curlPut(props.path, props.body))
</script>

<template>
  <section aria-labelledby="apicall-h">
    <h2 id="apicall-h">Copy as API call</h2>
    <p class="hint">The same thing as an API call, for your scripts or Terraform. Put an API key into <code>KEY</code> first, for example <code>export KEY=...</code>. You can make a key on the API keys page.</p>
    <div class="field">
      <label for="apicall-curl">curl command</label>
      <textarea id="apicall-curl" rows="10" readonly spellcheck="false" autocomplete="off" :value="call.curl" @focus="($event.target as HTMLTextAreaElement).select()" />
      <div><CopyButton :text="call.curl" what="curl command" /></div>
    </div>
    <div class="field">
      <label for="apicall-body">JSON body only</label>
      <textarea id="apicall-body" rows="8" readonly spellcheck="false" autocomplete="off" :value="call.body" @focus="($event.target as HTMLTextAreaElement).select()" />
      <div><CopyButton :text="call.body" what="JSON" /></div>
    </div>
  </section>
</template>

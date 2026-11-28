<script setup lang="ts">
// Copies text. The button says what it does and, for a moment after, that it did; screen readers hear a toast.
const props = defineProps<{ text: string; what?: string }>()
const { push } = useToasts()
const copied = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined

async function copy() {
  try {
    await navigator.clipboard.writeText(props.text)
    copied.value = true
    clearTimeout(timer)
    timer = setTimeout(() => { copied.value = false }, 1800)
    push(props.what ? `Copied the ${props.what}` : 'Copied to the clipboard')
  }
  catch {
    push('Could not copy', 'Your browser blocked the clipboard. Select the text and copy it by hand.', 'error')
  }
}
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <button type="button" class="copy-btn" :data-copied="copied || undefined" :aria-label="what ? `Copy the ${what}` : 'Copy'" @click="copy">
    <svg v-if="!copied" viewBox="0 0 20 20" aria-hidden="true"><rect x="6.5" y="6.5" width="10" height="11" fill="none" stroke="currentColor" stroke-width="1.8" /><path d="M3.5 13.5v-10h9" fill="none" stroke="currentColor" stroke-width="1.8" /></svg>
    <svg v-else viewBox="0 0 20 20" aria-hidden="true"><path d="M4 10.5l4 4 8-9" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="square" /></svg>
    <span aria-hidden="true">{{ copied ? 'Copied' : 'Copy' }}</span>
  </button>
</template>

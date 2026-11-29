<script setup lang="ts">
// A label, an optional hint, the control (in the slot) and the error the server gave for it.
// The slot receives what the control needs: its id, aria-describedby and aria-invalid.
const props = defineProps<{ id: string; label: string; hint?: string; error?: string }>()
const describedby = computed(() => [props.hint && `${props.id}-hint`, props.error && `${props.id}-err`].filter(Boolean).join(' ') || undefined)
</script>

<template>
  <div class="field">
    <label :for="id">{{ label }}</label>
    <p v-if="hint" :id="`${id}-hint`" class="hint">{{ hint }}</p>
    <p v-if="error" :id="`${id}-err`" class="field-error">{{ error }}</p>
    <slot v-bind="{ id, 'aria-describedby': describedby, 'aria-invalid': error ? 'true' : undefined }" />
  </div>
</template>

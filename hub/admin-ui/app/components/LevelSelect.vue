<script setup lang="ts">
// A native <select> of the five levels, with the chosen level explained below it. "usual" adds a first choice with an empty value.
const props = defineProps<{ id: string; usual?: string; describedby?: string; invalid?: boolean }>()
const model = defineModel<string>({ default: '' })
const help = computed(() => levelHelp(model.value))
const described = computed(() => [props.describedby, `${props.id}-help`].filter(Boolean).join(' '))
</script>

<template>
  <select :id="id" v-model="model" :aria-describedby="described" :aria-invalid="invalid ? 'true' : undefined">
    <option v-if="usual" value="">{{ usual }}</option>
    <option v-for="l in LEVELS" :key="l.value" :value="l.value">{{ l.label }}</option>
  </select>
  <p :id="`${id}-help`" class="hint">{{ help }}</p>
</template>

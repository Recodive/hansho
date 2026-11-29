<script setup lang="ts">
// A confirm before something that cannot be undone. Reka Dialog; the body goes in the slot.
defineProps<{ title: string; description?: string; confirmLabel: string; busy?: boolean }>()
const open = defineModel<boolean>('open', { default: false })
defineEmits<{ confirm: [] }>()
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="overlay" />
      <DialogContent class="dialog">
        <DialogTitle as="h2">{{ title }}</DialogTitle>
        <DialogDescription v-if="description">{{ description }}</DialogDescription>
        <slot />
        <div class="row">
          <button type="button" class="btn danger" :disabled="busy" @click="$emit('confirm')">{{ confirmLabel }}</button>
          <DialogClose as-child><button type="button" class="btn ghost">Cancel</button></DialogClose>
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

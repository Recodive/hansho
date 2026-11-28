<script setup lang="ts">
// Marks an object that Terraform owns (4). The page puts its form in the slot: while the object is marked, the slot sits in a
// disabled fieldset (aria-readonly), so the form is read-only. "Take over in the admin" asks first, then POSTs
// <endpoint>/take-over and tells the page, which reloads the object.
const props = defineProps<{ managedBy: string; endpoint: string }>()
const emit = defineEmits<{ taken: [] }>()
const api = useApi()
const { push } = useToasts()
const open = ref(false)
const busy = ref(false)
const slots = useSlots()
const who = computed(() => (props.managedBy === 'terraform' ? 'Terraform' : props.managedBy))

async function takeOver() {
  busy.value = true
  try {
    await api.post(`${props.endpoint}/take-over`)
    open.value = false
    push('Taken over')
    emit('taken')
  }
  catch (e) {
    push('Could not take over', (e as Error).message, 'error')
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <div>
  <div v-if="managedBy" class="warn" role="note">
    <p><span class="badge">Managed by {{ who }}</span></p>
    <p>{{ who }} owns this. Change it in your {{ who }} code; changes here would be undone by the next apply.</p>
    <AlertDialogRoot v-model:open="open">
      <AlertDialogTrigger as-child><button type="button" class="btn ghost">Take over in the admin</button></AlertDialogTrigger>
      <AlertDialogPortal>
        <AlertDialogOverlay class="overlay" />
        <AlertDialogContent class="dialog">
          <AlertDialogTitle as="h2">Take over in the admin?</AlertDialogTitle>
          <AlertDialogDescription>
            Terraform only writes an object when it finds a difference. Until then this stays unmarked and editable here. The next apply that finds a difference overwrites what you changed here and marks it again, unless you remove it from your Terraform state (<code>terraform state rm</code> or a <code>removed</code> block).
          </AlertDialogDescription>
          <div class="row">
            <button type="button" class="btn danger" :disabled="busy" @click="takeOver">Take over</button>
            <AlertDialogCancel as-child><button type="button" class="btn ghost">Cancel</button></AlertDialogCancel>
          </div>
        </AlertDialogContent>
      </AlertDialogPortal>
    </AlertDialogRoot>
  </div>
  <p v-else class="warn" role="note"><strong>Note.</strong> If you manage this hub with Terraform or scripts, the next apply that finds a difference overwrites changes made here.</p>
  <fieldset v-if="slots.default" class="managed" :disabled="!!managedBy" :aria-readonly="managedBy ? 'true' : undefined"><slot /></fieldset>
  </div>
</template>

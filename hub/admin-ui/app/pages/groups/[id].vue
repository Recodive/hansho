<script setup lang="ts">
import GroupForm from './-GroupForm.vue'
const id = String(useRoute().params.id)
</script>

<template>
  <GroupForm :id="id" />
</template>

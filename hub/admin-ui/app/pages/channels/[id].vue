<script setup lang="ts">
import ChannelForm from './-ChannelForm.vue'
const id = String(useRoute().params.id)
</script>

<template>
  <ChannelForm :id="id" />
</template>

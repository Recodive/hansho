<script setup lang="ts">
// The pair code. The hub draws it (rsc.io/qr) and sends one SVG path, so there is no QR library and no v-html.
defineProps<{ size: number; path: string; label?: string }>()
</script>

<template>
  <div class="qrbox">
    <svg class="qr" :viewBox="`0 0 ${size} ${size}`" role="img" :aria-label="label || 'QR code'" shape-rendering="crispEdges"><path :d="path" /></svg>
  </div>
</template>

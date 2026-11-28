<!-- SPDX-License-Identifier: MIT -->
<script setup lang="ts">
// The small mark (DESIGN.md: BellMark): the hansho with the four strike dots of a page cut out. Single colour.
import { useId } from 'vue'

const id = `mark-hole-${useId()}`
</script>

<template>
  <svg viewBox="0 0 1024 1024" aria-hidden="true" focusable="false">
    <mask :id="id"><rect width="1024" height="1024" fill="white" /><circle cx="335.0" cy="476.2" r="38.8" fill="black" /><circle cx="453.0" cy="476.2" r="38.8" fill="black" /><circle cx="571.0" cy="476.2" r="38.8" fill="black" /><circle cx="689.0" cy="476.2" r="38.8" fill="black" /><path d="M481.3 106.7 a30.7 30.7 0 0 1 61.4 0 v21.5 h-61.4 Z" fill="black" /></mask>
    <g fill="currentColor" :mask="`url(#${id})`"><path d="M435.3 106.7 a76.7 76.7 0 0 1 153.4 0 V185.3 H435.3 Z" /><path d="M228.8 348.1 C228.8 193.9 370.4 155.3 512.0 155.3 C653.6 155.3 795.2 193.9 795.2 348.1 C801.1 560.2 839.5 762.6 866.0 832.0 H158.0 C184.6 762.6 222.9 560.2 228.8 348.1 Z" /><path d="M158.0 859.0 H866.0 Q880.8 936.2 871.9 994.0 H152.1 Q143.2 936.2 158.0 859.0 Z" /></g>
  </svg>
</template>

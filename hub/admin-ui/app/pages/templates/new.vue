<script setup lang="ts">
import TemplateEditor from './-TemplateEditor.vue'

useHead({ title: 'New template' })
</script>

<template>
  <h1>New template</h1>
  <p class="lead">A template is written as JSON, a text format for structured data. Start from an example, or ask an AI to write it for you using the prompt further down. The preview updates as you type, and the hub checks the template again when you save.</p>
  <TemplateEditor />
</template>

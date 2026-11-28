<script setup lang="ts">
// 404 and unexpected errors. Also keeps Nuxt's default error page, and its CSS, out of the build.
import type { NuxtError } from '#app'

const props = defineProps<{ error: NuxtError }>()
const notFound = computed(() => props.error.statusCode === 404)
useHead({ title: computed(() => (notFound.value ? 'Not found' : 'Something went wrong')) })
</script>

<template>
  <a class="skip" href="#main">Skip to the content</a>
  <AppNav />
  <main id="main" tabindex="-1">
    <h1>{{ notFound ? 'Page not found' : 'Something went wrong' }}</h1>
    <p class="lead">{{ notFound ? 'There is nothing at this address.' : 'The admin could not show this page. Try again, or go back to the start.' }}</p>
    <p><button type="button" class="btn" @click="clearError({ redirect: '/' })">Back to the start</button></p>
  </main>
</template>

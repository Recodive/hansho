<script setup lang="ts">
// The shell: skip link, nav, the page, the toaster. The page title follows the route.
const { toasts, remove } = useToasts()
</script>

<template>
  <NuxtRouteAnnouncer />
  <a class="skip" href="#main">Skip to the content</a>
  <AppNav />
  <main id="main" tabindex="-1">
    <NuxtPage />
  </main>
  <footer>
    <div class="foot">
      <span>Admin pages of this Hansho hub. Only people who know the password can open them.</span>
      <a href="/">Hub status page</a>
    </div>
  </footer>
  <ToastProvider :duration="2800" swipe-direction="right" label="Notification">
    <!-- A plain toast is for screen readers only (its control already shows the result); an error is shown. -->
    <ToastRoot v-for="t in toasts" :key="t.id" class="toast" :class="{ 'sr-only': !t.kind }" @update:open="(open: boolean) => { if (!open) remove(t.id) }">
      <svg v-if="t.kind" class="toast-mark" viewBox="0 0 20 20" aria-hidden="true"><path d="M10 2.5v10" fill="none" stroke="currentColor" stroke-width="2.6" /><path d="M8.7 15.5h2.6v2.6H8.7z" fill="currentColor" /></svg>
      <div>
        <ToastTitle class="toast-title">{{ t.title }}</ToastTitle>
        <ToastDescription v-if="t.description" class="toast-desc">{{ t.description }}</ToastDescription>
      </div>
    </ToastRoot>
    <ToastViewport class="toast-viewport" />
  </ToastProvider>
</template>

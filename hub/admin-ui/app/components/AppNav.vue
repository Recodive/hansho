<script setup lang="ts">
// The page head: brand, sign out, and the section links.
const session = useSession()
const api = useApi()
const NAV = [
  ['Home', '/'], ['Pair a person', '/pair'], ['People', '/people'], ['Channels', '/channels'], ['Groups', '/groups'],
  ['Templates', '/templates'], ['Sounds', '/sounds'], ['Feeds', '/feeds'], ['Send a test message', '/send'], ['API keys', '/keys'], ['Settings', '/settings'],
] as const
const route = useRoute()
const active = (href: string) => (href === '/' ? route.path === '/' : route.path === href || route.path.startsWith(href + '/'))

async function signOut() {
  try { await api.post('/logout') }
  finally {
    session.value = null
    await navigateTo('/login')
  }
}
</script>

<template>
  <header>
    <div class="bar">
      <NuxtLink class="brand" to="/">
        <svg class="mark" viewBox="0 0 1024 1024" aria-hidden="true" focusable="false"><mask id="m"><rect width="1024" height="1024" fill="white" /><circle cx="335" cy="476.2" r="38.8" fill="black" /><circle cx="453" cy="476.2" r="38.8" fill="black" /><circle cx="571" cy="476.2" r="38.8" fill="black" /><circle cx="689" cy="476.2" r="38.8" fill="black" /><path d="M481.3 106.7 a30.7 30.7 0 0 1 61.4 0 v21.5 h-61.4 Z" fill="black" /></mask><g fill="currentColor" mask="url(#m)"><path d="M435.3 106.7 a76.7 76.7 0 0 1 153.4 0 V185.3 H435.3 Z" /><path d="M228.8 348.1 C228.8 193.9 370.4 155.3 512 155.3 C653.6 155.3 795.2 193.9 795.2 348.1 C801.1 560.2 839.5 762.6 866 832 H158 C184.6 762.6 222.9 560.2 228.8 348.1 Z" /><path d="M158 859 H866 Q880.8 936.2 871.9 994 H152.1 Q143.2 936.2 158 859 Z" /></g></svg>
        <span>{{ session?.hub || 'Hub admin' }}</span>
      </NuxtLink>
      <button v-if="session" type="button" class="btn ghost" @click="signOut">Sign out</button>
    </div>
    <nav v-if="session" aria-label="Admin">
      <ul>
        <li v-for="[label, href] in NAV" :key="href">
          <NuxtLink :to="href" :aria-current="active(href) ? 'page' : undefined">{{ label }}</NuxtLink>
        </li>
      </ul>
    </nav>
  </header>
</template>

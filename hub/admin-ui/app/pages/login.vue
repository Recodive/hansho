<script setup lang="ts">
import type { Session } from '../api/contract'
import { ApiError } from '../composables/useApi'

useHead({ title: 'Sign in' })
const route = useRoute()
const session = useSession()
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    // $fetch (through globalThis, so tests can replace it), not useApi: a 401 here is a wrong password, not an expired session.
    await globalThis.$fetch<Session>('/admin/api/login', { method: 'POST', body: { password: password.value } })
    password.value = ''
    if (!await loadSession()) throw new ApiError(0, { message: 'Signed in, but the session was not kept. Check that your browser accepts cookies.' })
    await navigateTo(safeNext(route.query.next))
  }
  catch (e) {
    const err = e as { status?: number; data?: { message?: string }; message?: string }
    error.value = e instanceof ApiError ? e.message : err.data?.message || (err.status ? 'Something went wrong. Try again.' : 'Could not reach the hub. Check your connection and try again.')
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <h1>Sign in</h1>
  <p class="lead">Enter the admin password to look after who receives messages from {{ session?.hub || 'this hub' }}.</p>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <form class="stack" @submit.prevent="submit">
    <div class="field">
      <label for="password">Password</label>
      <input id="password" v-model="password" name="password" type="password" autocomplete="current-password" required autofocus>
    </div>
    <div><button class="btn" :disabled="busy">Sign in</button></div>
  </form>
</template>

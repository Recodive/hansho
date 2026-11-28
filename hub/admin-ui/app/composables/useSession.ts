import type { Session } from '../api/contract'

// What the app knows about the signed-in admin, kept in useState. null means signed out (or not loaded yet).
export interface AppSession { hub: string; csrf: string; expiresAt: string }

export function useSession() {
  return useState<AppSession | null>('admin-session', () => null)
}

// GET /admin/api/session. It uses $fetch directly, not useApi, so a 401 here never loops back into a redirect.
export async function loadSession(): Promise<AppSession | null> {
  const state = useSession()
  try {
    const s = await globalThis.$fetch<Session>('/admin/api/session', { headers: { accept: 'application/json' } })
    state.value = { hub: s.hub.display_name, csrf: s.csrf, expiresAt: s.expires_at }
  }
  catch {
    state.value = null
  }
  return state.value
}

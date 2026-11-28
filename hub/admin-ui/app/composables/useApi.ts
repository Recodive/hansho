import type { ApiErrorBody, ErrorCode } from '../api/contract'

// An error answer of the admin API (section 2.1). Extra keys of the body (used_by, version, managed_by, retry_after) are kept.
export class ApiError extends Error implements Partial<ApiErrorBody> {
  status: number
  error: ErrorCode
  fields?: Record<string, string>
  used_by?: ApiErrorBody['used_by']
  version?: number
  managed_by?: string
  revoked_at?: string
  retry_after?: number
  constructor(status: number, body: Partial<ApiErrorBody>) {
    super(body.message || 'Something went wrong. Try again.')
    this.name = 'ApiError'
    this.status = status
    this.error = body.error ?? 'internal'
    Object.assign(this, { fields: body.fields, used_by: body.used_by, version: body.version, managed_by: body.managed_by, revoked_at: body.revoked_at, retry_after: body.retry_after })
  }
}

// Callbacks that run just before a 401 sends the user to /login: the template editor stores its draft there (2.2).
const signedOutHooks = new Set<() => void>()
export function onSignedOut(fn: () => void): () => void {
  signedOutHooks.add(fn)
  return () => signedOutHooks.delete(fn)
}

const BASE = '/admin/api'

export function useApi() {
  const session = useSession()
  const route = useRoute()

  async function once<T>(method: string, path: string, body?: unknown, query?: Record<string, string>): Promise<T> {
    const headers: Record<string, string> = { accept: 'application/json' }
    if (method !== 'GET' && session.value) headers['X-CSRF-Token'] = session.value.csrf
    try {
      return await globalThis.$fetch<T>(BASE + path, { method, headers, body: body as BodyInit | Record<string, unknown> | undefined, query } as never)
    }
    catch (e) {
      const err = e as { status?: number; statusCode?: number; data?: Partial<ApiErrorBody> }
      const status = err.status ?? err.statusCode ?? 0
      if (!status) throw new ApiError(0, { error: 'internal', message: 'Could not reach the hub. Check your connection and try again.' })
      throw new ApiError(status, err.data && typeof err.data === 'object' ? err.data : {})
    }
  }

  async function request<T>(method: string, path: string, body?: unknown, query?: Record<string, string>): Promise<T> {
    try {
      return await once<T>(method, path, body, query)
    }
    catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (e.status === 403 && e.error === 'bad_csrf' && method !== 'GET' && await loadSession()) return await once<T>(method, path, body, query)
      if (e.status === 401) {
        for (const fn of signedOutHooks) fn()
        session.value = null
        await navigateTo({ path: '/login', query: route.fullPath === '/' || route.path === '/login' ? {} : { next: route.fullPath } })
      }
      throw e
    }
  }

  return {
    get: <T>(path: string, query?: Record<string, string>) => request<T>('GET', path, undefined, query),
    post: <T>(path: string, body?: unknown, query?: Record<string, string>) => request<T>('POST', path, body, query),
    put: <T>(path: string, body?: unknown, query?: Record<string, string>) => request<T>('PUT', path, body, query),
    del: <T = void>(path: string, query?: Record<string, string>) => request<T>('DELETE', path, undefined, query),
  }
}

// A mocked admin API for the catalog page tests: one table keyed "METHOD /admin/api/path", answering with the Go golden files.
import { vi } from 'vitest'
import { useNuxtApp } from '#app'

export interface Call { method: string; url: string; body: unknown; query: unknown; headers: Record<string, string> }
export const fail = (status: number, data: object) => Object.assign(new Error('fetch failed'), { status, data })
type Answer = unknown | ((call: Call) => unknown)

export function mockApi(routes: Record<string, Answer>) {
  const calls: Call[] = []
  const fn = vi.fn(async (url: string, opts: { method?: string; body?: unknown; query?: unknown; headers?: Record<string, string> } = {}) => {
    const call = { method: opts.method ?? 'GET', url, body: opts.body, query: opts.query, headers: opts.headers ?? {} }
    calls.push(call)
    const a = routes[`${call.method} ${url}`]
    if (a === undefined) throw fail(404, { error: 'not_found', message: 'Not found.' })
    const out = typeof a === 'function' ? (a as (c: Call) => unknown)(call) : a
    if (out instanceof Error) throw out
    return structuredClone(out)
  })
  vi.stubGlobal('$fetch', fn)
  return { calls, writes: () => calls.filter(c => c.method !== 'GET') }
}

export const signIn = () => { useNuxtApp().runWithContext(() => { useSession().value = { hub: 'Acme', csrf: 'tok', expiresAt: '2026-11-28T14:03:00Z' } }) }
export const people = { display_name_edit: false, people: [{ name: 'alex', display_name: '', paired_at: '2023-11-14T22:13:20Z', devices: [] }, { name: 'bob', display_name: '', paired_at: '2023-11-14T22:13:20Z', devices: [] }] }
// Dialogs are portalled to <body>: click the newest button with that text.
export const clickBody = (label: string) => {
  const b = Array.from(document.body.querySelectorAll('button')).filter(x => x.textContent === label).at(-1)
  if (!b) throw new Error(`no button "${label}" in the open dialogs`)
  b.click()
}

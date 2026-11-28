import { describe, expect, it } from 'vitest'
import { safeNext } from '../app/utils/next'

// A router with three real routes, to say which paths resolve.
const routes = ['/', '/login', '/channels', '/channels/alerts']
const resolve = (p: string) => {
  const path = p.split(/[?#]/)[0]!
  return { path, matched: routes.includes(path) ? [{}] : [] }
}

describe('safeNext', () => {
  it.each(['//evil.example', '/\\evil.example', 'https://x', 'javascript:x', '/%2f%2fevil', '/login', '/login?x=1', '/nowhere', '', '/a\\b', '/channels\n', undefined, ['/channels']])('refuses %j', (v) => {
    expect(safeNext(v, resolve)).toBe('/')
  })
  it('keeps an internal path to a real route', () => {
    expect(safeNext('/channels/alerts?x=1', resolve)).toBe('/channels/alerts?x=1')
    expect(safeNext('/', resolve)).toBe('/')
  })
})

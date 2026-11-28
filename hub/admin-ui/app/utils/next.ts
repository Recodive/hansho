// The post-login target (2.2). Only an internal path to a real route other than /login is honoured; anything else gives /.
type Resolve = (path: string) => { path: string; matched: unknown[] }

export function safeNext(next: unknown, resolve: Resolve = useRouter().resolve): string {
  if (typeof next !== 'string') return '/'
  // exactly one leading "/", no backslash, no control character
  if (!/^\/(?![/\\])/.test(next) || /[\\\x00-\x1f\x7f]/.test(next)) return '/'
  try {
    if (decodeURIComponent(next) !== next) return '/'
  }
  catch {
    return '/'
  }
  const r = resolve(next)
  return r.matched.length && r.path !== '/login' ? next : '/'
}

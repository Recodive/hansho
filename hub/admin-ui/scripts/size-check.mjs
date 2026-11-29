// The footprint budget of docs/admin-nuxt.md 1.6. Prints B1-B4 on every run and fails over any limit.
// Run after `pnpm generate`. B3 and B4 build the hub in a scratch copy, so the worktree is never touched.
import { execFileSync } from 'node:child_process'
import { brotliDecompressSync } from 'node:zlib'
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, dirname } from 'node:path'

const root = '.output/public'
const LIMIT = { B1: 358400, B2: 102400, B3: 1048575, B4: 16777216 }
const failures = []
const walk = d => readdirSync(d).flatMap(f => (statSync(join(d, f)).isDirectory() ? walk(join(d, f)) : [join(d, f)]))
const shipped = f => (f.endsWith('.gz') ? 0 : statSync(f).size) // each file once: its .br, or the raw file; .gz is the fallback copy
const row = (id, what, n, limit) => {
  const over = n > limit
  if (over) failures.push(id)
  console.log(`${id} ${what}: ${n} bytes (${(n / 1024).toFixed(1)} KB) of ${limit}${over ? '  OVER' : ''}`)
}

const files = walk(root)
row('B1', 'whole admin app, as a browser fetches it', files.reduce((n, f) => n + shipped(f), 0), LIMIT.B1)

const index = readFileSync(join(root, 'index.html.br')).length && brotliDecompressSync(readFileSync(join(root, 'index.html.br'))).toString()
const refs = [...index.matchAll(/<(?:script|link)\b[^>]*?(?:src|href)="([^"]+)"[^>]*>/g)]
  .filter(m => !/rel="(?:icon|apple-touch-icon|prefetch)"/.test(m[0]) && !m[1].startsWith('/_hub/') && m[1] !== '/favicon.ico')
  .map(m => m[1])
const onDisk = u => { const p = join(root, u.replace(/^\/admin\//, '')); return existsSync(p + '.br') ? p + '.br' : existsSync(p) ? p : null }
const initial = [join(root, 'index.html.br'), ...refs.map(onDisk).filter(Boolean)]
row('B2', 'initial load', initial.reduce((n, f) => n + statSync(f).size, 0), LIMIT.B2)

// The renderer stays out of the entry chunk and what it imports statically (the Lucide bell path of symbols.ts).
const bell = 'M10.268 21a2 2 0 0 0 3.464 0'
const seen = new Set()
const queue = refs.filter(u => u.endsWith('.js')).map(onDisk).filter(Boolean)
while (queue.length) {
  const f = queue.pop()
  if (seen.has(f)) continue
  seen.add(f)
  const js = (f.endsWith('.br') ? brotliDecompressSync(readFileSync(f)) : readFileSync(f)).toString()
  if (js.includes(bell)) failures.push('renderer-in-entry')
  for (const m of js.matchAll(/(?:^|[^.\w])(?:import|export)\s*(?:[^'";]*?from\s*)?["'](\.\/[^"']+\.js)["']/g)) {
    const p = join(dirname(f), m[1]) + '.br'
    if (existsSync(p)) queue.push(p)
  }
}
console.log(failures.includes('renderer-in-entry') ? 'renderer in the entry chunk: FAIL' : `renderer not in the entry chunk (${seen.size} files checked)`)

// B3, B4: the Dockerfile's flags, linux/amd64, in a scratch copy of hub/.
const hub = join(process.cwd(), '..')
const scratch = mkdtempSync(join(tmpdir(), 'hansho-size-'))
const env = { ...process.env, CGO_ENABLED: '0', GOOS: 'linux', GOARCH: 'amd64' }
const build = (name, fill) => {
  const dir = join(scratch, name)
  cpSync(hub, dir, { recursive: true, filter: s => !/[\\/](admin-ui|admin_dist)$/.test(s) && !/[\\/]admin-ui[\\/]/.test(s) })
  const dist = join(dir, 'internal/api/admin_dist')
  mkdirSync(dist, { recursive: true })
  writeFileSync(join(dist, '.gitkeep'), '')
  if (fill) cpSync(root, dist, { recursive: true, filter: s => !/[\\/]\./.test(s.slice(root.length)) })
  const out = join(scratch, name + '.bin')
  execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', out, './cmd/hub'], { cwd: dir, env, stdio: 'inherit' })
  return out
}
try {
  const withUI = build('with', true)
  const without = build('without', false)
  const info = execFileSync('go', ['version', '-m', withUI], { env }).toString()
  if (!/CGO_ENABLED=0/.test(info)) failures.push('cgo')
  row('B3', 'binary growth from the embedded admin', statSync(withUI).size - statSync(without).size, LIMIT.B3)
  row('B4', 'hub binary', statSync(withUI).size, LIMIT.B4)
} finally {
  rmSync(scratch, { recursive: true, force: true })
}
if (failures.length) { console.error('size: over budget or failed: ' + failures.join(', ')); process.exit(1) }
console.log('size: ok')

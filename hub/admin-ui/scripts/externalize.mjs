// Post-generate: moves Nuxt's inline bootstrap script into a file and fails on anything the strict CSP would block.
import { createHash } from 'node:crypto'
import { readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const root = '.output/public'
const html = readFileSync(join(root, 'index.html'), 'utf8')
const fail = (m) => { console.error('externalize: ' + m); process.exit(1) }

// The asset prefix comes from the module entry's own src (<baseURL>_nuxt/), never from a literal /admin/.
const entry = html.match(/<script[^>]*type="module"[^>]*src="([^"]+)"/)?.[1] ?? fail('no module entry script')
const prefix = entry.slice(0, entry.lastIndexOf('/') + 1)

let out = html
if (html.split('__NUXT_DATA__').length !== 2) fail('index.html must contain __NUXT_DATA__ exactly once (found ' + (html.split('__NUXT_DATA__').length - 1) + '); a stale or failed prerender?')
const inline = [...html.matchAll(/<script(?![^>]*\ssrc=)([^>]*)>([\s\S]*?)<\/script>/g)].filter(m => !/type="application\/json"/.test(m[1]))
if (inline.length < 1 || inline.length > 2) fail('expected 1-2 inline scripts, found ' + inline.length)
for (const m of inline) {
  const name = 'boot.' + createHash('sha256').update(m[2]).digest('hex').slice(0, 8) + '.js'
  writeFileSync(join(root, '_nuxt', name), m[2])
  out = out.replace(m[0], () => '<script src="' + prefix + name + '"></script>')
}

const bad = [
  [/<script(?![^>]*\ssrc=)(?![^>]*type="application\/json")[^>]*>/, 'an inline executable script'],
  [/<style[\s>]/, 'a <style> element'],
  [/\sstyle=/, 'a style attribute'],
  [/\son[a-z]+=/, 'an on* attribute'],
  [/<base[\s>]/, 'a <base>'],
  [/<iframe[\s>]/, 'an <iframe>'],
  [/<meta[^>]*http-equiv/, 'a <meta http-equiv>'],
  [/\s(?:src|href)="(?:https?:)?\/\//, 'an absolute URL in src or href'],
]
for (const [re, what] of bad) if (re.test(out)) fail('index.html still has ' + what)
writeFileSync(join(root, 'index.html'), out)

function walk(d) {
  return readdirSync(d).flatMap(f => (statSync(join(d, f)).isDirectory() ? walk(join(d, f)) : [join(d, f)]))
}
for (const f of walk(root).filter(f => f.endsWith('.css'))) {
  const css = readFileSync(f, 'utf8')
  if (/@import/.test(css)) fail(f + ' has an @import')
  if (/\/fonts\//.test(css)) fail(f + ' references /fonts/')
  for (const m of css.matchAll(/url\(\s*["']?([^"')]+)/g)) {
    const u = m[1]
    if (u.startsWith('/_hub/')) continue
    if (/^(?:https?:)?\/\//.test(u)) fail(f + ' has an absolute url(' + u + ')')
    try { statSync(join(root, u.startsWith('/') ? u.slice(prefix.length - '_nuxt/'.length) : join('_nuxt', u))) } catch { fail(f + ' has url(' + u + ') that is no file') }
  }
}
console.log('externalize: ok (' + inline.length + ' inline script moved)')

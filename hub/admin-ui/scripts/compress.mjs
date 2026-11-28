// Post-generate: prune what never ships, then write .br and .gz for text files and delete the raw file.
import { brotliCompressSync, constants, gzipSync } from 'node:zlib'
import { readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { basename, extname, join } from 'node:path'

const root = '.output/public'
const walk = d => readdirSync(d).flatMap(f => (statSync(join(d, f)).isDirectory() ? walk(join(d, f)) : [join(d, f)]))
const fail = m => { console.error('compress: ' + m); process.exit(1) }

for (const f of walk(root)) {
  const n = basename(f)
  if (n === '200.html' || n === '404.html' || (n === 'index.html' && f !== join(root, 'index.html')) || n.endsWith('.map') || n.startsWith('.')) rmSync(f)
}
const text = new Set(['.js', '.css', '.html', '.json', '.svg', '.txt'])
const raw = new Set(['.woff2', '.png', '.ico'])
for (const f of walk(root)) {
  const ext = extname(f)
  if (raw.has(ext)) continue
  if (!text.has(ext)) fail('unexpected file type: ' + f)
  const b = readFileSync(f)
  writeFileSync(f + '.br', brotliCompressSync(b, { params: { [constants.BROTLI_PARAM_QUALITY]: 11, [constants.BROTLI_PARAM_MODE]: constants.BROTLI_MODE_TEXT, [constants.BROTLI_PARAM_SIZE_HINT]: b.length } }))
  writeFileSync(f + '.gz', gzipSync(b, { level: 9 })) // node:zlib writes no mtime or name
  rmSync(f)
}
console.log('compress: ok')

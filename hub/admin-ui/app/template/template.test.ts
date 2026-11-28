// SPDX-License-Identifier: MIT
// Parity and safety checks for the shared renderer: node --test app/template/*.test.ts (from hub/admin-ui).
// The hub's fixtures (hub/internal/template/testdata) must validate and every case in cases.json must fail with the hub's exact
// path and message. Fixtures come from $HANSHO_PUBLIC/hub/internal/template/testdata when HANSHO_PUBLIC is set (a clone of the
// public repo), else from this repo (../../../internal/template/testdata, which holds in the public repo).
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { pathToFileURL } from 'node:url'
import { test } from 'node:test'
import { bind, check, componentReference, expandPlaceholders, validate } from './template.ts'
import type { BoundNode } from './template.ts'
import { formatTimer } from './timerFormat.ts'
import { examples } from './examples.ts'
import { iconAttrs, iconTags, symbolIcon } from './symbols.ts'
import { aiPrompt } from './aiPrompt.ts'

const dir = process.env.HANSHO_PUBLIC
  ? new URL('hub/internal/template/testdata/', pathToFileURL(process.env.HANSHO_PUBLIC + '/'))
  : new URL('../../../internal/template/testdata/', import.meta.url)
const read = (name: string) => readFileSync(new URL(name, dir), 'utf8')

for (const name of readdirSync(dir).filter(n => n.endsWith('.json') && n !== 'cases.json').sort()) {
  test('fixture ' + name + ' is valid', () => {
    assert.equal(validate(read(name)), null)
  })
}

const cases = JSON.parse(read('cases.json')) as { name: string, body: unknown, path: string, msg: string }[]
test('cases.json is not empty', () => assert.ok(cases.length > 50))
for (const c of cases) {
  test('case: ' + c.name, () => {
    // Both as parsed JSON and as text, as the editor feeds it.
    assert.deepEqual(validate(c.body), { path: c.path, msg: c.msg })
    assert.deepEqual(validate(JSON.stringify(c.body)), { path: c.path, msg: c.msg })
  })
}

test('number formatting in messages follows Go %v', () => {
  const msg = (body: unknown) => validate(body)!.msg
  assert.equal(msg({ type: 'timer', to: -1 }), 'must be between 0 and 9.223372036854776e+18')
  assert.equal(msg({ type: 1000000 }), 'unknown component 1e+06')
  assert.equal(msg({ type: 123456 }), 'unknown component 123456')
  assert.equal(msg({ type: 1234567.5 }), 'unknown component 1.2345675e+06')
  assert.equal(msg({ type: 0.00001 }), 'unknown component 1e-05')
  assert.equal(msg({ type: 2.5 }), 'unknown component 2.5')
  assert.equal(msg({ type: null }), 'unknown component <nil>')
  assert.equal(msg({}), 'unknown component <nil>')
  assert.equal(msg({ type: [1e6, 'a', null, true] }), 'unknown component [1e+06 a <nil> true]')
  assert.equal(msg({ type: { b: 1, a: 2.5 } }), 'unknown component map[a:2.5 b:1]')
})

test('not JSON', () => {
  assert.deepEqual(validate('{"type":'), { path: '', msg: 'body is not valid JSON' })
  assert.deepEqual(validate(''), { path: '', msg: 'body is not valid JSON' })
})

test('check counts nodes and reports the schema', () => {
  const c = check(read('card.json'))
  assert.equal(c.error, null)
  assert.equal(c.schema, 1)
  assert.equal(c.nodes, 23)
  assert.equal(check(read('minimal.json')).schema, 1)
})

test('every starter is valid and binds', () => {
  assert.ok(examples.length > 0)
  for (const e of examples) {
    const c = check(e.template)
    assert.equal(c.error, null, e.id)
    assert.ok(bind(c.parsed, JSON.parse(e.data)), e.id)
    if (e.liveData) assert.doesNotThrow(() => JSON.parse(e.liveData!(1_800_000_000)))
  }
})

test('the AI prompt names every component of the reference', () => {
  const p = aiPrompt({ template: '', data: '', example: examples[0]! })
  for (const [name] of componentReference()) assert.ok(p.includes('- ' + name + ':'), name)
})

type Stack = Extract<BoundNode, { children: BoundNode[] }>
const stack = (children: unknown[], extra: object = {}) => ({ type: 'vstack', children, ...extra })
const rootOf = (t: unknown, d: unknown = {}) => bind(t, d)!.root as Stack

test('binding: numbers from numeric strings, literals and binds', () => {
  const t = stack([{ type: 'spacer', min: { bind: 'n' } }, { type: 'spacer', min: { bind: 's' } }, { type: 'spacer', min: { bind: 'bad' } }])
  const kids = rootOf(t, { n: 5, s: '7.5', bad: 'x' }).children as Extract<BoundNode, { t: 'spacer' }>[]
  assert.equal(kids[0]!.min, 5)
  assert.equal(kids[1]!.min, 7.5)
  assert.equal(kids[2]!.min, undefined)
})

test('binding: numbers are clamped to their range', () => {
  assert.equal(rootOf(stack([], { spacing: 1000 })).spacing, 64)
  assert.equal(rootOf(stack([], { spacing: { bind: 'n' } }), { n: -5 }).spacing, 0)
})

test('binding: foreach stops at the node budget', () => {
  const t = stack([{ type: 'foreach', each: 'items', body: stack([{ type: 'text', text: '{{item}}' }]) }])
  const bound = rootOf(t, { items: Array.from({ length: 500 }, (_, i) => i) })
  const inner = bound.children[0] as Stack
  assert.ok(inner.children.length > 0 && inner.children.length <= 64, String(inner.children.length))
})

test('binding: not a template', () => {
  assert.equal(bind(null, {}), null)
  assert.equal(bind('{', {}), null)
  assert.equal(bind({ schema: 2, type: 'vstack', children: [] }, {}), null)
})

test('placeholders: formatting, single pass, malformed stay literal', () => {
  const d = { a: 3, b: 2.5, c: true, d: null, e: { x: 1 }, f: [1], g: '{{a}}', n: -0 }
  assert.equal(expandPlaceholders('{{a}}|{{b}}|{{c}}|{{d}}|{{e}}|{{f}}|{{missing}}|{{n}}', d), '3|2.5|true||||' + '|0')
  assert.equal(expandPlaceholders('{{g}}', d), '{{a}}')
  assert.equal(expandPlaceholders('{{{{a}}}}', d), '{{3}}')
  assert.equal(expandPlaceholders('x {{ a }} {{a', d), 'x {{ a }} {{a')
  assert.equal(expandPlaceholders('{{a}}{{a}}{{a}}', d, 2), '33')
  assert.equal(expandPlaceholders('{{items.1.name}}', { items: [{ name: 'a' }, { name: 'b' }] }), 'b')
  assert.equal(expandPlaceholders('{{items.2.name}}{{items.x}}', { items: [{ name: 'a' }, { name: 'b' }] }), '')
})

test('timer text', () => {
  const now = 1_000_000_000_000
  const sec = now / 1000
  assert.equal(formatTimer(now, sec + 65, 'countdown'), '1:05')
  assert.equal(formatTimer(now, sec + 3725, 'countdown'), '1:02:05')
  assert.equal(formatTimer(now, sec - 5, 'countdown'), '0:00')
  assert.equal(formatTimer(now, sec - 61, 'countup'), '1:01')
  assert.equal(formatTimer(now, sec + 61, 'countup'), '0:00')
})

test('symbol names map to icons, variants fall back to the base name', () => {
  assert.equal(symbolIcon('shippingbox.fill')?.filled, true)
  assert.deepEqual(symbolIcon('shippingbox')?.els, symbolIcon('shippingbox.fill')?.els)
  assert.deepEqual(symbolIcon('exclamationmark.triangle.fill')?.els, symbolIcon('exclamationmark.triangle')?.els)
  assert.ok(symbolIcon('bell.badge.circle'))
  assert.equal(symbolIcon('no.such.symbol'), null)
  assert.equal(symbolIcon(undefined), null)
  // Every symbol the starters use has an icon.
  for (const e of examples) for (const m of e.template.matchAll(/"(?:name|symbol)":"([a-z0-9.]+)"/g)) assert.ok(symbolIcon(m[1]), m[1])
})

test('symbol lookup ignores inherited properties and markup', () => {
  for (const n of ['__proto__', 'constructor', 'toString', 'hasOwnProperty', '<svg onload=x>', 'a.__proto__', 'x.constructor']) assert.equal(symbolIcon(n), null, n)
})

test('every icon element and attribute is on the whitelist', () => {
  for (const n of ['bell', 'shippingbox', 'checkmark.circle', 'exclamationmark.triangle', 'gauge']) {
    for (const [tag, attrs] of symbolIcon(n)?.els ?? []) {
      assert.ok(iconTags.has(tag), tag)
      for (const k of Object.keys(attrs)) assert.ok(iconAttrs.has(k), k)
    }
  }
})

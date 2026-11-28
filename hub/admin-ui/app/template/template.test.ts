// Placeholder so `pnpm test` is green under Node 24 before the renderer lands. WP8 replaces it with the real parity tests.
import { test } from 'node:test'
import assert from 'node:assert/strict'

test('the renderer folder is wired into pnpm test', () => {
  assert.equal(1 + 1, 2)
})

// SPDX-License-Identifier: MIT
/** The app's timer text (TimerFormat): m:ss or h:mm:ss for the distance between now and to (unix seconds); a countdown stops at 0:00, a count-up before its start shows 0:00. */
export function formatTimer(nowMs: number, toSec: number, mode: 'countdown' | 'countup'): string {
  const diff = mode === 'countdown' ? toSec - nowMs / 1000 : nowMs / 1000 - toSec
  const total = Math.floor(Math.min(Math.max(0, diff), 99 * 3600 + 3599))
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const pad = (n: number) => String(n).padStart(2, '0')
  return h > 0 ? h + ':' + pad(m) + ':' + pad(s) : m + ':' + pad(s)
}

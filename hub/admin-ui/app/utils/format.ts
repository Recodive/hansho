// Wording and formatting for people. The sentences are the old HTML admin's, moved here.
import type { Audience, ChannelAction } from '../api/contract'

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const two = (n: number) => String(n).padStart(2, '0')

/** "14 Nov 2023, 22:23 UTC" from an RFC 3339 string. */
export function formatTime(t: string): string {
  const d = new Date(t)
  if (Number.isNaN(d.getTime())) return t
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}, ${two(d.getUTCHours())}:${two(d.getUTCMinutes())} UTC`
}

/** "31.3 KB", or "N bytes" under 1 KB. */
export function formatSize(n: number): string {
  return n < 1024 ? `${n} bytes` : `${(n / 1024).toFixed(1)} KB`
}

export const LEVELS = [
  { value: 'passive', label: 'Passive', help: 'Arrives quietly in the inbox, with no sound. Good for news nobody needs to see right now.' },
  { value: 'active', label: 'Active', help: 'A normal notification with a sound.' },
  { value: 'time-sensitive', label: 'Time-sensitive', help: 'Breaks through Focus modes, so it is seen even when the person asked not to be disturbed.' },
  { value: 'critical', label: 'Critical', help: 'Sounds even when the phone is on silent.' },
  { value: 'page', label: 'Page', help: 'Rings like an alarm and repeats until someone acknowledges it on any of their devices.' },
] as const

export const levelLabel = (v: string) => LEVELS.find(l => l.value === v)?.label ?? v
export const levelHelp = (v: string) => LEVELS.find(l => l.value === v)?.help ?? ''

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/** Who may use a channel, briefly. */
export function audienceText(a: Audience): string {
  if (a.mode === 'everyone') return 'Everyone'
  const names = [...a.users, ...a.groups]
  let list: string
  if (names.length <= 3) list = names.join(', ') || 'nobody'
  else list = [count(a.users.length, 'person', 'people'), count(a.groups.length, 'group', 'groups')].filter(p => !p.startsWith('0 ')).join(' and ')
  if (a.mode === 'only') return `Only ${list}`
  if (a.mode === 'except') return `Everyone except ${list}`
  return 'Unknown (the hub refuses everyone)'
}

const STATUS: Record<string, string> = {
  queued: "Waiting to be sent to the person's devices.",
  delivered: "Sent to the person's devices.",
  undeliverable: 'No device could be reached. Check that the person is paired on the People page.',
  paging: 'Ringing, and repeating until someone acknowledges it.',
  acked: 'Acknowledged.',
  expired: 'Nobody acknowledged it before it ran out of repeats.',
}
export const statusText = (status: string) => STATUS[status] ?? ''

/** What deleting a group does to a channel that names it, by that channel's audience mode. */
export function groupEffect(mode: Audience['mode']): string {
  return mode === 'except'
    ? "Everyone except the listed people may use it: the group's members get access, because they are no longer left out."
    : "Only listed people may use it: the group's members lose access unless they are named another way."
}

/** The API call that makes body the state of path, for copying. The key stays $KEY. */
export function curlPut(path: string, body: unknown, base = globalThis.location?.origin ?? ''): { curl: string; body: string } {
  const json = JSON.stringify(body, null, 2)
  const curl = `curl -X PUT '${base}${path}' \\\n  -H "Authorization: Bearer $KEY" \\\n  -H 'Content-Type: application/json' \\\n  -d '${json.replaceAll("'", "'\\''")}'`
  return { curl, body: json }
}

/** A button row is blank when it has no id, label or link, whatever its ack. A sender may have stored an action without a url. */
export const blankAction = (a: Pick<ChannelAction, 'id' | 'title' | 'url'>) => !a.id.trim() && !a.title.trim() && !(a.url ?? '').trim()

/** Drops blank rows before sending. index[i] is the visible row that became actions[i], so a field error maps back to its row. */
export function dropBlankActions(rows: ChannelAction[]): { actions: ChannelAction[]; index: number[] } {
  const index: number[] = []
  const actions = rows.filter((r, i) => (blankAction(r) ? false : (index.push(i), true)))
  return { actions, index }
}

import { describe, expect, it } from 'vitest'
import { audienceText, curlPut, dropBlankActions, formatSize, formatTime, groupEffect, levelHelp, levelLabel, statusText } from '../app/utils/format'

describe('format', () => {
  it('formats times in UTC', () => {
    expect(formatTime('2023-11-14T22:23:00Z')).toBe('14 Nov 2023, 22:23 UTC')
    expect(formatTime('2026-01-02T03:04:05+02:00')).toBe('2 Jan 2026, 01:04 UTC')
  })
  it('formats sizes', () => {
    expect(formatSize(32051)).toBe('31.3 KB')
    expect(formatSize(900)).toBe('900 bytes')
    expect(formatSize(1)).toBe('1 bytes')
  })
  it('labels levels', () => {
    expect(levelLabel('time-sensitive')).toBe('Time-sensitive')
    expect(levelLabel('weird')).toBe('weird')
    expect(levelHelp('page')).toContain('repeats until someone acknowledges')
    expect(levelHelp('weird')).toBe('')
  })
  it('says who may use something', () => {
    expect(audienceText({ mode: 'everyone', users: [], groups: [] })).toBe('Everyone')
    expect(audienceText({ mode: 'only', users: ['a', 'b', 'c'], groups: ['g'] })).toBe('Only 3 people and 1 group')
    expect(audienceText({ mode: 'only', users: ['alex'], groups: ['oncall'] })).toBe('Only alex, oncall')
    expect(audienceText({ mode: 'except', users: ['alex'], groups: [] })).toBe('Everyone except alex')
    expect(audienceText({ mode: 'only', users: [], groups: [] })).toBe('Only nobody')
    expect(audienceText({ mode: 'x' as 'only', users: [], groups: [] })).toBe('Unknown (the hub refuses everyone)')
  })
  it('explains message status and group deletion', () => {
    expect(statusText('acked')).toBe('Acknowledged.')
    expect(statusText('nope')).toBe('')
    expect(groupEffect('only')).toContain('lose access')
    expect(groupEffect('except')).toContain('get access')
  })
  it('quotes a curl call', () => {
    const { curl, body } = curlPut('/api/v1/channels/a', { name: "O'Brien" }, 'https://hub.example')
    expect(body).toBe('{\n  "name": "O\'Brien"\n}')
    expect(curl.startsWith("curl -X PUT 'https://hub.example/api/v1/channels/a' \\\n")).toBe(true)
    expect(curl).toContain('-H "Authorization: Bearer $KEY"')
    expect(curl).toContain("-d '{\n  \"name\": \"O'\\''Brien\"\n}'")
  })
  it('drops blank button rows and remembers where the rest were', () => {
    const row = (id: string, title = '', url = '', ack = false) => ({ id, title, kind: '', url, ack })
    const { actions, index } = dropBlankActions([row(''), row('a', 'A'), row('', '', '', true), row('', '', 'https://x')])
    expect(actions.map(a => a.id)).toEqual(['a', ''])
    expect(index).toEqual([1, 3])
  })
})

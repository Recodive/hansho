// Helpers of the template editor (pages/templates/-TemplateEditor.vue). The leading dash keeps this folder's helpers out of the routes.

/** The request body from the editor's text. CRLF becomes LF first; the server never sees the text, only the parsed object. */
export function bodyOf(text: string): Record<string, unknown> {
  const v: unknown = JSON.parse(text.replace(/\r\n/g, '\n'))
  if (v === null || typeof v !== 'object' || Array.isArray(v)) throw new Error('The template must be a JSON object.')
  return v as Record<string, unknown>
}

/** What the editor keeps in sessionStorage when a 401 sends the person to sign in (2.2). Nothing in it is secret. */
export interface Draft { id: string, text: string, data: string, base_version: number }

const key = (path: string) => 'admin:draft:' + path

export function saveDraft(path: string, d: Draft): void {
  try { sessionStorage.setItem(key(path), JSON.stringify(d)) }
  catch { /* storage full or blocked: the draft is lost, nothing else */ }
}

export function loadDraft(path: string): Draft | null {
  try {
    const raw = sessionStorage.getItem(key(path))
    if (!raw) return null
    const d = JSON.parse(raw) as Partial<Draft>
    if (typeof d.id !== 'string' || typeof d.text !== 'string' || typeof d.data !== 'string' || typeof d.base_version !== 'number') return null
    return { id: d.id, text: d.text, data: d.data, base_version: d.base_version }
  }
  catch { return null }
}

export function clearDraft(path: string): void {
  try { sessionStorage.removeItem(key(path)) }
  catch { /* ignore */ }
}

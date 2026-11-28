// SPDX-License-Identifier: MIT
// Template validation and binding for the /templates builder. Plain, erasable TypeScript (no Nuxt auto-imports, no
// aliases) so `node --test` runs it directly. validate() is a port of hub/internal/template/validate.go (same paths,
// same messages; hub/internal/template/testdata is the shared proof) and bind() a port of the app's DataBinder
// (app/HanshoKit/Sources/HanshoProtocol/Template).

export interface FieldError { path: string, msg: string }

export interface Color { light: string, dark: string }
export type Align = 'leading' | 'center' | 'trailing'
export type TextStyle = 'largeTitle' | 'title' | 'headline' | 'body' | 'caption' | 'footnote'
export type Weight = 'regular' | 'medium' | 'semibold' | 'bold'

// ---------------------------------------------------------------------------------------------------------------
// Validation

const maxDepth = 8
const maxNodes = 64
const maxTextChars = 512
const maxPlaceholders = 16
const maxImageDimension = 512

type Obj = Record<string, unknown>
const isObj = (v: unknown): v is Obj => typeof v === 'object' && v !== null && !Array.isArray(v)
const has = (o: object, k: string) => Object.prototype.hasOwnProperty.call(o, k)

const containers = new Set(['vstack', 'hstack'])
const components = new Set(['vstack', 'hstack', 'spacer', 'text', 'symbol', 'image', 'progress', 'timer', 'gauge', 'badge', 'foreach', 'divider'])
const textStyles = new Set(['largeTitle', 'title', 'headline', 'body', 'caption', 'footnote'])
const timerModes = new Set(['countdown', 'countup'])
const aligns = new Set(['leading', 'center', 'trailing'])
const fits = new Set(['fill', 'fit'])
const axes = new Set(['vertical', 'horizontal'])
const weights = new Set(['regular', 'medium', 'semibold', 'bold'])
const hexColor = /^#[0-9A-Fa-f]{6}$/
const bindPath = /^[A-Za-z0-9_.-]+$/
const ifPath = /^!?[A-Za-z0-9_.-]+$/
const rootOnly = ['tint', 'background']

type Kind = 'string' | 'url' | 'text' | 'number' | 'int' | 'enum' | 'color' | 'path'
interface Prop { kind: Kind, min?: number, max?: number, ranged?: boolean, set?: Set<string>, desc?: string }

const str = (): Prop => ({ kind: 'string' })
const textProp = (): Prop => ({ kind: 'text' })
const urlProp = (): Prop => ({ kind: 'url' })
const colorProp = (): Prop => ({ kind: 'color' })
const pathProp = (): Prop => ({ kind: 'path' })
const numAny = (): Prop => ({ kind: 'number' })
const numRange = (min: number, max: number): Prop => ({ kind: 'number', min, max, ranged: true })
const intRange = (min: number, max: number): Prop => ({ kind: 'int', min, max, ranged: true })
const oneOf = (set: Set<string>, desc: string): Prop => ({ kind: 'enum', set, desc })

const alignDesc = 'leading, center, trailing'
const styleDesc = 'largeTitle, title, headline, body, caption, footnote'
const stack = (): Map<string, Prop> => new Map<string, Prop>([
  ['spacing', numRange(0, 64)], ['align', oneOf(aligns, alignDesc)], ['padding', numRange(0, 32)], ['radius', numRange(0, 32)],
])
// The properties each component accepts besides "type", the root-only tint/background/schema, "children" and "if".
const props = new Map<string, Map<string, Prop>>([
  ['vstack', stack()],
  ['hstack', stack()],
  ['divider', new Map([['color', colorProp()]])],
  ['spacer', new Map([['min', numRange(0, 256)]])],
  ['text', new Map([['text', textProp()], ['style', oneOf(textStyles, styleDesc)], ['color', colorProp()], ['lines', intRange(1, 10)], ['align', oneOf(aligns, alignDesc)], ['weight', oneOf(weights, 'regular, medium, semibold, bold')]])],
  ['symbol', new Map([['name', str()], ['color', colorProp()], ['size', numRange(8, 96)]])],
  ['image', new Map([['url', urlProp()], ['width', numRange(0, maxImageDimension)], ['height', numRange(0, maxImageDimension)], ['fit', oneOf(fits, 'fill, fit')], ['radius', numRange(0, 64)]])],
  ['progress', new Map([['value', numRange(0, 1)], ['color', colorProp()], ['label', str()]])],
  ['gauge', new Map([['value', numAny()], ['min', numAny()], ['max', numAny()], ['label', str()], ['color', colorProp()]])],
  // math.MaxInt64 as a float64: Go prints it as 9.223372036854776e+18.
  ['timer', new Map([['to', numRange(0, 9223372036854775807)], ['mode', oneOf(timerModes, 'countdown, countup')], ['style', oneOf(textStyles, styleDesc)], ['color', colorProp()]])],
  ['badge', new Map([['text', str()], ['color', colorProp()], ['symbol', str()]])],
  ['foreach', new Map([['each', pathProp()], ['max', intRange(1, 12)], ['axis', oneOf(axes, 'vertical, horizontal')], ['spacing', numRange(0, 64)]])],
])

/** One row per component for the docs: the properties validate() accepts, with their ranges and choices, so the
 * reference cannot drift from the rules (which the hub's own test cases pin). vstack and hstack share a row. */
export function componentReference(): [string, string][] {
  const fmt = (name: string, p: Prop) => {
    switch (p.kind) {
      case 'enum': return name + ' ' + (p.desc ?? '').split(', ').join('/')
      case 'text': return name + ' (at most ' + maxTextChars + ' characters)'
      case 'url': return name + ' (https)'
      case 'path': return name + ' (data path to an array, required)'
      default: return p.ranged && p.max! < 1e9 ? name + ' ' + p.min + '-' + p.max : name
    }
  }
  const hints: Record<string, string> = { 'symbol.name': 'name (SF Symbol)', 'timer.to': 'to (unix seconds)', 'divider.color': 'color (a 1 pt hairline across the stack it sits in)' }
  const extra: Record<string, [string[], string[]]> = {
    vstack: [['children (required)'], ['background (nested stacks; the root\'s is the card background)']],
    foreach: [[], ['body (one node, required)']],
  }
  const rows: [string, string][] = []
  for (const [name, m] of props) {
    if (name === 'hstack') continue
    const [pre, post] = extra[name] ?? [[], []]
    rows.push([name === 'vstack' ? 'vstack, hstack' : name, [...pre, ...[...m].map(([k, p]) => hints[name + '.' + k] ?? fmt(k, p)), ...post].join(', ')])
  }
  return rows
}

/** Go's %v for a value decoded from JSON, as validate.go prints it in "unknown component %v". */
function goV(v: unknown): string {
  if (v === null || v === undefined) return '<nil>'
  if (typeof v === 'number') {
    // Go's shortest %v switches to an exponent below 1e-4 and from 1e6 (1e+06, 1.234567e+06), with at least two
    // exponent digits.
    const e = v.toExponential()
    const exp = Number(e.slice(e.indexOf('e') + 1))
    if (v === 0 || (exp >= -4 && exp < 6)) return String(v)
    return e.replace(/e([+-])(\d)$/, 'e$10$2')
  }
  if (Array.isArray(v)) return '[' + v.map(goV).join(' ') + ']'
  if (isObj(v)) return 'map[' + Object.keys(v).sort().map(k => k + ':' + goV(v[k])).join(' ') + ']'
  return String(v)
}

const join = (path: string, seg: string) => path === '' ? seg : seg[0] === '[' ? path + seg : path + '.' + seg
const fail = (path: string, msg: string): FieldError => ({ path, msg })

class Validator {
  nodes = 0

  node(raw: unknown, path: string, depth: number, inForeach: boolean): FieldError | null {
    if (!isObj(raw)) return fail(path, 'node must be an object')
    const typ = raw.type
    if (typeof typ !== 'string' || !components.has(typ)) return fail(join(path, 'type'), 'unknown component ' + goV(raw.type))
    if (depth > maxDepth) return fail(path, 'nesting deeper than ' + maxDepth + ' levels')
    if (++this.nodes > maxNodes) return fail(path, 'more than ' + maxNodes + ' nodes')

    let err = checkColor(raw, 'color', path)
    if (err) return err
    if (has(raw, 'schema') && depth > 1) return fail(join(path, 'schema'), 'only allowed on the template root')
    for (const k of rootOnly) {
      // Nested vstack/hstack may carry a background.
      const nestedOK = k === 'background' && containers.has(typ)
      if (has(raw, k) && depth > 1 && !nestedOK) return fail(join(path, k), 'only allowed on the template root')
      err = checkColor(raw, k, path)
      if (err) return err
    }
    if (typ === 'foreach' && inForeach) return fail(path, 'foreach cannot be nested inside another foreach')
    err = this.checkProps(raw, typ, path)
    if (err) return err
    if (typ === 'foreach' && !has(raw, 'each')) return fail(join(path, 'each'), 'foreach requires an each path')

    const hasChildren = has(raw, 'children')
    if (containers.has(typ)) {
      const list = raw.children
      if (!hasChildren || !Array.isArray(list)) return fail(join(path, 'children'), 'containers require a children array')
      for (let i = 0; i < list.length; i++) {
        err = this.node(list[i], join(path, 'children[' + i + ']'), depth + 1, inForeach)
        if (err) return err
      }
    }
    else if (typ === 'foreach') {
      if (hasChildren) return fail(join(path, 'children'), 'foreach cannot have children')
      if (!isObj(raw.body)) return fail(join(path, 'body'), 'foreach requires a body object')
      // The body is validated (and counted) once, however many copies bind to.
      return this.node(raw.body, join(path, 'body'), depth + 1, true)
    }
    else if (hasChildren) return fail(join(path, 'children'), typ + ' cannot have children')
    return null
  }

  checkProps(obj: Obj, typ: string, path: string): FieldError | null {
    const known = props.get(typ)
    for (const k of Object.keys(obj).sort()) {
      if (k === 'type' || k === 'children' || k === 'tint' || k === 'background' || k === 'schema') continue
      if (k === 'body' && typ === 'foreach') continue // checked structurally
      if (k === 'if') {
        const s = obj[k]
        if (typeof s !== 'string' || !ifPath.test(s)) return fail(join(path, k), 'must be a path of letters, digits, _ . -, optionally starting with !')
        continue
      }
      const pk = known?.get(k)
      if (!pk) return fail(join(path, k), 'unknown property')
      const err = checkValue(obj[k], pk, join(path, k))
      if (err) return err
    }
    return null
  }
}

/** obj[key], if present, must be {"light":"#RRGGBB","dark":"#RRGGBB"}. */
function checkColor(obj: Obj, key: string, path: string): FieldError | null {
  if (!has(obj, key)) return null
  const c = obj[key]
  if (!isObj(c)) return fail(join(path, key), 'must be {"light":"#RRGGBB","dark":"#RRGGBB"}')
  for (const mode of ['light', 'dark']) {
    const s = c[mode]
    if (typeof s !== 'string' || !hexColor.test(s)) return fail(join(join(path, key), mode), 'must be a #RRGGBB color')
  }
  return null
}

function checkValue(v: unknown, pk: Prop, path: string): FieldError | null {
  switch (pk.kind) {
    case 'color': return null // validated by checkColor
    case 'path':
      if (typeof v !== 'string' || !bindPath.test(v)) return fail(path, 'must be a non-empty path of letters, digits, _ . -')
      return null
    case 'string': case 'text': case 'url': {
      if (typeof v !== 'string') return fail(path, 'must be a string')
      const err = checkPlaceholders(v, path)
      if (err) return err
      if (pk.kind === 'text' && [...v].length > maxTextChars) return fail(path, 'longer than ' + maxTextChars + ' characters')
      if (pk.kind === 'url' && !v.startsWith('https://') && !/^\{\{[A-Za-z0-9_.-]+\}\}$/.test(v)) return fail(path, 'url must use https')
      return null
    }
    case 'enum':
      if (typeof v !== 'string' || !pk.set!.has(v)) return fail(path, 'must be one of ' + pk.desc)
      return null
    case 'number': case 'int': {
      if (isObj(v)) return checkBind(v, path)
      if (typeof v !== 'number') return fail(path, 'must be a number or {"bind":"path"}')
      if (pk.kind === 'int' && v !== Math.trunc(v)) return fail(path, 'must be an integer')
      if (pk.ranged && (v < pk.min! || v > pk.max!)) return fail(path, 'must be between ' + goV(pk.min) + ' and ' + goV(pk.max))
      return null
    }
  }
}

/** {"bind":"path"} and nothing else. */
function checkBind(m: Obj, path: string): FieldError | null {
  const p = m.bind
  if (Object.keys(m).length !== 1 || typeof p !== 'string') return fail(path, 'must be a number or {"bind":"path"}')
  if (!bindPath.test(p)) return fail(path + '.bind', 'must be a non-empty path of letters, digits, _ . -')
  return null
}

/** Every "{{" must open a well-formed {{path}} (no nesting, no spaces); at most 16 per string. */
function checkPlaceholders(s: string, path: string): FieldError | null {
  let count = 0
  for (;;) {
    const i = s.indexOf('{{')
    if (i < 0) return null
    const rest = s.slice(i + 2)
    const j = rest.indexOf('}}')
    if (j < 0 || !bindPath.test(rest.slice(0, j))) return fail(path, 'malformed placeholder, want {{path}}')
    if (++count > maxPlaceholders) return fail(path, 'more than ' + maxPlaceholders + ' placeholders')
    s = rest.slice(j + 2)
  }
}

export interface Checked {
  /** The first problem, as the hub reports it (path is relative to the body: prefix it with "body."). */
  error: FieldError | null
  /** The root's schema (1 when absent or invalid). */
  schema: number
  /** Nodes as the hub counts them (a foreach is itself plus its body once). Meaningful when error is null. */
  nodes: number
  /** The parsed body, when it was valid JSON. */
  parsed: unknown
}

/** Parses (when given text) and validates a template body. */
export function check(body: unknown): Checked {
  let root = body
  if (typeof body === 'string') {
    try { root = JSON.parse(body) }
    catch { return { error: fail('', 'body is not valid JSON'), schema: 1, nodes: 0, parsed: undefined } }
  }
  if (isObj(root) && has(root, 'schema') && root.schema !== 1) return { error: fail('schema', 'must be 1'), schema: 1, nodes: 0, parsed: root }
  const v = new Validator()
  const error = v.node(root, '', 1, false)
  return { error, schema: 1, nodes: v.nodes, parsed: root }
}

/** Null when the template body is valid, else the first error like the hub's, e.g. {path: "children[2].type", msg: "unknown component web"}. */
export function validate(body: unknown): FieldError | null {
  return check(body).error
}

// ---------------------------------------------------------------------------------------------------------------
// Binding

export type NumberSource = { lit: number } | { bind: string }

export type BoundNode =
  | { t: 'vstack' | 'hstack', spacing?: number, align?: Align, padding?: number, radius?: number, background?: Color, children: BoundNode[] }
  | { t: 'spacer', min?: number }
  | { t: 'text', text: string, style: TextStyle, color?: Color, lines?: number, align?: Align, weight?: Weight }
  | { t: 'symbol', name: string, color?: Color, size?: number }
  | { t: 'image', url?: string, width?: number, height?: number, fit: 'fill' | 'fit', radius?: number }
  | { t: 'progress', value?: number, color?: Color, label?: string }
  | { t: 'gauge', value?: number, min?: number, max?: number, label?: string, color?: Color }
  | { t: 'timer', to?: number, mode: 'countdown' | 'countup', style: TextStyle, color?: Color }
  | { t: 'badge', text: string, color?: Color, symbol?: string }
  | { t: 'divider', color?: Color }

export interface BoundTemplate {
  schema: number
  tint?: Color
  background?: Color
  /** Card padding and corner radius from the root stack; the card defaults to 12 and 16. */
  padding?: number
  radius?: number
  root: BoundNode
}

const supportedSchema = 1
const maxText = 512
const maxSymbolName = 128
const maxURL = 2048
const defaultForeachMax = 6
const maxCopies = 12

// The template as parsed (the app's TemplateNode): bad property values are treated as absent.
interface PStack { spacing?: NumberSource, align?: Align, padding?: NumberSource, radius?: NumberSource, background?: Color, children: PNode[] }
type PNode = { cond?: { path: string, negated: boolean } } & (
  | { t: 'vstack' | 'hstack' } & PStack
  | { t: 'spacer', min?: NumberSource }
  | { t: 'text', text: string, style: TextStyle, color?: Color, lines?: NumberSource, align?: Align, weight?: Weight }
  | { t: 'symbol', name: string, color?: Color, size?: NumberSource }
  | { t: 'image', url: string, width?: NumberSource, height?: NumberSource, fit: 'fill' | 'fit', radius?: NumberSource }
  | { t: 'progress', value?: NumberSource, color?: Color, label?: string }
  | { t: 'gauge', value?: NumberSource, min?: NumberSource, max?: NumberSource, label?: string, color?: Color }
  | { t: 'timer', to?: NumberSource, mode: 'countdown' | 'countup', style: TextStyle, color?: Color }
  | { t: 'badge', text: string, color?: Color, symbol?: string }
  | { t: 'divider', color?: Color }
  | { t: 'foreach', each: string, max?: NumberSource, axis: 'vertical' | 'horizontal', spacing?: NumberSource, body?: PNode }
)

const pstr = (v: unknown) => typeof v === 'string' ? v : undefined
function penum<T extends string>(v: unknown, set: Set<string>): T | undefined {
  return typeof v === 'string' && set.has(v) ? v as T : undefined
}
function pnum(v: unknown): NumberSource | undefined {
  if (typeof v === 'number' && Number.isFinite(v)) return { lit: v }
  if (isObj(v) && Object.keys(v).length === 1 && typeof v.bind === 'string' && v.bind !== '') return { bind: v.bind }
  return undefined
}
function pcolor(v: unknown): Color | undefined {
  if (!isObj(v) || typeof v.light !== 'string' || typeof v.dark !== 'string') return undefined
  return hexColor.test(v.light) && hexColor.test(v.dark) ? { light: v.light, dark: v.dark } : undefined
}
const isForeach = (v: unknown) => isObj(v) && v.type === 'foreach'

class Parser {
  nodes = 0
  inForeach = false

  node(value: unknown, depth: number): PNode {
    if (!isObj(value) || typeof value.type !== 'string') throw new Error('invalid')
    const o = value
    if (depth > maxDepth || this.nodes >= maxNodes) throw new Error('invalid')
    this.nodes++
    const n = this.build(o, o.type as string, depth)
    // A bad "if" is ignored like any other bad value.
    if (typeof o.if === 'string' && ifPath.test(o.if)) {
      const negated = o.if[0] === '!'
      n.cond = { path: negated ? o.if.slice(1) : o.if, negated }
    }
    return n
  }

  build(o: Obj, type: string, depth: number): PNode {
    switch (type) {
      case 'vstack': case 'hstack': {
        if (!Array.isArray(o.children)) throw new Error('invalid')
        const children: PNode[] = []
        for (const child of o.children) {
          if (this.inForeach && isForeach(child)) continue
          children.push(this.node(child, depth + 1))
        }
        return { t: type, spacing: pnum(o.spacing), align: penum(o.align, aligns), children,
          padding: pnum(o.padding), radius: pnum(o.radius), background: pcolor(o.background) }
      }
      case 'spacer': return { t: 'spacer', min: pnum(o.min) }
      case 'text':
        return { t: 'text', text: pstr(o.text) ?? '', style: penum<TextStyle>(o.style, textStyles) ?? 'body', color: pcolor(o.color),
          lines: pnum(o.lines), align: penum(o.align, aligns), weight: penum<Weight>(o.weight, weights) }
      case 'symbol': return { t: 'symbol', name: pstr(o.name) ?? '', color: pcolor(o.color), size: pnum(o.size) }
      case 'image':
        return { t: 'image', url: pstr(o.url) ?? '', width: pnum(o.width), height: pnum(o.height), fit: penum<'fill' | 'fit'>(o.fit, fits) ?? 'fit', radius: pnum(o.radius) }
      case 'progress': return { t: 'progress', value: pnum(o.value), color: pcolor(o.color), label: pstr(o.label) }
      case 'gauge': return { t: 'gauge', value: pnum(o.value), min: pnum(o.min), max: pnum(o.max), label: pstr(o.label), color: pcolor(o.color) }
      case 'timer':
        return { t: 'timer', to: pnum(o.to), mode: penum<'countdown' | 'countup'>(o.mode, timerModes) ?? 'countdown', style: penum<TextStyle>(o.style, textStyles) ?? 'body', color: pcolor(o.color) }
      case 'badge': return { t: 'badge', text: pstr(o.text) ?? '', color: pcolor(o.color), symbol: pstr(o.symbol) }
      case 'divider': return { t: 'divider', color: pcolor(o.color) }
      case 'foreach': {
        let body: PNode | undefined
        if (isObj(o.body) && !this.inForeach && !isForeach(o.body)) {
          this.inForeach = true
          try { body = this.node(o.body, depth + 1) }
          finally { this.inForeach = false }
        }
        return { t: 'foreach', each: pstr(o.each) ?? '', max: pnum(o.max), axis: penum<'vertical' | 'horizontal'>(o.axis, axes) ?? 'vertical', spacing: pnum(o.spacing), body }
      }
      default: throw new Error('invalid')
    }
  }
}

/** Nodes as the template limits count them: a foreach is itself plus its body once; "if" adds nothing. */
function nodeCount(n: PNode): number {
  if (n.t === 'vstack' || n.t === 'hstack') return 1 + n.children.reduce((a, c) => a + nodeCount(c), 0)
  if (n.t === 'foreach') return 1 + (n.body ? nodeCount(n.body) : 0)
  return 1
}

// Data paths ---------------------------------------------------------------------------------------------------

/** Resolves a dot-separated path (items.0.name). A missing key, a non-numeric or out-of-range index, or a path through a scalar is undefined. */
export function valueAtPath(root: unknown, path: string): unknown {
  if (path === '') return undefined
  let current = root
  for (const seg of path.split('.')) {
    if (Array.isArray(current)) {
      if (!/^[+-]?\d+$/.test(seg)) return undefined
      const i = Number.parseInt(seg, 10)
      if (i < 0 || i >= current.length) return undefined
      current = current[i + 0]
    }
    else if (isObj(current)) {
      if (!has(current, seg)) return undefined
      current = current[seg]
    }
    else return undefined
  }
  return current
}

/** Text for interpolation: strings as is, numbers without a trailing .0, booleans true/false; null, objects and arrays are empty (undefined). */
export function scalarText(v: unknown): string | undefined {
  if (typeof v === 'string') return v
  if (typeof v === 'boolean') return v ? 'true' : 'false'
  if (typeof v === 'number') {
    if (!Number.isFinite(v)) return undefined
    if (v === Math.round(v) && Math.abs(v) < 1e15) return String(Math.trunc(v) + 0)
    return String(v)
  }
  return undefined
}

const horizontalSpace = /^[ \t   -   　]+|[ \t   -   　]+$/g
const decimal = /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/
const utf8 = new TextEncoder()

/** {"bind"} reading: finite numbers, and strings of at most 64 bytes that parse as a finite number. */
export function numberValue(v: unknown): number | undefined {
  if (typeof v === 'number') return Number.isFinite(v) ? v : undefined
  if (typeof v === 'string') {
    if (utf8.encode(v).length > 64) return undefined
    const t = v.replace(horizontalSpace, '')
    if (!decimal.test(t)) return undefined
    const n = Number(t)
    return Number.isFinite(n) ? n : undefined
  }
  return undefined
}

/** Falsy: missing, null, false, 0, "", [] and {}. Everything else is truthy. */
export function truthy(v: unknown): boolean {
  if (v === undefined || v === null || v === false || v === 0 || v === '') return false
  if (Array.isArray(v)) return v.length > 0
  if (isObj(v)) return Object.keys(v).length > 0
  return true
}

/** The first n code points of s. */
function takeCp(s: string, n: number): string {
  if (n <= 0) return ''
  let out = ''
  let i = 0
  for (const ch of s) {
    if (i++ >= n) break
    out += ch
  }
  return out
}
const cpLength = (s: string) => s.length < 2 ? s.length : [...s].length

function expand(template: string, limit: number, resolve: (path: string) => unknown): string {
  if (!template.includes('{{')) return takeCp(template, limit)
  let out = ''
  let count = 0
  let rest = template
  const append = (s: string) => {
    if (count >= limit) return
    const piece = takeCp(s, limit - count)
    out += piece
    count += cpLength(piece)
  }
  while (rest !== '' && count < limit) {
    const open = rest.indexOf('{{')
    if (open < 0) { append(rest); break }
    append(rest.slice(0, open))
    const afterOpen = rest.slice(open + 2)
    const close = afterOpen.indexOf('}}')
    const path = close < 0 ? '' : afterOpen.slice(0, close)
    if (close < 0 || !bindPath.test(path)) {
      // Not a placeholder: keep the braces and continue after them.
      append('{{')
      rest = afterOpen
      continue
    }
    // A substituted value is appended verbatim and never scanned again.
    const text = scalarText(resolve(path))
    if (text !== undefined) append(text)
    rest = afterOpen.slice(close + 2)
  }
  return out
}

/** Expands {{path}} placeholders in one left-to-right pass; output stops growing at limit characters. */
export function expandPlaceholders(template: string, data: unknown, limit = maxText): string {
  return expand(template, limit, p => valueAtPath(data, p))
}

const clamp = (n: number, lo: number, hi: number) => Math.min(Math.max(n, lo), hi)

class Binder {
  /** Nodes foreach copies may still add beyond the template's own count. */
  spare: number
  /** The element and position a foreach body is being bound for. */
  scope?: { item: unknown, index: number }
  data: unknown
  constructor(data: unknown, spare: number) { this.data = data; this.spare = spare }

  /** item, item.<path> and index read the current foreach element; everything else reads the message data. */
  lookup = (path: string): unknown => {
    const scope = this.scope
    if (scope) {
      if (path === 'index') return scope.index
      if (path === 'item') return scope.item
      if (path.startsWith('item.')) return valueAtPath(scope.item, path.slice(5))
    }
    return valueAtPath(this.data, path)
  }

  string(s: string, limit = maxText) { return expand(s, limit, this.lookup) }

  number(src: NumberSource | undefined, range?: [number, number]): number | undefined {
    if (!src) return undefined
    const raw = 'lit' in src ? src.lit : numberValue(this.lookup(src.bind))
    if (raw === undefined || !Number.isFinite(raw)) return undefined
    return range ? clamp(raw, range[0], range[1]) : raw
  }

  hidden(n: PNode): boolean {
    if (!n.cond) return false
    return truthy(this.lookup(n.cond.path)) === n.cond.negated
  }

  node(n: PNode): BoundNode | null {
    if (this.hidden(n)) return null
    switch (n.t) {
      case 'vstack': case 'hstack': {
        const children: BoundNode[] = []
        for (const c of n.children) {
          const b = this.node(c)
          if (b) children.push(b)
        }
        return { t: n.t, spacing: this.number(n.spacing, [0, 64]), align: n.align, children,
          padding: this.number(n.padding, [0, 32]), radius: this.number(n.radius, [0, 32]), background: n.background }
      }
      case 'spacer': return { t: 'spacer', min: this.number(n.min, [0, 256]) }
      case 'text': {
        const lines = this.number(n.lines, [1, 10])
        return { t: 'text', text: this.string(n.text), style: n.style, color: n.color, lines: lines === undefined ? undefined : Math.trunc(lines), align: n.align, weight: n.weight }
      }
      case 'symbol': return { t: 'symbol', name: this.string(n.name, maxSymbolName), color: n.color, size: this.number(n.size, [8, 96]) }
      case 'image': {
        const url = this.string(n.url, maxURL)
        return { t: 'image', url: /^https:\/\/[^/?#\s]+/i.test(url) ? url : undefined, width: this.number(n.width, [0, 512]), height: this.number(n.height, [0, 512]), fit: n.fit, radius: this.number(n.radius, [0, 64]) }
      }
      case 'progress': return { t: 'progress', value: this.number(n.value, [0, 1]), color: n.color, label: n.label === undefined ? undefined : this.string(n.label) }
      case 'gauge': return { t: 'gauge', value: this.number(n.value), min: this.number(n.min), max: this.number(n.max), label: n.label === undefined ? undefined : this.string(n.label), color: n.color }
      case 'timer': return { t: 'timer', to: this.number(n.to, [0, 253_402_300_799]), mode: n.mode, style: n.style, color: n.color }
      case 'badge': return { t: 'badge', text: this.string(n.text), color: n.color, symbol: n.symbol === undefined ? undefined : this.string(n.symbol, maxSymbolName) }
      case 'divider': return { t: 'divider', color: n.color }
      case 'foreach': return this.foreach(n)
    }
  }

  foreach(f: Extract<PNode, { t: 'foreach' }>): BoundNode {
    const children: BoundNode[] = []
    // "each" always reads the message data; a foreach never nests, so there is no outer item.
    const items = valueAtPath(this.data, f.each)
    if (f.body && Array.isArray(items)) {
      const cap = Math.trunc(this.number(f.max, [1, maxCopies]) ?? defaultForeachMax)
      const size = nodeCount(f.body)
      for (let index = 0; index < Math.min(items.length, cap); index++) {
        this.scope = { item: items[index], index }
        // A hidden copy is skipped and costs no spare nodes.
        if (this.hidden(f.body)) continue
        if (index > 0) {
          if (size > this.spare) break
          this.spare -= size
        }
        const b = this.node(f.body)
        if (b) children.push(b)
      }
      this.scope = undefined
    }
    const spacing = this.number(f.spacing, [0, 64])
    return f.axis === 'vertical' ? { t: 'vstack', spacing, align: 'leading', children } : { t: 'hstack', spacing, children }
  }
}

/**
 * Resolves a template against message data, as the app's DataBinder does. Returns null when the template is not
 * renderable (not a template at all, or a schema newer than 1); run validate() first for the reason.
 */
export function bind(template: unknown, data: unknown): BoundTemplate | null {
  let root: unknown = template
  if (typeof template === 'string') {
    try { root = JSON.parse(template) }
    catch { return null }
  }
  if (!isObj(root)) return null
  let schema = 1
  if (has(root, 'schema')) {
    const n = root.schema
    if (typeof n !== 'number' || n !== Math.round(n) || n < 1 || n >= 1_000_000) return null
    schema = n
  }
  if (schema > supportedSchema) return null
  let parsed: PNode
  try { parsed = new Parser().node(root, 1) }
  catch { return null }
  const binder = new Binder(data, Math.max(0, maxNodes - nodeCount(parsed)))
  const tint = pcolor(root.tint)
  const background = pcolor(root.background)
  // The root stack's padding and radius style the card, so they are taken off the root stack and bound once.
  let padding: number | undefined
  let radius: number | undefined
  if ((parsed.t === 'vstack' || parsed.t === 'hstack')) {
    padding = binder.number(parsed.padding, [0, 32])
    radius = binder.number(parsed.radius, [0, 32])
  }
  let bound = binder.node(parsed)
  // A hidden root renders as an empty card.
  if (!bound) bound = { t: 'vstack', children: [] }
  else if (bound.t === 'vstack' || bound.t === 'hstack') { bound.padding = undefined; bound.radius = undefined; bound.background = undefined }
  return { schema, tint, background, padding, radius, root: bound }
}

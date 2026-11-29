<!-- SPDX-License-Identifier: MIT -->
<script setup lang="ts">
// Draws one bound template node the way the iOS renderer does (HanshoUI/Components). Recursive: a stack renders its
// children with this component. "axis" is the parent stack's direction: a divider runs across it, a spacer along it.
import { computed, inject, ref, watch } from 'vue'
import type { BoundNode, Color } from './template.ts'
import { formatTimer } from './timerFormat.ts'
import { iconAttrs, iconTags, symbolIcon } from './symbols.ts'

const props = defineProps<{ node: BoundNode, axis: 'v' | 'h', now: number | null, scheme: 'light' | 'dark' }>()

// The phone's appearance picks one of each colour pair here, rather than leaving it to light-dark() (which browsers re-resolve unevenly).
const ld = (c: Color) => c[props.scheme]
const flex = { leading: 'flex-start', center: 'center', trailing: 'flex-end' } as const
const textAlign = { leading: 'left', center: 'center', trailing: 'right' } as const
const weights = { regular: 400, medium: 500, semibold: 600, bold: 700 } as const

/** Whether the node takes all the room it is offered (a SwiftUI Spacer, Capsule or full-width stack), not just its content's. */
function greedy(n: BoundNode): boolean {
  switch (n.t) {
    case 'vstack': case 'spacer': case 'progress': case 'gauge': return true
    case 'hstack': return n.children.some(greedy)
    case 'text': return !!n.align
    case 'image': return !n.width
    default: return false
  }
}
const g = computed(() => greedy(props.node))
// The symbol of a symbol node or a badge, drawn with the matching Lucide icon (see utils/symbols).
const icon = computed(() => {
  const i = symbolIcon(props.node.t === 'symbol' ? props.node.name : props.node.t === 'badge' ? props.node.symbol : undefined)
  if (!i) return null
  // Only whitelisted elements and attributes are drawn, whatever the table holds.
  const els = i.els.filter(([tag]) => iconTags.has(tag)).map(([tag, a]) => [tag, Object.fromEntries(Object.entries(a).filter(([k]) => iconAttrs.has(k)))] as const)
  return { els, filled: i.filled }
})
// Images load only where a page turned them on (TplPhone provides it); otherwise an image node is the placeholder.
const images = inject<boolean>('tplImages', false)

// hstack: align leading = top, trailing = bottom (default centre); vstack: leading, centre, trailing (default leading).
const stackStyle = computed(() => {
  const s = props.node
  if (s.t !== 'vstack' && s.t !== 'hstack') return undefined
  return {
    gap: s.spacing === undefined ? undefined : s.spacing + 'px',
    alignItems: s.align ? flex[s.align] : (s.t === 'vstack' ? 'flex-start' : 'center'),
    padding: s.padding ? s.padding + 'px' : undefined,
    background: s.background ? ld(s.background) : undefined,
    borderRadius: s.background && s.radius ? s.radius + 'px' : undefined,
  }
})

const textStyle = computed(() => {
  const t = props.node
  if (t.t !== 'text') return undefined
  return {
    color: t.color ? ld(t.color) : undefined,
    fontWeight: t.weight ? weights[t.weight] : undefined,
    textAlign: t.align ? textAlign[t.align] : undefined,
    WebkitLineClamp: t.lines,
  }
})

const tintOr = (c?: Color) => (c ? ld(c) : 'var(--tplb-tint)')
const color = computed(() => {
  const x = props.node
  return 'color' in x ? tintOr(x.color) : undefined
})

// Gauge: the bar fills between min and max (max must exceed min, else the range is min to min + 1).
const gaugeFill = computed(() => {
  const x = props.node
  if (x.t !== 'gauge') return 0
  const lower = x.min ?? 0
  const upper = (x.max ?? 1) > lower ? (x.max ?? 1) : lower + 1
  return (Math.min(Math.max(x.value ?? lower, lower), upper) - lower) / (upper - lower)
})

// A bar's fill is a full-width bar clipped from the right, so a new value animates on the compositor (clip-path)
// instead of resizing the bar; the 4px corner radius rides along in the clip.
const fillClip = (v: number) => `inset(0 ${((1 - Math.min(Math.max(v, 0), 1)) * 100).toFixed(2)}% 0 0 round 4px)`

const timerText = computed(() => {
  const x = props.node
  if (x.t !== 'timer') return ''
  if (x.to === undefined) return '—'
  return props.now === null ? '–:––' : formatTimer(props.now, x.to, x.mode)
})

// An image that fails to load falls back to the placeholder, as the app shows one until the file is there.
const failed = ref(false)
watch(() => (props.node.t === 'image' ? props.node.url : undefined), () => { failed.value = false })
const imageStyle = computed(() => {
  const i = props.node
  if (i.t !== 'image') return undefined
  return {
    width: i.width ? i.width + 'px' : undefined,
    height: i.height ? i.height + 'px' : undefined,
    borderRadius: i.radius ? i.radius + 'px' : undefined,
  }
})
</script>

<template>
  <div v-if="node.t === 'vstack' || node.t === 'hstack'" class="tplb-stack" :class="[node.t === 'vstack' ? 'tplb-v' : 'tplb-h', { 'tplb-g': g }]" :style="stackStyle">
    <TplNode v-for="(c, i) in node.children" :key="i" :node="c" :axis="node.t === 'vstack' ? 'v' : 'h'" :now="now" :scheme="scheme" />
  </div>

  <span v-else-if="node.t === 'spacer'" class="tplb-spacer" :style="axis === 'v' ? { minHeight: (node.min ?? 0) + 'px' } : { minWidth: (node.min ?? 0) + 'px' }" aria-hidden="true" />

  <p v-else-if="node.t === 'text'" class="tplb-text" :class="['tplb-s-' + node.style, { 'tplb-g': g, 'tplb-clamp': node.lines }]" :style="textStyle">{{ node.text }}</p>

  <span v-else-if="node.t === 'symbol'" class="tplb-symbol" role="img" :aria-label="node.name || 'Symbol'" :title="node.name" :style="{ color, width: (node.size ?? 20) + 'px', height: (node.size ?? 20) + 'px' }">
    <svg v-if="icon" viewBox="0 0 24 24" class="tplb-icon" :class="{ 'tplb-icon-fill': icon.filled }" aria-hidden="true"><component :is="tag" v-for="([tag, a], i) in icon.els" :key="i" v-bind="a" /></svg>
    <svg v-else viewBox="0 0 24 24" aria-hidden="true"><rect x="2.5" y="2.5" width="19" height="19" rx="5.5" fill="currentColor" fill-opacity=".22" stroke="currentColor" stroke-width="1.6" /><circle cx="12" cy="12" r="3" fill="currentColor" /></svg>
  </span>

  <div v-else-if="node.t === 'image'" class="tplb-image" :class="{ 'tplb-g': g }" :style="imageStyle">
    <img v-if="images && node.url && !failed" :src="node.url" alt="" :class="node.fit === 'fill' ? 'tplb-cover' : 'tplb-contain'" referrerpolicy="no-referrer" decoding="async" @error="failed = true">
    <span v-else class="tplb-photo" role="img" aria-label="Image not loaded">
      <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4.5" width="18" height="15" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.6" /><circle cx="9" cy="10" r="1.7" fill="currentColor" /><path d="M4 17l5-4.5 3.5 3 3-2.5L20 17" fill="none" stroke="currentColor" stroke-width="1.6" /></svg>
    </span>
  </div>

  <div v-else-if="node.t === 'progress'" class="tplb-bar tplb-g" role="progressbar" :aria-label="node.label || 'Progress'" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="Math.round((node.value ?? 0) * 100)">
    <p v-if="node.label" class="tplb-s-subheadline tplb-text">{{ node.label }}</p>
    <span class="tplb-track"><span class="tplb-fillbar" :style="{ clipPath: fillClip(node.value ?? 0), background: color }" /></span>
  </div>

  <div v-else-if="node.t === 'gauge'" class="tplb-bar tplb-g" role="progressbar" :aria-label="node.label || 'Gauge'" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="Math.round(gaugeFill * 100)">
    <p v-if="node.label" class="tplb-s-subheadline tplb-text">{{ node.label }}</p>
    <span class="tplb-track"><span class="tplb-fillbar" :style="{ clipPath: fillClip(gaugeFill), background: color }" /></span>
  </div>

  <span v-else-if="node.t === 'timer'" class="tplb-timer" :class="'tplb-s-' + node.style" :style="{ color: node.color ? ld(node.color) : undefined }" :aria-label="node.mode === 'countdown' ? 'Countdown' : 'Elapsed time'">{{ timerText }}</span>

  <span v-else-if="node.t === 'badge'" class="tplb-badge" :style="{ '--c': color }">
    <span v-if="node.symbol" class="tplb-badge-sym" :title="node.symbol" aria-hidden="true">
        <svg v-if="icon" viewBox="0 0 24 24" class="tplb-icon" :class="{ 'tplb-icon-fill': icon.filled }"><component :is="tag" v-for="([tag, a], i) in icon.els" :key="i" v-bind="a" /></svg>
      <svg v-else viewBox="0 0 24 24"><rect x="3" y="3" width="18" height="18" rx="5" fill="currentColor" /></svg>
    </span>
    {{ node.text }}
  </span>

  <span v-else-if="node.t === 'divider'" class="tplb-divider" :class="axis === 'v' ? 'tplb-divider-h' : 'tplb-divider-v'" :style="node.color ? { background: ld(node.color) } : undefined" role="separator" />
</template>

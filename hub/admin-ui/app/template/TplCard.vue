<!-- SPDX-License-Identifier: MIT -->
<script setup lang="ts">
// A bound template drawn as TemplateView draws it: the card (padding 12, radius 16, or the root stack's), its
// background, and the tint that colours symbols, progress, gauges and badges. Light or dark comes from "scheme".
import { computed } from 'vue'
import type { BoundTemplate } from './template.ts'
import TplNode from './TplNode.vue'

const props = defineProps<{ bound: BoundTemplate, scheme: 'light' | 'dark', now: number | null }>()

const style = computed(() => {
  const b = props.bound
  return {
    colorScheme: props.scheme,
    padding: (b.padding ?? 12) + 'px',
    borderRadius: (b.radius ?? 16) + 'px',
    background: b.background ? b.background[props.scheme] : undefined,
    '--tplb-tint': b.tint ? b.tint[props.scheme] : undefined,
  }
})
</script>

<template>
  <div class="tplb-card" :data-scheme="scheme" :style="style">
    <TplNode :node="bound.root" axis="v" :now="now" :scheme="scheme" />
  </div>
</template>

<style>
/* The template renderer. System font and iOS Dynamic Type sizes: the app draws with SwiftUI, so the card reads like it. */
.tplb-card{--tplb-label:#000;--tplb-tint:#2B4C86;--tplb-fill:rgba(120,120,128,.2);--tplb-sep:#C6C6C8;--tplb-dim:rgba(60,60,67,.6);
  display:flex;flex-direction:column;width:100%;min-width:0;color:var(--tplb-label);font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",system-ui,Roboto,sans-serif;-webkit-font-smoothing:antialiased;text-align:left}
.tplb-card[data-scheme=dark]{--tplb-label:#fff;--tplb-tint:#8FAEE6;--tplb-fill:rgba(120,120,128,.36);--tplb-sep:#38383A;--tplb-dim:rgba(235,235,245,.6)}
.tplb-card > .tplb-g{align-self:stretch}
.tplb-card p{margin:0;max-width:none}
.tplb-stack{display:flex;min-width:0;max-width:100%}
.tplb-v{flex-direction:column}
.tplb-h{flex-direction:row}
.tplb-v > .tplb-g{align-self:stretch}
.tplb-h > .tplb-g{flex:1 1 auto;min-width:0}
.tplb-v > .tplb-spacer{flex:1 1 0}
.tplb-h > .tplb-spacer{flex:1 1 0}
.tplb-spacer{display:block}
.tplb-text{min-width:0;white-space:pre-wrap;overflow-wrap:anywhere}
.tplb-clamp{display:-webkit-box;-webkit-box-orient:vertical;overflow:hidden}
/* SwiftUI lays text out at the font's own line height (about 1.19 for SF Pro), not the HIG's leading. */
.tplb-text,.tplb-timer{line-height:1.19}
.tplb-s-largeTitle{font-weight:700;font-size:34px}
.tplb-s-title{font-weight:700;font-size:22px}
.tplb-s-headline{font-weight:600;font-size:17px}
.tplb-s-body{font-weight:400;font-size:17px}
.tplb-s-subheadline{font-weight:400;font-size:15px}
.tplb-s-footnote{font-weight:400;font-size:13px}
.tplb-s-caption{font-weight:400;font-size:12px}
.tplb-timer{font-variant-numeric:tabular-nums;white-space:nowrap}
.tplb-symbol{display:inline-grid;flex:none}
.tplb-symbol svg{width:100%;height:100%}
.tplb-icon{fill:none;stroke:currentColor;stroke-width:2.2;stroke-linecap:round;stroke-linejoin:round}
/* An SF Symbol's .fill variant: a solid body under the outline. */
.tplb-icon-fill{fill:currentColor;fill-opacity:.9}
.tplb-icon-fill :is(path,rect,circle,ellipse,polygon){stroke-width:2.2}
.tplb-image{flex:none;max-width:100%;overflow:hidden;display:grid;place-items:center;min-width:24px;min-height:24px}
.tplb-image img{display:block;max-width:100%;width:100%;height:100%;min-width:0}
.tplb-image.tplb-g{flex:1 1 auto}
.tplb-image img.tplb-cover{object-fit:cover}
.tplb-image img.tplb-contain{object-fit:contain}
.tplb-photo{display:grid;place-items:center;width:100%;height:100%;min-width:24px;min-height:24px;background:var(--tplb-fill);color:var(--tplb-dim)}
.tplb-photo svg{width:24px;height:24px}
.tplb-bar{display:flex;flex-direction:column;gap:8px;min-width:0}
.tplb-track{display:block;height:8px;border-radius:4px;background:var(--tplb-fill);overflow:hidden}
.tplb-fillbar{display:block;width:100%;height:100%;border-radius:4px}
@media (prefers-reduced-motion:no-preference){.tplb-fillbar{transition:clip-path .3s var(--ease, ease-out)}}
.tplb-badge{display:inline-flex;align-items:center;gap:4px;flex:none;max-width:100%;padding:4px 8px;border-radius:10px;font:600 12px/16px -apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",system-ui,Roboto,sans-serif;color:var(--c);background:color-mix(in srgb,var(--c) 18%,transparent);overflow-wrap:anywhere}
.tplb-badge-sym{display:inline-grid;width:11px;height:11px;flex:none}
.tplb-badge-sym svg{width:100%;height:100%}
.tplb-divider{display:block;flex:none;background:var(--tplb-sep)}
.tplb-divider-h{height:1px;align-self:stretch}
.tplb-divider-v{width:1px;align-self:stretch;min-height:1em}
@supports (corner-shape:squircle){
  .tplb-card,.tplb-stack,.tplb-badge{corner-shape:squircle}
}
</style>

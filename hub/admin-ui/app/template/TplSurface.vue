<!-- SPDX-License-Identifier: MIT -->
<script setup lang="ts">
// A bound template inside the place iOS shows it: an expanded notification, a Live Activity on the lock screen, or a
// large widget. Light or dark is the phone's appearance, so the surrounding glass follows it as well. A Live Activity
// brings its own lock-screen date and time unless clock is false (the builder's phone draws those itself).
import type { BoundTemplate } from './template.ts'
import MarkIcon from './MarkIcon.vue'
import TplCard from './TplCard.vue'

withDefaults(defineProps<{ bound: BoundTemplate, scheme: 'light' | 'dark', surface: 'notification' | 'activity' | 'widget', now: number | null, clock?: boolean }>(), { clock: true })
</script>

<template>
  <div class="tpls keep-dark" :data-scheme="scheme" :data-surface="surface">
    <div v-if="surface === 'activity' && clock" class="tpls-lock" aria-hidden="true">
      <span class="tpls-date">Saturday 21 November</span>
      <span class="tpls-time">9:41</span>
    </div>

    <div v-if="surface === 'notification'" class="tpls-note">
      <div class="tpls-note-head">
        <span class="tpls-app"><MarkIcon /></span>
        <span class="tpls-from"><b>Acme Ops</b></span>
        <span class="tpls-now">now</span>
      </div>
      <TplCard :bound="bound" :scheme="scheme" :now="now" />
    </div>

    <div v-else-if="surface === 'activity'" class="tpls-activity">
      <TplCard :bound="bound" :scheme="scheme" :now="now" />
    </div>

    <div v-else class="tpls-widget">
      <TplCard :bound="bound" :scheme="scheme" :now="now" />
    </div>
  </div>
</template>

<style>
.tpls{--glass:#F2F0EB;--ink:#16161C;--ink-dim:#5D5A60;display:grid;gap:18px;justify-items:center;width:100%;color:var(--ink);font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",system-ui,Roboto,sans-serif}
.tpls[data-scheme=dark]{--glass:#2A2A31;--ink:#fff;--ink-dim:#A9A7B0}
.tpls > *{width:100%;max-width:390px}
.tpls-lock{display:grid;justify-items:center;gap:0;color:#fff;text-shadow:0 1px 2px rgba(0,0,0,.25)}
.tpls[data-scheme=light] .tpls-lock{color:#16161C;text-shadow:none}
.tpls-date{font-size:.95rem;font-weight:600;letter-spacing:.01em}
.tpls-time{font-size:4.2rem;font-weight:600;line-height:1.05;font-variant-numeric:tabular-nums}
.tpls-note,.tpls-activity,.tpls-widget{background:var(--glass);border-radius:22px}
/* A light card on the light page needs an edge (iOS has a hairline there too). */
.tpls[data-scheme=light] :is(.tpls-note,.tpls-activity,.tpls-widget){box-shadow:0 0 0 1px #16161C1F}
.tpls-note{padding:12px 14px 14px}
.tpls-note-head{display:grid;grid-template-columns:30px minmax(0,1fr) auto;gap:9px;align-items:center;margin-bottom:8px}
.tpls-app{width:30px;height:30px;border-radius:7px;background:var(--sumi);color:var(--hi);display:grid;place-items:center}
.tpls-app svg{width:19px;height:19px}
.tpls-from{font-size:.82rem}
.tpls-now{font-size:.72rem;color:var(--ink-dim)}
.tpls-note .tplb-card{padding-inline:2px!important}
.tpls-activity{padding:4px}
.tpls-widget{padding:4px;aspect-ratio:364/382;overflow:hidden}
@media (forced-colors:active){
  .tpls-note,.tpls-activity,.tpls-widget{border:1px solid CanvasText}
}
</style>

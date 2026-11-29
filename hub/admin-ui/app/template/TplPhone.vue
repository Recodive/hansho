<!-- SPDX-License-Identifier: MIT -->
<script setup lang="ts">
// The phone the builder's preview is drawn on: an iPhone cropped by the stage it stands in. A notification and a Live
// Activity sit on the lock screen under the date and time; a large widget is drawn on the unlocked phone (the lock
// screen only takes small ones). Depicted hardware, so soft radii, the ring and literal
// colours are allowed here (DESIGN.md); the screen follows the preview's appearance, not the site theme. The date and
// time are fixed, so the prerendered HTML and the browser agree.
import { provide } from 'vue'

// images: draw the url of an image node. Off by default, so a page that does not say so never makes a request for one.
// whole: close the phone at the bottom instead of letting it run off the edge of its stage.
const props = withDefaults(defineProps<{ scheme: 'light' | 'dark', surface: 'notification' | 'activity' | 'widget', images?: boolean, whole?: boolean }>(), { images: false, whole: false })
provide('tplImages', props.images)
</script>

<template>
  <div class="tplp" :class="{ 'tplp-whole': whole }" :data-scheme="scheme" :data-surface="surface">
    <div class="tplp-screen">
      <svg class="tplp-wall" viewBox="0 0 380 560" aria-hidden="true">
        <g fill="none" stroke="currentColor" stroke-width="5">
          <path d="M110 58 L190 18 L270 58 Z" /><path d="M124 58v78M256 58v78" /><path d="M104 165h172M112 165v-29M268 165v-29M112 136h156" />
          <path d="M128 170 L84 560 M252 170 L296 560" stroke-width="9" />
          <path d="M124 205 L249 295 M249 205 L124 295 M114 295 L263 400 M263 295 L114 400 M103 400 L276 515 M276 400 L103 515" />
          <path d="M124 205h125M114 295h149M103 400h173M92 515h195" />
        </g>
      </svg>
      <div class="tplp-status" aria-hidden="true">
        <span class="tplp-now">{{ surface === 'widget' ? '9:41' : '' }}</span>
        <span class="tplp-island" />
        <span class="tplp-icons">
          <svg viewBox="0 0 18 12"><rect x="0" y="8" width="3" height="4" rx="1" fill="currentColor" /><rect x="5" y="5.5" width="3" height="6.5" rx="1" fill="currentColor" /><rect x="10" y="3" width="3" height="9" rx="1" fill="currentColor" /><rect x="15" y="0" width="3" height="12" rx="1" fill="currentColor" /></svg>
          <svg viewBox="0 0 26 12"><rect x=".75" y=".75" width="21.5" height="10.5" rx="3" fill="none" stroke="currentColor" stroke-width="1.2" opacity=".5" /><rect x="2.5" y="2.5" width="15" height="7" rx="1.6" fill="currentColor" /><rect x="23.5" y="4" width="1.6" height="4" rx=".8" fill="currentColor" opacity=".5" /></svg>
        </span>
      </div>
      <div v-if="surface !== 'widget'" class="tplp-lock" aria-hidden="true">
        <svg class="tplp-padlock" viewBox="0 0 14 18"><rect x="1" y="7.5" width="12" height="9.5" rx="2" fill="currentColor" /><path d="M3.8 7.5V5.2a3.2 3.2 0 0 1 6.4 0v2.3" fill="none" stroke="currentColor" stroke-width="1.8" /></svg>
        <span class="tplp-date">Saturday 21 November</span>
        <span class="tplp-time">9:41</span>
      </div>
      <div class="tplp-content">
        <slot />
      </div>
    </div>
  </div>
</template>

<style>
/* 1:1 with iOS points: the screen is an iPhone's 393 wide, so the card is drawn at the size the phone draws it. The
   phone has no bottom: it runs to the bottom edge of whatever holds it, which reads as the stage cutting it off. */
.tplp{position:relative;width:min(calc(100% - 24px),413px);margin:0 auto;padding:10px 10px 0;border-radius:56px 56px 0 0;background:#0B0B10;box-shadow:0 0 0 2px #2A2A33;display:flex;user-select:none}
.tplp-screen{--tplp-fg:#fff;position:relative;flex:1;display:flex;flex-direction:column;padding-bottom:24px;border-radius:46px 46px 0 0;overflow:hidden;background:#1A2C4F;color:var(--tplp-fg);font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",system-ui,Roboto,sans-serif}
.tplp[data-scheme=light] .tplp-screen{--tplp-fg:#16161C;background:#BDC3D0}
.tplp-whole{padding-bottom:10px;border-radius:56px}
.tplp-whole .tplp-screen{border-radius:46px;min-height:420px}
.tplp-wall{position:absolute;left:50%;top:170px;width:92%;transform:translateX(-50%);color:#223D6A;pointer-events:none}
.tplp[data-scheme=light] .tplp-wall{color:#A9B0BF}
.tplp-status{position:relative;display:flex;align-items:center;justify-content:space-between;height:52px;padding:4px 28px 0 34px;font-size:.95rem;font-weight:600;font-variant-numeric:tabular-nums}
.tplp-now{min-width:44px}
.tplp-island{position:absolute;left:50%;top:12px;width:118px;height:34px;border-radius:18px;background:#000;transform:translateX(-50%)}
.tplp-icons{display:flex;align-items:center;gap:6px}
.tplp-icons svg{height:12px;width:auto}
.tplp-lock{position:relative;display:grid;justify-items:center;padding-top:8px}
.tplp-padlock{width:12px;height:16px;margin-bottom:6px;opacity:.9}
.tplp-date{font-size:1.05rem;font-weight:600;letter-spacing:.01em}
.tplp-time{font-size:5.6rem;font-weight:700;line-height:1;letter-spacing:-.02em;font-variant-numeric:tabular-nums}
.tplp-content{position:relative;padding:14px 10px 0}
.tplp:not([data-surface=widget]) .tplp-content{padding-top:14px}
.tplp[data-surface=widget] .tplp-content{padding:18px 22px 0}
@media (prefers-reduced-motion:no-preference){
  .tplp-screen,.tplp-wall{transition:background-color .25s,color .25s}
}
@media (forced-colors:active){
  .tplp{border:2px solid CanvasText;border-bottom:0}
  .tplp-date{position:relative;z-index:1}
}
</style>

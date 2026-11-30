<script lang="ts" context="module">
  export type ThumbArt = 'system' | 'light' | 'dark' | 'tabs' | 'pill' | 'windows';
  export interface ThumbChoice { value: string; label: string; art: ThumbArt }
</script>

<script lang="ts">
  // A visual choice of the Preferences page (#475): each choice is a
  // thumbnail that depicts it, with its name under it. The theme
  // thumbnails show the theme's own colours; the session views draw in
  // the current theme's.
  import { t } from '../../i18n';

  export let choices: ThumbChoice[];
  export let selected: string;
  export let labelledBy: string;
  export let onSelect: (value: string) => void;
  export let disabled = false;

  // Arrow keys move the choice, as in any radio group.
  function onKey(event: KeyboardEvent, index: number) {
    const step = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = choices[(index + step + choices.length) % choices.length];
    onSelect(next.value);
    const group = (event.currentTarget as HTMLElement).parentElement;
    (group?.querySelectorAll('button')[choices.indexOf(next)] as HTMLElement | undefined)?.focus();
  }
</script>

<div class="thumbs" role="radiogroup" aria-labelledby={labelledBy}>
  {#each choices as choice, i (choice.value)}
    <button type="button" class="thumb" role="radio" aria-checked={selected === choice.value} {disabled}
      tabindex={selected === choice.value || (!choices.some((c) => c.value === selected) && i === 0) ? 0 : -1}
      on:click={() => onSelect(choice.value)} on:keydown={(e) => onKey(e, i)}>
      <svg class="art" viewBox="0 0 64 40" aria-hidden="true">
        {#if choice.art === 'light' || choice.art === 'dark' || choice.art === 'system'}
          <defs><clipPath id="thumb-half-{choice.value}"><rect x="32" y="0" width="32" height="40" /></clipPath></defs>
          <g class={choice.art === 'dark' ? 'scheme-dark' : 'scheme-light'}>
            <rect class="s-bg" width="64" height="40" rx="4" />
            <rect class="s-side" x="4" y="9" width="12" height="27" rx="2" />
            <rect class="s-card" x="19" y="9" width="41" height="27" rx="2" />
            <rect class="s-line" x="23" y="14" width="26" height="3" rx="1.5" />
            <rect class="s-line" x="23" y="21" width="32" height="3" rx="1.5" />
            <rect class="s-line" x="23" y="28" width="20" height="3" rx="1.5" />
            <circle class="s-dot" cx="8" cy="4.5" r="1.6" />
          </g>
          {#if choice.art === 'system'}
            <g class="scheme-dark" clip-path="url(#thumb-half-{choice.value})">
              <rect class="s-bg" width="64" height="40" rx="4" />
              <rect class="s-card" x="19" y="9" width="41" height="27" rx="2" />
              <rect class="s-line" x="23" y="14" width="26" height="3" rx="1.5" />
              <rect class="s-line" x="23" y="21" width="32" height="3" rx="1.5" />
              <rect class="s-line" x="23" y="28" width="20" height="3" rx="1.5" />
            </g>
          {/if}
        {:else if choice.art === 'tabs'}
          <rect class="v-chrome" width="64" height="40" rx="4" />
          <rect class="v-tab" x="5" y="7" width="18" height="7" rx="2" />
          <rect class="v-tab v-tab-off" x="25" y="8" width="14" height="5" rx="2" />
          <rect class="v-card" x="4" y="13" width="56" height="23" rx="3" />
          <rect class="v-band" x="4" y="13" width="56" height="2.5" />
        {:else if choice.art === 'pill'}
          <rect class="v-chrome" width="64" height="40" rx="4" />
          <rect class="v-pill" x="6" y="4" width="20" height="6" rx="3" />
          <rect class="v-card" x="4" y="13" width="56" height="23" rx="3" />
          <rect class="v-band" x="4" y="13" width="56" height="2.5" />
        {:else}
          <rect class="v-chrome" x="2" y="2" width="40" height="27" rx="3" />
          <rect class="v-card" x="5" y="8" width="34" height="18" rx="2" />
          <rect class="v-chrome v-front" x="22" y="11" width="40" height="27" rx="3" />
          <rect class="v-card" x="25" y="17" width="34" height="18" rx="2" />
          <rect class="v-band v-tint" x="25" y="17" width="34" height="2.5" />
        {/if}
      </svg>
      <span class="thumb-label">{$t(choice.label)}</span>
    </button>
  {/each}
</div>

<style>
  .thumbs { display: flex; gap: 10px; flex-wrap: wrap; }
  .thumb {
    display: flex; flex-direction: column; align-items: center; gap: 5px; padding: 6px 6px 5px;
    border: 1px solid var(--border); border-radius: 8px; background: transparent; cursor: pointer;
    color: var(--text-secondary); font: inherit; font-size: 12px; transition: border-color 0.12s, background 0.12s;
  }
  .thumb:hover:enabled { background: var(--bg-hover); color: var(--text-primary); }
  .thumb[aria-checked="true"] { border-color: var(--text-primary); color: var(--text-primary); font-weight: 600; }
  .thumb:focus-visible { outline: 2px solid var(--border-hover); outline-offset: 1px; }
  .thumb:disabled { cursor: default; opacity: 0.5; }
  .art { width: 72px; height: 45px; display: block; border-radius: 4px; }
  /* The theme thumbnails depict each theme in its own colours. */
  .scheme-light .s-bg { fill: #efefef; } .scheme-light .s-side { fill: #e4e4e7; }
  .scheme-light .s-card { fill: #ffffff; stroke: #e4e4e7; stroke-width: 0.6; }
  .scheme-light .s-line { fill: #a1a1aa; } .scheme-light .s-dot { fill: #2e9fc0; }
  .scheme-dark .s-bg { fill: #151517; } .scheme-dark .s-side { fill: #27272a; }
  .scheme-dark .s-card { fill: #18181b; stroke: #27272a; stroke-width: 0.6; }
  .scheme-dark .s-line { fill: #52525b; } .scheme-dark .s-dot { fill: #4abdd4; }
  /* The session views draw in the current theme. */
  .v-chrome { fill: var(--chrome-bg, var(--bg-hover)); stroke: var(--border-hover); stroke-width: 0.6; }
  .v-front { stroke: var(--text-muted); }
  .v-card { fill: var(--bg-card); stroke: var(--border-hover); stroke-width: 0.6; }
  .v-tab { fill: var(--bg-card); stroke: var(--border-hover); stroke-width: 0.6; }
  .v-tab-off { fill: var(--bg-hover); }
  .v-pill { fill: var(--bg-card); stroke: var(--text-muted); stroke-width: 0.8; }
  .v-band { fill: var(--border-hover); }
  .v-tint { fill: #3b82f6; }
  .thumb-label { line-height: 1.2; }
</style>

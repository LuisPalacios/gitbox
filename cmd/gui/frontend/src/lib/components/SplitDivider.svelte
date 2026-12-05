<script lang="ts">
  // The divider of the split clone layout (#570). It sits over the list's
  // border; dragging it, the arrow keys or a double-click change the list's
  // share of the width, which the window keeps as global.clone_split. The
  // container's CSS keeps both minimums when the window narrows, so the
  // chosen share survives a resize.
  import { onDestroy, onMount } from 'svelte';
  import { t } from '../i18n';
  import { LIST_MIN_PX, SPLIT_DEFAULT, clampSplit, splitBounds, stepSplit } from '../split';

  // The list's share, as chosen; the container shows it clamped.
  export let ratio: number;
  // The element the list and the clone share.
  export let container: HTMLElement | undefined;
  // Saves a share the user settled on.
  export let onSave: (ratio: number) => void;
  // The list's live minimum in pixels (--list-min on the container).
  export let listMin: number = LIST_MIN_PX;

  // Key steps save once the keys rest.
  const KEY_SAVE_DELAY = 400;

  let width = 0;
  let dragging = false;
  let dragStart = ratio;
  let keyTimer: ReturnType<typeof setTimeout> | undefined;

  function measure(): DOMRect | undefined {
    const box = container?.getBoundingClientRect();
    width = box?.width ?? 0;
    return box;
  }

  onMount(() => {
    measure();
    if (!container || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => measure());
    observer.observe(container);
    return () => observer.disconnect();
  });

  $: [lo, hi] = splitBounds(width, listMin);
  $: shown = clampSplit(ratio, width, listMin);

  function save(next: number) {
    clearTimeout(keyTimer);
    keyTimer = undefined;
    onSave(next);
  }

  function onPointerDown(event: PointerEvent) {
    if (event.button !== 0) return;
    event.preventDefault();
    (event.currentTarget as HTMLElement).setPointerCapture?.(event.pointerId);
    measure();
    dragging = true;
    dragStart = ratio;
    document.body.style.cursor = 'col-resize';
    document.body.style.userSelect = 'none';
  }
  function onPointerMove(event: PointerEvent) {
    if (!dragging) return;
    const box = measure();
    if (!box || !(box.width > 0)) return;
    ratio = clampSplit((event.clientX - box.left) / box.width, box.width, listMin);
  }
  function endDrag(event: PointerEvent) {
    if (!dragging) return;
    dragging = false;
    (event.currentTarget as HTMLElement).releasePointerCapture?.(event.pointerId);
    document.body.style.cursor = '';
    document.body.style.userSelect = '';
    if (ratio !== dragStart) save(ratio);
  }
  function reset() {
    ratio = SPLIT_DEFAULT;
    save(ratio);
  }
  function onKeyDown(event: KeyboardEvent) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    event.stopPropagation();
    measure();
    ratio = stepSplit(ratio, event.key === 'ArrowLeft' ? -1 : 1, width, listMin);
    clearTimeout(keyTimer);
    keyTimer = setTimeout(() => save(ratio), KEY_SAVE_DELAY);
  }

  onDestroy(() => {
    if (keyTimer) save(ratio);
    if (dragging) {
      document.body.style.cursor = '';
      document.body.style.userSelect = '';
    }
  });
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex a11y_no_noninteractive_element_interactions (a focusable separator is a widget: ARIA gives it a value the keys move.) -->
<div class="split-divider" class:dragging role="separator" tabindex="0" aria-orientation="vertical"
  aria-label={$t('detail.splitLabel')} aria-valuenow={Math.round(shown * 100)}
  aria-valuemin={Math.ceil(lo * 100)} aria-valuemax={Math.floor(hi * 100)}
  on:pointerdown={onPointerDown} on:pointermove={onPointerMove} on:pointerup={endDrag} on:pointercancel={endDrag}
  on:lostpointercapture={endDrag} on:dblclick={reset} on:keydown={onKeyDown}>
  <span class="line" aria-hidden="true"></span>
  <span class="grip" aria-hidden="true"></span>
  <span class="hint" aria-hidden="true">{$t('detail.splitHint')}</span>
</div>

<style>
  /* No width of its own: an 11 px hit area centred on the list's 1 px
     border, over both sides. */
  .split-divider {
    flex: none; position: relative; width: 0; z-index: 3; outline: none;
  }
  .split-divider::before {
    content: ''; position: absolute; top: 0; bottom: 0; left: -6px; width: 11px; cursor: col-resize;
  }
  .line {
    position: absolute; top: 0; bottom: 0; left: -2px; width: 3px; border-radius: 2px;
    background: var(--ring-accent); opacity: 0; transition: opacity 120ms ease; pointer-events: none;
  }
  .grip {
    position: absolute; top: 50%; left: -4px; width: 7px; height: 26px; margin-top: -13px; border-radius: 4px;
    background: var(--ring-accent); opacity: 0; transition: opacity 120ms ease; pointer-events: none;
    background-image: radial-gradient(circle, var(--bg-base) 1px, transparent 1.6px);
    background-size: 7px 6px; background-position: center 1px;
  }
  .hint {
    position: absolute; top: 50%; left: 10px; margin-top: 18px; padding: 2px 8px; border-radius: 999px;
    font-size: 11px; line-height: 16px; white-space: nowrap; color: var(--text-secondary);
    background: var(--bg-base); border: 1px solid var(--border); box-shadow: var(--card-shadow);
    opacity: 0; transition: opacity 120ms ease; pointer-events: none;
  }
  .split-divider:hover .line, .split-divider:focus-visible .line, .split-divider.dragging .line,
  .split-divider:hover .grip, .split-divider:focus-visible .grip, .split-divider.dragging .grip,
  .split-divider:hover .hint, .split-divider:focus-visible .hint, .split-divider.dragging .hint { opacity: 1; }
  @media (prefers-reduced-motion: reduce) {
    .line, .grip, .hint { transition: none; }
  }
</style>

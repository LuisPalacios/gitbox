<script lang="ts">
  // A divider between the History and its version detail (#574): beside it
  // (axis x, the detail's width counted from the container's right edge)
  // or under the graph (axis y, the graph's height counted from the top),
  // or under the list and the History (axis y from the bottom: the
  // detail's height, #580).
  // Dragging it, the arrow keys or a double-click change the size in
  // pixels; clamp keeps both sides their minimums in the container's size.
  import { onDestroy } from 'svelte';
  import { DIVIDER_STEP_PX } from '../versiondetail';

  // The size, as chosen; the caller shows it clamped.
  export let value: number;
  export let axis: 'x' | 'y';
  // Axis y only: the size is counted from the container's bottom edge.
  export let fromBottom = false;
  // The element both sides share.
  export let container: HTMLElement | undefined;
  export let clamp: (value: number, size: number) => number;
  // What a double-click restores.
  export let reset: number;
  export let label: string;
  // Saves a size the user settled on.
  export let onSave: (value: number) => void;

  const KEY_SAVE_DELAY = 400;

  let dragging = false;
  let dragStart = value;
  let keyTimer: ReturnType<typeof setTimeout> | undefined;

  function size(box: DOMRect | undefined): number {
    return box ? (axis === 'x' ? box.width : box.height) : 0;
  }
  function save(next: number) {
    clearTimeout(keyTimer);
    keyTimer = undefined;
    onSave(next);
  }
  function onPointerDown(event: PointerEvent) {
    if (event.button !== 0) return;
    event.preventDefault();
    (event.currentTarget as HTMLElement).setPointerCapture?.(event.pointerId);
    dragging = true;
    dragStart = value;
    document.body.style.cursor = axis === 'x' ? 'col-resize' : 'row-resize';
    document.body.style.userSelect = 'none';
  }
  function onPointerMove(event: PointerEvent) {
    if (!dragging) return;
    const box = container?.getBoundingClientRect();
    if (!box || !(size(box) > 0)) return;
    const y = fromBottom ? box.bottom - event.clientY : event.clientY - box.top;
    value = clamp(axis === 'x' ? box.right - event.clientX : y, size(box));
  }
  function endDrag(event: PointerEvent) {
    if (!dragging) return;
    dragging = false;
    (event.currentTarget as HTMLElement).releasePointerCapture?.(event.pointerId);
    document.body.style.cursor = '';
    document.body.style.userSelect = '';
    if (value !== dragStart) save(value);
  }
  function restore() {
    value = clamp(reset, size(container?.getBoundingClientRect()));
    save(reset);
  }
  function onKeyDown(event: KeyboardEvent) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    // The first key shrinks the size: the side it is counted from.
    const keys = axis === 'x' ? ['ArrowRight', 'ArrowLeft'] : fromBottom ? ['ArrowDown', 'ArrowUp'] : ['ArrowUp', 'ArrowDown'];
    const step = event.key === keys[0] ? -1 : event.key === keys[1] ? 1 : 0;
    if (!step) return;
    event.preventDefault();
    event.stopPropagation();
    const box = size(container?.getBoundingClientRect());
    value = clamp(clamp(value, box) + step * DIVIDER_STEP_PX, box);
    clearTimeout(keyTimer);
    keyTimer = setTimeout(() => save(value), KEY_SAVE_DELAY);
  }

  onDestroy(() => {
    if (keyTimer) save(value);
    if (dragging) {
      document.body.style.cursor = '';
      document.body.style.userSelect = '';
    }
  });
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex a11y_no_noninteractive_element_interactions (a focusable separator is a widget: ARIA gives it a value the keys move.) -->
<div class="pane-divider {axis}" class:dragging role="separator" tabindex="0"
  aria-orientation={axis === 'x' ? 'vertical' : 'horizontal'} aria-label={label} aria-valuenow={Math.round(value)}
  on:pointerdown={onPointerDown} on:pointermove={onPointerMove} on:pointerup={endDrag} on:pointercancel={endDrag}
  on:lostpointercapture={endDrag} on:dblclick={restore} on:keydown={onKeyDown}>
  <span class="line" aria-hidden="true"></span>
  <span class="grip" aria-hidden="true"></span>
</div>

<style>
  /* A 1 px rule with an 11 px hit area centred on it. */
  .pane-divider { flex: none; position: relative; z-index: 3; outline: none; background: var(--border); }
  .pane-divider.x { width: 1px; align-self: stretch; }
  .pane-divider.y { height: 1px; }
  .pane-divider::before { content: ''; position: absolute; }
  .pane-divider.x::before { top: 0; bottom: 0; left: -5px; width: 11px; cursor: col-resize; }
  .pane-divider.y::before { left: 0; right: 0; top: -5px; height: 11px; cursor: row-resize; }
  .line, .grip {
    position: absolute; border-radius: 2px; background: var(--ring-accent); opacity: 0;
    transition: opacity 120ms ease; pointer-events: none;
  }
  .x .line { top: 0; bottom: 0; left: -1px; width: 3px; }
  .y .line { left: 0; right: 0; top: -1px; height: 3px; }
  .grip { border-radius: 4px; background-image: radial-gradient(circle, var(--bg-base) 1px, transparent 1.6px); }
  .x .grip { top: 50%; left: -3px; width: 7px; height: 26px; margin-top: -13px; background-size: 7px 6px; background-position: center 1px; }
  .y .grip { left: 50%; top: -3px; height: 7px; width: 26px; margin-left: -13px; background-size: 6px 7px; background-position: 1px center; }
  .pane-divider:hover .line, .pane-divider:focus-visible .line, .pane-divider.dragging .line,
  .pane-divider:hover .grip, .pane-divider:focus-visible .grip, .pane-divider.dragging .grip { opacity: 1; }
  @media (prefers-reduced-motion: reduce) {
    .line, .grip { transition: none; }
  }
</style>

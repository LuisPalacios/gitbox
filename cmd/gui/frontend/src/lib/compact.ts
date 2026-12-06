// compactRows: just-in-time compaction of the clone list's rows (#569).
//
// Each clone row ends in one right-aligned block (badges, status segment,
// Pull, launchers). When that block is about to touch a clone's name, the
// whole list moves to the next compaction stage, every row alike: the
// stages are cumulative classes on the list (c1 … c5), and RepoRow and
// WorktreeRow style them. Stage 5 is the squeeze; past it the longest
// name loses a little text, and the list stops narrowing at --list-min.
//
// The stage depends only on the list's width and content: every check
// starts again from stage 0, so the same width always gives the same
// stage, with no flicker back and forth.
//
// Usage:
//   <div class="clones-list" use:compactRows>             (publishes --list-min)
//   <div class="clone-row" use:compactRows={{ publishMin: false }}>

export const MAX_STAGE = 5;
const STAGES = Array.from({ length: MAX_STAGE }, (_, i) => `c${i + 1}`);
// The rows and, in each, the name that must keep its text and the block
// that ends the row.
const ROWS = '.repo-row, .worktree-row';
// A worktree's path sits on its own line under the name, so it never
// competes for the row's width.
const NAME = '.repo-name, .worktree-row .name';
const END = '.row-end, .worktree-row > .launch-group';
// The cell that holds a clone's name and the agents' mark after it (#597).
const NAME_CELL = 'name-cell';
// The list's limits for --list-min, and what the longest name may lose at
// the minimum: about three characters, in em of the name's font.
export const LIST_MIN_FLOOR = 300;
export const LIST_MIN_CEIL = 560;
export const NAME_ALLOWANCE_EM = 1;
// The narrow-list rule (@container content (max-width: 620px)) changes the
// padding and indent, so the minimum is measured again when the list
// crosses it.
const NARROW_LIST = 620;

// pickStage returns the first stage, from 0, at which no row is pressed.
// applyAndCheck applies a stage and says whether any row is still pressed
// at it; it ends applied to the stage returned.
export function pickStage(applyAndCheck: (stage: number) => boolean, max = MAX_STAGE): number {
  for (let stage = 0; stage < max; stage++) {
    if (!applyAndCheck(stage)) return stage;
  }
  applyAndCheck(max);
  return max;
}

// One row's widths at full squeeze, in px.
export interface RowFit {
  listWidth: number;
  nameClient: number;   // the name's box
  nameText: number;     // the width of the name's whole text
  nameMin: number;      // the name's min-width
  endOver: number;      // how far the end block overflows its box
  allowance: number;    // what the name may lose at the minimum
}

// rowNeed is the list width at which a row fits with its name short by at
// most the allowance: what the list holds besides the name's box, plus the
// name's text less the allowance (never below its min-width), plus whatever
// the end block lacks.
export function rowNeed(r: RowFit): number {
  return r.listWidth - r.nameClient + Math.max(r.nameText - r.allowance, r.nameMin) + Math.max(0, r.endOver);
}

// listMin is the narrowest list for the rows given, within the limits.
export function listMin(rows: RowFit[], floor = LIST_MIN_FLOOR, ceil = LIST_MIN_CEIL): number {
  const need = rows.reduce((most, r) => Math.max(most, rowNeed(r)), 0);
  return Math.min(ceil, Math.max(floor, Math.ceil(need)));
}

// A row is pressed when its name is cut or its end block is squeezed.
function pressed(row: Element): boolean {
  const name = row.querySelector(NAME) as HTMLElement | null;
  const end = row.querySelector(END) as HTMLElement | null;
  if (name && name.scrollWidth > name.clientWidth + 0.5) return true;
  return !!end && end.scrollWidth > end.clientWidth + 0.5;
}

// The width of an element's text, whatever its box: scrollWidth never
// reads below the box, so a name with room to spare needs a Range.
function textWidth(el: HTMLElement): number {
  const range = document.createRange();
  range.selectNodeContents(el);
  const width = typeof range.getBoundingClientRect === 'function' ? range.getBoundingClientRect().width : 0;
  return width || el.scrollWidth;
}

function fit(row: Element, listWidth: number): RowFit | null {
  const name = row.querySelector(NAME) as HTMLElement | null;
  if (!name) return null;
  const end = row.querySelector(END) as HTMLElement | null;
  const style = getComputedStyle(name);
  // A name that shares its cell with the agents' mark (#597): the cell is
  // the name's box, and the mark and the gap add to the name's text.
  const cell = name.parentElement?.classList.contains(NAME_CELL) ? name.parentElement : null;
  let extra = 0;
  if (cell) {
    const others = [...cell.children].filter((c) => c !== name) as HTMLElement[];
    const gap = parseFloat(getComputedStyle(cell).columnGap) || 0;
    extra = others.reduce((w, c) => w + c.offsetWidth + gap, 0);
  }
  return {
    listWidth,
    nameClient: (cell ?? name).clientWidth,
    nameText: textWidth(name) + extra,
    nameMin: (parseFloat(style.minWidth) || 0) + extra,
    endOver: end ? end.scrollWidth - end.clientWidth : 0,
    allowance: NAME_ALLOWANCE_EM * (parseFloat(style.fontSize) || 13),
  };
}

export function compactRows(node: HTMLElement, param: { publishMin?: boolean } = {}) {
  let publishMin = param.publishMin ?? true;
  let frame = 0;
  // The minimum is measured again only when the rows change or the list
  // crosses the narrow-list width, not on every resize.
  let minDirty = true;
  let narrow: boolean | null = null;
  node.classList.add('compact-rows');

  const apply = (stage: number) => {
    STAGES.forEach((cls, i) => node.classList.toggle(cls, i < stage));
  };

  const run = () => {
    frame = 0;
    const width = node.clientWidth;
    if (!width) return; // hidden: nothing to measure
    const rows = [...node.querySelectorAll(ROWS)];
    const stage = pickStage((s) => { apply(s); return rows.some(pressed); });
    const nowNarrow = width <= NARROW_LIST;
    if (nowNarrow !== narrow) { narrow = nowNarrow; minDirty = true; }
    if (publishMin && minDirty && node.parentElement) {
      minDirty = false;
      // Measured at full squeeze, then back to the stage, in this frame.
      if (stage < MAX_STAGE) apply(MAX_STAGE);
      const fits = rows.map((row) => fit(row, width)).filter((f): f is RowFit => !!f);
      if (stage < MAX_STAGE) apply(stage);
      node.parentElement.style.setProperty('--list-min', `${listMin(fits)}px`);
    }
  };

  const schedule = () => {
    if (!frame) frame = requestAnimationFrame(run);
  };
  let alive = true;
  const changed = () => { if (!alive) return; minDirty = true; schedule(); };

  const resize = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(schedule);
  resize?.observe(node);
  const rows = typeof MutationObserver === 'undefined' ? null : new MutationObserver(changed);
  rows?.observe(node, { childList: true, subtree: true, characterData: true });
  // A font that arrives late (emoji, the segment's monospace) changes the
  // widths without a resize.
  const fonts = typeof document !== 'undefined' ? document.fonts : undefined;
  fonts?.addEventListener?.('loadingdone', changed);
  fonts?.ready?.then(changed);
  changed();

  return {
    update(next: { publishMin?: boolean } = {}) {
      publishMin = next.publishMin ?? true;
      changed();
    },
    destroy() {
      alive = false;
      if (frame) cancelAnimationFrame(frame);
      resize?.disconnect();
      rows?.disconnect();
      fonts?.removeEventListener?.('loadingdone', changed);
      node.classList.remove('compact-rows', ...STAGES);
      if (publishMin) node.parentElement?.style.removeProperty('--list-min');
    },
  };
}

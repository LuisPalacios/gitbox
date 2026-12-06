// The state colours, from GitHub's Primer palette, for each theme. Code
// that needs a hex value (a status dot, an alpha suffix, an SVG stroke)
// reads it here; CSS reads the same values as --state-* tokens in
// style.css. lib/css-colors.test.mjs keeps the two in step.
//
// - success: up to date, a check that works.
// - accent: ahead, work in progress, information.
// - done: behind, something to bring in.
// - severe: unsaved changes, a warning.
// - attention: something to look at before going on.
// - danger: a conflict, an error, an offline server.
// - muted: no status yet, nothing to report.

export type StateTone = 'success' | 'accent' | 'done' | 'severe' | 'attention' | 'danger' | 'muted';

export const PALETTE: Record<'light' | 'dark', Record<StateTone, string>> = {
  light: {
    success: '#1a7f37', accent: '#0969da', done: '#8250df',
    severe: '#bc4c00', attention: '#9a6700', danger: '#d1242f', muted: '#59636e',
  },
  dark: {
    success: '#3fb950', accent: '#4493f8', done: '#ab7df8',
    severe: '#db6d28', attention: '#d29922', danger: '#f85149', muted: '#9198a1',
  },
};

// The solid fills behind white text (Primer's emphasis tones): darker
// than the state colours, so the label stays readable in both themes.
export type FillTone = 'accent' | 'success' | 'attention' | 'danger';

export const FILLS: Record<'light' | 'dark', Record<FillTone, string>> = {
  light: { accent: '#0969da', success: '#1f883d', attention: '#9a6700', danger: '#cf222e' },
  dark: { accent: '#1f6feb', success: '#238636', attention: '#9e6a03', danger: '#da3633' },
};

// tone gives a state colour for the theme; any theme but light is dark.
export function tone(name: StateTone, theme: string): string {
  return PALETTE[theme === 'light' ? 'light' : 'dark'][name];
}

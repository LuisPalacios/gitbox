// The AI tools a row or menu offers, and the quick one (#608). The config's
// global.ai_harnesses keeps every tool, including the ones the sync flagged
// missing and the ones the user hid; only the installed, visible ones reach
// rows and menus. The entry marked default comes first and is the quick
// tool; with no visible installed default, the first visible installed tool
// is, as before default existed. The order of the list in gitbox.json never
// picks it: the background sync re-applies the catalog order.
//
// Desktop apps (kind "desktop", #611) launch on this computer only (#612):
// a remote window drops them, so it neither lists nor starts one.

export interface AITool {
  missing?: boolean;
  hidden?: boolean;
  default?: boolean;
  kind?: string;
}

// isDesktopApp tells an AI desktop app from a command-line tool.
export function isDesktopApp(tool: AITool): boolean {
  return tool.kind === 'desktop';
}

// launchableAITools returns the installed, visible tools with the default
// first and the rest in their config order. remote drops desktop apps.
export function launchableAITools<T extends AITool>(list: readonly T[] | null | undefined, remote = false): T[] {
  const visible = (list || []).filter((h) => !h.missing && !h.hidden && !(remote && isDesktopApp(h)));
  const i = visible.findIndex((h) => h.default);
  if (i <= 0) return visible;
  return [visible[i], ...visible.slice(0, i), ...visible.slice(i + 1)];
}

// quickAITool is the tool of a row's quick button and the launcher's
// primary entry: the first of launchableAITools, or null when none is left.
export function quickAITool<T extends AITool>(list: readonly T[] | null | undefined, remote = false): T | null {
  return launchableAITools(list, remote)[0] || null;
}

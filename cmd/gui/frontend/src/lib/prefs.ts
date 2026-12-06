// The Preferences page (#475): its sections, their groups and the options
// of each, in the order the page and its index show them. The ids are
// stable; labels, help texts and titles are catalog keys. Search, the
// index and the tests read this list, so an option exists in one place.
import { AWAY_AFTER_NO_INPUT_MS } from './away';
import type { Vars } from './i18n';

export interface PrefOption {
  id: string;
  label: string;
  help: string;
  helpVars?: Vars;
  // Extra words, in English and Spanish, that find the option.
  keywords?: string[];
}

export interface PrefGroup {
  id: string;
  title: string;
  options: PrefOption[];
}

export interface PrefSection {
  // 'session' holds the preferences of the session on screen: its title
  // reads "This computer" locally and names the host in a remote session.
  id: 'general' | 'session' | 'tools' | 'about';
  title: string;
  groups: PrefGroup[];
}

const option = (id: string, label: string, keywords: string[] = [], helpVars?: Vars): PrefOption =>
  ({ id, label, help: `prefs.help.${id}`, keywords, helpVars });

export const PREF_SECTIONS: PrefSection[] = [
  {
    id: 'general', title: 'prefs.section.general', groups: [
      { id: 'appearance', title: 'prefs.group.appearance', options: [
        option('language', 'settings.language', ['english', 'español', 'idioma']),
        option('theme', 'settings.theme', ['dark', 'light', 'oscuro', 'claro', 'color']),
        option('sessionView', 'settings.sessionView', ['tabs', 'pill', 'pestañas', 'píldora', 'remote']),
        option('cloneLayout', 'settings.cloneLayout', ['split', 'page', 'inline', 'layout', 'dividida', 'página', 'disposición', 'clon']),
        option('historyDetail', 'settings.historyDetail', ['history', 'version', 'commit', 'right', 'below', 'full', 'width', 'historial', 'versión', 'derecha', 'debajo', 'ancho', 'completo']),
      ] },
      { id: 'startup', title: 'prefs.group.startup', options: [
        option('runAtStartup', 'settings.runAtStartup', ['login', 'autostart', 'inicio']),
      ] },
    ],
  },
  {
    id: 'session', title: 'prefs.section.session', groups: [
      { id: 'configuration', title: 'prefs.group.configuration', options: [
        option('configFile', 'settings.config', ['gitbox.json', 'editor', 'file', 'archivo']),
        option('fleetRecipe', 'recipe.title', ['export', 'import', 'receta', 'exportar', 'importar']),
      ] },
      { id: 'clones', title: 'prefs.group.clones', options: [
        option('roots', 'settings.roots', ['folder', 'carpeta', 'raíz', 'nested']),
      ] },
      { id: 'updates', title: 'prefs.group.updates', options: [
        option('quickCheck', 'settings.periodicStatus', ['fetch', 'periodic', 'interval', 'sync', 'periódica']),
        option('maxFetchAge', 'settings.maxFetchAge', ['fetch', 'prune', 'full']),
        option('idleSweep', 'settings.idleSweep', ['fetch', 'idle', 'background', 'away', 'inactivo'], { n: AWAY_AFTER_NO_INPUT_MS / 60_000 }),
        option('pullPlan', 'settings.showPullPlan', ['pull', 'plan', 'confirm']),
      ] },
      { id: 'pullRequests', title: 'prefs.group.pullRequests', options: [
        option('prBadges', 'settings.prReviews', ['pr', 'pull request', 'review', 'badge', 'revisión']),
        option('includeDrafts', 'settings.includeDrafts', ['pr', 'draft', 'borrador']),
      ] },
      { id: 'globalGit', title: 'prefs.group.globalGit', options: [
        option('globalGitignore', 'settings.globalGitignore', ['.gitignore_global', 'ignore', '.DS_Store']),
      ] },
    ],
  },
  {
    id: 'tools', title: 'prefs.section.tools', groups: [
      { id: 'terminals', title: 'prefs.group.terminals', options: [
        option('terminals', 'settings.terminals', ['terminal', 'shell', 'profile', 'console', 'perfil']),
      ] },
      { id: 'aiTools', title: 'prefs.group.aiTools', options: [
        option('aiTools', 'settings.aiTools', ['ai', 'agent', 'harness', 'claude', 'codex', 'gemini', 'ia', 'agente']),
      ] },
      { id: 'diagnostics', title: 'prefs.group.diagnostics', options: [
        option('systemCheck', 'settings.systemCheck', ['doctor', 'tools', 'export', 'diagnostics', 'health', 'herramientas', 'diagnóstico']),
      ] },
    ],
  },
  {
    id: 'about', title: 'prefs.section.about', groups: [
      { id: 'about', title: 'prefs.group.about', options: [
        option('version', 'settings.version', ['release', 'build', 'versión']),
        option('author', 'settings.author', ['github', 'source', 'autor']),
      ] },
    ],
  },
];

// fold lowercases text and drops its accents, so "configuracion" finds
// "Configuración".
export function fold(text: string): string {
  return text.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase();
}

// optionMatches reports whether a search query finds the option: by its
// label, help text, keywords, or the title of its group or section, as the
// texts read in the current language.
export function optionMatches(
  query: string, section: PrefSection, group: PrefGroup, opt: PrefOption,
  text: (key: string, vars?: Vars) => string,
): boolean {
  const q = fold(query.trim());
  if (!q) return true;
  const haystack = [
    text(opt.label), text(opt.help, opt.helpVars), text(group.title), text(section.title), ...(opt.keywords ?? []),
  ].map(fold).join('\n');
  return haystack.includes(q);
}

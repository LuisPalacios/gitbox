<script lang="ts">
  // UIIcon — the app's single-colour icons and status marks (top bar, rows,
  // menus, sidebar, badges). Every small picture the app shows is one of
  // these, never an emoji or symbol character, so it looks the same on every
  // OS whatever fonts are installed (#619). The art lives in assets/svg/ui/
  // (24×24 viewBox, artwork inside the 18×18 guide box 3,3 → 21,21, one
  // stroke weight) and reaches the app through the build
  // (vite-plugin-icons.ts), recoloured to currentColor so it follows the
  // light / dark theme. `inline` sits the icon on a line of text instead of
  // in a flex box.
  import { ui } from 'virtual:icons';

  export let name: string;
  export let size: number = 18;
  export let inline: boolean = false;
</script>

<span class="ui-icon" class:inline data-icon={name} style="width: {size}px; height: {size}px" aria-hidden="true">{@html ui[name] || ''}</span>

<style>
  .ui-icon { display: block; flex-shrink: 0; }
  .ui-icon.inline { display: inline-block; vertical-align: -0.15em; }
  .ui-icon :global(svg) { display: block; width: 100%; height: 100%; }
</style>

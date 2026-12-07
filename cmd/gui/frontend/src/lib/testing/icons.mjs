// Readable text for nodes that draw UI icons (#619): every icon becomes its
// name in brackets, so a test can say "( main [arrow-up]1 )" where the app
// shows an SVG arrow.
export function iconText(node) {
  if (node.dataset?.icon) return `[${node.dataset.icon}]`
  const copy = node.cloneNode(true)
  for (const icon of copy.querySelectorAll('[data-icon]')) icon.replaceWith(`[${icon.dataset.icon}]`)
  return copy.textContent
}

// A hover help's key line (lib/hint.ts) as "[icon] word" or "mark word"
// entries joined by two spaces.
export function hintKeys(card) {
  const line = card.querySelector('.gitbox-hint-keys')
  if (!line) return ''
  return [...line.children].map((key) => `${iconText(key.firstChild)} ${key.lastChild.textContent}`).join('  ')
}

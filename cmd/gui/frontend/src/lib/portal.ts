// portal moves an element into another one while it lives (#580): the
// History's version detail into the dock under the list and the History.
// The element keeps its component's styles and events; it leaves the
// target when its block goes. Use it on the only element of its block.
export function portal(node: HTMLElement, target: HTMLElement | null | undefined) {
  const move = (to: HTMLElement | null | undefined) => {
    if (to && node.parentNode !== to) to.appendChild(node);
  };
  move(target);
  return { update: move, destroy: () => node.remove() };
}

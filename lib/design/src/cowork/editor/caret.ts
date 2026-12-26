// Caret positions in an editable element, counted in characters of its
// text so they survive the marks (b, i, s, code) around them.

const textNodes = (el: HTMLElement) => {
  const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  const nodes: Text[] = [];
  while (walker.nextNode()) nodes.push(walker.currentNode as Text);
  return nodes;
};

// How many characters of the element stand before a point in it.
export function offsetIn(el: HTMLElement, node: Node, offset: number): number {
  const before = document.createRange();
  before.selectNodeContents(el);
  before.setEnd(node, offset);
  return before.toString().length;
}

export function caretOffset(el: HTMLElement): number {
  const sel = getSelection();
  if (!sel || !sel.rangeCount) return 0;
  const range = sel.getRangeAt(0);
  if (!el.contains(range.startContainer)) return 0;
  return offsetIn(el, range.startContainer, range.startOffset);
}

export const textLength = (el: HTMLElement) => (el.textContent ?? "").length;

export const collapsed = () => getSelection()?.isCollapsed ?? true;

// The DOM point a character offset falls on.
function pointAt(el: HTMLElement, offset: number): [Node, number] {
  let left = offset;
  for (const node of textNodes(el)) {
    if (left <= node.length) {
      // Nothing is written inside a chip: the caret goes beside it.
      const chip = node.parentElement?.closest("[data-chip]");
      if (!chip?.parentNode || !el.contains(chip)) return [node, left];
      const at = [...chip.parentNode.childNodes].indexOf(chip);
      return [chip.parentNode, left ? at + 1 : at];
    }
    left -= node.length;
  }
  return [el, el.childNodes.length];
}

export function placeCaret(el: HTMLElement, at: number | "start" | "end") {
  el.focus();
  const sel = getSelection();
  if (!sel) return;
  const range = document.createRange();
  if (at === "start") {
    range.selectNodeContents(el);
    range.collapse(true);
  } else if (at === "end") {
    range.selectNodeContents(el);
    range.collapse(false);
  } else {
    const [node, offset] = pointAt(el, at);
    range.setStart(node, offset);
    range.collapse(true);
  }
  sel.removeAllRanges();
  sel.addRange(range);
}

// The place in the words under a point of the screen.
export function caretPointAt(x: number, y: number) {
  const spot = document.caretPositionFromPoint?.(x, y);
  if (spot) return { node: spot.offsetNode, offset: spot.offset };
  const range = document.caretRangeFromPoint?.(x, y);
  return range
    ? { node: range.startContainer, offset: range.startOffset }
    : null;
}

// Whether the end of the selection that moves is in the first (-1) or
// the last (1) row that the element's words are drawn in.
export function focusAtEdge(el: HTMLElement, by: -1 | 1): boolean {
  const sel = getSelection();
  if (!sel?.focusNode || !el.contains(sel.focusNode)) return false;
  const at = document.createRange();
  at.setStart(sel.focusNode, sel.focusOffset);
  const row = at.getClientRects()[0];
  // An empty line has no row to be in.
  if (!row) return true;
  const box = el.getBoundingClientRect();
  return by < 0
    ? row.top - row.height / 2 < box.top
    : row.bottom + row.height / 2 > box.bottom;
}

export function rangeOf(el: HTMLElement, start: number, end: number) {
  const range = document.createRange();
  const [sNode, sOffset] = pointAt(el, start);
  const [eNode, eOffset] = pointAt(el, end);
  range.setStart(sNode, sOffset);
  range.setEnd(eNode, eOffset);
  return range;
}

// The element's HTML split at the caret: what stays and what moves to
// a new line.
export function splitAtCaret(el: HTMLElement): [string, string] {
  const sel = getSelection();
  if (!sel || !sel.rangeCount) return [el.innerHTML, ""];
  const range = sel.getRangeAt(0);
  range.deleteContents();
  const tail = document.createRange();
  tail.selectNodeContents(el);
  tail.setStart(range.startContainer, range.startOffset);
  const holder = document.createElement("div");
  holder.appendChild(tail.extractContents());
  return [clean(el.innerHTML), clean(holder.innerHTML)];
}

// What an emptied editable leaves behind reads as nothing.
export const clean = (html: string) =>
  html === "<br>" || html === "<br/>" ? "" : html;

export function caretRect(): DOMRect | null {
  const sel = getSelection();
  if (!sel || !sel.rangeCount) return null;
  const range = sel.getRangeAt(0).cloneRange();
  range.collapse(true);
  const rect = range.getClientRects()[0];
  if (rect) return rect;
  const from = range.startContainer;
  const host = from instanceof Element ? from : from.parentElement;
  return host?.getBoundingClientRect() ?? null;
}

export const escapeHtml = (text: string) =>
  text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

// Where a link in a line may point: a page of this Cowork, or the web
// and mail. Anything else, a script above all, is refused.
export const safeHref = (href: string) =>
  /^(#\/p\/[\w%.~!'()*-]+|https?:\/\/\S+|mailto:\S+)$/.test(href);

// Where the focus and the caret are now, to give back when a window
// that took them closes. A menu's item is gone by then, so the focus
// goes to what the caller names instead: the button that held the menu.
export function holdFocus(instead?: () => HTMLElement | null) {
  const from = document.activeElement;
  const selection = getSelection();
  const range = selection?.rangeCount
    ? selection.getRangeAt(0).cloneRange()
    : null;
  return () => {
    const kept =
      from instanceof HTMLElement &&
      from !== document.body &&
      !from.closest("[role=menu]") &&
      document.contains(from)
        ? from
        : null;
    const to = kept ?? instead?.() ?? null;
    if (!to) return;
    to.focus();
    if (document.activeElement !== to) instead?.()?.focus();
    if (
      kept?.isContentEditable &&
      range &&
      kept.contains(range.startContainer)
    ) {
      selection?.removeAllRanges();
      selection?.addRange(range);
    }
  };
}

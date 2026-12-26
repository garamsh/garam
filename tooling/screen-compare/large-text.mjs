// Doubles a page's text, as a reader's text-only zoom does, and names
// the pairs it breaks.
import { locate } from "./measure.mjs";

/** Sets every element's font and line height to twice what it was. */
export async function enlarge(page) {
  await page.evaluate(() => {
    // Read all before writing any, or a child would be doubled twice.
    const sizes = [...document.querySelectorAll("body, body *")].map((at) => {
      const style = getComputedStyle(at);
      return [at, style.fontSize, style.lineHeight];
    });
    for (const [at, size, line] of sizes) {
      if (!at.style) continue;
      at.style.setProperty(
        "font-size",
        `${parseFloat(size) * 2}px`,
        "important",
      );
      if (line !== "normal")
        at.style.setProperty(
          "line-height",
          `${parseFloat(line) * 2}px`,
          "important",
        );
    }
  });
}

// Runs in the page: whether text in or around element is cut off, and
// the boxes its text takes.
function inspect(element) {
  const cuts = (at) => {
    const style = getComputedStyle(at);
    return {
      x: ["hidden", "clip"].includes(style.overflowX),
      y: ["hidden", "clip"].includes(style.overflowY),
    };
  };
  const boxes = [];
  const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (!node.textContent.trim()) continue;
    const range = document.createRange();
    range.selectNodeContents(node);
    boxes.push(...range.getClientRects());
  }
  let clipped = [element, ...element.querySelectorAll("*")].some((at) => {
    const cut = cuts(at);
    return (
      (cut.x && at.scrollWidth > at.clientWidth + 1) ||
      (cut.y && at.scrollHeight > at.clientHeight + 1)
    );
  });
  for (let at = element.parentElement; at; at = at.parentElement) {
    if (at === document.body || at === document.documentElement) break;
    const cut = cuts(at);
    const hold = at.getBoundingClientRect();
    clipped ||= boxes.some(
      (b) =>
        (cut.x && (b.right > hold.right + 1 || b.left < hold.left - 1)) ||
        (cut.y && (b.bottom > hold.bottom + 1 || b.top < hold.top - 1)),
    );
  }
  return {
    clipped,
    boxes: boxes.map(({ left, top, right, bottom }) => ({
      left,
      top,
      right,
      bottom,
    })),
  };
}

// Text touching by a hair is not an overlap a reader sees.
const overlaps = (a, b) =>
  Math.min(a.right, b.right) - Math.max(a.left, b.left) > 1 &&
  Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 3;

/** A row for each pair cut off, and each two pairs whose text overlaps. */
export async function trouble(page, pairs) {
  const read = [];
  for (const { name, screen } of pairs) {
    const found = locate(page, screen);
    if ((await found.count()) !== 1) continue;
    const handle = await found.elementHandle();
    read.push({ name, handle, ...(await handle.evaluate(inspect)) });
  }
  const rows = read
    .filter((one) => one.clipped)
    .map((one) => ({ pair: one.name, trouble: "clipped" }));
  for (const [i, a] of read.entries())
    for (const b of read.slice(i + 1)) {
      const nested = await a.handle.evaluate(
        (x, y) => x.contains(y) || y.contains(x),
        b.handle,
      );
      if (!nested && a.boxes.some((x) => b.boxes.some((y) => overlaps(x, y))))
        rows.push({ pair: a.name, trouble: `overlaps ${b.name}` });
    }
  return rows;
}

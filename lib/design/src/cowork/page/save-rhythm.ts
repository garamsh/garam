import type { Block, BlockType, Page } from "../port/model";
import type { Change } from "./rebase";

// Typing is sent once the person stops for SAVE_PAUSE, and every
// SAVE_WITHIN where they do not stop. All else is sent as it is made.
export const SAVE_PAUSE = 1000;
export const SAVE_WITHIN = 5000;
// Where someone else has their caret in the page, they are not made to
// wait for it.
export const SAVE_TOGETHER = 300;
// A write still out after this long is said to be going on.
export const SAVING_AFTER = 2000;

// The lines a person makes by typing and breaking lines. Any other one
// is made whole by a command.
const TYPED: ReadonlySet<BlockType> = new Set([
  "p",
  "h1",
  "h2",
  "h3",
  "bullet",
  "number",
  "todo",
  "quote",
  "note",
]);

// What of a line typing does not change.
const APART = new Set(["text", "rows", "by", "writing", "source", "task"]);
const rest = (b: Block) =>
  JSON.stringify(
    Object.entries(b)
      .filter(([key, value]) => !APART.has(key) && value !== undefined)
      .sort(([a], [b]) => (a < b ? -1 : 1)),
  );

// Whether `change` to the page is typing, which may wait: words in its
// title or its lines, and the one line that a keystroke adds or takes
// away. A box ticked, a line turned into another kind or moved, and
// anything a command puts in, several lines at once among them, are
// done at once.
export function typing(now: Page, change: Change): boolean {
  const next = change.blocks;
  if (!next) return true;
  const was = new Map(now.blocks.map((b) => [b.id, b]));
  const stays = new Set(next.map((b) => b.id));
  const order = now.blocks.filter((b) => stays.has(b.id)).map((b) => b.id);
  // A keystroke makes one line or unmakes one.
  const added = next.filter((b) => !was.has(b.id)).length;
  if (added + (now.blocks.length - order.length) > 1) return false;
  let at = 0;
  for (const block of next) {
    const before = was.get(block.id);
    if (!before) {
      if (!TYPED.has(block.type)) return false;
    } else if (order[at++] !== block.id || rest(before) !== rest(block)) {
      return false;
    }
  }
  return now.blocks.every((b) => stays.has(b.id) || TYPED.has(b.type));
}

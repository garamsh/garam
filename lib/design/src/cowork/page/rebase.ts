import type { Block, Page } from "../port/model";

// What a person's writing changes of a page: its title, its lines, or
// both.
export type Change = { title?: string; blocks?: Block[] };

// Where the person's change and another writer's change to the same
// page meet in one place: the title, or a line (null where it is gone).
export interface Conflict {
  title?: { mine: string; theirs: string };
  blocks: { id: string; mine: Block | null; theirs: Block | null }[];
}

export interface Rebased {
  conflict: Conflict | null;
  // The change to send over the fresh page: every part of the person's
  // change that does not meet another's, and for each part that does,
  // the person's words or the other's by `keep`.
  take: (keep: "mine" | "theirs") => Change;
}

// A line's words in one string, so two lines compare by what they hold
// and not by the order their keys were written in.
const stable = (v: unknown): string =>
  JSON.stringify(v, (_k, x: unknown) =>
    x && typeof x === "object" && !Array.isArray(x)
      ? Object.fromEntries(
          Object.entries(x).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)),
        )
      : x,
  );
const same = (a: Block | null, b: Block | null) =>
  a === b || (a !== null && b !== null && stable(a) === stable(b));

// Puts the person's change, made over `base`, onto `fresh`, the page as
// another writer has since left it, a line at a time: a line only one
// of them changed takes that change; a line both changed in different
// ways is a conflict, and is not decided here.
export function rebase(base: Page, change: Change, fresh: Page): Rebased {
  const title =
    change.title !== undefined &&
    fresh.title !== base.title &&
    fresh.title !== change.title
      ? { mine: change.title, theirs: fresh.title }
      : undefined;

  const was = new Map(base.blocks.map((b) => [b.id, b]));
  const mine = change.blocks && new Map(change.blocks.map((b) => [b.id, b]));
  const theirs = new Map(fresh.blocks.map((b) => [b.id, b]));
  const clash: Conflict["blocks"] = [];

  const pick = (id: string, keep: "mine" | "theirs"): Block | null => {
    const b = was.get(id) ?? null;
    const m = mine?.get(id) ?? null;
    const t = theirs.get(id) ?? null;
    if (!mine || same(b, m)) return t;
    if (same(b, t) || same(m, t)) return m;
    if (keep === "theirs" && !clash.some((c) => c.id === id))
      clash.push({ id, mine: m, theirs: t });
    return keep === "mine" ? m : t;
  };

  const merge = (keep: "mine" | "theirs"): Block[] => {
    const out: Block[] = [];
    for (const b of fresh.blocks) {
      const x = pick(b.id, keep);
      if (x) out.push(x);
    }
    // The person's lines the other writer's page does not hold: added
    // by them, or taken out by the other writer.
    const order = change.blocks ?? [];
    order.forEach((b, i) => {
      if (theirs.has(b.id)) return;
      const x = pick(b.id, keep);
      if (!x) return;
      let at = 0;
      for (let j = i - 1; j >= 0; j--) {
        const k = out.findIndex((y) => y.id === order[j].id);
        if (k >= 0) {
          at = k + 1;
          break;
        }
      }
      out.splice(at, 0, x);
    });
    return out;
  };

  // Merging for the other writer's words meets every conflict once.
  merge("theirs");

  const take = (keep: "mine" | "theirs"): Change => {
    const out: Change = {};
    if (change.title !== undefined) {
      const t = title && keep === "theirs" ? title.theirs : change.title;
      if (t !== fresh.title) out.title = t;
    }
    if (change.blocks) {
      const blocks = merge(keep);
      if (stable(blocks) !== stable(fresh.blocks)) out.blocks = blocks;
    }
    return out;
  };
  const conflict = title || clash.length ? { title, blocks: clash } : null;
  return { conflict, take };
}

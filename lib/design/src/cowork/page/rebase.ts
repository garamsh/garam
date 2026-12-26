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

// What a line says, in one string, so two lines compare by that and not
// by the order their keys were written in. Who wrote it, who is writing
// it, how it was read and whether it names a task are not what it says.
const APART = new Set(["by", "writing", "source", "task"]);
const said = (b: Block): string =>
  JSON.stringify(b, (k, x: unknown) =>
    APART.has(k)
      ? undefined
      : x && typeof x === "object" && !Array.isArray(x)
        ? Object.fromEntries(
            Object.entries(x).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)),
          )
        : x,
  );
const same = (a: Block | null, b: Block | null) =>
  a === b || (a !== null && b !== null && said(a) === said(b));
export const sameLines = (a: Block[], b: Block[]) =>
  a.length === b.length && a.every((x, i) => same(x, b[i]));

// The lines a writer moved: of those both orders hold, the ones outside
// a longest run that kept its order.
function movedLines(before: Block[], after: Block[]): Set<string> {
  const place = new Map(before.map((b, i) => [b.id, i]));
  const kept = after.filter((b) => place.has(b.id)).map((b) => b.id);
  const at = (id: string) => place.get(id)!;
  // The last line of the best run of each length, and what each line
  // follows in its run.
  const ends: string[] = [];
  const follows = new Map<string, string | undefined>();
  for (const id of kept) {
    let low = 0;
    let high = ends.length;
    while (low < high) {
      const middle = (low + high) >> 1;
      if (at(ends[middle]) < at(id)) low = middle + 1;
      else high = middle;
    }
    follows.set(id, ends[low - 1]);
    ends[low] = id;
  }
  const moved = new Set(kept);
  for (let id = ends.at(-1); id !== undefined; id = follows.get(id))
    moved.delete(id);
  return moved;
}

type Text = Pick<Page, "title" | "blocks">;

// Puts the person's change, made over `base`, onto `fresh`, the page as
// another writer has since left it, a line at a time and by the lines'
// IDs: a line only one of them changed takes that change, a line only
// one of them moved goes where they put it, and a line both changed in
// different ways is a conflict, and is not decided here. A line both
// moved goes where the person put it.
export function rebase(base: Text, change: Change, fresh: Text): Rebased {
  const title =
    change.title !== undefined &&
    fresh.title !== base.title &&
    fresh.title !== change.title
      ? { mine: change.title, theirs: fresh.title }
      : undefined;

  const was = new Map(base.blocks.map((b) => [b.id, b]));
  const mine = change.blocks && new Map(change.blocks.map((b) => [b.id, b]));
  const theirs = new Map(fresh.blocks.map((b) => [b.id, b]));
  const moved = movedLines(base.blocks, change.blocks ?? base.blocks);
  const clash: Conflict["blocks"] = [];

  const pick = (id: string, keep: "mine" | "theirs"): Block | null => {
    const b = was.get(id) ?? null;
    const m = mine?.get(id) ?? null;
    const t = theirs.get(id) ?? null;
    if (!mine || same(b, m) || same(m, t)) return t;
    if (same(b, t)) return m;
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
    // The person's lines that do not stand where the other's page has
    // them, each after the nearest line above it in the person's order:
    // the lines they moved, and those the other's page does not hold,
    // which the person added or the other writer took out.
    const order = change.blocks ?? [];
    order.forEach((b, i) => {
      if (theirs.has(b.id) && !moved.has(b.id)) return;
      const x = pick(b.id, keep);
      const now = out.findIndex((y) => y.id === b.id);
      if (now >= 0) out.splice(now, 1);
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
      if (!sameLines(blocks, fresh.blocks)) out.blocks = blocks;
    }
    return out;
  };
  const conflict = title || clash.length ? { title, blocks: clash } : null;
  return { conflict, take };
}

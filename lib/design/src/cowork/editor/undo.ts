import type { Block, Page, Pages } from "../port/model";

// One change, as Ctrl+Z sees it: who made it and each page it touched,
// as the page stood before and after. A page that did not exist on one
// side was made or removed by the change.
export interface Step {
  by: string;
  merge?: string;
  at: number;
  pages: Record<string, { before?: Page; after?: Page }>;
}

const same = (a: unknown, b: unknown) =>
  JSON.stringify(a) === JSON.stringify(b);

// The pages a change altered between two states.
export function changedPages(before: Pages, after: Pages): Step["pages"] {
  const out: Step["pages"] = {};
  const ids = new Set([
    ...Object.keys(before.pages),
    ...Object.keys(after.pages),
  ]);
  for (const id of ids) {
    const a = before.pages[id];
    const b = after.pages[id];
    if (!same(a, b))
      out[id] = {
        before: a && structuredClone(a),
        after: b && structuredClone(b),
      };
  }
  return out;
}

// The lines of a page with one change taken back: lines the change
// added go, lines it altered or removed return as they were, and an
// order it changed returns. A line anyone else touched since stays as
// they left it: a bot's line the person had asked for is the bot's
// work now, and only its version takes it back.
function linesBack(now: Block[], want: Block[], had: Block[]): Block[] {
  const wanted = new Map(want.map((b) => [b.id, b]));
  const held = new Map(had.map((b) => [b.id, b]));
  const untouched = (b: Block) => same(b, held.get(b.id));
  let out = now
    .filter((b) => !(held.has(b.id) && !wanted.has(b.id) && untouched(b)))
    .map((b) =>
      wanted.has(b.id) &&
      held.has(b.id) &&
      !same(wanted.get(b.id), held.get(b.id)) &&
      untouched(b)
        ? structuredClone(wanted.get(b.id)!)
        : b,
    );
  want.forEach((b, i) => {
    if (held.has(b.id) || out.some((x) => x.id === b.id)) return;
    const prev = want
      .slice(0, i)
      .reverse()
      .find((x) => out.some((o) => o.id === x.id));
    const at = prev ? out.findIndex((o) => o.id === prev.id) + 1 : 0;
    out.splice(at, 0, structuredClone(b));
  });
  const order = want.filter((b) => held.has(b.id)).map((b) => b.id);
  const heldOrder = had.filter((b) => wanted.has(b.id)).map((b) => b.id);
  if (order.join() !== heldOrder.join()) {
    const rank = new Map(want.map((b, i) => [b.id, i]));
    const ranked = out
      .filter((b) => rank.has(b.id))
      .sort((a, b) => rank.get(a.id)! - rank.get(b.id)!);
    let k = 0;
    out = out.map((b) => (rank.has(b.id) ? ranked[k++] : b));
  }
  return out;
}

// A page with the difference between `had` and `want` set back to
// `want`, field by field, value by value and line by line, so changes
// others made since stay.
export function pageBack(now: Page, want: Page, had: Page): Page {
  const out = structuredClone(now) as Page & Record<string, unknown>;
  const keys = new Set([...Object.keys(want), ...Object.keys(had)]);
  for (const k of keys) {
    if (k === "blocks" || k === "values" || k === "valueBy") continue;
    const w = (want as unknown as Record<string, unknown>)[k];
    const h = (had as unknown as Record<string, unknown>)[k];
    if (!same(w, h)) {
      if (w === undefined) delete out[k];
      else out[k] = structuredClone(w);
    }
  }
  for (const m of ["values", "valueBy"] as const) {
    const all = new Set([...Object.keys(want[m]), ...Object.keys(had[m])]);
    for (const key of all)
      if (!same(want[m][key], had[m][key])) {
        if (want[m][key] === undefined) delete out[m][key];
        else
          (out[m] as Record<string, unknown>)[key] = structuredClone(
            want[m][key],
          );
      }
  }
  // A line known to be a task's by now stays one, so that an older one
  // brings no title of it back into the body.
  const tasks = new Set(
    [...now.blocks, ...had.blocks, ...want.blocks].flatMap((b) =>
      b.task && b.ref ? [b.ref] : [],
    ),
  );
  const stood = new Set(now.blocks.map((b) => b.id));
  out.blocks = linesBack(now.blocks, want.blocks, had.blocks).map((b) => {
    if (b.type !== "page" || b.task) return b;
    if (tasks.has(b.ref ?? "")) return { ...b, task: true };
    // One brought back is not written as it was read: nobody may have
    // asked yet whether it is a task. It takes the title the app has for
    // it, whose tree holds no task.
    return stood.has(b.id) ? b : { ...b, source: undefined };
  });
  return out;
}

// Applies a step to a state, backwards (undo) or forwards (redo).
export function applyStep<S extends Pages>(
  state: S,
  step: Step,
  back: boolean,
): S {
  const next = structuredClone(state);
  for (const [id, { before, after }] of Object.entries(step.pages)) {
    const want = back ? before : after;
    const had = back ? after : before;
    const now = next.pages[id];
    if (!want) delete next.pages[id];
    else if (!had || !now) next.pages[id] = structuredClone(want);
    else next.pages[id] = pageBack(now, want, had);
  }
  return next;
}

import type { Grant, Page, Role } from "../port/model";
import type { Team } from "../env/env";

// The pages a screen holds, by ID.
export type Pages = Record<string, Page>;

export const childrenOf = (pages: Pages, id: string | null) =>
  Object.values(pages)
    .filter((p) => p.parent === id && !p.trashed)
    .sort((a, b) => a.order - b.order);

// The pages above a page, the top one first.
export const ancestors = (pages: Pages, page: Page): Page[] => {
  const line: Page[] = [];
  let at = page.parent ? pages[page.parent] : undefined;
  while (at) {
    line.unshift(at);
    at = at.parent ? pages[at.parent] : undefined;
  }
  return line;
};

// Whether a page is below another, so a drag never drops a page into
// its own subtree.
export const isWithin = (pages: Pages, id: string, root: string) => {
  let at: Page | undefined = pages[id];
  while (at) {
    if (at.id === root) return true;
    at = at.parent ? pages[at.parent] : undefined;
  }
  return false;
};

// The pages below a page, all the way down.
export const below = (pages: Pages, id: string): number =>
  childrenOf(pages, id).reduce((n, c) => n + 1 + below(pages, c.id), 0);

// Whether a folder may stand under the page `id`, the top where null:
// not under a file, nor under a page garam keeps (ADR-0439 decision 6).
export const holdsFolder = (pages: Pages, id: string | null) => {
  const up = id ? pages[id] : undefined;
  return !up?.file && !up?.reserved;
};

// Where "Move…" may take a page: not under itself or what it holds, not
// under a file, and only where the person may write (ADR-0388
// decision 5). The top is offered apart from these.
export const moveTargets =
  (pages: Pages, id: string, mayWrite: (page: Page) => boolean) =>
  (page: Page) =>
    !page.file &&
    (!pages[id]?.folder || holdsFolder(pages, page.id)) &&
    !isWithin(pages, page.id, id) &&
    mayWrite(page);

// The grants a page goes by: its own, or the nearest above it that has
// any, with the page that set them.
export function grantsOf(
  pages: Pages,
  page: Page,
): { grants: Grant[]; from: Page | null } {
  let at: Page | undefined = page;
  while (at) {
    // A grant of one page alone is taken by none of the pages under it.
    let share: Grant[] | undefined = at.share;
    if (at !== page && share?.some((g) => g.pageOnly)) {
      share = share.filter((g) => !g.pageOnly);
      if (!share.length) share = undefined;
    }
    if (share || at.restricted || at.orgRole)
      return { grants: share ?? [], from: at };
    at = at.parent ? pages[at.parent] : undefined;
  }
  return { grants: [], from: null };
}

// The nearest page above that only those listed reach, which narrows
// this one whatever it holds of its own: what the app says of the page,
// or what a page above holds.
export function narrowedAbove(pages: Pages, page: Page): string | undefined {
  if (page.restrictedBy) return page.restrictedBy;
  let at = page.parent ? pages[page.parent] : undefined;
  while (at) {
    if (at.restricted) return at.id;
    if (at.restrictedBy) return at.restrictedBy;
    at = at.parent ? pages[at.parent] : undefined;
  }
  return undefined;
}

const RANK: Record<Role, number> = { view: 0, comment: 1, edit: 2, manage: 3 };

export const canEdit = (role: Role | null) =>
  role === "edit" || role === "manage";

// What someone may do with a page, as the screen can tell before the
// server answers: the owner manages everything; any other member,
// person or bot alike, takes the strongest grant naming them or a team
// they are in, and the organization's default where no page above says
// anything. The port's `roleOn` is what a person is held to; this is
// how a move shows whether it would change who may reach a page.
export function roleOf(
  pages: Pages,
  page: Page,
  who: string,
  rules: { owner: string; orgDefault: Role; teams: Team[] },
): Role | null {
  if (who === rules.owner) return "manage";
  const { grants, from } = grantsOf(pages, page);
  if (!from) return narrowedAbove(pages, page) ? null : rules.orgDefault;
  let best: Role | null =
    from.restricted || narrowedAbove(pages, page)
      ? null
      : (from.orgRole ?? rules.orgDefault);
  for (const g of grants) {
    const team = rules.teams.find((t) => t.id === g.who);
    if (g.who === who || team?.members.includes(who))
      if (!best || RANK[g.role] > RANK[best]) best = g.role;
  }
  return best;
}

// A folder goes nowhere that holds none.
const mayStand = (pages: Pages, id: string, parent: string | null) =>
  !pages[id]?.folder || holdsFolder(pages, parent);

// A row's four moves without a pointer (WCAG 2.5.7): up and down among
// its siblings, into the sibling above it, out beside its parent. The
// answer is where the page goes: under `parent`, before `before` (the
// last child where null); null where the move is not possible.
export type Place = "up" | "down" | "in" | "out";

export function placement(
  pages: Pages,
  p: Page,
  how: Place,
): { parent: string | null; before: string | null } | null {
  const siblings = childrenOf(pages, p.parent);
  const at = siblings.findIndex((x) => x.id === p.id);
  if (how === "up" && at > 0)
    return { parent: p.parent, before: siblings[at - 1].id };
  if (how === "down" && at < siblings.length - 1)
    return { parent: p.parent, before: siblings[at + 2]?.id ?? null };
  if (how === "in" && at > 0 && mayStand(pages, p.id, siblings[at - 1].id))
    return { parent: siblings[at - 1].id, before: null };
  if (how === "out" && p.parent) {
    const parent = pages[p.parent];
    if (!mayStand(pages, p.id, parent.parent)) return null;
    const above = childrenOf(pages, parent.parent);
    const next = above[above.findIndex((x) => x.id === parent.id) + 1];
    return { parent: parent.parent, before: next?.id ?? null };
  }
  return null;
}

// Where a page dropped on another goes: inside it, or before or after
// it among its siblings. Null where a page would land in itself.
export function dropPlacement(
  pages: Pages,
  dragging: string,
  target: Page,
  where: "before" | "inside" | "after",
): { parent: string | null; before: string | null } | null {
  if (dragging === target.id || isWithin(pages, target.id, dragging))
    return null;
  if (
    !mayStand(pages, dragging, where === "inside" ? target.id : target.parent)
  )
    return null;
  if (where === "inside") return { parent: target.id, before: null };
  const siblings = childrenOf(pages, target.parent);
  const at = siblings.findIndex((p) => p.id === target.id);
  const before =
    where === "before" ? target.id : (siblings[at + 1]?.id ?? null);
  return {
    parent: target.parent,
    before: before === dragging ? null : before,
  };
}

// Whether moving a page under another changes who may reach it: a page
// that keeps no access of its own takes it from the page it is put
// under, and any page leaves behind the narrowing of those above it.
export function moveChangesAccess(
  pages: Pages,
  id: string,
  parent: string | null,
  rules: { owner: string; orgDefault: Role; teams: Team[] },
  who: string[],
): boolean {
  const page = pages[id];
  if (!page || page.parent === parent) return false;
  // What the app said narrows it from above was said of where it was.
  const moved = {
    ...pages,
    [id]: { ...page, parent, restrictedBy: undefined },
  };
  return who.some(
    (w) => roleOf(pages, page, w, rules) !== roleOf(moved, moved[id], w, rules),
  );
}

// How many pages go to the trash with `id`: everything under it that is
// not there already.
export function countUnder(pages: Pages, id: string): number {
  return childrenOf(pages, id).reduce(
    (n, child) => n + 1 + countUnder(pages, child.id),
    0,
  );
}

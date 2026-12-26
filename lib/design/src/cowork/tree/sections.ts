import type { Page } from "../port/model";
import { childrenOf, isWithin, type Pages } from "./tree";

// How one person's menu stands (ADR-0439 decision 10): IDs of the
// folders at the top. It moves no page and nobody else sees it.
export interface MenuOrder {
  order: string[];
  collapsed: string[];
  hidden: string[];
}

export const EMPTY_MENU: MenuOrder = { order: [], collapsed: [], hidden: [] };

export const isSection = (p: Page) => p.parent === null && !!p.folder;

// The folders at the top in the person's order, those they have placed
// first and the rest as the space orders them, so a new folder stands
// last, above "Pages". An ID of a folder that is gone is passed over.
export function sectionsOf(pages: Pages, menu: MenuOrder): Page[] {
  const at = new Map(menu.order.map((id, i) => [id, i]));
  return childrenOf(pages, null)
    .filter(isSection)
    .sort(
      (a, b) =>
        (at.get(a.id) ?? menu.order.length) -
        (at.get(b.id) ?? menu.order.length),
    );
}

// Those drawn and those put away. A hidden folder is drawn while the
// page open is in it, so where one stands can be seen.
export function shownSections(
  pages: Pages,
  menu: MenuOrder,
  current: string | null,
): { shown: Page[]; hidden: Page[] } {
  const away = (p: Page) =>
    menu.hidden.includes(p.id) &&
    !(current && pages[current] && isWithin(pages, current, p.id));
  const all = sectionsOf(pages, menu);
  return {
    shown: all.filter((p) => !away(p)),
    hidden: all.filter(away),
  };
}

// The order with `id` put before `before`, last where null.
export function placeSection(
  ids: string[],
  id: string,
  before: string | null,
): string[] {
  const rest = ids.filter((x) => x !== id);
  const at = before ? rest.indexOf(before) : -1;
  return at < 0 ? [...rest, id] : [...rest.slice(0, at), id, ...rest.slice(at)];
}

export const MENU = ["chat", "documents", "bots", "inbox", "store"] as const;
export type MenuId = (typeof MENU)[number];

export const WIDTH = 248;
export const MIN_WIDTH = 200;
export const MAX_WIDTH = 360;
// A drag that ends left of this collapses the sidebar to its rail.
export const COLLAPSE_BELOW = 150;
export const WIDTH_STEP = 16;

// How one user left the sidebar.
export interface SidebarPrefs {
  // Every menu item, in the user's order.
  order: MenuId[];
  hidden: MenuId[];
  width: number;
  // Collapsed is the icon rail; closed is no sidebar at all.
  collapsed: boolean;
  closed: boolean;
  starredOpen: boolean;
  // The chosen organization's id, "" for this PC only. Absent until
  // the user chooses one.
  org?: string;
}

export const clampWidth = (width: number) =>
  Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, width));

const isMenuId = (value: unknown): value is MenuId =>
  MENU.includes(value as MenuId);

const menuIds = (value: unknown) =>
  Array.isArray(value) ? [...new Set(value.filter(isMenuId))] : [];

export function parsePrefs(stored: unknown): SidebarPrefs {
  const held = (
    typeof stored === "object" && stored !== null ? stored : {}
  ) as Partial<Record<keyof SidebarPrefs, unknown>>;
  const order = menuIds(held.order);
  return {
    order: [...order, ...MENU.filter((id) => !order.includes(id))],
    hidden: menuIds(held.hidden),
    width: typeof held.width === "number" ? clampWidth(held.width) : WIDTH,
    collapsed: held.collapsed === true,
    closed: held.closed === true,
    starredOpen: held.starredOpen !== false,
    org: typeof held.org === "string" ? held.org : undefined,
  };
}

// The order with one item moved to another's place.
export function moved(order: MenuId[], id: MenuId, to: number): MenuId[] {
  if (to < 0 || to >= order.length) return order;
  const rest = order.filter((one) => one !== id);
  return [...rest.slice(0, to), id, ...rest.slice(to)];
}

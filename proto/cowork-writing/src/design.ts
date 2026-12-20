// The choices the prototype leaves open until its review settles them.
// Each is read from the address (`?chrome=always&menu=inline&create=
// typed`) or changed from Ctrl+K, so one build shows every
// combination side by side.

export interface Design {
  // "hover": a control shows only under the pointer or the caret;
  // "always": the page's controls stay in sight.
  chrome: "hover" | "always";
  // "one": a screen's secondary actions sit in one ⋯ menu;
  // "inline": they stand as buttons beside its one main action.
  menu: "one" | "inline";
  // "one": making anything is a new page, its kind chosen later;
  // "typed": making asks first whether it is a page, a table, a board
  // or a calendar.
  create: "one" | "typed";
}

export const DEFAULT_DESIGN: Design = {
  chrome: "hover",
  menu: "one",
  create: "one",
};

const KEY = "garam-cowork-proto-design";

export function loadDesign(): Design {
  const query = new URLSearchParams(location.search);
  let stored: Partial<Design> = {};
  try {
    stored = JSON.parse(localStorage.getItem(KEY) ?? "{}");
  } catch {
    stored = {};
  }
  const pick = <K extends keyof Design>(key: K, allowed: Design[K][]) => {
    const asked = (query.get(key) ?? stored[key]) as Design[K] | undefined;
    return asked && allowed.includes(asked) ? asked : DEFAULT_DESIGN[key];
  };
  return {
    chrome: pick("chrome", ["hover", "always"]),
    menu: pick("menu", ["one", "inline"]),
    create: pick("create", ["one", "typed"]),
  };
}

export function saveDesign(design: Design) {
  localStorage.setItem(KEY, JSON.stringify(design));
}

// The class a control takes where a visible path does the same thing
// elsewhere (Ctrl+K, a menu, a shortcut): hidden until its group is
// hovered or holds the focus, and always shown where there is no
// hover, as on a touch screen. Tailwind reads class names from the
// source, so each group's classes are written out whole.
const HIDDEN = {
  page: "opacity-0 transition-opacity duration-100 group-hover/page:opacity-100 group-focus-within/page:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:opacity-100",
  row: "opacity-0 transition-opacity duration-100 group-hover/row:opacity-100 group-focus-within/row:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:opacity-100",
  head: "opacity-0 transition-opacity duration-100 group-hover/head:opacity-100 group-focus-within/head:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:opacity-100",
  item: "opacity-0 transition-opacity duration-100 group-hover/item:opacity-100 group-focus-within/item:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:opacity-100",
};

export const reveal = (design: Design, group: keyof typeof HIDDEN) =>
  design.chrome === "always" ? "opacity-70" : HIDDEN[group];

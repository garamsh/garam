import type { BlockType, ViewType } from "../port/model";

// The Markdown that makes each kind of line as it is typed at a line's
// start, shown beside the kind in the menus.
export const MARKDOWN_KEY: Partial<Record<BlockType, string>> = {
  h1: "#",
  h2: "##",
  h3: "###",
  bullet: "-",
  number: "1.",
  todo: "[]",
  quote: ">",
  divider: "---",
};

export const VIEWS: ViewType[] = ["list", "table", "board", "calendar"];

// Ctrl+Alt and the view's place switch the view of the page shown.
export const VIEW_KEYS = VIEWS.map((_, i) => `Ctrl Alt ${i + 1}`);

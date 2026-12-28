import {
  HistoryIcon,
  LayoutPanelTopIcon,
  type LucideIcon,
  MoveHorizontalIcon,
  StarIcon,
  Trash2Icon,
} from "lucide-react";

import type { T } from "../env/env";
import { keys } from "../../lib/keys";

// What the ⋯ of a page holds: the favourite, the wide view, the
// versions, saving as a template and, apart at the foot, the trash. An
// item with a key runs from the open page on Ctrl+Alt and that letter.
export const MORE_LIMIT = 5;

// One line of a page's menu, wherever the menu opens.
export interface MenuEntry {
  id: string;
  label: string;
  run: () => void;
  // The letter of Ctrl+Alt that runs it from the open page.
  key?: string;
  // The keys shown at its right.
  shortcut?: string;
  destructive?: boolean;
  icon?: LucideIcon;
  // Present on a line that is on or off, and drawn as a switch.
  checked?: boolean;
}

export interface MoreItem extends MenuEntry {
  // The screen's own items, or one the app adds.
  id: "pin" | "wide" | "history" | "template" | (string & {});
}

// What puts a page in the trash, the one line every page's menu shares.
export const trashEntry = (t: T, run: () => void): MenuEntry => ({
  id: "trash",
  label: t("toTrash"),
  destructive: true,
  icon: Trash2Icon,
  run,
});

// The order the ⋯ holds its lines in; a line not named here follows.
const ORDER = ["pin", "wide", "history", "template"];
const rank = (m: MoreItem) => {
  const at = ORDER.indexOf(m.id);
  return at < 0 ? ORDER.length : at;
};

export function moreItems(
  t: T,
  readOnly: boolean,
  run: {
    wide?: { on: boolean; toggle: () => void };
    history?: () => void;
    saveTemplate?: () => void;
  },
  // What the app adds; its favourite has the id "pin".
  extra: MoreItem[] = [],
): MoreItem[] {
  const items: MoreItem[] = extra.map((m) =>
    m.id === "pin" ? { icon: StarIcon, ...m } : m,
  );
  if (run.wide)
    items.push({
      id: "wide",
      label: t("wide"),
      icon: MoveHorizontalIcon,
      checked: run.wide.on,
      run: run.wide.toggle,
    });
  if (run.history)
    items.push({
      id: "history",
      label: t("history"),
      icon: HistoryIcon,
      key: "h",
      run: run.history,
    });
  if (!readOnly && run.saveTemplate)
    items.push({
      id: "template",
      label: t("saveTemplate"),
      icon: LayoutPanelTopIcon,
      key: "s",
      run: run.saveTemplate,
    });
  return items.sort((a, b) => rank(a) - rank(b));
}

export const keyLabel = (k: string) => keys(`Ctrl Alt ${k.toUpperCase()}`);

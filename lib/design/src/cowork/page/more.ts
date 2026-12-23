import type { T } from "../env/env";

// What the ⋯ of a page holds. Each has a key of its own, shown at its
// right: Ctrl+Alt and the item's letter. The ⋯ keeps seven entries at
// most, the trash one of them, so it stays something to read at a
// glance.
export const MORE_LIMIT = 7;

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
}

export interface MoreItem extends MenuEntry {
  // The screen's own items, or one the app adds.
  id: "history" | "markdown" | "template" | "duplicate" | (string & {});
  key: string;
}

// What puts a page in the trash, the one line every page's menu shares.
export const trashEntry = (t: T, run: () => void): MenuEntry => ({
  id: "trash",
  label: t("toTrash"),
  destructive: true,
  run,
});

export function moreItems(
  t: T,
  readOnly: boolean,
  run: {
    history?: () => void;
    markdown: () => void;
    saveTemplate?: () => void;
    duplicate?: () => void;
  },
  // What the app adds, after the screen's own.
  extra: MoreItem[] = [],
): MoreItem[] {
  const items: MoreItem[] = [];
  if (run.history)
    items.push({
      id: "history",
      label: t("history"),
      key: "h",
      run: run.history,
    });
  items.push({
    id: "markdown",
    label: t("asMarkdown"),
    key: "m",
    run: run.markdown,
  });
  if (!readOnly && run.saveTemplate)
    items.push({
      id: "template",
      label: t("saveTemplate"),
      key: "s",
      run: run.saveTemplate,
    });
  if (!readOnly && run.duplicate)
    items.push({
      id: "duplicate",
      label: t("duplicate"),
      key: "d",
      run: run.duplicate,
    });
  return [...items, ...extra];
}

export const keyLabel = (k: string) => `Ctrl Alt ${k.toUpperCase()}`;

import type { T } from "../env/env";

// What the ⋯ of a page holds. Each has a key of its own, shown at its
// right: Ctrl+Alt and the item's letter. The ⋯ keeps seven entries at
// most, the trash one of them, so it stays something to read at a
// glance.
export const MORE_LIMIT = 7;

export interface MoreItem {
  id: "history" | "markdown" | "template" | "duplicate";
  label: string;
  key: string;
  run: () => void;
}

export function moreItems(
  t: T,
  readOnly: boolean,
  run: {
    history?: () => void;
    markdown: () => void;
    saveTemplate: () => void;
    duplicate: () => void;
  },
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
  if (!readOnly)
    items.push(
      {
        id: "template",
        label: t("saveTemplate"),
        key: "s",
        run: run.saveTemplate,
      },
      {
        id: "duplicate",
        label: t("duplicate"),
        key: "d",
        run: run.duplicate,
      },
    );
  return items;
}

export const keyLabel = (k: string) => `Ctrl Alt ${k.toUpperCase()}`;

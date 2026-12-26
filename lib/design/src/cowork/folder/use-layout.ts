import { useState } from "react";

export type Layout = "cards" | "list";

// Where an app keeps how a person looks at each folder: theirs alone,
// and never in the page (ADR-0440 decision 2).
export interface LayoutStore {
  read(page: string): Layout | undefined;
  write(page: string, layout: Layout): void;
}

export function useLayout(page: string, store?: LayoutStore) {
  const [picked, setPicked] = useState<Record<string, Layout>>({});
  const layout = picked[page] ?? store?.read(page) ?? "cards";
  const show = (next: Layout) => {
    setPicked((was) => ({ ...was, [page]: next }));
    store?.write(page, next);
  };
  return [layout, show] as const;
}

import { useState } from "react";

import type { ViewSort } from "../port/model";

// Where an app keeps the order a person picked for a drawer: on their
// device, by page (ADR-0388 decision 7).
export interface SortStore {
  read(page: string): ViewSort | undefined;
  write(page: string, sort: ViewSort): void;
}

// The order this person looks at a drawer's list in. With no store it
// lasts as long as the screen is open.
export function useShownSort(page: string | undefined, store?: SortStore) {
  const [picked, setPicked] = useState<Record<string, ViewSort>>({});
  const sort: ViewSort = (page && (picked[page] ?? store?.read(page))) || {
    by: "order",
  };
  return {
    sort,
    sortBy: (next: ViewSort) => {
      if (!page) return;
      setPicked((was) => ({ ...was, [page]: next }));
      store?.write(page, next);
    },
  };
}

import { useState } from "react";

// Where an app keeps which pages a person reads wide: on their device,
// by page, and never in the page itself.
export interface WideStore {
  read(page: string): boolean;
  write(page: string, wide: boolean): void;
}

// Whether this person reads the page wide. With no store there is no
// wide view to offer.
export function useWide(page: string, store?: WideStore) {
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const wide = picked[page] ?? store?.read(page) ?? false;
  return {
    wide,
    toggle:
      store &&
      (() => {
        setPicked((was) => ({ ...was, [page]: !wide }));
        store.write(page, !wide);
      }),
  };
}

import { useState } from "react";

import type { Page, ViewType } from "../port/model";

// The view this person looks at a page's children in: the one the page
// opens with, until they pick another. The pick is theirs alone and
// lasts as long as they are on the page.
export function useShownView(page: Pick<Page, "id" | "view"> | null) {
  const [picked, setPicked] = useState<{ id: string; view: ViewType }>();
  const here = picked && picked.id === page?.id ? picked.view : undefined;
  return {
    view: here ?? page?.view,
    // Whether they picked one here, which shows the view before the
    // page holds any other.
    picked: here !== undefined,
    showView: (view: ViewType) => {
      if (page) setPicked({ id: page.id, view });
    },
  };
}

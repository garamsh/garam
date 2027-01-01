import type { Role } from "@garam/design/cowork/port/model";

import {
  type CoworkSpace,
  type PageSharing,
  ShareRole,
  type StoredPage,
} from "../core/coworkCore";
import type { Port } from "./coworkPort";
import { call } from "./coworkRefusal";

// Who a page is shared with, of the pages the port holds.
export function pageShares(
  cowork: CoworkSpace,
  held: ReadonlyMap<string, StoredPage>,
): Pick<Port, "listShares" | "setShares" | "tookEarlier" | "wrote"> {
  const earlier = new Set<string>();
  const answered = new Map<string, PageSharing>();
  return {
    listShares: async (id) => {
      const sharing = await call(cowork.sharing(id)).catch((e: unknown) => {
        // A page with no title yet has nothing to share it by.
        const page = held.get(id);
        if ((e as { status?: number }).status === 404 && page && !page.title)
          return { shares: [] };
        throw e;
      });
      return (sharing.shares ?? []).map((s) => ({
        who: s.recipient,
        role: s.role as Role,
        ...(s.pageOnly && { pageOnly: true }),
      }));
    },
    tookEarlier: (id) => earlier.delete(id),
    wrote: (id) => {
      const sharing = answered.get(id);
      answered.delete(id);
      return sharing;
    },
    setShares: async (id, shares, restricted) => {
      const sharing = await call(
        cowork.setShares(
          id,
          // Each role goes as it came: one left alone stays what it was.
          shares.map((g) => ({
            recipient: g.who,
            role: g.role as ShareRole,
            ...(g.pageOnly && { pageOnly: true }),
          })),
          restricted,
        ),
      );
      answered.set(id, sharing);
      if (sharing.earlierComments) earlier.add(id);
    },
  };
}

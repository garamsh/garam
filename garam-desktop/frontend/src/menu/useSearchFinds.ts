import { useEffect, useState } from "react";

import { type CoworkNode, MEMORY, TRASH } from "../core/coworkCore";
import type { Core } from "../core/place";

// What the search finds besides the menus: the space's pages and,
// in an organization, its people, read as the search opens, and the
// person's own schedules and to-dos.
export function useSearchFinds(
  core: Core,
  open: boolean,
  coworkAt: string,
  orgId?: string,
  // A second space whose pages are found too.
  also?: string,
) {
  // Each is kept with whose it is, so another's is never shown.
  const [pagesFound, setPagesFound] = useState<{
    of: string;
    pages: { id: string; name: string; above: string; space: string }[];
  }>();
  const [peopleFound, setPeopleFound] = useState<{
    of: string;
    people: { id: string; name: string }[];
  }>();
  // The person's own schedules and to-dos, which no screen lists.
  const [mineFound, setMineFound] = useState<{
    of: string;
    schedule: CoworkNode[];
    todos: CoworkNode[];
  }>();
  useEffect(() => {
    if (!open) return;
    let current = true;
    const space = core.coworkSpace(coworkAt);
    void Promise.all([
      space.mySchedule().catch(() => []),
      space.myTodos().catch(() => []),
    ]).then(
      ([schedule, todos]) =>
        current && setMineFound({ of: coworkAt, schedule, todos }),
    );
    const spaces = also === undefined ? [coworkAt] : [coworkAt, also];
    void Promise.all(
      spaces.map((at) =>
        core
          .coworkSpace(at)
          .tree()
          .then(
            (nodes) =>
              nodes
                .filter(
                  (n) =>
                    !n.path.startsWith(`${TRASH}/`) &&
                    !n.path.startsWith(`${MEMORY}/`),
                )
                .map((n) => ({
                  id: n.id,
                  name: n.name,
                  above: n.path.split("/").slice(0, -1).join(" / "),
                  space: at,
                })),
            () => [],
          ),
      ),
    ).then(
      (pages) =>
        current && setPagesFound({ of: coworkAt, pages: pages.flat() }),
    );
    if (orgId) {
      void core
        .members(orgId)
        .then(
          (all) =>
            (all ?? []).map((one) => ({
              id: one.id,
              name: one.name || one.id,
            })),
          () => [],
        )
        .then((people) => current && setPeopleFound({ of: orgId, people }));
    }
    return () => {
      current = false;
    };
  }, [open, core, coworkAt, orgId, also]);
  const found = {
    pages: pagesFound?.of === coworkAt ? pagesFound.pages : [],
    people: peopleFound && peopleFound.of === orgId ? peopleFound.people : [],
  };
  const mine = mineFound?.of === coworkAt ? mineFound : undefined;
  return { found, mine };
}

import { useEffect, useState } from "react";

import type { Core } from "./place";
import { answeredInTime } from "./tasks";

// How the members and bots of an organization stand, by GRN.
export type Standing = ReadonlyMap<string, string>;

// What each organization's members and bots last reported, each asked
// again every so often and taken as it answers, so one that is slow
// holds no other back. One that was never read has no entry. orgs is
// their ids joined with spaces.
export function useOrgPresence(
  core: Pick<Core, "presence">,
  orgs: string,
  every: number,
): ReadonlyMap<string, Standing> {
  const [read, setRead] = useState<ReadonlyMap<string, Standing>>(new Map());
  useEffect(() => {
    let current = true;
    const next = new Map<string, ReturnType<typeof setTimeout>>();
    const ask = (org: string) => {
      answeredInTime(core.presence(org))
        .then(
          (list) => {
            if (!current) return;
            const standing = new Map(
              list.map((one) => [one.who, one.status] as const),
            );
            setRead((was) => new Map(was).set(org, standing));
          },
          () => {},
        )
        .finally(() => {
          if (current)
            next.set(
              org,
              setTimeout(() => ask(org), every),
            );
        });
    };
    if (orgs) orgs.split(" ").forEach(ask);
    return () => {
      current = false;
      next.forEach(clearTimeout);
    };
  }, [core, orgs, every]);
  return read;
}

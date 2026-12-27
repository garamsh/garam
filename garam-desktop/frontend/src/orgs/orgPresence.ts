import { useEffect, useRef, useState } from "react";

import type { Presence } from "../core/teamCore";
import type { Core } from "../core/place";
import { answeredInTime } from "../core/tasks";

// How long an answer is drawn after it came.
const HOLDS_MS = 90_000;

// How the members and bots of an organization stand, by GRN.
export type Standing = ReadonlyMap<string, Presence>;

// What each organization's members and bots last reported, each asked
// again every so often and taken as it answers, so one that is slow
// holds no other back. One that was never read, or not read for too
// long, has no entry: what was said of it may no longer hold (ADR-0398).
// orgs is their ids joined with spaces.
export function useOrgPresence(
  core: Pick<Core, "presence">,
  orgs: string,
  every: number,
): ReadonlyMap<string, Standing> {
  const [read, setRead] = useState<ReadonlyMap<string, Standing>>(new Map());
  // What was read goes out of date whatever is asked next, so these
  // timers outlast a change of the organizations asked about.
  const expiry = useRef(new Map<string, ReturnType<typeof setTimeout>>());
  useEffect(() => {
    const timers = expiry.current;
    return () => timers.forEach(clearTimeout);
  }, []);
  useEffect(() => {
    let current = true;
    const next = new Map<string, ReturnType<typeof setTimeout>>();
    const forget = (org: string) =>
      setRead((was) => {
        const now = new Map(was);
        now.delete(org);
        return now;
      });
    const ask = (org: string) => {
      answeredInTime(core.presence(org))
        .then(
          (list) => {
            if (!current) return;
            const standing = new Map(
              list.map((one) => [one.who, one] as const),
            );
            setRead((was) => new Map(was).set(org, standing));
            clearTimeout(expiry.current.get(org));
            expiry.current.set(org, setTimeout(forget, HOLDS_MS, org));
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

import type { Seat } from "@garam/design/seats/port";

import type { Core } from "../core/place";
import { seatsPort } from "../teams/seatsPort";

// Sent as a seat is answered here, so what waits is read again.
export const SEATS_CHANGED = "garam:seats-changed";

// A member's application for a seat of an organization the person keeps
// the seats of (ADR-0394).
export interface Application {
  org: string;
  seat: Seat;
}

// The applications of these organizations that wait, and why one of
// them could not be read, which leaves the others standing.
export async function readApplications(
  core: Core,
  account: string,
  orgs: string[],
): Promise<{ list: Application[]; failure?: unknown }> {
  const port = seatsPort(core, account);
  const read = await Promise.allSettled(
    orgs.map(async (org) => {
      // A question that fails is no refusal.
      if (!(await port.mayKeep(org).catch(() => true))) return [];
      return (await port.seats(org))
        .filter((seat) => seat.state === "applied" && seat.request)
        .map((seat) => ({ org, seat }));
    }),
  );
  return {
    list: read.flatMap((one) => (one.status === "fulfilled" ? one.value : [])),
    failure: read.find((one) => one.status === "rejected")?.reason,
  };
}

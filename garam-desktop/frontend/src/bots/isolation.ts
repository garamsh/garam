import { type Core, ListingState } from "../core/place";

type Status = Awaited<ReturnType<Core["daemonStatus"]>>;

// Whether the daemon runs bot without isolation; undefined where its
// status was not read.
export function runsUnisolated(
  listing: Status,
  bot: string,
): boolean | undefined {
  if (listing.state !== ListingState.ListingRead) return undefined;
  const unisolated = listing.status.unisolated ?? [];
  // Developer mode with no bot named is every bot of the PC.
  return (
    unisolated.includes(bot) ||
    (listing.status.developerMode && unisolated.length === 0)
  );
}

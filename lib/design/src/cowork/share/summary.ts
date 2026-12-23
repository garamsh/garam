import type { Grant, Page } from "../port/model";
import type { T } from "../env/env";

// Who a page's grants reach, in a word for the Share button: the whole
// organization, or how many. A narrowed page is counted only where all
// who manage it are known, no team stands for people nobody counted, and
// no page above narrows it: the list up there is not this page's.
export function shareSummary(
  t: T,
  access: { grants: Grant[]; from: Page | null },
  narrowed: {
    // Narrowed by a page above.
    above?: boolean;
    managers?: string[] | null;
    teams?: { id: string }[];
  } = {},
): string {
  const { grants, from } = access;
  if (!from?.restricted && !narrowed.above)
    return grants.length
      ? t("share.everyonePlus", { n: grants.length })
      : t("share.everyone");
  const { managers, teams = [] } = narrowed;
  const reached = new Set([...grants.map((g) => g.who), ...(managers ?? [])]);
  return !managers || narrowed.above || teams.some((x) => reached.has(x.id))
    ? t("share.restrictedHere")
    : t("share.count", { n: reached.size });
}

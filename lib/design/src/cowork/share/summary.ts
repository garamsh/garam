import type { Grant, Page } from "../port/model";
import type { T } from "../env/env";

// Who a page's grants reach, in a word for the Share button: the whole
// organization, or how many.
export function shareSummary(
  t: T,
  access: { grants: Grant[]; from: Page | null },
): string {
  const { grants, from } = access;
  if (!from || !from.restricted)
    return grants.length
      ? t("share.everyonePlus", { n: grants.length })
      : t("share.everyone");
  return t("share.count", { n: grants.length + 1 });
}

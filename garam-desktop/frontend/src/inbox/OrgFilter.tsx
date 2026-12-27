import {
  type FilteredOrg,
  OrgFilter as SharedOrgFilter,
  OrgUnread as SharedOrgUnread,
} from "@garam/design/inbox/org-filter";

import { useLanguage, useT } from "../i18n";
import { objectParticle } from "../lib/josa";

export type { FilteredOrg };
export { OrgMark as Mark } from "@garam/design/inbox/org-filter";

// The shared filter in this app's words.
export function OrgFilter(
  props: Omit<Parameters<typeof SharedOrgFilter>[0], "words">,
) {
  const t = useT();
  return (
    <SharedOrgFilter
      {...props}
      words={{
        label: t("inbox.orgFilter"),
        all: t("inbox.orgAll"),
        allShort: t("inbox.orgAllShort"),
      }}
    />
  );
}

export function OrgUnread({
  name,
  retry,
}: {
  name: string;
  retry: () => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  return (
    <SharedOrgUnread
      line={t("inbox.orgUnread", {
        // Korean marks the name as the object, by how it ends.
        name: spoken === "ko" ? name + objectParticle(name) : name,
      })}
      retry={t("inbox.tryAgain")}
      onRetry={retry}
    />
  );
}

import { ClosingSection } from "@garam/design/settings/closing";
import { GeneralSettings } from "@garam/design/settings/general";
import { useCallback, useState } from "react";

import type { Check } from "../core/administration";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { OrgHere } from "./OrgHere";
import type { Joined } from "../core/organization";
import type { Core } from "../core/place";
import { useRead } from "../lib/useRead";

const CHECKS: Check[] = ["iam:org.update", "iam:org.delete"].map((action) => ({
  action,
  resourceType: "",
  resource: "",
}));

// The organization's General, as the console draws it, with leaving it
// from this PC under it. A change is left out only where garam denies
// it: an unanswered check draws it, and the platform refuses it.
export function OrgGeneral({
  core,
  org,
  changed,
}: {
  core: Core;
  org: Joined;
  // Called once the core has changed what the organization keeps.
  changed: () => void;
}) {
  const t = useT();
  const profile = useRead(
    useCallback(() => core.orgProfile(org.id), [core, org.id]),
  );
  const may = useRead(
    useCallback(() => core.checkPermissions(org.id, CHECKS), [core, org.id]),
  );
  // Nothing is offered until garam has answered or failed to.
  const answered = may.data !== undefined || may.failure !== undefined;
  const allowed = (action: string) =>
    answered &&
    !may.data?.some((one) => one.action === action && one.decision === "deny");
  const mayRename = allowed("iam:org.update");
  const name = profile.data?.name ?? org.name;
  const errands = profile.data?.errands;
  const [failure, setFailure] = useState<string>();

  return (
    <GeneralSettings
      name={name}
      rename={
        mayRename
          ? async (next) => {
              await core.renameOrganization(org.id, next);
              profile.refresh();
              changed();
            }
          : undefined
      }
      address={org.id}
      copy={core.copy}
      errands={
        mayRename && errands != null
          ? {
              on: errands,
              choose: async (on) => {
                await core.setErrands(org.id, on);
                profile.refresh();
              },
            }
          : undefined
      }
    >
      {/* Deleting takes a confirmation that states what goes with it,
          which the console has. */}
      {allowed("iam:org.delete") && (
        <ClosingSection
          id="delete-organization"
          title={t("prefs.deleteOrg")}
          name={t("prefs.deleteOrgRow", { name })}
          detail={t("prefs.deleteOrgLine")}
          action={t("prefs.deleteOrgShort")}
          actionLabel={t("prefs.deleteOrgAction", { name })}
          failure={failure}
          act={() =>
            void core.web().then(
              (web) => {
                setFailure(undefined);
                core.openLink(
                  `${web}/console/orgs/${encodeURIComponent(org.id)}/settings`,
                );
              },
              (error) => setFailure(message(error)),
            )
          }
        />
      )}
      <OrgHere core={core} org={org} changed={changed} inSettings />
    </GeneralSettings>
  );
}

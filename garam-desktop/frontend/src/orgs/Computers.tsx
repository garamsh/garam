import { OrganizationConnectors } from "@garam/design/settings/clusters";
import { SettingsButton } from "@garam/design/settings/frame";
import { useCallback } from "react";

import { useT } from "../i18n";
import { InSettings } from "../settings/InSettings";
import type { Core } from "../core/place";
import { useRead } from "../lib/useRead";

const day = (at: string) => new Date(at).toLocaleDateString();

// The clusters registered in the organization, each with how it stands.
// Read, never changed. Its bots are the Teams screen's.
export function Computers({
  core,
  org,
}: {
  core: Pick<Core, "computers">;
  org: string;
}) {
  const t = useT();
  const { data, failure, refresh } = useRead(
    useCallback(() => core.computers(org), [core, org]),
  );
  return (
    <InSettings>
      <OrganizationConnectors
        clusters={data?.clusters.map((one) => ({
          id: one.id,
          name: one.name,
          detail: [
            one.description,
            t("computers.registered", { date: day(one.createdAt) }),
          ]
            .filter(Boolean)
            .join(", "),
        }))}
        empty={t("computers.noClusters")}
        failure={
          failure ? t("computers.failed", { reason: failure }) : undefined
        }
        action={
          <SettingsButton onClick={refresh}>{t("prefs.reload")}</SettingsButton>
        }
      />
    </InSettings>
  );
}

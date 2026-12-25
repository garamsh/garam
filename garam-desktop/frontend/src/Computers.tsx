import { OrganizationConnectors } from "@garam/design/settings/clusters";
import { Button } from "@garam/design/ui/button";
import { useCallback } from "react";

import { useT } from "./i18n";
import { InSettings } from "./InSettings";
import type { Core } from "./place";
import { useRead } from "./useRead";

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
            .join(" · "),
          state: one.controlled
            ? t("computers.controlled")
            : t("computers.notControlled"),
        }))}
        empty={t("computers.noClusters")}
        failure={
          failure ? t("computers.failed", { reason: failure }) : undefined
        }
        action={
          <Button variant="outline" size="sm" onClick={refresh}>
            {t("permissions.reload")}
          </Button>
        }
      />
    </InSettings>
  );
}

import { ServerIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Rows } from "../components/rows-loading";
import { useEnv } from "./env";
import {
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSection,
} from "./frame";

export interface ClusterRow {
  id: string;
  name: string;
  detail?: string;
  // How it stands, in the app's words.
  state: string;
  // What may be done to it.
  menu?: ReactNode;
}

// The organization's connectors: its services, where the app draws
// them, and the clusters its bots run on, one row each.
export function OrganizationConnectors({
  services,
  clusters,
  empty,
  failure,
  action,
}: {
  services?: ReactNode;
  // Absent until read.
  clusters?: readonly ClusterRow[];
  // What stands where there is no cluster.
  empty: string;
  failure?: string;
  // What stands over the clusters' box.
  action?: ReactNode;
}) {
  const { t } = useEnv();
  return (
    <SettingsPage title={t("prefs.connectors")}>
      {services}
      <SettingsSection title={t("prefs.clusters")} action={action}>
        {failure && <SettingsFailure>{failure}</SettingsFailure>}
        {!clusters ? (
          !failure && <Rows label={t("prefs.reading")} rows={2} />
        ) : clusters.length === 0 ? (
          <p className="text-sm text-muted-foreground">{empty}</p>
        ) : (
          <SettingsGroup>
            {clusters.map((one) => (
              <SettingsRow
                key={one.id}
                leading={
                  <span
                    aria-hidden
                    className="flex size-8 shrink-0 items-center justify-center rounded-lg border"
                  >
                    <ServerIcon className="size-4 text-muted-foreground" />
                  </span>
                }
                title={one.name}
                detail={one.detail}
                wrap
              >
                <span className="text-xs text-muted-foreground">
                  {one.state}
                </span>
                {one.menu}
              </SettingsRow>
            ))}
          </SettingsGroup>
        )}
      </SettingsSection>
    </SettingsPage>
  );
}

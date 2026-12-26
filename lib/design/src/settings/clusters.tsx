import { ServerIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Rows } from "../components/rows-loading";
import { cn } from "../lib/utils";
import { useEnv } from "./env";
import {
  SettingsEmpty,
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSection,
  SettingsTile,
} from "./frame";

export interface ClusterRow {
  id: string;
  name: string;
  detail?: string;
  // Whether it can be reached, where the app knows.
  connected?: boolean;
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
          <SettingsEmpty>{empty}</SettingsEmpty>
        ) : (
          <SettingsGroup>
            {clusters.map((one) => (
              <SettingsRow
                key={one.id}
                leading={
                  <SettingsTile>
                    <ServerIcon />
                  </SettingsTile>
                }
                title={one.name}
                detail={one.detail}
                wrap
                menu={one.menu}
              >
                {one.connected !== undefined && (
                  <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
                    <span
                      aria-hidden
                      className={cn(
                        "size-1.5 rounded-full",
                        one.connected ? "bg-ok" : "bg-muted-foreground",
                      )}
                    />
                    {t(
                      one.connected ? "prefs.connected" : "prefs.disconnected",
                    )}
                  </span>
                )}
              </SettingsRow>
            ))}
          </SettingsGroup>
        )}
      </SettingsSection>
    </SettingsPage>
  );
}

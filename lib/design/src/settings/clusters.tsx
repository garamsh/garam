import { ServerIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Rows } from "../components/rows-loading";
import { useEnv } from "./env";
import {
  SettingsEmpty,
  SettingsFailure,
  SettingsList,
  SettingsPage,
  SettingsRow,
  SettingsSection,
  SettingsTile,
} from "./frame";

export interface ClusterRow {
  id: string;
  name: ReactNode;
  detail?: ReactNode;
  // How it stands, where the app knows.
  state?: ReactNode;
  // What may be done to it.
  menu?: ReactNode;
}

// The clusters the organization's bots run on, one row each.
export function ClusterSection({
  count,
  action,
  menu,
  failure,
  notice,
  clusters,
  empty,
}: {
  // How many there are, where the whole list was read.
  count?: number;
  // What stands over the box, and after it the heading's own ⋯, which
  // keeps the column of the rows'.
  action?: ReactNode;
  menu?: ReactNode;
  failure?: ReactNode;
  // What is said over the rows.
  notice?: ReactNode;
  // Absent until read.
  clusters?: readonly ClusterRow[];
  // What stands where there is no cluster. Absent where `notice`
  // already says there is none.
  empty?: string;
}) {
  const { t } = useEnv();
  const title = t("prefs.clusters");
  return (
    <SettingsSection title={title} count={count} action={action} menu={menu}>
      {failure && <SettingsFailure>{failure}</SettingsFailure>}
      {notice}
      {!clusters ? (
        !failure && <Rows label={t("prefs.reading")} rows={2} />
      ) : clusters.length === 0 ? (
        empty && <SettingsEmpty>{empty}</SettingsEmpty>
      ) : (
        <SettingsList label={title}>
          {clusters.map((one) => (
            <li key={one.id}>
              <SettingsRow
                leading={
                  <SettingsTile>
                    <ServerIcon />
                  </SettingsTile>
                }
                title={
                  <span className="min-w-0 wrap-anywhere">{one.name}</span>
                }
                detail={one.detail}
                wrap
                menu={one.menu}
              >
                {one.state}
              </SettingsRow>
            </li>
          ))}
        </SettingsList>
      )}
    </SettingsSection>
  );
}

// The organization's connectors: its services, where the app draws
// them, and its clusters.
export function OrganizationConnectors({
  services,
  ...clusters
}: {
  services?: ReactNode;
} & Parameters<typeof ClusterSection>[0]) {
  const { t } = useEnv();
  return (
    <SettingsPage title={t("prefs.connectors")}>
      {services}
      <ClusterSection {...clusters} />
    </SettingsPage>
  );
}

import { SettingsSection } from "@garam/design/settings/frame";

import { type OrgKeys } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { usePolled } from "../lib/usePolled";

// Why a route cannot be used, as the cluster said: its key is missing,
// it was refused, or the cluster has not said (ADR-0341).
function notReady(key: NonNullable<OrgKeys["keys"]>[number]): Word {
  if (key.reason === "KeyMissing") return "orgKeys.KeyMissing";
  if (key.ready === "False") return "orgKeys.Rejected";
  return "orgKeys.Unknown";
}

// Each organization's API keys by name, read-only. An organization
// registers its keys on its own cluster and garam knows only their
// names, so nothing here takes or shows a value (ADR-0324). Nothing
// shows while the owner is in no organization.
export function OrganizationKeys({ read }: { read: () => Promise<OrgKeys[]> }) {
  const t = useT();
  const { data: orgs } = usePolled(read);
  if (!orgs?.length) return null;
  return (
    <SettingsSection title={t("orgKeys.title")}>
      <p className="text-sm text-muted-foreground">{t("orgKeys.about")}</p>
      {orgs.map((org) => {
        const keys = org.keys ?? [];
        return (
          <div
            key={org.org}
            className="flex flex-col gap-1 rounded-xl border bg-card px-4.5 py-3"
          >
            <h3 className="text-sm font-medium">{org.orgName || org.org}</h3>
            {org.failure ? (
              <p role="alert" className="text-xs text-danger">
                {t("orgKeys.unreadable", { reason: message(org.failure, t) })}
              </p>
            ) : keys.length === 0 ? (
              <p className="text-xs text-muted-foreground">
                {t("orgKeys.none")}
              </p>
            ) : (
              <ul
                aria-label={t("orgKeys.of", { org: org.orgName || org.org })}
                className="flex flex-col gap-1"
              >
                {keys.map((key) => (
                  <li
                    key={`${key.cluster}/${key.name}`}
                    className="flex flex-wrap items-center gap-x-2 text-sm"
                  >
                    <span className="font-mono">{key.name}</span>
                    <span className="text-xs text-muted-foreground">
                      {t("orgKeys.on", {
                        provider: key.provider,
                        cluster: key.cluster,
                      })}
                    </span>
                    {key.ready !== "True" && (
                      <span className="text-xs text-danger">
                        {t(notReady(key))}
                        {key.message && `: ${key.message}`}
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </div>
        );
      })}
    </SettingsSection>
  );
}

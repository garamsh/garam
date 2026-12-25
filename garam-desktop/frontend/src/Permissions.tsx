import {
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import { useCallback } from "react";

import type { Check } from "./administration";
import { useT } from "./i18n";
import type { Word } from "./messages.en";
import type { Core } from "./place";
import { useRead } from "./useRead";

// What the person is asked about the organization itself, each in its
// words.
const ACTIONS: [string, Word][] = [
  ["iam:org.update", "permissions.canUpdate"],
  ["iam:org.invite", "permissions.canInvite"],
  ["iam:group.create", "permissions.canGroup"],
  ["iam:policy.create", "permissions.canRule"],
  ["iam:operator.register", "permissions.canCluster"],
  ["iam:bot.create", "permissions.canBot"],
  ["iam:audit.read", "permissions.canAudit"],
];

const LABELS = new Map<string, Word>(ACTIONS);

const CHECKS: Check[] = ACTIONS.map(([action]) => ({
  action,
  resourceType: "",
  resource: "",
}));

const KINDS: Record<string, Word> = {
  permit: "permissions.kindPermit",
  guardrail: "permissions.kindGuardrail",
  "role-link": "permissions.kindRoleLink",
};

const DECISIONS: Record<string, Word> = {
  allow: "permissions.allow",
  deny: "permissions.deny",
  unknown: "permissions.unknown",
};

// The organization's permission rules and what the signed-in person
// may do in it, as garam.sh decides it. Both are read, never changed.
export function Permissions({
  core,
  org,
}: {
  core: Pick<Core, "policies" | "checkPermissions">;
  org: string;
}) {
  const t = useT();
  const rules = useRead(useCallback(() => core.policies(org), [core, org]));
  const may = useRead(
    useCallback(() => core.checkPermissions(org, CHECKS), [core, org]),
  );
  const reload = () => {
    rules.refresh();
    may.refresh();
  };
  return (
    <SettingsPage
      title={t("settings.permissions")}
      action={
        <Button variant="outline" size="sm" onClick={reload}>
          {t("permissions.reload")}
        </Button>
      }
    >
      <SettingsSection title={t("permissions.mayTitle")}>
        {may.failure && (
          <SettingsFailure>
            {t("permissions.mayFailed", { reason: may.failure })}
          </SettingsFailure>
        )}
        {may.data && (
          <SettingsGroup>
            {may.data.map((one) => (
              <SettingsRow
                key={one.action}
                title={
                  LABELS.has(one.action)
                    ? t(LABELS.get(one.action) as Word)
                    : one.action
                }
              >
                <span className="text-sm text-muted-foreground">
                  {t(DECISIONS[one.decision] ?? "permissions.unknown")}
                </span>
              </SettingsRow>
            ))}
          </SettingsGroup>
        )}
      </SettingsSection>
      <SettingsSection title={t("permissions.rulesTitle")}>
        {rules.failure && (
          <SettingsFailure>
            {t("permissions.rulesFailed", { reason: rules.failure })}
          </SettingsFailure>
        )}
        {rules.data?.length === 0 && (
          <p className="text-sm text-muted-foreground">
            {t("permissions.noRules")}
          </p>
        )}
        {rules.data && rules.data.length > 0 && (
          <SettingsGroup>
            {rules.data.map((rule) => (
              <SettingsRow
                key={rule.id}
                title={rule.name}
                detail={`${t(KINDS[rule.kind] ?? "permissions.kindPermit")} · ${t("permissions.version", { version: String(rule.version) })}`}
              >
                <span className="text-sm text-muted-foreground">
                  {rule.status === "active"
                    ? t("permissions.active")
                    : t("permissions.draft")}
                </span>
              </SettingsRow>
            ))}
          </SettingsGroup>
        )}
      </SettingsSection>
    </SettingsPage>
  );
}

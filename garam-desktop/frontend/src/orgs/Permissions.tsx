import { PermissionSettings } from "@garam/design/settings/permissions";
import { useCallback } from "react";

import type { Check } from "../core/administration";
import { useT } from "../i18n";
import { InSettings } from "../settings/InSettings";
import type { Word } from "../messages.en";
import type { Core } from "../core/place";
import { useKeptRead } from "../lib/useRead";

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
  const rules = useKeptRead(
    { org, screen: "permissions", id: "rules" },
    useCallback(() => core.policies(org), [core, org]),
  );
  const may = useKeptRead(
    { org, screen: "permissions", id: "may" },
    useCallback(() => core.checkPermissions(org, CHECKS), [core, org]),
  );
  const reload = () => {
    rules.refresh();
    may.refresh();
  };
  return (
    <InSettings>
      <PermissionSettings
        may={may.data?.map((one) => ({
          id: one.action,
          name: LABELS.has(one.action)
            ? t(LABELS.get(one.action) as Word)
            : one.action,
          value: t(DECISIONS[one.decision] ?? "permissions.unknown"),
        }))}
        mayFailure={
          may.failure && t("permissions.mayFailed", { reason: may.failure })
        }
        rules={rules.data?.map((rule) => ({
          id: rule.id,
          managed: rule.managedBy !== "",
          name: rule.name,
          detail: [
            KINDS[rule.kind] && t(KINDS[rule.kind]),
            t("permissions.version", { version: String(rule.version) }),
          ]
            .filter(Boolean)
            .join(", "),
          value: t(
            rule.status === "active"
              ? "permissions.active"
              : "permissions.draft",
          ),
        }))}
        rulesFailure={
          rules.failure &&
          t("permissions.rulesFailed", { reason: rules.failure })
        }
        reload={reload}
      />
    </InSettings>
  );
}

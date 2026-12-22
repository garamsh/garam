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
    <section
      aria-label={t("settings.permissions")}
      className="flex flex-col rounded-xl border bg-card"
    >
      <div className="flex items-center gap-3 border-b px-4 py-2.5">
        <h2 className="text-base font-semibold">{t("settings.permissions")}</h2>
        <Button
          variant="outline"
          size="sm"
          className="ml-auto"
          onClick={reload}
        >
          {t("permissions.reload")}
        </Button>
      </div>
      <section
        aria-label={t("permissions.mayTitle")}
        className="flex flex-col gap-2 p-4"
      >
        <h2 className="text-sm font-semibold">{t("permissions.mayTitle")}</h2>
        {may.failure && (
          <p role="alert" className="text-xs text-danger">
            {t("permissions.mayFailed", { reason: may.failure })}
          </p>
        )}
        {may.data && (
          <ul className="divide-y rounded-xl border bg-card text-sm">
            {may.data.map((one) => (
              <li
                key={one.action}
                className="flex justify-between gap-3 px-4 py-2.5"
              >
                <span>
                  {LABELS.has(one.action)
                    ? t(LABELS.get(one.action) as Word)
                    : one.action}
                </span>
                <span className="font-medium">
                  {t(DECISIONS[one.decision] ?? "permissions.unknown")}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>
      <section
        aria-label={t("permissions.rulesTitle")}
        className="flex flex-col gap-2 px-4 pb-4"
      >
        <h2 className="text-sm font-semibold">{t("permissions.rulesTitle")}</h2>
        {rules.failure && (
          <p role="alert" className="text-xs text-danger">
            {t("permissions.rulesFailed", { reason: rules.failure })}
          </p>
        )}
        {rules.data?.length === 0 && (
          <p className="text-sm text-muted-foreground">
            {t("permissions.noRules")}
          </p>
        )}
        {rules.data && rules.data.length > 0 && (
          <ul className="divide-y rounded-xl border bg-card text-sm">
            {rules.data.map((rule) => (
              <li key={rule.id} className="flex items-center gap-3 px-4 py-2.5">
                <span className="font-medium">{rule.name}</span>
                <span className="text-xs text-muted-foreground">
                  {t(KINDS[rule.kind] ?? "permissions.kindPermit")}
                  {" · "}
                  {t("permissions.version", { version: String(rule.version) })}
                </span>
                <span className="ml-auto text-xs text-muted-foreground">
                  {rule.status === "active"
                    ? t("permissions.active")
                    : t("permissions.draft")}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>
    </section>
  );
}

import { Rows } from "@garam/design/components/rows-loading";
import { RuleEditor } from "@garam/design/permissions/editor";
import type { RuleDraft } from "@garam/design/permissions/editor";
import { PermissionsProvider, useEnv } from "@garam/design/permissions/env";
import type { PermissionsEnv } from "@garam/design/permissions/env";
import type { Tab } from "@garam/design/permissions/head";
import { RuleList } from "@garam/design/permissions/list";
import type { Effect, PermissionsPort } from "@garam/design/permissions/port";
import { RuleView } from "@garam/design/permissions/rule";
import type { TrialQuestion } from "@garam/design/permissions/trial";
import { TryRules } from "@garam/design/permissions/try-rules";
import { useRead } from "@garam/design/skills/env";
import { useCallback, useMemo, useState } from "react";

import { useLanguage, useT } from "../i18n";
import type { Word } from "../messages.en";
import {
  checkRule,
  createRule,
  mayCreate,
  rulesPort,
  saveRule,
  type RulesCore,
} from "./rulesPort";

// Which of the permissions screens is open.
type At =
  | { screen: "list" }
  | { screen: "rule"; rule: string }
  | { screen: "new" }
  | { screen: "edit"; rule: string }
  | { screen: "try"; rule?: string };

const LABEL = {
  action: "permissions.action.",
  key: "permissions.key.",
  kind: "permissions.kind.",
} as const;

function usePermissionsEnv(): PermissionsEnv {
  const t = useT();
  const { spoken } = useLanguage();
  return useMemo(
    () => ({
      // Dates are written in the app's language, not the computer's.
      locale: spoken,
      t: (word, values) => t(`permissions.${word}` as Word, values),
      // An identifier no word is written for is said as it is.
      label: (what, id) => {
        const word = t(`${LABEL[what]}${id}` as Word) as string | undefined;
        return word ?? id;
      },
      why: (error) =>
        error instanceof Error ? error.message : String(error ?? ""),
    }),
    [t, spoken],
  );
}

// What a save waits on and was refused with.
function useSaving(save: (draft: RuleDraft) => Promise<void>) {
  const env = useEnv();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string>();
  return {
    saving,
    error,
    onSave: async (draft: RuleDraft) => {
      setSaving(true);
      setError(undefined);
      try {
        await save(draft);
      } catch (refused) {
        setError(env.why(refused));
        setSaving(false);
      }
    },
  };
}

function Unread({ failure }: { failure: unknown }) {
  const env = useEnv();
  return failure === undefined ? (
    <Rows label={env.t("rules.title")} />
  ) : (
    <p role="alert" className="text-sm text-danger">
      {env.t("rules.failed", { reason: env.why(failure) })}
    </p>
  );
}

interface Screen {
  core: RulesCore;
  port: PermissionsPort;
  org: string;
  go: (at: At) => void;
}

function useAsk({ port, org }: Screen, rule?: string) {
  return useCallback(
    (effect: Effect, text: string, question: TrialQuestion) =>
      port.ask(org, { rule, effect, text }, question),
    [port, org, rule],
  );
}

function useCheck({ core, org }: Screen) {
  return useMemo(
    () => (kind: string, draft: Parameters<typeof checkRule>[3]) =>
      checkRule(core, org, kind, draft),
    [core, org],
  );
}

function NewRule(screen: Screen) {
  const { core, port, org, go } = screen;
  const load = useCallback(
    async () => ({
      names: await port.names(org),
      may: await mayCreate(core, org),
    }),
    [core, port, org],
  );
  const read = useRead(load, undefined, { org, screen: "permissions" });
  const check = useCheck(screen);
  const ask = useAsk(screen);
  const saving = useSaving(async (draft) => {
    go({ screen: "rule", rule: await createRule(core, org, draft) });
  });
  return read.data ? (
    <RuleEditor
      names={read.data.names}
      check={check}
      ask={ask}
      mayAllow={read.data.may.allow}
      mayBlock={read.data.may.block}
      onCancel={() => go({ screen: "list" })}
      {...saving}
    />
  ) : (
    <Unread failure={read.failure} />
  );
}

function EditRule(screen: Screen & { rule: string }) {
  const { core, port, org, rule, go } = screen;
  const t = useT();
  const load = useCallback(() => port.rule(org, rule), [port, org, rule]);
  // Not held: the editor starts with the text it is given, and a save
  // over a text read earlier would undo a version saved since.
  const read = useRead(load);
  const check = useCheck(screen);
  const ask = useAsk(screen, rule);
  const saving = useSaving(async (draft) => {
    await saveRule(core, org, rule, draft);
    go({ screen: "rule", rule });
  });
  const detail = read.data;
  if (!detail) return <Unread failure={read.failure} />;
  const current = detail.versions.find(
    (one) => one.version === detail.current,
  )?.body;
  // A role is changed where it was given.
  if (!detail.mayWrite || current?.kind !== "text") {
    return <p>{t("permissions.why.notEditable")}</p>;
  }
  return (
    <RuleEditor
      names={detail.names}
      check={check}
      ask={ask}
      rule={{
        name: detail.rule.name,
        effect: detail.rule.effect,
        text: current.text,
      }}
      next={Math.max(...detail.versions.map((one) => one.version)) + 1}
      onCancel={() => go({ screen: "rule", rule })}
      {...saving}
    />
  );
}

function Screens(screen: Screen & { at: At }) {
  const { at, port, org, go } = screen;
  const tab = (next: Tab) =>
    go(next === "try" ? { screen: "try" } : { screen: "list" });
  switch (at.screen) {
    case "list":
      return (
        <RuleList
          port={port}
          org={org}
          onTab={tab}
          show={(rule) => go({ screen: "rule", rule })}
          create={() => go({ screen: "new" })}
        />
      );
    case "rule":
      return (
        <RuleView
          key={at.rule}
          port={port}
          org={org}
          rule={at.rule}
          back={() => go({ screen: "list" })}
          edit={() => go({ screen: "edit", rule: at.rule })}
          test={() => go({ screen: "try", rule: at.rule })}
        />
      );
    case "try":
      return (
        <TryRules
          port={port}
          org={org}
          rule={at.rule}
          onTab={tab}
          create={() => go({ screen: "new" })}
          open={(rule) => go({ screen: "rule", rule })}
        />
      );
    case "new":
      return <NewRule {...screen} />;
    case "edit":
      return <EditRule {...screen} rule={at.rule} />;
  }
}

// The organization's permission rules: the list, one rule, writing one
// and testing permissions, each as garam.sh decides it.
export function Permissions({ core, org }: { core: RulesCore; org: string }) {
  const env = usePermissionsEnv();
  const t = useT();
  const port = useMemo(() => rulesPort(core, t), [core, t]);
  const [at, go] = useState<At>({ screen: "list" });
  return (
    <PermissionsProvider env={env}>
      <div data-wide className="flex w-full flex-col">
        <Screens core={core} port={port} org={org} go={go} at={at} />
      </div>
    </PermissionsProvider>
  );
}

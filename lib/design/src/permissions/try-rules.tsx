import { useCallback, useId, useState } from "react";

import { Rows } from "../components/rows-loading";
import { Button } from "../ui/button";
import { useRead } from "../skills/env";
import { useEnv } from "./env";
import { PermissionsHead, type Tab } from "./head";
import type { PermissionsPort, Rule } from "./port";
import { Trial } from "./trial";

function Picked({
  port,
  org,
  rule,
  drafts,
  onPick,
  open,
}: {
  port: PermissionsPort;
  org: string;
  rule: Rule;
  drafts: Rule[];
  onPick: (id: string) => void;
  open?: (id: string) => void;
}) {
  const { t, why } = useEnv();
  const id = useId();
  const load = useCallback(() => port.rule(org, rule.id), [port, org, rule.id]);
  const read = useRead(load, undefined, {
    org,
    screen: "permissions",
    id: rule.id,
  });
  const detail = read.data;
  const body = detail?.versions.find(
    (one) => one.version === detail.current,
  )?.body;
  const picker = (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-sm text-muted-foreground">
        {t("rules.try.draft")}
      </label>
      <select
        id={id}
        value={rule.id}
        onChange={(event) => onPick(event.target.value)}
        className="h-10 w-full min-w-0 rounded-md border bg-background px-2"
      >
        {drafts.map((one) => (
          <option key={one.id} value={one.id}>
            {one.name}
          </option>
        ))}
      </select>
    </div>
  );
  if (!detail) {
    return read.failure === undefined ? (
      <Rows label={t("rules.try.title")} />
    ) : (
      <p role="alert" className="text-sm text-danger">
        {t("rules.failed", { reason: why(read.failure) })}
      </p>
    );
  }
  if (body?.kind !== "text") return picker;
  return (
    <Trial
      // A trial of one rule says nothing of the next.
      key={rule.id}
      text={body.text}
      names={detail.names}
      initial={body.choices}
      ask={(question) =>
        port.ask(
          org,
          { rule: rule.id, effect: rule.effect, text: body.text },
          question,
        )
      }
      extra={picker}
      draft={rule.draft ? rule.name : undefined}
      open={open}
    />
  );
}

// The second tab of the permissions screen: what a draft would change,
// asked before it is put in use.
export function TryRules({
  port,
  org,
  onTab,
  rule,
  create,
  open,
}: {
  port: PermissionsPort;
  org: string;
  onTab: (tab: Tab) => void;
  // The rule to start from, which need not be a draft.
  rule?: string;
  create?: () => void;
  // Opens a rule an answer rests on; absent where the app cannot.
  open?: (rule: string) => void;
}) {
  const { t, why } = useEnv();
  const load = useCallback(() => port.rules(org), [port, org]);
  const read = useRead(load, undefined, { org, screen: "permissions" });
  const [picked, setPicked] = useState(rule);
  const offered = read.data?.items.filter(
    (one) => one.draft || one.id === rule,
  );
  const chosen = offered?.find((one) => one.id === picked) ?? offered?.[0];
  return (
    <section aria-label={t("rules.try.title")} className="flex flex-col gap-4">
      <PermissionsHead
        tab="try"
        onTab={onTab}
        count={read.data?.items.length}
        action={
          create &&
          read.data?.mayCreate && (
            <Button size="lg" className="px-3.5" onClick={create}>
              {t("rules.new")}
            </Button>
          )
        }
      />
      {!offered ? (
        read.failure === undefined ? (
          <Rows label={t("rules.try.title")} />
        ) : (
          <p role="alert" className="text-sm text-danger">
            {t("rules.failed", { reason: why(read.failure) })}
          </p>
        )
      ) : chosen ? (
        <Picked
          port={port}
          org={org}
          rule={chosen}
          drafts={offered}
          onPick={setPicked}
          open={open}
        />
      ) : (
        <p className="text-muted-foreground">{t("rules.try.noDraft")}</p>
      )}
    </section>
  );
}

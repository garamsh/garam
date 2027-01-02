import { SettingsSwitch } from "@garam/design/settings/frame";
import { KeyRoundIcon } from "lucide-react";
import { useState } from "react";

import type { Core } from "../core/place";
import { useT } from "../i18n";
import { subjectParticle } from "../lib/josa";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";

// The secrets this bot has, each with whether its workers may be given
// it too (ADR-0505 decision 15). A model key has no such switch: it is
// no value a worker is handed.
export function BotSecrets({
  core,
  bot,
  called,
}: {
  core: Core;
  bot: string;
  called: string;
}) {
  const t = useT();
  const { data: all, failure, refresh } = usePolled(core.secrets);
  // What a press asked for, until the list has been read again.
  const [asked, setAsked] = useState<{ id: string; on: boolean }>();
  const [problem, setProblem] = useState<string>();

  const held = all?.flatMap((secret) => {
    const use = secret.uses?.find((each) => each.bot === bot);
    return use?.forWorkers === undefined || use.forWorkers === null
      ? []
      : [{ id: secret.id, name: secret.name, on: use.forWorkers }];
  });

  const choose = (id: string, on: boolean) => {
    setAsked({ id, on });
    setProblem(undefined);
    core
      .setSecretForWorkers(id, bot, on)
      .catch((error: unknown) =>
        setProblem(t("botSecrets.failed", { reason: message(error, t) })),
      )
      .then(refresh)
      .finally(() => setAsked(undefined));
  };

  return (
    <div className="flex max-w-190 flex-col gap-3.5">
      <p className="text-sm text-muted-foreground">
        {t("botSecrets.means", {
          bot: called,
          ga: subjectParticle(called),
        })}
      </p>
      {(failure || problem) && (
        <p role="alert" className="text-xs text-danger">
          {problem ?? t("botSecrets.readFailed", { reason: failure ?? "" })}
        </p>
      )}
      {held?.length === 0 && (
        <p role="note" className="text-sm text-muted-foreground">
          {t("botSecrets.none")}
        </p>
      )}
      {held && held.length > 0 && (
        <div>
          <div
            aria-hidden
            className="flex h-9.5 items-center justify-between border-b bg-muted px-3 text-sm font-title text-muted-foreground"
          >
            <span>{t("botSecrets.name")}</span>
            <span>{t("botSecrets.forWorkers")}</span>
          </div>
          <ul aria-label={t("botSecrets.title")}>
            {held.map((one) => (
              <li
                key={one.id}
                className="flex min-h-13.5 items-center gap-3 border-b px-3 text-name leading-5.5"
              >
                <KeyRoundIcon aria-hidden className="size-4 shrink-0" />
                <span className="min-w-0 flex-1 break-words">{one.name}</span>
                <SettingsSwitch
                  label={t("botSecrets.forWorkersNamed", { name: one.name })}
                  checked={asked?.id === one.id ? asked.on : one.on}
                  disabled={asked !== undefined}
                  onChange={(on) => choose(one.id, on)}
                />
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

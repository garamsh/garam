import { SettingsSwitch } from "@garam/design/settings/frame";
import { useEffect, useState } from "react";

import { PROVIDERS } from "../components/useConnect";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";

type Read = {
  connections: { name: string; provider: string }[];
  kept: string[];
};

// The connections of its organization the bot's owner gives to its
// workers, or keeps from them (ADR-0505 decision 15). Each reading asks
// garam, so it is made once, when this opens.
export function WorkerConnections({ core, bot }: { core: Core; bot: string }) {
  const t = useT();
  const [read, setRead] = useState<Read>();
  const [unread, setUnread] = useState<{ error: unknown }>();
  const [busy, setBusy] = useState<string>();
  const [problem, setProblem] = useState<string>();

  useEffect(() => {
    let current = true;
    setRead(undefined);
    setUnread(undefined);
    Promise.all([
      core.workerConnections(bot),
      core.connectionsKeptFromWorkers(bot),
    ]).then(
      ([connections, kept]) => current && setRead({ connections, kept }),
      (error: unknown) => current && setUnread({ error }),
    );
    return () => {
      current = false;
    };
  }, [core, bot]);

  const set = (name: string, on: boolean) => {
    setBusy(name);
    setProblem(undefined);
    core
      .setConnectionForWorkers(name, bot, on)
      .then(
        () =>
          setRead(
            (was) =>
              was && {
                ...was,
                kept: on
                  ? was.kept.filter((one) => one !== name)
                  : [...was.kept, name],
              },
          ),
        (error: unknown) =>
          setProblem(t("botSecrets.failed", { reason: message(error, t) })),
      )
      .finally(() => setBusy(undefined));
  };

  if (unread) {
    return (
      <p role="alert" className="text-xs text-danger">
        {t("botConnectors.organizationUnread", {
          reason: message(unread.error, t),
        })}
      </p>
    );
  }
  if (!read || read.connections.length === 0) return null;
  return (
    <div className="flex w-full flex-col gap-2">
      <h4 className="text-xs font-semibold text-muted-foreground">
        {t("botConnectors.organization")}
      </h4>
      {problem && (
        <p role="alert" className="text-xs text-danger">
          {problem}
        </p>
      )}
      <ul
        aria-label={t("botConnectors.organization")}
        className="w-full divide-y rounded-xl border bg-card"
      >
        {read.connections.map(({ name, provider }) => (
          <li
            key={name}
            className="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3 text-sm"
          >
            <span className="min-w-24 truncate font-semibold">{name}</span>
            <span className="min-w-0 flex-1 text-xs wrap-anywhere text-muted-foreground">
              {provider in PROVIDERS
                ? PROVIDERS[provider as keyof typeof PROVIDERS]
                : provider}
            </span>
            <span className="flex items-center gap-2">
              <span aria-hidden className="text-xs text-muted-foreground">
                {t("botSecrets.forWorkers")}
              </span>
              <SettingsSwitch
                label={t("botSecrets.forWorkersNamed", { name })}
                checked={!read.kept.includes(name)}
                disabled={busy !== undefined}
                onChange={(on) => set(name, on)}
              />
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

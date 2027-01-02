import { SettingsSwitch } from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { PlusIcon, XIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { runsUnisolated } from "./isolation";
import { WorkerConnections } from "./WorkerConnections";
import type { Connector } from "../core/hub";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import { ABOUT, Connect, PROVIDERS } from "../components/useConnect";

// The connectors this bot has, and the owner's others to add.
// Connecting and removing a connector is Settings › This PC.
export function BotConnectors({
  core,
  bot,
  workersOn,
}: {
  core: Core;
  bot: string;
  // Each connector says whether the bot's workers are given it too
  // (ADR-0505 decision 15).
  workersOn?: boolean;
}) {
  const t = useT();
  const { data: all, failure, refresh } = usePolled(core.connectors);
  const readOff = useCallback(
    async () => runsUnisolated(await core.daemonStatus(), bot),
    [core, bot],
  );
  // Where it cannot be told, nothing is said of it.
  const { data: off } = usePolled(readOff);
  const [busy, setBusy] = useState<string>();
  const [problem, setProblem] = useState<string>();

  const step = (
    id: string,
    failed:
      | "botConnectors.giveFailed"
      | "botConnectors.takeBackFailed"
      | "botSecrets.failed",
    act: () => Promise<unknown>,
  ) => {
    setBusy(id);
    setProblem(undefined);
    act()
      .catch((error: unknown) =>
        setProblem(t(failed, { reason: message(error, t) })),
      )
      .finally(() => {
        setBusy(undefined);
        refresh();
      });
  };

  const given = all?.filter((one) => (one.bots ?? []).includes(bot)) ?? [];
  const others = all?.filter((one) => !(one.bots ?? []).includes(bot)) ?? [];

  return (
    <div className="flex flex-col items-start gap-3">
      {(failure || problem) && (
        <p role="alert" className="text-xs text-danger">
          {problem ?? t("botConnectors.readFailed", { reason: failure ?? "" })}
        </p>
      )}
      {all?.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {t("botConnectors.none")}
        </p>
      )}
      {given.length > 0 && (
        <ul
          aria-label={t("botConnectors.title")}
          className="w-full divide-y rounded-xl border bg-card"
        >
          {given.map((one) => (
            <Given
              key={one.id}
              core={core}
              connector={one}
              off={off === true}
              blocked={(one.blocked ?? []).includes(bot)}
              busy={busy === one.id}
              forWorkers={
                workersOn
                  ? !(one.keptFromWorkers ?? []).includes(bot)
                  : undefined
              }
              setForWorkers={(on) =>
                step(one.id, "botSecrets.failed", () =>
                  core.setConnectorForWorkers(one.id, bot, on),
                )
              }
              take={() =>
                step(one.id, "botConnectors.takeBackFailed", () =>
                  core.takeBackConnector(one.id, bot),
                )
              }
            />
          ))}
        </ul>
      )}
      {others.length > 0 && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button size="sm" variant="outline" disabled={busy !== undefined}>
              <PlusIcon aria-hidden />
              {t("botConnectors.add")}
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="min-w-48">
            {others.map((one) => (
              <DropdownMenuItem
                key={one.id}
                onSelect={() =>
                  step(one.id, "botConnectors.giveFailed", () =>
                    core.giveConnector(one.id, bot),
                  )
                }
              >
                {one.name}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {workersOn && <WorkerConnections core={core} bot={bot} />}
    </div>
  );
}

// One connector the bot has, or why it cannot be used and what to do
// about it.
function Given({
  core,
  connector,
  off,
  blocked,
  busy,
  forWorkers,
  setForWorkers,
  take,
}: {
  core: Core;
  connector: Connector;
  // The bot runs without isolation, so nothing of it waits for a press.
  off: boolean;
  // An organization refuses its calls.
  blocked: boolean;
  busy: boolean;
  // Absent where workers are not on.
  forWorkers?: boolean;
  setForWorkers: (on: boolean) => void;
  take: () => void;
}) {
  const t = useT();
  const { id, name, provider } = connector;
  const [signInAgain, setSignInAgain] = useState(false);
  const [read, setRead] = useState(0);
  // Each reading is a call to the server, so it is made once.
  useEffect(() => {
    let current = true;
    core.connectorTools(id).then(
      (answer) => current && setSignInAgain(answer.state === "signInAgain"),
      // Settings says what is wrong with a server that does not answer.
      () => {},
    );
    return () => {
      current = false;
    };
  }, [core, id, read]);
  return (
    <li className="flex flex-col gap-2 px-4 py-3 text-sm">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <span className="min-w-24 truncate font-semibold">{name}</span>
        <span className="min-w-0 flex-1 text-xs wrap-anywhere text-muted-foreground">
          {signInAgain ? (
            <span role="alert" className="text-danger">
              {t("botConnectors.signInAgain")}
            </span>
          ) : provider in ABOUT ? (
            t(ABOUT[provider as keyof typeof ABOUT])
          ) : (
            connector.serverUrl
          )}
        </span>
        {forWorkers !== undefined && (
          <span className="flex items-center gap-2">
            <span aria-hidden className="text-xs text-muted-foreground">
              {t("botSecrets.forWorkers")}
            </span>
            <SettingsSwitch
              label={t("botSecrets.forWorkersNamed", { name })}
              checked={forWorkers}
              disabled={busy}
              onChange={setForWorkers}
            />
          </span>
        )}
        <Button
          size="icon-sm"
          variant="ghost"
          disabled={busy}
          aria-label={t("botConnectors.takeBackNamed", { name })}
          onClick={take}
        >
          <XIcon aria-hidden />
        </Button>
      </div>
      {signInAgain && provider in PROVIDERS && (
        <Connect
          core={core}
          provider={provider as keyof typeof PROVIDERS}
          offer
          again
          changed={() => setRead((n) => n + 1)}
        />
      )}
      {blocked && (
        <p className="text-xs text-danger">{t("botConnectors.blocked")}</p>
      )}
      {!signInAgain && !blocked && off && (
        <p className="text-xs text-muted-foreground">
          {t("botConnectors.notIsolated")}
        </p>
      )}
    </li>
  );
}

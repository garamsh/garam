import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@garam/design/ui/select";
import { PlusIcon, XIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { runsUnisolated } from "./isolation";
import type { Connector } from "../core/hub";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import { Connect, PROVIDERS } from "../components/useConnect";

// The connectors this bot has, each with whether it asks before it sends
// or changes anything (ADR-0483), and the owner's others to add.
// Connecting and removing a connector is Settings › This PC.
export function BotConnectors({ core, bot }: { core: Core; bot: string }) {
  const t = useT();
  const { data: all, failure, refresh, stale } = usePolled(core.connectors);
  const readOff = useCallback(
    async () => runsUnisolated(await core.daemonStatus(), bot),
    [core, bot],
  );
  // Where it cannot be told, the choice stands: the hub decides.
  const { data: off } = usePolled(readOff);
  const [busy, setBusy] = useState<string>();
  const [problem, setProblem] = useState<string>();

  const step = (
    id: string,
    failed:
      | "botConnectors.giveFailed"
      | "botConnectors.takeBackFailed"
      | "botConnectors.setFailed",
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
  const asks = (one: Connector) => (one.asking ?? []).includes(bot);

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
              asks={asks(one)}
              // After a change, a value is one read since: the last one
              // is not offered again, nor shown where that read fails.
              unread={stale}
              unknown={stale && failure !== undefined}
              busy={busy === one.id}
              set={(next) =>
                step(one.id, "botConnectors.setFailed", () =>
                  core.setConnectorAsks(one.id, bot, next),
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
      {!off && given.some(asks) && (
        <p className="text-xs text-muted-foreground">
          {t("botConnectors.chatOnly")}
        </p>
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
    </div>
  );
}

// One connector the bot has: its value, or why it cannot be used and
// what to do about it in the value's place.
function Given({
  core,
  connector,
  off,
  blocked,
  asks,
  unread,
  unknown,
  busy,
  set,
  take,
}: {
  core: Core;
  connector: Connector;
  // The bot runs without isolation, so nothing of it waits for a press.
  off: boolean;
  // An organization refuses its calls.
  blocked: boolean;
  asks: boolean;
  unread: boolean;
  unknown: boolean;
  busy: boolean;
  set: (asks: boolean) => void;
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
  const value = asks ? "ask" : "allow";
  const words = {
    allow: ["botConnectors.allow", "botConnectors.allowNote"],
    ask: ["botConnectors.ask", "botConnectors.askNote"],
  } as const;

  return (
    <li className="flex flex-col gap-2 px-4 py-3 text-sm">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <span className="min-w-24 truncate font-semibold">{name}</span>
        <span className="min-w-0 flex-1 text-xs wrap-anywhere text-muted-foreground">
          {signInAgain ? (
            <span role="alert" className="text-danger">
              {t("botConnectors.signInAgain")}
            </span>
          ) : provider === "github" ? (
            t("botConnectors.github")
          ) : (
            connector.serverUrl
          )}
        </span>
        {!signInAgain && !off && !blocked && !unknown && (
          <Select
            value={value}
            disabled={busy || unread}
            onValueChange={(next) => set(next === "ask")}
          >
            <SelectTrigger
              className="w-40"
              aria-label={t("botConnectors.valueNamed", { name })}
            >
              <SelectValue>{t(words[value][0])}</SelectValue>
            </SelectTrigger>
            <SelectContent position="popper" className="max-w-72">
              {(["allow", "ask"] as const).map((one) => (
                <SelectItem key={one} value={one}>
                  <span className="flex flex-col items-start">
                    <span className="font-semibold">{t(words[one][0])}</span>
                    <span className="text-xs whitespace-normal text-muted-foreground">
                      {t(words[one][1])}
                    </span>
                  </span>
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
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
      {!signInAgain && !off && !blocked && asks && provider === "" && (
        <p className="text-xs text-muted-foreground">
          {t("botConnectors.byHand")}
        </p>
      )}
    </li>
  );
}

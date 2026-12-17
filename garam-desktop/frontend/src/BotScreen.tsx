import { Button } from "@garam/design/ui/button";
import { ListChecksIcon, SettingsIcon } from "lucide-react";
import { type KeyboardEvent, useEffect, useRef, useState } from "react";

import { BotChat } from "./BotChat";
import { BotSettings } from "./BotSettings";
import { BotWork } from "./BotWork";
import { DeleteDialog } from "./DeleteDialog";
import { Dot } from "./Dot";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import { administers } from "./organization";
import { PauseDialog } from "./PauseDialog";
import { type Bot, type Core, StopMode } from "./place";
import { RestartDialog } from "./RestartDialog";
import { clock, stateOf } from "./state";
import type { Undoable } from "./Toast";

// The reasons a stopped workspace is started again on the word of one
// who administers the bot's organization (bot ADR 0093): its place's
// stop for its network use, and a Machine of the organization's default
// cluster stopped for a full disk, which is stopped again while the
// disk is still full (garam#2941).
const STARTED_ON_A_WORD = ["EgressLimit", "DiskFull"];

// Whether bot is a garam Bot whose place stopped its workspace for a
// reason a word starts it again from.
const startable = (bot: Bot) =>
  !!bot.garam &&
  !bot.stopped &&
  bot.available?.status !== "True" &&
  STARTED_ON_A_WORD.includes(bot.available?.reason ?? "");

// One Bot of this PC: the chat with it in the middle, and at the right,
// always open, what it works on and its settings. Pause or Resume is
// in the header.
export function BotScreen({
  name,
  bot,
  now,
  core,
  changed,
  paused,
}: {
  name: string;
  // Absent where the latest list no longer holds the Bot.
  bot?: Bot;
  now: number;
  core: Core;
  // The Bot was changed: the list is read again.
  changed: () => void;
  paused: (done: Undoable) => void;
}) {
  const t = useT();
  const format = useFormat();
  const [asking, setAsking] = useState<
    "pause" | "stop-now" | "restart" | "delete"
  >();
  const [tab, setTab] = useState<"work" | "settings">("work");
  const [draft, setDraft] = useState("");
  const box = useRef<HTMLTextAreaElement>(null);
  const [failure, setFailure] = useState<string>();
  // A change of the bot waits for its task, as the core holds it.
  const [pending, setPending] = useState(false);
  useEffect(() => {
    core.changePending(name).then(setPending, () => setPending(false));
  }, [core, name, bot]);
  const cancelChange = () => {
    setFailure(undefined);
    core.cancelChange(name).then(
      () => {
        setPending(false);
        changed();
      },
      (error: unknown) => setFailure(message(error, t)),
    );
  };
  // Whether the person administers the organization the Bot is
  // declared in, which a start of its workspace needs.
  const [admin, setAdmin] = useState(false);
  const org = bot && startable(bot) ? bot.garam!.org : undefined;
  useEffect(() => {
    setAdmin(false);
    if (!org) return;
    let live = true;
    core.organizationRole(org).then(
      (role) => live && setAdmin(administers(role)),
      () => live && setAdmin(false),
    );
    return () => {
      live = false;
    };
  }, [core, org]);
  // The stop a start was asked for, by when the place reported it: a
  // later stop is asked about anew.
  const [askedFor, setAskedFor] = useState<string>();
  const asked = !!bot?.available && askedFor === bot.available.since;
  const startWorkspace = (
    garam: { org: string; id: string },
    since: string,
  ) => {
    setFailure(undefined);
    core.startWorkspace(garam.org, garam.id).then(
      () => {
        setAskedFor(since);
        changed();
      },
      (error: unknown) => setFailure(message(error, t)),
    );
  };
  const close = () => setAsking(undefined);
  const start = () => {
    setFailure(undefined);
    core.start(name).then(changed, (error: unknown) => {
      setFailure(message(error, t));
    });
  };
  if (!bot) {
    return (
      <p className="p-6 text-sm text-muted-foreground">{t("botScreen.gone")}</p>
    );
  }
  const state = stateOf(bot, t, (at) => clock(at, format.time));
  const tabs = [
    ["work", t("work.tab"), ListChecksIcon],
    ["settings", t("settings.tab"), SettingsIcon],
  ] as const;
  // Arrow keys, Home and End move between the tabs, as a tablist does.
  const moveTab = (event: KeyboardEvent, from: "work" | "settings") => {
    const at = tabs.findIndex(([key]) => key === from);
    const to =
      event.key === "ArrowRight"
        ? (at + 1) % tabs.length
        : event.key === "ArrowLeft"
          ? (at + tabs.length - 1) % tabs.length
          : event.key === "Home"
            ? 0
            : event.key === "End"
              ? tabs.length - 1
              : undefined;
    if (to === undefined) return;
    event.preventDefault();
    setTab(tabs[to][0]);
    document.getElementById(`${name}-tab-${tabs[to][0]}`)?.focus();
  };
  return (
    <div className="flex min-h-0 flex-1">
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-16 shrink-0 items-center gap-3 border-b px-6">
          <HubAvatar id={name} size={40} />
          <div className="min-w-0 flex-1">
            <h1 className="truncate text-xl font-bold tracking-tight">
              {name}
            </h1>
            <p className="flex items-center gap-1.5 text-[13px] text-muted-foreground">
              <Dot kind={state.kind} />
              {t(`state.${state.kind}`)}
            </p>
          </div>
          {admin && startable(bot) && !asked && (
            <Button
              variant="outline"
              onClick={() => startWorkspace(bot.garam!, bot.available!.since)}
            >
              {t("botScreen.startWorkspace")}
            </Button>
          )}
          {bot.stopped ? (
            <Button variant="outline" onClick={start}>
              {t("botScreen.resume")}
            </Button>
          ) : bot.stopping ? (
            <Button variant="outline" onClick={start}>
              {t("botScreen.dontPause")}
            </Button>
          ) : (
            <Button variant="outline" onClick={() => setAsking("pause")}>
              {t("botScreen.pauseButton")}
            </Button>
          )}
        </header>
        {failure && (
          <p role="alert" className="px-6 pt-3 text-xs text-danger">
            {failure}
          </p>
        )}
        {asked && startable(bot) && (
          <p role="status" className="px-6 pt-3 text-xs text-muted-foreground">
            {t("botScreen.workspaceAsked")}
          </p>
        )}
        {state.kind === "pausing" && bot.activity.current && (
          <div className="flex items-center gap-2 border-b px-6 py-2">
            {pending && (
              <p className="text-xs text-muted-foreground">
                {t("botScreen.changeWaits")}
              </p>
            )}
            <div className="ml-auto flex gap-2">
              {pending && (
                <Button size="sm" variant="outline" onClick={cancelChange}>
                  {t("botScreen.cancelChange")}
                </Button>
              )}
              <Button
                size="sm"
                variant="outline"
                onClick={() => setAsking("stop-now")}
              >
                {t("botScreen.stopTask")}
              </Button>
            </div>
          </div>
        )}
        <BotChat
          core={core}
          bot={name}
          draft={draft}
          setDraft={setDraft}
          boxRef={box}
        />
      </div>
      <aside
        aria-label={t("work.panel", { name })}
        className="flex w-[300px] shrink-0 flex-col border-l bg-muted/30"
      >
        <div
          role="tablist"
          className="flex h-16 shrink-0 items-center gap-1 border-b px-3"
        >
          {tabs.map(([key, label, Icon]) => (
            <button
              key={key}
              id={`${name}-tab-${key}`}
              type="button"
              role="tab"
              aria-selected={tab === key}
              aria-controls={`${name}-panel`}
              tabIndex={tab === key ? 0 : -1}
              onClick={() => setTab(key)}
              onKeyDown={(event) => moveTab(event, key)}
              className="flex h-8 items-center gap-1.5 rounded-lg px-3 text-[13px] font-semibold text-muted-foreground hover:bg-muted aria-selected:bg-primary/10 aria-selected:text-primary"
            >
              <Icon aria-hidden className="size-3.5" />
              {label}
            </button>
          ))}
        </div>
        <div
          role="tabpanel"
          id={`${name}-panel`}
          aria-labelledby={`${name}-tab-${tab}`}
          className="min-h-0 flex-1 overflow-y-auto"
        >
          {tab === "work" ? (
            <BotWork
              core={core}
              bot={bot}
              openLink={core.openLink}
              quote={(words) => {
                setDraft((now) => `${now ? `${now}\n` : ""}> ${words}\n\n`);
                box.current?.focus();
              }}
            />
          ) : (
            <BotSettings
              core={core}
              bot={bot}
              now={now}
              changed={changed}
              restart={() => setAsking("restart")}
              remove={() => setAsking("delete")}
            />
          )}
        </div>
      </aside>
      {(asking === "pause" || asking === "stop-now") && (
        <PauseDialog
          bot={bot}
          now={now}
          stop={(mode) => core.stop(name, mode)}
          close={close}
          paused={paused}
          initial={asking === "stop-now" ? StopMode.StopNow : undefined}
        />
      )}
      {asking === "restart" && (
        <RestartDialog
          bot={bot}
          now={now}
          restart={() => core.restart(name)}
          close={() => {
            close();
            changed();
          }}
        />
      )}
      {asking === "delete" && (
        <DeleteDialog
          bot={bot}
          now={now}
          remove={async () => {
            const answer = await core.deleteBot(name);
            if (answer.deleted) changed();
            return !answer.afterCurrentUnsupported;
          }}
          close={close}
        />
      )}
    </div>
  );
}

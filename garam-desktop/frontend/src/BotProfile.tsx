import { useStars } from "./stars";
import { Button } from "@garam/design/ui/button";
import { useHeldScroll } from "@garam/design/hooks/use-held";
import { CpuIcon, MessageSquareIcon, ServerIcon, XIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { useDropDraftsTo } from "./drafts";

import { declaredAI, tellingOf, useAIWords } from "./botAI";
import { BotScreen } from "./BotScreen";
import { BotSettings } from "./BotSettings";
import { BotWork } from "./BotWork";
import { CheckTasks } from "./CheckTasks";
import { DeleteDialog } from "./DeleteDialog";
import { Dot } from "./Dot";
import type { ChatBot, HubCore } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import { administers } from "./organization";
import { PauseDialog } from "./PauseDialog";
import { PlacedStatus } from "./PlacedStatus";
import { type Bot, type Core, StopMode } from "./place";
import { RestartDialog } from "./RestartDialog";
import { StarButton } from "./StarButton";
import { clock, stateOf } from "./state";
import type { Undoable } from "./Toast";
import { usePolled } from "./usePolled";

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

// Where a bot runs, as one small tag: its owner's PC, or a cluster of
// the organization, which where names.
export function PlaceTag({ where }: { where?: string }) {
  const t = useT();
  const Icon = where === undefined ? CpuIcon : ServerIcon;
  return (
    <span
      title={where}
      className="inline-flex h-5 shrink-0 items-center gap-1 rounded-full bg-muted px-2 text-xs font-medium whitespace-nowrap text-muted-foreground"
    >
      <Icon aria-hidden className="size-3" />
      {where === undefined ? t("place.personalPc") : t("place.cluster")}
    </span>
  );
}

// The panel a bot's profile fills at the right of a screen, the same
// beside its chat and beside the list of bots (ADR-0365).
function Panel({
  name,
  close,
  children,
}: {
  name: string;
  close: () => void;
  children: ReactNode;
}) {
  const scrolled = useHeldScroll({ org: "", screen: "botProfile", id: name });
  const t = useT();
  const panel = useRef<HTMLElement>(null);
  // Focus moves into the panel as it opens, and back to what opened it
  // as it closes, where the panel held it.
  useEffect(() => {
    const at = panel.current!;
    const opener =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    at.focus();
    return () => {
      const now = document.activeElement;
      if (
        opener?.isConnected &&
        (!now || now === document.body || at.contains(now))
      ) {
        opener.focus();
      }
    };
  }, []);
  return (
    // Where the window is too narrow for both, the panel lies over what
    // it was opened from.
    <aside
      ref={panel}
      tabIndex={-1}
      aria-label={t("botProfile.label", { name })}
      onKeyDown={(event) => {
        // An Escape that cancels an input method's composition is the
        // input method's; one in a field or in a dialog the panel opened
        // is theirs.
        if (
          event.key !== "Escape" ||
          event.nativeEvent.isComposing ||
          event.keyCode === 229
        ) {
          return;
        }
        const target = event.target as HTMLElement;
        if (
          !event.currentTarget.contains(target) ||
          target.closest("input, textarea, select, [contenteditable]")
        ) {
          return;
        }
        event.preventDefault();
        close();
      }}
      className="flex w-[360px] shrink-0 flex-col border-l bg-background outline-none max-lg:absolute max-lg:inset-y-0 max-lg:right-0 max-lg:z-30 max-lg:shadow-lg max-md:fixed max-md:left-0 max-md:w-full max-md:border-l-0"
    >
      <div className="flex h-12 shrink-0 items-center justify-between border-b pr-2 pl-5 text-sm font-semibold">
        {t("botProfile.title")}
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("botProfile.close")}
          title={t("botProfile.close")}
          onClick={close}
        >
          <XIcon aria-hidden />
        </Button>
      </div>
      <div ref={scrolled} className="min-h-0 flex-1 overflow-y-auto">
        {children}
      </div>
    </aside>
  );
}

// The top of a profile: the bot drawn large, its name, how it is,
// where it runs and on which AI, and what can be done with it.
function Top({
  avatar,
  name,
  state,
  where,
  ai,
  source,
  star,
  children,
}: {
  // Whether the bot can be starred; its avatar is its id.
  star?: boolean;
  avatar: string;
  name: string;
  state: ReactNode;
  // The cluster it runs on; absent for this PC.
  where?: string;
  // The company and model it runs on, in words, and who says so.
  ai?: string;
  source?: string;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-1.5 border-b px-5 pt-5 pb-4 text-center">
      <HubAvatar id={avatar} size={72} />
      <h2 className="mt-1 text-lg font-semibold">{name}</h2>
      <p className="flex items-center gap-2 text-[13px] text-muted-foreground">
        {state}
        <PlaceTag where={where} />
      </p>
      {ai && <p className="text-[13px]">{ai}</p>}
      {source && <p className="text-xs text-muted-foreground">{source}</p>}
      <div className="mt-2 flex flex-wrap justify-center gap-2">
        {children}
        {star && <StarButton kind="bot" id={avatar} name={name} />}
      </div>
    </div>
  );
}

export function ChatButton({ chat }: { chat: () => void }) {
  const t = useT();
  return (
    <Button size="sm" onClick={chat}>
      <MessageSquareIcon aria-hidden />
      {t("botProfile.chat")}
    </Button>
  );
}

// The profile of a bot of this PC: how it is, Pause or Resume, what it
// works on and its settings. chat opens its chat where the profile is
// not beside it; children are what the space adds, its registration
// with the organization.
export function BotProfile({
  core,
  name,
  bot,
  now,
  changed,
  paused,
  close,
  chat,
  quote,
  children,
}: {
  core: Core;
  name: string;
  // Absent where the latest list no longer holds the Bot.
  bot?: Bot;
  now: number;
  // The Bot was changed: the list is read again.
  changed: () => void;
  paused: (done: Undoable) => void;
  close: () => void;
  chat?: () => void;
  // Puts words into the chat beside the profile.
  quote?: (words: string) => void;
  children?: ReactNode;
}) {
  const t = useT();
  const format = useFormat();
  const words = useAIWords(core);
  const byPc = useByPc();
  const stars = useStars();
  const registrations = usePolled(core.registrations);
  const dropDrafts = useDropDraftsTo(name);
  const [asking, setAsking] = useState<
    "pause" | "stop-now" | "restart" | "delete"
  >();
  const [failure, setFailure] = useState<string>();
  // A change of the bot waits for its task, as the core holds it.
  const [pending, setPending] = useState(false);
  useEffect(() => {
    core.changePending(name).then(setPending, () => setPending(false));
  }, [core, name, bot]);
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
  if (!bot) {
    return (
      <Panel name={name} close={close}>
        <p className="p-5 text-sm text-muted-foreground">
          {t("botScreen.gone")}
        </p>
      </Panel>
    );
  }
  const fail = (error: unknown) => setFailure(message(error, t));
  const start = () => {
    setFailure(undefined);
    core.start(name).then(changed, fail);
  };
  const startWorkspace = (
    garam: { org: string; id: string },
    since: string,
  ) => {
    setFailure(undefined);
    core.startWorkspace(garam.org, garam.id).then(() => {
      setAskedFor(since);
      changed();
    }, fail);
  };
  const cancelChange = () => {
    setFailure(undefined);
    core.cancelChange(name).then(() => {
      setPending(false);
      changed();
    }, fail);
  };
  const closeDialog = () => setAsking(undefined);
  const state = stateOf(bot, t, (at) => clock(at, format.time));
  return (
    <Panel name={name} close={close}>
      <Top
        star
        avatar={name}
        name={name}
        state={
          <span className="flex items-center gap-1.5">
            <Dot kind={state.kind} />
            {t(`state.${state.kind}`)}
          </span>
        }
        ai={words(declaredAI(bot))}
        source={byPc(tellingOf(bot, registrations.data ?? []))}
      >
        {chat && <ChatButton chat={chat} />}
        <CheckTasks core={core} to={name} />
        {admin && startable(bot) && !asked && (
          <Button
            size="sm"
            variant="outline"
            onClick={() => startWorkspace(bot.garam!, bot.available!.since)}
          >
            {t("botScreen.startWorkspace")}
          </Button>
        )}
        {bot.stopped ? (
          <Button size="sm" variant="outline" onClick={start}>
            {t("botScreen.resume")}
          </Button>
        ) : bot.stopping ? (
          <Button size="sm" variant="outline" onClick={start}>
            {t("botScreen.dontPause")}
          </Button>
        ) : (
          <Button
            size="sm"
            variant="outline"
            onClick={() => setAsking("pause")}
          >
            {t("botScreen.pauseButton")}
          </Button>
        )}
      </Top>
      {failure && (
        <p role="alert" className="px-5 pt-3 text-xs text-danger">
          {failure}
        </p>
      )}
      {asked && startable(bot) && (
        <p role="status" className="px-5 pt-3 text-xs text-muted-foreground">
          {t("botScreen.workspaceAsked")}
        </p>
      )}
      {state.kind === "pausing" && bot.activity.current && (
        <div className="flex flex-wrap items-center gap-2 border-b px-5 py-2">
          {pending && (
            <p className="text-xs text-muted-foreground">
              {t("botScreen.changeWaits")}
            </p>
          )}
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
      )}
      {children && (
        <div className="flex flex-col gap-2 border-b px-5 py-4">{children}</div>
      )}
      <section aria-label={t("work.tab")} className="border-b pb-2">
        <h3 className="px-4 pt-3 text-sm font-semibold">{t("work.tab")}</h3>
        <BotWork core={core} bot={bot} openLink={core.openLink} quote={quote} />
      </section>
      <section aria-label={t("screen.tab")} className="border-b pb-2">
        <h3 className="px-4 pt-3 text-sm font-semibold">{t("screen.tab")}</h3>
        <BotScreen core={core} bot={name} />
      </section>
      <BotSettings
        core={core}
        bot={bot}
        now={now}
        changed={changed}
        restart={() => setAsking("restart")}
        remove={() => setAsking("delete")}
      />
      {(asking === "pause" || asking === "stop-now") && (
        <PauseDialog
          bot={bot}
          now={now}
          stop={(mode) => core.stop(name, mode)}
          close={closeDialog}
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
            closeDialog();
            changed();
          }}
        />
      )}
      {asking === "delete" && (
        <DeleteDialog
          bot={bot}
          now={now}
          remove={async (withChat) => {
            // The chat goes first, while the bot is there to stop and
            // to forget what it keeps of it (ADR-0413). One kept is
            // archived, to be read only.
            if (withChat) {
              await core.deleteChat(name);
              if (stars.starred("chat", name))
                stars.toggle({ kind: "chat", id: name, name });
            } else await core.setChat(name, { archived: true });
            const answer = await core.deleteBot(name);
            if (answer.deleted) changed();
            // Deleted now, or once its task ends.
            if (!answer.afterCurrentUnsupported) dropDrafts();
            return !answer.afterCurrentUnsupported;
          }}
          close={closeDialog}
        />
      )}
    </Panel>
  );
}

// Says that a PC reports the AI and when its organization was told, and
// nothing where there is no organization to report to.
function useByPc() {
  const t = useT();
  const format = useFormat();
  return (telling?: { at?: string }) =>
    telling &&
    (telling.at
      ? t("ai.byPcAt", {
          at: format.dateTime(telling.at, {
            dateStyle: "medium",
            timeStyle: "short",
          }),
        })
      : t("ai.byPc"));
}

// The profile of a bot an organization placed on one of its clusters:
// how garam judges it, where it runs and on which AI. This PC holds
// nothing more of it (ADR-0303).
export function ClusterProfile({
  core,
  bot,
  close,
  chat,
}: {
  core: Pick<HubCore, "chatBotAvailability" | "checkTasks"> &
    Pick<Core, "engines">;
  bot: ChatBot;
  close: () => void;
  chat?: () => void;
}) {
  const words = useAIWords(core);
  return (
    <Panel name={bot.name} close={close}>
      <Top
        star
        avatar={bot.grn}
        name={bot.name}
        where={bot.instanceName}
        ai={words(bot.ai)}
        state={<PlacedStatus core={core} bot={bot} />}
      >
        {chat && <ChatButton chat={chat} />}
        <CheckTasks core={core} to={bot.grn} />
      </Top>
    </Panel>
  );
}

// The profile of a registration with no bot on this PC: a request
// that waits for an administrator, or one whose bot left the PC. It
// says where the registration stands; children are what can be done.
export function RegistrationProfile({
  name,
  avatar,
  state,
  ai,
  toldAt,
  close,
  children,
}: {
  name: string;
  avatar: string;
  state: string;
  // The AI in words, and when garam was told it by the PC that runs the
  // bot; absent where it was not told.
  ai: string;
  toldAt?: string;
  close: () => void;
  children: ReactNode;
}) {
  const byPc = useByPc();
  return (
    <Panel name={name} close={close}>
      <Top
        avatar={avatar}
        name={name}
        state={state}
        ai={ai}
        source={byPc(toldAt ? { at: toldAt } : undefined)}
      >
        {null}
      </Top>
      <div className="flex flex-col gap-2 px-5 py-4">{children}</div>
    </Panel>
  );
}

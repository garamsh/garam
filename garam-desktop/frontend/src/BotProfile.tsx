import { type Kept, useTellKept } from "./KeptNotices";
import { useStars } from "./stars";
import {
  PlaceTag as Tag,
  ProfilePanel,
  ProfileTop,
} from "@garam/design/bots/profile";
import { Button } from "@garam/design/ui/button";
import { useHeldScroll } from "@garam/design/hooks/use-held";
import { MessageSquareIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { useDropDraftsTo } from "./drafts";

import { declaredAI, useAIWords } from "./botAI";
import { BotScreen } from "./BotScreen";
import { BotSettings } from "./BotSettings";
import { BotWords } from "./BotWords";
import { BotWork } from "./BotWork";
import { CheckTasks } from "./CheckTasks";
import { DeleteDialog } from "./DeleteDialog";
import { Dot } from "./Dot";
import type { ChatBot, HubCore } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import { useNames } from "./names";
import { administers } from "./organization";
import { PauseDialog } from "./PauseDialog";
import { PlacedStatus } from "./PlacedStatus";
import { type Bot, type Core, DeleteStep, StopMode } from "./place";
import { RestartDialog } from "./RestartDialog";
import { StarButton } from "./StarButton";
import { dayClock } from "./dayClock";
import { botStateWord, clock, stateOf } from "./state";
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

// Where a bot runs: this PC, or a cluster of the organization, which
// where names.
export function PlaceTag({ where }: { where?: string }) {
  const t = useT();
  return (
    <Tag
      place={where === undefined ? "pc" : "cluster"}
      title={where}
      label={where === undefined ? t("place.personalPc") : t("place.cluster")}
    />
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
    <BotWords>
      <ProfilePanel
        ref={panel}
        name={name}
        close={close}
        bodyRef={scrolled}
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
        className="w-[360px] shrink-0 max-lg:absolute max-lg:inset-y-0 max-lg:right-0 max-lg:z-30 max-lg:shadow-lg max-md:fixed max-md:left-0 max-md:w-full max-md:border-l-0"
      >
        {children}
      </ProfilePanel>
    </BotWords>
  );
}

// The top of a profile: the bot drawn large, its name, how it is,
// where it runs and on which AI, and what can be done with it.
function Top({
  avatar,
  name,
  state,
  where,
  away,
  ai,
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
  // Where it runs is not known: no bot of this PC and none of a cluster.
  away?: boolean;
  // The model it runs on, in words.
  ai?: string;
  children: ReactNode;
}) {
  return (
    <ProfileTop
      avatar={<HubAvatar id={avatar} size={72} />}
      name={name}
      state={state}
      place={away ? undefined : <PlaceTag where={where} />}
      actions={
        <>
          {children}
          {star && <StarButton kind="bot" id={avatar} name={name} />}
        </>
      }
    >
      {ai && <p className="text-[13px]">{ai}</p>}
    </ProfileTop>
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
  const stars = useStars();
  const dropDrafts = useDropDraftsTo(name);
  const [asking, setAsking] = useState<
    "pause" | "stop-now" | "restart" | "delete"
  >();
  const [failure, setFailure] = useState<string>();
  const tellKept = useTellKept();
  // What stayed of the chat deleted with the bot, said once the delete
  // dialog is gone, whether it closed or the bot took the profile away.
  const left = useRef<Kept>(undefined);
  useEffect(() => {
    if (asking !== "delete") return;
    return () => {
      if (left.current) tellKept(name, left.current);
      left.current = undefined;
    };
  }, [asking === "delete"]);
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
  const called = useNames(core)(name);
  if (!bot) {
    return (
      <Panel name={called} close={close}>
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
  const state = stateOf(
    bot,
    t,
    (at) => clock(at, format.time),
    (at) => dayClock(at, format),
  );
  return (
    <Panel name={called} close={close}>
      <Top
        star
        avatar={name}
        name={called}
        state={
          state.kind !== "unreported" && (
            <span className="flex items-center gap-1.5">
              <Dot kind={state.kind} />
              {botStateWord(state.kind, t)}
            </span>
          )
        }
        ai={words(declaredAI(bot))}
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
      <BotScreen core={core} bot={name} />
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
          bot={{ ...bot, name: called }}
          now={now}
          stop={(mode) => core.stop(name, mode)}
          close={closeDialog}
          paused={paused}
          initial={asking === "stop-now" ? StopMode.StopNow : undefined}
        />
      )}
      {asking === "restart" && (
        <RestartDialog
          bot={{ ...bot, name: called }}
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
          bot={{ ...bot, name: called }}
          now={now}
          openFolders={() => core.openBotFolders(name)}
          remove={async (withChat, permanent) => {
            // Asked before anything is deleted or stopped, so that a bot
            // that has to be kept stays as it was.
            const check = await core.checkDelete(name, permanent);
            if (check.tooOld) return "tooOld";
            if (check.trashUnavailable) return "noTrash";
            if (check.mounted) return "mounted";
            const answer = await core.deleteBot(name, {
              conversations: withChat,
              permanent,
            });
            if (answer.trashUnavailable) return "noTrash";
            // Asked again, a chat deleted before answers that nothing
            // stayed.
            const { keptBy, botRemoved } = answer.kept;
            if (keptBy || botRemoved) left.current = answer.kept;
            const chatGone =
              answer.deleted || answer.left === DeleteStep.StepBot;
            if (withChat && chatGone && stars.starred("chat", name))
              stars.toggle({ kind: "chat", id: name, name });
            // The bot is stopped, and what the earlier steps removed is
            // gone, which the screens read again.
            if (answer.left) {
              changed();
              return {
                left: answer.left,
                mounted: answer.mounted,
                withChat,
              };
            }
            if (answer.deleted) changed();
            // Deleted now, or once its task ends.
            if (!answer.afterCurrentUnsupported) dropDrafts();
            return answer.afterCurrentUnsupported ? "tooOld" : "done";
          }}
          close={closeDialog}
        />
      )}
    </Panel>
  );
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
  close,
  children,
}: {
  name: string;
  avatar: string;
  state: string;
  // The model in words.
  ai: string;
  close: () => void;
  children: ReactNode;
}) {
  return (
    <Panel name={name} close={close}>
      <Top avatar={avatar} name={name} state={state} ai={ai} away>
        {null}
      </Top>
      <div className="flex flex-col gap-2 px-5 py-4">{children}</div>
    </Panel>
  );
}

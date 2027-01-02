import { type Kept, useTellKept } from "../chat/KeptNotices";
import { useStars } from "../components/stars";
import { usePanelKeys } from "../lib/usePanelKeys";
import { SettingsButton } from "@garam/design/settings/frame";
import {
  BotPage,
  type BotTab,
  PlaceTag as Tag,
  ProfilePanel,
  ProfileTop,
} from "@garam/design/bots/profile";
import { Button } from "@garam/design/ui/button";
import { useHeld, useHeldScroll } from "@garam/design/hooks/use-held";
import { MessageSquareIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { useDropDraftsTo } from "../chat/drafts";

import { PartsNotice } from "./PartsNotice";
import { declaredAI, useAIWords } from "./botAI";
import { BotScreen } from "./BotScreen";
import { BotSettings } from "./BotSettings";
import { useLeftWork } from "./useLeftWork";
import { useWorkersOn } from "./useWorkersOn";
import { Automations } from "./Automations";
import { BotMenu } from "./BotTable";
import { BotWords } from "./BotWords";
import { BotInbox } from "./BotInbox";
import { BotWork } from "./BotWork";
import { CheckTasks } from "./CheckTasks";
import { DeleteDialog } from "./DeleteDialog";
import { Dot } from "./Dot";
import type { ChatBot, HubCore } from "../core/hub";
import { SuggestionSetting, suggests } from "./SuggestionSetting";
import { HubAvatar } from "../components/HubAvatar";
import { ClusterState } from "./ClusterState";
import { useFormat, useT } from "../i18n";
import { HELP, HelpLink } from "../lib/help";
import { usePlatform } from "../lib/platform";
import { message } from "../lib/message";
import { useNames } from "../lib/names";
import { NotIsolated, useUnisolated } from "./NotIsolated";
import { administers } from "../core/organization";
import { PauseDialog } from "./PauseDialog";
import { PlacedStatus } from "./PlacedStatus";
import { type Bot, type Core, DeleteStep, StopMode } from "../core/place";
import { RestartDialog } from "./RestartDialog";
import { StarButton } from "../components/StarButton";
import { dayClock } from "../lib/dayClock";
import { botStateWord, clock, stateOf } from "./state";
import { BotBlocked } from "./BotBlocked";
import type { Undoable } from "../components/Toast";

// What holds the tab of a bot's own page that shows.
export const botPageTab = (name: string) => ({
  org: "",
  screen: "botPage",
  id: name,
});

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
  const keys = usePanelKeys(close);
  return (
    // Where the window is too narrow for both, the panel lies over what
    // it was opened from.
    <BotWords>
      <ProfilePanel {...keys} name={name} close={close} bodyRef={scrolled}>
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

// What a bot's own page takes beside what its panel does.
export interface BotPageOf {
  // The list it was opened from.
  back: { label: string; go: () => void };
  // What the bot is for, in a line.
  about?: string;
  // The Skills tab, which says how many it lists.
  skills: (counted: (count: number) => void) => ReactNode;
  // The page of the new frame: chat and the bot's menu at its head, and
  // its skills and what it was written listed with what it is doing.
  framed?: boolean;
  // The tasks the bot is on, listed above its skills.
  tasks?: ReactNode;
}

// One of the lists the new frame's page shows under what a bot is doing.
function ListedSection({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  return (
    <section aria-label={title} className="border-b py-3">
      <h2 className="px-4 pb-2 text-name font-bold">{title}</h2>
      {children}
    </section>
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
  removing,
  asked: removeAsked,
  page,
  skillsLine,
  showConnectors,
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
  // The list's row asked to delete the bot; asked says it was heard.
  removing?: boolean;
  asked?: () => void;
  // The bot's own page in place of the panel (ADR-0435).
  page?: BotPageOf;
  // The panel's line of the bot's skills.
  skillsLine?: ReactNode;
  // Set where the bot's connector settings were asked for, and called once
  // they are open.
  showConnectors?: () => void;
  children?: ReactNode;
}) {
  const t = useT();
  const format = useFormat();
  const words = useAIWords(core);
  const stars = useStars();
  // Folders in a separate space are not this computer's to open.
  const { botsApart } = usePlatform();
  const dropDrafts = useDropDraftsTo(name);
  const [asking, setAsking] = useState<
    "pause" | "stop-now" | "restart" | "delete"
  >();
  const [failure, setFailure] = useState<string>();
  const workersOn = useWorkersOn(core);
  const leftWork = useLeftWork(core, name, workersOn);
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
  useEffect(() => {
    if (!removing) return;
    setAsking("delete");
    removeAsked?.();
  }, [removing]);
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
  const unisolated = useUnisolated(core);
  const [tab, setTab] = useHeld<BotTab>(botPageTab(name), "doing");
  useEffect(() => {
    if (showConnectors) setTab("settings");
  }, [showConnectors, setTab]);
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
    core.start(name).then((answer) => {
      changed();
      if (answer.notReconnected) setFailure(t("place.notReconnected"));
    }, fail);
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
  const head = state.kind !== "unreported" && (
    <span className="flex items-center gap-1.5">
      <Dot kind={state.kind} />
      {botStateWord(state.kind, t)}
      {(state.kind === "unresponsive" || state.kind === "failed") && (
        <HelpLink place={HELP.botStuck} />
      )}
    </span>
  );
  const startButton = admin && startable(bot) && !asked && (
    <Button
      size="sm"
      variant="outline"
      onClick={() => startWorkspace(bot.garam!, bot.available!.since)}
    >
      {t("botScreen.startWorkspace")}
    </Button>
  );
  const pauseButton = bot.stopped ? (
    <Button size="sm" variant="outline" onClick={start}>
      {t("botScreen.resume")}
    </Button>
  ) : bot.stopping ? (
    <Button size="sm" variant="outline" onClick={start}>
      {t("botScreen.dontPause")}
    </Button>
  ) : (
    <Button size="sm" variant="outline" onClick={() => setAsking("pause")}>
      {t("botScreen.pauseButton")}
    </Button>
  );
  const notices = (
    <>
      <BotBlocked state={state} harness={bot.harness} />
      {bot.garam && (
        <ClusterState core={core} org={bot.garam.org} id={bot.garam.id} />
      )}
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
        <div className="flex flex-col gap-2 border-b px-5 py-4 empty:hidden">
          {children}
        </div>
      )}
    </>
  );
  const work = (
    <>
      <section aria-label={t("work.tab")} className="border-b pb-2">
        <h3 className="px-4 pt-3 text-sm font-semibold">{t("work.tab")}</h3>
        <BotWork core={core} bot={bot} openLink={core.openLink} quote={quote} />
      </section>
      <BotScreen core={core} bot={name} />
    </>
  );
  const settings = (
    <BotSettings
      core={core}
      bot={bot}
      called={called}
      now={now}
      changed={changed}
      restart={() => setAsking("restart")}
      remove={() => setAsking("delete")}
      pause={page && pauseButton}
      showConnectors={showConnectors}
      workersOn={workersOn}
      leftWork={leftWork}
    />
  );
  const dialogs = (
    <>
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
          openFolders={botsApart ? undefined : () => core.openBotFolders(name)}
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
              answer.deleted ||
              answer.left === DeleteStep.StepSecrets ||
              answer.left === DeleteStep.StepBot;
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
    </>
  );
  if (page)
    return (
      <BotWords>
        <BotPage
          avatar={<HubAvatar id={name} size={52} />}
          name={called}
          mark={unisolated.has(name) && <NotIsolated />}
          about={page.about}
          back={page.back}
          inbox={
            page.framed ? undefined : (
              <BotInbox core={core} bot={name} name={called} />
            )
          }
          actions={
            page.framed ? (
              <div className="flex items-center gap-2 max-md:hidden">
                {chat && (
                  <SettingsButton className="rounded-row" onClick={chat}>
                    {t("menu.chat")}
                  </SettingsButton>
                )}
                <BotMenu
                  name={called}
                  bot={bot}
                  start={start}
                  pause={() => setAsking("pause")}
                  remove={() => setAsking("delete")}
                />
              </div>
            ) : (
              chat && (
                <SettingsButton
                  className="rounded-row max-md:hidden"
                  onClick={chat}
                >
                  {t("menu.chat")}
                </SettingsButton>
              )
            )
          }
          more={
            <BotMenu
              name={called}
              bot={bot}
              start={start}
              pause={() => setAsking("pause")}
              remove={() => setAsking("delete")}
              chat={chat}
            />
          }
          tab={tab}
          show={setTab}
          doing={
            <div className="flex flex-col">
              <PartsNotice bot={name} />
              <div className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b px-4 pb-3 text-[13px] text-muted-foreground">
                {head}
                <PlaceTag />
                <span>{words(declaredAI(bot))}</span>
                <span className="ml-auto flex items-center gap-2">
                  <CheckTasks core={core} to={name} />
                  {startButton}
                  <StarButton kind="bot" id={name} name={called} />
                </span>
              </div>
              {notices}
              {work}
              {page.framed && (
                <>
                  {page.tasks && (
                    <div className="border-b px-4 py-3">{page.tasks}</div>
                  )}
                  <ListedSection title={t("botProfile.skills")}>
                    {page.skills(() => {})}
                  </ListedSection>
                  <ListedSection title={t("botProfile.inbox")}>
                    <BotInbox core={core} bot={name} name={called} />
                  </ListedSection>
                </>
              )}
            </div>
          }
          automations={(counted) => (
            <Automations
              core={core}
              bot={name}
              openChat={chat && (() => chat())}
              counted={counted}
            />
          )}
          skills={page.framed ? undefined : page.skills}
          settings={settings}
        />
        {dialogs}
      </BotWords>
    );
  return (
    <Panel name={called} close={close}>
      <Top
        star
        avatar={name}
        name={called}
        state={head}
        ai={words(declaredAI(bot))}
      >
        {chat && <ChatButton chat={chat} />}
        <CheckTasks core={core} to={name} />
        {startButton}
        {pauseButton}
      </Top>
      {notices}
      {skillsLine}
      {work}
      {settings}
      {dialogs}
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
  core: Pick<
    HubCore,
    "chatBotAvailability" | "checkTasks" | "suggestions" | "setSuggestions"
  > &
    Pick<Core, "engines" | "computers">;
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
      <ClusterState
        core={core}
        // grn:<org>/iam/bot/<declaration id>
        org={bot.grn.slice(4, bot.grn.indexOf("/"))}
        id={bot.grn.slice(bot.grn.lastIndexOf("/") + 1)}
      />
      {suggests(bot.ai?.engine) && (
        <div className="px-5 py-4">
          <SuggestionSetting key={bot.grn} core={core} bot={bot.grn} />
        </div>
      )}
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

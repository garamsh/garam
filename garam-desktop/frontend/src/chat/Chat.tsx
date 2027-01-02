import { EmptyPane } from "@garam/design/components/empty-pane";
import { useHanded } from "@garam/design/hooks/use-handed";
import { useChatManage } from "./chatManage";
import { useHeld } from "@garam/design/hooks/use-held";
import { chatDraft } from "./drafts";
import {
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { EngineInstall } from "../auth/EngineInstall";
import { InstallOrGet } from "../engines/InstallOrGet";
import type { CoworkCore } from "../core/coworkCore";
import { LooksContext } from "../components/HubAvatar";
import { useT } from "../i18n";
import { useBotsHere, useNoBotsLine } from "../lib/platform";
import { parseBotLook } from "@garam/design/lib/bot-look";
import { FarConversation } from "../far/FarConversation";
import { FarLost } from "../far/FarLost";
import { Named } from "../far/Named";
import {
  ga,
  type FarBot,
  farID,
  FarsContext,
  isFar,
  LOST,
} from "../far/useFars";
import { useUnisolated } from "../bots/NotIsolated";
import { ChatList } from "./ChatList";
import { ChatPanel, type PanelView } from "./ChatPanel";
import { declaredAI, useAIWords } from "../bots/botAI";
import { ModelSetting } from "./ModelSetting";
import { Conversation } from "./Conversation";
import { ADDS } from "../auth/accounts";
import { modelKey } from "../bots/botModels";
import {
  type ChatBot,
  type HubCore,
  Kind,
  type Participant,
} from "../core/hub";
import { MessagesLoading } from "../components/Loading";
import { message } from "../lib/message";
import { NewChat } from "./NewChat";
import { type Core, type OpenedChat } from "../core/place";
import { limitEnds } from "../bots/state";
import { showingChat } from "./shownChat";
import { useWorks } from "./works";
import { usePolled } from "../lib/usePolled";
import { useClusterBots } from "./useClusterBots";
import { useKeptSince } from "./useKeptSince";
import { useBotPlaces } from "./useBotPlaces";
import { useClaudeState } from "./useClaudeState";
import { useChatReads } from "./useChatReads";
import { useSeveralChats } from "./useSeveralChats";
import { AllChatsPane } from "./AllChatsPane";
import { atWorkIn, newChatID, rowChats } from "./severalChats";
import { useChatRows } from "./useChatRows";
import { ChatProblems } from "./ChatProblems";

// What the chat screen asks of the core besides the hub: which bots
// work, where each runs and on which engine, and whether this PC's
// bots are signed in to Claude.
export type ChatCore = HubCore &
  Pick<
    Core,
    | "restart"
    | "listBots"
    | "readBot"
    | "engines"
    | "secrets"
    | "setModel"
    | "login"
    | "daemonStatus"
    | "presence"
    | "engineFetches"
    | "fetchEngine"
    | "stopFetchingEngine"
    | "openLink"
  >;

// The chats of the owner, one with each bot it runs, and the one
// opened: a person, or a bot another runs, gets a message in the
// Inbox. opened is a chat to open at its message, as a clicked
// notification asks, a new object each click. profile draws the
// profile of the bot a chat is with beside it (ADR-0365): this PC's by
// its name, a cluster's by itself. finding shows the dialog a chat is
// started from.
// A bot of another PC as the chat screens name one.
const asParticipant = (of: FarBot): Participant => ({
  id: of.id,
  kind: Kind.KindBot,
  name: of.bot.Name,
  role: "",
  look: of.bot.Look,
});

const NONE: readonly { id: string; name: string }[] = [];
// How long a chat of this PC waits to be opened by itself for the
// organizations to say whether theirs is later.
const ORG_WAIT_MS = 1_000;

// The chats are every one of the person's (ADR-0398): the bots this PC
// runs, and the bots each organization placed on its clusters that the
// person may chat with (ADR-0303), each named by the place it runs on
// as the console names it. Each organization is drawn as it answers: one
// that does not is named with a way to ask it again, and holds nothing
// else back.
export function Chat({
  core,
  opened,
  profile,
  newBot,
  signInToClaude,
  finding,
  setFinding,
  organizations = NONE,
  cowork,
  openCowork,
  openLink,
  openTask,
  toldUnreached = false,
  openDevices,
}: {
  core: ChatCore;
  // The Cowork a task made from a message goes to; without tasks in it,
  // none is made.
  cowork?: CoworkCore;
  openCowork?: (space: string, page: string, comment?: string) => void;
  openLink?: (url: string) => void;
  // Opens the tasks' screen on a task made from a message.
  openTask?: (space: string, task: string) => void;
  // A notice on the window already says a server was not reached.
  toldUnreached?: boolean;
  // The organizations joined.
  organizations?: readonly { id: string; name: string }[];
  opened?: OpenedChat;
  profile: (
    bot: { id: string; cluster?: ChatBot },
    close: () => void,
    quote: (words: string) => void,
  ) => ReactNode;
  // Asks for the card a bot is made with.
  newBot: () => void;
  // Opens where this PC's bots are signed in to Claude.
  signInToClaude: () => void;
  finding: boolean;
  setFinding: (finding: boolean) => void;
  // Opens Settings at the devices of remote use.
  openDevices?: () => void;
}) {
  const unisolated = useUnisolated(core);
  const t = useT();
  const noBots = useNoBotsLine();
  // Absent until the core answers.
  const [all, setAll] = useState<Participant[]>();
  const [failure, setFailure] = useState<string>();
  // The open bot's model is one its key refuses.
  const [lacking, setLacking] = useState(false);
  const [open, setOpen] = useHanded<Participant>("chat.open");
  // The bots of the owner's other PCs, and the one whose chat is open.
  const far = useContext(FarsContext);
  const farOpen = far.bots.find((of) => of.id === open?.id);
  const local = open && isFar(open.id) ? undefined : open;
  const looks = useContext(LooksContext);
  useKeptSince(core, local);
  // The message of the open chat a click asked to show.
  const [shown, setShown] = useState<OpenedChat>();
  // The participant a click named whom the hub does not hold.
  const [missing, setMissing] = useState<string>();
  // What the panel beside the chat shows, while it is open.
  const [panel, setPanel] = useHanded<PanelView>("chat.panel");
  // The opened last acted on, so a later read of the participants
  // does not open it again.
  const acted = useRef<OpenedChat>(undefined);
  const works = useWorks(core);
  // Counts the chats asked for by name, for the list to show its row.
  const [asks, setAsks] = useState(0);

  const words = useAIWords(core);
  // Where no bot runs the daemon is not asked.
  const botsHere = useBotsHere();
  const listBots = useCallback(
    async () => (botsHere ? await core.listBots() : undefined),
    [core, botsHere],
  );
  const listing = usePolled(listBots);

  const read = useCallback(() => {
    setFailure(undefined);
    core.participants().then(setAll, (error) => setFailure(message(error)));
  }, [core]);
  useEffect(read, [read]);
  const { asked, readCluster, pending, placedBots, failed, onCluster } =
    useClusterBots(core, organizations, open);
  const {
    chatsRead,
    orgChats,
    alone,
    last,
    unread,
    placedChats,
    orgsUnread,
    chatStates,
    byBot,
  } = useChatReads(core, asked);
  // Everyone the owner can chat with: the bots it runs, on this PC or
  // a cluster that has answered.
  const bots = useMemo(
    () =>
      all && [
        ...all.filter((one) => one.kind === "bot"),
        ...placedBots.map((one): Participant => ({
          id: one.grn,
          kind: Kind.KindBot,
          name: one.name,
          role: "",
          look: "",
        })),
      ],
    [all, placedBots],
  );
  const { where, whereFailure, signsHere, enginesFailure } = useBotPlaces(
    core,
    bots,
    onCluster,
  );
  const { noClaude, readClaude, accounts, noSandbox } = useClaudeState(
    core,
    local?.id,
  );
  const names = useMemo(
    () => new Map((bots ?? []).map((one) => [one.id, one.name])),
    [bots],
  );
  const several = useSeveralChats({
    core,
    byBot,
    works: works.data,
    names,
    changed: chatsRead.refresh,
  });
  const chatId = open && several.chatOf(open.id);
  const unbegun = !!open && chatId === newChatID(open.id);
  const [newChats, setNewChats] = useState(false);
  useEffect(() => {
    core.newChats().then(setNewChats, () => {});
  }, [core]);
  // A chat on the screen is not told of in a toast.
  useEffect(() => {
    showingChat(chatId);
    return () => showingChat(undefined);
  }, [chatId]);
  // The bot whose chats are all listed in the middle.
  const [listingOf, setListingOf] = useState<string>();
  // Another chat finds an open panel at its first view.
  const [panelOf, setPanelOf] = useState(chatId);
  if (panelOf !== chatId) {
    setPanelOf(chatId);
    if (panel) setPanel({ view: "chat" });
  }
  // The message being written to the open bot, held through the chat
  // being left and come back to.
  const [draft, setDraft] = useHeld(chatDraft(chatId), "");
  // Nothing of a chat just archived or deleted stays on screen, and the
  // chat that then shows was chosen by nobody.
  const dropped = useRef(false);
  const {
    shown: states,
    deleted,
    manage,
  } = useChatManage({
    core,
    chats: chatStates,
    changed: () => {
      chatsRead.refresh();
      orgChats.refresh();
      alone.refresh();
    },
    idsOf: (bot, act) => rowChats(bot, byBot.get(bot), act),
    closed: (ids) => {
      if (!open || !ids.includes(open.id)) return;
      dropped.current = true;
      setOpen(undefined);
      setPanel(undefined);
    },
  });
  const {
    allUnread,
    goneBots,
    asShown,
    chats,
    archived,
    placeRead,
    rows,
    recent,
  } = useChatRows({
    core,
    asked,
    all,
    bots,
    onCluster,
    open: local,
    organizations,
    listing,
    last,
    unread,
    placedChats,
    states,
    deleted,
  });
  // Long enough for the organizations to answer where they are going
  // to at once; a chat of this PC is not kept waiting for longer.
  const [waited, setWaited] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setWaited(true), ORG_WAIT_MS);
    return () => clearTimeout(timer);
  }, []);
  // The chat opened before the organizations answered: nobody chose it,
  // so it is not marked read until the owner does or writes to it.
  const [unchosen, setUnchosen] = useState<string>();
  // With nothing named, the latest chat shows, or the first bot where
  // there is none yet.
  useEffect(() => {
    if (open || opened || !bots || !chatsRead.data) return;
    // Which chat is the latest is not known until the organizations'
    // were answered or could not be, and one shown is marked read.
    const early = orgChats.data?.asked !== asked && !orgChats.failure;
    if (early && !(waited && last.size > 0)) return;
    // The latest chat may be with a bot still to be answered for.
    const latest = recent.keys().next().value;
    if (latest && pending && !bots.some((one) => one.id === latest)) return;
    const said = far.bots
      .filter((of) => of.bot.LastAt > 0 && !of.bot.Archived)
      .sort((a, b) => b.bot.LastAt - a.bot.LastAt)[0];
    const first =
      chats[0] ??
      (dropped.current
        ? undefined
        : (bots.find((one) => !states.get(one.id)?.archived) ??
          (said && asParticipant(said))));
    if (first) {
      setOpen(first);
      setUnchosen(early || dropped.current ? first.id : undefined);
    }
  }, [
    open,
    opened,
    bots,
    chatsRead.data,
    recent,
    chats,
    pending,
    asked,
    orgChats.data,
    orgChats.failure,
    waited,
    last,
    states,
    far.bots,
  ]);
  // What was not delivered shows where the chat it was said in stood.
  const lostHere =
    open && isFar(open.id) && !farOpen
      ? far.lost.filter(
          (one) => open.id === LOST || open.id.startsWith(farID(one.PC, "")),
        )
      : [];
  // A PC that left the list takes its chat with it.
  const farLeft =
    !!open &&
    isFar(open.id) &&
    !!far.pcs &&
    !lostHere.length &&
    (open.id === LOST ||
      !far.pcs.some((pc) => open.id.startsWith(farID(pc.ID, ""))));
  useEffect(() => {
    if (farLeft) setOpen(undefined);
  }, [farLeft, setOpen]);
  useEffect(() => {
    if (!opened || !bots || acted.current === opened) return;
    const there = far.bots.find((of) => of.id === opened.participant);
    const other =
      bots.find((one) => one.id === opened.participant) ??
      (there && asParticipant(there));
    if (!other && pending) return;
    // Which chat a work is of is not known until the works are read.
    if (opened.work && !works.data && !works.failure) return;
    acted.current = opened;
    several.leaveNew();
    setUnchosen(undefined);
    setOpen(other);
    setListingOf(undefined);
    setShown(other && opened);
    setAsks((n) => n + 1);
    setMissing(other ? undefined : opened.participant);
    if (!other) return;
    const chat = opened.work ? chatOfWork(opened.work) : opened.chat;
    if (chat) several.pick(other.id, chat);
    if (opened.work) atWorkOf(other.id, opened.work, chat);
  }, [opened, bots, pending, far.bots, works.data, works.failure]);
  // A work that names no chat is of the bot's first.
  const chatOfWork = (id: string) => {
    const work = works.data?.find((one) => one.message === id);
    return work && (work.chat || work.bot);
  };
  // Opens the panel of the chat with bot at one of its works, which the
  // chat's opening would otherwise set back to its first view.
  // chat is the one just picked for it, where one was.
  const atWorkOf = (bot: string, id: string, chat?: string) => {
    setPanelOf(chat ?? several.chatOf(bot));
    setPanel({ view: "work", id });
  };
  // Opens one as the owner chooses, with no message a click named.
  const choose = (one: Participant) => {
    several.leaveNew();
    setShown(undefined);
    setMissing(undefined);
    setUnchosen(undefined);
    setOpen(one);
    setListingOf(undefined);
    setAsks((n) => n + 1);
    setFinding(false);
  };

  // A bot of this PC has further chats; one on a cluster or another PC
  // has the one.
  const takesChats = (one: Participant) =>
    newChats &&
    one.kind === "bot" &&
    !isFar(one.id) &&
    !onCluster.has(one.id) &&
    !goneBots.has(one.id);
  const newChat = (one: Participant) => {
    choose(one);
    several.pick(one.id, newChatID(one.id));
  };

  // What a bot runs on, in words: as garam answers it for one on a
  // cluster, and as the place lists it for one of this PC, of which
  // nothing is said until it has.
  const aiOf = (one: Participant) => {
    if (one.kind !== "bot") return undefined;
    const placed = onCluster.get(one.id);
    if (placed) return words(placed.ai);
    if (!listing.data) return undefined;
    const bot = listing.data.bots?.find((each) => each.name === one.id);
    const said = words(bot && declaredAI(bot));
    if (!bot) return said;
    return (
      <ModelSetting
        key={bot.name}
        core={core}
        bot={bot}
        called={one.name}
        now={Date.now()}
        changed={listing.refresh}
        said={said}
        lacks={setLacking}
      />
    );
  };

  const pane = () => {
    if (open && isFar(open.id)) {
      if (lostHere.length && far.calls)
        return <FarLost calls={far.calls} words={lostHere} />;
      return (
        farOpen &&
        far.calls && (
          <FarConversation
            key={farOpen.id}
            calls={far.calls}
            of={farOpen}
            draft={draft}
            setDraft={setDraft}
          />
        )
      );
    }
    if (open && listingOf === open.id) {
      return (
        <AllChatsPane
          key={open.id}
          bot={asShown(open)}
          chats={several.chats.get(open.id) ?? []}
          open={chatId}
          port={several.port}
          newChat={takesChats(open) ? () => newChat(open) : undefined}
          choose={(chat) => {
            choose(open);
            several.pick(open.id, chat);
          }}
        />
      );
    }
    if (open) {
      // A bot on a cluster: this PC neither runs it nor knows its task,
      // its settings, and its chat carries no files.
      const placed = onCluster.has(open.id);
      const engine = open.harness || ADDS;
      const claude =
        open.kind === "bot" && !placed && signsHere.has(engine)
          ? noClaude
          : undefined;
      // An old Claude Code holds up the bots on this PC's logins alone. A
      // daemon that says which account is in use names those bots.
      const listed = accounts?.accounts ?? [];
      const onLogin =
        !listed.some((each) => each.inUse) ||
        listed.some((each) => each.bots?.includes(open.id));
      return (
        <Conversation
          key={chatId}
          chat={chatId}
          begin={
            unbegun
              ? (body, files) => core.beginChat(open.id, body, files)
              : undefined
          }
          began={(chat) => several.began(open.id, chat)}
          core={core}
          other={asShown(open)}
          unisolated={unisolated.has(open.id)}
          gone={goneBots.has(open.id)}
          shown={shown}
          // Unknown where the place did not answer.
          working={
            open.kind !== "bot" || !placeRead || placed || unbegun
              ? undefined
              : atWorkIn({
                  bot: open.id,
                  chat: chatId!,
                  chats: byBot.get(open.id)?.length ?? 0,
                  works: works.data,
                  here: listing.data?.bots?.find((one) => one.name === open.id),
                  side: listing.data?.chatBots?.[chatId!]?.state,
                })
          }
          files={!placed}
          cluster={placed}
          limitEnds={
            placed
              ? undefined
              : limitEnds(
                  listing.data?.bots?.find((each) => each.name === open.id)
                    ?.available,
                )
          }
          restart={
            !placed &&
            listing.data?.bots?.find((each) => each.name === open.id)?.available
              ?.reason === "AdapterUnavailable"
              ? () => core.restart(open.id)
              : undefined
          }
          draft={draft}
          setDraft={setDraft}
          row={rows.get(open.id)}
          ai={aiOf(open)}
          blocked={lacking}
          changeKey={
            open.kind === "bot" && !goneBots.has(open.id)
              ? () => setPanel({ view: "bot" })
              : undefined
          }
          togglePanel={
            open.kind === "bot" && !goneBots.has(open.id)
              ? () => setPanel(panel ? undefined : { view: "chat" })
              : undefined
          }
          panelOpen={panel !== undefined}
          viewed={panel?.view === "work" ? panel.id : undefined}
          step={panel?.view === "work" ? panel.step : undefined}
          openWork={
            open.kind === "bot" && !goneBots.has(open.id)
              ? (id, step) => setPanel({ view: "work", id, step })
              : undefined
          }
          workers={placed ? undefined : core}
          openWorkers={
            open.kind === "bot" && !goneBots.has(open.id)
              ? () => setPanel({ view: "chat" })
              : undefined
          }
          profile={
            open.kind === "bot" && !goneBots.has(open.id)
              ? () =>
                  setPanel(panel?.view === "bot" ? undefined : { view: "bot" })
              : undefined
          }
          profiled={panel?.view === "bot"}
          panel={
            open.kind === "bot" && panel
              ? (said, record, tell) => (
                  <ChatPanel
                    bot={open}
                    view={panel}
                    show={setPanel}
                    close={() => setPanel(undefined)}
                    said={said}
                    record={record}
                    workers={core}
                    chat={chatId}
                    tell={tell}
                    earlier={
                      onCluster.has(open.id)
                        ? (token) => core.earlierChat(open.id, token)
                        : undefined
                    }
                    file={core.messageFile}
                    cowork={cowork}
                    space={onCluster.get(open.id)?.organization ?? ""}
                    openCowork={openCowork}
                    profile={(close) =>
                      profile(
                        { id: open.id, cluster: onCluster.get(open.id) },
                        close,
                        (words) =>
                          setDraft(
                            (now) => `${now ? `${now}\n` : ""}> ${words}\n\n`,
                          ),
                      )
                    }
                  />
                )
              : undefined
          }
          unchosen={open.id === unchosen}
          onWrote={() => setUnchosen(undefined)}
          sent={() => {
            chatsRead.refresh();
            orgChats.refresh();
            alone.refresh();
            works.refresh();
          }}
          tasks={
            cowork?.tasks &&
            openTask && {
              cowork,
              unsent: cowork.tasks,
              // The chat's own, whatever organization is chosen: a bot
              // of this PC is the person's, a cluster's its
              // organization's.
              space: onCluster.get(open.id)?.organization ?? "",
              orgName:
                organizations.find(
                  (org) => org.id === onCluster.get(open.id)?.organization,
                )?.name ?? "",
              openTask,
            }
          }
          signIn={
            claude === "install"
              ? "none"
              : claude && !modelKey(engine, claude.keys, open.id)
                ? claude.old
                  ? onLogin
                    ? "update"
                    : undefined
                  : signInToClaude
                : undefined
          }
          notice={
            placed ? undefined : open.kind === "bot" && noSandbox ? (
              <p
                role="status"
                className="rounded-lg border bg-muted/50 py-2 px-3 text-sm"
              >
                {t("chat.noSandbox", { name: open.name })}
              </p>
            ) : (
              claude === "install" && (
                <InstallOrGet
                  port={core}
                  harness="claude-code"
                  onInstalled={() => void readClaude()}
                  frame={(row) => (
                    <div className="rounded-lg border bg-muted/50">
                      <p className="px-5 pt-3 text-sm">
                        {t("chat.noClaudeCode", { name: open.name })}
                      </p>
                      {row}
                    </div>
                  )}
                  install={
                    <div className="rounded-lg border bg-muted/50 py-2 pr-2 pl-3">
                      <EngineInstall
                        openLink={openLink}
                        about={t("chat.noClaudeCode", { name: open.name })}
                        onCheck={readClaude}
                      />
                    </div>
                  }
                />
              )
            )
          }
        />
      );
    }
    // With nothing open, a chat may still be with a bot to be answered
    // for.
    if (!failure && (!bots || pending)) {
      return (
        <div className="mx-auto w-full max-w-3xl px-7 py-7">
          <MessagesLoading />
        </div>
      );
    }
    // Where an organization did not answer, whether there is a bot is
    // not known.
    if (
      bots?.length === 0 &&
      failed.length === 0 &&
      !far.bots.length &&
      !far.lost.length
    ) {
      const off = far.pcs?.find((pc) => !pc.On);
      return (
        <EmptyPane
          heading
          line={
            off ? (
              <Named
                word="far.offTitle"
                name={off.Name}
                values={{ ga: ga(off.Name) }}
              />
            ) : (
              (noBots ?? t("chat.noneTitle"))
            )
          }
          about={off && t("far.offLine")}
          action={noBots ? undefined : { label: t("chat.newBot"), run: newBot }}
          aside={
            openDevices ? { label: t("far.use"), run: openDevices } : undefined
          }
        />
      );
    }
    return null;
  };
  return (
    <>
      <ChatList
        unisolated={unisolated}
        chats={chats}
        archived={archived}
        everyone={[...(bots ?? []), ...chats, ...archived]
          .filter(
            (one, at, all) =>
              all.findIndex((other) => other.id === one.id) === at,
          )
          .map(asShown)}
        manage={manage}
        unread={allUnread}
        rows={rows}
        works={works.data}
        openWork={(one, id) => {
          choose(one);
          const chat = chatOfWork(id);
          if (chat) several.pick(one.id, chat);
          atWorkOf(one.id, id, chat);
        }}
        open={open?.id}
        asks={asks}
        choose={choose}
        several={{
          chats: several.chats,
          open: chatId,
          port: several.port,
          newChat: newChats
            ? (bot) => {
                if (takesChats(bot)) newChat(bot);
              }
            : undefined,
          choose: (bot, chat) => {
            choose(bot);
            several.pick(bot.id, chat);
          },
          all: (bot) => {
            choose(bot);
            setListingOf(bot.id);
          },
        }}
        far={far.bots}
        chooseFar={(of) => choose(asParticipant(of))}
        lost={far.lost.length}
        chooseLost={() =>
          choose({
            id: LOST,
            kind: Kind.KindBot,
            name: t("far.lost"),
            role: "",
            look: "",
          })
        }
        reading={
          !failure &&
          (!bots || !chatsRead.data || (bots.length === 0 && pending))
        }
      />
      {finding && (
        // A bot of another PC is drawn as that PC draws it.
        <LooksContext.Provider
          value={
            new Map([
              ...looks,
              ...far.bots.map(
                (of) =>
                  [
                    of.id,
                    JSON.stringify(parseBotLook(of.bot.Look, of.bot.ID)),
                  ] as const,
              ),
            ])
          }
        >
          <NewChat
            everyone={[
              ...(bots ?? [])
                .filter((one) => !goneBots.has(one.id))
                .map(asShown),
              ...far.bots.map(asParticipant),
            ]}
            where={
              new Map([
                ...where,
                ...far.bots.map((of) => [of.id, of.pc.Name] as const),
              ])
            }
            close={() => setFinding(false)}
            // A bot there is a chat with has another begun.
            choose={(one) =>
              takesChats(one) && byBot.has(one.id) ? newChat(one) : choose(one)
            }
          />
        </LooksContext.Provider>
      )}
      <div className="flex min-h-0 min-w-0 flex-1">
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          {missing && (
            <p role="alert" className="px-7 pt-3 text-xs text-danger">
              {t("chat.missing", { name: missing })}
            </p>
          )}
          <ChatProblems
            toldUnreached={toldUnreached}
            whereFailure={whereFailure}
            enginesFailure={enginesFailure}
            listing={listing}
            chatsRead={chatsRead}
            orgChats={orgChats}
            failure={failure}
            failed={failed}
            orgsUnread={orgsUnread}
            organizations={organizations}
            read={read}
            readCluster={readCluster}
            retryOrg={alone.retry}
          />
          {pane()}
        </div>
      </div>
    </>
  );
}

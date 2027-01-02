import { ChatCard } from "@garam/design/chat/card/card";
import { useHanded } from "@garam/design/hooks/use-handed";
import type { Said } from "@garam/design/chat/made";
import { MessageBox } from "@garam/design/chat/message-box";
import { PanelToggle } from "@garam/design/chat/panel";
import { ChatQuote } from "@garam/design/chat/quote";
import {
  CHAT_FACE,
  chatColumn,
  chatFoot,
  chatHead,
} from "@garam/design/chat/shape";
import { WorkCard, WorkLine } from "@garam/design/chat/work-card";
import { WorkersLine } from "@garam/design/chat/workers/list";
import { useWorkers, type WorkersPort } from "./useWorkers";
import { StatusFace } from "@garam/design/components/status-mark";
import { Button } from "@garam/design/ui/button";
import { PlusIcon, XIcon } from "lucide-react";
import { useHeldAct } from "@garam/design/hooks/use-held";
import {
  type Dispatch,
  type ReactNode,
  type SetStateAction,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { activity, type Done } from "./activity";
import type { ChatRow } from "./ChatList";
import { ChatTasks, type ChatTasksProps, type MessageTasks } from "./ChatTasks";
import { ChatWhose } from "./ChatWhose";
import { drawnCard, placeCards, useCardPort } from "./cardsPort";
import { bytesOf, download } from "../lib/download";
import {
  type Entry,
  EventKind,
  type HubCore,
  type HubWork,
  type Participant,
  type Upload,
} from "../core/hub";
import { HubAvatar } from "../components/HubAvatar";
import { NotIsolated } from "../bots/NotIsolated";
import { useT } from "../i18n";
import { MessagesLoading } from "../components/Loading";
import { plainText } from "../components/Markdown";
import { message } from "../lib/message";
import { StarButton } from "../components/StarButton";
import { DoneActivity, LiveActivity } from "./TaskActivity";
import { SignInNeeded, UpdateNeeded } from "../auth/SignIns";
import { useAccounts } from "../auth/accounts";
import { Transcript } from "./Transcript";
import { useStartRefused } from "./StartRefused";
import { NewBelow } from "../components/NewBelow";
import { useFollow } from "../components/useFollow";
import { unanswered } from "./unanswered";
import { useResent } from "./resending";
import { useOlder } from "./useOlder";
import { type ChatWorkRecord, useChatWork } from "./useChatWork";
import { usePolled } from "../lib/usePolled";
import { useWindowInUse } from "../lib/useWindowInUse";
import { CHAT_READ } from "../inbox/waiting";
import { useSay } from "./works";

// What a file attached to a message holds, as the core takes it: the
// bytes in base64.
function upload(file: File): Promise<Upload> {
  return new Promise((done, fail) => {
    const reader = new FileReader();
    reader.onerror = () => fail(reader.error);
    reader.onload = () => {
      const url = String(reader.result);
      done({
        name: file.name,
        type: file.type,
        data: url.slice(url.indexOf(",") + 1),
      });
    };
    reader.readAsDataURL(file);
  });
}

// How near its end, in pixels, a view still counts as being at it.
const AT_END = 16;
// Within this of the top, the older messages are read.
const NEAR_TOP = 200;

// The chat between the owner and other, which is the one they have.
// shown is a message to scroll to and mark, as a clicked notification
// asks, a new object each click. togglePanel opens or closes the panel
// beside the chat, and profile does so at the bot's settings, where
// other is a bot (ADR-0365).
export function Conversation({
  core,
  other,
  chat = other.id,
  begin,
  began,
  shown,
  working,
  draft,
  setDraft,
  row = {},
  ai,
  togglePanel,
  panelOpen = false,
  profile,
  profiled = false,
  panel,
  viewed,
  step: viewedStep,
  openWork,
  workers,
  openWorkers,
  sent,
  unchosen = false,
  onWrote,
  notice: given,
  restart,
  signIn,
  files: attaches = true,
  blocked = false,
  changeKey,
  cluster = false,
  gone = false,
  unisolated = false,
  limitEnds,
  tasks,
}: {
  core: HubCore;
  other: Participant;
  // Which of the chats with the other this is; the first has its ID.
  chat?: string;
  // Given where this chat has no message yet: the first begins it, and
  // answers what the chat is then called by, which began is told.
  begin?: (body: string, files: Upload[]) => Promise<string>;
  began?: (chat: string) => void;
  // The other is a bot of this PC that runs without isolation.
  unisolated?: boolean;
  shown?: { message: string };
  // The other has a task in hand now; absent where that is not known.
  working?: boolean;
  // What was typed and not sent, kept by the screen between chats.
  draft: string;
  setDraft: Dispatch<SetStateAction<string>>;
  // How the other stands and whose it is, as its row in the list says.
  row?: ChatRow;
  // The model the other runs on, named in the message box, with the
  // choice of another where there is one.
  ai?: ReactNode;
  togglePanel?: () => void;
  // Opens the panel at the other's settings, and closes it again.
  profile?: () => void;
  // The panel shows those settings.
  profiled?: boolean;
  // The panel is open beside the chat.
  panelOpen?: boolean;
  // Draws the panel, given what the other made in the chat.
  panel?: (
    said: readonly Said[],
    record: ChatWorkRecord,
    // Puts a worker over the box of the next message.
    tell: (worker: { id: string; name: string }) => void,
  ) => ReactNode;
  // The work the panel shows, and the step of it.
  viewed?: string;
  step?: string;
  // Opens the panel at a work, or at one step of it.
  openWork?: (id: string, step?: string) => void;
  // Where the bot's workers are read, and what opens their list; absent,
  // a work says nothing of them.
  workers?: WorkersPort;
  openWorkers?: () => void;
  // Nobody chose this chat, so showing it does not mark it read.
  unchosen?: boolean;
  // Told when the owner wrote here.
  onWrote?: () => void;
  // Told when a message went, for the list to show it.
  sent: () => void;
  // What stops the other from answering, said above the message box.
  notice?: ReactNode;
  // Starts the bot again, given while its place cannot open a session for
  // it.
  restart?: () => Promise<void>;
  // Opens where the other is signed in, given where it waits for that at
  // a daemon that names no bot that waits; "none" where no sign-in would
  // help it, as with no engine to sign in to, and "update" where the
  // engine has to be updated first.
  signIn?: "none" | "update" | (() => void);
  // Whether a message to the other may carry files; a bot on a cluster
  // takes none (ADR-0303).
  files?: boolean;
  // Nothing is sent until what the message box names is changed: the
  // bot's model is one its key refuses.
  blocked?: boolean;
  // Opens where the bot's model key is changed.
  changeKey?: () => void;
  // The other is a bot on a cluster, whose tasks the hub does not hold.
  cluster?: boolean;
  // The other is deleted: the chat is read and nothing is written.
  gone?: boolean;
  // When the usage limit the other waits for ends, where it does.
  limitEnds?: string;
  // How tasks are made from and drawn in the chat, where the app keeps
  // them.
  tasks?: ChatTasksProps;
}) {
  const t = useT();
  const accounts = useAccounts();
  const elsewhere = typeof signIn === "function" ? signIn : undefined;
  const old = signIn === "update";
  // A chat nothing is written in asks for no sign-in.
  const signInWaiting =
    !cluster &&
    !gone &&
    signIn !== "none" &&
    (accounts.waiting.has(other.id) || !!elsewhere || old);
  // The hub keeps nothing to read of a chat not begun.
  const unbegun = !!begin;
  const read = useCallback(
    async () => (unbegun ? [] : core.conversation(chat)),
    [core, chat, unbegun],
  );
  const readEvents = useCallback(
    async () => (unbegun ? [] : core.conversationEvents(chat)),
    [core, chat, unbegun],
  );
  const { data: events } = usePolled(readEvents);
  // The bot's cards are of all its chats; one that names none is in the
  // first, which has the bot's ID.
  const readCards = useCallback(
    async () =>
      (await core.cards(other.id))
        .filter((one) => (one.chat || other.id) === chat)
        .map(drawnCard),
    [core, other.id, chat],
  );
  const { data: cards, refresh: refreshCards } = usePolled(readCards);
  const { data: latest, failure: readFailure, refresh } = usePolled(read);
  // The send on its way, which a chat left and come back to still shows,
  // so what is written is not sent twice.
  const [{ busy: sending = false, failure: unsent }, act] = useHeldAct({
    org: "",
    screen: "chatSend",
    id: chat,
  });
  const [sendFailure, setSendFailure] = useState<string>();
  // The messages sent again. Each stays here until its send fails: what
  // takes its mark off is the chat read anew. The ref holds off a second
  // press before the first is drawn.
  const resent = useResent(core, other.id);
  // The files chosen to go with the next message.
  const [files, setFiles] = useHanded<File[]>(`chat.files ${chat}`, []);
  // The message the next one quotes, in the chat it was chosen in.
  // It is held with its words, which stay where it leaves the latest page.
  const [chosen, setChosen] = useHanded<{ chat: string; entry: Entry }>(
    `chat.quote ${chat}`,
  );
  // The worker the next message is about, in the chat it was chosen in.
  const [about, setAbout] = useHanded<{
    chat: string;
    id: string;
    name: string;
  }>(`chat.about ${chat}`);
  const box = useRef<HTMLFormElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const marked = useRef<HTMLLIElement>(null);
  // The shown the view last scrolled to, so later messages scroll to
  // the end again.
  const scrolledTo = useRef<{ message: string }>(undefined);

  // A cluster's chat is its latest page, whose length stays as messages
  // arrive, so what is new is told by the last one.
  const count = latest?.length;
  const newest = latest?.at(-1);
  const { pane, end, atEnd, toEnd, follow, onScroll, unseen } = useFollow(
    newest?.id,
    newest?.sender === other.id,
    AT_END,
  );
  const readOlder = useMemo(
    () =>
      cluster && !unbegun
        ? (token: string) => core.earlierChat(other.id, token)
        : undefined,
    [core, other.id, cluster, unbegun],
  );
  const older = useOlder(latest, readOlder, pane);
  const { entries } = older;
  const found = entries?.some((entry) => entry.id === shown?.message);
  // After useFollow, so a message asked for wins over the end.
  useEffect(() => {
    if (!found || !shown || scrolledTo.current === shown) return;
    scrolledTo.current = shown;
    marked.current?.scrollIntoView?.({ block: "center" });
    onScroll();
  }, [found, shown, onScroll]);
  // The sign-in line grows with its step and error. The view follows it
  // only from the end, so that one reading above is left there.
  const waited = cluster ? undefined : accounts.waiting.get(other.id);
  const under = waited && accounts.signing[waited.harness];
  const mine = under?.account === waited?.account ? under : undefined;
  const step =
    waited &&
    JSON.stringify([
      mine?.session?.state,
      mine?.session?.userCode,
      mine?.session?.url,
      mine?.wrong,
      mine?.failed,
      mine?.unsent,
    ]);
  // Parts read apart from the messages are drawn after them, so a view at
  // the end stays there as the chat or the room for it changes height.
  const stay = useCallback(
    (column: HTMLDivElement) => {
      if (typeof ResizeObserver === "undefined") return;
      const watched = new ResizeObserver(() => {
        if (atEnd.current) toEnd();
      });
      watched.observe(column);
      watched.observe(column.parentElement!);
      return () => watched.disconnect();
    },
    [atEnd, toEnd],
  );
  useEffect(() => {
    if (step && atEnd.current) toEnd();
  }, [step, atEnd, toEnd]);
  // What is on the screen of a window in use is read. One the core could
  // not mark stays marked unread in the list, and the next message tries
  // again.
  const inUse = useWindowInUse();
  // A cluster's chat is read on the platform, up to a message of it.
  const upTo = cluster ? entries?.at(-1)?.id : undefined;
  useEffect(() => {
    if (!count || !inUse || unchosen) return;
    (upTo ? core.readOrgChat(other.id, upTo) : core.markChatRead(chat)).then(
      () => {
        dispatchEvent(new Event(CHAT_READ));
        sent();
      },
      () => {},
    );
  }, [core, other.id, chat, count, inUse, upTo, unchosen]);

  const [now, setNow] = useState(Date.now);
  const { marks, waiting, next } = unanswered(entries ?? [], cluster, now);
  useEffect(() => {
    if (next === undefined) return;
    const timer = window.setTimeout(
      () => setNow(Date.now()),
      Math.max(0, next - Date.now()),
    );
    return () => window.clearTimeout(timer);
  }, [next]);
  const startRefused = useStartRefused(
    !!restart && !working,
    other.name,
    () => restart?.() ?? Promise.resolve(),
  );
  const notice = given || startRefused;
  // What the notice gives the reason of is not said again under each
  // message; once it is gone, those keep their way to be sent again.
  const [explained, setExplained] = useState<ReadonlySet<string>>(new Set());
  if (notice && [...marks.keys()].some((id) => !explained.has(id)))
    setExplained(new Set([...explained, ...marks.keys()]));
  // A chat takes words, files or both.
  // Words about a worker take no files.
  const spoken = about?.chat === chat ? about : undefined;
  const filesInWay = Boolean(spoken && files.length);
  const sendable = Boolean(draft.trim() || files.length) && !filesInWay;
  const send = () => {
    if (sending || !sendable || blocked) return;
    setSendFailure(undefined);
    const going = files;
    const replied = chosen;
    const told = about;
    const repliedTo = quoting?.id;
    let started: string | undefined;
    act(
      () =>
        (begin
          ? Promise.all(going.map(upload))
              .then((all) => begin(draft, all))
              .then((id) => {
                started = id;
              })
          : spoken
            ? core.sendAboutWorker(spoken.id, draft, repliedTo)
            : // A further chat is sent to by its own call.
              chat !== other.id
              ? Promise.all(going.map(upload)).then((all) =>
                  core.sendInChat(other.id, chat, draft, all, repliedTo),
                )
              : going.length
                ? Promise.all(going.map(upload)).then((all) =>
                    repliedTo
                      ? core.sendWithFiles(other.id, draft, all, repliedTo)
                      : core.sendWithFiles(other.id, draft, all),
                  )
                : repliedTo
                  ? core.send(other.id, draft, repliedTo)
                  : core.send(other.id, draft)
        ).then(() => {
          // What was typed meanwhile stays.
          setDraft((now) => (now === draft ? "" : now));
          setFiles((now) => (now === going ? [] : now));
          setChosen((now) => (now === replied ? undefined : now));
          setAbout((now) => (now === told ? undefined : now));
          follow();
          refresh();
          tasksOf.refresh();
          sent();
          onWrote?.();
          if (started) began?.(started);
        }),
      (error) => t("conversation.sendFailed", { reason: message(error) }),
    );
  };

  const sendAgain = (entry: Entry) => {
    if (!resent.take(entry.id)) return;
    setSendFailure(undefined);
    core.sendAgain(other.id, entry.id).then(
      () => {
        refresh();
        sent();
      },
      (error) => {
        resent.release(entry.id);
        setSendFailure(
          t("conversation.sendFailed", { reason: message(error) }),
        );
      },
    );
  };

  // Another bot's answer is said under its id, which is its name.
  const nameOf = (id: string) => (id === other.id ? other.name : id);
  const writer = (id: string) =>
    id === other.id ? other.name : t("conversation.you");
  const quoting = chosen?.chat === chat ? chosen.entry : undefined;
  const save = (id: string, index: number) => {
    setSendFailure(undefined);
    core.messageFile(id, index).then(
      (got) => download(got.name, got.type, bytesOf(got.data ?? "")),
      (error) =>
        setSendFailure(
          t("conversation.downloadFailed", { reason: message(error) }),
        ),
    );
  };
  const reply = (id: string) => {
    const entry = entries?.find((one) => one.id === id);
    if (entry) setChosen({ chat, entry });
    box.current?.querySelector("textarea")?.focus();
  };
  const work = activity(entries ?? [], events ?? [], other.id, working);
  const say = useSay();
  const tasksOf = useChatWork({
    core,
    bot: other.id,
    chat,
    entries: entries ?? [],
    working,
    viewed,
    changed: sent,
  });
  const { running } = tasksOf;
  const hands = useWorkers(workers, other.id, undefined, chat);
  // The card grows at the chat's foot; a view at the end follows it.
  const grown = running && `${running.work.id}/${running.steps?.length}`;
  useEffect(() => {
    if (grown && atEnd.current) toEnd();
  }, [grown, atEnd, toEnd]);
  const workLine = (of: HubWork | undefined) =>
    of && (
      <WorkLine
        work={tasksOf.drawn(of)}
        total={of.steps}
        say={say}
        open={openWork && (() => openWork(of.message))}
      />
    );
  // Where a work has its own line, only the answers of other bots are
  // left to say of it.
  const done = (of: Done) => {
    if (!tasksOf.lined.has(of.question)) {
      return <DoneActivity work={of} names={nameOf} />;
    }
    const answers = of.steps.filter(
      (event) => event.kind !== EventKind.EventToolUse,
    );
    return (
      answers.length > 0 && (
        <DoneActivity
          work={{ question: of.question, steps: answers }}
          names={nameOf}
        />
      )
    );
  };
  const asked = placeCards(cards ?? [], entries ?? [], other.id);
  // Cards come after their message, and a view at the end follows them.
  const askedCount = [...asked.values()].flat().length;
  useEffect(() => {
    if (askedCount && atEnd.current) toEnd();
  }, [askedCount, atEnd, toEnd]);
  // A press wakes the bot, whose work the chat then shows.
  const { refresh: refreshWork } = tasksOf;
  const answered = useCallback(() => {
    refreshCards();
    refresh();
    refreshWork();
    sent();
  }, [refreshCards, refresh, refreshWork, sent]);
  const port = useCardPort(core, answered);
  const last = entries?.at(-1);
  const suggestion = last?.suggestion
    ? {
        of: last.id,
        text: last.suggestion,
        hint: t("conversation.takeSuggestion"),
      }
    : undefined;
  const transcript = (
    shownEntries: Entry[],
    of?: (entry: Entry) => MessageTasks,
  ) => (
    <Transcript
      entries={shownEntries}
      all={entries}
      reply={gone ? undefined : reply}
      download={save}
      changeKey={changeKey}
      left={other.id}
      names={writer}
      marked={shown?.message}
      markedRef={marked}
      tasks={of}
      asks={(entry) =>
        asked
          .get(entry.id)
          ?.map((card) => (
            <ChatCard
              key={card.id}
              card={card}
              asker={other.name}
              port={port}
            />
          ))
      }
      marks={marks}
      signInWaiting={signInWaiting}
      limitEnds={limitEnds}
      keyAlone={other.harness === "opencode"}
      told={!!notice}
      explained={explained}
      again={gone ? undefined : sendAgain}
      resent={resent.ids}
      above={(entry) => {
        const line = workLine(tasksOf.above.get(entry.id));
        const at = work.above.get(entry.id);
        if (!line && !at) return null;
        return (
          <>
            {line}
            {at && done(at)}
          </>
        );
      }}
      below={(entry) => {
        const line = workLine(tasksOf.below.get(entry.id));
        const at = work.below.get(entry.id);
        if (line) {
          return (
            <>
              {line}
              {at && !("state" in at) && done(at)}
            </>
          );
        }
        if (!at) return null;
        if (!("state" in at)) return done(at);
        // The card at the chat's foot says what is done for this one.
        if (running?.work.id === entry.id) return null;
        // What stops the bot is said above the message box instead.
        if (at.state !== "working" && notice) return null;
        // A bot that waits for a sign-in does nothing to show.
        if (signInWaiting) return null;
        return <LiveActivity work={at} name={other.name} names={nameOf} />;
      }}
    />
  );

  return (
    <div className="relative flex min-h-0 min-w-0 flex-1">
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className={`${chatHead} justify-between`}>
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <StatusFace
              kind="bot"
              status={row.status}
              size={CHAT_FACE}
              label={
                row.statusLabel ??
                (row.status ? t(`team.status.${row.status}`) : "")
              }
            >
              <HubAvatar id={other.id} size={CHAT_FACE} />
            </StatusFace>
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <div className="flex min-w-0 items-center gap-2">
                <h1 className="truncate text-sm leading-5 font-semibold">
                  {profile ? (
                    <button
                      type="button"
                      onClick={profile}
                      aria-expanded={profiled}
                      title={t("conversation.profile")}
                      className="-ml-1.5 flex max-w-[calc(100%+0.375rem)] items-center gap-1 rounded-md px-1.5 hover:bg-muted"
                    >
                      <span className="truncate">{other.name}</span>
                    </button>
                  ) : (
                    <span>{other.name}</span>
                  )}
                </h1>
                {unisolated && <NotIsolated />}
              </div>
              <p className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                {row.gone && other.name !== t("chat.gone") ? (
                  t("chat.gone")
                ) : (
                  <ChatWhose whose={row} />
                )}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2">
            {/* A phone stars a chat from its row's menu. */}
            <StarButton
              kind="chat"
              id={other.id}
              name={other.name}
              className="max-md:hidden"
            />
            {togglePanel && (
              <PanelToggle
                label={t("chatPanel.title")}
                open={panelOpen}
                onClick={togglePanel}
              />
            )}
          </div>
        </header>
        <div
          className="min-h-0 flex-1 overflow-y-auto px-4"
          ref={pane}
          onScroll={(event) => {
            onScroll();
            // A read that failed waits for the press.
            if (event.currentTarget.scrollTop < NEAR_TOP && !older.failed)
              older.more?.();
          }}
        >
          <div ref={stay} className={chatColumn}>
            {readFailure && (
              <p role="alert" className="text-xs text-danger">
                {t("conversation.readFailed", { reason: readFailure })}
              </p>
            )}
            {tasksOf.failure && !readFailure && (
              <p role="alert" className="text-xs text-danger">
                {t("conversation.readFailed", { reason: tasksOf.failure })}
              </p>
            )}
            {older.failed && (
              <p role="alert" className="text-xs text-danger">
                {t("conversation.readFailed", {
                  reason: message(older.failed.error),
                })}
              </p>
            )}
            {older.more && (
              <Button
                variant="ghost"
                size="sm"
                className="self-center"
                disabled={older.busy}
                onClick={older.more}
              >
                {t(older.failed ? "chatPanel.again" : "chatPanel.earlier")}
              </Button>
            )}
            {!entries && !readFailure && <MessagesLoading />}
            {entries?.length === 0 && (
              <p className="text-sm text-muted-foreground">
                {t("conversation.empty")}
              </p>
            )}
            {entries &&
              (tasks ? (
                <ChatTasks chat={tasks}>
                  {(of) => transcript(entries, of)}
                </ChatTasks>
              ) : (
                transcript(entries)
              ))}
            {running && !signInWaiting && (
              <WorkCard
                key={running.work.id}
                work={running.work}
                steps={running.steps ?? []}
                total={running.steps && running.total}
                disconnected={tasksOf.disconnected}
                say={say}
                open={openWork && ((id) => openWork(running.work.id, id))}
                chosen={viewed === running.work.id ? viewedStep : undefined}
                after={
                  openWorkers && (
                    <WorkersLine
                      workers={hands.of(running.work.id)}
                      say={t}
                      open={openWorkers}
                    />
                  )
                }
              />
            )}
            {/* A bot on a cluster has no tasks here to draw from. */}
            {cluster && waiting && !notice && (
              <p role="status" className="text-xs text-muted-foreground">
                {t("conversation.waiting", { name: other.name })}
              </p>
            )}
            {signInWaiting &&
              (old ? (
                <UpdateNeeded />
              ) : (
                <SignInNeeded bot={other.id} elsewhere={elsewhere} />
              ))}
            <div ref={end} />
          </div>
        </div>
        {!gone && (
          <div className={chatFoot}>
            <div className="flex w-full flex-col gap-2">
              {unseen && <NewBelow go={follow} />}
              {notice}
              {(sendFailure ?? unsent ?? tasksOf.stopFailure) && (
                <p role="alert" className="text-xs text-danger">
                  {sendFailure ?? unsent ?? tasksOf.stopFailure}
                </p>
              )}
              <form
                ref={box}
                onSubmit={(event) => {
                  event.preventDefault();
                  send();
                }}
              >
                <MessageBox
                  autoFocus
                  aria-label={t("conversation.messageTo", { name: other.name })}
                  placeholder={t("conversation.messageTo", {
                    name: other.name,
                  })}
                  value={draft}
                  onChange={(event) => setDraft(event.target.value)}
                  send={{
                    label: t("conversation.send"),
                    title: t("conversation.send"),
                    disabled: sending || !sendable || blocked,
                  }}
                  note={ai}
                  stop={
                    running && !signInWaiting && !running.work.stopping
                      ? {
                          label: t("conversation.stop"),
                          run: () => tasksOf.stop(running.work.id),
                        }
                      : undefined
                  }
                  suggestion={suggestion}
                  take={setDraft}
                  above={
                    <>
                      {spoken && (
                        <ChatQuote
                          author={t("worker.quote")}
                          text={spoken.name}
                          className="mt-0.5 mb-2.5"
                          remove={{
                            label: t("conversation.unabout"),
                            press: () => setAbout(undefined),
                          }}
                        />
                      )}
                      {filesInWay && (
                        <p
                          role="status"
                          className="px-1 pb-2 text-xs text-danger"
                        >
                          {t("conversation.aboutNoFiles")}
                        </p>
                      )}
                      {quoting && (
                        <ChatQuote
                          author={writer(quoting.sender)}
                          text={plainText(quoting.body)}
                          className="mt-0.5 mb-2.5"
                          remove={{
                            label: t("conversation.unreply"),
                            press: () => setChosen(undefined),
                          }}
                        />
                      )}
                      {files.length > 0 && (
                        <ul
                          aria-label={t("conversation.files")}
                          className="flex flex-wrap gap-1.5 px-1"
                        >
                          {files.map((file, index) => (
                            <li
                              key={`${file.name}/${index}`}
                              className="flex items-center gap-1 rounded-md bg-muted py-0.5 pr-0.5 pl-2 text-xs"
                            >
                              <span className="max-w-40 truncate">
                                {file.name}
                              </span>
                              <button
                                type="button"
                                aria-label={t("conversation.detach", {
                                  name: file.name,
                                })}
                                onClick={() =>
                                  setFiles((now) =>
                                    now.filter((_, at) => at !== index),
                                  )
                                }
                                className="flex size-5 items-center justify-center rounded-sm hover:bg-background"
                              >
                                <XIcon aria-hidden className="size-3" />
                              </button>
                            </li>
                          ))}
                        </ul>
                      )}
                    </>
                  }
                  start={
                    attaches && (
                      <>
                        <input
                          ref={picker}
                          type="file"
                          multiple
                          hidden
                          aria-label={t("conversation.attach")}
                          onChange={(event) => {
                            const chosen = [...(event.target.files ?? [])];
                            event.target.value = "";
                            setFiles((now) => [...now, ...chosen]);
                          }}
                        />
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          className="-ml-1.25 max-md:size-11 max-md:-ml-3"
                          aria-label={t("conversation.attach")}
                          title={t("conversation.attach")}
                          onClick={() => picker.current?.click()}
                        >
                          <PlusIcon aria-hidden className="size-4.5" />
                        </Button>
                      </>
                    )
                  }
                />
              </form>
            </div>
          </div>
        )}
      </div>
      {panel?.(
        (entries ?? []).map((entry) => ({
          id: entry.id,
          sender: entry.sender,
          sentAt: entry.sentAt,
          text: entry.body,
          files: entry.files,
        })),
        tasksOf.record,
        (worker) => {
          setAbout({ chat, ...worker });
          box.current?.querySelector("textarea")?.focus();
        },
      )}
    </div>
  );
}

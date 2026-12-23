import { usePartyName } from "@garam/design/cowork/task/party";
import { TaskChatCard } from "@garam/design/cowork/task/task-frame";
import { CoworkProvider, useEnv } from "@garam/design/cowork/env/env";
import type { Party, Stage, TaskDraft } from "@garam/design/cowork/port/model";
import { refusalOf } from "@garam/design/cowork/port/port";
import { cut, MAX_TITLE, taskOf } from "@garam/design/cowork/task/draft";
import { DraftWindow } from "@garam/design/cowork/task/draft-window";
import {
  refuseSending,
  sentAs,
  takeToSend,
} from "@garam/design/cowork/window/sending";
import { TaskWindow } from "@garam/design/cowork/task/task-window";
import { useDrafts } from "@garam/design/cowork/task/use-drafts";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { EllipsisIcon } from "lucide-react";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from "react";

import type { CoworkCore } from "./coworkCore";
import type { Entry } from "./hub";
import { useFormat, useT } from "./i18n";
import type { Word } from "./messages.en";
import { answeredInTime, type TaskCalls } from "./tasks";
import { useOwnLock } from "./useOwnLock";
import { usePolled } from "./usePolled";
import { useTaskScreenEnv } from "./useTaskScreenEnv";

export interface ChatTasksProps {
  // A chat is given none of this where the Cowork keeps no tasks.
  cowork: CoworkCore;
  calls: TaskCalls;
  // The organization whose chat it is, empty for the person's own.
  space: string;
  account?: string;
  openCowork?: (space: string, page: string, comment?: string) => void;
  openLink: (url: string) => void;
}

// What a chat draws of tasks for one message.
export interface MessageTasks {
  menu: ReactNode;
  cards: ReactNode;
}

// A task as a card draws it.
interface Seen {
  title: string;
  stage: string;
  assignee: Party;
}

interface Card {
  page: string;
  // As the personal Cowork last listed it.
  listed?: Seen;
  // As it was made here, a moment ago.
  made?: Seen;
}

const firstLine = (text: string) =>
  text
    .split("\n")
    .find((line) => line.trim() !== "")
    ?.trim() ?? "";

// The tasks of one chat: a task is made from a message's menu, and
// drawn under the message as a card that opens the shared small window.
// A message this PC alone keeps gives an organization's task no origin,
// so the chat keeps the message and the page's ID (ADR-0377) and reads
// the task as it draws the card.
export function ChatTasks({
  chat,
  other,
  children,
}: {
  chat: ChatTasksProps;
  // Whom the chat is with, whose tasks being written are kept together.
  other: string;
  children: (of: (entry: Entry) => MessageTasks) => ReactNode;
}) {
  const env = useTaskScreenEnv({ core: chat.cowork, ...chat });
  return (
    <CoworkProvider env={env}>
      <Messages chat={chat} other={other}>
        {children}
      </Messages>
    </CoworkProvider>
  );
}

function Messages({
  chat,
  other,
  children,
}: {
  chat: ChatTasksProps;
  other: string;
  children: (of: (entry: Entry) => MessageTasks) => ReactNode;
}) {
  const t = useT();
  const { calls, space } = chat;
  const env = useEnv();
  const port = env.tasks?.port;
  const page = `chat/${other}`;
  const drafts = useDrafts(page);
  // What is written and not sent is sealed with the person's own Cowork,
  // so none of it is read while that is locked.
  const lock = useOwnLock(chat.cowork);
  const readable = lock.known && !lock.locked;
  // The tasks made here, by message, until a read names them.
  const [made, setMade] = useState<ReadonlyMap<string, Card[]>>(new Map());
  const [unkept, setUnkept] = useState(false);
  // The draft whose window is open, and the element it opens from.
  const [writing, setWriting] = useState<{ id: string; on: HTMLElement }>();
  const read = useCallback(
    async () => (space === "" ? calls.fromChat() : []),
    [calls, space],
  );
  const personal = usePolled(read);
  const readKept = useCallback(
    async (): Promise<Record<string, string[]>> =>
      space === "" ? {} : answeredInTime(calls.cards(space)),
    [calls, space],
  );
  const kept = usePolled(readKept);
  const listed = useMemo(() => {
    const out = new Map<string, Card[]>();
    for (const task of personal.data ?? []) {
      const message = task.origin?.slice("chat/".length) ?? "";
      out.set(message, [
        ...(out.get(message) ?? []),
        { page: task.page, listed: task },
      ]);
    }
    return out;
  }, [personal.data]);
  const cardsOf = (message: string) => {
    const all = [
      ...(listed.get(message) ?? []),
      ...(made.get(message) ?? []),
      ...(kept.data?.[message] ?? []).map((page): Card => ({ page })),
    ];
    return all.filter(
      (card, at) => all.findIndex((one) => one.page === card.page) === at,
    );
  };

  const send = async (draft: TaskDraft) => {
    if (!port || !takeToSend(draft.id)) return;
    try {
      const task = await port.createTask({
        ...taskOf(draft),
        parent: "",
        ...(space === "" && { origin: `chat/${draft.after.id}` }),
      });
      sentAs(draft.id, task.page);
      const card = { page: task.page, made: task };
      setMade((was) =>
        new Map(was).set(draft.after.id, [
          ...(was.get(draft.after.id) ?? []),
          card,
        ]),
      );
      drafts.drop(draft.id);
      setWriting(undefined);
      personal.refresh();
      if (space !== "")
        // The task is made whatever this answers; the card may be lost.
        answeredInTime(calls.keepCard(space, draft.after.id, task.page)).catch(
          () => setUnkept(true),
        );
    } catch (error) {
      refuseSending(draft.id, refusalOf(error));
    }
  };

  const of = (entry: Entry): MessageTasks => {
    const cards = cardsOf(entry.id);
    const written = drafts.drafts.find((d) => d.after.id === entry.id);
    const start = (on: HTMLElement, writer: string) => {
      const draft = written ?? {
        id: crypto.randomUUID(),
        writer,
        page,
        after: { id: entry.id, text: "", at: 0 },
        title: cut(firstLine(entry.body), MAX_TITLE),
        assignee: env.viewer,
        text: entry.body,
        buttons: [],
      };
      drafts.keep(draft);
      setWriting({ id: draft.id, on });
    };
    // A task is made by someone known: who is signed in, and who they
    // are in the space.
    const writer = env.viewer === "" ? undefined : drafts.writer;
    const open = writing && written?.id === writing.id ? writing : undefined;
    return {
      menu: writer && (
        <MessageMenu
          sentAt={entry.sentAt}
          kept={!!written}
          start={(on) => start(on, writer)}
        />
      ),
      cards: (
        <>
          {cards.map((card) => (
            <TaskCard key={card.page} card={card} refresh={personal.refresh} />
          ))}
          {open && written && (
            <DraftWindow
              draft={written}
              opener={{ element: open.on }}
              keep={drafts.keep}
              discard={() => {
                drafts.drop(written.id);
                setWriting(undefined);
              }}
              send={send}
              sending={drafts.sending.has(written.id)}
              failed={drafts.refused.get(written.id)}
              unkept={drafts.unkept.has(written.id)}
              close={() => setWriting(undefined)}
            />
          )}
        </>
      ),
    };
  };

  return (
    <>
      {/* The person's keyring is no part of an organization's chat. */}
      {space === "" && lock.locked && (
        <p role="status" className="text-xs text-muted-foreground">
          {t(`error.${lock.locked}` as Word)}
        </p>
      )}
      {readable && drafts.unread && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("cowork.task.task.unread" as Word)}
        </p>
      )}
      {readable && kept.failure && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("inbox.orgTasksUnread")}
        </p>
      )}
      {unkept && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("cowork.task.task.unkept" as Word)}
        </p>
      )}
      {children(of)}
    </>
  );
}

function MessageMenu({
  sentAt,
  kept,
  start,
}: {
  // When the message was sent, said over the menu: a finger sees it
  // here.
  sentAt: string;
  // A task is being written from this message already.
  kept: boolean;
  start: (on: HTMLElement) => void;
}) {
  const t = useT();
  const format = useFormat();
  const [button, setButton] = useState<HTMLButtonElement | null>(null);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          ref={setButton}
          data-more
          variant="ghost"
          size="icon-sm"
          aria-label={t("transcript.actions")}
          title={t("transcript.actions")}
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-auto min-w-44">
        <DropdownMenuLabel>
          {format.time(sentAt, { hour: "numeric", minute: "2-digit" })}
        </DropdownMenuLabel>
        <DropdownMenuItem onSelect={() => button && start(button)}>
          {t(
            kept
              ? ("cowork.task.task.writing" as Word)
              : ("cowork.task.task.make" as Word),
          )}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// Whether any of the element is on the screen.
function useVisible(element: Element | null) {
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    if (!element) return;
    const watch = new IntersectionObserver((entries) =>
      setVisible(entries.some((entry) => entry.isIntersecting)),
    );
    watch.observe(element);
    return () => watch.disconnect();
  }, [element]);
  return visible;
}

function TaskCard({
  card,
  refresh,
}: {
  card: Card;
  // Reads the personal tasks again. It keeps its identity.
  refresh: () => void;
}) {
  const t = useT();
  const port = useEnv().tasks?.port;
  const [open, setOpen] = useState<HTMLElement>();
  const [button, setButton] = useState<HTMLButtonElement | null>(null);
  const visible = useVisible(button);
  // As this card or its window last read the task. No title is shown of
  // one the person may no longer open, one made here included.
  const [read, setRead] = useState<Seen | "shut" | "unread">();
  const listed = !!card.listed;
  const made = !!card.made;
  // The list reads a listed one; one out of sight is not read.
  const reread = useCallback(async () => {
    if (listed || !visible || !port) return;
    try {
      setRead(await port.getTask(card.page));
    } catch (error) {
      const gone =
        refusalOf(error) === "denied" ||
        (error instanceof Error && "status" in error && error.status === 404);
      // What was last read stands where only this read failed.
      if (gone) setRead("shut");
      else if (!made) setRead((was) => was ?? "unread");
      throw error;
    }
  }, [listed, made, visible, port, card.page]);
  usePolled(reread);
  // The window reads the task again whenever this changes identity.
  const changed = useCallback(
    (task?: Seen) => {
      if (task) setRead(task);
      refresh();
    },
    [refresh],
  );
  const seen = card.listed ?? read ?? card.made;
  const task = typeof seen === "object" ? seen : undefined;
  const called = usePartyName();
  const assignee = task && called(task.assignee);
  return (
    <>
      <TaskChatCard
        ref={setButton}
        onClick={(event) => setOpen(event.currentTarget)}
        stage={task?.stage as Stage | undefined}
        title={
          task
            ? task.title || t("inbox.untitled")
            : typeof seen === "string"
              ? t(`cowork.task.task.${seen}` as Word)
              : "…"
        }
        state={task && t(`cowork.task.stage.${task.stage}` as Word)}
        who={
          task && assignee
            ? {
                id: task.assignee.id,
                called: assignee,
                line: t("cowork.task.task.assignedTo" as Word, {
                  name: assignee,
                }),
              }
            : undefined
        }
      />
      {open && (
        <TaskWindow
          page={card.page}
          opener={{ element: open }}
          close={() => setOpen(undefined)}
          changed={changed}
        />
      )}
    </>
  );
}

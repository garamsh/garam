import {
  type CardRead,
  ChatTaskProvider,
  type ChatTaskPort,
  MessageCards,
  MessageMenu,
  useMessageMenu,
} from "@garam/design/chat/tasks";
import type { Start } from "@garam/design/task-pages/draft";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from "react";

import type { CoworkCore, Person } from "../core/coworkCore";
import type { Entry } from "../core/hub";
import { answeredInTime, type TaskCalls } from "../core/tasks";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { call, gone } from "../cowork/coworkRefusal";
import { useOwnLock } from "../cowork/useOwnLock";
import { useFormat, useT } from "../i18n";
import type { Word } from "../messages.en";
import { usePolled } from "../lib/usePolled";
import { NewTaskHere } from "../tasks/NewTaskHere";

// How often a card's task is read again, as often as the tasks' screen.
const EVERY = 15_000;

export interface ChatTasksProps {
  // A chat is given none of this where the app keeps no tasks.
  cowork: CoworkCore;
  // Where this PC keeps which of an organization's tasks were made from
  // which message.
  unsent: Pick<TaskCalls, "cards" | "keepCard">;
  // The organization whose chat it is, empty for the person's own.
  space: string;
  orgName: string;
  // Opens the tasks' screen on a task.
  openTask: (space: string, task: string) => void;
  calls?: WorkTaskCalls;
}

// What a chat draws of tasks for one message.
export interface MessageTasks {
  menu: ReactNode;
  cards: ReactNode;
}

// Where a card's task is: its organization, or empty for the person's
// own.
interface Made {
  space: string;
  id: string;
}

const firstLine = (text: string) =>
  text
    .split("\n")
    .find((line) => line.trim() !== "")
    ?.trim() ?? "";

// The tasks of one chat (ADR-0475). A personal task names the message
// it was made from, and so does an organization's, whose card this PC
// also keeps for the ones the person does not see listed.
export function ChatTasks({
  chat,
  children,
}: {
  chat: ChatTasksProps;
  children: (of: (entry: Entry) => MessageTasks) => ReactNode;
}) {
  const t = useT();
  const format = useFormat();
  const { unsent, space, calls = workTaskCalls } = chat;
  // A locked keychain keeps the person's own tasks shut.
  const lock = useOwnLock(chat.cowork);
  const readPersonal = useCallback(() => calls.fromChat(), [calls]);
  const personal = usePolled(readPersonal);
  const readKept = useCallback(
    async (): Promise<Record<string, string[]>> =>
      space === "" ? {} : answeredInTime(unsent.cards(space)),
    [unsent, space],
  );
  const kept = usePolled(readKept);
  // The tasks made here, by message, until a read names them.
  const [made, setMade] = useState<ReadonlyMap<string, Made[]>>(new Map());
  const [unkept, setUnkept] = useState(false);
  // The messages a task has been written from, whose windows keep what
  // was written, and the one that is open.
  const [written, setWritten] = useState<ReadonlyMap<string, Start>>(new Map());
  const [writing, setWriting] = useState<string>();

  const { byMessage, spaces } = useMemo(() => {
    const byMessage = new Map<string, string[]>();
    const spaces = new Map<string, string>();
    const add = (message: string, one: Made) => {
      spaces.set(one.id, one.space);
      const ids = byMessage.get(message) ?? [];
      if (!ids.includes(one.id)) byMessage.set(message, [...ids, one.id]);
    };
    for (const task of personal.data ?? [])
      add(task.origin!.slice("chat/".length), { space: "", id: task.id });
    for (const [message, ids] of Object.entries(kept.data ?? {}))
      for (const id of ids) add(message, { space, id });
    for (const [message, all] of made) for (const one of all) add(message, one);
    return { byMessage, spaces };
  }, [personal.data, kept.data, made, space]);

  const taskMade = useCallback(
    (message: string, one: Made) => {
      setMade((was) =>
        new Map(was).set(message, [...(was.get(message) ?? []), one]),
      );
      // The task is made whatever this answers.
      if (one.space !== "")
        void answeredInTime(unsent.keepCard(one.space, message, one.id)).catch(
          () => setUnkept(true),
        );
    },
    [unsent],
  );

  const port: ChatTaskPort = {
    cardsOf: (message) => byMessage.get(message) ?? [],
    useRead: (task, visible) =>
      useCardRead(chat.cowork, calls, spaces.get(task) ?? space, task, visible),
    open: (task) => chat.openTask(spaces.get(task) ?? space, task),
    write: ({ id, body }) => {
      setWritten((was) =>
        was.has(id)
          ? was
          : new Map(was).set(id, { title: firstLine(body), text: body }),
      );
      setWriting(id);
    },
    time: (at) => format.time(at, { hour: "numeric", minute: "2-digit" }),
  };
  const line = (text: string) => (
    <p role="status" className="text-xs text-muted-foreground">
      {text}
    </p>
  );

  return (
    <ChatTaskProvider
      port={port}
      words={{
        actions: t("transcript.actions"),
        untitled: t("inbox.untitled"),
        make: t("cowork.task.task.make" as Word),
        shut: t("cowork.task.task.shut" as Word),
        unread: t("cowork.task.task.unread" as Word),
        stage: (stage) => t(`taskPages.stage.${stage}` as Word),
        assignedTo: (name) =>
          t("cowork.task.task.assignedTo" as Word, { name }),
      }}
      notices={
        <>
          {/* The person's keyring is no part of an organization's chat. */}
          {space === "" &&
            lock.locked &&
            line(t(`error.${lock.locked}` as Word))}
          {kept.failure && line(t("inbox.orgTasksUnread"))}
          {unkept && line(t("cowork.task.task.unkept" as Word))}
        </>
      }
    >
      <Entries>{children}</Entries>
      {[...written].map(([message, start]) => (
        <Writing
          key={message}
          chat={chat}
          calls={calls}
          message={message}
          start={start}
          open={writing === message}
          close={() => setWriting(undefined)}
          made={taskMade}
        />
      ))}
    </ChatTaskProvider>
  );
}

// The window a task of one message is written in.
function Writing({
  chat,
  calls,
  message,
  start,
  open,
  close,
  made,
}: {
  chat: ChatTasksProps;
  calls: WorkTaskCalls;
  message: string;
  start: Start;
  open: boolean;
  close: () => void;
  made: (message: string, one: Made) => void;
}) {
  // The window's port keeps its identity, or it reads the people again
  // with every read of the chat.
  const recording = useMemo(
    (): WorkTaskCalls => ({
      ...calls,
      create: ((space, draft) =>
        calls.create(space, draft).then((task) => {
          made(message, { space, id: task.id });
          return task;
        })) as WorkTaskCalls["create"],
    }),
    [calls, message, made],
  );
  return (
    <NewTaskHere
      core={chat.cowork}
      org={chat.space}
      orgName={chat.orgName}
      open={open}
      start={start}
      origin={`chat/${message}`}
      close={close}
      calls={recording}
    />
  );
}

type Looks = ReadonlyMap<string, Person["look"]>;

// The looks of each space's people, read once for all its cards.
const looksRead = new WeakMap<CoworkCore, Map<string, Promise<Looks>>>();

function looksOf(cowork: CoworkCore, space: string) {
  const spaces = looksRead.get(cowork) ?? new Map<string, Promise<Looks>>();
  looksRead.set(cowork, spaces);
  const held = spaces.get(space);
  if (held) return held;
  const read = (async () => {
    const all = await cowork.coworkSpace(space).taskPeople();
    return new Map(all.map((one) => [one.id, one.look]));
  })();
  spaces.set(space, read);
  // One that failed is asked again by the next card.
  read.catch(() => spaces.delete(space));
  return read;
}

function Entries({
  children,
}: {
  children: (of: (entry: Entry) => MessageTasks) => ReactNode;
}) {
  const menu = useMessageMenu();
  return children((entry) => ({
    menu: menu && (
      <MessageMenu id={entry.id} body={entry.body} sentAt={entry.sentAt} />
    ),
    cards: <MessageCards id={entry.id} />,
  }));
}

// Reads a card's task while the card is on the screen. No title is
// shown of one the person may no longer open.
function useCardRead(
  cowork: CoworkCore,
  calls: WorkTaskCalls,
  space: string,
  id: string,
  visible: boolean,
): CardRead {
  const [read, setRead] = useState<CardRead>();
  const [looks, setLooks] = useState<Looks>();
  useEffect(() => {
    if (!visible) return;
    let gone = false;
    // A card without its look still says who has the task.
    looksOf(cowork, space).then(
      (all) => !gone && setLooks(all),
      () => {},
    );
    return () => {
      gone = true;
    };
  }, [cowork, space, visible]);
  const reread = useCallback(async () => {
    if (!visible) return;
    try {
      const { task } = await call(calls.task(space, id));
      setRead({
        title: task.title,
        stage: task.stage as Exclude<CardRead, string | undefined>["stage"],
        assignee: {
          id: task.assignee.id,
          name: task.assignee.name,
          bot: task.assignee.bot,
        },
      });
    } catch (error) {
      if (gone(error)) setRead("shut");
      // What was last read stands where only this read failed.
      else setRead((was) => was ?? "unread");
      throw error;
    }
  }, [visible, calls, space, id]);
  usePolled(reread, EVERY);
  return typeof read === "object"
    ? {
        ...read,
        assignee: { ...read.assignee, look: looks?.get(read.assignee.id) },
      }
    : read;
}

import {
  type CardRead,
  ChatTaskProvider,
  type ChatTaskPort,
  MessageCards,
  MessageMenu,
  type TaskSeen,
  useMessageMenu,
} from "@garam/design/chat/tasks";
import { CoworkProvider, useEnv } from "@garam/design/cowork/env/env";
import { refusalOf } from "@garam/design/cowork/port/port";
import { type ReactNode, useCallback, useMemo, useState } from "react";

import type { CoworkCore } from "../core/coworkCore";
import type { Entry } from "../core/hub";
import { useFormat, useT } from "../i18n";
import type { Word } from "../messages.en";
import { answeredInTime, type TaskCalls } from "../core/tasks";
import { useOwnLock } from "../cowork/useOwnLock";
import { usePolled } from "../lib/usePolled";
import { useTaskScreenEnv } from "../cowork/useTaskScreenEnv";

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

interface Card {
  page: string;
  // As the personal Cowork last listed it.
  listed?: TaskSeen;
  // As it was made here, a moment ago.
  made?: TaskSeen;
}

// The tasks of one chat. A message this PC alone keeps gives an
// organization's task no origin, so the chat keeps the message and the
// page's ID (ADR-0377) and reads the task as it draws the card.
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
  const format = useFormat();
  const { calls, space } = chat;
  // What is written and not sent is sealed with the person's own Cowork,
  // so none of it is read while that is locked.
  const lock = useOwnLock(chat.cowork);
  const readable = lock.known && !lock.locked;
  // The tasks made here, by message, until a read names them.
  const [made, setMade] = useState<ReadonlyMap<string, Card[]>>(new Map());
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

  const port: ChatTaskPort<Card> = {
    cardsOf: (message) => {
      const all = [
        ...(listed.get(message) ?? []),
        ...(made.get(message) ?? []),
        ...(kept.data?.[message] ?? []).map((page): Card => ({ page })),
      ];
      return all.filter(
        (card, at) => all.findIndex((one) => one.page === card.page) === at,
      );
    },
    named: space === "",
    made: (message, task) => {
      const card = { page: task.page, made: task };
      setMade((was) =>
        new Map(was).set(message, [...(was.get(message) ?? []), card]),
      );
      personal.refresh();
      return space === ""
        ? undefined
        : answeredInTime(calls.keepCard(space, message, task.page));
    },
    useRead: (card, visible) => useCardRead(card, visible, personal.refresh),
    time: (at) => format.time(at, { hour: "numeric", minute: "2-digit" }),
  };

  return (
    <ChatTaskProvider
      other={other}
      port={port}
      words={{
        actions: t("transcript.actions"),
        untitled: t("inbox.untitled"),
        make: t("cowork.task.task.make" as Word),
        writing: t("cowork.task.task.writing" as Word),
        shut: t("cowork.task.task.shut" as Word),
        unread: t("cowork.task.task.unread" as Word),
        stage: (stage) => t(`cowork.task.stage.${stage}` as Word),
        assignedTo: (name) =>
          t("cowork.task.task.assignedTo" as Word, { name }),
        draftsUnread: t("cowork.task.task.unread" as Word),
        unkept: t("cowork.task.task.unkept" as Word),
      }}
      readable={readable}
      notices={
        <>
          {/* The person's keyring is no part of an organization's chat. */}
          {space === "" && lock.locked && (
            <p role="status" className="text-xs text-muted-foreground">
              {t(`error.${lock.locked}` as Word)}
            </p>
          )}
          {readable && kept.failure && (
            <p role="status" className="text-xs text-muted-foreground">
              {t("inbox.orgTasksUnread")}
            </p>
          )}
        </>
      }
    >
      <Entries>{children}</Entries>
    </ChatTaskProvider>
  );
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

// Reads a card's task as the card is drawn.
function useCardRead(
  card: Card,
  visible: boolean,
  // Reads the personal tasks again. It keeps its identity.
  refresh: () => void,
) {
  const port = useEnv().tasks?.port;
  // As this card or its window last read the task. No title is shown of
  // one the person may no longer open, one made here included.
  const [read, setRead] = useState<CardRead>();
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
    (task?: TaskSeen) => {
      if (task) setRead(task);
      refresh();
    },
    [refresh],
  );
  return { seen: card.listed ?? read ?? card.made, changed };
}

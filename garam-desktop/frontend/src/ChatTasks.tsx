import { CoworkProvider, useEnv } from "@garam/design/cowork/env/env";
import type { TaskDraft } from "@garam/design/cowork/port/model";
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
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { EllipsisIcon, SquareCheckIcon } from "lucide-react";
import { type ReactNode, useCallback, useMemo, useState } from "react";

import type { CoworkCore } from "./cowork";
import type { Entry } from "./hub";
import { useT } from "./i18n";
import type { Word } from "./messages.en";
import { cardsMade, type Card } from "./cardsMade";
import type { TaskCalls } from "./tasks";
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

const firstLine = (text: string) =>
  text
    .split("\n")
    .find((line) => line.trim() !== "")
    ?.trim() ?? "";

// The tasks of one chat: a task is made from a message's menu, and
// drawn under the message as a card that opens the shared small window.
// A message this PC alone keeps gives an organization's task no origin,
// so that card is known to this run of the app alone.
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
  const { calls, space, account } = chat;
  const env = useEnv();
  const port = env.tasks?.port;
  const page = `chat/${other}`;
  const drafts = useDrafts(page);
  const made = cardsMade.of(calls, space, account);
  const [, setMade] = useState(0);
  // The draft whose window is open, and the element it opens from.
  const [writing, setWriting] = useState<{ id: string; on: HTMLElement }>();
  const read = useCallback(
    async () => (space === "" ? calls.fromChat() : []),
    [calls, space],
  );
  const personal = usePolled(read);
  const byMessage = useMemo(() => {
    const out = new Map<string, Card[]>();
    for (const task of personal.data ?? []) {
      const message = task.origin?.slice("chat/".length) ?? "";
      out.set(message, [
        ...(out.get(message) ?? []),
        { page: task.page, title: task.title, stage: task.stage },
      ]);
    }
    return out;
  }, [personal.data]);

  const send = async (draft: TaskDraft) => {
    if (!port || !takeToSend(draft.id)) return;
    try {
      const task = await port.createTask({
        ...taskOf(draft),
        parent: "",
        ...(space === "" && { origin: `chat/${draft.after.id}` }),
      });
      sentAs(draft.id, task.page);
      made.add(draft.after.id, task);
      drafts.drop(draft.id);
      setWriting(undefined);
      setMade((n) => n + 1);
      personal.refresh();
    } catch (error) {
      refuseSending(draft.id, refusalOf(error));
    }
  };

  const of = (entry: Entry): MessageTasks => {
    const known = byMessage.get(entry.id) ?? [];
    const cards = [
      ...known,
      ...made
        .on(entry.id)
        .filter((one) => !known.some((k) => k.page === one.page)),
    ];
    const kept = drafts.drafts.find((d) => d.after.id === entry.id);
    const start = (on: HTMLElement, writer: string) => {
      const draft = kept ?? {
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
    const open = writing && kept?.id === writing.id ? writing : undefined;
    return {
      menu: writer && (
        <MessageMenu kept={!!kept} start={(on) => start(on, writer)} />
      ),
      cards: (
        <>
          {cards.map((card) => (
            <TaskCard
              key={card.page}
              card={card}
              changed={(task) => {
                if (task) made.change(task);
                setMade((n) => n + 1);
                personal.refresh();
              }}
            />
          ))}
          {open && kept && (
            <DraftWindow
              draft={kept}
              opener={{ element: open.on }}
              keep={drafts.keep}
              discard={() => {
                drafts.drop(kept.id);
                setWriting(undefined);
              }}
              send={send}
              sending={drafts.sending.has(kept.id)}
              failed={drafts.refused.get(kept.id)}
              unkept={drafts.unkept.has(kept.id)}
              close={() => setWriting(undefined)}
            />
          )}
        </>
      ),
    };
  };

  return (
    <>
      {drafts.unread && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("cowork.task.task.unread" as Word)}
        </p>
      )}
      {children(of)}
    </>
  );
}

function MessageMenu({
  kept,
  start,
}: {
  // A task is being written from this message already.
  kept: boolean;
  start: (on: HTMLElement) => void;
}) {
  const t = useT();
  const [button, setButton] = useState<HTMLButtonElement | null>(null);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          ref={setButton}
          variant="ghost"
          size="sm"
          aria-label={t("transcript.actions")}
          title={t("transcript.actions")}
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-auto min-w-44">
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

function TaskCard({
  card,
  changed,
}: {
  card: Card;
  changed: Parameters<typeof TaskWindow>[0]["changed"];
}) {
  const t = useT();
  const [open, setOpen] = useState<HTMLElement>();
  return (
    <>
      <Button
        variant="outline"
        className="h-auto max-w-full justify-start gap-2 py-2"
        onClick={(event) => setOpen(event.currentTarget)}
      >
        <SquareCheckIcon aria-hidden />
        <span className="truncate">{card.title || t("inbox.untitled")}</span>
        <span className="text-xs text-muted-foreground">
          {t(`cowork.task.stage.${card.stage}` as Word)}
        </span>
      </Button>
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

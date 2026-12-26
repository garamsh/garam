import { EllipsisIcon } from "lucide-react";
import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
} from "react";

import { useEnv } from "../cowork/env/env";
import type { Party, Stage, Task, TaskDraft } from "../cowork/port/model";
import { refusalOf } from "../cowork/port/port";
import { cut, MAX_TITLE, taskOf } from "../cowork/task/draft";
import { DraftWindow } from "../cowork/task/draft-window";
import { usePartyName } from "../cowork/task/party";
import { TaskChatCard } from "../cowork/task/task-frame";
import { TaskWindow } from "../cowork/task/task-window";
import { useDrafts } from "../cowork/task/use-drafts";
import { refuseSending, sentAs, takeToSend } from "../cowork/window/sending";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";

/** A task as a card draws it. */
export interface TaskSeen {
  title: string;
  stage: string;
  assignee: Party;
}

/**
 * What a card knows of its task: the task; that the person may no longer
 * open it; that it could not be read; that its page is a task no more;
 * or nothing yet.
 */
export type CardRead = TaskSeen | "shut" | "unread" | "plain" | undefined;

/** A task made from a message, by its page. */
export interface ChatTaskCard {
  page: string;
}

/** What an app keeps of the tasks made from one chat's messages. */
export interface ChatTaskPort<C extends ChatTaskCard> {
  // The cards under a message.
  cardsOf: (message: string) => readonly C[];
  // Whether the task made from a message names it as its origin.
  named: boolean;
  // Keeps a task just made from a message. A rejection says the card
  // may be lost; the task stands.
  made: (message: string, task: Task) => void | Promise<unknown>;
  // Reads a card's task. A card out of sight is not read. changed reads
  // it again and keeps its identity.
  useRead: (
    card: C,
    visible: boolean,
  ) => { seen: CardRead; changed: (task?: TaskSeen) => void };
  // When a message was sent, as the app writes a time of day.
  time: (at: string) => string;
}

export interface ChatTaskWords {
  // A message's ⋯.
  actions: string;
  untitled: string;
  // A page that is a task no more, where an app tells one.
  plain?: string;
  make: string;
  // A task is being written from the message already.
  writing: string;
  // Of a card's task.
  shut: string;
  unread: string;
  stage: (stage: Stage) => string;
  assignedTo: (name: string) => string;
  // What was written could not be read back, or a card may be lost.
  draftsUnread: string;
  unkept: string;
}

interface Chat {
  port: ChatTaskPort<ChatTaskCard>;
  words: ChatTaskWords;
  drafts: ReturnType<typeof useDrafts>;
  page: string;
  // The person's own ID, empty while it is not known.
  viewer: string;
  // The draft whose window is open, and the element it opens from.
  writing: Writing | undefined;
  write: (writing: Writing | undefined) => void;
  send: (draft: TaskDraft) => Promise<void>;
}

type Writing = { id: string; on: HTMLElement };

const ChatContext = createContext<Chat | null>(null);

const firstLine = (text: string) =>
  text
    .split("\n")
    .find((line) => line.trim() !== "")
    ?.trim() ?? "";

/**
 * The tasks of one chat (ADR-0377): a task is made from a message's menu
 * and drawn under the message as a card that opens the shared small
 * window. Stands inside a CoworkProvider with tasks.
 */
export function ChatTaskProvider<C extends ChatTaskCard>({
  other,
  port,
  words,
  readable = true,
  unkept: lost = false,
  notices,
  children,
}: {
  // Whom the chat is with, whose tasks being written are kept together.
  other: string;
  port: ChatTaskPort<C>;
  words: ChatTaskWords;
  // False while what is written and not sent may not be read.
  readable?: boolean;
  // A card may be lost, as the app found before a task was made here.
  unkept?: boolean;
  // Lines over the chat that only one app says.
  notices?: ReactNode;
  children: ReactNode;
}) {
  const env = useEnv();
  const tasks = env.tasks;
  const page = `chat/${other}`;
  const drafts = useDrafts(page);
  const [unkept, setUnkept] = useState(false);
  const [writing, write] = useState<Writing>();

  const send = async (draft: TaskDraft) => {
    if (!tasks || !takeToSend(draft.id)) return;
    try {
      const task = await tasks.port.createTask({
        ...taskOf(draft),
        parent: "",
        ...(port.named && { origin: `chat/${draft.after.id}` }),
      });
      sentAs(draft.id, task.page);
      const kept = port.made(draft.after.id, task);
      drafts.drop(draft.id);
      write(undefined);
      // The task is made whatever this answers.
      void Promise.resolve(kept).catch(() => setUnkept(true));
    } catch (error) {
      refuseSending(draft.id, refusalOf(error));
    }
  };

  const chat: Chat = {
    // A card is only ever read by the port that gave it.
    port: port as unknown as ChatTaskPort<ChatTaskCard>,
    words,
    drafts,
    page,
    viewer: env.viewer,
    writing,
    write,
    send,
  };
  const line = (text: string) => (
    <p role="status" className="text-xs text-muted-foreground">
      {text}
    </p>
  );
  return (
    <ChatContext.Provider value={chat}>
      {notices}
      {readable && drafts.unread && line(words.draftsUnread)}
      {(unkept || lost) && line(words.unkept)}
      {children}
    </ChatContext.Provider>
  );
}

/**
 * Whether a message here has a menu: the chat is given tasks and who
 * writes them is known.
 */
export function useMessageMenu() {
  const chat = useContext(ChatContext);
  // A chat given no tasks may stand outside any CoworkProvider.
  return !!chat?.viewer && chat.drafts.writer !== undefined;
}

interface Message {
  id: string;
  body: string;
  sentAt: string;
}

/** The ⋯ of one message, which says when it was sent and makes a task. */
export function MessageMenu(message: Message) {
  const chat = useContext(ChatContext);
  return chat && <MenuOf chat={chat} {...message} />;
}

function MenuOf({
  chat,
  id,
  body,
  sentAt,
}: Message & {
  chat: Chat;
}) {
  const env = useEnv();
  const { drafts } = chat;
  const [button, setButton] = useState<HTMLButtonElement | null>(null);
  // A task is made by someone known: who is signed in, and who they are
  // in the space.
  const writer = env.viewer === "" ? undefined : drafts.writer;
  const written = drafts.drafts.find((d) => d.after.id === id);
  if (!writer || !env.tasks) return null;

  const start = () => {
    if (!button) return;
    const draft = written ?? {
      id: crypto.randomUUID(),
      writer,
      page: chat.page,
      after: { id, text: "", at: 0 },
      title: cut(firstLine(body), MAX_TITLE),
      assignee: env.viewer,
      text: body,
      buttons: [],
    };
    drafts.keep(draft);
    chat.write({ id: draft.id, on: button });
  };

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          ref={setButton}
          data-more
          variant="ghost"
          size="icon-sm"
          aria-label={chat.words.actions}
          title={chat.words.actions}
          className="touch:size-11"
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-auto min-w-44">
        <DropdownMenuLabel>{chat.port.time(sentAt)}</DropdownMenuLabel>
        <DropdownMenuItem onSelect={start}>
          {written ? chat.words.writing : chat.words.make}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * The cards of the tasks made from one message, and the window a task of
 * it is written in. Nothing where the chat is given no tasks.
 */
export function MessageCards({ id }: { id: string }) {
  const chat = useContext(ChatContext);
  return chat && <CardsOf chat={chat} id={id} />;
}

function CardsOf({ chat, id }: { chat: Chat; id: string }) {
  const { drafts, writing } = chat;
  const written = drafts.drafts.find((d) => d.after.id === id);
  return (
    <>
      {chat.port.cardsOf(id).map((card) => (
        <Card key={card.page} chat={chat} card={card} />
      ))}
      {written && writing?.id === written.id && (
        <DraftWindow
          draft={written}
          opener={{ element: writing.on }}
          keep={drafts.keep}
          discard={() => {
            drafts.drop(written.id);
            chat.write(undefined);
          }}
          send={chat.send}
          sending={drafts.sending.has(written.id)}
          failed={drafts.refused.get(written.id)}
          unkept={drafts.unkept.has(written.id)}
          close={() => chat.write(undefined)}
        />
      )}
    </>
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

function Card({ chat, card }: { chat: Chat; card: ChatTaskCard }) {
  const tasks = useEnv().tasks;
  const [open, setOpen] = useState<HTMLElement>();
  const [button, setButton] = useState<HTMLButtonElement | null>(null);
  const { seen, changed } = chat.port.useRead(card, useVisible(button));
  const task = typeof seen === "object" ? seen : undefined;
  const called = usePartyName();
  const assignee = task && called(task.assignee);
  if (!tasks) return null;
  // No title or stage is shown of a task that could not be opened.
  return (
    <>
      <TaskChatCard
        ref={setButton}
        onClick={(event) => {
          if (seen === "plain") tasks.port.openTask(card.page);
          else setOpen(event.currentTarget);
        }}
        stage={task?.stage as Stage | undefined}
        title={
          task
            ? task.title || chat.words.untitled
            : seen === "shut" || seen === "unread"
              ? chat.words[seen]
              : (seen === "plain" && chat.words.plain) || "…"
        }
        state={task && chat.words.stage(task.stage as Stage)}
        who={
          task && assignee
            ? {
                id: task.assignee.id,
                called: assignee,
                line: chat.words.assignedTo(assignee),
              }
            : undefined
        }
      />
      {/* Its window closes as the page stops being a task. */}
      {open && seen !== "plain" && (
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

import { EllipsisIcon } from "lucide-react";
import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
} from "react";

import { Face } from "../arrivals/face";
import { StageGlyph } from "../inbox/stage-glyph";
import type { Sender, Stage } from "../task-pages/model";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";

/** A task as a card draws it. */
export interface ChatTaskSeen {
  title: string;
  stage: Stage;
  assignee: Sender;
}

/**
 * What a card knows of its task: the task; that the person may no longer
 * open it; that it could not be read; or nothing yet.
 */
export type CardRead = ChatTaskSeen | "shut" | "unread" | undefined;

export interface ChatMessage {
  id: string;
  body: string;
  sentAt: string;
}

/** What an app does with the tasks of one chat's messages. */
export interface ChatTaskPort {
  // The IDs of the tasks made from a message.
  cardsOf: (message: string) => readonly string[];
  // Reads a card's task. A card out of sight is not read.
  useRead: (task: string, visible: boolean) => CardRead;
  open: (task: string) => void;
  // Opens the window a task of the message is written in.
  write: (message: ChatMessage) => void;
  // When a message was sent, as the app writes a time of day.
  time: (at: string) => string;
}

export interface ChatTaskWords {
  // A message's ⋯.
  actions: string;
  make: string;
  untitled: string;
  // Of a card's task.
  shut: string;
  unread: string;
  stage: (stage: Stage) => string;
  assignedTo: (name: string) => string;
}

interface Chat {
  port: ChatTaskPort;
  words: ChatTaskWords;
}

const ChatContext = createContext<Chat | null>(null);

/**
 * The tasks of one chat (ADR-0475): a task is made from a message's
 * menu and drawn under the message as a card that opens the task.
 */
export function ChatTaskProvider({
  port,
  words,
  notices,
  children,
}: {
  port: ChatTaskPort;
  words: ChatTaskWords;
  // Lines over the chat that only one app says.
  notices?: ReactNode;
  children: ReactNode;
}) {
  return (
    <ChatContext.Provider value={{ port, words }}>
      {notices}
      {children}
    </ChatContext.Provider>
  );
}

/** Whether a message here has a menu: the chat is given tasks. */
export function useMessageMenu() {
  return useContext(ChatContext) !== null;
}

/** The ⋯ of one message, which says when it was sent and makes a task. */
export function MessageMenu(message: ChatMessage) {
  const chat = useContext(ChatContext);
  if (!chat) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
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
        <DropdownMenuLabel>{chat.port.time(message.sentAt)}</DropdownMenuLabel>
        <DropdownMenuItem onSelect={() => chat.port.write(message)}>
          {chat.words.make}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * The cards of the tasks made from one message. Nothing where the chat
 * is given no tasks.
 */
export function MessageCards({ id }: { id: string }) {
  const chat = useContext(ChatContext);
  return (
    chat &&
    chat.port
      .cardsOf(id)
      .map((task) => <Card key={task} chat={chat} task={task} />)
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

function Card({ chat, task }: { chat: Chat; task: string }) {
  const [button, setButton] = useState<HTMLButtonElement | null>(null);
  const read = chat.port.useRead(task, useVisible(button));
  const seen = typeof read === "object" ? read : undefined;
  const { words } = chat;
  // No title or stage is shown of a task that could not be read.
  return (
    <button
      ref={setButton}
      type="button"
      data-share-at={task}
      data-share-side="start"
      onClick={() => chat.port.open(task)}
      className="flex w-full max-w-117.5 min-w-0 flex-col gap-2 rounded-xl border border-border bg-background px-4 py-3 text-left outline-none hover:bg-muted/60 focus-visible:ring-3 focus-visible:ring-ring/50 [&_span]:leading-read"
    >
      <span className="flex min-w-0 items-center gap-2">
        {seen && <StageGlyph stage={seen.stage} />}
        <span className="min-w-0 flex-1 truncate text-sm font-semibold">
          {seen
            ? seen.title || words.untitled
            : read === "shut" || read === "unread"
              ? words[read]
              : "…"}
        </span>
        {seen && (
          <span className="shrink-0 text-xs text-muted-foreground">
            {words.stage(seen.stage)}
          </span>
        )}
      </span>
      {seen && (
        <span className="flex items-center gap-2 text-xs text-muted-foreground">
          <Face sender={seen.assignee} size={24} />
          <span className="min-w-0 truncate">
            {words.assignedTo(seen.assignee.name)}
          </span>
        </span>
      )}
    </button>
  );
}

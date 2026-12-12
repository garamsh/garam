import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { EllipsisIcon, SettingsIcon } from "lucide-react";
import { Input } from "@garam/design/ui/input";
import {
  type Dispatch,
  type SetStateAction,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import {
  DEFAULT_THREAD,
  EventKind,
  type HubCore,
  type Participant,
  type Thread,
} from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import { StarButton } from "./StarButton";
import { Transcript } from "./Transcript";
import { usePolled } from "./usePolled";

// The chat between the owner and other. shown is a message to scroll
// to and mark, as a clicked notification asks, a new object each click.
export function Conversation({
  core,
  other,
  thread,
  rename,
  close,
  shown,
  working,
  draft,
  setDraft,
  where,
  engine,
  settings,
  mail,
  bots,
}: {
  core: HubCore;
  other: Participant;
  // The topic this is, absent for the bot's default conversation.
  thread?: Thread;
  // Retitles and closes the topic; the screen refreshes its list.
  rename: (title: string) => Promise<void>;
  close: () => Promise<void>;
  shown?: { message: string };
  // The other has a task in hand; absent where that is not known.
  working?: boolean;
  // What was typed and not sent, kept by the screen between chats.
  draft: string;
  setDraft: Dispatch<SetStateAction<string>>;
  // Where the other runs, once the core says.
  where?: string;
  // The engine the other runs on, by name, where the catalog has it.
  engine?: string;
  // Opens the other's settings.
  settings: () => void;
  // Opens the other's inbox.
  mail: () => void;
  // Opens the other's chats with other bots.
  bots: () => void;
}) {
  const threadId = thread?.id ?? DEFAULT_THREAD;
  // A bot's name where the hub has it, and its id where not.
  const t = useT();
  const format = useFormat();
  const names = (id: string) => (id === other.id ? other.name : id);
  const read = useCallback(
    () => core.conversation(other.id, threadId),
    [core, other.id, threadId],
  );
  const readEvents = useCallback(
    () => core.conversationEvents(other.id, threadId),
    [core, other.id, threadId],
  );
  const { data: events } = usePolled(readEvents);
  // The new title while the topic is being renamed.
  const [title, setTitle] = useState<string>();
  const [topicFailure, setTopicFailure] = useState<string>();
  const change = (action: Promise<void>, done?: () => void) => {
    setTopicFailure(undefined);
    action.then(done, (error) => setTopicFailure(message(error)));
  };
  const { data: entries, failure: readFailure, refresh } = usePolled(read);
  // Whether the draft goes as a mail, which the other reads in its
  // inbox, and not as a chat message.
  const [asMail, setAsMail] = useState(false);
  const [sending, setSending] = useState(false);
  const [sendFailure, setSendFailure] = useState<string>();
  // A mail went, which the chat does not show.
  const [mailed, setMailed] = useState(false);
  const end = useRef<HTMLDivElement>(null);
  const marked = useRef<HTMLLIElement>(null);
  // The shown the view last scrolled to, so later messages scroll to
  // the end again.
  const scrolledTo = useRef<{ message: string }>(undefined);

  const count = entries?.length;
  const found = entries?.some((entry) => entry.id === shown?.message);
  useEffect(() => {
    if (found && shown && scrolledTo.current !== shown) {
      scrolledTo.current = shown;
      marked.current?.scrollIntoView?.({ block: "center" });
      return;
    }
    end.current?.scrollIntoView?.({ block: "end" });
  }, [count, found, shown]);

  const waiting = entries?.some(
    (entry) => entry.task === "pending" || entry.task === "given",
  );
  const send = () => {
    if (sending || !draft.trim()) return;
    setSending(true);
    setSendFailure(undefined);
    setMailed(false);
    (asMail
      ? core.sendMail(other.id, draft, "")
      : core.send(other.id, draft, threadId)
    ).then(
      () => {
        // What was typed meanwhile stays.
        setDraft((now) => (now === draft ? "" : now));
        setSending(false);
        setMailed(asMail);
        refresh();
      },
      (error) => {
        setSendFailure(`Couldn’t send: ${message(error)}`);
        setSending(false);
      },
    );
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-3">
        <HubAvatar id={other.id} size={36} />
        <div className="min-w-0 flex-1">
          {title === undefined ? (
            <h1 className="truncate text-lg font-bold tracking-tight">
              {other.name}
              {thread && " · "}
              {thread && (
                <span className="font-normal text-muted-foreground">
                  {thread.title}
                </span>
              )}
            </h1>
          ) : (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                if (!title.trim()) return;
                change(rename(title), () => setTitle(undefined));
              }}
            >
              <Input
                autoFocus
                aria-label={t("conversation.topicTitle")}
                value={title}
                maxLength={80}
                onChange={(event) => setTitle(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Escape") setTitle(undefined);
                }}
              />
            </form>
          )}
          <p className="truncate text-xs text-muted-foreground">
            {[
              working === undefined
                ? ""
                : working
                  ? t("chat.working")
                  : t("conversation.idle"),
              where,
            ]
              .filter(Boolean)
              .join(" · ")}
          </p>
        </div>
        <StarButton kind="chat" id={other.id} name={other.name} />
        <Button variant="outline" size="sm" onClick={settings}>
          <SettingsIcon aria-hidden />
          {t("conversation.botSettings")}
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger
            aria-label={t("conversation.more")}
            className="flex size-8 items-center justify-center rounded-lg hover:bg-muted"
          >
            <EllipsisIcon aria-hidden className="size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={bots}>
              {t("conversation.withBots")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={mail}>
              {t("conversation.inbox")}
            </DropdownMenuItem>
            {thread && (
              <>
                <DropdownMenuItem onSelect={() => setTitle(thread.title)}>
                  {t("conversation.renameTopic")}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => change(close())}>
                  {t("conversation.closeTopic")}
                </DropdownMenuItem>
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      {topicFailure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t change the topic: {topicFailure}
        </p>
      )}
      {readFailure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the conversation: {readFailure}
        </p>
      )}
      {entries?.length === 0 && (
        <p className="text-sm text-muted-foreground">
          Nothing said yet. Write to {other.name} below.
        </p>
      )}
      {entries && (
        <Transcript
          entries={entries}
          left={other.id}
          names={(id) => (id === other.id ? other.name : t("conversation.you"))}
          marked={shown?.message}
          markedRef={marked}
        />
      )}
      {events && events.length > 0 && (
        <section className="flex flex-col gap-1">
          <h2 className="text-xs font-semibold text-muted-foreground">
            {t("conversation.activity")}
          </h2>
          <ul
            aria-label={t("conversation.activity")}
            className="flex flex-col gap-1"
          >
            {events.map((event) => (
              <li key={event.id} className="text-xs text-muted-foreground">
                <time dateTime={event.at}>
                  {format.time(event.at, {
                    hour: "numeric",
                    minute: "2-digit",
                  })}
                </time>{" "}
                {event.kind === EventKind.EventToolUse
                  ? t("conversation.usedTool", {
                      name: names(event.sender),
                      tool: event.tool ?? "",
                    })
                  : event.kind === EventKind.EventWorkerStart
                    ? t("conversation.startedWorking", {
                        name: names(event.sender),
                      })
                    : t("conversation.answered", {
                        name: names(event.sender),
                        body: event.body ?? "",
                      })}
              </li>
            ))}
          </ul>
        </section>
      )}
      {waiting && (
        <p role="status" className="text-xs text-muted-foreground">
          Waiting for {other.name}…
        </p>
      )}
      <div ref={end} />
      {mailed && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("conversation.mailSent")}
        </p>
      )}
      {sendFailure && (
        <p role="alert" className="text-xs text-danger">
          {sendFailure}
        </p>
      )}
      <form
        onSubmit={(event) => {
          event.preventDefault();
          send();
        }}
        className="flex flex-col gap-2 rounded-xl border bg-card p-2"
      >
        <Textarea
          autoFocus
          aria-label={t(
            asMail ? "conversation.mailTo" : "conversation.messageTo",
            { name: other.name },
          )}
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          // Enter sends and Shift+Enter breaks the line. An Enter that
          // ends an input method's composition, as in Korean, is
          // neither.
          onKeyDown={(event) => {
            if (
              event.key !== "Enter" ||
              event.shiftKey ||
              event.nativeEvent.isComposing
            )
              return;
            event.preventDefault();
            send();
          }}
          className="max-h-40 min-h-10 border-0 shadow-none focus-visible:ring-0"
        />
        <div className="flex items-center gap-2">
          <div
            role="group"
            aria-label={t("conversation.sendAs")}
            className="flex rounded-lg bg-muted p-0.5"
          >
            {[
              [t("conversation.asChat"), false],
              [t("conversation.asMail"), true],
            ].map(([name, mailing]) => (
              <Button
                key={String(name)}
                type="button"
                size="xs"
                variant={asMail === mailing ? "outline" : "ghost"}
                aria-pressed={asMail === mailing}
                onClick={() => setAsMail(mailing as boolean)}
              >
                {name}
              </Button>
            ))}
          </div>
          {engine && (
            <span className="min-w-0 truncate text-xs text-muted-foreground">
              {engine}
            </span>
          )}
          <Button
            type="submit"
            size="sm"
            className="ml-auto"
            disabled={sending || !draft.trim()}
          >
            {t("conversation.send")}
          </Button>
        </div>
      </form>
    </div>
  );
}

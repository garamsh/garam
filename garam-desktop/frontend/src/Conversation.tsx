import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { ArrowUpIcon, EllipsisIcon, PaperclipIcon, XIcon } from "lucide-react";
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
  type Upload,
} from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import { StarButton } from "./StarButton";
import { Transcript } from "./Transcript";
import { usePolled } from "./usePolled";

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

// The chat between the owner and other, which is the one they have.
// shown is a message to scroll to and mark, as a clicked notification
// asks, a new object each click. doing opens what the bot is doing,
// where other is a bot, and bots its chats with other bots.
export function Conversation({
  core,
  other,
  shown,
  working,
  draft,
  setDraft,
  where,
  engine,
  doing,
  bots,
  sent,
}: {
  core: HubCore;
  other: Participant;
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
  doing?: () => void;
  bots?: () => void;
  // Told when a message went, for the list to show it.
  sent: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const names = (id: string) => (id === other.id ? other.name : id);
  const read = useCallback(
    () => core.conversation(other.id, DEFAULT_THREAD),
    [core, other.id],
  );
  const readEvents = useCallback(
    () => core.conversationEvents(other.id, DEFAULT_THREAD),
    [core, other.id],
  );
  const { data: events } = usePolled(readEvents);
  const { data: entries, failure: readFailure, refresh } = usePolled(read);
  // Whether the draft goes as a mail, which the other reads in its
  // inbox, and not as a chat message.
  const [asMail, setAsMail] = useState(false);
  const [sending, setSending] = useState(false);
  const [sendFailure, setSendFailure] = useState<string>();
  // A mail went, which the chat does not show.
  const [mailed, setMailed] = useState(false);
  // The files chosen to go with the next message.
  const [files, setFiles] = useState<File[]>([]);
  const picker = useRef<HTMLInputElement>(null);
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
  // A mail carries words alone; a chat takes words, files or both.
  const sendable = asMail
    ? Boolean(draft.trim()) && files.length === 0
    : Boolean(draft.trim() || files.length);
  const send = () => {
    if (sending || !sendable) return;
    setSending(true);
    setSendFailure(undefined);
    setMailed(false);
    const going = files;
    (asMail
      ? core.sendMail(other.id, draft, "")
      : going.length
        ? Promise.all(going.map(upload)).then((all) =>
            core.sendWithFiles(other.id, draft, all, DEFAULT_THREAD),
          )
        : core.send(other.id, draft, DEFAULT_THREAD)
    ).then(
      () => {
        // What was typed meanwhile stays.
        setDraft((now) => (now === draft ? "" : now));
        setFiles((now) => (now === going ? [] : now));
        setSending(false);
        setMailed(asMail);
        refresh();
        sent();
      },
      (error) => {
        setSendFailure(
          t("conversation.sendFailed", { reason: message(error) }),
        );
        setSending(false);
      },
    );
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b px-7 py-3.5">
        <div className="flex min-w-0 items-center gap-3">
          <HubAvatar id={other.id} size={36} />
          <div className="flex min-w-0 flex-col">
            <h1 className="truncate text-base font-semibold">{other.name}</h1>
            <p className="flex items-center gap-1.5 truncate text-xs text-muted-foreground">
              {working !== undefined && (
                <span
                  aria-hidden
                  className={`size-2 shrink-0 rounded-full ${working ? "bg-ok" : "bg-muted-foreground/40"}`}
                />
              )}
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
        </div>
        <div className="flex items-center gap-2">
          <StarButton kind="chat" id={other.id} name={other.name} />
          {doing && (
            <Button variant="outline" onClick={doing}>
              {t("conversation.doing")}
            </Button>
          )}
          {bots && (
            <DropdownMenu>
              <DropdownMenuTrigger
                aria-label={t("conversation.more")}
                className="flex size-9 items-center justify-center rounded-lg border hover:bg-muted"
              >
                <EllipsisIcon aria-hidden className="size-4" />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={bots}>
                  {t("conversation.withBots")}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto px-7 py-7">
        <div className="mx-auto flex max-w-3xl flex-col gap-5">
          {readFailure && (
            <p role="alert" className="text-xs text-danger">
              {t("conversation.readFailed", { reason: readFailure })}
            </p>
          )}
          {entries?.length === 0 && (
            <p className="text-sm text-muted-foreground">
              {t("conversation.empty", { name: other.name })}
            </p>
          )}
          {entries && (
            <Transcript
              entries={entries}
              left={other.id}
              names={(id) =>
                id === other.id ? other.name : t("conversation.you")
              }
              marked={shown?.message}
              markedRef={marked}
            />
          )}
          {events && events.length > 0 && (
            <section>
              <h2 className="sr-only">{t("conversation.activity")}</h2>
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
              {t("conversation.waiting", { name: other.name })}
            </p>
          )}
          <div ref={end} />
        </div>
      </div>
      <div className="mx-auto flex w-full max-w-3xl flex-col gap-2 px-7 pb-6">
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
          className="flex flex-col gap-2 rounded-2xl border bg-card p-2.5 shadow-sm"
        >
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
                  <span className="max-w-40 truncate">{file.name}</span>
                  <button
                    type="button"
                    aria-label={t("conversation.detach", { name: file.name })}
                    onClick={() =>
                      setFiles((now) => now.filter((_, at) => at !== index))
                    }
                    className="flex size-5 items-center justify-center rounded-sm hover:bg-background"
                  >
                    <XIcon aria-hidden className="size-3" />
                  </button>
                </li>
              ))}
            </ul>
          )}
          {asMail && files.length > 0 && (
            <p role="status" className="px-1 text-xs text-warn">
              {t("conversation.mailNoFiles")}
            </p>
          )}
          <Textarea
            autoFocus
            aria-label={t(
              asMail ? "conversation.mailTo" : "conversation.messageTo",
              { name: other.name },
            )}
            placeholder={t(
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
              variant="outline"
              size="icon"
              aria-label={t("conversation.attach")}
              title={t("conversation.attach")}
              disabled={asMail}
              onClick={() => picker.current?.click()}
            >
              <PaperclipIcon aria-hidden />
            </Button>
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
              <span className="ml-auto min-w-0 truncate text-xs text-muted-foreground">
                {engine}
              </span>
            )}
            <Button
              type="submit"
              size="icon"
              className={engine ? "" : "ml-auto"}
              aria-label={t("conversation.send")}
              title={t("conversation.send")}
              disabled={sending || !sendable}
            >
              <ArrowUpIcon aria-hidden />
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}

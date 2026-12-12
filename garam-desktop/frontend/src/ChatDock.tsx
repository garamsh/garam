import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import {
  ChevronDownIcon,
  ChevronLeftIcon,
  MessageCircleIcon,
  Maximize2Icon,
  SendIcon,
} from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import { DEFAULT_THREAD, type HubCore, type Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { useT } from "./i18n";
import { message } from "./message";
import { Transcript } from "./Transcript";
import { usePolled } from "./usePolled";

// The chats floating at the screen's bottom right: collapsed to a
// button at first, then the list of the bots' chats, then one chat.
export function ChatDock({
  core,
  openFull,
  shown,
}: {
  core: Pick<HubCore, "participants" | "conversation" | "send">;
  // Opens a chat on the Chat screen.
  openFull: (bot: Participant) => void;
  // Not on the screens that hold the chats themselves. The dock keeps
  // its chat and whether it is open for when it shows again.
  shown: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  // The chat in the dock, absent while the list shows.
  const [room, setRoom] = useState<Participant>();
  // Absent until the core answers.
  const [bots, setBots] = useState<Participant[]>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    if (!open) return;
    let current = true;
    core.participants().then(
      (all) => {
        if (!current) return;
        setBots(all.filter((one) => one.kind === "bot"));
        setFailure(undefined);
      },
      (error) => current && setFailure(message(error)),
    );
    return () => {
      current = false;
    };
  }, [core, open]);

  // Focus goes into the dock as it opens, and back to its button as it
  // is minimized, but not on the first render.
  const launcher = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLElement>(null);
  const was = useRef(open);
  useEffect(() => {
    if (was.current !== open) (open ? panel : launcher).current?.focus();
    was.current = open;
  }, [open]);

  if (!shown) return null;
  if (!open) {
    return (
      <button
        ref={launcher}
        type="button"
        aria-expanded="false"
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
        className="fixed right-4 bottom-4 z-20 flex h-12 items-center gap-2.5 rounded-full border bg-popover px-4 text-sm font-semibold text-popover-foreground shadow-lg hover:bg-muted"
      >
        <MessageCircleIcon aria-hidden className="size-4" />
        {t("dock.chats")}
      </button>
    );
  }
  return (
    <section
      ref={panel}
      tabIndex={-1}
      // Escape minimizes, unless it ends an input method's composition.
      onKeyDown={(event) => {
        if (event.key === "Escape" && !event.nativeEvent.isComposing) {
          event.stopPropagation();
          setOpen(false);
        }
      }}
      role="dialog"
      aria-label={room ? room.name : t("dock.chats")}
      className="fixed right-4 bottom-4 z-20 flex h-135 w-95 flex-col outline-none overflow-hidden rounded-xl border bg-popover text-popover-foreground shadow-lg"
    >
      <header className="flex items-center gap-1 px-2 py-2">
        {room && (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("dock.back")}
            onClick={() => setRoom(undefined)}
          >
            <ChevronLeftIcon aria-hidden />
          </Button>
        )}
        {room && <HubAvatar id={room.id} size={24} />}
        <h2 className="min-w-0 flex-1 truncate px-2 text-base font-bold">
          {room ? room.name : t("dock.chats")}
        </h2>
        {room && (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("dock.full")}
            title={t("dock.full")}
            onClick={() => openFull(room)}
          >
            <Maximize2Icon aria-hidden />
          </Button>
        )}
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("dock.minimize")}
          title={t("dock.minimize")}
          onClick={() => setOpen(false)}
        >
          <ChevronDownIcon aria-hidden />
        </Button>
      </header>
      {room ? (
        <Room core={core} bot={room} />
      ) : (
        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-2">
          {failure && (
            <p role="alert" className="px-2 text-xs text-danger">
              {t("dock.failed", { reason: failure })}
            </p>
          )}
          {bots?.length === 0 && (
            <p className="px-2 py-6 text-center text-sm text-muted-foreground">
              {t("dock.none")}
            </p>
          )}
          <ul aria-label={t("dock.chats")} className="flex flex-col gap-0.5">
            {bots?.map((bot) => (
              <li key={bot.id}>
                <button
                  type="button"
                  onClick={() => setRoom(bot)}
                  className="flex h-12 w-full items-center gap-2.5 rounded-lg px-2 text-left hover:bg-muted"
                >
                  <HubAvatar id={bot.id} size={32} />
                  <span className="min-w-0 flex-1 truncate text-sm font-semibold">
                    {bot.name}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

// One bot's chat: what was said, and the box to say more in.
function Room({
  core,
  bot,
}: {
  core: Pick<HubCore, "conversation" | "send">;
  bot: Participant;
}) {
  const t = useT();
  const read = useCallback(
    () => core.conversation(bot.id, DEFAULT_THREAD),
    [core, bot.id],
  );
  const { data: entries, failure: readFailure, refresh } = usePolled(read);
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const [sendFailure, setSendFailure] = useState<string>();
  const end = useRef<HTMLDivElement>(null);
  const count = entries?.length;
  useEffect(() => {
    end.current?.scrollIntoView?.({ block: "end" });
  }, [count]);
  const send = () => {
    if (sending || !draft.trim()) return;
    setSending(true);
    setSendFailure(undefined);
    core.send(bot.id, draft, DEFAULT_THREAD).then(
      () => {
        // What was typed meanwhile stays.
        setDraft((now) => (now === draft ? "" : now));
        setSending(false);
        refresh();
      },
      (error) => {
        setSendFailure(t("dock.sendFailed", { reason: message(error) }));
        setSending(false);
      },
    );
  };
  return (
    <>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 pb-2">
        {readFailure && (
          <p role="alert" className="text-xs text-danger">
            {t("dock.failed", { reason: readFailure })}
          </p>
        )}
        {entries && (
          <Transcript
            entries={entries}
            left={bot.id}
            names={(id) => (id === bot.id ? bot.name : t("conversation.you"))}
          />
        )}
        <div ref={end} />
      </div>
      {sendFailure && (
        <p role="alert" className="px-3 text-xs text-danger">
          {sendFailure}
        </p>
      )}
      <div className="flex items-end gap-2 border-t p-2">
        <Textarea
          aria-label={t("dock.write", { name: bot.name })}
          placeholder={t("dock.write", { name: bot.name })}
          className="max-h-32 min-h-10"
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          // Enter sends and Shift+Enter breaks the line. An Enter that
          // ends an input method's composition is neither.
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
        />
        <Button
          size="icon"
          aria-label={t("dock.send")}
          disabled={sending || !draft.trim()}
          onClick={send}
        >
          <SendIcon aria-hidden />
        </Button>
      </div>
    </>
  );
}

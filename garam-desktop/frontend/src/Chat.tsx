import { Button } from "@garam/design/ui/button";
import { ChevronRightIcon, UserRoundIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import { BotConversations } from "./BotConversations";
import { BotInbox } from "./BotInbox";
import { Conversation } from "./Conversation";
import type { HubCore, Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { message } from "./message";
import { nameOf } from "./names";
import type { OpenedChat } from "./place";

// The hub's participants and the conversation with the one opened.
// opened is a chat to open at its message, as a clicked notification
// asks, a new object each click.
export function Chat({
  core,
  opened,
  newBot,
}: {
  core: HubCore;
  opened?: OpenedChat;
  newBot: () => void;
}) {
  // Absent until the core answers.
  const [all, setAll] = useState<Participant[]>();
  const [failure, setFailure] = useState<string>();
  const [open, setOpen] = useState<Participant>();
  // The message of the open chat a click asked to show.
  const [shown, setShown] = useState<OpenedChat>();
  // The participant a click named whom the hub does not hold.
  const [missing, setMissing] = useState<string>();
  const [mailing, setMailing] = useState(false);
  const [reading, setReading] = useState(false);
  // The opened last acted on, so a later read of the participants
  // does not open it again.
  const acted = useRef<OpenedChat>(undefined);

  const read = useCallback(() => {
    setFailure(undefined);
    core.participants().then(setAll, (error) => setFailure(message(error)));
  }, [core]);
  useEffect(read, [read]);
  useEffect(() => {
    if (!opened || !all || acted.current === opened) return;
    acted.current = opened;
    const other = all.find(
      (one) => one.kind === "bot" && one.id === opened.participant,
    );
    setMailing(false);
    setReading(false);
    setOpen(other);
    setShown(other && opened);
    setMissing(other ? undefined : opened.participant);
  }, [opened, all]);
  // Opens one as the owner chooses, with no message a click named.
  const choose = (one?: Participant) => {
    setShown(undefined);
    setMissing(undefined);
    setOpen(one);
  };

  if (open && mailing) {
    return (
      <BotInbox
        key={open.id}
        core={core}
        bot={open}
        names={nameOf(all)}
        back={() => setMailing(false)}
      />
    );
  }
  if (open && reading) {
    return (
      <BotConversations
        key={open.id}
        core={core}
        bot={open}
        bots={
          new Set(all?.filter((one) => one.kind === "bot").map((one) => one.id))
        }
        names={nameOf(all)}
        back={() => setReading(false)}
      />
    );
  }
  if (open) {
    return (
      <Conversation
        key={open.id}
        core={core}
        other={open}
        shown={shown}
        back={() => choose(undefined)}
        mail={() => setMailing(true)}
        bots={() => setReading(true)}
      />
    );
  }
  return (
    <>
      <div className="flex items-center justify-between gap-4 pt-2">
        <h1 className="text-2xl font-bold tracking-tight">Chat</h1>
        <Button onClick={newBot}>New bot</Button>
      </div>
      {missing && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t open the chat with {missing}: no such bot is here.
        </p>
      )}
      {failure && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-xs text-danger">
            Couldn’t read who is here: {failure}
          </p>
          <Button variant="outline" onClick={read}>
            Try again
          </Button>
        </div>
      )}
      {all && (
        <ul
          aria-label="Participants"
          className="divide-y rounded-xl border bg-card"
        >
          {all.map((one) => (
            <li key={one.id}>
              {one.kind === "bot" ? (
                <button
                  type="button"
                  onClick={() => choose(one)}
                  className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-muted/50"
                >
                  <HubAvatar id={one.id} size={36} />
                  <Name one={one} />
                  <ChevronRightIcon
                    aria-hidden
                    className="size-4 shrink-0 text-muted-foreground"
                  />
                </button>
              ) : (
                // The one person is whoever reads this.
                <div className="flex items-center gap-3 px-4 py-3">
                  <span
                    aria-hidden
                    className="flex size-9 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground"
                  >
                    <UserRoundIcon className="size-5" />
                  </span>
                  <Name one={one} note="You" />
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

function Name({ one, note }: { one: Participant; note?: string }) {
  return (
    <span className="block min-w-0 flex-1">
      <span className="block truncate text-sm font-semibold">{one.name}</span>
      {note && (
        <span className="block text-xs text-muted-foreground">{note}</span>
      )}
    </span>
  );
}

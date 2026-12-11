import { Button } from "@garam/design/ui/button";
import { ChevronRightIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { BotConversations } from "./BotConversations";
import { BotInbox } from "./BotInbox";
import { Conversation } from "./Conversation";
import type { HubCore, Participant } from "./hub";
import { message } from "./message";
import { nameOf } from "./names";
import { NewBotForm } from "./NewBotForm";

// The hub's participants, the conversation with the one opened and the
// form of a new bot.
export function Chat({ core }: { core: HubCore }) {
  // Absent until the core answers.
  const [all, setAll] = useState<Participant[]>();
  const [failure, setFailure] = useState<string>();
  const [open, setOpen] = useState<Participant>();
  const [creating, setCreating] = useState(false);
  const [mailing, setMailing] = useState(false);
  const [reading, setReading] = useState(false);

  const read = useCallback(() => {
    setFailure(undefined);
    core.participants().then(setAll, (error) => setFailure(message(error)));
  }, [core]);
  useEffect(read, [read]);

  if (creating) {
    return (
      <NewBotForm
        core={core}
        created={(bot) => {
          setCreating(false);
          setOpen(bot);
          read();
        }}
        cancel={() => setCreating(false)}
      />
    );
  }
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
        back={() => setOpen(undefined)}
        mail={() => setMailing(true)}
        bots={() => setReading(true)}
      />
    );
  }
  return (
    <>
      <div className="flex items-center justify-between gap-4 pt-2">
        <h1 className="text-2xl font-bold tracking-tight">Chat</h1>
        <Button onClick={() => setCreating(true)}>New bot</Button>
      </div>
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
                  onClick={() => setOpen(one)}
                  className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-muted/50"
                >
                  <Name one={one} />
                  <ChevronRightIcon
                    aria-hidden
                    className="size-4 shrink-0 text-muted-foreground"
                  />
                </button>
              ) : (
                // The one person is whoever reads this.
                <div className="flex items-center gap-3 px-4 py-3">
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

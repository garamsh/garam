import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { ArrowLeftIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import type { HubCore, Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { message } from "./message";
import { StarButton } from "./StarButton";
import { Transcript } from "./Transcript";
import { usePolled } from "./usePolled";

// The chat between the owner and other. shown is a message to scroll
// to and mark, as a clicked notification asks, a new object each click.
export function Conversation({
  core,
  other,
  shown,
  back,
  mail,
  bots,
}: {
  core: HubCore;
  other: Participant;
  shown?: { message: string };
  back: () => void;
  mail: () => void;
  // Opens the other's chats with other bots.
  bots: () => void;
}) {
  const read = useCallback(() => core.conversation(other.id), [core, other.id]);
  const { data: entries, failure: readFailure, refresh } = usePolled(read);
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const [sendFailure, setSendFailure] = useState<string>();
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
    core.send(other.id, draft).then(
      () => {
        // What was typed meanwhile stays.
        setDraft((now) => (now === draft ? "" : now));
        setSending(false);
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
      <div className="flex items-center gap-2">
        <Button variant="ghost" size="icon" aria-label="Back" onClick={back}>
          <ArrowLeftIcon aria-hidden />
        </Button>
        <HubAvatar id={other.id} size={36} />
        <h1 className="min-w-0 truncate text-2xl font-bold tracking-tight">
          {other.name}
        </h1>
        <StarButton kind="chat" id={other.id} name={other.name} />
        <Button variant="outline" size="sm" className="ml-auto" onClick={bots}>
          With bots
        </Button>
        <Button variant="outline" size="sm" onClick={mail}>
          Mail
        </Button>
      </div>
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
          names={(id) => (id === other.id ? other.name : "You")}
          marked={shown?.message}
          markedRef={marked}
        />
      )}
      {waiting && (
        <p role="status" className="text-xs text-muted-foreground">
          Waiting for {other.name}…
        </p>
      )}
      <div ref={end} />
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
        className="flex items-end gap-2"
      >
        <Textarea
          autoFocus
          aria-label={`Message to ${other.name}`}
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
          className="max-h-40 min-h-10"
        />
        <Button type="submit" disabled={sending || !draft.trim()}>
          Send
        </Button>
      </form>
    </div>
  );
}

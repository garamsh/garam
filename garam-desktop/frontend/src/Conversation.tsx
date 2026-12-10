import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { ArrowLeftIcon } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import type { HubCore, Participant } from "./hub";
import { message } from "./message";
import { usePolled } from "./usePolled";

export function Conversation({
  core,
  other,
  back,
  mail,
}: {
  core: HubCore;
  other: Participant;
  back: () => void;
  mail: () => void;
}) {
  const read = useCallback(() => core.conversation(other.id), [core, other.id]);
  const { data: entries, failure: readFailure, refresh } = usePolled(read);
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const [sendFailure, setSendFailure] = useState<string>();
  const end = useRef<HTMLDivElement>(null);

  const count = entries?.length;
  useEffect(() => {
    end.current?.scrollIntoView?.({ block: "end" });
  }, [count]);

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
        <h1 className="min-w-0 truncate text-2xl font-bold tracking-tight">
          {other.name}
        </h1>
        <Button variant="outline" size="sm" className="ml-auto" onClick={mail}>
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
      <ol aria-label="Conversation" className="flex flex-col gap-3">
        {entries?.map((entry) => {
          const theirs = entry.sender === other.id;
          return (
            <li
              key={entry.id}
              className={`flex flex-col gap-1 ${theirs ? "items-start" : "items-end"}`}
            >
              <span className="sr-only">
                {theirs ? other.name : "You"} said
              </span>
              <p
                className={`max-w-[85%] rounded-xl px-3.5 py-2.5 text-sm break-words whitespace-pre-wrap ${theirs ? "border bg-card" : "bg-muted"}`}
              >
                {entry.body}
              </p>
              {entry.task === "failed" && (
                <span className="text-xs text-danger">
                  {other.name} couldn’t answer this.
                </span>
              )}
            </li>
          );
        })}
      </ol>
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

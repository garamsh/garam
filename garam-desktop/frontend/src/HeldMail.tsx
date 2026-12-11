import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import type { HubCore, Sent } from "./hub";
import { message } from "./message";
import type { Names } from "./names";
import { Transcript } from "./Transcript";
import { usePolled } from "./usePolled";

// A mail no permission rule allows, and what the owner can do about it.
// done is told when the mail is no longer waiting here.
export function HeldMail({
  core,
  held,
  names,
  done,
  leave,
}: {
  core: HubCore;
  held: Sent;
  names: Names;
  done: () => void;
  leave: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();

  const answer = (what: string, call: () => Promise<void>) => {
    setBusy(true);
    setFailure(undefined);
    call().then(
      () => {
        setBusy(false);
        done();
      },
      (error) => {
        setBusy(false);
        setFailure(`Couldn’t ${what}: ${message(error)}`);
      },
    );
  };

  return (
    <div className="flex flex-col items-start gap-3">
      <p className="text-sm">
        <strong>{names(held.sender)}</strong> to{" "}
        <strong>{names(held.recipient)}</strong>
      </p>
      <p className="text-sm break-words whitespace-pre-wrap">{held.body}</p>
      <p className="text-sm text-muted-foreground">No rule allows this mail.</p>
      <Context core={core} held={held} names={names} />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          disabled={busy}
          onClick={() =>
            answer("allow the mail", () => core.approveMessage(held.id, false))
          }
        >
          Allow once
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={busy}
          onClick={() =>
            answer("deny the mail", () => core.refuseMessage(held.id))
          }
        >
          Deny
        </Button>
        <Button variant="ghost" size="sm" disabled={busy} onClick={leave}>
          Leave it
        </Button>
      </div>
    </div>
  );
}

// The chat a held message's sender and recipient had before it, shown
// on the owner's asking.
function Context({
  core,
  held,
  names,
}: {
  core: HubCore;
  held: Sent;
  names: Names;
}) {
  const [shown, setShown] = useState(false);
  return (
    <>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="self-start"
        aria-expanded={shown}
        onClick={() => setShown(!shown)}
      >
        Conversation
      </Button>
      {shown && <HeldConversation core={core} held={held} names={names} />}
    </>
  );
}

function HeldConversation({
  core,
  held,
  names,
}: {
  core: HubCore;
  held: Sent;
  names: Names;
}) {
  const read = useCallback(
    () => core.conversationBetween(held.sender, held.recipient),
    [core, held.sender, held.recipient],
  );
  const { data: entries, failure } = usePolled(read);
  if (failure) {
    return (
      <p role="alert" className="text-xs text-danger">
        Couldn’t read the conversation: {failure}
      </p>
    );
  }
  if (entries?.length === 0) {
    return (
      <p className="text-xs text-muted-foreground">
        {names(held.sender)} and {names(held.recipient)} haven’t chatted yet.
      </p>
    );
  }
  return (
    entries && (
      <Transcript entries={entries} left={held.recipient} names={names} />
    )
  );
}

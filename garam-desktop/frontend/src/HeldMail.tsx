import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import type { HubCore, Sent } from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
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
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();

  const answer = (what: Word, call: () => Promise<void>) => {
    setBusy(true);
    setFailure(undefined);
    call().then(
      () => {
        setBusy(false);
        done();
      },
      (error) => {
        setBusy(false);
        setFailure(t(what, { reason: message(error) }));
      },
    );
  };

  return (
    <div className="flex flex-col items-start gap-3">
      <p className="text-sm">
        {t("held.fromTo", {
          sender: names(held.sender),
          recipient: names(held.recipient),
        })}
      </p>
      <p className="text-sm break-words whitespace-pre-wrap">{held.body}</p>
      <p className="text-sm text-muted-foreground">{t("held.noRule")}</p>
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
            answer("held.allowFailed", () =>
              core.approveMessage(held.id, false),
            )
          }
        >
          {t("held.allowOnce")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={busy}
          onClick={() =>
            answer("held.denyFailed", () => core.refuseMessage(held.id))
          }
        >
          {t("held.deny")}
        </Button>
        <Button variant="ghost" size="sm" disabled={busy} onClick={leave}>
          {t("held.leave")}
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
  const t = useT();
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
        {t("held.conversation")}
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
  const t = useT();
  const read = useCallback(
    () => core.conversationBetween(held.sender, held.recipient),
    [core, held.sender, held.recipient],
  );
  const { data: entries, failure } = usePolled(read);
  if (failure) {
    return (
      <p role="alert" className="text-xs text-danger">
        {t("held.readFailed", { reason: failure })}
      </p>
    );
  }
  if (entries?.length === 0) {
    return (
      <p className="text-xs text-muted-foreground">
        {t("held.noChat", {
          sender: names(held.sender),
          recipient: names(held.recipient),
        })}
      </p>
    );
  }
  return (
    entries && (
      <Transcript entries={entries} left={held.recipient} names={names} />
    )
  );
}

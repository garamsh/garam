import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import type { HubCore, Sent } from "./hub";
import { message } from "./message";
import type { Names } from "./names";
import { Transcript } from "./Transcript";
import { usePolled } from "./usePolled";

// The action of a bot's call of a connector's tool, whose resource is the
// connector.
const TOOL_CALL = "tool.call";

// What waits for the owner: the grant requests and the held messages.
export function Waiting({ core, names }: { core: HubCore; names: Names }) {
  const requests = usePolled(core.grantRequests);
  const held = usePolled(core.heldMessages);
  const connectors = usePolled(core.connectors).data;
  const connectorName = (id: string) =>
    connectors?.find((one) => one.id === id)?.name ?? id;
  // The one answer being given: another waits for it.
  const [busy, setBusy] = useState(false);
  // Kept here, as what failed may be gone from the next read.
  const [failure, setFailure] = useState<string>();

  const answer = (what: string, call: () => Promise<void>) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .catch((error) => setFailure(`Couldn’t ${what}: ${message(error)}`))
      .finally(() => {
        setBusy(false);
        requests.refresh();
        held.refresh();
      });
  };

  const readFailure = requests.failure ?? held.failure;
  const waiting = (requests.data?.length ?? 0) + (held.data?.length ?? 0);
  return (
    <section aria-label="Waiting for you" className="flex flex-col gap-3">
      {readFailure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read what waits for you: {readFailure}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {waiting > 0 && (
        <h2 className="text-sm font-semibold">Waiting for you</h2>
      )}
      {requests.data?.map((request) => {
        const who = names(request.principal);
        return (
          <article
            key={request.id}
            aria-label={`Grant request from ${who}`}
            className="flex flex-col gap-3 rounded-xl border bg-card px-4 py-3"
          >
            {request.action === TOOL_CALL ? (
              <p className="text-sm break-words">
                <strong>{who}</strong> asks to use the connector{" "}
                <strong>{connectorName(request.resource)}</strong>
              </p>
            ) : (
              <p className="text-sm break-words">
                <strong>{who}</strong> asks for <code>{request.action}</code> on{" "}
                <strong>{names(request.resource)}</strong>
              </p>
            )}
            <div className="flex justify-end gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() =>
                  answer("refuse the request", () =>
                    core.refuseGrantRequest(request.id),
                  )
                }
              >
                Refuse
              </Button>
              <Button
                size="sm"
                disabled={busy}
                onClick={() =>
                  answer("grant the request", () =>
                    core.approveGrantRequest(request.id),
                  )
                }
              >
                Grant
              </Button>
            </div>
          </article>
        );
      })}
      {held.data?.map((one) => {
        const from = names(one.sender);
        return (
          <article
            key={one.id}
            aria-label={`Held message from ${from}`}
            className="flex flex-col gap-3 rounded-xl border bg-card px-4 py-3"
          >
            <p className="text-sm">
              <strong>{from}</strong> to <strong>{names(one.recipient)}</strong>
            </p>
            <p className="text-sm break-words whitespace-pre-wrap">
              {one.body}
            </p>
            <Context core={core} held={one} names={names} />
            <div className="flex flex-wrap justify-end gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() =>
                  answer("refuse the message", () => core.refuseMessage(one.id))
                }
              >
                Refuse
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() =>
                  answer("approve the message", () =>
                    core.approveMessage(one.id, true),
                  )
                }
              >
                Approve for good
              </Button>
              <Button
                size="sm"
                disabled={busy}
                onClick={() =>
                  answer("approve the message", () =>
                    core.approveMessage(one.id, false),
                  )
                }
              >
                Approve once
              </Button>
            </div>
          </article>
        );
      })}
    </section>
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

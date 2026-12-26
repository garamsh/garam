import { useEffect, useState } from "react";

import { InboxLetter } from "../inbox/reading";
import { Button } from "../ui/button";
import { INK } from "./dialog";
import { type SeatsEnv, SeatsProvider } from "./env";
import type { SeatTerms } from "./model";
import type { Seat, SeatsPort } from "./port";
import { SeatStep } from "./steps";
import { Terms } from "./terms";

// A member's application for a seat, answered in the Inbox of who keeps
// the seats. `seat` is one that stands applied; `done` is called after
// every answer, taken or refused by the platform, so the app reads its
// seats again.
export function SeatApplication({
  env,
  port,
  org,
  organization,
  seat,
  done,
}: {
  env: SeatsEnv;
  port: SeatsPort;
  org: string;
  organization: string;
  seat: Seat;
  done: () => void;
}) {
  const request = seat.request!;
  const [terms, setTerms] = useState<SeatTerms>();
  // The seat as it was when the window was opened, so that what is
  // approved is what the window read and never a later version.
  const [approving, setApproving] = useState<Seat>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let gone = false;
    port.terms(org, seat.id).then(
      (read) => !gone && setTerms(read),
      (error: unknown) => !gone && setFailure(env.why(error)),
    );
    return () => {
      gone = true;
    };
  }, [env, port, org, seat.id, seat.version]);
  const refuse = () => {
    setBusy(true);
    setFailure(undefined);
    port.refuse(org, request.id, request.version).then(done, (error) => {
      setFailure(env.why(error));
      setBusy(false);
      done();
    });
  };
  return (
    <SeatsProvider env={env}>
      <InboxLetter
        subject={env.t("seat.applied.subject", {
          member: request.member,
          name: seat.name,
        })}
        when={organization}
      >
        <div className="flex flex-col gap-4">
          {terms && <Terms terms={terms} />}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {env.t("seat.failed", { reason: failure })}
            </p>
          )}
          <div className="flex gap-2">
            <Button
              size="lg"
              className={INK}
              disabled={busy}
              onClick={() => setApproving(seat)}
            >
              {env.t("seat.approve")}
            </Button>
            <Button
              variant="outline"
              size="lg"
              disabled={busy}
              onClick={refuse}
            >
              {env.t("seat.decline")}
            </Button>
          </div>
        </div>
      </InboxLetter>
      {approving && (
        <SeatStep
          port={port}
          org={org}
          step={{ kind: "approve", seat: approving }}
          close={() => {
            setApproving(undefined);
            done();
          }}
          teamsFailed={() => {}}
        />
      )}
    </SeatsProvider>
  );
}

import { AcceptSeatDialog } from "@garam/design/seats/accept-dialog";
import { type SeatsEnv, SeatsProvider } from "@garam/design/seats/env";
import type { SeatTerms } from "@garam/design/seats/model";
import { SeatRequest } from "@garam/design/seats/request";
import { useMemo, useState } from "react";

import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import type { SeatView } from "../core/registeredBots";
import { useSeatAccounts } from "../teams/useSeatAccounts";

// What the Inbox asks of the core about the seats of the organizations.
export type SeatCore = Pick<
  Core,
  | "seats"
  | "acceptSeat"
  | "declineSeat"
  | "acceptSeatTerms"
  | "declineSeatTerms"
  | "listAccounts"
  | "engines"
  | "daemonStatus"
>;

// A seat that waits for the owner's answer: a request of the
// organization's, or later instructions for the bot in it.
export const seatWaits = (seat: SeatView) =>
  (seat.state === "asked" && !!seat.request?.byOrganization) ||
  (seat.state === "filled" &&
    !!seat.accepted &&
    seat.declined !== seat.terms.version);

export const seatKey = (seat: SeatView) => `${seat.organization}/${seat.id}`;

export const seatAt = (seat: SeatView) => seat.request?.at ?? seat.terms.at;

const termsOf = (terms: SeatView["terms"]): SeatTerms => ({
  name: terms.name,
  job: terms.job,
  instructions: terms.hidden ? undefined : terms.instructions,
});

// A seat's request read in the Inbox, and what accepting it asks for.
export function InboxSeat({
  core,
  seat,
  organization,
  bots,
  addAccount,
  done,
}: {
  core: SeatCore;
  seat: SeatView;
  // The organization by name.
  organization: string;
  // The owner's bots the seat's bot may be shown as one with.
  bots: { id: string; name: string }[];
  // Goes to Settings' AI accounts.
  addAccount: () => void;
  // The seat was answered.
  done: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const env = useMemo<SeatsEnv>(
    () => ({
      t: (word, values) => t(word, values),
      why: (error) => message(error, t),
    }),
    [t],
  );
  // The seat as it was when the window was opened, so that what is
  // accepted is what the person read and never a later version.
  const [accepting, setAccepting] = useState<SeatView>();
  const [failure, setFailure] = useState<string>();
  const change = seat.state === "filled";
  const request = seat.request;
  const answered = () => {
    setFailure(undefined);
    done();
  };
  const accept = () => {
    if (!change) {
      setAccepting(seat);
      return;
    }
    setFailure(undefined);
    core
      .acceptSeatTerms(seat.organization, seat.id, seat.terms.version)
      .then(answered, (error: unknown) => setFailure(message(error, t)));
  };
  const decline = () =>
    (change || !request
      ? core.declineSeatTerms(seat.organization, seat.id, seat.terms.version)
      : core.declineSeat(seat.organization, request.id, request.version)
    ).then(done);
  return (
    <SeatsProvider env={env}>
      <SeatRequest
        organization={organization}
        when={format.dateTime(seatAt(seat), {
          dateStyle: "medium",
          timeStyle: "short",
        })}
        terms={termsOf(seat.terms)}
        before={change && seat.accepted ? termsOf(seat.accepted) : undefined}
        accept={accept}
        decline={decline}
      />
      {/* Accepted apart from the terms, on its own row of the Inbox. */}
      {seat.skillsWaiting > 0 && (
        <p className="text-sm">
          {t("skills.inbox", { count: String(seat.skillsWaiting) })}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.failed", { reason: failure })}
        </p>
      )}
      {accepting?.request && (
        <Accept
          core={core}
          organization={organization}
          bots={bots}
          addAccount={addAccount}
          accept={(choice) =>
            core.acceptSeat(
              accepting.organization,
              accepting.request!.id,
              accepting.request!.version,
              choice,
            )
          }
          close={() => {
            setAccepting(undefined);
            // Read again whether it was taken or refused as changed.
            done();
          }}
        />
      )}
    </SeatsProvider>
  );
}

// The accept window over the accounts, models and mode of this PC.
function Accept({
  core,
  organization,
  bots,
  addAccount,
  accept,
  close,
}: {
  core: SeatCore;
  organization: string;
  bots: { id: string; name: string }[];
  addAccount: () => void;
  accept: (choice: {
    engine: string;
    model: string;
    account: string;
    workspaceKind: string;
    personal: string;
  }) => Promise<unknown>;
  close: (taken: boolean) => void;
}) {
  const t = useT();
  const { data, failure } = useSeatAccounts(core);
  if (!data) {
    return failure ? (
      <p role="alert" className="text-xs text-danger">
        {t("seat.failed", { reason: failure })}
      </p>
    ) : null;
  }
  return (
    <AcceptSeatDialog
      organization={organization}
      bots={bots}
      accounts={data.accounts}
      developerMode={data.developerMode}
      addAccount={addAccount}
      accept={({ bot, account, model }) => {
        const colon = account.indexOf(":");
        return accept({
          engine: account.slice(0, colon),
          account: account.slice(colon + 1),
          model,
          workspaceKind: "",
          personal: bot,
        });
      }}
      close={close}
    />
  );
}

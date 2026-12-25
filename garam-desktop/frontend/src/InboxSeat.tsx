import {
  AcceptSeatDialog,
  type SeatAccount,
} from "@garam/design/seats/accept-dialog";
import { type SeatsEnv, SeatsProvider } from "@garam/design/seats/env";
import type { SeatTerms } from "@garam/design/seats/model";
import { SeatRequest } from "@garam/design/seats/request";
import { modelLabel } from "@garam/design/lib/models";
import { useCallback, useMemo, useState } from "react";

import { accountName, engineName } from "./accounts";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
import type { SeatView } from "./registeredBots";
import { usePolled } from "./usePolled";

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

// The engines a seat's bot runs on (ADR-0394 decision 8).
const SEAT_ENGINES = ["claude-code", "codex"];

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
  done,
}: {
  core: SeatCore;
  seat: SeatView;
  // The organization by name.
  organization: string;
  // The owner's bots the seat's bot may be shown as one with.
  bots: { id: string; name: string }[];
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
  const [accepting, setAccepting] = useState(false);
  const [failure, setFailure] = useState<string>();
  const change = seat.state === "filled";
  const request = seat.request;
  const answered = () => {
    setFailure(undefined);
    done();
  };
  const accept = () => {
    if (!change) {
      setAccepting(true);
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
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.failed", { reason: failure })}
        </p>
      )}
      {accepting && request && (
        <Accept
          core={core}
          organization={organization}
          bots={bots}
          accept={(choice) =>
            core.acceptSeat(
              seat.organization,
              request.id,
              request.version,
              choice,
            )
          }
          close={(taken) => {
            setAccepting(false);
            if (taken) done();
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
  accept,
  close,
}: {
  core: SeatCore;
  organization: string;
  bots: { id: string; name: string }[];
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
  const read = useCallback(async () => {
    const [engines, daemon, ...answers] = await Promise.all([
      core.engines(),
      core.daemonStatus(),
      ...SEAT_ENGINES.map((harness) => core.listAccounts(harness)),
    ]);
    const accounts: SeatAccount[] = SEAT_ENGINES.flatMap((harness, at) =>
      (answers[at].accounts ?? [])
        .filter((one) => one.state !== "missing" && one.state !== "expired")
        .map((one) => ({
          id: `${harness}:${one.id}`,
          name: `${engineName(harness)} ${accountName(one, t)}`,
          subscription: harness === "codex" && one.kind === "subscription",
          models: (
            engines.find((engine) => engine.id === harness)?.models ?? []
          ).map((model) => ({
            id: model.id,
            name: modelLabel(model.id).name,
          })),
        })),
    );
    return {
      accounts,
      developerMode:
        daemon.status.developerModeKnown && daemon.status.developerMode,
    };
  }, [core, t]);
  const { data, failure } = usePolled(read);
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

import type { SeatAccount } from "@garam/design/seats/accept-dialog";
import { Field, Pick, SeatDialog } from "@garam/design/seats/dialog";
import { SeatsProvider } from "@garam/design/seats/env";
import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import { useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import type { SeatView } from "../core/registeredBots";
import { useSeatsEnv } from "./seatsPort";
import { usePolled } from "../lib/usePolled";
import { type SeatAccountsCore, useSeatAccounts } from "./useSeatAccounts";

type BringCore = SeatAccountsCore & Pick<Core, "bringSeatBot">;

// A seat of the person's whose bot another PC of theirs runs.
export const runsElsewhere = (seat: SeatView) =>
  seat.state === "filled" && !!seat.pc && !seat.here;

// Has the seat's bot run on this PC instead (ADR-0394 decision 6). A
// bot this PC keeps comes back as it was; `kept` says it keeps one.
export function BringSeat({
  core,
  seat,
  kept,
  moved,
}: {
  core: BringCore;
  seat: SeatView;
  kept: boolean;
  moved: () => void;
}) {
  const botsHere = useBotsHere();
  const t = useT();
  const env = useSeatsEnv();
  const [asking, setAsking] = useState(false);
  const close = () => {
    setAsking(false);
    // A move whose answer was lost may have been made.
    moved();
  };
  if (!botsHere) return null;
  return (
    <SeatsProvider env={env}>
      <Button
        size="sm"
        variant="outline"
        className="self-start"
        onClick={() => setAsking(true)}
      >
        {t("seat.bring")}
      </Button>
      {asking &&
        (kept ? (
          <Ask core={core} seat={seat} close={close} />
        ) : (
          <AskWith core={core} seat={seat} close={close} />
        ))}
    </SeatsProvider>
  );
}

type AskProps = { core: BringCore; seat: SeatView; close: () => void };

function Line() {
  const t = useT();
  return <p className="text-sm">{t("seat.bring.line")}</p>;
}

function Developer() {
  const t = useT();
  return (
    <p role="alert" className="text-xs text-danger">
      {t("seat.bring.developer")}
    </p>
  );
}

function Ask({ core, seat, close }: AskProps) {
  const t = useT();
  const read = useCallback(() => core.daemonStatus(), [core]);
  const { data, failure } = usePolled(read);
  const developer =
    !!data?.status.developerModeKnown && data.status.developerMode;
  return (
    <SeatDialog
      title={t("seat.bring.title")}
      action={t("seat.bring.action")}
      complete={!!data && !developer}
      run={() =>
        core.bringSeatBot(seat.organization, seat.id, {
          engine: "",
          model: "",
          account: "",
          workspaceKind: "",
          personal: "",
        })
      }
      close={close}
    >
      <Line />
      {!!failure && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.failed", { reason: message(failure, t) })}
        </p>
      )}
      {developer && <Developer />}
    </SeatDialog>
  );
}

// A PC that keeps no bot of the seat makes one, of an account it has.
function AskWith({ core, seat, close }: AskProps) {
  const t = useT();
  const { data, failure } = useSeatAccounts(core);
  const [account, setAccount] = useState<string>();
  const [model, setModel] = useState("");
  const accounts: SeatAccount[] = data?.accounts ?? [];
  const chosen = accounts.find((one) => one.id === account) ?? accounts[0];
  return (
    <SeatDialog
      title={t("seat.bring.title")}
      action={t("seat.bring.action")}
      complete={!!data && !data.developerMode && !!chosen}
      run={() => {
        const colon = chosen!.id.indexOf(":");
        return core.bringSeatBot(seat.organization, seat.id, {
          engine: chosen!.id.slice(0, colon),
          account: chosen!.id.slice(colon + 1),
          model,
          workspaceKind: "",
          personal: "",
        });
      }}
      close={close}
    >
      <Line />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.failed", { reason: failure })}
        </p>
      )}
      {chosen && (
        <Field label={t("seat.accept.account")}>
          <Pick
            label={t("seat.accept.account")}
            value={chosen.id}
            choose={(next) => {
              setAccount(next);
              setModel("");
            }}
            options={accounts}
          />
        </Field>
      )}
      {chosen?.subscription && (
        <p className="-mt-2.5 text-xs text-muted-foreground">
          {t("seat.accept.codex")}
        </p>
      )}
      {!!chosen?.models.length && (
        <Field label={t("seat.accept.model")}>
          <Pick
            label={t("seat.accept.model")}
            value={model}
            choose={setModel}
            none={t("seat.accept.modelDefault")}
            options={chosen.models}
          />
        </Field>
      )}
      {data && !chosen && (
        <p className="text-sm text-muted-foreground">
          {t("seat.bring.noAccount")}
        </p>
      )}
      {data?.developerMode && <Developer />}
    </SeatDialog>
  );
}

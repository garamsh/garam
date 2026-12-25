import { useId, useState } from "react";

import { Button } from "../ui/button";

import { Field, Pick, SeatDialog } from "./dialog";
import { useT } from "./env";

export interface SeatAccount {
  id: string;
  name: string;
  // A Codex subscription, which leaves a risk said in one line.
  subscription?: boolean;
  // The models the account offers; none leaves the engine's own.
  models: { id: string; name: string }[];
}

export interface SeatAcceptance {
  // Empty for a new bot.
  bot: string;
  account: string;
  // Empty for the engine's own choice.
  model: string;
}

// What accepting a seat asks for and says (ADR-0394 decision 6): the
// bot, the AI and what the organization will see. The app lists the
// accounts a seat's bot may run on.
export function AcceptSeatDialog({
  organization,
  bots,
  accounts,
  developerMode,
  accept,
  close,
}: {
  organization: string;
  bots: { id: string; name: string }[];
  accounts: SeatAccount[];
  // A PC in developer mode accepts no seat.
  developerMode?: boolean;
  accept: (choice: SeatAcceptance) => Promise<unknown>;
  close: (done: boolean) => void;
}) {
  const t = useT();
  const [bot, setBot] = useState("");
  const [account, setAccount] = useState(accounts[0]?.id ?? "");
  const [model, setModel] = useState("");
  const [more, setMore] = useState(false);
  const details = useId();
  const chosen = accounts.find((one) => one.id === account);
  return (
    <SeatDialog
      title={t("seat.accept.title", { organization })}
      action={t("seat.accept.action")}
      complete={!developerMode && chosen !== undefined}
      run={() => accept({ bot, account, model })}
      close={close}
    >
      <Field label={t("seat.accept.bot")}>
        <Pick
          label={t("seat.accept.bot")}
          value={bot}
          choose={setBot}
          none={t("seat.accept.newBot")}
          options={bots}
        />
      </Field>
      <Field label={t("seat.accept.account")}>
        <Pick
          label={t("seat.accept.account")}
          value={account}
          choose={(next) => {
            setAccount(next);
            setModel("");
          }}
          options={accounts}
        />
      </Field>
      {chosen?.subscription && (
        <p className="-mt-2.5 text-xs text-muted-foreground">
          {t("seat.accept.codex")}
        </p>
      )}
      {chosen && chosen.models.length > 0 && (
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
      <ul className="flex flex-col gap-1.5 text-xs text-muted-foreground">
        <li>{t("seat.accept.seen")}</li>
        {/* What a deceived bot reaches with the login (decision 8). */}
        <li>{t("seat.accept.reach")}</li>
      </ul>
      <div className="flex flex-col items-start gap-1.5">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="-ml-2.5"
          aria-expanded={more}
          aria-controls={details}
          onClick={() => setMore(!more)}
        >
          {t("seat.accept.more")}
        </Button>
        <ul
          id={details}
          hidden={!more}
          className="flex flex-col [&[hidden]]:hidden gap-1.5 text-xs text-muted-foreground"
        >
          <li>{t("seat.accept.seenAll")}</li>
          <li>{t("seat.accept.notSent")}</li>
          <li>{t("seat.accept.apart")}</li>
          <li>{t("seat.accept.login")}</li>
        </ul>
      </div>
      {developerMode && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.accept.developer")}
        </p>
      )}
    </SeatDialog>
  );
}

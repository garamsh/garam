import { useState } from "react";

import { Field, SeatDialog, SELECT } from "./dialog";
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
        <select
          value={bot}
          onChange={(event) => setBot(event.target.value)}
          className={SELECT}
        >
          <option value="">{t("seat.accept.newBot")}</option>
          {bots.map((one) => (
            <option key={one.id} value={one.id}>
              {one.name}
            </option>
          ))}
        </select>
      </Field>
      <Field label={t("seat.accept.account")}>
        <select
          value={account}
          onChange={(event) => {
            setAccount(event.target.value);
            setModel("");
          }}
          className={SELECT}
        >
          {accounts.map((one) => (
            <option key={one.id} value={one.id}>
              {one.name}
            </option>
          ))}
        </select>
      </Field>
      {chosen && chosen.models.length > 0 && (
        <Field label={t("seat.accept.model")}>
          <select
            value={model}
            onChange={(event) => setModel(event.target.value)}
            className={SELECT}
          >
            <option value="">{t("seat.accept.modelDefault")}</option>
            {chosen.models.map((one) => (
              <option key={one.id} value={one.id}>
                {one.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      <ul className="flex flex-col gap-1.5 text-xs text-muted-foreground">
        <li>{t("seat.accept.apart")}</li>
        <li>{t("seat.accept.seen")}</li>
        <li>{t("seat.accept.login")}</li>
        {chosen?.subscription && <li>{t("seat.accept.codex")}</li>}
      </ul>
      {developerMode && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.accept.developer")}
        </p>
      )}
    </SeatDialog>
  );
}

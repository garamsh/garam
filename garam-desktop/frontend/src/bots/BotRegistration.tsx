import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { type FormEvent, useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import {
  type Registration,
  RegistrationState,
  WithheldKind,
} from "../core/registeredBots";
import { useRead } from "../lib/useRead";
import { WorkspaceKindChoice } from "./WorkspaceKindChoice";

export const stateWord = (state: RegistrationState) =>
  state === RegistrationState.StateRequested
    ? "orgBots.state.requested"
    : state === RegistrationState.StateActive
      ? "orgBots.state.active"
      : "orgBots.state.ended";

// One registration: where it stands, and what its owner can do with
// it.
export function RegistrationCard({
  core,
  org,
  registration: r,
  here,
  changed,
}: {
  core: Core;
  org: { id: string; name: string };
  registration: Registration;
  // Whether this PC holds the bot, which is what its isolation is of.
  here: boolean;
  changed: () => void;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [working, setWorking] = useState(false);
  const end = () => {
    setWorking(true);
    setFailure(undefined);
    core.endRegistered(r.id).then(
      () => {
        setWorking(false);
        setAsking(false);
        changed();
      },
      (error: unknown) => {
        setFailure(t("orgBots.endFailed", { reason: message(error, t) }));
        setWorking(false);
      },
    );
  };
  const seen = () => {
    setFailure(undefined);
    core
      .seenWithheld(r.id, r.withheld ?? [])
      .then(changed, (error: unknown) => setFailure(message(error, t)));
  };
  return (
    <section className="flex flex-col gap-2">
      {!!r.withheld?.length && (
        <div
          role="status"
          className="flex flex-col items-start gap-2 rounded-md border p-3 text-sm"
        >
          <p>{t("orgBots.withheld")}</p>
          <ul className="text-muted-foreground">
            {r.withheld.map((one) => (
              <li key={`${one.kind}/${one.id}`}>
                {t(
                  one.kind === WithheldKind.GivenSecret
                    ? "orgBots.withheld.secret"
                    : "orgBots.withheld.connector",
                  { name: one.name },
                )}
              </li>
            ))}
          </ul>
          <Button variant="outline" size="sm" onClick={seen}>
            {t("orgBots.withheld.seen")}
          </Button>
        </div>
      )}
      {r.state === RegistrationState.StateRequested && (
        <>
          <p className="text-sm">
            {t("orgBots.requested", { organization: org.name, name: r.name })}
          </p>
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            disabled={working}
            onClick={end}
          >
            {t("orgBots.cancelRequest")}
          </Button>
        </>
      )}
      {r.state === RegistrationState.StateActive && (
        <>
          {here && (
            <dl className="grid grid-cols-[6rem_1fr] gap-y-1 text-sm">
              <dt className="text-muted-foreground">
                {t("orgBots.isolation")}
              </dt>
              <dd>
                {r.isolation === "isolated"
                  ? t("orgBots.isolated")
                  : t("orgBots.onThisPc")}
              </dd>
            </dl>
          )}
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            onClick={() => setAsking(true)}
          >
            {t("orgBots.end")}
          </Button>
        </>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {asking && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setAsking(false)}
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("orgBots.endAsk", { name: r.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("orgBots.endBody", { name: r.name, organization: org.name })}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("orgBots.cancel")}
              </AlertDialogCancel>
              <Button disabled={working} onClick={end}>
                {t("orgBots.endConfirm")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </section>
  );
}

// The bots of this PC the owner may offer: not the ones a registration
// made.
const ownBots = (
  bots: { name: string }[] | null | undefined,
  taken: string[] = [],
) => (bots ?? []).map((b) => b.name).filter((name) => !taken.includes(name));

function BotSelect({
  value,
  names,
  change,
}: {
  value: string;
  names: string[];
  change: (name: string) => void;
}) {
  return (
    <select
      value={value}
      onChange={(event) => change(event.target.value)}
      className="h-9 rounded-md border bg-background px-2 text-sm"
    >
      {names.map((name) => (
        <option key={name} value={name}>
          {name}
        </option>
      ))}
    </select>
  );
}

// Offers one of the owner's bots to the organization, under a name the
// organization will list it by. bot fixes the bot offered, as a bot's
// profile asks; without it the owner picks one.
export function OfferForm({
  core,
  org,
  taken,
  bot,
  close,
  sent,
}: {
  core: Core;
  org: { id: string; name: string };
  // Bots that registrations made: not the owner's to offer.
  taken: string[];
  bot?: string;
  close: () => void;
  sent: (registration: Registration) => void;
}) {
  const t = useT();
  const listing = useRead(core.listBots);
  const mine = bot ? [bot] : ownBots(listing.data?.bots, taken);
  const [picked, setPicked] = useState("");
  const [name, setName] = useState<string>();
  const [kind, setKind] = useState("");
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const chosen = picked || mine[0] || "";
  const called = name ?? chosen;
  const send = async (event: FormEvent) => {
    event.preventDefault();
    if (!chosen || !called.trim()) return;
    setWorking(true);
    setFailure(undefined);
    try {
      const soul = (await core.readBot(chosen)).settings.definition.soul;
      sent(await core.offerBot(org.id, called.trim(), soul, kind));
    } catch (error) {
      setFailure(t("offer.failed", { reason: message(error, t) }));
      setWorking(false);
    }
  };
  return (
    <form
      onSubmit={send}
      className={bot ? "flex flex-col gap-3" : "flex max-w-xl flex-col gap-4"}
    >
      {!bot && (
        <h1 className="text-xl font-bold">
          {t("offer.title", { organization: org.name })}
        </h1>
      )}
      {!bot && listing.data && mine.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("offer.noBot")}</p>
      ) : (
        <>
          {!bot && (
            <label className="flex flex-col gap-1 text-sm">
              {t("offer.bot")}
              <BotSelect
                value={chosen}
                names={mine}
                change={(next) => {
                  setPicked(next);
                  setName(undefined);
                }}
              />
            </label>
          )}
          <label className="flex flex-col gap-1 text-sm">
            {t("offer.name")}
            <Input
              value={called}
              onChange={(event) => setName(event.target.value)}
            />
          </label>
          <WorkspaceKindChoice core={core} value={kind} change={setKind} />
        </>
      )}
      <div className="flex gap-2">
        <Button
          type="submit"
          size="sm"
          disabled={working || !chosen || !called.trim()}
        >
          {t("offer.send")}
        </Button>
        <Button type="button" variant="outline" size="sm" onClick={close}>
          {t("orgBots.cancel")}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </form>
  );
}

import { EllipsisIcon } from "lucide-react";
import { type ReactNode, useCallback, useEffect, useState } from "react";

import { Rows } from "../components/rows-loading";
import { ScreenAction, ScreenHead } from "../components/screen-head";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { type SeatsEnv, useEnv } from "./env";
import type { Seat, SeatsPort } from "./port";
import { SeatStep, type SeatStepOf, TeamsFailed } from "./steps";
import type { Word } from "./words";

// The organization's seats: what each is, who is in it, and the steps
// that may be taken from where it stands.
export function SeatsScreen({
  port,
  org,
  lead,
  write,
}: {
  port: SeatsPort;
  org: string;
  // The button that opens the app's menu on a narrow screen.
  lead?: ReactNode;
  // The seat, by address, to open a message to once it is listed: what
  // a screen elsewhere that names its bot leads to.
  write?: string;
}) {
  const { t, why } = useEnv();
  const [seats, setSeats] = useState<Seat[]>();
  // Unknown until answered, so neither side's action flashes by.
  const [mayKeep, setMayKeep] = useState<boolean>();
  const [failure, setFailure] = useState<string>();
  const [step, setStep] = useState<SeatStepOf>();
  const [written, setWritten] = useState<string>();
  const [short, setShort] = useState<string>();
  const to = seats?.find(
    (seat) => seat.id === write && seat.state === "filled",
  );
  if (to && written !== write) {
    setWritten(write);
    setStep({ kind: "mail", seat: to });
  }
  const read = useCallback(
    () =>
      port.seats(org).then(
        (list) => {
          setSeats(list);
          setFailure(undefined);
        },
        (error: unknown) => setFailure(why(error)),
      ),
    [port, org, why],
  );
  useEffect(() => {
    void read();
    // A question that fails is no refusal: the steps are offered, and
    // the platform refuses what may not be done.
    port.mayKeep(org).then(setMayKeep, () => setMayKeep(true));
  }, [port, org, read]);
  const shown = (seat: Seat) =>
    port
      .setShown(org, seat.id, !seat.shown)
      .then(read, (error: unknown) => setFailure(why(error)));
  return (
    <section
      aria-label={t("seat.title")}
      className="flex w-full max-w-3xl flex-col gap-4"
    >
      <ScreenHead title={t("seat.title")} count={seats?.length} lead={lead}>
        {mayKeep !== undefined && (
          <ScreenAction
            onClick={() => setStep({ kind: mayKeep ? "create" : "applyNew" })}
          >
            {t(mayKeep ? "seat.add" : "seat.apply.new")}
          </ScreenAction>
        )}
      </ScreenHead>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("seat.failed", { reason: failure })}
        </p>
      )}
      {!seats && !failure && <Rows label={t("seat.title")} avatar={false} />}
      {seats?.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("seat.none")}</p>
      )}
      {!!seats?.length && (
        <ul className="divide-y rounded-xl border bg-card">
          {seats.map((seat) => (
            <Row
              key={seat.id}
              seat={seat}
              mayKeep={mayKeep}
              open={setStep}
              show={shown}
            />
          ))}
        </ul>
      )}
      {step && (
        <SeatStep
          port={port}
          org={org}
          step={step}
          close={() => {
            // A step that answers late leaves a newer window be. A
            // refusal may mean what is listed is old, so every close
            // reads again.
            setStep((now) => (now === step ? undefined : now));
            void read();
          }}
          teamsFailed={setShort}
        />
      )}
      {short !== undefined && (
        <TeamsFailed name={short} close={() => setShort(undefined)} />
      )}
    </section>
  );
}

// Where a seat stands, in the words of the app.
export function standing(t: SeatsEnv["t"], seat: Seat) {
  const { bot, request, waiting } = seat;
  return [
    seat.job,
    seat.state === "filled" && bot
      ? t("seat.state.filled", { bot: bot.name, owner: bot.owner })
      : seat.state === "asked" || seat.state === "applied"
        ? t(`seat.state.${seat.state}`, { member: request?.member ?? "" })
        : t("seat.state.open"),
    bot?.declinedVersion !== undefined && t("seat.declined"),
    seat.teamsApart.length > 0 &&
      t("seat.teamsApart", { teams: seat.teamsApart.join(", ") }),
    seat.state !== "filled" &&
      waiting &&
      waiting.tasks + waiting.messages > 0 &&
      t("seat.waits", {
        tasks: String(waiting.tasks),
        messages: String(waiting.messages),
      }),
    seat.leftOut > 0 && t("seat.leftOut", { count: String(seat.leftOut) }),
  ]
    .filter(Boolean)
    .join(", ");
}

type Kind = Exclude<SeatStepOf["kind"], "create" | "applyNew">;

// The steps from each state, after reading it, which anybody may.
const STEPS: Record<Seat["state"], Kind[]> = {
  open: ["ask", "terms", "teams", "delete"],
  asked: ["takeBack", "terms", "teams", "delete"],
  applied: ["approve", "refuse", "delete"],
  filled: ["terms", "teams", "remove", "delete"],
};

export const LABEL: Record<Kind, Word> = {
  view: "seat.view",
  mail: "seat.mail",
  terms: "seat.terms",
  ask: "seat.ask",
  teams: "seat.teams",
  apply: "seat.apply",
  withdraw: "seat.withdraw",
  takeBack: "seat.takeBack",
  approve: "seat.approve",
  refuse: "seat.refuse",
  remove: "seat.remove",
  delete: "seat.delete",
};

// The steps offered of a seat. One that names a request or a bot waits
// for it to be told.
export function stepsOf(seat: Seat, mayKeep: boolean | undefined): Kind[] {
  const can = (kind: Kind) =>
    kind === "approve" || kind === "refuse" || kind === "takeBack"
      ? seat.request !== undefined
      : kind === "remove"
        ? seat.bot !== undefined
        : true;
  const own: Kind[] = [];
  // Any member may write to a bot at its seat.
  if (seat.state === "filled") own.push("mail");
  // Neither side's steps flash by before the answer.
  const member = mayKeep === false;
  if (member && seat.state === "open") own.push("apply");
  if (seat.state === "applied" && seat.request?.mine) own.push("withdraw");
  const kept = mayKeep ? STEPS[seat.state].filter(can) : [];
  // A bot's owner takes it out without asking (decision 13).
  if (member && seat.bot?.mine) own.push("remove");
  return ["view", ...own, ...kept];
}

function Row({
  seat,
  mayKeep,
  open,
  show,
}: {
  seat: Seat;
  mayKeep: boolean | undefined;
  open: (step: SeatStepOf) => void;
  show: (seat: Seat) => void;
}) {
  const { t } = useEnv();
  const steps = stepsOf(seat, mayKeep);
  return (
    <li className="flex min-h-16 items-center gap-3 px-4 py-2">
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-sm font-semibold">{seat.name}</span>
        <span className="text-xs wrap-anywhere text-muted-foreground">
          {standing(t, seat)}
        </span>
      </div>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("seat.more", { name: seat.name })}
            className="max-md:size-11"
          >
            <EllipsisIcon aria-hidden />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {steps.map((kind) => (
            <DropdownMenuItem
              key={kind}
              variant={kind === "delete" ? "destructive" : "default"}
              onSelect={() => open({ kind, seat })}
            >
              {t(LABEL[kind])}
            </DropdownMenuItem>
          ))}
          {mayKeep && seat.state !== "applied" && (
            <DropdownMenuItem onSelect={() => show(seat)}>
              {t(seat.shown ? "seat.hide" : "seat.show")}
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    </li>
  );
}

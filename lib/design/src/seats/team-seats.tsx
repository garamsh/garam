import { EllipsisIcon } from "lucide-react";
import { type ReactNode, useCallback, useEffect, useState } from "react";

import type { TeamSeat, TeamsEnv } from "../teams/env";
import { TeamSeatRow } from "../teams/seat-row";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { type SeatsEnv, SeatsProvider } from "./env";
import type { Seat, SeatsPort } from "./port";
import { LABEL, notesOf, stateOf, stepsOf } from "./stands";
import { SeatStep, type SeatStepOf, TeamsFailed } from "./steps";

// The organization's seats on the Teams screen: `seats` is what
// `TeamsEnv.seats` holds, the seats no bot is in; `list` is every seat,
// which the app draws with its list of bots where there is one; `more`
// is the menu that adds one, which the app draws in that list's title
// row; `dialog` is the window of the step pressed in either, which the
// app draws beside them. `write`
// names a seat to open a message to once it is listed. A read that fails
// says so, and keeps what was last read. `env`, `port` and `org` stay
// the same across draws.
export function useTeamSeats(
  env: SeatsEnv,
  port: SeatsPort,
  org: string,
  write?: string,
): {
  seats: NonNullable<TeamsEnv["seats"]>;
  list: ReactNode;
  more: ReactNode;
  dialog: ReactNode;
  // Reads the seats again, after a step taken elsewhere.
  reread: () => void;
} {
  const [seats, setSeats] = useState<Seat[]>();
  // Unknown until answered, so neither side's action flashes by.
  const [mayKeep, setMayKeep] = useState<boolean>();
  const [short, setShort] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const [step, setStep] = useState<SeatStepOf>();
  const [written, setWritten] = useState<string>();
  const to = seats?.find(
    (seat) => seat.id === write && seat.state === "filled",
  );
  // Once the address names no seat, the same one may be named again.
  if (write === undefined && written !== undefined) setWritten(undefined);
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
        (error: unknown) => setFailure(env.why(error)),
      ),
    [env, port, org],
  );
  useEffect(() => {
    void read();
    // A question that fails is no refusal: the steps are offered, and
    // the platform refuses what may not be done.
    port.mayKeep(org).then(setMayKeep, () => setMayKeep(true));
  }, [port, org, read]);

  const row = (seat: Seat): TeamSeat => {
    const actions = stepsOf(seat, mayKeep).map((kind) => ({
      label: env.t(LABEL[kind]),
      destructive: kind === "delete",
      run: () => setStep({ kind, seat }),
    }));
    if (mayKeep && seat.state !== "applied")
      actions.push({
        label: env.t(seat.shown ? "seat.hide" : "seat.show"),
        destructive: false,
        run: () =>
          void port
            .setShown(org, seat.id, !seat.shown)
            .then(read, (error: unknown) => setFailure(env.why(error))),
      });
    return {
      id: seat.id,
      name: seat.name,
      job: seat.job,
      state: stateOf(env.t, seat),
      notes: notesOf(env.t, seat),
      more: env.t("seat.more", { name: seat.name }),
      actions,
      primary:
        mayKeep && seat.state === "applied" && seat.request
          ? {
              label: env.t("seat.approve"),
              run: () => setStep({ kind: "approve", seat }),
            }
          : undefined,
    };
  };
  // What waits for who keeps the seats comes first.
  const ordered = [...(seats ?? [])];
  if (mayKeep)
    ordered.sort(
      (a, b) => Number(b.state === "applied") - Number(a.state === "applied"),
    );
  const vacant = ordered.filter((seat) => seat.state !== "filled");
  const failed =
    failure === undefined
      ? undefined
      : env.t("seat.failed", { reason: failure });
  // A member applies where a keeper adds. An application names no team.
  const add =
    mayKeep === undefined
      ? undefined
      : {
          label: env.t(mayKeep ? "seat.add" : "seat.apply.seat"),
          run: (team?: { grn: string }) =>
            setStep(
              mayKeep
                ? { kind: "create", team: team?.grn }
                : { kind: "applyNew" },
            ),
        };

  // An organization with no seat has no list of them, and none shows
  // while they are unread.
  const list = (ordered.length > 0 || failed) && (
    <section aria-label={env.t("seat.title")} className="flex flex-col gap-2">
      <h2 className="text-sm font-semibold">
        {env.t("seat.title")}
        {seats && ` ${seats.length}`}
      </h2>
      {failed && (
        <p role="alert" className="text-xs text-danger">
          {failed}
        </p>
      )}
      <ul>
        {ordered.map((seat) => (
          <TeamSeatRow key={seat.id} seat={row(seat)} />
        ))}
      </ul>
    </section>
  );
  const more = add && (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon-lg"
          className="max-md:size-11"
          aria-label={env.t("seat.more", { name: env.t("seat.title") })}
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        <DropdownMenuItem onSelect={() => add.run()}>
          {add.label}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
  const dialog = (step || short !== undefined) && (
    <SeatsProvider env={env}>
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
    </SeatsProvider>
  );
  return {
    seats: {
      failure: failed,
      vacant: (count) => env.t("seat.vacant", { count: String(count) }),
      of: (team) =>
        vacant.filter((seat) => seat.teams.includes(team.grn)).map(row),
      loose: vacant.filter((seat) => seat.teams.length === 0).map(row),
      add,
    },
    list,
    more,
    dialog,
    reread: () => void read(),
  };
}

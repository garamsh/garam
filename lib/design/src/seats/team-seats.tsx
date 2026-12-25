import { useCallback, useEffect, useMemo, useState } from "react";

import type { TeamsEnv } from "../teams/env";
import { type SeatsEnv, SeatsProvider } from "./env";
import type { Seat, SeatsPort } from "./port";
import { LABEL, standing, stepsOf } from "./screen";
import { SeatStep, type SeatStepOf } from "./steps";

// The seats no bot is in, for the Teams screen: what `TeamsEnv.seats`
// the screen. A read that fails says so, and keeps what was last read.
// `env`, `port` and `org` stay the same across draws.
// the screen. A read that fails says so, and keeps what was last read. `env`, `port` and `org` stay the same across draws.
export function useTeamSeats(env: SeatsEnv, port: SeatsPort, org: string) {
  const [seats, setSeats] = useState<Seat[]>([]);
  const [mayKeep, setMayKeep] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [step, setStep] = useState<SeatStepOf>();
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
    port.mayKeep(org).then(setMayKeep, () => setMayKeep(false));
  }, [port, org, read]);
  const teams = useMemo<NonNullable<TeamsEnv["seats"]>>(
    () => ({
      failure:
        failure === undefined
          ? undefined
          : env.t("seat.failed", { reason: failure }),
      of: (team) =>
        seats
          .filter(
            (seat) => seat.state !== "filled" && seat.teams.includes(team.grn),
          )
          .map((seat) => ({
            id: seat.id,
            name: seat.name,
            says: standing(env.t, seat),
            actions: stepsOf(seat, mayKeep).map((kind) => ({
              label: env.t(LABEL[kind]),
              destructive: kind === "delete",
              run: () => setStep({ kind, seat }),
            })),
          })),
      add: mayKeep
        ? {
            label: env.t("seat.add"),
            run: (team) => setStep({ kind: "create", team: team.grn }),
          }
        : undefined,
    }),
    [env, seats, mayKeep, failure],
  );
  const dialog = step && (
    <SeatsProvider env={env}>
      <SeatStep
        port={port}
        org={org}
        step={step}
        close={() => {
          setStep((now) => (now === step ? undefined : now));
          void read();
        }}
      />
    </SeatsProvider>
  );
  return { seats: teams, dialog };
}

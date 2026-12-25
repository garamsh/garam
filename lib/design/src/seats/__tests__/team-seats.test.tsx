import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { Team } from "../../teams/port";
import type { SeatsEnv } from "../env";
import type { Seat, SeatsPort } from "../port";
import { useTeamSeats } from "../team-seats";

const env: SeatsEnv = {
  t: (word) => word,
  why: (error) => (error as Error).message,
};

const seat = (id: string, state: Seat["state"], team: string): Seat => ({
  id,
  state,
  version: 1,
  name: id,
  job: "",
  shown: true,
  teams: [team],
  teamsApart: [],
  leftOut: 0,
});

const team = { grn: "g1" } as Team;

const port = (mayKeep: boolean) =>
  ({
    seats: () =>
      Promise.resolve([
        seat("open", "open", "g1"),
        seat("filled", "filled", "g1"),
        seat("other", "open", "g2"),
      ]),
    mayKeep: () => Promise.resolve(mayKeep),
  }) as unknown as SeatsPort;

describe("useTeamSeats", () => {
  it("lists a team's seats that no bot is in, and offers one more to who may", async () => {
    const given = port(true);
    const { result } = renderHook(() => useTeamSeats(env, given, "acme"));
    await waitFor(() => expect(result.current.seats.add).toBeDefined());
    const listed = result.current.seats.of(team);
    expect(listed.map((one) => one.id)).toEqual(["open"]);
    expect(listed[0].actions.map((one) => one.label)).toEqual([
      "seat.view",
      "seat.ask",
      "seat.terms",
      "seat.teams",
      "seat.delete",
      "seat.hide",
    ]);
  });

  it("offers reading and applying to who may not", async () => {
    const given = port(false);
    const { result } = renderHook(() => useTeamSeats(env, given, "acme"));
    await waitFor(() => expect(result.current.seats.of(team)).toHaveLength(1));
    await waitFor(() =>
      expect(result.current.seats.add?.label).toBe("seat.apply.seat"),
    );
    expect(result.current.seats.of(team)[0].actions).toHaveLength(2);
  });

  it("takes a question that failed for no refusal", async () => {
    const given = {
      ...port(true),
      mayKeep: () => Promise.reject(new Error("no")),
    };
    const { result } = renderHook(() => useTeamSeats(env, given, "acme"));
    await waitFor(() =>
      expect(result.current.seats.add?.label).toBe("seat.add"),
    );
  });

  it("keeps apart the seats no team holds", async () => {
    const given = {
      ...port(true),
      seats: () =>
        Promise.resolve([
          { ...seat("loose", "open", "g1"), teams: [] },
          seat("open", "open", "g1"),
        ]),
    };
    const { result } = renderHook(() => useTeamSeats(env, given, "acme"));

    await waitFor(() =>
      expect(result.current.seats.loose.map((one) => one.id)).toEqual([
        "loose",
      ]),
    );
    expect(result.current.seats.of(team).map((one) => one.id)).toEqual([
      "open",
    ]);
  });

  it("says that the seats could not be read", async () => {
    const given = {
      seats: () => Promise.reject(new Error("no")),
      mayKeep: () => Promise.resolve(true),
    } as unknown as SeatsPort;
    const { result } = renderHook(() => useTeamSeats(env, given, "acme"));
    await waitFor(() =>
      expect(result.current.seats.failure).toBe("seat.failed"),
    );
  });
});

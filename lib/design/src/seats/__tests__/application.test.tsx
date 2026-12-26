import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { SeatApplication } from "../application";
import type { SeatsEnv } from "../env";
import type { Seat, SeatsPort } from "../port";

const env: SeatsEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  why: (error) => (error as Error).message,
};

const seat: Seat = {
  id: "s1",
  state: "applied",
  version: 3,
  name: "Support",
  job: "",
  shown: true,
  teams: [],
  teamsApart: [],
  leftOut: 0,
  request: { id: "r1", member: "Sam", version: 2 },
};

function show(refuse = vi.fn(() => Promise.resolve())) {
  const port = {
    terms: () =>
      Promise.resolve({ name: "Support", job: "", instructions: "Be kind." }),
    rights: () => Promise.resolve([]),
    approve: vi.fn(() => Promise.resolve()),
    refuse,
  };
  const done = vi.fn();
  const drawn = (one: Seat) => (
    <SeatApplication
      env={env}
      port={port as unknown as SeatsPort}
      org="acme"
      organization="Acme"
      seat={one}
      done={done}
    />
  );
  const view = render(drawn(seat));
  return { port, done, read: (one: Seat) => view.rerender(drawn(one)) };
}

describe("a member's application in the Inbox", () => {
  it("shows what was applied for and is refused there", async () => {
    const { port, done } = show();

    expect(await screen.findByText("Be kind.")).toBeInTheDocument();
    expect(
      screen.getByText("seat.applied.subject Sam Support"),
    ).toBeInTheDocument();
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "seat.decline" }));

    expect(port.refuse).toHaveBeenCalledWith("acme", "r1", 2);
    expect(done).toHaveBeenCalled();
  });

  it("is approved through the window of what the bot is given", async () => {
    const { port, done } = show();
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "seat.approve" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "seat.approve" }),
    );

    expect(port.approve).toHaveBeenCalledWith("acme", "r1", 2, []);
    expect(done).toHaveBeenCalled();
  });

  it("approves the version the window was opened on", async () => {
    const { port, read } = show();
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "seat.approve" }));
    const dialog = await screen.findByRole("dialog");
    read({ ...seat, version: 4, request: { ...seat.request!, version: 4 } });
    await user.click(
      within(dialog).getByRole("button", { name: "seat.approve" }),
    );

    expect(port.approve).toHaveBeenCalledWith("acme", "r1", 2, []);
  });

  it("keeps the reason a refusal was not taken", async () => {
    show(vi.fn(() => Promise.reject(new Error("changed"))));

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "seat.decline" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("changed");
  });
});

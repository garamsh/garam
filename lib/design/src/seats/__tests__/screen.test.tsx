import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { type SeatsEnv, SeatsProvider } from "../env";
import type { Seat, SeatsPort } from "../port";
import { SeatsScreen } from "../screen";

const env: SeatsEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  why: (error) => (error as Error).message,
};

const SEAT: Seat = {
  id: "s1",
  state: "open",
  version: 3,
  name: "Support",
  job: "Answers",
  shown: true,
  teams: [],
  teamsApart: [],
  leftOut: 0,
};

function port(seats: Seat[], mayKeep = true): SeatsPort {
  const done = () => Promise.resolve();
  return {
    seats: () => Promise.resolve(seats),
    terms: () =>
      Promise.resolve({ name: "Support", job: "", instructions: "Be kind." }),
    rights: () => Promise.resolve([]),
    members: () => Promise.resolve([{ id: "u1", name: "Sam" }]),
    teams: () => Promise.resolve([]),
    mayKeep: () => Promise.resolve(mayKeep),
    create: done,
    changeTerms: vi.fn(done),
    setShown: vi.fn(done),
    ask: vi.fn(done),
    takeBack: vi.fn(done),
    approve: vi.fn(done),
    refuse: vi.fn(done),
    removeBot: vi.fn(done),
    mail: vi.fn(done),
    deleteSeat: vi.fn(done),
  };
}

const show = (given: SeatsPort) =>
  render(
    <SeatsProvider env={env}>
      <SeatsScreen port={given} org="acme" />
    </SeatsProvider>,
  );

const more = () => screen.findByRole("button", { name: "seat.more Support" });

const items = () =>
  screen.getAllByRole("menuitem").map((one) => one.textContent);

describe("the seats", () => {
  it("offers who may not keep them nothing but reading one", async () => {
    show(port([SEAT], false));

    await userEvent.setup().click(await more());

    expect(items()).toEqual(["seat.view"]);
    expect(
      screen.queryByRole("button", { name: "seat.add" }),
    ).not.toBeInTheDocument();
  });

  it("asks a member for an empty seat at the version read", async () => {
    const given = port([SEAT]);
    show(given);
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.ask" }));
    await screen.findByRole("option", { name: "Sam" });
    await user.selectOptions(screen.getByRole("combobox"), "u1");
    await user.click(screen.getByRole("button", { name: "seat.ask" }));

    expect(given.ask).toHaveBeenCalledWith("acme", "s1", "u1", 3, []);
  });

  it("approves an application after showing what was applied for", async () => {
    const given = port([
      {
        ...SEAT,
        state: "applied",
        request: { id: "r1", member: "Sam", version: 2 },
      },
    ]);
    show(given);
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.approve" }));
    expect(await screen.findByText("Be kind.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "seat.approve" }));

    expect(given.approve).toHaveBeenCalledWith("acme", "r1", 2, []);
  });

  it("names the bot as it deletes a filled seat", async () => {
    const given = port([
      {
        ...SEAT,
        state: "filled",
        bot: { grn: "b1", name: "Jin", owner: "Sam", acceptedVersion: 3 },
        waiting: { tasks: 2, messages: 0 },
      },
    ]);
    show(given);
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.delete" }));
    expect(screen.getByText("seat.waiting.back 2")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "seat.delete" }));

    expect(given.deleteSeat).toHaveBeenCalledWith("acme", "s1", 3, "b1");
  });
});

describe("a filled seat", () => {
  it("is written to, by one who may not keep seats too", async () => {
    const filled: Seat = {
      ...SEAT,
      state: "filled",
      bot: { grn: "b1", name: "Helper", owner: "Sam", acceptedVersion: 3 },
    };
    const given = port([filled], false);
    show(given);
    const user = userEvent.setup();
    await user.click(await more());
    expect(items()).toEqual(["seat.view", "seat.mail"]);
    await user.click(screen.getByRole("menuitem", { name: "seat.mail" }));
    await user.type(screen.getByRole("textbox"), "  Hello  ");
    await user.click(screen.getByRole("button", { name: "seat.mail.send" }));
    expect(given.mail).toHaveBeenCalledWith("acme", "s1", "Hello");
  });
});

import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { SeatsEnv } from "../env";
import type { Seat, SeatsPort } from "../port";
import { useTeamSeats } from "../team-seats";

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
    create: vi.fn(() => Promise.resolve({ teamsFailed: false })),
    setTeams: vi.fn(done),
    apply: vi.fn(done),
    withdraw: vi.fn(done),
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

// Every seat as the app draws it, with the window of a step.
function Listed({ port, write }: { port: SeatsPort; write?: string }) {
  const { list, more: menu, dialog } = useTeamSeats(env, port, "acme", write);
  return (
    <>
      {menu}
      {list}
      {dialog}
    </>
  );
}

// A port whose answers are replaced is one object across draws.
const show = (given: SeatsPort) => render(<Listed port={given} />);

const more = () => screen.findByRole("button", { name: "seat.more Support" });

// The list's own ⋯, which adds a seat or applies for one.
const listMenu = () =>
  screen.findByRole("button", { name: "seat.more seat.title" });

const add = async (
  user: ReturnType<typeof userEvent.setup>,
  name = "seat.add",
) => {
  await user.click(await listMenu());
  await user.click(await screen.findByRole("menuitem", { name }));
};

const items = () =>
  screen.getAllByRole("menuitem").map((one) => one.textContent);

describe("the seats", () => {
  it("draws no list where there is no seat, and still adds one", async () => {
    show(port([]));

    await listMenu();
    expect(screen.queryByRole("region", { name: "seat.title" })).toBeNull();
    expect(screen.queryByRole("list")).toBeNull();
  });

  it("says each seat's job under its name and where it stands apart", async () => {
    show(port([SEAT]));

    const row = await screen.findByRole("listitem");
    expect(row).toHaveTextContent("Support");
    expect(within(row).getByText("Answers")).toBeInTheDocument();
    expect(within(row).getByText("seat.state.open")).toBeInTheDocument();
  });

  it("puts an application first for who keeps them, with approving on it", async () => {
    const given = port([
      SEAT,
      {
        ...SEAT,
        id: "s2",
        name: "Desk",
        state: "applied",
        request: { id: "r1", member: "Sam", version: 2 },
      },
    ]);
    show(given);
    await listMenu();

    const rows = screen.getAllByRole("listitem");
    expect(rows[0]).toHaveTextContent("Desk");
    await userEvent
      .setup()
      .click(within(rows[0]).getByRole("button", { name: "seat.approve" }));
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).queryByRole("button", { name: "seat.cancel" }),
    ).not.toBeInTheDocument();
    await userEvent
      .setup()
      .click(within(dialog).getByRole("button", { name: "seat.decline" }));

    expect(given.refuse).toHaveBeenCalledWith("acme", "r1", 2);
  });

  it("approves an older app's application with one line and no rights", async () => {
    const rights = vi.fn(async () => []);
    const given = {
      ...port([
        {
          ...SEAT,
          state: "applied",
          request: { id: "r1", member: "Sam", version: 2 },
        },
      ]),
      olderApp: vi.fn(async () => true),
      rights,
    };
    show(given);
    const user = userEvent.setup();

    await user.click(
      await screen.findByRole("button", { name: "seat.approve" }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText("seat.approve.older"),
    ).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: "seat.approve" }),
    );

    expect(rights).not.toHaveBeenCalled();
    expect(given.approve).toHaveBeenCalledWith("acme", "r1", 2, []);
  });

  it("says nothing of open tasks where none wait for a seat deleted", async () => {
    show(port([{ ...SEAT, waiting: { tasks: 0, messages: 2 } }]));
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.delete" }));
    const dialog = await screen.findByRole("dialog");

    expect(
      within(dialog).getByText("seat.waiting.messages 2"),
    ).toBeInTheDocument();
    expect(
      within(dialog).queryByText(/seat.waiting.back/),
    ).not.toBeInTheDocument();
  });

  it("offers who may not keep them reading and applying", async () => {
    show(port([SEAT], false));

    await userEvent.setup().click(await more());

    expect(items()).toEqual(["seat.view", "seat.apply"]);
    await userEvent.setup().keyboard("{Escape}");
    await userEvent.setup().click(await listMenu());
    expect(items()).toEqual(["seat.apply.seat"]);
  });

  it("takes a question that failed for no refusal", async () => {
    show({ ...port([SEAT]), mayKeep: () => Promise.reject(new Error("no")) });

    await userEvent.setup().click(await listMenu());
    expect(items()).toEqual(["seat.add"]);
    await userEvent.setup().keyboard("{Escape}");
    await userEvent.setup().click(await more());
    expect(items()).toContain("seat.ask");
    expect(items()).not.toContain("seat.apply");
  });

  it("offers neither side's steps before the answer", async () => {
    show({ ...port([SEAT]), mayKeep: () => new Promise(() => {}) });

    await userEvent.setup().click(await more());

    expect(items()).toEqual(["seat.view"]);
  });

  it("asks a member for an empty seat at the version read", async () => {
    const given = port([SEAT]);
    show(given);
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.ask" }));
    await user.click(screen.getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: "Sam" }));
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

describe("a member's application", () => {
  it("applies for an empty seat at the version read", async () => {
    const given = port([SEAT], false);
    show(given);
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.apply" }));
    expect(await screen.findByText("Be kind.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "seat.apply" }));

    expect(given.apply).toHaveBeenCalledWith("acme", {
      seat: "s1",
      version: 3,
    });
  });

  it("applies for a new seat with the terms written", async () => {
    const given = port([], false);
    show(given);
    const user = userEvent.setup();

    await add(user, "seat.apply.seat");
    await user.type(
      screen.getByRole("textbox", { name: "seat.draft.name" }),
      "Desk",
    );
    await user.type(
      screen.getByRole("textbox", { name: "seat.draft.instructions" }),
      "Help.",
    );
    await user.click(screen.getByRole("button", { name: "seat.apply" }));

    expect(given.apply).toHaveBeenCalledWith("acme", {
      terms: { name: "Desk", job: "", instructions: "Help." },
    });
  });

  it("takes back the caller's own application alone", async () => {
    const applied: Seat = {
      ...SEAT,
      state: "applied",
      request: { id: "r1", member: "Sam", version: 2, mine: true },
    };
    const given = port([applied], false);
    show(given);
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.withdraw" }));
    await user.click(screen.getByRole("button", { name: "seat.withdraw" }));

    expect(given.withdraw).toHaveBeenCalledWith("acme", "r1", 2);
  });
});

describe("a seat's teams and its bot's owner", () => {
  it("changes the teams of a seat", async () => {
    const given = {
      ...port([{ ...SEAT, teams: ["g1"] }]),
      teams: () =>
        Promise.resolve([
          { id: "g1", name: "Sales" },
          { id: "g2", name: "Care" },
        ]),
    };
    show(given);
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.teams" }));
    await user.click(await screen.findByRole("checkbox", { name: "Care" }));
    await user.click(screen.getByRole("button", { name: "seat.teams" }));

    expect(given.setTeams).toHaveBeenCalledWith("acme", "s1", ["g1", "g2"]);
  });

  it("says a new seat's team rights were not all added", async () => {
    const given = {
      ...port([]),
      create: () => Promise.resolve({ teamsFailed: true }),
    };
    show(given);
    const user = userEvent.setup();

    await add(user);
    await user.type(
      await screen.findByRole("textbox", { name: "seat.draft.name" }),
      "Desk",
    );
    await user.type(
      screen.getByRole("textbox", { name: "seat.draft.instructions" }),
      "Help.",
    );
    await user.click(screen.getByRole("button", { name: "seat.add" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "seat.teams.failed Desk",
    );
  });

  it("lets a bot's owner take it out, and says it leaves a deletion", async () => {
    const filled: Seat = {
      ...SEAT,
      state: "filled",
      bot: {
        grn: "b1",
        name: "Jin",
        owner: "Sam",
        acceptedVersion: 3,
        mine: true,
      },
    };
    const user = userEvent.setup();
    const own = show(port([filled], false));
    await user.click(await more());
    expect(items()).toEqual(["seat.view", "seat.mail", "seat.remove"]);
    own.unmount();

    show(port([filled]));
    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.delete" }));
    expect(screen.getByText("seat.delete.bot Jin 이(가)")).toBeInTheDocument();
  });
});

describe("closing a window", () => {
  it("reads the list again, though nothing was done", async () => {
    const seats = vi.fn(() => Promise.resolve([SEAT]));
    show({ ...port([SEAT]), seats });
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.delete" }));
    await user.click(screen.getByRole("button", { name: "seat.cancel" }));

    expect(seats).toHaveBeenCalledTimes(2);
  });

  it("reads once more when a step closed on the way answers", async () => {
    const seats = vi.fn(() => Promise.resolve([SEAT]));
    let answer = () => {};
    show({
      ...port([SEAT]),
      seats,
      deleteSeat: () =>
        new Promise<void>((_, reject) => {
          answer = () => reject(new Error("changed"));
        }),
    });
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.delete" }));
    await user.click(screen.getByRole("button", { name: "seat.delete" }));
    await user.click(screen.getByRole("button", { name: "seat.cancel" }));
    expect(seats).toHaveBeenCalledTimes(2);
    answer();

    await vi.waitFor(() => expect(seats).toHaveBeenCalledTimes(3));
  });
});

describe("a message asked for from elsewhere", () => {
  it("opens once to the seat named, and stays closed when closed", async () => {
    const filled: Seat = {
      ...SEAT,
      state: "filled",
      bot: { grn: "b1", name: "Helper", owner: "Sam", acceptedVersion: 3 },
    };
    const given = port([filled]);
    render(<Listed port={given} write="s1" />);
    const user = userEvent.setup();

    expect(
      await screen.findByRole("dialog", { name: "seat.mail.title Helper" }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "seat.cancel" }));

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("opens again where the seat is named anew", async () => {
    const filled: Seat = {
      ...SEAT,
      state: "filled",
      bot: { grn: "b1", name: "Helper", owner: "Sam", acceptedVersion: 3 },
    };
    const given = port([filled]);
    const { rerender } = render(<Listed port={given} write="s1" />);
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: "seat.cancel" }),
    );

    rerender(<Listed port={given} />);
    rerender(<Listed port={given} write="s1" />);

    expect(
      await screen.findByRole("dialog", { name: "seat.mail.title Helper" }),
    ).toBeInTheDocument();
  });
});

describe("a seat made short of its teams' rights", () => {
  it("is told and listed though the window was closed on the way", async () => {
    let answer = () => {};
    const seats = vi.fn(() => Promise.resolve([SEAT]));
    show({
      ...port([SEAT]),
      seats,
      create: () =>
        new Promise((resolve) => {
          answer = () => resolve({ teamsFailed: true });
        }),
    });
    const user = userEvent.setup();

    await add(user);
    await user.type(
      await screen.findByRole("textbox", { name: "seat.draft.name" }),
      "Desk",
    );
    await user.type(
      screen.getByRole("textbox", { name: "seat.draft.instructions" }),
      "Help.",
    );
    await user.click(screen.getByRole("button", { name: "seat.add" }));
    await user.click(screen.getByRole("button", { name: "seat.cancel" }));
    answer();

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "seat.teams.failed Desk",
    );
    await vi.waitFor(() => expect(seats).toHaveBeenCalledTimes(3));
  });

  it("says of a filled seat that the bot's teams stay", async () => {
    show(
      port([
        {
          ...SEAT,
          state: "filled",
          bot: { grn: "b1", name: "Jin", owner: "Sam", acceptedVersion: 3 },
        },
      ]),
    );
    const user = userEvent.setup();

    await user.click(await more());
    await user.click(screen.getByRole("menuitem", { name: "seat.teams" }));

    expect(screen.getByText("seat.teams.botStays")).toBeInTheDocument();
  });
});

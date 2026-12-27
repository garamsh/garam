import type { Seat } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/organization";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { Core } from "../core/place";
import { seatsPort } from "./seatsPort";
import { stubCore } from "../testing/stubCore";
import { Teams, useSeatList } from "./Teams";

afterEach(cleanup);

const answering =
  (decision: "allow" | "deny"): Core["checkPermissions"] =>
  async (_org, checks) =>
    checks.map((check) => ({ ...check, decision }));

const seat = (over: Record<string, unknown> = {}) =>
  ({
    id: "s1",
    state: "open",
    version: 3,
    name: "Reception",
    job: "Answers callers",
    shown: false,
    teams: ["team/dev"],
    teamsApart: [],
    leftOut: 0,
    ...over,
  }) as unknown as Seat;

// The list of the organization's bots, as the Teams screen shows it,
// with its seats above.
function Bots() {
  const { list, more } = useSeatList();
  return (
    <>
      {more}
      {list}
    </>
  );
}

const manage = (core: Core) =>
  render(
    <Teams
      core={core}
      org="o1"
      part="bots"
      show={() => {}}
      showMember={() => {}}
    >
      <Bots />
    </Teams>,
  );

// Opens the window that adds a seat, from the list's own menu.
async function add() {
  const more = await screen.findByRole("button", { name: "More for Seats" });
  fireEvent.pointerDown(more, { button: 0, pointerType: "mouse" });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Add seat" }));
}

// Picks a step from the menu of the one seat listed.
async function step(name: string) {
  const more = await screen.findByRole("button", {
    name: "More for Reception",
  });
  fireEvent.pointerDown(more, { button: 0, pointerType: "mouse" });
  fireEvent.click(await screen.findByRole("menuitem", { name }));
  return await screen.findByRole("dialog");
}

test("who manages the organization adds a seat", async () => {
  const createSeat = vi.fn(async () => ({ teamsFailed: false }));
  manage(stubCore({ createSeat, checkPermissions: answering("allow") }));

  await add();
  const form = await screen.findByRole("dialog");
  fireEvent.change(within(form).getByLabelText("Name"), {
    target: { value: "Reception" },
  });
  fireEvent.change(within(form).getByLabelText("Instructions"), {
    target: { value: "Answer callers." },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Add seat" }));

  await waitFor(() =>
    expect(createSeat).toHaveBeenCalledWith("", "o1", {
      terms: { name: "Reception", job: "", instructions: "Answer callers." },
      about: "",
      teams: [],
    }),
  );
});

// Sends a new seat named Reception whose answer is lost.
async function addUnanswered(core: Partial<Core>, sending = () => {}) {
  const createSeat = vi.fn<Core["createSeat"]>(async () => {
    sending();
    throw Object.assign(new Error("no answer"), {
      cause: { code: "organization.unanswered" },
    });
  });
  manage(
    stubCore({ createSeat, checkPermissions: answering("allow"), ...core }),
  );
  await add();
  const form = await screen.findByRole("dialog");
  fireEvent.change(within(form).getByLabelText("Name"), {
    target: { value: "Reception" },
  });
  fireEvent.change(within(form).getByLabelText("Instructions"), {
    target: { value: "Answer callers." },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Add seat" }));
  return { form, createSeat };
}

test("an unanswered making whose seat is listed closes the window", async () => {
  let made = false;
  await addUnanswered(
    { orgSeats: async () => (made ? [seat()] : []) },
    () => (made = true),
  );

  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("an unanswered making that is not listed keeps what was written to send again", async () => {
  // A seat of that name from before is not the one that was sent.
  const { form, createSeat } = await addUnanswered({
    orgSeats: async () => [seat()],
  });

  expect((await within(form).findByRole("alert")).textContent).toContain(
    "may have been done",
  );
  expect(within(form).getByLabelText("Name")).toHaveProperty(
    "value",
    "Reception",
  );
  fireEvent.click(within(form).getByRole("button", { name: "Add seat" }));
  await waitFor(() => expect(createSeat).toHaveBeenCalledTimes(2));
});

test("an unanswered making is not sent again until the list is read", async () => {
  let listed: "none" | "unread" | "made" = "none";
  const { form, createSeat } = await addUnanswered(
    {
      orgSeats: async () => {
        if (listed === "unread") throw new Error("offline");
        return listed === "made" ? [seat()] : [];
      },
    },
    () => (listed = "unread"),
  );

  const check = await within(form).findByRole("button", {
    name: "Check again",
  });
  expect(within(form).queryByRole("button", { name: "Add seat" })).toBeNull();
  listed = "made";
  fireEvent.click(check);
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(createSeat).toHaveBeenCalledTimes(1);
});

test("writes to the bot in a seat, which has no chat", async () => {
  const mailSeat = vi.fn(async () => {});
  manage(
    stubCore({
      orgSeats: async () => [
        seat({
          state: "filled",
          bot: { grn: "bot/kai", name: "Kai", owner: "Bo", acceptedVersion: 3 },
        }),
      ],
      mailSeat,
      checkPermissions: answering("allow"),
    }),
  );

  const form = await step("Write a message");
  fireEvent.change(within(form).getByLabelText("Message"), {
    target: { value: "Close at six." },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Send" }));

  await waitFor(() =>
    expect(mailSeat).toHaveBeenCalledWith("", "o1", "s1", "Close at six."),
  );
});

test("a member applies for an empty seat from its team", async () => {
  const applyForSeat = vi.fn(async () => {});
  const teams = vi.fn(async () => [
    {
      id: "dev",
      grn: "team/dev",
      name: "dev",
      parent: "",
      about: "",
      contact: "",
    },
  ]);
  render(
    <Teams
      core={stubCore({
        teams,
        orgSeats: async () => [seat()],
        checkPermissions: answering("deny"),
        applyForSeat,
      })}
      org="o1"
      part="teams"
      at={{ team: "dev", go: () => {} }}
      show={() => {}}
      showMember={() => {}}
    >
      {null}
    </Teams>,
  );

  fireEvent.pointerDown(
    await screen.findByRole("button", { name: /Reception/ }),
    { button: 0, pointerType: "mouse" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: "Apply" }));
  const form = await screen.findByRole("dialog");
  fireEvent.click(within(form).getByRole("button", { name: "Apply" }));

  await waitFor(() =>
    expect(applyForSeat).toHaveBeenCalledWith("o1", {
      seat: "s1",
      version: 3,
      name: "",
      job: "",
      instructions: "",
    }),
  );
  // Reading the seats, before and after the step, reads the screen once.
  expect(teams).toHaveBeenCalledTimes(1);
});

test("answers the screens in their own shapes", async () => {
  const applyForSeat = vi.fn(async () => {});
  const deleteSeat = vi.fn(async () => {});
  const port = seatsPort(
    stubCore({
      members: async () => [
        {
          id: "grn:iam/user/mina",
          name: "",
          role: "member",
          since: "",
          you: false,
        },
      ],
      checkPermissions: answering("deny"),
      applyForSeat,
      deleteSeat,
    }),
  );

  expect(await port.members("o1")).toEqual([
    { id: "grn:iam/user/mina", name: "mina" },
  ]);
  expect(await port.mayKeep("o1")).toBe(false);
  // The control: what is not refused may be done.
  expect(
    await seatsPort(stubCore({ checkPermissions: answering("allow") })).mayKeep(
      "o1",
    ),
  ).toBe(true);

  await port.apply("o1", {
    terms: { name: "Night desk", job: "", instructions: "Watch." },
  });
  expect(applyForSeat).toHaveBeenCalledWith("o1", {
    seat: "",
    version: 0,
    name: "Night desk",
    job: "",
    instructions: "Watch.",
  });
  await port.deleteSeat("o1", "s1", 3);
  expect(deleteSeat).toHaveBeenCalledWith("", "o1", "s1", 3, "");
});

// An app from before the seats learns of an approval from its
// registration alone, so approving its application approves that.
test("an application of an older app is approved by its registration while the organization answers that", async () => {
  const approveBot = vi.fn<Core["approveBot"]>();
  const approveSeatApplication = vi.fn<Core["approveSeatApplication"]>(
    async () => {},
  );
  const waiting = {
    id: "grn:o1/iam/seat/n1",
    request: { id: "r1" },
  } as unknown as Seat;
  const older = (state: string, soulVersion: number) =>
    seatsPort(
      stubCore({
        orgSeats: async () => [waiting],
        orgRegistration: async () =>
          ({ state, soulVersion }) as Awaited<
            ReturnType<Core["orgRegistration"]>
          >,
        approveBot,
        approveSeatApplication,
      }),
    );

  await older("requested", 2).approve("o1", "r1", 2, []);
  expect(approveBot).toHaveBeenCalledWith("o1", "reg-n1", 2);
  expect(approveSeatApplication).not.toHaveBeenCalled();

  // The seat answers for one with no registration that waits, one whose
  // terms it changed, and one that was given rights.
  await older("ended", 2).approve("o1", "r1", 2, []);
  await older("requested", 1).approve("o1", "r1", 2, []);
  await older("requested", 2).approve("o1", "r1", 2, ["x"]);
  expect(approveBot).toHaveBeenCalledTimes(1);
  expect(approveSeatApplication).toHaveBeenCalledTimes(3);
});

// Only an application that may be an older app's is held back by what
// cannot be read.
test("an application with no registration is a newer app's, and one whose registration cannot be read is not approved", async () => {
  const approveSeatApplication = vi.fn<Core["approveSeatApplication"]>(
    async () => {},
  );
  const waiting = {
    id: "n1",
    request: { id: "r1", version: 2 },
  } as unknown as Seat;
  const failing = (code: string) =>
    seatsPort(
      stubCore({
        orgSeats: async () => [waiting],
        orgRegistration: async () => {
          throw Object.assign(new Error(code), { cause: { code } });
        },
        approveSeatApplication,
      }),
    );
  const newer = failing("organization.registration_none");

  expect(await newer.olderApp!("o1", waiting as never)).toBe(false);
  await newer.approve("o1", "r1", 2, []);
  expect(approveSeatApplication).toHaveBeenCalledTimes(1);

  const unread = failing("server.unreachable");
  await expect(unread.olderApp!("o1", waiting as never)).rejects.toThrow();
  await expect(unread.approve("o1", "r1", 2, [])).rejects.toThrow();
  expect(approveSeatApplication).toHaveBeenCalledTimes(1);
});

test("an older app's application is approved with one line and no rights", async () => {
  const approveBot = vi.fn<Core["approveBot"]>();
  const orgSeatRights = vi.fn<Core["orgSeatRights"]>(async () => []);
  manage(
    stubCore({
      orgSeats: async () => [
        seat({
          state: "applied",
          request: { id: "r1", member: "Mina", version: 3 },
        }),
      ],
      orgSeatTerms: async () => ({
        version: 3,
        terms: { name: "Reception", job: "", instructions: "Answer." },
      }),
      orgRegistration: async () =>
        ({ state: "requested", soulVersion: 3 }) as Awaited<
          ReturnType<Core["orgRegistration"]>
        >,
      orgSeatRights,
      approveBot,
      checkPermissions: answering("allow"),
    }),
  );

  fireEvent.click(await screen.findByRole("button", { name: "Approve" }));
  const window = await screen.findByRole("dialog");
  expect(
    await within(window).findByText(
      "This application is from an older version of the app. Rights can be given after the app is updated.",
    ),
  ).toBeDefined();
  expect(within(window).getByRole("button", { name: "Decline" })).toBeDefined();
  expect(orgSeatRights).not.toHaveBeenCalled();
  fireEvent.click(within(window).getByRole("button", { name: "Approve" }));

  await waitFor(() =>
    expect(approveBot).toHaveBeenCalledWith("o1", "reg-s1", 3),
  );
});

test("instructions are changed over the version that was read, by the account shown", async () => {
  const changeSeatTerms = vi.fn<Core["changeSeatTerms"]>(async () => {});
  const port = seatsPort(
    stubCore({
      orgSeatTerms: async () => ({
        version: 4,
        terms: { name: "Night desk", job: "" },
      }),
      changeSeatTerms,
    }),
    "u1",
  );
  const next = { name: "Night desk", job: "", instructions: "Watch." };

  await port.terms("o1", "s1");
  await port.changeTerms("o1", "s1", 3, next);

  expect(changeSeatTerms).toHaveBeenCalledWith("u1", "o1", "s1", 4, next);
});

test("teams set short of a left team's rights are an error, and saved again with the same list", async () => {
  const setSeatTeams = vi
    .fn<Core["setSeatTeams"]>(async () => {})
    .mockRejectedValueOnce(
      Object.assign(new Error("rights left"), {
        cause: { code: "organization.rights_left" },
      }),
    );
  manage(
    stubCore({
      orgSeats: async () => [seat()],
      setSeatTeams,
      checkPermissions: answering("allow"),
    }),
  );

  const form = await step("Change teams");
  const save = within(form).getByRole("button", { name: "Change teams" });
  await waitFor(() => expect(save).toHaveProperty("disabled", false));
  fireEvent.click(save);
  expect((await within(form).findByRole("alert")).textContent).toContain(
    "Try again",
  );
  fireEvent.click(save);
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

  expect(setSeatTeams).toHaveBeenCalledTimes(2);
  expect(setSeatTeams.mock.calls[1]).toEqual(setSeatTeams.mock.calls[0]);
});

import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Kind } from "./hub";
import type { Joined, Overview } from "./organization";
import { initialOf, Settings } from "./Settings";
import { stubCore } from "./stubCore";
import { organizationsOf } from "./stubOrganization";

afterEach(cleanup);

const acme = { id: "o1", name: "Acme" };
const bot = (id: string, name: string) => ({
  id,
  kind: Kind.KindBot,
  name,
  role: "",
  look: "",
});

const joined = (over: Partial<Joined> = {}): Joined => ({
  ...acme,
  joinedAt: "2026-12-11T10:00:00Z",
  representative: "ada",
  chosen: false,
  registered: [],
  ...over,
});

const overviewOf = (over: Partial<Overview> = {}): Overview => ({
  current: "o1",
  joined: [joined()],
  joinable: [],
  signedIn: true,
  owner: "Sam",
  ...over,
});

function show(
  section: Parameters<typeof Settings>[0]["section"],
  over: Parameters<typeof stubCore>[0] = {},
  overview: Overview | undefined = overviewOf(),
  org: typeof acme | undefined = acme,
) {
  const changed = vi.fn();
  const shown = vi.fn();
  const core = stubCore({
    participants: async () => [
      bot("ada", "Ada"),
      bot("bo", "Bo"),
      { ...bot("sam", "Sam"), kind: Kind.KindPerson },
    ],
    ...over,
  });
  render(
    <Settings
      core={core}
      section={section}
      show={shown}
      org={org}
      overview={overview}
      changed={changed}
      account={{
        signedIn: true,
        person: { name: "Sam", orgs: [] },
        signIn: () => {},
        signOut: () => {},
        rename: async () => {},
      }}
    />,
  );
  return { core, changed, shown };
}

const navItems = (group: string) =>
  within(screen.getByRole("group", { name: group }))
    .getAllByRole("button")
    .map((button) => button.textContent);

test("lists an admin's sections of the organization", async () => {
  show("here", { organizationRole: async () => "admin" });

  await screen.findByRole("button", { name: "Groups and leads" });

  expect(navItems("Organization · Acme")).toEqual([
    "This PC here",
    "Members",
    "Groups and leads",
    "Permissions",
    "Computers",
  ]);
});

test("lists an owner's sections like an admin's", async () => {
  show("here", { organizationRole: async () => "owner" });

  await screen.findByRole("button", { name: "Groups and leads" });
});

test("lists a member's sections, with their membership", async () => {
  show("membership", { organizationRole: async () => "member" });

  expect(
    await screen.findByRole("heading", { level: 1, name: "Your membership" }),
  ).toBeDefined();
  expect(navItems("Organization · Acme")).toEqual([
    "This PC here",
    "Your membership",
  ]);
  expect(screen.getByText("Member")).toBeDefined();
});

test("takes a role the organization does not list for a member's", async () => {
  show("groups", { organizationRole: async () => "" });

  expect(
    await screen.findByRole("heading", { level: 1, name: "This PC here" }),
  ).toBeDefined();
  expect(navItems("Organization · Acme")).toEqual([
    "This PC here",
    "Your membership",
  ]);
});

test("takes a role the core could not read for a member's", async () => {
  show("membership", {
    organizationRole: async () => {
      throw new Error("offline");
    },
  });

  await screen.findByRole("heading", { level: 1, name: "Your membership" });
  expect(screen.queryByText("Role")).toBeNull();
  expect((await screen.findByRole("status")).textContent).toBe(
    "Couldn’t read your role, so this is the member view.",
  );
});

test("shows no admin section until the role is known", async () => {
  let answer: (role: string) => void = () => {};
  show("groups", {
    organizationRole: () => new Promise((resolve) => (answer = resolve)),
  });

  expect(
    await screen.findByRole("heading", { level: 1, name: "This PC here" }),
  ).toBeDefined();
  expect(
    screen.queryByRole("heading", { name: "Groups and leads" }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: "Groups and leads" })).toBeNull();
  await act(async () => answer("admin"));

  expect(
    await screen.findByRole("heading", { level: 1, name: "Groups and leads" }),
  ).toBeDefined();
});

test("chooses the main bot and the bots registered with the organization", async () => {
  const setRepresentative = vi.fn(async () => joined({ representative: "bo" }));
  const setRegistered = vi.fn(async () => joined({ registered: ["bo"] }));
  const { changed } = show("here", { setRepresentative, setRegistered });

  const main = await screen.findByRole("combobox", { name: "Main bot" });
  expect((main as HTMLSelectElement).value).toBe("ada");
  expect(
    within(main)
      .getAllByRole("option")
      .map((one) => one.textContent),
  ).toEqual(["Ada", "Bo"]);
  expect(screen.queryByText("Owner: Sam")).toBeNull();
  fireEvent.click(screen.getByRole("checkbox", { name: "Bo" }));
  await vi.waitFor(() =>
    expect(setRegistered).toHaveBeenCalledWith("o1", ["bo"]),
  );
  fireEvent.change(main, { target: { value: "bo" } });

  await vi.waitFor(() =>
    expect(setRepresentative).toHaveBeenCalledWith("o1", "bo"),
  );
  expect(changed).toHaveBeenCalled();
  expect(screen.queryByRole("checkbox", { name: "Ada" })).toBeNull();
});

test("shows the failure of a change", async () => {
  show("here", {
    setRepresentative: async () => {
      throw new Error("no such bot");
    },
  });

  fireEvent.change(await screen.findByRole("combobox", { name: "Main bot" }), {
    target: { value: "bo" },
  });

  expect((await screen.findByRole("alert")).textContent).toBe("no such bot");
});

test("leaves only once confirmed", async () => {
  const leaveOrganization = vi.fn(async () => {});
  const { changed } = show("here", { leaveOrganization });
  fireEvent.click(await screen.findByRole("button", { name: "Leave Acme" }));

  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(leaveOrganization).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Leave Acme" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Leave",
    }),
  );

  await vi.waitFor(() => expect(leaveOrganization).toHaveBeenCalledWith("o1"));
  await vi.waitFor(() => expect(changed).toHaveBeenCalled());
});

test("leaves the membership only once confirmed, then this PC forgets it", async () => {
  const leaveMembership = vi.fn(async () => {});
  const leaveOrganization = vi.fn(async () => {});
  const { changed } = show("here", { leaveMembership, leaveOrganization });
  fireEvent.click(
    await screen.findByRole("button", { name: "Leave Acme as a member" }),
  );

  expect(
    within(await screen.findByRole("alertdialog")).getByText(
      /You lose access to Acme on every PC/,
    ),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(leaveMembership).not.toHaveBeenCalled();
  fireEvent.click(
    screen.getByRole("button", { name: "Leave Acme as a member" }),
  );
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Leave the organization",
    }),
  );

  await vi.waitFor(() => expect(leaveMembership).toHaveBeenCalledWith("o1"));
  await vi.waitFor(() => expect(changed).toHaveBeenCalled());
  expect(leaveOrganization).toHaveBeenCalledWith("o1");
});

test("tells the last owner what the platform refused and stays in the organization", async () => {
  const leaveMembership = vi.fn(async () => {
    throw new Error(
      "the last owner cannot leave; hand the ownership over first",
    );
  });
  const leaveOrganization = vi.fn(async () => {});
  const { changed } = show("here", { leaveMembership, leaveOrganization });
  fireEvent.click(
    await screen.findByRole("button", { name: "Leave Acme as a member" }),
  );
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Leave the organization",
    }),
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Could not leave Acme: the last owner cannot leave; hand the ownership over first",
  );
  expect(changed).not.toHaveBeenCalled();
  expect(leaveOrganization).not.toHaveBeenCalled();
});

test("leaves the membership once however often confirm is clicked", async () => {
  const leaveMembership = vi.fn(() => new Promise<void>(() => {}));
  show("here", { leaveMembership });
  fireEvent.click(
    await screen.findByRole("button", { name: "Leave Acme as a member" }),
  );
  const confirm = within(await screen.findByRole("alertdialog")).getByRole(
    "button",
    { name: "Leave the organization" },
  );

  fireEvent.click(confirm);
  fireEvent.click(confirm);

  expect(leaveMembership).toHaveBeenCalledTimes(1);
  expect((confirm as HTMLButtonElement).disabled).toBe(true);
});

test("says it left but could not forget it here, and a retry only forgets", async () => {
  const leaveMembership = vi.fn(async () => {});
  const leaveOrganization = vi
    .fn<(id: string) => Promise<void>>()
    .mockRejectedValueOnce(new Error("disk is full"))
    .mockResolvedValue(undefined);
  const { changed } = show("here", { leaveMembership, leaveOrganization });
  fireEvent.click(
    await screen.findByRole("button", { name: "Leave Acme as a member" }),
  );
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Leave the organization",
    }),
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "You left Acme, but this PC could not forget it: disk is full. Use “Leave Acme” to forget it here.",
  );
  expect(changed).not.toHaveBeenCalled();
  expect(
    screen.queryByRole("button", { name: "Leave Acme as a member" }),
  ).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Leave Acme" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Leave",
    }),
  );

  await vi.waitFor(() => expect(changed).toHaveBeenCalled());
  expect(leaveMembership).toHaveBeenCalledTimes(1);
  expect(leaveOrganization).toHaveBeenCalledTimes(2);
});

test("says there is no bot to choose on a PC without one", async () => {
  show("here", { participants: async () => [] });

  expect(await screen.findByText("No bot on this PC yet.")).toBeDefined();
  expect(screen.queryByRole("combobox")).toBeNull();
});

test("joins an organization of the account from Join / Create", async () => {
  const joinOrganization = vi.fn(async (id: string) => joined({ id }));
  const { changed } = show(
    "join",
    { joinOrganization },
    overviewOf({
      current: "",
      joined: [],
      joinable: [{ id: "o2", name: "Globex" }],
    }),
    undefined,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Join" }));

  await vi.waitFor(() => expect(joinOrganization).toHaveBeenCalledWith("o2"));
  await vi.waitFor(() => expect(changed).toHaveBeenCalled());
});

test("makes an organization on garam.sh", async () => {
  const openLink = vi.fn();
  show(
    "join",
    { openLink, web: async () => "https://garam.example" },
    overviewOf({ current: "", joined: [] }),
    undefined,
  );

  expect(await screen.findByText("No organization to join.")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Create on garam.sh" }));

  await vi.waitFor(() =>
    expect(openLink).toHaveBeenCalledWith(
      "https://garam.example/console/orgs/new",
    ),
  );
});

test("sends a signed-out person to make an account on garam.sh", async () => {
  const openLink = vi.fn();
  show(
    "join",
    { openLink, web: async () => "https://garam.example" },
    overviewOf({ current: "", joined: [], signedIn: false }),
    undefined,
  );

  expect(
    await screen.findByText("Sign in to join an organization."),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Create account" }));

  await vi.waitFor(() =>
    expect(openLink).toHaveBeenCalledWith("https://garam.example"),
  );
});

test("shows the failure of a join", async () => {
  show(
    "join",
    {
      joinOrganization: async () => {
        throw new Error("not a member");
      },
    },
    overviewOf({
      current: "",
      joined: [],
      joinable: [{ id: "o2", name: "Globex" }],
    }),
    undefined,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Join" }));

  expect((await screen.findByRole("alert")).textContent).toBe("not a member");
});

test("opens Join / Create from the list of organizations", async () => {
  const { App } = await import("./App");
  render(<App core={stubCore({ ...organizationsOf([acme], "o1") })} />);
  await screen.findByRole("button", { name: "Account" });
  await vi.waitFor(() =>
    expect(
      screen.getByRole("button", { name: "Organization: Acme" }),
    ).toBeDefined(),
  );

  fireEvent.keyDown(
    screen.getByRole("button", { name: "Organization: Acme" }),
    {
      key: "Enter",
    },
  );
  fireEvent.click(
    await screen.findByRole("menuitem", {
      name: "Join or create an organization",
    }),
  );

  expect(
    await screen.findByRole("heading", { level: 1, name: "Join / Create" }),
  ).toBeDefined();
});

test("lists the person's sections first and opens AI accounts with the Claude login", async () => {
  show("ai", {
    login: async () =>
      ({
        state: "read",
        login: { state: "loggedIn", account: "sam@example.com" },
      }) as never,
  });

  expect(
    await screen.findByRole("heading", { level: 1, name: "AI accounts" }),
  ).toBeDefined();
  expect(navItems("Me")).toEqual([
    "Profile",
    "AI accounts",
    "Notifications",
    "Look and language",
  ]);
  expect(
    await screen.findByText("Signed in as sam@example.com."),
  ).toBeDefined();
  expect(screen.getByRole("button", { name: "Sign in again" })).toBeDefined();
});

test("the mark of Me is the first letter of the person's name", () => {
  show("profile");

  const group = screen.getByRole("group", { name: "Me" });
  expect(group.textContent).toContain("S");
});

test("the mark of Me keeps a whole character, not half of one", () => {
  expect(initialOf("👩‍💻 Ada")).toBe("👩‍💻");
  expect(initialOf("  ada")).toBe("A");
  expect(initialOf("")).toBeUndefined();
});

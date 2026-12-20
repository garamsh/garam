import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Kind } from "./hub";
import { JoinOrg } from "./JoinOrg";
import type { Joined, Overview } from "./organization";
import { OrgPeople } from "./OrgPeople";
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

// Leaving, as the person's membership offers it in People.
function leave(over: Parameters<typeof stubCore>[0] = {}) {
  const changed = vi.fn();
  const core = stubCore(over);
  render(
    <OrgPeople
      core={core}
      org={joined()}
      role="member"
      admin={false}
      manage={() => {}}
      changed={changed}
    />,
  );
  return { core, changed };
}

test("leaves only once confirmed", async () => {
  const leaveOrganization = vi.fn(async () => {});
  const { changed } = leave({ leaveOrganization });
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
  const { changed } = leave({ leaveMembership, leaveOrganization });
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
  const { changed } = leave({ leaveMembership, leaveOrganization });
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
  leave({ leaveMembership });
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
  const { changed } = leave({ leaveMembership, leaveOrganization });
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

// Joining is by invitation, so a signed-out person is offered the
// sign-in and no account to make; signed in, making one is offered.
test("offers a signed-out person the sign-in alone", async () => {
  const signIn = vi.fn();
  render(
    <JoinOrg
      core={stubCore()}
      overview={overviewOf({ current: "", joined: [], signedIn: false })}
      changed={vi.fn()}
      signIn={signIn}
    />,
  );

  expect(
    await screen.findByText("Sign in to join an organization."),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: /^Create/ })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(signIn).toHaveBeenCalledOnce();

  cleanup();
  render(
    <JoinOrg
      core={stubCore()}
      overview={overviewOf({ current: "", joined: [], signedIn: true })}
      changed={vi.fn()}
      signIn={signIn}
    />,
  );
  expect(
    screen.getByRole("button", { name: "Create on garam.sh" }),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: "Sign in" })).toBeNull();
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
    expect(screen.getByRole("button", { name: "Acme" })).toBeDefined(),
  );

  fireEvent.click(
    screen.getByRole("button", { name: "Join or create an organization" }),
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

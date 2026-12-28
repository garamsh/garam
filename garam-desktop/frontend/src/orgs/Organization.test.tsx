import { toOrg } from "../testing/shellTesting";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Kind } from "../core/hub";
import { JoinOrg } from "./JoinOrg";
import type { Joined, Overview } from "../core/organization";
import { OrgPeople } from "./OrgPeople";
import { Settings } from "../settings/Settings";
import { stubCore } from "../testing/stubCore";
import { UpdatesProvider } from "../computer/updates";
import { organizationsOf } from "../testing/stubOrganization";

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
  unread: false,
  signedIn: true,
  keyringLocked: false,
  owner: "Sam",
  ...over,
});

function show(
  section: Parameters<typeof Settings>[0]["section"],
  over: Parameters<typeof stubCore>[0] = {},
  overview: Overview | undefined = overviewOf(),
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
    <UpdatesProvider core={core}>
      <Settings
        core={core}
        section={section}
        show={shown}
        overview={overview}
        changed={changed}
        finding={false}
        retry={() => {}}
        setFinding={() => {}}
        openPage={() => {}}
        account={{
          signedIn: true,
          person: { id: "grn:user:sam", name: "Sam", orgs: [] },
          signIn: () => {},
          signOut: () => {},
          rename: async () => {},
          openAccount: async () => {},
        }}
      />
    </UpdatesProvider>,
  );
  return { core, changed, shown };
}

const menuRows = () =>
  within(screen.getByRole("list", { name: "My settings" }))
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
      chat={() => {}}
    />,
  );
  return { core, changed };
}

test("leaving is one red button, with nothing that only forgets it here", async () => {
  leave();

  const leaveButton = await screen.findByRole("button", {
    name: "Leave Acme",
  });
  expect(leaveButton.dataset.variant).toBe("destructive");
  expect(screen.queryByRole("button", { name: "More for Acme" })).toBeNull();
});

test("leaves the membership only once confirmed, then this PC forgets it", async () => {
  const leaveMembership = vi.fn(async () => {});
  const leaveOrganization = vi.fn(async () => {});
  const { changed } = leave({ leaveMembership, leaveOrganization });
  fireEvent.click(await screen.findByRole("button", { name: "Leave Acme" }));

  expect(
    within(await screen.findByRole("alertdialog")).getByText(
      /You lose access to Acme on every PC/,
    ),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(leaveMembership).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Leave Acme" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Leave",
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
  fireEvent.click(await screen.findByRole("button", { name: "Leave Acme" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Leave",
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
  fireEvent.click(await screen.findByRole("button", { name: "Leave Acme" }));
  const confirm = within(await screen.findByRole("alertdialog")).getByRole(
    "button",
    { name: "Leave" },
  );

  fireEvent.click(confirm);
  fireEvent.click(confirm);

  expect(leaveMembership).toHaveBeenCalledTimes(1);
  expect((confirm as HTMLButtonElement).disabled).toBe(true);
});

test("says it left where the list could not be changed, and reads it again", async () => {
  const leaveMembership = vi.fn(async () => {});
  const leaveOrganization = vi.fn(async () => {
    throw new Error("disk is full");
  });
  const { changed } = leave({ leaveMembership, leaveOrganization });
  fireEvent.click(await screen.findByRole("button", { name: "Leave Acme" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Leave",
    }),
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "You left Acme, but the list on this PC could not be changed: disk is full. Open the app again.",
  );
  expect(changed).toHaveBeenCalled();
  expect(screen.queryByRole("button", { name: "Leave Acme" })).toBeNull();
});

test("says the organizations could not be read where there is none to show", async () => {
  show("join", {}, overviewOf({ current: "", joined: [], unread: true }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Your organizations could not be read. Check your connection and open the app again.",
  );
});

test("makes an organization on garam.sh", async () => {
  const openLink = vi.fn();
  show(
    "join",
    { openLink, web: async () => "https://garam.example" },
    overviewOf({ current: "", joined: [] }),
  );

  fireEvent.click(
    await screen.findByRole("button", { name: "Create on garam.sh" }),
  );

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
    await screen.findByText("Sign in to see your organizations."),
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

test("opens joining an organization, on a page of its own, from the list of organizations", async () => {
  const { App } = await import("../App");
  render(<App core={stubCore({ ...organizationsOf([acme], "o1") })} />);
  await screen.findByRole("button", { name: "Account" });
  await vi.waitFor(() =>
    expect(
      screen.getByRole("button", { name: "Acme, switch organization" }),
    ).toBeDefined(),
  );

  toOrg("New organization");

  // Joining is a page of its own, not the top of Advanced (UI review
  // round 2, D6).
  expect(
    await screen.findByRole("heading", {
      level: 1,
      name: "Join or create an organization",
    }),
  ).toBeDefined();
  expect(screen.queryByRole("heading", { name: "This computer" })).toBeNull();
});

test("lists a person's own settings and opens AI accounts", async () => {
  show("ai");

  expect(
    await screen.findByRole("heading", { level: 1, name: "AI accounts" }),
  ).toBeDefined();
  expect(menuRows()).toEqual([
    "Profile",
    "AI accounts",
    "Notifications",
    "Look and language",
    "Connectors",
    "Automations",
    "This computer",
  ]);
  expect(
    screen.queryByRole("list", { name: "Organization settings" }),
  ).toBeNull();
});

test("offers a locked keyring its unlock in place of the sign-in", async () => {
  const unlockKeyring = vi.fn(async () => {});
  const changed = vi.fn();
  render(
    <JoinOrg
      core={stubCore({ unlockKeyring })}
      overview={overviewOf({
        current: "",
        joined: [],
        signedIn: false,
        keyringLocked: true,
      })}
      changed={changed}
      signIn={vi.fn()}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Unlock keyring" }));

  await waitFor(() => expect(changed).toHaveBeenCalledOnce());
  expect(unlockKeyring).toHaveBeenCalledOnce();
  expect(screen.queryByRole("button", { name: "Sign in" })).toBeNull();
});

test("lists the account's organizations in the menu once signed in", async () => {
  const { App } = await import("../App");
  const signedOut = organizationsOf([], "");
  const listed = organizationsOf([acme], "o1");
  let signedIn = false;
  render(
    <App
      core={stubCore({
        ...listed,
        signedIn: async () => signedIn,
        organizations: async () =>
          await (signedIn ? listed : signedOut).organizations(),
        finishSignIn: async () => {
          signedIn = true;
        },
      })}
    />,
  );

  await screen.findByRole("button", {
    name: "Join or create an organization",
  });

  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  // The sign-in's own screen, whose button starts the browser sign-in.
  await screen.findByRole("button", { name: "Not now" });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  expect(
    await screen.findByRole("button", { name: "Acme, switch organization" }),
  ).toBeDefined();
});

// The sign-in was found lapsed by the organizations alone, so nothing
// else on the screen changes with the next one.
test("reads the organizations at once after a sign-in with no sign-out", async () => {
  const { App } = await import("../App");
  const signedOut = organizationsOf([], "");
  const listed = organizationsOf([acme], "o1");
  let finished = false;
  render(
    <App
      core={stubCore({
        ...listed,
        signedIn: async () => true,
        organizations: async () =>
          finished
            ? await listed.organizations()
            : { ...(await signedOut.organizations()), signedIn: false },
        finishSignIn: async () => {
          finished = true;
        },
      })}
    />,
  );

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Join or create an organization",
    }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Sign in" }));
  await screen.findByRole("button", { name: "Not now" });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  expect(
    await screen.findByRole("button", { name: "Acme, switch organization" }),
  ).toBeDefined();
});

test("reads the organizations again on coming back to the window", async () => {
  const { App } = await import("../App");
  const organizations = vi.fn(organizationsOf([acme], "o1").organizations);
  render(<App core={stubCore({ organizations })} />);
  await screen.findByRole("button", { name: "Acme, switch organization" });
  const read = organizations.mock.calls.length;

  fireEvent.focus(window);

  await vi.waitFor(() =>
    expect(organizations.mock.calls.length).toBeGreaterThan(read),
  );
});

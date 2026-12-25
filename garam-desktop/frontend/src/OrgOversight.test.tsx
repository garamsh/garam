import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { OrgAdmin } from "./OrgAdmin";
import { InviteMember, OrgInvitations } from "./OrgInvitations";
import { OrgRequests } from "./OrgRequests";
import { Settings } from "./Settings";
import { stubCore } from "./stubCore";

afterEach(cleanup);

// What the select's list asks of jsdom, which it does not have.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

const acme = { id: "o1", name: "Acme", joinedAt: "", registered: [] };

// Acme's screen: the applications, or one of its settings.
const admin = (
  core: ReturnType<typeof stubCore>,
  section: "requests" | "access" | "members",
) =>
  section === "requests" ? (
    <OrgAdmin core={core} org={acme.id} />
  ) : (
    <Settings
      core={core}
      section={section}
      show={() => {}}
      changed={() => {}}
      org={acme}
      role={{ role: "admin" }}
      finding={false}
      retry={() => {}}
      setFinding={() => {}}
      account={{
        signedIn: true,
        signIn: () => {},
        signOut: () => {},
        rename: async () => {},
      }}
    />
  );

const opening = (over: Record<string, unknown> = {}) => ({
  id: "a1",
  bot: "painter",
  botName: "Painter",
  actor: "owner",
  target: "mailbox",
  openedAt: "2026-12-13T09:12:00Z",
  ...over,
});

const registration = (over: Record<string, unknown> = {}) => ({
  slug: "painter",
  name: "Painter",
  state: "requested",
  owner: "grn:root/iam/user/mina",
  ownerName: "Mina",
  soul: "Paint what is asked.",
  soulVersion: 4,
  isolation: "on_this_pc",
  createdAt: "2026-12-13T08:00:00Z",
  ...over,
});

test("an administrator reads an application's instructions, then accepts the version read", async () => {
  const approveBot = vi.fn(async () => registration({ state: "active" }));
  const core = stubCore({
    orgRegistrations: async () => [registration()],
    orgRegistration: async () => registration(),
    approveBot,
  });
  render(<OrgRequests core={core} org="o1" />);

  expect(
    await screen.findByText("Mina applied to register Painter"),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Review" }));
  expect(await screen.findByText("Paint what is asked.")).toBeDefined();
  expect(screen.getByText("Sandbox on the PC · weak")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Accept" }));

  await waitFor(() =>
    expect(approveBot).toHaveBeenCalledWith("o1", "painter", 4),
  );
});

test("declining an application is the organization's act, and only applications wait", async () => {
  const endOrgRegistration = vi.fn(async () => {});
  const core = stubCore({
    orgRegistrations: async () => [
      registration(),
      registration({ slug: "gone", name: "Gone", state: "ended" }),
    ],
    endOrgRegistration,
  });
  render(<OrgRequests core={core} org="o1" />);

  expect(
    await screen.findByText("Mina applied to register Painter"),
  ).toBeDefined();
  expect(screen.queryByText(/Gone/)).toBeNull();
  // The organization asks no member for a bot and invites none to
  // register one (ADR-0335): there is no form to reach a member.
  expect(screen.queryByRole("button", { name: "Ask" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Decline" }));
  await waitFor(() =>
    expect(endOrgRegistration).toHaveBeenCalledWith("o1", "painter"),
  );
});

test("a refusal of the organization is shown and nothing is claimed done", async () => {
  const core = stubCore({
    orgRegistrations: async () => [registration()],
    endOrgRegistration: async () => {
      throw new Error("not an administrator");
    },
  });
  render(<OrgRequests core={core} org="o1" />);

  fireEvent.click(await screen.findByRole("button", { name: "Decline" }));

  expect((await screen.findByRole("alert")).textContent).toContain(
    "not an administrator",
  );
});

test("the access log lists each opening and the audit records, a page at a time", async () => {
  const auditRecords = vi.fn(async (_org: string, token = "") =>
    token
      ? { records: [record(2, "iam:document.write")], next: "" }
      : { records: [record(1, "iam:document.read")], next: "more" },
  );
  const core = stubCore({
    botAccess: async () => ({
      entries: [
        opening(),
        opening({
          id: "a2",
          actor: "personal_bot",
          target: "credential",
          openedAt: "2026-12-13T09:10:00Z",
        }),
        opening({ id: "a3", actor: "agent", target: "calendar" }),
      ],
    }),
    auditRecords,
  });
  render(admin(core, "access"));

  expect(await screen.findByText("Opened Painter’s inbox")).toBeDefined();
  expect(screen.getByText("Opened Painter’s key")).toBeDefined();
  expect(screen.getByText("The owner’s bot")).toBeDefined();
  expect(
    screen.getByText("Opened Painter"),
    "an actor or target without a word goes unsaid",
  ).toBeDefined();
  expect(screen.queryByText(/calendar|agent/)).toBeNull();
  expect(await screen.findByText("Document: read")).toBeDefined();
  expect(screen.getByText("Refused")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Show older records" }));
  expect(await screen.findByText("Document: write")).toBeDefined();
  expect(screen.queryByText(/iam:|grn:/)).toBeNull();
  expect(auditRecords).toHaveBeenLastCalledWith("o1", "more");
  expect(
    screen.queryByRole("button", { name: "Show older records" }),
  ).toBeNull();
});

const record = (id: number, action: string) => ({
  id,
  action,
  subject: "grn:root/iam/user/mina",
  resource: "",
  outcome: "deny",
  kind: "denial",
  count: 1,
  lastAt: "2026-12-13T09:00:00Z",
});

test("an invitation is made with a role, its token shown once, and revoked while unused", async () => {
  const invite = vi.fn(async (_org: string, role: string) => ({
    token: "tok-123",
    role,
    expiresAt: "2026-12-20T09:00:00Z",
  }));
  const revokeInvitation = vi.fn(async () => {});
  const core = stubCore({
    orgInvitations: async () => [
      {
        id: "i1",
        role: "member",
        createdBy: "grn:root/iam/user/sam",
        createdAt: "2026-12-11T09:00:00Z",
        expiresAt: "2026-12-18T09:00:00Z",
      },
    ],
    invite,
    revokeInvitation,
  });
  const made = vi.fn();
  render(
    <>
      <InviteMember core={core} org="o1" made={made} />
      <OrgInvitations core={core} org="o1" />
    </>,
  );

  const list = await screen.findByRole("group", {
    name: "Waiting invitations",
  });
  expect(
    within(list).getByText("Invitation to join as a member"),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Invite" }));
  fireEvent.keyDown(screen.getByRole("combobox", { name: "Role" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("option", { name: "Admin" }));
  fireEvent.click(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Invite" }),
  );
  expect(await screen.findByText("tok-123")).toBeDefined();
  expect(invite).toHaveBeenCalledWith("o1", "admin");
  expect(made).toHaveBeenCalledTimes(1);
  // The token is shown once: closing the dialog drops it.
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  fireEvent.click(screen.getByRole("button", { name: "Invite" }));
  expect(screen.queryByText("tok-123")).toBeNull();
  fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
  // Cancelling is asked about first, and says which invitation it is.
  fireEvent.click(
    screen.getByRole("button", { name: /^Cancel invitation: Member, sent / }),
  );
  expect(revokeInvitation).not.toHaveBeenCalled();
  fireEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Cancel invitation",
    }),
  );
  await waitFor(() =>
    expect(revokeInvitation).toHaveBeenCalledWith("o1", "i1"),
  );
});

test.each([
  ["Requests", "requests"],
  ["Access log", "access"],
  ["Members", "members"],
] as const)(
  "for someone the organization refuses, the %s screen shows the refusal and no data",
  async (_name, section) => {
    const refused = async () => {
      throw new Error("not an administrator");
    };
    const core = stubCore({
      orgRegistrations: refused,
      botAccess: refused,
      auditRecords: refused,
      orgInvitations: refused,
    });
    render(admin(core, section));

    await waitFor(() =>
      expect(
        screen
          .getAllByRole("alert")
          .map((a) => a.textContent)
          .join(" "),
      ).toContain("not an administrator"),
    );
    expect(screen.queryByText(/opened/)).toBeNull();
    expect(
      screen.queryByRole("button", { name: /^Cancel invitation/ }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
  },
);

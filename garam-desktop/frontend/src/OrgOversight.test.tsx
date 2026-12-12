import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { type AdminSection, OrgAdmin } from "./OrgAdmin";
import { OrgInvitations } from "./OrgInvitations";
import { OrgRequests } from "./OrgRequests";
import { stubCore } from "./stubCore";

afterEach(cleanup);

const acme = { id: "o1", name: "Acme", joinedAt: "", registered: [] };

// The Admin of Acme at one section.
const admin = (core: ReturnType<typeof stubCore>, section: AdminSection) => (
  <OrgAdmin
    core={core}
    org={acme}
    role="admin"
    section={section}
    show={() => {}}
    products={() => {}}
    changed={() => {}}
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
  startedBy: "member",
  soul: "Paint what is asked.",
  soulVersion: 4,
  isolation: "on_this_pc",
  runsOn: "member_pc",
  createdAt: "2026-12-13T08:00:00Z",
  ...over,
});

const asked = {
  id: "r1",
  name: "Translator",
  soul: "Translate.",
  person: "grn:root/iam/user/mina",
  personName: "Mina",
  requestedBy: "Sam",
  state: "asked",
  createdAt: "2026-12-13T08:00:00Z",
  expiresAt: "2026-12-20T08:00:00Z",
};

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

test("declining an application and withdrawing an ask are the organization's acts", async () => {
  const endOrgRegistration = vi.fn(async () => {});
  const withdrawAskedBot = vi.fn(async () => ({
    ...asked,
    state: "withdrawn",
  }));
  const core = stubCore({
    orgRegistrations: async () => [
      registration(),
      registration({ slug: "scribe", name: "Scribe", state: "invited" }),
      registration({ slug: "gone", name: "Gone", state: "ended" }),
    ],
    askedBots: async () => [asked],
    endOrgRegistration,
    withdrawAskedBot,
  });
  render(<OrgRequests core={core} org="o1" />);

  expect(
    await screen.findByText("Mina was asked to create Translator"),
  ).toBeDefined();
  expect(screen.getByText("Mina was invited to register Scribe")).toBeDefined();
  expect(screen.queryByText(/Gone/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Decline" }));
  await waitFor(() =>
    expect(endOrgRegistration).toHaveBeenCalledWith("o1", "painter"),
  );
  fireEvent.click(screen.getByRole("button", { name: "Withdraw" }));
  await waitFor(() =>
    expect(withdrawAskedBot).toHaveBeenCalledWith("o1", "r1"),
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

test("a member is invited to register a bot, or asked to create one with instructions", async () => {
  const inviteBot = vi.fn(async () => registration({ state: "invited" }));
  const askBot = vi.fn(async () => asked);
  const core = stubCore({
    members: async () => [
      {
        id: "grn:root/iam/user/sam",
        name: "Sam",
        role: "owner",
        since: "",
        you: true,
      },
      {
        id: "grn:root/iam/user/mina",
        name: "Mina",
        role: "member",
        since: "",
        you: false,
      },
    ],
    inviteBot,
    askBot,
  });
  render(<OrgRequests core={core} org="o1" />);

  await screen.findByRole("option", { name: "Mina" });
  expect(screen.queryByRole("option", { name: "Sam" })).toBeNull();
  fireEvent.change(screen.getByLabelText("Bot name"), {
    target: { value: "Painter" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Invite" }));
  await waitFor(() =>
    expect(inviteBot).toHaveBeenCalledWith(
      "o1",
      "grn:root/iam/user/mina",
      "Painter",
    ),
  );
  fireEvent.change(screen.getByLabelText("Bot name"), {
    target: { value: "Translator" },
  });
  fireEvent.change(screen.getByLabelText("Instructions it starts from"), {
    target: { value: "Translate." },
  });
  expect(
    (screen.getByRole("button", { name: "Invite" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "Ask" }));
  await waitFor(() =>
    expect(askBot).toHaveBeenCalledWith(
      "o1",
      "grn:root/iam/user/mina",
      "Translator",
      "Translate.",
    ),
  );
});

test("the access log lists each opening and the audit records, a page at a time", async () => {
  const auditRecords = vi.fn(async (_org: string, token = "") =>
    token
      ? { records: [record(2, "doc.write")], next: "" }
      : { records: [record(1, "doc.read")], next: "more" },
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
      unread: [],
    }),
    auditRecords,
  });
  render(admin(core, "access"));

  expect(
    await screen.findByText("The owner opened Painter’s mailbox"),
  ).toBeDefined();
  expect(
    screen.getByText("The owner’s bot opened Painter’s key"),
  ).toBeDefined();
  expect(
    screen.getByText("agent opened Painter’s calendar"),
    "an actor or target without a word is shown as it came",
  ).toBeDefined();
  expect(await screen.findByText(/doc\.read/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Show older records" }));
  expect(await screen.findByText(/doc\.write/)).toBeDefined();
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
  render(<OrgInvitations core={core} org="o1" />);

  const list = await screen.findByRole("list");
  expect(within(list).getByText(/^Member · expires/)).toBeDefined();
  fireEvent.change(screen.getByLabelText("Role"), {
    target: { value: "admin" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Invite" }));
  expect(await screen.findByText("tok-123")).toBeDefined();
  expect(invite).toHaveBeenCalledWith("o1", "admin");
  fireEvent.click(screen.getByRole("button", { name: "Revoke" }));
  await waitFor(() =>
    expect(revokeInvitation).toHaveBeenCalledWith("o1", "i1"),
  );
});

test("the overview says what waits and what happened last, from one read of the log", async () => {
  const show = vi.fn();
  const botAccess = vi.fn(async () => ({
    entries: [
      opening({ target: "chat" }),
      opening({
        id: "a2",
        actor: "personal_bot",
        target: "credential",
        openedAt: "2026-12-13T09:10:00Z",
      }),
    ],
    unread: [],
  }));
  const core = stubCore({
    orgRegistrations: async () => [registration()],
    orgInvitations: async () => [
      {
        id: "i1",
        role: "member",
        createdBy: "",
        createdAt: "2026-12-11T09:00:00Z",
        expiresAt: "2026-12-18T09:00:00Z",
      },
    ],
    botAccess,
  });
  render(
    <OrgAdmin
      core={core}
      org={{ id: "o1", name: "Acme", joinedAt: "", registered: [] }}
      role="admin"
      section="overview"
      show={show}
      products={() => {}}
      changed={() => {}}
    />,
  );

  expect(await screen.findByText("Invitations waiting: 1")).toBeDefined();
  expect(screen.getByText("Mina applied to register Painter")).toBeDefined();
  expect(screen.getByText("The owner opened Painter’s chat")).toBeDefined();
  expect(
    screen.getByText("The owner’s bot opened Painter’s key"),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Review" }));
  expect(show).toHaveBeenCalledWith("requests");
  expect(botAccess).toHaveBeenCalledTimes(1);
});

test("the Overview and the Access log share one read of the log", async () => {
  const botAccess = vi.fn(async () => ({ entries: [opening()], unread: [] }));
  const core = stubCore({ botAccess });
  const { rerender } = render(admin(core, "overview"));
  await screen.findByText("The owner opened Painter’s mailbox");

  rerender(admin(core, "access"));

  expect(
    await screen.findByText("The owner opened Painter’s mailbox"),
  ).toBeDefined();
  expect(botAccess).toHaveBeenCalledTimes(1);
});

test("a registration whose log is not answered gets its own note and the rest of the log stands", async () => {
  const core = stubCore({
    botAccess: async () => ({
      entries: [opening()],
      unread: [{ bot: "scribe", botName: "Scribe", reason: "gone" }],
    }),
  });
  render(admin(core, "access"));

  expect(
    await screen.findByText("The owner opened Painter’s mailbox"),
  ).toBeDefined();
  expect(
    screen.getByText(
      "Scribe’s log could not be read, so its openings are missing: gone",
    ),
  ).toBeDefined();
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
      askedBots: refused,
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
    expect(screen.queryByRole("button", { name: "Revoke" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
  },
);

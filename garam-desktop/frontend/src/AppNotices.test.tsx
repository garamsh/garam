// @vitest-environment jsdom
import {
  act,
  cleanup,
  fireEvent,
  render as bare,
  screen,
} from "@testing-library/react";
import { Toaster } from "@garam/design/ui/toast";
import type { ReactElement, ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { AppNotices, QUIET_MS } from "./AppNotices";
import { withoutSecrets } from "./Notices";
import { YOU } from "./shellMenu";

// The window's notices stand in the app's one stack, which names their
// close button.
const Stack = ({ children }: { children: ReactNode }) => (
  <Toaster label="Notifications" closeLabel="Dismiss">
    {children}
  </Toaster>
);
const render = (ui: ReactElement) => bare(ui, { wrapper: Stack });

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

type Ended = (one: { organization: string; name: string }) => void;

const quietCore = {
  onAccessNotice: () => () => {},
  accessTrouble: async () => [],
  onRegistrationEnded: () => () => {},
};

const nothing = {
  core: quietCore,
  space: YOU,
  organizations: new Map([
    ["acme-id", "Acme"],
    ["other-id", "Other"],
  ]),
  dismissAccount: () => {},
  dismissUndo: () => {},
  keyringLocked: false,
  unread: false,
};

const unread = {
  word: "shell.readSignInFailed" as const,
  reason: "the store is busy",
};

test("a failure the app retries is said only once it lasts, and goes when it recovers", () => {
  vi.useFakeTimers();
  const view = render(<AppNotices {...nothing} account={unread} />);

  act(() => vi.advanceTimersByTime(QUIET_MS - 1));
  expect(screen.queryByRole("alert")).toBeNull();
  act(() => vi.advanceTimersByTime(1));
  expect(screen.getByRole("alert").textContent).toContain(
    "Can’t read your sign-in",
  );

  view.rerender(<AppNotices {...nothing} />);
  expect(screen.queryByRole("alert")).toBeNull();
});

test("a locked keyring is not said a second time above the screens", () => {
  vi.useFakeTimers();
  render(<AppNotices {...nothing} account={unread} keyringLocked />);

  act(() => vi.advanceTimersByTime(QUIET_MS));

  expect(screen.queryByRole("alert")).toBeNull();
});

test("a dismissed retried failure stays away until it has recovered and failed again", () => {
  vi.useFakeTimers();
  const view = render(<AppNotices {...nothing} personFailure="offline" />);
  act(() => vi.advanceTimersByTime(QUIET_MS));

  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
  view.rerender(<AppNotices {...nothing} personFailure="still offline" />);
  expect(screen.queryByRole("alert")).toBeNull();

  view.rerender(<AppNotices {...nothing} />);
  view.rerender(<AppNotices {...nothing} personFailure="offline" />);
  act(() => vi.advanceTimersByTime(QUIET_MS));
  expect(screen.getByRole("alert")).toBeDefined();
});

test("a dismissed failure stays away across a screen that says it itself", () => {
  vi.useFakeTimers();
  const view = render(<AppNotices {...nothing} personFailure="offline" />);
  act(() => vi.advanceTimersByTime(QUIET_MS));
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));

  view.rerender(<AppNotices {...nothing} personFailure="offline" personSaid />);
  view.rerender(<AppNotices {...nothing} personFailure="offline" />);
  act(() => vi.advanceTimersByTime(QUIET_MS));

  expect(screen.queryByRole("alert")).toBeNull();
});

test("a dismissed trouble is said again once what is wrong differs", async () => {
  vi.useFakeTimers();
  let trouble = {
    organization: "acme-id",
    name: "Scout",
    failures: 2,
    full: false,
    error: "offline",
  };
  const core = { ...quietCore, accessTrouble: async () => [trouble] };
  render(<AppNotices {...nothing} core={core} />);
  const read = () => act(() => vi.advanceTimersByTimeAsync(30_000));
  await read();
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));

  await read();
  expect(screen.queryByRole("alert")).toBeNull();

  trouble = { ...trouble, full: true };
  await read();
  expect(screen.getByRole("alert")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));

  trouble = { ...trouble, error: "refused" };
  await read();
  expect(screen.getByRole("alert")).toBeDefined();
});

test("each problem stands as its own notice, three at once", () => {
  render(
    <AppNotices
      {...nothing}
      account={{ word: "shell.signOutFailed", reason: "refused" }}
      undo={{ name: "Scout", reason: "daemon down" }}
    />,
  );
  expect(screen.getAllByRole("alert")).toHaveLength(2);
  expect(screen.getByText(/Scout is still paused/)).toBeDefined();
});

test("why the account could not be read is logged and not shown", () => {
  vi.useFakeTimers();
  const logged = vi.spyOn(console, "warn").mockImplementation(() => {});
  render(<AppNotices {...nothing} personFailure="garam.sh said 503" />);
  act(() => vi.advanceTimersByTime(QUIET_MS));

  expect(screen.getByRole("alert").textContent).not.toContain("503");
  expect(logged).toHaveBeenCalledWith("person: garam.sh said 503");
  logged.mockRestore();
});

test("each organization that can see an inbox was opened is told until closed", () => {
  vi.useFakeTimers();
  let accessed: (organization: string) => void = () => {};
  render(
    <AppNotices
      {...nothing}
      core={{
        ...quietCore,
        onAccessNotice: (told) => {
          accessed = told;
          return () => {};
        },
      }}
    />,
  );
  act(() => accessed("acme-id"));
  act(() => accessed("other-id"));
  act(() => vi.advanceTimersByTime(3_600_000));

  expect(screen.getAllByRole("status")).toHaveLength(2);
});

test("an organization's news shows in its space and the person's own, by name", () => {
  let ended: Ended = () => {};
  const core = {
    ...quietCore,
    onRegistrationEnded: (told: Ended) => {
      ended = told;
      return () => {};
    },
  };
  const props = { ...nothing, core };
  const view = render(<AppNotices {...props} space="other-id" />);
  act(() => ended({ organization: "acme-id", name: "Scout" }));
  expect(screen.queryByRole("status")).toBeNull();

  view.rerender(<AppNotices {...props} space="acme-id" />);
  expect(screen.getByRole("status").textContent).toContain("Acme");

  // Left since, it is still named.
  view.rerender(<AppNotices {...props} organizations={new Map()} />);
  expect(screen.getByRole("status").textContent).toContain("Acme");
  expect(screen.getByRole("status").textContent).not.toContain("acme-id");
});

test("an organization with no name known is told without its ID", () => {
  let ended: Ended = () => {};
  render(
    <AppNotices
      {...nothing}
      core={{
        ...quietCore,
        onRegistrationEnded: (told: Ended) => {
          ended = told;
          return () => {};
        },
      }}
    />,
  );
  act(() => ended({ organization: "af4eee092b3c595b", name: "Scout" }));

  const notice = screen.getByRole("status");
  screen.getByText(
    "Scout’s connection to an organization has ended. The bot is paused, and its memory, files and your chats stay on this PC. You can go on using it or delete it.",
  );
  expect(notice.textContent).not.toContain("af4eee092b3c595b");
});

test("an error's secrets are not shown", () => {
  const shown = withoutSecrets(
    "Post https://me:pw@garam.sh/x?access_token=abc123&page=2: Bearer abcdefgh.ijk eyJhbGciOi.eyJzdWIi.c2ln",
  );

  for (const secret of ["pw@", "abc123", "abcdefgh", "eyJ"])
    expect(shown).not.toContain(secret);
  expect(shown).toContain("page=2");
});

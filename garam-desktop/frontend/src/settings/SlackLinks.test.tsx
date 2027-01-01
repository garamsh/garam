import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { LanguageProvider } from "../i18n";
import { type SlackCore, SlackLinks } from "./SlackLinks";

// jsdom implements neither, and the menu calls both while opening.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  localStorage.clear();
});

type Link = Awaited<ReturnType<SlackCore["slackLink"]>>;

const unlinked: Link = { connected: true, linked: false, name: "", try: null };
const failed = (id: string, reason: string): Link => ({
  ...unlinked,
  try: { id, state: "failed", reason },
});

const sam = {
  id: "grn:root/iam/user/sam",
  name: "Sam",
  orgs: [
    { id: "seum", name: "Seum" },
    { id: "acme", name: "Acme" },
  ],
};

// A core whose Seum has a workspace and whose Acme has none, with what
// garam answers next in `link`.
function slack(link: Link, over: Partial<SlackCore> = {}) {
  const held = { link, opened: [] as string[], ended: [] as string[] };
  const core: SlackCore = {
    slackLink: async (org) =>
      org === "seum" ? held.link : { ...unlinked, connected: false },
    endSlackLink: async (org) => {
      held.ended.push(org);
      held.link = unlinked;
    },
    web: async () => "https://garam.example",
    openLink: (url) => void held.opened.push(url),
    ...over,
  };
  return { core, held };
}

const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));
const later = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

test("draws a row only of an organization that connected a workspace", async () => {
  const { core } = slack(unlinked);
  render(<SlackLinks core={core} person={sam} />);

  expect(
    await screen.findByText("Seum’s workspace. Receives and sends messages."),
  ).toBeTruthy();
  expect(screen.getAllByRole("article")).toHaveLength(1);
});

test("draws no row where the link could not be read", async () => {
  const { core } = slack(unlinked, {
    slackLink: async () => {
      throw new Error("down");
    },
  });
  render(<SlackLinks core={core} person={sam} />);
  await later(100);
  expect(screen.queryByRole("article")).toBeNull();
});

test("links through the browser, and the address names who and nothing that links", async () => {
  const { core, held } = slack(unlinked);
  render(<SlackLinks core={core} person={sam} />);
  await screen.findByRole("article");
  press("Link my Slack account");

  const dialog = await screen.findByRole("dialog", {
    name: "Link my Slack account",
  });
  expect(within(dialog).getByRole("status").textContent).toBe("Waiting");
  await waitFor(() =>
    expect(held.opened).toEqual([
      "https://garam.example/console/slack-link?org=seum&account=grn%3Aroot%2Fiam%2Fuser%2Fsam",
    ]),
  );

  held.link = { ...unlinked, linked: true, name: "sam.kim" };
  await later(2_100);
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByText("Linked as sam.kim")).toBeTruthy();
});

test.each([
  [
    "slack_other_workspace",
    "You signed in to a Slack workspace that Seum did not connect. Sign in to Seum’s workspace.",
  ],
  ["slack_denied", "Slack did not allow it, so your account was not linked."],
  [
    "slack_account_taken",
    "Another member has already linked this Slack account.",
  ],
  [
    "slack_link_expired",
    "It was not finished in the browser within ten minutes.",
  ],
  ["slack_no_answer", "Slack did not answer. Try again in a moment."],
  ["slack_something_new", "Your Slack account was not linked."],
])("says why a try ended with %s, and begins again", async (reason, words) => {
  // One that failed before this one is not taken for it.
  const { core, held } = slack(failed("t1", "slack_denied"));
  render(<SlackLinks core={core} person={sam} />);
  await screen.findByRole("article");
  press("Link my Slack account");
  await screen.findByRole("dialog");
  await later(2_100);
  expect(screen.getByRole("status")).toBeTruthy();

  held.link = failed("t2", reason);
  await later(2_100);
  expect(screen.getByRole("alert").textContent).toBe(words);

  press("Try again");
  expect((await screen.findByRole("status")).textContent).toBe("Waiting");
  await waitFor(() => expect(held.opened).toHaveLength(2));
});

test("stops waiting after ten minutes, or when it is canceled", async () => {
  const { core } = slack(unlinked);
  render(<SlackLinks core={core} person={sam} />);
  await screen.findByRole("article");
  press("Link my Slack account");
  await screen.findByRole("dialog");
  await later(10 * 60_000 + 2_100);
  expect(screen.getByRole("alert").textContent).toBe(
    "It was not finished in the browser within ten minutes.",
  );

  press("Try again");
  await screen.findByRole("status");
  press("Cancel");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(
    screen.getByRole("button", { name: "Link my Slack account" }),
  ).toBeTruthy();
});

test("says that the browser did not open", async () => {
  const { core } = slack(unlinked, {
    openLink: () => Promise.reject(new Error("no browser")),
  });
  render(<SlackLinks core={core} person={sam} />);
  await screen.findByRole("article");
  press("Link my Slack account");
  expect((await screen.findByRole("alert")).textContent).toBe(
    "The browser didn’t open. Try opening it again.",
  );
});

test("ends the link only once the person said so", async () => {
  const { core, held } = slack({ ...unlinked, linked: true });
  render(<SlackLinks core={core} person={sam} />);
  expect(await screen.findByText("Linked")).toBeTruthy();
  const more = screen.getByRole("button", { name: "More about Seum’s Slack" });
  fireEvent.keyDown(more, { key: "Enter" });
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "End the link" }),
  );

  const dialog = await screen.findByRole("dialog", {
    name: "End the link to your Slack account?",
  });
  expect(
    within(dialog).getByText(
      "You will not be able to call bots from Slack. Work already started will finish.",
    ),
  ).toBeTruthy();
  expect(held.ended).toEqual([]);
  press("End the link");
  expect(
    await screen.findByRole("button", { name: "Link my Slack account" }),
  ).toBeTruthy();
  expect(held.ended).toEqual(["seum"]);
});

test("is in Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  const { core } = slack(unlinked);
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <SlackLinks core={core} person={sam} />
    </LanguageProvider>,
  );
  expect(
    await screen.findByText("Seum의 워크스페이스. 메시지를 받고 보냅니다."),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "내 Slack 계정 연결" }),
  ).toBeTruthy();
});

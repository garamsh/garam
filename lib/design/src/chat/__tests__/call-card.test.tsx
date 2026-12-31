// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { InboxCardRow } from "../../inbox/card";
import { ChatCard } from "../card/card";
import type { Card, CardPort } from "../card/port";

afterEach(cleanup);

const choices = (...picks: string[]) =>
  picks.map((pick) => ({ const: pick, title: "" }));

const call = (
  state: string,
  over: Partial<Card> = {},
  extra: Card["facts"] = [],
): Card => ({
  id: "c1",
  kind: "call",
  message: "",
  choices:
    state === "not_known"
      ? choices("send_again", "end_call")
      : state === "handing"
        ? []
        : choices("allow_once", "reject_once"),
  facts: [
    { name: "name", value: "Slack" },
    { name: "server", value: "https://slack.example/mcp" },
    { name: "tool", value: "post_message" },
    { name: "state", value: state },
    { name: "argument:channel", value: "#support" },
    { name: "argument:text", value: "All three\u202e answered." },
    ...extra,
  ],
  revision: "r1",
  state: "open",
  ...over,
});

const port = (over: Partial<CardPort> = {}): CardPort => ({
  say: (word, values) =>
    values ? `${word} ${Object.values(values).join("/")}` : word,
  time: () => "14:39",
  answer: vi.fn(() => new Promise<void>(() => {})),
  changed: () => false,
  why: String,
  ...over,
});

const draw = (card: Card, given = port()) => ({
  port: given,
  ...render(<ChatCard card={card} asker="Loa" port={given} />),
});

const buttons = () =>
  screen.queryAllByRole("button").map((one) => one.textContent);

test("shows where a call goes and every argument, hidden characters marked", () => {
  const { container } = draw(call("waiting"));
  screen.getByText("Slack: post_message");
  screen.getByText("https://slack.example/mcp");
  screen.getByText("#support");
  expect(container.querySelector("[data-hidden-mark]")?.textContent).toBe(
    "[U+202E]",
  );
  screen.getByText("card.send.hidden");
});

test("has Allow and Deny alone, and nothing that changes whether it asks", () => {
  const { port: given } = draw(call("waiting"));
  expect(buttons()).toEqual(["card.call.allow", "card.call.deny"]);
  fireEvent.click(screen.getByRole("button", { name: "card.call.deny" }));
  expect(given.answer).toHaveBeenCalledWith(expect.anything(), "r1", {
    action: "accept",
    pick: "reject_once",
  });
});

test("opens the settings where the app can", () => {
  const settings = vi.fn();
  draw(call("waiting"), port({ settings }));
  fireEvent.click(screen.getByRole("button", { name: "card.call.settings" }));
  expect(settings).toHaveBeenCalled();
});

test("says that it was not sent and keeps Allow", () => {
  draw(call("not_sent"));
  screen.getByText("card.call.notSent Slack");
  expect(buttons()).toEqual(["card.call.allow", "card.call.deny"]);
});

test("says that it is not known, with no words where none answered", () => {
  draw(call("not_known", {}, [{ name: "reason", value: "dial tcp: timeout" }]));
  screen.getByText("card.call.noAnswer Slack");
  expect(screen.queryByText("dial tcp: timeout")).toBeNull();
  expect(buttons()).toEqual(["card.call.again", "card.call.end"]);
});

test("shows the service's own words where it said that it failed", () => {
  draw(
    call("not_known", {}, [
      { name: "reason", value: "<b>half</b>" },
      { name: "failed", value: "true" },
    ]),
  );
  screen.getByText("card.call.failed Slack");
  screen.getByText("<b>half</b>");
});

test("offers no press while the call is made", () => {
  draw(call("handing"));
  screen.getByText("card.call.doing");
  expect(buttons()).toEqual([]);
});

test.each([
  ["allow_once", "card.call.allowed"],
  ["reject_once", "card.call.denied"],
  ["end_call", "card.call.givenUp"],
])("answered with %s keeps the table and says so", (pick, word) => {
  draw(
    call("done", {
      state: "answered",
      choices: [],
      answer: { action: "accept", pick, at: "2026-12-31T05:39:00Z" },
    }),
    port({ me: "Sam" }),
  );
  screen.getByText(word);
  screen.getByText("#support");
  screen.getByText("14:39");
  expect(screen.getByText(/Sam,/)).toBeTruthy();
  expect(buttons()).toEqual([]);
});

test.each([
  [false, "card.call.stopped"],
  [true, "card.call.expired"],
])("withdrawn, expired %s, says why nothing waits", (expired, word) => {
  draw(call("waiting", { state: "withdrawn", gone: true, expired }));
  screen.getByText(word);
  expect(buttons()).toEqual([]);
});

test("that is not told in facts asks for a newer app", () => {
  draw(call("waiting", { facts: [], message: "Loa asked to use Slack." }));
  screen.getByText("card.needsNewer");
  expect(buttons()).toEqual([]);
});

test("names what is called in its Inbox row", () => {
  render(
    <InboxCardRow
      contentLabel="Content from"
      card={call("waiting")}
      bot="Loa"
      more="more"
      avatar={null}
    />,
  );
  screen.getByText("Slack: post_message");
});

const asana = {
  name: "Asana",
  url: "https://asana.com",
  mark: "asana",
};
const notion = {
  name: "Notion",
  url: "https://notion.so",
  mark: "notion",
};

test.each([
  ["waiting", call("waiting", { contentFrom: [asana, notion] })],
  [
    "of another kind",
    call("waiting", { kind: "send", facts: [], contentFrom: [asana, notion] }),
  ],
])("names where the content came from, %s", (_, card) => {
  draw(card);
  screen.getByText("card.from");
  // A logo stands where its rules were read, and a name elsewhere.
  screen.getByRole("img", { name: "Asana" });
  expect(screen.getByRole("link", { name: "Notion" })).toBeTruthy();
});

test("leads to a service's address from its Inbox row without opening it", () => {
  const open = vi.fn();
  const openLink = vi.fn();
  render(
    <InboxCardRow
      contentLabel="Content from"
      openLink={openLink}
      open={open}
      card={call("waiting", { contentFrom: [asana] })}
      bot="Loa"
      more="more"
      avatar={null}
    />,
  );
  screen.getByText("Content from");
  fireEvent.click(screen.getByRole("link", { name: "Asana" }));
  expect(openLink).toHaveBeenCalledWith("https://asana.com");
  expect(open).not.toHaveBeenCalled();
});

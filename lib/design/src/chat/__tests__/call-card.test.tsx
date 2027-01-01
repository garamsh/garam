// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { afterEach, expect, test, vi } from "vitest";

import { InboxCardRow } from "../../inbox/card";
import { ChatCard } from "../card/card";
import { CALL_PICKS, type Card, type CardPort } from "../card/port";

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
      ? choices("send_again", "end")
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
  screen.getByText("card.call.doing Slack");
  expect(buttons()).toEqual([]);
});

test.each([
  ["allow_once", "card.call.allowed"],
  ["reject_once", "card.call.denied"],
  ["end", "card.call.givenUp"],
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

const hub = (path: string) =>
  readFileSync(resolve(__dirname, "../../../../..", path), "utf8");

test("presses with the values the hub takes", () => {
  const go = hub("lib/card/card.go");
  const value = (name: string) =>
    go.match(new RegExp(`\\b${name}\\s*=\\s*"([^"]*)"`))?.[1];
  expect(CALL_PICKS).toEqual({
    allow: value("AllowOnce"),
    deny: value("RejectOnce"),
    again: value("SendAgain"),
    end: value("EndCall"),
  });
});

test("an ended call whose arguments are gone says how it ended", () => {
  const facts = [{ name: "state", value: "done" }];
  draw(
    call("done", {
      state: "answered",
      facts,
      choices: [],
      answer: {
        action: "accept",
        pick: "allow_once",
        at: "2026-11-30T05:39:00Z",
      },
    }),
  );
  screen.getByText("card.call.allowed");
  expect(screen.queryByText("card.needsNewer")).toBeNull();
});

test.each([
  ["not_known", []],
  ["handing", []],
  ["not_sent", [{ name: "doubt", value: "true" }]],
])("ended while %s, is not said to have been refused", (state, extra) => {
  for (const expired of [false, true]) {
    draw(call(state, { state: "withdrawn", gone: true, expired }, extra));
    screen.getByText("card.call.unsure");
    expect(screen.queryByText("card.call.expired")).toBeNull();
    expect(screen.queryByText("card.call.stopped")).toBeNull();
    cleanup();
  }
});

test("shows why it was not sent, as words that are not garam's", () => {
  draw(call("not_sent", {}, [{ name: "reason", value: "keyring locked" }]));
  screen.getByText("card.call.reason");
  expect(screen.getByText("keyring locked").closest("blockquote")).toBeTruthy();
});

test("names the service whose answer it quotes", () => {
  draw(
    call("not_known", {}, [
      { name: "reason", value: "card.call.allowed" },
      { name: "failed", value: "true" },
    ]),
  );
  screen.getByText("card.call.answer Slack");
  expect(
    screen.getByText("card.call.allowed").closest("blockquote"),
  ).toBeTruthy();
});

test("tells apart texts, values that are none, and nothing to see", () => {
  draw(
    call("waiting", {}, [
      { name: "argument:a", value: "null" },
      { name: "json:b", value: "null" },
      { name: "argument:c", value: "" },
      { name: "argument:d", value: "  \n" },
      { name: "argument:", value: "x" },
      { name: "argument:argument:e", value: "y" },
      { name: "argument:state", value: "done" },
    ]),
  );
  const [text, other] = screen
    .getAllByText("null")
    .map((one) => one.closest("dd"));
  expect(text?.className).not.toContain("font-mono");
  expect(other?.className).toContain("font-mono");
  expect(screen.getAllByText("card.call.empty")).toHaveLength(2);
  screen.getByText("card.call.spaces");
  screen.getByText("argument:e");
  // An argument's name is none of the call's own facts.
  expect(buttons()).toEqual(["card.call.allow", "card.call.deny"]);
});

test("draws a call with no arguments", () => {
  const card = call("waiting");
  draw({
    ...card,
    facts: card.facts.filter((fact) => !fact.name.startsWith("argument:")),
  });
  screen.getByText("Slack: post_message");
  expect(buttons()).toHaveLength(2);
});

test("leads nowhere but to the web", () => {
  draw(
    call("waiting", {
      contentFrom: [
        { name: "Script", url: "javascript:alert(1)", mark: "asana" },
        { name: "Plain", url: "http://plain.example", mark: "" },
        { name: "Web", url: "https://web.example", mark: "" },
      ],
    }),
  );
  screen.getByText("Script");
  screen.getByText("Plain");
  expect(screen.getAllByRole("link").map((one) => one.textContent)).toEqual([
    "Web",
  ]);
});

test("reads out what a press led to, and nothing before one", () => {
  const given = port();
  const { rerender } = draw(call("waiting"), given);
  const status = screen.getByRole("status");
  expect(status.textContent).toBe("");
  fireEvent.click(screen.getByRole("button", { name: "card.call.allow" }));
  rerender(
    <ChatCard
      card={call("not_sent", { revision: "r2" })}
      asker="Loa"
      port={given}
    />,
  );
  // The same region, which a screen reader is already listening to.
  expect(status.textContent).toBe("card.call.notSent Slack");
});

test.each<[string, Card]>([
  [
    "the tool's name",
    call("waiting", {
      facts: [
        { name: "name", value: "Slack" },
        { name: "tool", value: "post\u200b_message" },
        { name: "state", value: "waiting" },
      ],
    }),
  ],
  [
    "the server's address",
    call("waiting", {
      facts: [
        { name: "name", value: "Slack" },
        { name: "tool", value: "post_message" },
        { name: "server", value: "https://slack\u200b.example/mcp" },
        { name: "state", value: "waiting" },
      ],
    }),
  ],
  [
    "the words a failure left",
    call("not_sent", {
      facts: [
        { name: "name", value: "Slack" },
        { name: "state", value: "not_sent" },
        { name: "tool", value: "post_message" },
        { name: "reason", value: "no\u{e0041} channel" },
      ],
    }),
  ],
])("says above the card that %s holds a hidden character", (_, card) => {
  const { container } = draw(card);
  screen.getByText("card.send.hidden");
  expect(container.textContent).toMatch(/\[U\+(200B|E0041)\]/);
});

test("says the line before what it is about", () => {
  draw(call("waiting"));
  const line = screen.getByText("card.send.hidden");
  expect(
    line.compareDocumentPosition(screen.getByText("#support")) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

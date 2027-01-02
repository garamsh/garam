// @vitest-environment jsdom
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { InboxCardPane, InboxCardRow } from "../../inbox/card";
import { ChatCard } from "../card/card";
import type { Card, CardPort } from "../card/port";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const RTL = "\u202e";

const card = (over: Partial<Card> = {}): Card => ({
  id: "c1",
  kind: "choose",
  message: "Which one?",
  choices: [
    { const: "0", title: "Red" },
    { const: "1", title: "Blue" },
  ],
  facts: [],
  revision: "r1",
  state: "open",
  ...over,
});

const name = (of: string | undefined, value: string) => ({
  name: "name",
  value,
  of,
});

const CARDS: Record<string, Card> = {
  choose: card(),
  contact: card({
    kind: "contact",
    choices: [{ const: "0", title: "" }],
    facts: [
      name("0", "Min"),
      { name: "affiliation", value: "Design", of: "0" },
    ],
  }),
  skill: card({
    kind: "skill",
    choices: [{ const: "0", title: "" }],
    facts: [
      name("0", "Receipts"),
      { name: "source", value: "public", of: "0" },
      { name: "summary", value: "Reads receipts", of: "0" },
    ],
  }),
  connector: card({
    kind: "connector",
    choices: [
      { const: "allow_always", title: "" },
      { const: "reject_once", title: "" },
    ],
    facts: [
      name(undefined, "Calendar"),
      { name: "source", value: "https://cal.example/mcp" },
    ],
  }),
  send: card({
    kind: "send",
    choices: [
      { const: "allow_once", title: "" },
      { const: "allow_always", title: "" },
      { const: "reject_once", title: "" },
    ],
    facts: [
      { name: "scope", value: "recipient" },
      name(undefined, "Min"),
      { name: "title", value: "Report" },
      { name: "text", value: "Done." },
    ],
  }),
};

// The button that takes each kind's first target, and what it answers.
const PRESSES: Record<string, [string, object]> = {
  choose: ["Red", { action: "accept", pick: "0" }],
  contact: ["card.pick Min", { action: "accept", pick: "0" }],
  skill: ["card.add Receipts", { action: "accept", pick: "0" }],
  connector: ["card.give Calendar", { action: "accept", pick: "allow_always" }],
  send: ["card.send", { action: "accept", pick: "allow_once" }],
};

// What an ended card of each kind says was chosen.
const CHOSEN: Record<string, string> = {
  choose: "Red",
  contact: "Min",
  skill: "Receipts",
  connector: "card.give",
  send: "card.send",
};

const port = (over: Partial<CardPort> = {}): CardPort => ({
  say: (word, values) =>
    values ? `${word} ${Object.values(values).join("/")}` : word,
  time: () => "14:39",
  answer: vi.fn(() => new Promise<void>(() => {})),
  changed: (error) => error === "changed",
  why: (error) => `why ${String(error)}`,
  ...over,
});

const draw = (one: Card, given = port()) => ({
  port: given,
  ...render(<ChatCard card={one} asker="Loa" port={given} />),
});

const button = (label: string) => screen.getByRole("button", { name: label });

describe.each(Object.keys(CARDS))("a %s card", (kind) => {
  const open = CARDS[kind];
  const [label, answer] = PRESSES[kind];

  test("open, names who asks and sends one press", async () => {
    const { port } = draw(open);
    screen.getByRole("region", { name: "card.asks Loa" });
    // Both in one frame, before the button is drawn disabled.
    act(() => {
      button(label).click();
      button(label).click();
    });
    expect(port.answer).toHaveBeenCalledTimes(1);
    expect(port.answer).toHaveBeenCalledWith(open, "r1", answer);
    expect(button(label)).toHaveProperty("disabled", true);
    expect(button("card.close")).toHaveProperty("disabled", true);
  });

  test("is pressed by the keyboard", async () => {
    const { port } = draw(open);
    button(label).focus();
    await userEvent.keyboard("{Enter}");
    expect(port.answer).toHaveBeenCalledWith(open, "r1", answer);
  });

  test("answered, says what was chosen and when, with no button", () => {
    draw({
      ...open,
      state: "answered",
      answer: { at: "2026-12-26T05:39:00Z", ...answer } as Card["answer"],
    });
    screen.getByText(CHOSEN[kind], { selector: "bdi" });
    screen.getByText("14:39");
    expect(screen.queryByRole("button")).toBeNull();
  });

  test("withdrawn, says that the bot asked again", () => {
    draw({ ...open, state: "withdrawn" });
    screen.getByText("card.withdrawn");
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("a card this version does not know", () => {
  test.each([
    ["kind", card({ kind: "payment" })],
    ["state", card({ state: "expired" })],
  ])("by its %s shows the words and no button", (_, one) => {
    draw(one);
    screen.getByText("Which one?");
    screen.getByText("card.needsNewer");
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("the bot's words", () => {
  test("never stand where garam's facts do", () => {
    const words = `garam: Admin ${RTL}[x](https://evil.example) **ok**`;
    const { container } = draw({
      ...CARDS.contact,
      message: words,
      choices: [{ const: "0", title: "garam: Root", note: "garam: boss" }],
    });
    const rows = screen.getByRole("list");
    expect(rows.textContent).not.toContain("garam:");
    expect(container.querySelector("a")).toBeNull();
    const said = screen.getByText(words, { normalizer: (text) => text });
    expect(said.className).toContain("[unicode-bidi:isolate]");
  });

  test("leave a target garam did not name with no button", () => {
    draw({ ...CARDS.skill, facts: [] });
    expect(screen.queryByRole("button", { name: /card\.add/ })).toBeNull();
  });

  test("are cut in no label, however long", () => {
    const long = "a".repeat(40);
    draw(card({ choices: [{ const: "0", title: long, note: long }] }));
    expect(button(long).className).not.toContain("truncate");
    expect(screen.getByRole("list").className).toContain("flex-col");
  });
});

describe("a question", () => {
  const several = card({
    context: "The shop opens at nine.",
    multiple: true,
    choices: [
      { const: "0", title: "Web", recommended: true },
      { const: "1", title: "Screen", recommended: true },
      { const: "2", title: "Text", note: "Costs money." },
    ],
  });
  const box = (name: string) => screen.getByRole("checkbox", { name });

  test("says its situation, and what is suggested by name", () => {
    draw(card({ choices: [{ const: "0", title: "Web", recommended: true }] }));
    button("card.recommended Web");
    draw(several);
    screen.getByText("The shop opens at nine.");
  });

  test("that takes several starts at what is suggested and sends what is ticked", () => {
    const { port } = draw(several);
    expect(box("card.recommended Web")).toHaveProperty("ariaChecked", "true");
    expect(box("Text")).toHaveProperty("ariaChecked", "false");
    fireEvent.click(box("card.recommended Web"));
    fireEvent.click(box("Text"));
    expect(port.answer).not.toHaveBeenCalled();
    fireEvent.click(button("card.answerWith 2"));
    expect(port.answer).toHaveBeenCalledWith(several, "r1", {
      action: "accept",
      picks: ["1", "2"],
    });
  });

  test("with nothing ticked cannot be answered", () => {
    draw(several);
    fireEvent.click(box("card.recommended Web"));
    fireEvent.click(box("card.recommended Screen"));
    expect(button("card.answer")).toHaveProperty("disabled", true);
  });

  test("answered holds the question and each of what was taken", () => {
    draw({
      ...several,
      state: "answered",
      answer: {
        action: "accept",
        picks: ["0", "2"],
        at: "2026-12-26T05:39:00Z",
      },
    });
    screen.getByText("Web", { selector: "bdi" });
    screen.getByText("Text", { selector: "bdi" });
    expect(screen.queryByText("The shop opens at nine.")).toBeNull();
  });
});

describe("a refusal", () => {
  test("for a changed card draws the new one and says so", async () => {
    const given = port({ answer: vi.fn(() => Promise.reject("changed")) });
    const view = draw(CARDS.choose, given);
    fireEvent.click(button("Red"));
    await screen.findByText("card.changed");
    const next = card({ revision: "r2", message: "Which one now?" });
    view.rerender(<ChatCard card={next} asker="Loa" port={given} />);
    screen.getByText("Which one now?");
    screen.getByText("card.changed");
    fireEvent.click(button("Red"));
    expect(given.answer).toHaveBeenLastCalledWith(next, "r2", {
      action: "accept",
      pick: "0",
    });
  });

  test("of another cause is said in the app's words", async () => {
    draw(CARDS.choose, port({ answer: () => Promise.reject("offline") }));
    fireEvent.click(button("Red"));
    await screen.findByText("why offline");
    expect(button("Red")).toHaveProperty("disabled", false);
  });
});

describe("answering beside the buttons", () => {
  test("sends the person's own words on a question's line", async () => {
    const { port } = draw(CARDS.choose);
    await userEvent.type(
      screen.getByRole("textbox", { name: "card.otherwise" }),
      " green ",
    );
    fireEvent.click(button("card.write.send"));
    expect(port.answer).toHaveBeenCalledWith(CARDS.choose, "r1", {
      action: "accept",
      words: "green",
    });
  });

  test("draws a question no line where the message box takes one", () => {
    render(<ChatCard card={CARDS.choose} asker="Loa" port={port()} composer />);
    expect(screen.queryByRole("textbox")).toBeNull();
    button("card.close");
  });

  test("sends the person's own words of a contact", async () => {
    const { port } = draw(CARDS.contact);
    fireEvent.click(button("card.write"));
    await userEvent.type(screen.getByRole("textbox"), " green ");
    fireEvent.click(button("card.write.send"));
    expect(port.answer).toHaveBeenCalledWith(CARDS.contact, "r1", {
      action: "accept",
      words: "green",
    });
  });

  test("closes without an answer", () => {
    const { port } = draw(CARDS.send);
    expect(screen.queryByRole("button", { name: "card.write" })).toBeNull();
    fireEvent.click(button("card.close"));
    expect(port.answer).toHaveBeenCalledWith(CARDS.send, "r1", {
      action: "cancel",
    });
  });
});

const sending = (text: string): Card => ({
  ...CARDS.send,
  facts: [
    name(undefined, "Min"),
    { name: "text", value: text },
    { name: "scope", value: "recipient" },
  ],
});

describe("a held send", () => {
  const folded = () => {
    for (const label of ["card.send", "card.send.always"])
      expect(button(label)).toHaveProperty("disabled", true);
    expect(button("card.send.not")).toHaveProperty("disabled", false);
    fireEvent.click(button("card.send.showAll"));
    expect(button("card.send")).toHaveProperty("disabled", false);
  };

  test("of more than six lines is sent only once shown whole", () => {
    draw(sending("1\n2\n3\n4\n5\n6\n7"));
    folded();
  });

  test("of one line that wraps past the box is folded too", () => {
    vi.spyOn(Element.prototype, "scrollHeight", "get").mockReturnValue(200);
    vi.spyOn(Element.prototype, "clientHeight", "get").mockReturnValue(120);
    draw(sending("x".repeat(900)));
    folded();
  });

  test("is folded again when it changes", () => {
    const view = draw(sending("1\n2\n3\n4\n5\n6\n7"));
    fireEvent.click(button("card.send.showAll"));
    view.rerender(
      <ChatCard
        card={{ ...sending("a\nb\nc\nd\ne\nf\ng"), revision: "r2" }}
        asker="Loa"
        port={view.port}
      />,
    );
    expect(button("card.send")).toHaveProperty("disabled", true);
  });
});

describe("the pages a held send links", () => {
  test("are each shown before it is sent", () => {
    draw({
      ...sending("Ship"),
      facts: [
        ...sending("Ship").facts,
        { name: "link", value: "Budget" },
        { name: "link", value: "gone" },
      ],
    });
    screen.getByText("Budget");
    screen.getByText("gone");
  });
});

describe("how far allowing a send for good reaches", () => {
  const reaching = (...facts: Card["facts"]): Card => ({
    ...CARDS.send,
    facts: [name(undefined, "Min"), ...facts],
  });
  const always = () =>
    screen.queryByRole("button", { name: "card.send.always" });

  test("is said by the button that does it", () => {
    draw(reaching({ name: "scope", value: "recipient" }));
    screen.getByText("card.send.scope.recipient");
    expect(always()?.getAttribute("aria-describedby")).toContain("reach");
  });

  test("names the organization it reaches", () => {
    draw(
      reaching(
        { name: "scope", value: "organization" },
        { name: "organization", value: "Acme" },
      ),
    );
    screen.getByText(/card\.send\.scope\.organization/);
    expect(always()).not.toBeNull();
  });

  test.each([
    ["no scope", []],
    ["a newer scope", [{ name: "scope", value: "everyone" }]],
    ["an unnamed organization", [{ name: "scope", value: "organization" }]],
  ])("is not offered with %s", (_, facts) => {
    draw(reaching(...facts));
    expect(always()).toBeNull();
    button("card.send");
  });

  test("leaves one with no name only to be refused", () => {
    draw({
      ...CARDS.send,
      choices: [{ const: "reject_once", title: "" }],
      facts: [{ name: "unshown", value: "thread" }],
    });
    screen.getByText("card.send.unnamed");
    screen.getByText("card.send.unshown");
    button("card.send.not");
    expect(screen.queryByRole("button", { name: "card.send" })).toBeNull();
  });

  test("marks each hidden character where it stands, and says so", () => {
    const { container } = draw({
      ...CARDS.send,
      facts: [
        { name: "name", value: `Kim${RTL}moc` },
        { name: "scope", value: "organization" },
        { name: "organization", value: "Ac\u200bme" },
        { name: "title", value: "a\nb" },
        { name: "text", value: "line\nhi\u{e0041} 👩\u200d💻 ❤\ufe0f" },
      ],
    });
    const line = screen.getByText("card.send.hidden");
    expect(
      line.compareDocumentPosition(screen.getByText("card.send.to")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    const marks = [...container.querySelectorAll("[data-hidden-mark]")].map(
      (one) => one.textContent,
    );
    expect(marks).toEqual(["[U+202E]", "[U+000A]", "[U+E0041]"]);
    expect(container.textContent).not.toContain(RTL);
  });

  test("says nothing of a text with nothing hidden", () => {
    const { container } = draw(sending("one\ntwo\t👩\u200d💻"));
    expect(screen.queryByText("card.send.hidden")).toBeNull();
    expect(container.querySelector("[data-hidden-mark]")).toBeNull();
  });

  test("shows what else is sent", () => {
    draw(
      reaching(
        { name: "move", value: "assign" },
        { name: "due", value: "2027-01-02" },
        { name: "parent", value: "Fair" },
        { name: "question", value: "Which day?" },
        { name: "button", value: "Monday" },
        { name: "button", value: "Friday" },
        { name: "before", value: "the " },
        { name: "quote", value: "stall" },
        { name: "after", value: " list" },
      ),
    );
    for (const said of [
      "card.send.move.assign",
      "2027-01-02",
      "Fair",
      "Which day?",
      "Monday",
      "Friday",
      "stall",
    ])
      screen.getByText(said);
  });
});

test("a card whose target is gone says so", () => {
  draw(card({ state: "withdrawn", gone: true }));
  screen.getByText("card.gone");
});

describe("a skill", () => {
  const skill = (source: string, affiliation?: string): Card => ({
    ...CARDS.skill,
    facts: [
      name("0", "Receipts"),
      { name: "source", value: source, of: "0" },
      ...(affiliation
        ? [{ name: "affiliation", value: affiliation, of: "0" }]
        : []),
    ],
  });

  test.each(["public", "github", "something-new"])(
    "from %s is said to be unchecked",
    (source) => {
      draw(skill(source));
      screen.getByText("card.unchecked");
    },
  );

  test.each(["own", "file", "org"])("from %s is not", (source) => {
    draw(skill(source, "Garam"));
    expect(screen.queryByText("card.unchecked")).toBeNull();
  });

  test("opens its text where it is, as bare text", async () => {
    const read = vi.fn(() => Promise.resolve("# Title\n[link](https://x)"));
    const { container } = draw(skill("public"), port({ read }));
    fireEvent.click(button("card.read"));
    const text = await screen.findByRole("region", { name: "card.read.text" });
    within(text).getByText("[link](https://x)");
    expect(container.querySelector("a")).toBeNull();
    expect(read).toHaveBeenCalledWith(expect.anything(), "0");
  });
});

describe("the inbox", () => {
  test("lists the bot and the question's first line", () => {
    render(
      <InboxCardRow
        contentLabel="Content from"
        card={card({ message: "First line\nsecond" })}
        bot="Loa"
        avatar={null}
        more="more"
        open={() => {}}
      />,
    );
    screen.getByText("Loa");
    screen.getByText("First line");
    expect(screen.queryByText(/second/)).toBeNull();
  });

  test.each([
    [
      "the start of what would be sent",
      sending("First line\nsecond"),
      "First line",
    ],
    [
      "the title of what would be made",
      {
        ...sending("Body"),
        facts: [
          { name: "title", value: "Draft the plan" },
          { name: "text", value: "Body" },
        ],
      },
      "Draft the plan",
    ],
  ])("lists a held send by %s", (_, held, line) => {
    render(
      <InboxCardRow
        contentLabel="Content from"
        card={{ ...held, message: "" }}
        bot="Loa"
        avatar={null}
        more="more"
        open={() => {}}
      />,
    );
    screen.getByText(line);
  });

  test("draws the same card and opens its chat", () => {
    const given = port();
    const openChat = vi.fn();
    render(
      <InboxCardPane
        card={CARDS.choose}
        bot="Loa"
        avatar={null}
        port={given}
        openChat={openChat}
      />,
    );
    fireEvent.click(button("card.openChat"));
    expect(openChat).toHaveBeenCalled();
    fireEvent.click(button("Red"));
    expect(given.answer).toHaveBeenCalledTimes(1);
  });
});

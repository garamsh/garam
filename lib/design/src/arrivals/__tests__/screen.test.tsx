import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { forgetHeld, HeldFor } from "../../hooks/use-held";

import { type ArrivalsEnv, ArrivalsProvider } from "../env";
import type { InboxRead, InboxRow, LinkPreview } from "../model";
import type { InboxPort, Message, Reached, Recipient } from "../port";
import { read, row, sender } from "../testing";
import { laterTime } from "../marks";
import { InboxScreen } from "../screen";

const env: ArrivalsEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  when: (at) => at.slice(11, 16),
  why: (error) => (error as Error).message,
  open: vi.fn(),
  openLink: vi.fn(),
};

const question = row({
  id: "q",
  link: "task",
  kind: "task",
  what: "question",
  title: "Two minutes?",
  from: sender("Jin", true),
  turn: true,
  reply: "answer",
  opens: "task",
  ask: {
    buttons: [
      { label: "Two", kind: "primary" },
      { label: "Thirty", kind: "default" },
    ],
  },
});

function show(
  rows: readonly InboxRow[],
  over: Partial<InboxPort> = {},
  done: Partial<InboxRead> = {},
  drawn: Partial<ArrivalsEnv> = {},
) {
  const port: InboxPort = {
    read: vi.fn(async (query) =>
      query.done ? read(done) : read({ rows, yours: 1 }),
    ),
    documents: vi.fn(async (): Promise<LinkPreview[]> => []),
    answer: vi.fn(async () => {}),
    reply: vi.fn(async () => {}),
    finish: vi.fn(async () => {}),
    mark: vi.fn(async () => {}),
    ...over,
  };
  // Held under an account, as in the apps, so that what is written
  // outlives its window.
  render(
    <HeldFor account="me">
      <ArrivalsProvider env={{ ...env, ...drawn }}>
        <InboxScreen port={port} />
      </ArrivalsProvider>
    </HeldFor>,
  );
  return port;
}

const line = (name: RegExp) => screen.findByRole("button", { name });
const pane = () =>
  within(screen.getByRole("region", { name: "arrivals.opened" }));

describe("InboxScreen", () => {
  afterEach(() => forgetHeld());

  it("keeps spam at the very end, closed, and no news of anybody", async () => {
    const one = row({
      id: "s1",
      link: "spam1",
      kind: "mail",
      what: "email",
      title: "You won",
      from: { ...sender("Win"), outside: true },
    });
    const spam = vi.fn(async () => [one]);
    const port = show(
      [question],
      { spam },
      { rows: [row({ id: "d", link: "d", title: "Was done", done: true })] },
    );
    const fold = await line(/arrivals.spam.*arrivals.showSpam 1/);
    expect(fold.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByText("You won")).toBeNull();
    const buttons = screen.getAllByRole("button");
    expect(buttons[buttons.length - 1]).toBe(fold);
    const user = userEvent.setup();
    await user.click(fold);
    expect(fold.textContent).toContain("arrivals.hideSpam");
    const listed = screen.getByRole("list", { name: "arrivals.spam" });
    // It is opened, and neither marked nor put away.
    expect(within(listed).getAllByRole("button")).toHaveLength(1);
    await user.click(within(listed).getByRole("button"));
    expect(pane().getByRole("heading").textContent).toBe("You won");
    expect(port.mark).not.toHaveBeenCalled();
    await user.click(fold);
    expect(screen.queryByRole("list", { name: "arrivals.spam" })).toBeNull();
  });

  it("lists spam where nothing else came", async () => {
    show([], {
      spam: async () => [row({ id: "s", link: "s", title: "You won" })],
    });
    expect(await line(/arrivals.showSpam 1/)).toBeTruthy();
    expect(screen.queryByText("arrivals.empty")).toBeNull();
  });

  it("lists the spam of the organization that is chosen", async () => {
    const space = (id: string) => ({ id, name: id });
    show([], {
      read: async () =>
        read({
          orgs: [
            { ...space("seum"), yours: 0 },
            { ...space("hanbit"), yours: 0 },
          ],
        }),
      spam: async () => [
        row({ id: "a", link: "a", title: "Of seum", space: space("seum") }),
        row({ id: "b", link: "b", title: "Of hanbit", space: space("hanbit") }),
      ],
    });
    const user = userEvent.setup();
    await user.click(await line(/arrivals.showSpam 2/));
    await user.click(await line(/^(. ?)?hanbit$/));
    expect(await line(/Of hanbit/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Of seum/ })).toBeNull();
  });

  it("reads spam again once a line was answered", async () => {
    const spam = vi.fn(async () => [
      row({ id: "s", link: "s", title: "You won", what: "email" }),
    ]);
    const body = (_: InboxRow, answered: () => void) => (
      <button onClick={answered}>not spam</button>
    );
    show([], { spam }, {}, { body });
    const user = userEvent.setup();
    await user.click(await line(/arrivals.showSpam 1/));
    await user.click(await line(/You won/));
    expect(spam).toHaveBeenCalledTimes(1);
    await user.click(pane().getByRole("button", { name: "not spam" }));
    expect(spam).toHaveBeenCalledTimes(2);
  });

  it("says that nothing came beside more to be read, and not beside spam", async () => {
    const more = { read: async () => read({ more: "after" }) };
    let came = (_: InboxRow[]) => {};
    const spam = () =>
      new Promise<InboxRow[]>((done) => {
        came = done;
      });
    show([], { ...more, spam });
    expect(await screen.findByText("arrivals.empty")).toBeTruthy();
    came([row({ id: "s", link: "s", title: "You won" })]);
    await line(/arrivals.showSpam 1/);
    expect(screen.queryByText("arrivals.empty")).toBeNull();
  });

  it("reads spam once what came is read", async () => {
    const ends: (() => void)[] = [];
    const spam = vi.fn(async () => []);
    show([], {
      spam,
      read: () =>
        new Promise<InboxRead>((done) => ends.push(() => done(read()))),
    });
    await act(async () => {});
    expect(spam).not.toHaveBeenCalled();
    await act(async () => ends.forEach((end) => end()));
    expect(spam).toHaveBeenCalledTimes(1);
  });

  it("reads spam where what came could not be read", async () => {
    const spam = vi.fn(async () => []);
    show([], {
      spam,
      read: async () => {
        throw new Error("no connection");
      },
    });
    await waitFor(() => expect(spam).toHaveBeenCalledTimes(1));
  });

  it("drops a read of spam that answers after a newer one", async () => {
    const ends: ((rows: InboxRow[]) => void)[] = [];
    const spam = () => new Promise<InboxRow[]>((done) => ends.push(done));
    const email = row({ id: "e", link: "thread", title: "An order" });
    const body = (_: InboxRow, answered: () => void) => (
      <button onClick={answered}>not spam</button>
    );
    show([email], { spam }, {}, { body });
    const user = userEvent.setup();
    await user.click(await line(/An order/));
    await user.click(pane().getByRole("button", { name: "not spam" }));
    expect(ends).toHaveLength(2);
    await act(async () => ends[1]!([]));
    await act(async () =>
      ends[0]!([row({ id: "s", link: "s", title: "You won" })]),
    );
    expect(screen.queryByText(/arrivals.showSpam/)).toBeNull();
  });

  it("is as it was where the spam folder is not read", async () => {
    const spam = vi.fn(async () => {
      throw new Error("no connection");
    });
    show([], { spam });
    expect(await screen.findByText("arrivals.empty")).toBeTruthy();
    expect(spam).toHaveBeenCalled();
    expect(screen.queryByText("no connection")).toBeNull();
  });

  it("leaves what the app draws of a row to it alone", async () => {
    const email = row({
      id: "e",
      link: "thread",
      kind: "mail",
      what: "email",
      title: "An order",
      line: "its first line",
      from: { ...sender("Kim"), outside: true },
    });
    const body = vi.fn((of: InboxRow) =>
      of.what === "email" ? <p>the whole thread</p> : undefined,
    );
    const thread = vi.fn(async () => []);
    const port = show([email, question], { thread }, {}, { body });
    const user = userEvent.setup();
    await user.click(await line(/An order.*Kim.*arrivals.outside/));
    expect(pane().getByText("the whole thread")).toBeTruthy();
    expect(pane().getByText("arrivals.outside")).toBeTruthy();
    expect(pane().queryByText("its first line")).toBeNull();
    expect(pane().queryByRole("heading")).toBeNull();
    expect(thread).not.toHaveBeenCalled();
    expect(port.documents).not.toHaveBeenCalled();
    // Of any other row the screen draws all.
    await user.click(await line(/Two minutes\?/));
    expect(pane().getByRole("heading").textContent).toBe("Two minutes?");
    expect(pane().queryByText("arrivals.outside")).toBeNull();
  });

  it("marks a row nobody is named as sending with its organization", async () => {
    show([
      row({
        id: "s",
        link: "seat",
        what: "seat",
        title: "Support desk",
        space: { id: "dba2", name: "Acme" },
        turn: true,
      }),
    ]);

    const listed = await line(/Support desk/);

    // Its mark stands where a face would, and again beside its name.
    expect(within(listed).getAllByText("A")).toHaveLength(2);
  });

  it("opens a message as the exchange it is one of", async () => {
    const mail = row({
      id: "m",
      link: "mail",
      kind: "mail",
      what: "mail",
      title: "The date is set",
      from: sender("Yuna"),
      reply: "mail",
    });
    const said = [
      { id: "1", from: sender("Sam"), at: mail.at, text: "Which day?" },
      {
        id: "2",
        from: sender("Yuna"),
        at: mail.at,
        text: "The sixth",
        mark: "Unknown",
        folded: true,
      },
    ];
    const thread = vi.fn(async () => said);
    const port = show([mail], { thread });
    const user = userEvent.setup();
    await user.click(await line(/The date is set/));
    expect(await pane().findByText("Which day?")).toBeTruthy();
    expect(pane().queryByRole("heading")).toBeNull();
    // What a stranger wrote waits to be asked for.
    expect(pane().getByText("The sixth").closest("details")?.open).toBe(false);
    expect(pane().getByText("Unknown")).toBeTruthy();

    const reads = thread.mock.calls.length;
    await user.type(pane().getByRole("textbox"), "Good{Enter}");
    expect(port.reply).toHaveBeenCalledOnce();
    await waitFor(() =>
      expect(thread.mock.calls.length).toBeGreaterThan(reads),
    );
  });

  it("writes a new message to one it reaches, once", async () => {
    const send = vi.fn(async () => {});
    show([], {
      compose: {
        recipients: async () => ({
          list: [sender("Kai", true), sender("Yuna")],
        }),
        send,
      },
    });
    const user = userEvent.setup();
    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    const submit = window.getByRole("button", {
      name: "arrivals.new.send",
    });
    await user.type(
      window.getByRole("textbox", { name: "arrivals.new.text" }),
      "Sort the questions",
    );
    expect(submit).toHaveProperty("disabled", true);

    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    await user.click(await screen.findByRole("option", { name: /Kai/ }));

    await user.click(submit);
    expect(send).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: "Kai" }),
      "Sort the questions",
      expect.any(String),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("keeps what was written where the send fails", async () => {
    show([], {
      compose: {
        recipients: async () => ({ list: [sender("Kai", true)] }),
        send: async () => {
          throw new Error("not sent");
        },
      },
    });
    const user = userEvent.setup();
    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    await user.click(await screen.findByRole("option", { name: /Kai/ }));
    const text = window.getByRole("textbox", { name: "arrivals.new.text" });
    await user.type(text, "Later{Enter}");
    expect(await window.findByRole("alert")).toHaveProperty(
      "textContent",
      "not sent",
    );
    expect(text).toHaveProperty("value", "Later");
  });

  it("finds whom to write to by any part of a name", async () => {
    const seo = { ...sender("Seo"), org: "acme" };
    const recipients = vi.fn(async (query: string) => ({
      list:
        query === "" ? [seo, sender("Kai", true)] : query === "e" ? [seo] : [],
    }));
    show([], { compose: { recipients, send: async () => {} } });
    const user = userEvent.setup();
    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    const find = await screen.findByPlaceholderText("arrivals.new.find");
    await user.type(find, "e");
    await waitFor(() =>
      expect(screen.queryByRole("option", { name: /Kai/ })).toBeNull(),
    );
    expect(screen.getByRole("option", { name: /Seo/ })).toBeTruthy();
    await user.type(find, "zz");
    expect(await screen.findByText("arrivals.new.noName")).toBeTruthy();
    expect(recipients).toHaveBeenLastCalledWith("ezz", expect.any(Function));
  });

  it("sends the same message again under the same ID", async () => {
    const send = vi.fn<(...args: unknown[]) => Promise<void>>(async () => {
      throw new Error("not sent");
    });
    const seo = { ...sender("Seo"), org: "acme" };
    show([], {
      compose: { recipients: async () => ({ list: [seo] }), send },
    });
    const user = userEvent.setup();
    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    await user.click(await screen.findByRole("option", { name: /Seo/ }));
    const text = window.getByRole("textbox", { name: "arrivals.new.text" });
    await user.type(text, "Later{Enter}");
    await window.findByRole("alert");
    await user.type(text, "{Enter}");
    await user.type(text, "!{Enter}");
    const ids = send.mock.calls.map((call) => call[2]);
    expect(ids).toHaveLength(3);
    expect(ids[1]).toBe(ids[0]);
    expect(ids[2]).not.toBe(ids[1]);
  });

  const message = row({
    id: "d",
    link: "talk",
    kind: "mail",
    what: "mail",
    title: "The date is set",
    from: sender("Yuna"),
    reply: "mail",
  });

  it("writes a reply over several lines and sends it whole", async () => {
    const port = show([message], {
      thread: async () => [
        {
          id: "1",
          from: sender("Yuna"),
          at: message.at,
          text: "**as written**",
          plain: true,
        },
      ],
    });
    const user = userEvent.setup();
    await user.click(await line(/The date is set/));
    expect(await pane().findByText("**as written**")).toBeTruthy();
    const send = () =>
      pane().queryByRole("button", { name: "arrivals.reply.send" });
    expect(send()).toBeNull();
    const box = pane().getByRole("textbox");
    await user.type(box, "One{Shift>}{Enter}{/Shift}two");
    expect(port.reply).not.toHaveBeenCalled();
    await user.click(send()!);
    expect(port.reply).toHaveBeenCalledWith(
      message,
      "One\ntwo",
      expect.any(String),
    );
    // The box stays for the next one.
    await waitFor(() => expect(box).toHaveProperty("value", ""));
    expect(box).toHaveProperty("disabled", false);
  });

  it("offers no reply to one who can no longer be written to", async () => {
    show([{ ...message, reply: "none", closed: "person" }], {
      thread: async () => [],
    });
    await userEvent.click(await line(/The date is set/));
    expect(await pane().findByText("arrivals.reply.closed")).toBeTruthy();
    expect(pane().queryByRole("textbox")).toBeNull();
  });

  it("opens a line and sends one of its answers once", async () => {
    let finish = () => {};
    const port = show([question], {
      answer: vi.fn(
        () => new Promise<void>((resolve) => (finish = () => resolve())),
      ),
    });
    await userEvent.click(await line(/Two minutes/));
    await userEvent.click(pane().getByRole("button", { name: "Two" }));
    expect(port.answer).toHaveBeenCalledWith(question, { button: 0 });
    expect(pane().getByRole("button", { name: "Two" })).toBeDisabled();
    expect(pane().getByRole("button", { name: "Thirty" })).toBeDisabled();
    await act(async () => finish());
    expect(pane().getByRole("button", { name: "Thirty" })).toBeDisabled();
  });

  it("draws what the app draws of a row in the answer's place", async () => {
    env.answer = (row) =>
      row.id === "q" ? <p>to Kim: the whole send</p> : undefined;
    show([question]);
    await userEvent.click(await line(/Two minutes/));
    expect(pane().getByText("to Kim: the whole send")).toBeVisible();
    expect(pane().queryByRole("button", { name: "Two" })).toBeNull();
    delete env.answer;
  });

  it("sends a line of one's own words as an answer on Enter", async () => {
    const port = show([question]);
    await userEvent.click(await line(/Two minutes/));
    await userEvent.type(
      pane().getByRole("textbox", { name: "arrivals.answer.other" }),
      "Five{Enter}",
    );
    expect(port.answer).toHaveBeenCalledWith(question, { words: "Five" });
  });

  it("answers a mention with a reply on its page", async () => {
    const mention = row({
      title: "Notice",
      reply: "page",
      line: "@Sam please check",
    });
    const port = show([mention]);
    await userEvent.click(await line(/Notice/));
    await userEvent.type(
      pane().getByRole("textbox", { name: "arrivals.reply.page" }),
      "Done{Enter}",
    );
    expect(port.reply).toHaveBeenCalledWith(
      mention,
      "Done",
      expect.any(String),
    );
    expect(port.answer).not.toHaveBeenCalled();
  });

  it("shows how another answered first in place of the buttons", async () => {
    show(
      [],
      {},
      {
        rows: [
          {
            ...question,
            done: true,
            outcome: {
              by: sender("Ji"),
              at: "2026-12-28T14:33:00Z",
              takenBack: false,
              label: "Two",
            },
          },
        ],
      },
    );
    await userEvent.click(await line(/arrivals.done/));
    await userEvent.click(await line(/Two minutes/));
    expect(pane().getByText(/Ji, 14:33/)).toBeInTheDocument();
    expect(pane().queryByRole("button", { name: "Thirty" })).toBeNull();
    expect(pane().queryByRole("textbox")).toBeNull();
  });

  it("says a question was taken back and takes no answer", async () => {
    show(
      [],
      {},
      {
        rows: [
          {
            ...question,
            outcome: { at: "2026-12-28T14:33:00Z", takenBack: true },
          },
        ],
      },
    );
    await userEvent.click(await line(/arrivals.done/));
    await userEvent.click(await line(/Two minutes/));
    expect(pane().getByText("arrivals.answer.takenBack")).toBeInTheDocument();
    expect(pane().queryByRole("textbox")).toBeNull();
  });

  it("keeps a question that ended unseen in place while it is open", async () => {
    let rows = [
      {
        ...question,
        read: false,
        outcome: { at: "2026-12-28T14:33:00Z", takenBack: true },
      },
      row({ id: "n", link: "n", title: "Other news" }),
    ];
    const port = show(rows, {
      read: vi.fn(async (query) => (query.done ? read() : read({ rows }))),
      mark: vi.fn(async (ids: readonly string[]) => {
        rows = rows.map((one) =>
          ids.includes(one.id) ? { ...one, read: true } : one,
        );
      }),
    });
    await userEvent.click(await line(/Two minutes/));
    expect(port.mark).toHaveBeenCalledWith([question.id], { read: true });
    await act(async () => {});
    expect(await line(/Two minutes/)).toBeInTheDocument();
    await userEvent.click(await line(/Other news/));
    expect(screen.queryByRole("button", { name: /Two minutes/ })).toBeNull();
    await userEvent.click(await line(/arrivals.done/));
    expect(await line(/Two minutes/)).toBeInTheDocument();
  });

  it("says what came where a piece of news of a thing has no words", async () => {
    show([
      row({ id: "a", link: "task", what: "assign", line: "" }),
      row({
        id: "c",
        link: "task#comment=1",
        what: "comment",
        line: "Six of us.",
        at: "2026-12-28T15:00:00Z",
      }),
    ]);
    await userEvent.click(await line(/Six of us|arrivals\.news\.count/));
    // The app's word for what came is told apart from what was said.
    expect(pane().getByText("arrivals.why.assign")).toHaveClass(
      "text-muted-foreground",
    );
    expect(pane().getByText("Six of us.")).not.toHaveClass(
      "text-muted-foreground",
    );
  });

  it("says of each thing done with a company's data what it was", async () => {
    const done = {
      link: "export",
      kind: "company",
      what: "company",
      from: sender("Yuna"),
    } as const;
    show([
      row({ ...done, id: "a", title: "Asked for the company data" }),
      row({
        ...done,
        id: "d",
        title: "Downloaded the company data",
        at: "2026-12-28T15:00:00Z",
      }),
    ]);
    await userEvent.click(await line(/Downloaded the company data/));
    expect(
      pane().getByRole("heading", { name: "Downloaded the company data" }),
    ).toBeInTheDocument();
    expect(pane().getByText("Asked for the company data")).toBeInTheDocument();
  });

  it("says once how many linked pages cannot be seen", async () => {
    show([question], {
      documents: vi.fn(async (): Promise<LinkPreview[]> => [
        { link: "a", state: "read", title: "Failures" },
        { link: "b", state: "hidden" },
        { link: "c", state: "hidden" },
        { link: "grn:d", state: "off" },
      ]),
    });
    await userEvent.click(await line(/Two minutes/));
    expect(await pane().findByText("Failures")).toBeInTheDocument();
    expect(pane().getByText("arrivals.doc.hiddenMany 2")).toBeInTheDocument();
    await userEvent.click(pane().getByRole("button", { name: "grn:d" }));
    expect(env.openLink).toHaveBeenCalledWith("grn:d");
  });

  it("moves between lines by arrow and closes the open one by Escape", async () => {
    show([question, row({ id: "n", link: "n", title: "News" })]);
    const first = await line(/Two minutes/);
    first.focus();
    await userEvent.keyboard("{ArrowDown}");
    expect(await line(/News/)).toHaveFocus();
    await userEvent.keyboard("{ArrowUp}{Enter}");
    expect(pane().getByRole("heading", { name: "Two minutes?" })).toBeVisible();
    await userEvent.keyboard("{Escape}");
    expect(pane().getByText("arrivals.choose")).toBeInTheDocument();
    expect(first).toHaveFocus();
  });

  it("marks what is opened as read", async () => {
    const port = show([{ ...question, read: false }]);
    await userEvent.click(await line(/Two minutes/));
    expect(port.mark).toHaveBeenCalledWith(["q"], { read: true });
    expect(
      screen.queryByRole("img", { name: "arrivals.unreadMark" }),
    ).toBeNull();
  });

  it("says a failed read and reads again when asked", async () => {
    let down = true;
    show([], {
      read: vi.fn(async () => {
        if (down) throw new Error("offline");
        return read();
      }),
    });
    expect(await screen.findByText("arrivals.failed")).toBeInTheDocument();
    down = false;
    await userEvent.click(
      screen.getByRole("button", { name: "arrivals.retry" }),
    );
    await waitFor(() =>
      expect(screen.getByText("arrivals.empty")).toBeInTheDocument(),
    );
  });

  it("does not say nothing came where an organization was not read", async () => {
    show([], {
      read: vi.fn(async () =>
        read({
          rows: [],
          yours: 0,
          unread: [{ id: "o", name: "Acme", why: "failed" as const }],
        }),
      ),
    });
    expect(
      await screen.findByText("arrivals.orgFailed Acme"),
    ).toBeInTheDocument();
    expect(screen.queryByText("arrivals.empty")).toBeNull();
  });

  it("sends no message on the Enter that ends a syllable", async () => {
    const send = vi.fn(async () => {});
    const port = show([message], {
      thread: async () => [],
      compose: {
        recipients: async () => ({ list: [sender("Seo")] }),
        send,
      },
    });
    const user = userEvent.setup();
    const composing = [
      { key: "Enter", isComposing: true },
      { key: "Enter", keyCode: 229 },
    ];
    await user.click(await line(/The date is set/));
    const reply = await pane().findByRole("textbox");
    await user.type(reply, "네");
    for (const press of composing) fireEvent.keyDown(reply, press);
    expect(port.reply).not.toHaveBeenCalled();

    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    await user.click(await screen.findByRole("option", { name: /Seo/ }));
    const text = window.getByRole("textbox", { name: "arrivals.new.text" });
    await user.type(text, "네");
    for (const press of composing) fireEvent.keyDown(text, press);
    expect(send).not.toHaveBeenCalled();
  });

  it("reads the older part of an exchange when asked", async () => {
    const said = (id: string) => ({
      id,
      from: sender("Yuna"),
      at: message.at,
      text: id,
      plain: true,
    });
    const held = [said("newer")];
    let more = true;
    show([message], {
      thread: async () => [...held],
      earlier: {
        has: () => more,
        read: async () => {
          held.unshift(said("older"));
          more = false;
        },
      },
    });
    const user = userEvent.setup();
    await user.click(await line(/The date is set/));
    expect(await pane().findByText("newer")).toBeTruthy();
    expect(pane().queryByText("older")).toBeNull();
    const ask = () =>
      pane().queryByRole("button", { name: "arrivals.thread.earlier" });
    await user.click(ask()!);
    expect(await pane().findByText("older")).toBeTruthy();
    expect(ask()).toBeNull();
  });

  it("says a name could not be looked for, not that there is none", async () => {
    const failed = new Error("unreachable");
    show([], {
      compose: {
        recipients: async (query) =>
          query ? { list: [], partial: true, failed } : { list: [] },
        send: async () => {},
      },
    });
    const user = userEvent.setup();
    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    await user.type(
      await screen.findByPlaceholderText("arrivals.new.find"),
      "Seo",
    );
    expect(await screen.findByText("unreachable")).toBeTruthy();
    expect(screen.queryByText("arrivals.new.noName")).toBeNull();
  });

  it("does not send on the Enter that ends a syllable", async () => {
    const port = show([question]);
    await userEvent.click(await line(/Two minutes/));
    const box = pane().getByRole("textbox");
    await userEvent.type(box, "Five");
    fireEvent.keyDown(box, { key: "Enter", isComposing: true });
    // As WebKit reports it.
    fireEvent.keyDown(box, { key: "Enter", keyCode: 229 });
    expect(port.answer).not.toHaveBeenCalled();
    fireEvent.keyDown(box, { key: "Enter" });
    expect(port.answer).toHaveBeenCalledOnce();
    await act(async () => {});
  });

  it("shows a line as unread again where the mark did not take", async () => {
    show([{ ...question, read: false }], {
      mark: vi.fn(async () => {
        throw new Error("offline");
      }),
    });
    await userEvent.click(await line(/Two minutes/));
    expect(
      await screen.findByRole("img", { name: "arrivals.unreadMark" }),
    ).toBeInTheDocument();
  });

  it("drops a read that answers after a newer one", async () => {
    let changed = () => {};
    let late = () => {};
    let reads = 0;
    show([], {
      subscribe: (tell) => {
        changed = tell;
        return () => {};
      },
      read: vi.fn(({ done }) => {
        const mine = ++reads;
        const title = mine <= 2 ? "Old" : "New";
        const answer = done ? read() : read({ rows: [row({ title })] });
        if (mine > 2) return Promise.resolve(answer);
        return new Promise<InboxRead>((resolve) => {
          const before = late;
          late = () => {
            before();
            resolve(answer);
          };
        });
      }),
    });
    await act(async () => changed());
    await act(async () => late());
    expect(await line(/New/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Old/ })).toBeNull();
  });

  it("does not draw the title of a page the reader may not see", async () => {
    show([row({ title: "Secret plan", preview: "hidden" })]);
    expect(await line(/arrivals.doc.hidden/)).toBeInTheDocument();
    expect(screen.queryByText("Secret plan")).toBeNull();
  });

  it("replies to a mail, and offers no line where none can", async () => {
    const mail = row({ id: "m", link: "m", title: "Dates", reply: "mail" });
    const port = show([mail, row({ id: "n", link: "n", title: "Closed" })]);
    await userEvent.click(await line(/Dates/));
    await userEvent.type(pane().getByRole("textbox"), "Yes{Enter}");
    expect(port.reply).toHaveBeenCalledWith(mail, "Yes", expect.any(String));
    await userEvent.click(await line(/Closed/));
    expect(pane().queryByRole("textbox")).toBeNull();
  });

  const menu = () => userEvent.click(screen.getByRole("menuitem", opened));
  let opened: { name: string };
  const choose = async (name: RegExp, item: string) => {
    fireEvent.contextMenu(await line(name));
    opened = { name: item };
    await menu();
  };
  const items = () =>
    screen.queryAllByRole("menuitem").map((item) => item.textContent);

  it("puts news away, and offers that to no open question", async () => {
    const port = show([question, row({ id: "n", link: "n", title: "News" })]);
    fireEvent.contextMenu(await line(/Two minutes/));
    expect(items()).toEqual([
      "arrivals.menu.tomorrow",
      "arrivals.menu.nextWeek",
      "arrivals.menu.unread",
    ]);
    await userEvent.keyboard("{Escape}");
    await choose(/News/, "arrivals.menu.done");
    expect(port.mark).toHaveBeenCalledWith(["n"], { done: true, read: true });
  });

  it("draws a put-away line at once and again where it did not take", async () => {
    let fail = () => {};
    show([row({ title: "News" })], {
      mark: vi.fn(
        () =>
          new Promise<void>(
            (_, reject) => (fail = () => reject(new Error("offline"))),
          ),
      ),
    });
    await choose(/News/, "arrivals.menu.done");
    expect(screen.queryByRole("button", { name: /News/ })).toBeNull();
    await act(async () => fail());
    expect(await line(/News/)).toBeInTheDocument();
    expect(screen.getByText("offline")).toBeInTheDocument();
  });

  it("opens the menu by Shift+F10 and the menu key", async () => {
    show([row({ title: "News" })]);
    const news = await line(/News/);
    for (const key of [
      { key: "F10", shiftKey: true },
      { key: "ContextMenu" },
    ]) {
      news.focus();
      fireEvent.keyDown(news, key);
      expect(items()).toContain("arrivals.menu.done");
      await userEvent.keyboard("{Escape}");
      expect(items()).toEqual([]);
    }
  });

  it("puts a line off and marks it unread", async () => {
    const port = show([row({ title: "News" })]);
    await choose(/News/, "arrivals.menu.tomorrow");
    expect(port.mark).toHaveBeenCalledWith(["r"], {
      later: laterTime("tomorrow"),
    });
    await choose(/News/, "arrivals.menu.unread");
    expect(port.mark).toHaveBeenCalledWith(["r"], { read: false });
  });

  it("holds a row put off out of one's turn until it is brought back", async () => {
    const later = "2999-01-01T09:00:00Z";
    const port = show([{ ...question, later }]);
    expect(await line(/arrivals.why.later/)).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "arrivals.yours" })).toBeNull();
    await choose(/Two minutes/, "arrivals.menu.now");
    expect(port.mark).toHaveBeenCalledWith(["q"], { later: "" });
  });

  it("brings back a row from done", async () => {
    const port = show(
      [],
      {},
      { rows: [row({ title: "Old news", done: true })] },
    );
    await userEvent.click(await line(/arrivals.done/));
    await choose(/Old news/, "arrivals.menu.undone");
    expect(port.mark).toHaveBeenCalledWith(["r"], { done: false });
  });

  const older = row({
    id: "o",
    link: "task",
    title: "Two minutes?",
    at: "2026-12-28T13:00:00Z",
  });

  it("answers for every row of its line, and reads links once", async () => {
    const port = show([question, older]);
    await userEvent.click(await line(/Two minutes/));
    await userEvent.click(pane().getByRole("button", { name: "Two" }));
    await act(async () => {});
    expect(port.mark).toHaveBeenCalledWith(["o", "q"], {
      done: true,
      read: true,
    });
    expect(port.documents).toHaveBeenCalledOnce();
  });

  it("leaves another open question of the link where it is", async () => {
    const other = { ...question, id: "p", at: "2026-12-28T12:00:00Z" };
    const port = show([question, older, other]);
    await userEvent.click(
      (await screen.findAllByRole("button", { name: /Two minutes/ }))[0],
    );
    await userEvent.click(pane().getByRole("button", { name: "Two" }));
    await act(async () => {});
    expect(port.mark).toHaveBeenCalledWith(["o", "q"], {
      done: true,
      read: true,
    });
  });

  it("puts away every row of a line", async () => {
    const port = show([
      row({ id: "a", title: "News" }),
      row({ id: "b", title: "News", at: "2026-12-28T13:00:00Z" }),
    ]);
    await choose(/News/, "arrivals.menu.done");
    expect(port.mark).toHaveBeenCalledWith(["b", "a"], {
      done: true,
      read: true,
    });
  });

  const own = {
    link: "task",
    at: "2026-12-28T13:05:00Z",
    from: sender("Hana"),
    title: "Check the totals",
    begun: "doing" as const,
  };
  const listing = (over: Partial<InboxRead>): Partial<InboxPort> => ({
    read: vi.fn(async (query) => (query.done ? read() : read(over))),
  });

  it("lists the reader's own task in their turn and opens it", async () => {
    show([], listing({ mine: [own] }));
    const turn = await screen.findByRole("list", { name: "arrivals.yours" });
    const task = within(turn).getByRole("button", { name: /Check the totals/ });
    expect(task).toHaveTextContent("arrivals.why.doing");
    await userEvent.click(task);
    expect(env.open).toHaveBeenCalledWith(
      expect.objectContaining({ link: "task", opens: "task" }),
    );
  });

  it("heads the reader's turn with the number the read says", async () => {
    // garam may count more lines than one page lists.
    show([], listing({ mine: [own], yours: 7 }));
    const turn = await screen.findByRole("list", { name: "arrivals.yours" });
    expect(turn.previousElementSibling).toHaveTextContent("7");
  });

  it("says a task not yet begun is a new one", async () => {
    show([], listing({ mine: [{ ...own, begun: undefined }] }));
    expect(await line(/Check the totals/)).toHaveTextContent(
      "arrivals.why.assign",
    );
  });

  it("says a task waiting on something outside is waiting", async () => {
    show([], listing({ mine: [{ ...own, begun: "waiting" }] }));
    expect(await line(/Check the totals/)).toHaveTextContent(
      "arrivals.why.wait",
    );
  });

  it("says of a begun task's move that it is in progress", async () => {
    const assigned = row({ link: "task", what: "assign", title: own.title });
    show([], listing({ rows: [assigned], mine: [own] }));
    expect(await line(/Check the totals/)).toHaveTextContent(
      "arrivals.why.doing",
    );
  });

  it("keeps the word of a comment on a begun task", async () => {
    const comment = row({ link: "task", what: "comment", title: own.title });
    show([], listing({ rows: [comment], mine: [own] }));
    expect(await line(/Check the totals/)).toHaveTextContent(
      "arrivals.why.comment",
    );
  });

  it("keeps the message being written where the first thing comes", async () => {
    let rows: InboxRow[] = [];
    let changed = () => {};
    show([], {
      read: vi.fn(async (query) => (query.done ? read() : read({ rows }))),
      subscribe: (call) => {
        changed = call;
        return () => {};
      },
      compose: { recipients: async () => ({ list: [] }), send: async () => {} },
    });
    await screen.findByRole("note");
    await userEvent.click(screen.getByRole("button", { name: "arrivals.new" }));
    rows = [row({ title: "Came" })];
    act(() => changed());
    await screen.findByText("Came");
    expect(
      screen.getByRole("textbox", { name: "arrivals.new.text" }),
    ).toBeVisible();
  });

  it("is one line and a new message where there is nothing", async () => {
    show([], {
      ...listing({}),
      compose: { recipients: async () => ({ list: [] }), send: async () => {} },
    });
    expect(await screen.findByRole("note")).toHaveTextContent("arrivals.empty");
    expect(screen.getByRole("button", { name: "arrivals.new" })).toBeVisible();
    expect(
      screen.queryByRole("region", { name: "arrivals.opened" }),
    ).toBeNull();
  });

  const letter = row({
    id: "first",
    link: "talk",
    kind: "mail",
    what: "mail",
    title: "First",
    from: sender("Kim"),
    reply: "mail",
  });
  const newer = { ...letter, id: "second", at: "2026-12-28T15:00:00Z" };

  // A conversation open on its reply box, with a way to bring a newer
  // row of it.
  async function conversation(over: Partial<InboxPort>) {
    let rows = [letter];
    // The list and the exchange each follow the port.
    const told = new Set<() => void>();
    const changed = () => {
      for (const tell of told) tell();
    };
    const port = show([], {
      read: vi.fn(async () => read({ rows, yours: 1 })),
      thread: async () => [],
      subscribe: (tell) => {
        told.add(tell);
        return () => {
          told.delete(tell);
        };
      },
      ...over,
    });
    const user = userEvent.setup();
    await user.click(await line(/Kim/));
    const box = await pane().findByRole("textbox");
    const arrive = async () => {
      const reads = vi.mocked(port.read).mock.calls.length;
      rows = [newer, letter];
      await act(async () => changed());
      await waitFor(() =>
        expect(vi.mocked(port.read).mock.calls.length).toBeGreaterThan(reads),
      );
      await act(async () => {});
    };
    const change = () => act(async () => changed());
    return { port, user, box, arrive, change };
  }

  it("keeps a reply being written where the other writes meanwhile", async () => {
    const { user, box, arrive } = await conversation({});
    await user.type(box, "Half a");
    await arrive();
    const now = pane().getByRole("textbox");
    expect(now).toHaveProperty("value", "Half a");
    expect(document.activeElement).toBe(now);
  });

  it("says a reply failed after a newer message came", async () => {
    let fail = (_: Error) => {};
    const { user, box, arrive } = await conversation({
      reply: vi.fn(() => new Promise<void>((_, reject) => (fail = reject))),
    });
    await user.type(box, "On my way{Enter}");
    await arrive();
    expect(pane().getByRole("textbox")).toHaveProperty("value", "On my way");
    await act(async () => fail(new Error("not sent")));
    expect(await pane().findByRole("alert")).toHaveProperty(
      "textContent",
      "not sent",
    );
    expect(pane().getByRole("textbox")).toHaveProperty("value", "On my way");
  });

  it("keeps the focus in the reply box through a send", async () => {
    const { user, box } = await conversation({});
    await user.type(box, "Hi");
    await user.click(
      pane().getByRole("button", { name: "arrivals.reply.send" }),
    );
    await waitFor(() => expect(box).toHaveProperty("value", ""));
    expect(document.activeElement).toBe(box);
  });

  const idsOf = (reply: unknown) =>
    vi.mocked(reply as InboxPort["reply"]).mock.calls.map((call) => call[2]);

  it("sends a reply that failed again under its ID, and other words anew", async () => {
    const reply = vi.fn(async () => {
      throw new Error("lost");
    });
    const { user, box } = await conversation({ reply });
    const again = async () => {
      await waitFor(() => expect(box).toHaveProperty("readOnly", false));
      await user.type(box, "{Enter}");
    };
    await user.type(box, "Yes{Enter}");
    await again();
    await user.clear(box);
    await user.type(box, "Tomorrow{Enter}");
    await user.clear(box);
    await user.type(box, "Yes{Enter}");
    const ids = idsOf(reply);
    expect(ids).toHaveLength(4);
    expect(ids[1]).toBe(ids[0]);
    expect(new Set(ids).size).toBe(3);
  });

  it("takes a reply seen in the exchange as sent", async () => {
    let said: Message[] = [];
    const reply = vi.fn(async () => {
      throw new Error("lost");
    });
    const { user, box, change } = await conversation({
      reply,
      thread: async () => said,
    });
    await user.type(box, "Yes{Enter}");
    await pane().findByRole("alert");
    said = [
      {
        id: "kept",
        from: sender("Me"),
        mine: true,
        at: "2026-12-28T15:00:00Z",
        text: "Yes",
      },
    ];
    await change();
    await waitFor(() => expect(box).toHaveProperty("value", ""));
    expect(pane().queryByRole("alert")).toBeNull();
    await user.type(box, "Yes{Enter}");
    const ids = idsOf(reply);
    expect(ids[1]).not.toBe(ids[0]);
  });

  // A send that waits, and a window opened on it to Kai.
  async function writing(recipients: readonly Recipient[]) {
    const sends: { done: () => void; fail: () => void }[] = [];
    show([], {
      compose: {
        recipients: async () => ({ list: recipients }),
        send: () =>
          new Promise<void>((done, reject) =>
            sends.push({ done, fail: () => reject(new Error("not sent")) }),
          ),
      },
    });
    const user = userEvent.setup();
    const open = async (to: RegExp, words: string) => {
      await user.click(await line(/^arrivals\.new$/));
      const window = within(await screen.findByRole("dialog"));
      await user.click(
        window.getByRole("button", { name: /^arrivals\.new\.to/ }),
      );
      await user.click(await screen.findByRole("option", { name: to }));
      const text = window.getByRole("textbox", {
        name: "arrivals.new.text",
      });
      await user.type(text, words);
      return { window, text };
    };
    return { sends, user, open };
  }

  const two = [sender("Kai", true), sender("Seo")];

  it("keeps words written while the ones before were sent", async () => {
    const { sends, user, open } = await writing(two);
    const { text } = await open(/Kai/, "first{Enter}");
    await user.type(text, " and more");
    await act(async () => sends[0]!.done());
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(text).toHaveProperty("value", "first and more");
  });

  it.each(["done", "fail"] as const)(
    "leaves the next message alone where a cancelled send ends: %s",
    async (end) => {
      const { sends, user, open } = await writing(two);
      const first = await open(/Kai/, "first{Enter}");
      await user.click(
        first.window.getByRole("button", { name: "arrivals.new.cancel" }),
      );
      const next = await open(/Seo/, "second");
      expect(
        next.window.getByRole("button", { name: "arrivals.new.send" }),
      ).toHaveProperty("disabled", false);
      await act(async () => sends[0]![end]());
      expect(screen.getByRole("dialog")).toBeTruthy();
      expect(next.text).toHaveProperty("value", "second");
      expect(next.window.queryByRole("alert")).toBeNull();
    },
  );

  const namesake = (team: string) => ({
    ...sender("Jin"),
    id: team,
    org: "acme",
    team,
    space: { id: "acme", name: "Acme" },
  });

  it("tells two of one name in one organization apart by team", async () => {
    const { user } = await writing([namesake("Sales"), namesake("Legal")]);
    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    expect(await screen.findByRole("option", { name: /Legal/ })).toBeTruthy();
    await user.click(screen.getByRole("option", { name: /Sales/ }));
    const chip = window.getByRole("button", {
      name: "arrivals.new.toNamed Jin, Acme, Sales",
    });
    expect(chip.textContent).toContain("Sales");
  });

  it("offers those known while the rest are still asked for", async () => {
    show([], {
      compose: {
        recipients: (_, early) => {
          early?.({ list: [sender("Kai", true)], partial: true });
          return new Promise<Reached>(() => {});
        },
        send: async () => {},
      },
    });
    const user = userEvent.setup();
    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    expect(await screen.findByRole("option", { name: /Kai/ })).toBeTruthy();
  });

  it("names the organizations of those found where the list was not read", async () => {
    const found = {
      ...sender("Jin"),
      org: "acme",
      space: { id: "acme", name: "Acme" },
    };
    show([], {
      compose: {
        recipients: async (query) => {
          if (!query) throw new Error("unreachable");
          return { list: [found] };
        },
        send: async () => {},
      },
    });
    const user = userEvent.setup();
    await user.click(await line(/^arrivals\.new$/));
    const window = within(await screen.findByRole("dialog"));
    await user.click(window.getByRole("button", { name: "arrivals.new.to" }));
    await user.type(
      await screen.findByPlaceholderText("arrivals.new.find"),
      "Jin",
    );
    expect(
      (await screen.findByRole("option", { name: /Jin/ })).textContent,
    ).toContain("Acme");
  });
});

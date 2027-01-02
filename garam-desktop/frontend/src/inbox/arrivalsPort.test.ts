import { sectionsOf } from "@garam/design/arrivals/group";
import { describe, expect, it, vi } from "vitest";

import { type ArrivalsCalls, arrivalsPort } from "./arrivalsPort";
import { inboxEn } from "./messages.inbox.en";

const row = (over: object = {}) => ({
  id: "r1",
  at: "2027-01-01T09:00:00Z",
  kind: "task",
  link: "grn:acme/iam/task/t1",
  of: { type: "move", id: "m1", move: "assign" },
  turn: "yours",
  reply: "comment",
  preview: "read",
  read: false,
  done: false,
  edited: false,
  deleted: false,
  org: "acme",
  orgName: "Acme",
  ...over,
});

const held = row({
  id: "pc:held_task:h1",
  link: "pc:held_task:h1",
  of: { type: "request", id: "h1", source: "held_task" },
  kind: "request",
  reply: "none",
  org: undefined,
});

const mail = (
  id: string,
  sender: string,
  recipient: string,
  body: string,
  standing?: string,
) => ({
  id,
  sender,
  recipient,
  body,
  standing,
  sentAt: "2027-01-01T09:00:00Z",
});

const announcement = row({
  id: "pc:orgmail:a1",
  link: "pc:orgmail:a1",
  kind: "mail",
  of: { type: "announcement", id: "a1" },
  reply: "none",
  from: { id: "orgmail:acme", name: "Kim", bot: false },
  body: "We are closed.\nSee you.",
});

function port(rows: object[], over: object = {}) {
  const calls = {
    list: vi.fn(async () => ({
      rows,
      yours: 2,
      unread: 0,
      orgs: [{ org: "acme", name: "Acme", state: "read" }],
      orgsUnread: false,
      pcUnread: true,
      moving: false,
      more: false,
      ...over,
    })),
    mark: vi.fn(async () => {}),
    tasks: {
      list: vi.fn(async () => ({ tasks: [] })),
      task: vi.fn(async () => ({ task: { last: { id: "m9" } } })),
      answer: vi.fn(async () => ({})),
      comment: vi.fn(async () => {}),
      move: vi.fn(async () => ({})),
    },
    sendMail: vi.fn(async () => {}),
    participants: vi.fn(async () => [
      { id: "kim", name: "Kim", kind: "person" },
      { id: "rex", name: "Rex", kind: "bot" },
    ]),
    exchanged: vi.fn(async () => [
      mail("m1", "rex", "owner", "hello", "out_of_org"),
      mail("m2", "owner", "rex", "hi"),
      mail("m3", "kim", "owner", "other"),
    ]),
    replyPage: vi.fn(async () => {}),
  };
  return {
    calls,
    port: arrivalsPort(calls as unknown as ArrivalsCalls, (key) => key),
  };
}

describe("arrivalsPort", () => {
  it("gives a row of what waits on this PC no button", async () => {
    const { port: p } = port([row(), held]);
    const { rows, orgs, unread } = await p.read({ done: false });
    expect(rows[1]).toMatchObject({
      title: "inbox.row.held_task",
      held: { source: "held_task", id: "h1" },
      what: "permission",
      reply: "none",
    });
    expect(rows[1]!.ask).toBeUndefined();
    expect(orgs).toEqual([{ id: "acme", name: "Acme", yours: 1 }]);
    expect(unread).toEqual([
      { id: "here", name: "inbox.row.here", why: "failed" },
    ]);
  });

  it("heads a bot's ask to apply for a seat in the app's words", async () => {
    const { port: p } = port([
      row({
        ...held,
        title: "Painter",
        of: {
          type: "question",
          id: "a1",
          source: "owner_ask",
          event: "offer",
        },
      }),
    ]);
    const { rows } = await p.read({ done: false });
    expect(rows[0]!.title).toBe("inbox.row.seat_offer: Painter");
  });

  it("names the reader's own space on a row a bot of theirs sent", async () => {
    const own = { org: undefined, orgName: undefined };
    const { port: p } = port([
      row({ ...own, from: { id: "loa", name: "Loa", bot: true } }),
      row({ ...own, id: "r2" }),
    ]);
    const { rows } = await p.read({ done: false });
    expect(rows.map((one) => one.space)).toEqual([
      { id: "", name: "inbox.row.own_bots", own: true },
      undefined,
    ]);
  });

  it("words garam's events as the screens name them", async () => {
    const { port: p } = port(
      ["mentioned", "replied", "shared", "gone"].map((event) =>
        row({ id: event, of: { type: "event", id: event, event } }),
      ),
    );
    const { rows } = await p.read({ done: false });
    expect(rows.map((one) => one.what)).toEqual([
      "mention",
      "reply",
      "shared",
      "gone",
    ]);
  });

  it("says what was done with an organization's data", async () => {
    const { port: p } = port(
      ["export_asked", "export_downloaded", "export_failed", "staff_read"].map(
        (company) =>
          row({
            id: company,
            kind: "company",
            title: "Acme",
            of: { type: "company", id: "e1", company },
          }),
      ),
    );
    const { rows } = await p.read({ done: false });
    expect(rows.map((one) => one.title)).toEqual([
      "inbox.row.export_asked",
      "inbox.row.export_downloaded",
      "inbox.row.export_failed",
      "inbox.row.company",
    ]);
    expect(rows.every((one) => one.what === "company")).toBe(true);
  });

  it("answers, comments on and finishes a row's task", async () => {
    const asked = row({
      ask: { question: "q1", text: "?", buttons: [] },
    });
    const { port: p, calls } = port([asked]);
    const [first] = (await p.read({ done: false })).rows;
    await p.answer(first!, { words: "yes" });
    expect(calls.tasks.answer).toHaveBeenCalledWith("acme", "t1", "q1", {
      words: "yes",
    });
    await p.reply(first!, "a line");
    expect(calls.tasks.comment).toHaveBeenCalledWith(
      "acme",
      "t1",
      expect.any(String),
      "a line",
    );
    expect(calls.mark).not.toHaveBeenCalled();
    await p.finish(first!);
    expect(calls.tasks.move).toHaveBeenCalledWith("acme", "t1", {
      move: "finish",
      over: "m9",
    });
  });

  it("sends a mail back once and puts its row away", async () => {
    const mail = row({
      kind: "mail",
      link: "grn:acme/iam/bot/b#mail=x",
      of: { type: "mail", id: "x" },
      from: { id: "kim", name: "Kim", bot: false, standing: "in_org" },
      reply: "mail",
      turn: "none",
    });
    const { port: p, calls } = port([mail]);
    const [first] = (await p.read({ done: false })).rows;
    await p.reply(first!, "ok");
    expect(calls.sendMail).toHaveBeenCalledWith("kim", "ok", "x");
    expect(calls.mark).toHaveBeenCalledWith({ ids: ["r1"], done: true });
  });

  it("opens and answers a comment on a page of this PC", async () => {
    const { port: p, calls } = port([
      row({
        id: "pc:notice:n1",
        link: "page/p1#comment=t1",
        of: { type: "comment", id: "c1", mentioned: true },
        kind: "event",
        reply: "page",
        turn: "none",
        org: undefined,
      }),
    ]);

    const [first] = (await p.read({ done: false })).rows;
    expect(first).toMatchObject({ what: "mention", opens: "page" });
    await p.reply(first!, "a line");

    expect(calls.replyPage).toHaveBeenCalledWith("", "p1", "t1", "a line");
  });

  it("reads an announcement whole, with no reply", async () => {
    const { port: p } = port([announcement]);
    const [first] = (await p.read({ done: false })).rows;
    expect(first).toMatchObject({ what: "announcement", reply: "none" });
    expect(await p.thread!(first!)).toMatchObject([
      { text: "We are closed.\nSee you." },
    ]);
  });

  it("tells a bot's exchange apart and folds one from outside", async () => {
    const from = row({
      kind: "mail",
      link: "pc:mail:m1",
      of: { type: "mail", id: "m1" },
      from: { id: "rex", name: "Rex", bot: true },
    });
    const { port: p } = port([from]);
    const [first] = (await p.read({ done: false })).rows;
    const messages = await p.thread!(first!);
    expect(messages.map((one) => [one.text, one.from.name])).toEqual([
      ["hello", "Rex"],
      ["hi", "arrivals.ownSpace"],
    ]);
    expect(messages[0]).toMatchObject({
      mark: "inbox.outOfOrg",
      folded: true,
    });
    expect(messages[1]!.folded).toBe(false);
  });

  it("writes a new message to a bot of this PC", async () => {
    const { port: p, calls } = port([]);
    expect(await p.compose!.recipients()).toEqual([
      { id: "rex", name: "Rex", bot: true },
    ]);
    await p.compose!.send("rex", "do this");
    expect(calls.sendMail).toHaveBeenCalledWith("rex", "do this", "");
  });

  it("lists an application as the reader's turn and marks none", async () => {
    const { calls } = port([]);
    const p = arrivalsPort(
      {
        ...(calls as unknown as ArrivalsCalls),
        applications: async () => ({
          list: [{ org: "acme", seat: { id: "s1", name: "Support" } as never }],
        }),
      },
      (key) => key,
    );
    const { rows, yours } = await p.read({ done: false });
    expect(rows[0]).toMatchObject({
      title: "Support",
      space: { id: "acme", name: "Acme" },
      turn: true,
      held: { source: "application", id: "acme/s1" },
    });
    expect(yours).toBe(3);
    await p.mark([rows[0]!.id], { read: true });
    expect(calls.mark).not.toHaveBeenCalled();
  });

  it("answers the reader's own tasks but those another reviews", async () => {
    const task = (id: string, over: object = {}) => ({
      id,
      org: "acme",
      orgName: "Acme",
      title: id,
      mine: true,
      status: "todo",
      stage: "yours",
      requestedBy: { id: "hana", name: "Hana", bot: false },
      createdAt: "2026-12-01T00:00:00Z",
      last: { id: "m", at: "2026-12-28T00:00:00Z" },
      ...over,
    });
    const { port: p, calls } = port([]);
    calls.tasks.list.mockResolvedValue({
      tasks: [
        task("new"),
        task("begun", { status: "doing", stage: "doing" }),
        task("outside", { status: "waiting", stage: "waiting" }),
        task("review", { status: "review", stage: "waiting" }),
        task("checked", { status: "review", stage: "yours" }),
        task("done", { stage: "done" }),
        task("theirs", { mine: false }),
        task("own", { org: "" }),
      ],
    } as never);
    const { mine } = await p.read({ done: false });
    expect(mine.map((one) => [one.link, one.begun])).toEqual([
      ["grn:acme/iam/task/new", undefined],
      ["grn:acme/iam/task/begun", "doing"],
      ["grn:acme/iam/task/outside", "waiting"],
      ["grn:acme/iam/task/checked", undefined],
      ["task:own", undefined],
    ]);
    expect(mine[0]!.from.name).toBe("Hana");
    expect((await p.read({ org: "acme", done: false })).mine).toHaveLength(4);
  });

  const thread = "grn:acme/iam/bot/rex/email-thread/t1";
  const email = (over: object = {}) =>
    row({
      id: "e1",
      kind: "mail",
      link: `${thread}#email=e1`,
      of: { type: "email", id: "e1" },
      title: "An order",
      reply: "none",
      turn: "none",
      from: {
        id: "",
        name: "Kim",
        bot: false,
        standing: "unknown",
        address: "kim@hanbit.kr",
      },
      ...over,
    });

  it("says who wrote an email from outside, and opens no chat of its bot", async () => {
    const { port: p } = port([
      email(),
      email({
        id: "e2",
        title: "Pay\u202e",
        from: { id: "", name: "", bot: false, address: "a\u200b@hanbit.kr" },
      }),
      email({ id: "e3", title: "", from: { id: "ada", name: "Ada" } }),
    ]);
    const { rows } = await p.read({ done: false });
    expect(rows[0]).toMatchObject({
      what: "email",
      title: "An order",
      from: { id: "kim@hanbit.kr", name: "Kim", outside: true },
      reply: "none",
    });
    expect(rows.map((one) => one.opens)).toEqual([
      undefined,
      undefined,
      undefined,
    ]);
    expect(rows[1]).toMatchObject({
      title: "Pay[U+202E]",
      from: { name: "a[U+200B]@hanbit.kr" },
    });
    expect(rows[2]).toMatchObject({
      title: "email.noSubject",
      from: { outside: false },
    });
  });

  it("puts what a bot asks to send on the line of its thread, in the reader's turn", async () => {
    const { port: p } = port([
      email(),
      email({
        id: "s1",
        kind: "request",
        link: `${thread}#send=s1`,
        of: { type: "email_send", id: "s1" },
        turn: "yours",
        from: { id: "rex", name: "Rex", bot: true },
      }),
    ]);
    const { rows, mine } = await p.read({ done: false });
    expect(rows[1]).toMatchObject({ what: "send", turn: true });
    expect(rows[1]!.from).toEqual({ id: "rex", name: "Rex", bot: true });
    const { yours, news } = sectionsOf({ rows, mine });
    expect(yours.map((one) => one.group?.rows.length)).toEqual([2]);
    expect(news).toEqual([]);
  });

  it.each([
    [
      { type: "email_notice", emailNotice: "reader_added" },
      "inbox.row.email_reader_added",
    ],
    [
      { type: "email_notice", emailNotice: "a_later_one" },
      "inbox.row.email_notice",
    ],
    [
      { type: "company", company: "email_reported" },
      "inbox.row.email_reported",
    ],
    [
      { type: "company", company: "email_domain_stopped" },
      "inbox.row.email_domain_stopped",
    ],
  ])("tells of email what it knows: %o", async (of, title) => {
    const { port: p } = port([
      email({
        kind: "event",
        link: "grn:acme/iam/bot/rex",
        of: { id: "n1", ...of },
      }),
    ]);
    const { rows } = await p.read({ done: false });
    expect(rows[0]).toMatchObject({ what: "email_notice", title });
    expect(rows[0]!.opens).toBeUndefined();
  });

  it("tells apart email that nobody can read, to be answered for", async () => {
    const { port: p } = port([
      email({ of: { type: "company", id: "n1", company: "email_unowned" } }),
    ]);
    const { rows } = await p.read({ done: false });
    expect(rows[0]).toMatchObject({
      what: "email_unowned",
      title: "inbox.row.email_unowned",
    });
  });

  it("lists spam apart, by who wrote it, and marks none of it", async () => {
    const spam = vi.fn(async () => [
      {
        org: "acme",
        bot: "rex",
        thread: {
          id: "t9",
          subject: "You\u200b won",
          with: [{ name: "", address: "win@x.example", ascii: "" }],
          lastAt: "2027-01-02T09:00:00Z",
        },
      },
      {
        org: "hanbit",
        bot: "rex",
        thread: {
          id: "t8",
          subject: "",
          with: [],
          lastAt: "2027-01-02T08:00:00Z",
        },
      },
    ]);
    const { port: plain } = port([]);
    expect(plain.spam).toBeUndefined();
    const { calls } = port([email()]);
    const p = arrivalsPort(
      { ...calls, spam } as unknown as ArrivalsCalls,
      (key) => key,
    );
    await p.read({ done: false });
    const rows = await p.spam!();
    expect(spam).toHaveBeenCalledWith([`${thread}#email=e1`]);
    expect(rows).toMatchObject([
      {
        space: { id: "acme", name: "Acme" },
        link: "grn:acme/iam/bot/rex/email-thread/t9",
        title: "You[U+200B] won",
        from: { name: "win@x.example", outside: true },
        what: "email",
        turn: false,
        read: true,
      },
      {
        space: { id: "hanbit", name: "hanbit" },
        title: "email.noSubject",
      },
    ]);
  });

  it("holds words for everything it is told of email", () => {
    for (const notice of [
      "domain_asked",
      "domain_stopped",
      "domain_ended",
      "domain_mx_gone",
      "stopped",
      "reported",
      "unowned",
      "responsible_changed",
      "reader_added",
      "unreadable",
      "notice",
    ])
      expect(inboxEn).toHaveProperty([`inbox.row.email_${notice}`]);
  });
});

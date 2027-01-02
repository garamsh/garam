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
    // A server without messages, and then the bots alone are offered.
    direct: {
      recipients: vi.fn(async () => ({
        offered: false,
        recipients: [] as object[],
        orgs: [] as object[],
        truncated: false,
      })),
      conversation: vi.fn(),
      send: vi.fn(async () => {}),
    },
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
    const { list } = await p.compose!.recipients("");
    expect(list).toMatchObject([{ id: "rex", name: "Rex", bot: true }]);
    await p.compose!.send(list[0]!, "do this", "r1");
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

const person = (id: string, name: string, over: object = {}) => ({
  id,
  name,
  bot: false,
  org: "acme",
  orgName: "Acme",
  ...over,
});

const conversation = (over: object = {}) =>
  row({
    id: "d1",
    kind: "mail",
    link: "grn:acme/iam/direct-message/user/u-2#message=m2",
    of: { type: "mail", id: "m2" },
    turn: "none",
    reply: "mail",
    from: { id: "u-2", name: "Seo", bot: false, standing: "in_org" },
    ...over,
  });

const sent = (id: string, mine: boolean, at = "2027-01-01T09:00:00Z") => ({
  id,
  mine,
  body: id,
  at,
});

const talk = (messages: object[], over: object = {}) => ({
  name: "Seo",
  bot: false,
  deleted: false,
  canSend: true,
  messages,
  ...over,
});

describe("messages to people", () => {
  it("offers the server's people and this PC's own bots", async () => {
    const { port: p, calls } = port([]);
    calls.direct.recipients.mockResolvedValue({
      offered: true,
      recipients: [
        person("grn:root/iam/user/u-2", "Zed", {
          lastAt: "2027-01-02T00:00:00Z",
        }),
        person("grn:root/iam/user/u-3", "Ann"),
      ],
      orgs: [
        { org: "acme", name: "Acme", state: "read" },
        { org: "cove", name: "Cove", state: "slow" },
      ],
      truncated: false,
    });
    const read = await p.compose!.recipients("");
    expect(read.list.map((one) => one.name)).toEqual(["Zed", "Rex", "Ann"]);
    expect(read.unread).toEqual(["Cove"]);
    expect(read.partial).toBe(true);
  });

  // A bot of this PC that sits in a seat of an organization.
  const seated = async (listed: object[]) => {
    const { calls } = port([]);
    calls.direct.recipients.mockResolvedValue({
      offered: true,
      recipients: listed,
      orgs: [{ org: "acme", name: "Acme", state: "read" }],
      truncated: false,
    });
    const of = arrivalsPort(
      {
        ...(calls as unknown as ArrivalsCalls),
        registrations: async () =>
          [
            { bot: "rex", state: "active", organization: "acme", seat: "s1" },
          ] as never,
      },
      (key) => key,
    );
    return (await of.compose!.recipients("")).list.map((one) => one.id);
  };

  it("keeps a bot of this PC where the server lists people only", async () => {
    expect(await seated([person("grn:root/iam/user/u-3", "Ann")])).toEqual([
      "rex",
      "grn:root/iam/user/u-3",
    ]);
  });

  it("offers a bot of this PC once where the server lists its seat", async () => {
    expect(
      await seated([person("grn:acme/iam/seat/s1", "Rex", { bot: true })]),
    ).toEqual(["grn:acme/iam/seat/s1"]);
  });

  it("offers every bot of this PC where the server has no messages", async () => {
    const { calls } = port([]);
    const of = arrivalsPort(
      {
        ...(calls as unknown as ArrivalsCalls),
        registrations: async () => [{ bot: "rex", state: "active" }] as never,
      },
      (key) => key,
    );
    const [rex] = (await of.compose!.recipients("")).list;
    expect(rex).toMatchObject({ id: "rex" });
    expect(rex!.space).toBeUndefined();
  });

  it("reads past the pages it opens with when asked", async () => {
    const { port: p, calls } = port([conversation()]);
    const [first] = (await p.read({ done: false })).rows;
    const page = (n: number) => ({
      ...sent(`m${n}`, false),
      at: new Date(Date.UTC(2027, 0, 1, 0, 0, n)).toISOString(),
    });
    let n = 12;
    calls.direct.conversation.mockImplementation(async () => {
      const one = talk([page(n)], { older: n > 1 ? `t${n}` : "" });
      n -= 1;
      return one;
    });
    expect(await p.thread!(first!)).toHaveLength(10);
    expect(p.earlier!.has(first!)).toBe(true);
    await p.earlier!.read(first!);
    expect(calls.direct.conversation).toHaveBeenLastCalledWith(
      "acme",
      "grn:root/iam/user/u-2",
      "t3",
    );
    // What came since is read again, and where older begins stays.
    n = 12;
    expect((await p.thread!(first!)).map((one) => one.id)[0]).toBe("m2");
    n = 1;
    await p.earlier!.read(first!);
    expect(p.earlier!.has(first!)).toBe(false);
  });

  it("offers this PC's bots where the people cannot be read", async () => {
    const { port: p, calls } = port([]);
    const failure = new Error("unreachable");
    calls.direct.recipients.mockRejectedValue(failure);
    const read = await p.compose!.recipients("");
    expect(read.failed).toBe(failure);
    expect(read.list.map((one) => one.id)).toEqual(["rex"]);
  });

  it("sends a person a message under the ID it was given", async () => {
    const { port: p, calls } = port([]);
    const to = { id: "grn:root/iam/user/u-2", name: "Seo", bot: false };
    await p.compose!.send({ ...to, org: "acme" }, "hello", "r-7");
    expect(calls.direct.send).toHaveBeenCalledWith({
      org: "acme",
      to: to.id,
      requestId: "r-7",
      body: "hello",
    });
    expect(calls.sendMail).not.toHaveBeenCalled();
    await expect(
      p.compose!.send({ ...to, org: "acme" }, "가".repeat(11000), "r-8"),
    ).rejects.toThrow("inbox.message.tooLong");
    expect(calls.direct.send).toHaveBeenCalledOnce();
  });

  it("sends a reply under the ID it is given", async () => {
    const { port: p, calls } = port([conversation()]);
    const [first] = (await p.read({ done: false })).rows;
    calls.direct.send.mockRejectedValueOnce(new Error("lost"));
    await expect(p.reply(first!, "on my way", "r-1")).rejects.toThrow("lost");
    expect(calls.mark).not.toHaveBeenCalled();
    await p.reply(first!, "on my way", "r-1");
    expect(calls.direct.send).toHaveBeenLastCalledWith({
      to: "grn:root/iam/user/u-2",
      org: "acme",
      requestId: "r-1",
      body: "on my way",
    });
    expect(calls.sendMail).not.toHaveBeenCalled();
    expect(calls.mark).toHaveBeenCalledWith({ ids: ["d1"], done: true });
  });

  it("offers this PC's bots before a server that does not answer", async () => {
    const { port: p, calls } = port([]);
    calls.direct.recipients.mockReturnValue(new Promise(() => {}));
    const early = vi.fn();
    void p.compose!.recipients("", early);
    await vi.waitFor(() => expect(early).toHaveBeenCalled());
    expect(early.mock.calls[0]![0]).toMatchObject({
      list: [{ id: "rex" }],
      partial: true,
    });
  });

  it("keeps a bot of this PC whose organization was not read", async () => {
    const { calls } = port([]);
    calls.direct.recipients.mockResolvedValue({
      offered: true,
      recipients: [],
      orgs: [{ org: "cove", name: "Cove", state: "slow" }],
      truncated: false,
    });
    const of = arrivalsPort(
      {
        ...(calls as unknown as ArrivalsCalls),
        registrations: async () =>
          [{ bot: "rex", state: "active", organization: "cove" }] as never,
      },
      (key) => key,
    );
    const { list } = await of.compose!.recipients("");
    expect(list.map((one) => one.id)).toEqual(["rex"]);
  });

  it("reads older pages once, and then only what came since", async () => {
    const { port: p, calls } = port([conversation()]);
    const [first] = (await p.read({ done: false })).rows;
    calls.direct.conversation
      .mockResolvedValueOnce(
        talk([sent("m2", false, "2027-01-01T09:00:02Z")], { older: "t" }),
      )
      .mockResolvedValueOnce(talk([sent("m1", true, "2027-01-01T09:00:01Z")]));
    expect(await p.thread!(first!)).toMatchObject([
      { text: "m1", from: { id: "owner" }, plain: true },
      { text: "m2", from: { name: "Seo" }, plain: true },
    ]);
    calls.direct.conversation.mockResolvedValueOnce(
      talk(
        [
          sent("m2", false, "2027-01-01T09:00:02Z"),
          sent("m3", false, "2027-01-01T09:00:03Z"),
        ],
        { older: "t" },
      ),
    );
    expect((await p.thread!(first!)).map((one) => one.id)).toEqual([
      "m1",
      "m2",
      "m3",
    ]);
    expect(calls.direct.conversation).toHaveBeenCalledTimes(3);
    expect(calls.exchanged).not.toHaveBeenCalled();
  });

  it("marks what another's words from outside are in", async () => {
    const { port: p, calls } = port([conversation()]);
    const [first] = (await p.read({ done: false })).rows;
    calls.direct.conversation.mockResolvedValueOnce(
      talk(
        [
          { ...sent("m1", true), outside: true },
          { ...sent("m2", false), outside: true },
          { ...sent("m3", false), outside: false },
        ],
        { bot: true },
      ),
    );
    expect((await p.thread!(first!)).map((one) => one.mark)).toEqual([
      undefined,
      "inbox.message.outside",
      undefined,
    ]);
  });

  it("names one who left and closes their conversation", async () => {
    const { port: p, calls } = port([
      conversation({
        reply: "none",
        from: { id: "u-2", name: "", bot: false, deleted: true },
      }),
    ]);
    const [first] = (await p.read({ done: false })).rows;
    expect(first).toMatchObject({
      closed: "person",
      from: { name: "inbox.row.left" },
    });
    // Deleted since the row was made: the conversation says so.
    calls.direct.conversation.mockResolvedValueOnce(
      talk([sent("m2", false)], { deleted: true, canSend: false }),
    );
    expect(await p.thread!(first!)).toMatchObject([
      { from: { name: "inbox.row.left" } },
    ]);
  });
});

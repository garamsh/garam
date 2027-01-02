import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Email, EmailSend, EmailThread as Thread } from "../core/botEmail";
import { LanguageProvider, translate } from "../i18n";
import { type EmailCore, EmailThread, threadOf } from "./EmailThread";

Element.prototype.scrollIntoView = () => {};

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
  localStorage.clear();
});

const minjun = { name: "김민준", address: "minjun@hanbit.kr", ascii: "" };
const roa = { name: "로아", address: "roa@agents.seum.kr", ascii: "" };

const came = (over: Partial<Email> = {}): Email => ({
  id: "e1",
  at: "2027-01-02T09:00:00Z",
  out: false,
  from: minjun,
  to: [roa],
  cc: [],
  replyTo: null,
  subject: "An order",
  text: "When does it arrive?",
  attachments: [],
  senderKnown: true,
  truncated: false,
  virus: false,
  spam: false,
  send: "",
  ...over,
});

const seoyeon = {
  grn: "grn:user:seoyeon",
  name: "박서연",
  you: true,
  since: null,
};

const asked = (over: Partial<EmailSend> = {}): EmailSend => ({
  id: "s1",
  at: "2027-01-02T10:00:00Z",
  state: "waiting",
  revision: 3,
  from: roa,
  to: [{ address: minjun.address, ascii: "", returned: false }],
  replyTo: "",
  subject: "Re: An order",
  text: "Tomorrow.\n\nAn AI of Seum wrote this email.",
  attachments: [],
  why: ["always_ask"],
  askedBy: [],
  deleted: false,
  again: false,
  ...over,
});

// A thread of a server that keeps what is pressed.
function draw(
  thread: Partial<Thread>,
  {
    language = "en",
    ...over
  }: Partial<EmailCore> & { language?: "en" | "ko" } = {},
) {
  localStorage.setItem("garam-desktop:language", language);
  const core = {
    answerEmailSend: vi.fn(async () => {}),
    saveEmailAttachment: vi.fn(async () => {}),
    emailIsNoSpam: vi.fn(async () => {}),
    deleteEmailThread: vi.fn(async () => {}),
    writeToReturned: vi.fn(async () => {}),
    organizationRole: vi.fn(async () => "member"),
    ...over,
    emailThread: vi.fn(
      over.emailThread ??
        // Each read answers objects of its own, as the core does.
        (async () =>
          structuredClone({
            known: true,
            gone: false,
            subject: "An order",
            emails: [],
            sends: [],
            sendsUnread: false,
            responsible: seoyeon,
            responsibleUnread: false,
            ...thread,
          })),
    ),
  };
  const answered = vi.fn();
  const { container } = render(
    <LanguageProvider
      core={{
        language: async () => language,
        setLanguage: async () => language,
      }}
    >
      <EmailThread
        core={core}
        at={{ org: "seum", bot: "roa", thread: "t1" }}
        when={(at) => at.slice(11, 16)}
        answered={answered}
      />
    </LanguageProvider>,
  );
  return { core, answered, container, user: userEvent.setup() };
}

describe("what a thread shows", () => {
  it("is in the order of time, each from whom it is, in full", async () => {
    draw({
      emails: [
        came({
          from: {
            name: "김민준",
            address: "minjun@한빛.kr",
            ascii: "minjun@xn--bj0bm14b.kr",
          },
        }),
        came({
          id: "e2",
          at: "2027-01-02T11:00:00Z",
          out: true,
          from: roa,
          to: [minjun],
          text: "It went.",
          send: "s0",
        }),
      ],
      // The send of the second email is said once.
      sends: [asked({ id: "s0", state: "sent" }), asked()],
    });
    const all = await screen.findAllByRole("article");
    expect(all.map((one) => one.getAttribute("aria-label"))).toEqual([
      "김민준",
      "로아",
      "로아",
    ]);
    expect(all[0]!.textContent).toContain(
      "김민준Outsideminjun@한빛.kr (minjun@xn--bj0bm14b.kr)09:00",
    );
    // Of one that is confirmed nothing is said.
    expect(all[0]!.textContent).not.toContain("confirmed");
    expect(all[1]!.textContent).toContain("Tomorrow.");
    expect(all[2]!.textContent).toContain("It went.");
    expect(all[2]!.textContent).not.toContain("Outside");
    expect(screen.getByRole("heading", { name: "An order" })).toBeTruthy();
  });

  it("is text alone, with what is not seen drawn", async () => {
    const { container } = draw({
      subject: "Pay\n\u202e",
      emails: [
        came({
          from: { ...minjun, name: "Kim\u200b" },
          text: '<img src="https://evil.example/p.png"> https://evil.example [x](https://evil.example) a\u202eb',
        }),
      ],
    });
    const body = await screen.findByText(/<img src=/);
    expect(body.textContent).toBe(
      '<img src="https://evil.example/p.png"> https://evil.example [x](https://evil.example) a[U+202E]b',
    );
    expect(container.querySelector("img, a, iframe")).toBeNull();
    expect(screen.getByRole("heading").textContent).toBe("Pay[U+000A][U+202E]");
    expect(screen.getByRole("article").textContent).toContain("Kim[U+200B]");
  });

  it("draws a run of what is not seen as one mark", async () => {
    const { container } = draw({
      emails: [came({ text: `a${"\u200b".repeat(300)}\u202e\u200bb` })],
    });
    const body = await screen.findByText(/^a/);
    expect(body.textContent).toBe("a[U+200B]×300[U+202E][U+200B]b");
    expect(container.querySelectorAll("[data-hidden-mark]")).toHaveLength(1);
  });

  it("folds a very long email, and never what is to go", async () => {
    const lines = Array.from({ length: 80 }, (_, at) => `line ${at}`);
    const wide = `${"가".repeat(3_999)}😀 the end`;
    const { user } = draw({
      emails: [
        came({ text: lines.join("\n") }),
        came({ id: "w", text: wide }),
        came({ id: "s", text: lines.slice(0, 60).join("\n") }),
      ],
      sends: [asked({ text: lines.join("\n") })],
    });
    const [long, broad, short, reply] = await screen.findAllByRole("article");
    expect(long!.textContent).toContain("line 59");
    expect(long!.textContent).not.toContain("line 60");
    // No half of a letter is left at the cut.
    expect(broad!.textContent).toMatch(/가Show all$/);
    expect(within(short!).queryByRole("button")).toBeNull();
    expect(reply!.textContent).toContain("line 79");
    expect(within(reply!).queryByText("Show all")).toBeNull();

    await user.click(within(long!).getByRole("button", { name: "Show all" }));
    expect(long!.textContent).toContain("line 79");
    await user.click(within(long!).getByRole("button", { name: "Show less" }));
    expect(long!.textContent).not.toContain("line 79");
  });

  it("names the address an answer would go to where that is another", async () => {
    const to = (address: string, ascii = "") => ({ name: "", address, ascii });
    draw({
      emails: [
        came({ id: "a", replyTo: to("help@hanbit.kr") }),
        came({ id: "b", replyTo: to("MinJun@hanbit.kr") }),
        came({
          id: "c",
          from: to("kim@한빛.kr", "kim@xn--bj0bm14b.kr"),
          replyTo: to("kim@xn--bj0bm14b.kr"),
        }),
        came({ id: "d", out: true, from: roa, replyTo: to("x@seum.kr") }),
      ],
    });
    const all = await screen.findAllByRole("article");
    expect(all[0]!.textContent).toContain("Reply addresshelp@hanbit.kr");
    // Nobody else's address comes with it.
    expect(all[0]!.textContent).not.toContain(roa.address);
    for (const one of all.slice(1))
      expect(one.textContent).not.toContain("Reply address");
  });

  it("shows what came where what is to go could not be read", async () => {
    draw({ emails: [came()], sendsUnread: true });
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Couldn’t read what the bot asked to send.",
    );
    expect(screen.getByText("When does it arrive?")).toBeTruthy();
    cleanup();
    draw({ emails: [came()] });
    await screen.findByText("When does it arrive?");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("opens at its end, or where the first that waits begins", async () => {
    const shown: [string, unknown][] = [];
    vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(function (
      this: Element,
      how,
    ) {
      shown.push([this.textContent ?? "", how]);
    });
    draw({ emails: [came()], sends: [asked({ state: "sent" })] });
    await waitFor(() => expect(shown).toEqual([["", { block: "end" }]]));
    cleanup();
    shown.length = 0;
    draw({
      emails: [came()],
      sends: [
        asked({ id: "a", state: "sent", text: "Gone." }),
        asked({ id: "b", state: "unclear", text: "The first." }),
        asked({ id: "c", text: "The second." }),
      ],
    });
    await waitFor(() => expect(shown).toHaveLength(1));
    expect(shown[0]![0]).toContain("The first.");
    expect(shown[0]![0]).not.toContain("The second.");
    expect(shown[0]![1]).toEqual({ block: "start" });
  });

  it("says what is not there, and who is not confirmed", async () => {
    draw({
      emails: [
        came({ id: "v", virus: true, text: "", senderKnown: false }),
        came({ id: "u", text: "Half", truncated: true, senderKnown: false }),
      ],
    });
    const [virus, unsure] = await screen.findAllByRole("article");
    expect(virus!.textContent).toContain("It had a virus, so it was deleted.");
    expect(virus!.textContent).not.toContain("could not be confirmed");
    expect(unsure!.textContent).toContain("The sender could not be confirmed");
    expect(unsure!.textContent).toContain(
      "It was too long, so its end is not here.",
    );
  });

  it("names everyone it went to where that was not the bot alone", async () => {
    draw({
      emails: [
        came({ id: "a" }),
        came({
          id: "b",
          to: [roa, { name: "", address: "two@hanbit.kr", ascii: "" }],
        }),
        came({
          id: "c",
          cc: [{ name: "", address: "three@hanbit.kr", ascii: "" }],
        }),
      ],
    });
    const [alone, several, copied] = await screen.findAllByRole("article");
    expect(alone!.textContent).not.toContain(roa.address);
    expect(several!.textContent).toContain("Toroa@agents.seum.krtwo@hanbit.kr");
    expect(copied!.textContent).toContain(
      "Toroa@agents.seum.krCcthree@hanbit.kr",
    );
  });

  it("is nothing where the server has no email", async () => {
    const { core, container } = draw({ known: false });
    await waitFor(() => expect(core.emailThread).toHaveBeenCalled());
    await waitFor(() => expect(container.textContent).toBe(""));
  });

  it("says so where it was deleted or is another's", async () => {
    const { container } = draw({ gone: true, subject: "" });
    await screen.findByText(
      "These emails were deleted, or you can’t read them anymore.",
    );
    expect(container.querySelector("h2, article")).toBeNull();
  });

  it("says why it could not be read", async () => {
    draw(
      {},
      {
        emailThread: async () => {
          throw new Error("no connection");
        },
      },
    );
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Couldn’t read the emails: no connection",
    );
  });

  it("keeps what was read where a later read fails, and says why", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const whole = {
      known: true,
      gone: false,
      subject: "An order",
      emails: [came()],
      sends: [],
      sendsUnread: false,
      responsible: null,
      responsibleUnread: false,
    };
    const emailThread = vi
      .fn<EmailCore["emailThread"]>()
      .mockResolvedValueOnce(whole)
      .mockRejectedValueOnce(
        new Error('Get "https://api.garam.sh/v1/x": dial tcp: timeout'),
      )
      .mockResolvedValue(whole);
    draw({}, { language: "ko", emailThread });
    await screen.findByText("When does it arrive?");
    expect(screen.queryByRole("alert")).toBeNull();
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    // The reason is in the reader's language too.
    expect(screen.getByRole("alert").textContent).toBe(
      `메일을 읽지 못했습니다: ${translate("ko", "error.unreached.garam")}`,
    );
    expect(screen.getByText("When does it arrive?")).toBeTruthy();
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("saves an attachment that was kept, and says why it could not", async () => {
    const save = vi
      .fn<EmailCore["saveEmailAttachment"]>()
      .mockResolvedValueOnce()
      .mockRejectedValueOnce(new Error("the disk is full"));
    const { user } = draw(
      {
        emails: [
          came({
            attachments: [
              { id: "f1", name: "a.pdf", size: 2048, kept: true },
              { id: "f2", name: "b.pdf", size: 0, kept: false },
            ],
          }),
        ],
      },
      { saveEmailAttachment: save },
    );
    const button = await screen.findByRole("button", { name: "Save a.pdf" });
    expect(screen.queryByRole("button", { name: "Save b.pdf" })).toBeNull();
    expect(screen.getByRole("list", { name: "Attachments" }).textContent).toBe(
      "a.pdf2 KBb.pdfNot kept",
    );
    await user.click(button);
    expect(save).toHaveBeenCalledWith("seum", "roa", {
      email: "e1",
      send: "",
      attachment: "f1",
      name: "a.pdf",
    });
    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(button);
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Couldn’t save it: the disk is full",
    );
  });
});

describe("what waits for a press", () => {
  it("is shown whole, as it goes, and goes as it was shown", async () => {
    const { core, answered, user } = draw({
      emails: [came()],
      sends: [
        asked({
          attachments: [{ id: "f9", name: "bill.pdf", size: 10, kept: true }],
          why: ["attachment", "not_sender"],
        }),
      ],
    });
    const reply = (await screen.findAllByRole("article"))[1]!;
    expect(reply.textContent).toContain("A reply 로아 wrote");
    expect(reply.textContent).toContain("Tominjun@hanbit.kr");
    expect(reply.textContent).toContain("From로아 roa@agents.seum.kr");
    expect(reply.textContent).toContain("SubjectRe: An order");
    expect(reply.textContent).toContain("bill.pdf");
    // To its last line, with nothing to unfold.
    expect(reply.textContent).toContain("An AI of Seum wrote this email.");
    expect(reply.textContent).toContain(
      "It has an attachmentNot the sender of the email",
    );
    expect(within(reply).queryByRole("radio")).toBeNull();

    await user.click(
      within(reply).getByRole("button", { name: "Save bill.pdf" }),
    );
    expect(core.saveEmailAttachment).toHaveBeenCalledWith("seum", "roa", {
      email: "",
      send: "s1",
      attachment: "f9",
      name: "bill.pdf",
    });
    const before = core.emailThread.mock.calls.length;
    await user.click(within(reply).getByRole("button", { name: "Allow" }));
    expect(core.answerEmailSend).toHaveBeenCalledWith("seum", "roa", "s1", {
      answer: "send",
      revision: 3,
      toReplyTo: false,
    });
    await waitFor(() => expect(answered).toHaveBeenCalled());
    expect(core.emailThread.mock.calls.length).toBeGreaterThan(before);
  });

  it("is denied with no more asked", async () => {
    const { core, user } = draw({ sends: [asked()] });
    expect(await screen.findByText("An email 로아 wrote")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Deny" }));
    expect(core.answerEmailSend).toHaveBeenCalledWith("seum", "roa", "s1", {
      answer: "refuse",
      revision: 3,
      toReplyTo: false,
    });
  });

  it("offers both addresses where the reply address differs", async () => {
    const { core, user } = draw({
      emails: [
        came({
          replyTo: {
            name: "",
            address: "help@한빛.kr",
            ascii: "help@xn--bj0bm14b.kr",
          },
        }),
      ],
      sends: [
        asked({
          to: [
            { address: "copied@hanbit.kr", ascii: "", returned: false },
            { address: "Minjun@hanbit.kr", ascii: "", returned: false },
          ],
          replyTo: "help@한빛.kr",
          why: ["reply_to_differs"],
        }),
      ],
    });
    const [from, other] = await screen.findAllByRole("radio");
    expect((from as HTMLInputElement).checked).toBe(true);
    expect(from!.closest("label")!.textContent).toBe("Minjun@hanbit.kr");
    expect(other!.closest("label")!.textContent).toBe(
      "help@한빛.kr (help@xn--bj0bm14b.kr)",
    );
    // Whom else it goes to is no choice.
    expect(screen.getByText("copied@hanbit.kr").closest("label")).toBeNull();
    expect(
      screen.getByText("The reply address differs from the sender’s"),
    ).toBeTruthy();
    await user.click(other!);
    await user.click(screen.getByRole("button", { name: "Allow" }));
    expect(core.answerEmailSend).toHaveBeenLastCalledWith("seum", "roa", "s1", {
      answer: "send",
      revision: 3,
      toReplyTo: true,
    });
    await waitFor(() =>
      expect(
        (screen.getByRole("button", { name: "Deny" }) as HTMLButtonElement)
          .disabled,
      ).toBe(false),
    );
    await user.click(screen.getByRole("button", { name: "Deny" }));
    expect(core.answerEmailSend).toHaveBeenLastCalledWith("seum", "roa", "s1", {
      answer: "refuse",
      revision: 3,
      toReplyTo: false,
    });
  });

  it.each([
    ["a From that it does not go to", ["other@hanbit.kr"], [minjun]],
    [
      "two that ask for answers at one address",
      [minjun.address],
      [minjun, { name: "", address: "two@hanbit.kr", ascii: "" }],
    ],
    ["an email that is not there", [minjun.address], []],
  ])("offers no choice of address for %s", async (_, to, froms) => {
    const { core, user } = draw({
      emails: froms.map((from, at) =>
        came({
          id: `e${at}`,
          from,
          replyTo: { name: "", address: "help@hanbit.kr", ascii: "" },
        }),
      ),
      sends: [
        asked({
          to: to.map((address) => ({ address, ascii: "", returned: false })),
          replyTo: "help@hanbit.kr",
        }),
      ],
    });
    const allow = await screen.findByRole("button", { name: "Allow" });
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.getAllByRole("article").at(-1)!.textContent).toContain(
      `To${to[0]}`,
    );
    await user.click(allow);
    expect(core.answerEmailSend).toHaveBeenCalledWith("seum", "roa", "s1", {
      answer: "send",
      revision: 3,
      toReplyTo: false,
    });
  });

  it("takes an address for the same in any letters and either form", async () => {
    const party = (address: string, ascii = "") => ({
      name: "",
      address,
      ascii,
    });
    const from = party("kim@한빛.kr", "kim@xn--bj0bm14b.kr");
    draw({
      emails: [
        came({ from, replyTo: party("Help@Hanbit.kr") }),
        // Another from the same person, and one the bot sent.
        came({
          id: "e2",
          from: party("KIM@한빛.kr", "KIM@xn--bj0bm14b.kr"),
          replyTo: party("help@hanbit.kr"),
        }),
        came({
          id: "e3",
          out: true,
          from: roa,
          replyTo: party("help@hanbit.kr"),
        }),
      ],
      sends: [
        asked({
          to: [
            { address: "Kim@xn--bj0bm14b.kr", ascii: "", returned: false },
            { address: "copied@hanbit.kr", ascii: "", returned: false },
          ],
          replyTo: "help@hanbit.KR",
        }),
      ],
    });
    const [own, other] = await screen.findAllByRole("radio");
    expect(own!.closest("label")!.textContent).toBe("Kim@xn--bj0bm14b.kr");
    expect(other!.closest("label")!.textContent).toBe("Help@Hanbit.kr");
  });

  it("forgets the address picked of what has changed since", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const replyTo = { name: "", address: "help@hanbit.kr", ascii: "" };
    let revision = 3;
    const { user } = draw(
      {},
      {
        emailThread: async () => ({
          known: true,
          gone: false,
          subject: "An order",
          emails: [came({ replyTo })],
          sends: [asked({ replyTo: replyTo.address, revision })],
          sendsUnread: false,
          responsible: seoyeon,
          responsibleUnread: false,
        }),
      },
    );
    const checked = () =>
      screen
        .getAllByRole("radio")
        .map((one) => (one as HTMLInputElement).checked);
    await user.click((await screen.findAllByRole("radio"))[1]!);
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    expect(checked()).toEqual([false, true]);
    revision = 4;
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    expect(checked()).toEqual([true, false]);
  });

  it("takes one press, and no other until it is read again", async () => {
    let finish = () => {};
    let read = () => {};
    let reads = 0;
    const sends = () => [asked({ text: `Read ${reads}.` })];
    const { core, user } = draw(
      {},
      {
        answerEmailSend: vi.fn(
          () => new Promise<void>((done) => (finish = done)),
        ),
        emailThread: async () => {
          reads += 1;
          if (reads > 1) await new Promise<void>((done) => (read = done));
          return {
            known: true,
            gone: false,
            subject: "An order",
            emails: [],
            sends: sends(),
            sendsUnread: false,
            responsible: seoyeon,
            responsibleUnread: false,
          };
        },
      },
    );
    const locked = () =>
      screen
        .getAllByRole("button", { name: /^(Allow|Deny)$/ })
        .map((one) => (one as HTMLButtonElement).disabled);
    await user.click(await screen.findByRole("button", { name: "Allow" }));
    expect(locked()).toEqual([true, true]);
    await act(async () => finish());
    await waitFor(() => expect(reads).toBe(2));
    expect(locked()).toEqual([true, true]);
    await user.click(screen.getByRole("button", { name: "Allow" }));
    expect(core.answerEmailSend).toHaveBeenCalledTimes(1);
    await act(async () => read());
    await screen.findByText("Read 2.");
    expect(locked()).toEqual([false, false]);
  });

  it("offers nothing to press to who does not answer for it", async () => {
    const replyTo = { name: "", address: "help@hanbit.kr", ascii: "" };
    const emails = [came({ replyTo })];
    const sends = [asked({ replyTo: replyTo.address })];
    draw({
      emails,
      sends,
      responsible: { ...seoyeon, name: "민수\u200b", you: false },
    });
    expect(await screen.findByText("민수[U+200B] answers this.")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.getAllByRole("article")[1]!.textContent).toContain(
      `To${minjun.address}`,
    );
    cleanup();
    draw({ emails, sends, responsible: null });
    await screen.findByText("Nobody is named to answer this.");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says that it cannot tell of a press that got no answer", async () => {
    const lost = Object.assign(new Error("timeout"), {
      cause: { code: "email.answer_unknown" },
    });
    const { user } = draw(
      { sends: [asked()] },
      {
        answerEmailSend: async () => {
          throw lost;
        },
      },
    );
    await user.click(await screen.findByRole("button", { name: "Allow" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "The connection was lost, so it isn’t known whether that was done. Read it again before you answer.",
    );
  });

  it("says that a reason it does not know waits for a press", async () => {
    draw({ sends: [asked({ why: ["a_later_reason"] })] });
    expect(await screen.findByText("It waits for a press")).toBeTruthy();
  });

  it("says so where something of it is not seen", async () => {
    draw({ sends: [asked({ subject: "Re:\u200b" })] });
    expect(
      await screen.findByText("There are invisible characters."),
    ).toBeTruthy();
    cleanup();
    draw({ sends: [asked()] });
    await screen.findByRole("button", { name: "Allow" });
    expect(screen.queryByText("There are invisible characters.")).toBeNull();
  });

  it("says why a press did not go through, and reads it again", async () => {
    const changed = Object.assign(new Error("changed"), {
      cause: { code: "email.send_changed" },
    });
    const { core, answered, user } = draw(
      { sends: [asked()] },
      {
        answerEmailSend: async () => {
          throw changed;
        },
      },
    );
    await user.click(await screen.findByRole("button", { name: "Allow" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Couldn’t do that: It changed since you saw it. Read it again.",
    );
    expect(answered).not.toHaveBeenCalled();
    await waitFor(() => expect(core.emailThread).toHaveBeenCalledTimes(2));
  });

  it("is sent again or left where nobody knows whether it went", async () => {
    const { core, user } = draw({
      sends: [asked({ state: "unclear", replyTo: "other@hanbit.kr" })],
    });
    await user.click(
      await screen.findByRole("button", { name: "Send it again" }),
    );
    expect(core.answerEmailSend).toHaveBeenLastCalledWith("seum", "roa", "s1", {
      answer: "send_again",
      revision: 3,
      toReplyTo: false,
    });
    expect(
      screen.getByText("It isn’t known whether it was sent."),
    ).toBeTruthy();
    expect(screen.queryByText("Set to “Always ask”")).toBeNull();
    expect(screen.queryByRole("radio")).toBeNull();
    await user.click(
      screen.getByRole("button", { name: "End without sending it" }),
    );
    expect(core.answerEmailSend).toHaveBeenLastCalledWith("seum", "roa", "s1", {
      answer: "end",
      revision: 3,
      toReplyTo: false,
    });
  });
});

describe("where a send stands", () => {
  it.each([
    [{ state: "delayed" }, "It goes once email works on its domain again."],
    [{ state: "sending" }, "Sending it now."],
    [{ state: "sent" }, "Sent"],
    [{ state: "refused" }, "Denied"],
    [{ state: "lapsed" }, "Nobody answered in time, so it was not sent."],
    [{ state: "failed" }, "It was not sent."],
    [{ state: "ended" }, "Ended without sending it again"],
    [{ state: "ended", again: true }, "Sent again"],
    [{ state: "a_later_state" }, "Update the app to see how this stands."],
    [{ state: "returned" }, "It came back."],
    [
      {
        state: "returned",
        to: [
          { address: "a@hanbit.kr", ascii: "", returned: true },
          { address: "b@hanbit.kr", ascii: "", returned: false },
        ],
      },
      "It came back from a@hanbit.kr.",
    ],
    [
      { state: "refused", deleted: true, text: "" },
      "What it said was deleted for its age.",
    ],
  ])("%o is said with no press", async (over, words) => {
    draw({ sends: [asked(over)] });
    expect(await screen.findByText(words)).toBeTruthy();
    expect(
      within(screen.getByRole("article")).queryByRole("button"),
    ).toBeNull();
  });

  it("says of an email that went that it came back", async () => {
    draw({
      emails: [came({ out: true, from: roa, to: [minjun], send: "s1" })],
      sends: [
        asked({
          state: "returned",
          to: [{ address: minjun.address, ascii: "", returned: true }],
        }),
      ],
    });
    expect(
      await screen.findByText("It came back from minjun@hanbit.kr."),
    ).toBeTruthy();
    expect(screen.getAllByRole("article")).toHaveLength(1);
  });
});

describe("what may be done to a thread", () => {
  it("shows the emails where who answers was not read, and offers nothing of theirs", async () => {
    draw({
      emails: [came()],
      sends: [asked()],
      responsible: null,
      responsibleUnread: true,
    });
    expect(
      await screen.findByText("Who answers this couldn’t be read."),
    ).toBeTruthy();
    expect(screen.getAllByRole("article")).toHaveLength(2);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("takes one out of the spam folder, which is all that is offered", async () => {
    const { core, answered, user } = draw({ emails: [came({ spam: true })] });
    const button = await screen.findByRole("button", { name: "Not spam" });
    expect(screen.getAllByRole("button")).toEqual([button]);
    await user.click(button);
    expect(core.emailIsNoSpam).toHaveBeenCalledWith("seum", "roa", "e1");
    await waitFor(() => expect(answered).toHaveBeenCalled());
    await waitFor(() => expect(core.emailThread).toHaveBeenCalledTimes(2));
  });

  it("offers neither to who does not answer for the email", async () => {
    const responsible = { ...seoyeon, you: false };
    draw({ emails: [came({ spam: true })], responsible });
    await screen.findByRole("article");
    expect(screen.queryByRole("button")).toBeNull();
    cleanup();
    draw({ emails: [came()], responsible });
    await screen.findByRole("article");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("deletes one whose emails are not all spam", async () => {
    draw({ emails: [came({ spam: true }), came({ id: "b" })] });
    expect(await screen.findByRole("button", { name: "Delete" })).toBeTruthy();
    const [first, second] = screen.getAllByRole("article");
    const no = { name: "Not spam" };
    expect(within(first!).getByRole("button", no)).toBeTruthy();
    expect(within(second!).queryByRole("button", no)).toBeNull();
  });

  it("says why it stays in the spam folder", async () => {
    const { user } = draw(
      { emails: [came({ spam: true })] },
      {
        emailIsNoSpam: async () => {
          throw new Error("no connection");
        },
      },
    );
    await user.click(await screen.findByRole("button", { name: "Not spam" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Couldn’t do that: no connection",
    );
  });

  it("deletes it once that is confirmed", async () => {
    const { core, answered, user } = draw({
      emails: [came()],
      sends: [asked({ state: "sent" })],
    });
    await user.click(await screen.findByRole("button", { name: "Delete" }));
    const first = await screen.findByRole("alertdialog");
    expect(first.textContent).toContain(
      "Delete all the emails of this thread (2) for good?",
    );
    expect(first.textContent).toContain(
      "Their attachments go too. They can’t be had again.",
    );
    await user.click(within(first).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(core.deleteEmailThread).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Delete" }));
    const second = await screen.findByRole("alertdialog");
    await user.click(within(second).getByRole("button", { name: "Delete" }));
    expect(core.deleteEmailThread).toHaveBeenCalledWith("seum", "roa", "t1");
    await waitFor(() => expect(answered).toHaveBeenCalled());
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  });

  it("holds the dialog until it is deleted", async () => {
    let end = () => {};
    const { user } = draw(
      { sends: [asked({ state: "sent" })] },
      {
        deleteEmailThread: () =>
          new Promise<void>((done) => {
            end = done;
          }),
      },
    );
    await user.click(await screen.findByRole("button", { name: "Delete" }));
    const open = await screen.findByRole("alertdialog");
    await user.click(within(open).getByRole("button", { name: "Delete" }));
    for (const one of within(open).getAllByRole<HTMLButtonElement>("button"))
      expect(one.disabled).toBe(true);
    await user.keyboard("{Escape}");
    expect(screen.getByRole("alertdialog")).toBe(open);
    end();
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  });

  it.each([
    [new Error("not yours"), "Couldn’t delete them: not yours"],
    [
      Object.assign(new Error("cut"), {
        cause: { code: "email.answer_unknown" },
      }),
      "The connection was lost, so it isn’t known whether they were deleted.",
    ],
  ])(
    "says in the dialog of %s what it means, and reads again",
    async (error, words) => {
      const { core, answered, user } = draw(
        { emails: [came()] },
        {
          deleteEmailThread: async () => {
            throw error;
          },
        },
      );
      await user.click(await screen.findByRole("button", { name: "Delete" }));
      const open = await screen.findByRole("alertdialog");
      await user.click(within(open).getByRole("button", { name: "Delete" }));
      expect((await within(open).findByRole("alert")).textContent).toBe(words);
      expect(answered).toHaveBeenCalled();
      await waitFor(() => expect(core.emailThread).toHaveBeenCalledTimes(2));
    },
  );

  const back = asked({
    state: "returned",
    to: [
      { address: "a@hanbit.kr", ascii: "", returned: true },
      { address: "b@hanbit.kr", ascii: "", returned: false },
    ],
  });

  it("lets an administrator write again to an address that it came back from", async () => {
    const { core, user } = draw(
      { sends: [back] },
      { organizationRole: async () => "admin" },
    );
    await user.click(
      await screen.findByRole("button", {
        name: "Write to this address again",
      }),
    );
    expect(
      (core.writeToReturned as ReturnType<typeof vi.fn>).mock.calls,
    ).toEqual([["seum", "a@hanbit.kr"]]);
    expect((await screen.findByRole("status")).textContent).toBe(
      "The organization’s bots can write to it again.",
    );
    expect(
      screen.queryByRole("button", { name: "Write to this address again" }),
    ).toBeNull();
  });

  it("asks for each address, and then for those alone that did not go through", async () => {
    const wrote: string[] = [];
    let down = true;
    const { user } = draw(
      {
        sends: [
          asked({
            state: "returned",
            to: ["a", "b", "c"].map((one) => ({
              address: `${one}@hanbit.kr`,
              ascii: "",
              returned: true,
            })),
          }),
        ],
      },
      {
        organizationRole: async () => "admin",
        writeToReturned: async (_, address) => {
          wrote.push(address);
          if (down && address !== "b@hanbit.kr")
            throw new Error("no connection");
        },
      },
    );
    const button = await screen.findByRole("button", {
      name: "Write to this address again",
    });
    await user.click(button);
    expect((await screen.findByRole("alert")).textContent).toBe(
      "a@hanbit.kr: Couldn’t do that: no connection\nc@hanbit.kr: Couldn’t do that: no connection",
    );
    expect(wrote.splice(0)).toEqual([
      "a@hanbit.kr",
      "b@hanbit.kr",
      "c@hanbit.kr",
    ]);
    down = false;
    await user.click(button);
    expect(await screen.findByRole("status")).toBeTruthy();
    expect(wrote).toEqual(["a@hanbit.kr", "c@hanbit.kr"]);
  });

  it("says that bots write again only once they may", async () => {
    let end = () => {};
    const { user } = draw(
      { sends: [back] },
      {
        organizationRole: async () => "admin",
        writeToReturned: () =>
          new Promise<void>((done) => {
            end = done;
          }),
      },
    );
    const button = await screen.findByRole<HTMLButtonElement>("button", {
      name: "Write to this address again",
    });
    await user.click(button);
    expect(button.disabled).toBe(true);
    expect(screen.queryByRole("status")).toBeNull();
    end();
    expect(await screen.findByRole("status")).toBeTruthy();
  });

  it.each([
    ["a member", async () => "member"],
    [
      "one whose role is not read",
      async () => {
        throw new Error("unreachable");
      },
    ],
  ])("offers %s no such thing", async (_, role) => {
    const organizationRole = vi.fn(role);
    draw({ sends: [back] }, { organizationRole });
    await screen.findByText("It came back from a@hanbit.kr.");
    await Promise.allSettled(
      organizationRole.mock.results.map((one) => one.value as Promise<string>),
    );
    expect(organizationRole).toHaveBeenCalledWith("seum");
    expect(
      screen.queryByRole("button", { name: "Write to this address again" }),
    ).toBeNull();
  });
});

it("says who asked beside why it waits, and no more once that is past", async () => {
  const askedBy = ["Seoyeon\u202e", "Minsu"];
  draw({ sends: [asked({ askedBy }), asked({ id: "b" })] });
  const [named, unnamed] = await screen.findAllByRole("article");
  const why = within(named!)
    .getByRole("button", { name: "Allow" })
    .getAttribute("aria-describedby");
  expect(document.getElementById(why!)!.textContent).toBe(
    "Asked for by Seoyeon[U+202E], MinsuSet to “Always ask”",
  );
  expect(unnamed!.textContent).not.toContain("Asked for by");
  cleanup();
  draw({ sends: [asked({ askedBy, state: "unclear" })] });
  await screen.findByRole("button", { name: "Send it again" });
  expect(screen.queryByText(/Asked for by/)).toBeNull();
});

it("is in Korean", async () => {
  draw(
    {
      emails: [came({ senderKnown: false })],
      sends: [
        asked({
          replyTo: "other@hanbit.kr",
          askedBy: ["박서연", ""],
          why: [
            "always_ask",
            "not_sender",
            "sender_unknown",
            "reply_to_differs",
            "attachment",
            "read_others",
          ],
        }),
      ],
    },
    { language: "ko" },
  );
  expect(await screen.findByText("로아가 쓴 답장")).toBeTruthy();
  const [email, reply] = screen.getAllByRole("article");
  expect(email!.textContent).toContain("김민준외부minjun@hanbit.kr");
  expect(within(reply!).getByRole("button", { name: "허용" })).toBeTruthy();
  expect(within(reply!).getByRole("button", { name: "거부" })).toBeTruthy();
  expect(reply!.textContent).toContain("받는 사람");
  expect(reply!.textContent).toContain(
    "부탁한 사람: 박서연, 이름을 알 수 없는 사람“항상 물어보기”로 두었습니다받은 메일의 보낸 사람이 아닙니다보낸 사람을 확인하지 못했습니다답장 주소가 보낸 주소와 다릅니다첨부 파일이 있습니다다른 사람의 메일도 읽고 쓴 글입니다",
  );
});

it("knows a thread by its link alone", () => {
  expect(threadOf("grn:seum/iam/bot/roa/email-thread/t1#email=e1")).toEqual({
    org: "seum",
    bot: "roa",
    thread: "t1",
  });
  expect(threadOf("grn:seum/iam/bot/roa")).toBeUndefined();
  expect(threadOf("grn:seum/iam/task/t1")).toBeUndefined();
});

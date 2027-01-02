import { sectionsOf, yoursCount } from "@garam/design/arrivals/group";
import type {
  InboxRead,
  InboxRow,
  OwnTask,
  RowWhat,
  Sender,
} from "@garam/design/arrivals/model";
import type { InboxPort } from "@garam/design/arrivals/port";
import { written } from "@garam/design/lib/hidden-marks";

import { MyInboxService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as inbox from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/inbox";
import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import type { EmailThreadLine } from "../core/botEmail";
import type { WorkTaskCalls } from "../core/workTasks";
import { OWNER } from "../core/hub";
import { telling } from "../core/tasks";
import { call } from "../cowork/coworkRefusal";
import type { Application } from "./applications";
import {
  conversationOf,
  directMessages,
  type MessagingCalls,
} from "./directMessages";

export interface ArrivalsCalls extends MessagingCalls {
  list: (done: boolean) => Promise<inbox.List>;
  mark: (marks: inbox.Marks) => Promise<void>;
  tasks: Pick<WorkTaskCalls, "list" | "task" | "answer" | "comment" | "move">;
  // The applications for the seats the reader keeps.
  applications?: () => Promise<{
    list: readonly Application[];
    failure?: unknown;
  }>;
  // What is taken for spam in the email of the reader's bots, and of
  // those the links are of.
  spam?: (links: readonly string[]) => Promise<readonly SpamLine[]>;
  // Replies to a comment of a page of an organization.
  replyPage: (
    org: string,
    page: string,
    comment: string,
    body: string,
  ) => Promise<void>;
}

// A thread of a bot's spam folder.
export interface SpamLine {
  org: string;
  bot: string;
  thread: EmailThreadLine;
}

export const myInboxCalls = {
  list: MyInboxService.List,
  mark: (marks: inbox.Marks) => telling(MyInboxService.Mark(marks)),
};

// What a row of a thing that waits on this PC is headed by where the
// thing gives no title of its own.
export type HeldWord = `inbox.row.${string}`;

// How often the lists are read again.
export const EVERY = 5_000;

// What is said of a thing done with an organization's data. garam may
// name more of them than this build knows.
const COMPANY: readonly string[] = [
  "export_asked",
  "export_downloaded",
  "export_failed",
  "email_domain_asked",
  "email_domain_stopped",
  "email_domain_ended",
  "email_domain_mx_gone",
  "email_stopped",
  "email_reported",
  "email_unowned",
];

// What is told of a bot's email. garam may name more of them too.
const EMAIL_NOTICES: readonly string[] = [
  "responsible_changed",
  "reader_added",
  "unreadable",
];

const TASK = /^(?:task:|grn:[^/]+\/iam\/task\/)([^#]+)/;
// A page of this PC's own is linked with no organization.
const COMMENT = /(?:^page\/|\/iam\/document\/)([^#]+)#comment=(.+)$/;
const MOVES: readonly string[] = ["assign", "return", "reopen"];

// Whether a row is of a bot's email or an organization's.
const ofEmail = ({ of }: inbox.Row) =>
  of.type.startsWith("email") || !!of.company?.startsWith("email_");

function whatOf(row: inbox.Row): RowWhat {
  const { type, move, event, mentioned } = row.of;
  if (row.of.source?.startsWith("seat")) return "seat";
  if (row.of.source) return row.kind === "request" ? "permission" : "question";
  if (type === "move" && move) return move as RowWhat;
  if (type === "comment") return mentioned ? "mention" : "comment";
  if (type === "event") {
    // garam names two events in the past tense, the screens do not.
    if (event === "mentioned") return "mention";
    if (event === "replied") return "reply";
    return event as RowWhat;
  }
  if (type === "mail") return "mail";
  if (type === "email") return "email";
  if (type === "email_send") return "send";
  // An organization's email is no data of it to open.
  if (row.of.company === "email_unowned") return "email_unowned";
  if (ofEmail(row)) return "email_notice";
  if (type === "company") return "company";
  if (type === "announcement") return "announcement";
  if (type === "request") return "permission";
  return "question";
}

function opensOf(row: inbox.Row): InboxRow["opens"] {
  // A thread of email is read in the pane, and what is told of a bot's
  // email is in no chat of it.
  if (ofEmail(row)) return undefined;
  if (TASK.test(row.link)) return "task";
  if (row.link.startsWith("page/") || row.link.includes("/iam/document/"))
    return "page";
  if (row.link.includes("/iam/bot/")) return "chat";
  return undefined;
}

const sender = (from: inbox.Sender): Sender => ({
  id: from.id,
  name: from.name,
  bot: from.bot,
});

// Who wrote an email. One from outside has no ID of garam's, and what
// they call themselves may hold characters that are not seen.
const writer = (from: inbox.Sender): Sender => ({
  ...sender(from),
  id: from.id || from.address || "",
  name: written(from.name || from.address || ""),
  outside: !from.id,
});

// The words of the mark on a sender from outside the organization, or
// one the server could not tell, whose message shows folded.
const STANDINGS: Record<string, string> = {
  out_of_org: "inbox.outOfOrg",
  unknown: "inbox.unknownSender",
};

// The ID of the row of an application, which garam keeps no marks of
// and this PC none.
const APPLICATION = "application:";

// The ID of the line of a thread of spam, which nothing marks.
const SPAM = "spam:";

// Whether garam's own count leaves a row out: one of this PC's, or an
// application, of which it keeps no row.
const onlyHere = ({ id }: InboxRow) =>
  id.startsWith("pc:") || id.startsWith(APPLICATION);

// The shared Inbox's port over the core's list of garam's rows and this
// PC's. `word` says a title or a name in the app's words, and
// `botsHere` says this PC runs bots of its own.
export function arrivalsPort(
  calls: ArrivalsCalls,
  word: (key: string) => string,
  botsHere = true,
): InboxPort {
  const messaging = directMessages(calls, word, botsHere);
  // Who did a thing, a deleted account's by what is said of one.
  const named = (from: inbox.Sender): Sender =>
    sender(from.deleted ? { ...from, name: word("inbox.row.left") } : from);

  const titleOf = ({ title, of }: inbox.Row) => {
    const { type, source, event, company = "" } = of;
    if (type === "company")
      return word(`inbox.row.${COMPANY.includes(company) ? company : type}`);
    if (type === "email_notice") {
      const notice = of.emailNotice ?? "";
      return word(
        `inbox.row.email_${EMAIL_NOTICES.includes(notice) ? notice : "notice"}`,
      );
    }
    // A subject is its writer's.
    if (type === "email" || type === "email_send")
      return written(title ?? "") || word("email.noSubject");
    if (event === "offer") return `${word("inbox.row.seat_offer")}: ${title}`;
    return title || (source ? word(`inbox.row.${source}`) : "");
  };

  // The rows as last read, for what a screen's row does not carry, and
  // the organizations' names.
  const read = new Map<string, inbox.Row>();
  const names = new Map<string, string>();

  const model = (row: inbox.Row): InboxRow => {
    read.set(row.id, row);
    const source = row.of.source;
    return {
      id: row.id,
      // A row of no organization is the reader's own space, which is
      // named where one of their bots sent it.
      space: row.org
        ? { id: row.org, name: row.orgName || row.org }
        : row.from?.bot
          ? { id: "", name: word("inbox.row.own_bots"), own: true }
          : undefined,
      at: row.at,
      kind: row.kind as InboxRow["kind"],
      link: row.link,
      what: whatOf(row),
      from: !row.from
        ? undefined
        : row.of.type === "email"
          ? writer(row.from)
          : named(row.from),
      title: titleOf(row),
      line: row.line || undefined,
      turn: row.turn === "yours",
      ask: row.ask
        ? {
            buttons: (row.ask.buttons ?? []).map((button) => ({
              label: button.label,
              kind: button.kind as "primary" | "default" | "danger",
            })),
          }
        : undefined,
      outcome: row.outcome
        ? {
            by: row.outcome.by ? named(row.outcome.by) : undefined,
            at: row.outcome.at,
            takenBack: row.outcome.takenBack,
            label:
              row.outcome.label ||
              (source && !row.outcome.words
                ? word("inbox.row.handled")
                : undefined),
            words: row.outcome.words || undefined,
          }
        : undefined,
      finishable:
        row.turn === "yours" && !!row.of.move && MOVES.includes(row.of.move),
      reply: row.reply as InboxRow["reply"],
      closed:
        row.reply === "none" && conversationOf(row.link)
          ? row.from?.bot
            ? "bot"
            : "person"
          : undefined,
      preview: row.preview as InboxRow["preview"],
      // A card is answered here, and said in its bot's chat.
      opens: source
        ? /card$/.test(source) && row.from
          ? "chat"
          : undefined
        : opensOf(row),
      held: source ? { source, id: row.of.id } : undefined,
      read: row.read,
      done: row.done,
      later: row.later || undefined,
    };
  };

  // An application carries no time: it is as old as it was first read.
  const seen = new Map<string, string>();
  const applied = ({ org, seat }: Application): InboxRow => {
    const id = `${APPLICATION}${org}/${seat.id}`;
    const at = seen.get(id) ?? new Date().toISOString();
    seen.set(id, at);
    return {
      id,
      space: { id: org, name: org },
      at,
      kind: "request",
      link: id,
      what: "seat",
      title: seat.name,
      turn: true,
      reply: "none",
      preview: "read",
      held: { source: "application", id: `${org}/${seat.id}` },
      read: true,
      done: false,
    };
  };

  const raw = (row: InboxRow) => {
    const found = read.get(row.id);
    if (!found) throw new Error("a row that was not read");
    return found;
  };
  // The task a row is of, and the space it is in.
  const taskOf = (row: InboxRow) => {
    const id = TASK.exec(row.link)?.[1];
    if (!id) throw new Error("a row of no task");
    return [row.space?.id ?? "", id] as const;
  };

  return {
    read: async ({ org, done }) => {
      const [list, tasks, applications] = await Promise.all([
        call(calls.list(done)),
        // The reader's own tasks are a part of the open list alone, and
        // where they cannot be read no row is hidden.
        done ? undefined : call(calls.tasks.list(false)).catch(() => undefined),
        done ? undefined : calls.applications?.(),
      ]);
      const orgs = list.orgs ?? [];
      for (const one of orgs) names.set(one.org, one.name);
      const asked = (applications?.list ?? []).map((one) => {
        const row = applied(one);
        const name = orgs.find((of) => of.org === one.org)?.name;
        return name ? { ...row, space: { id: one.org, name } } : row;
      });
      const all = [...asked, ...(list.rows ?? []).map(model)];
      const unread: InboxRead["unread"][number][] = orgs
        .filter((one) => one.state !== "read")
        .map((one) => ({
          id: one.org,
          name: one.name,
          why: one.state === "moving" ? "moving" : "failed",
          retryAfter: one.retryAfter,
        }));
      if (list.orgsUnread)
        unread.push({
          id: "orgs",
          name: word("inbox.row.orgs"),
          why: "failed",
        });
      if (applications?.failure)
        unread.push({
          id: "applications",
          name: word("inbox.row.applications"),
          why: "failed",
        });
      if (list.pcUnread || list.locked || list.unopened)
        unread.push({
          id: "here",
          name: word("inbox.row.here"),
          why: "failed",
        });
      // One another reviews is their turn and not the reader's.
      const mine: OwnTask[] = (tasks?.tasks ?? [])
        .filter(
          (task) =>
            task.mine &&
            task.stage !== "done" &&
            (task.status !== "review" || task.stage === "yours"),
        )
        .map((task) => ({
          link: task.org
            ? `grn:${task.org}/iam/task/${task.id}`
            : `task:${task.id}`,
          space: task.org
            ? { id: task.org, name: task.orgName || task.org }
            : undefined,
          at: task.last.at,
          from: sender(task.requestedBy as inbox.Sender),
          title: task.title,
          begun:
            task.status === "doing" || task.status === "waiting"
              ? task.status
              : undefined,
        }));
      const open = all.filter((row) => !row.done);
      const of = (id: string) => ({
        rows: open.filter((row) => row.space?.id === id),
        mine: mine.filter((task) => task.space?.id === id),
      });
      const rows = org ? all.filter((row) => row.space?.id === org) : all;
      return {
        rows,
        mine: org ? of(org).mine : mine,
        orgs: orgs.map((one) => ({
          id: one.org,
          name: one.name,
          yours: sectionsOf(of(one.org)).yours.length,
        })),
        yours: done
          ? 0
          : yoursCount(list.yours, { rows: open, mine }, onlyHere),
        unread,
      };
    },
    documents: async (row) => {
      if (!TASK.test(row.link)) return [];
      const detail = await call(calls.tasks.task(...taskOf(row)));
      return (detail.previews ?? []).map((one: worktask.LinkPreview) => ({
        link: one.link,
        state: one.state as "read" | "hidden" | "off" | "unavailable",
        title: one.title || undefined,
      }));
    },
    answer: async (row, { button, words }) => {
      const question = raw(row).ask?.question;
      if (!question) throw new Error("a row with no question");
      await call(
        calls.tasks.answer(...taskOf(row), question, { button, words }),
      );
    },
    reply: async (row, line, requestId) => {
      if (row.reply === "comment") {
        await call(
          calls.tasks.comment(
            ...taskOf(row),
            requestId ?? crypto.randomUUID(),
            line,
          ),
        );
        return;
      }
      const conversation = conversationOf(row.link);
      if (conversation) {
        await messaging.reply(conversation, line, requestId);
      } else if (row.reply === "mail") {
        await call(calls.sendMail(row.from!.id, line, raw(row).of.id));
      } else {
        const at = COMMENT.exec(row.link);
        if (!at) throw new Error("a row of no comment");
        await call(calls.replyPage(row.space?.id ?? "", at[1]!, at[2]!, line));
      }
      // The line went out; a row left behind can be put away by hand.
      await calls.mark({ ids: [row.id], done: true }).catch(() => {});
    },
    finish: async (row) => {
      const [space, id] = taskOf(row);
      const { task } = await call(calls.tasks.task(space, id));
      await call(
        calls.tasks.move(space, id, { move: "finish", over: task.last.id }),
      );
    },
    thread: async (row) => {
      const of = raw(row);
      if (row.what === "announcement")
        return [
          {
            id: of.id,
            from: row.from!,
            at: row.at,
            text: of.body ?? "",
          },
        ];
      const conversation = conversationOf(row.link);
      if (conversation) return messaging.thread(conversation, row.from);
      const other = row.from!;
      const mails = await call(calls.exchanged(OWNER));
      return mails
        .filter((one) => one.sender === other.id || one.recipient === other.id)
        .map((one) => {
          const mine = one.sender === OWNER;
          const mark = mine ? undefined : STANDINGS[one.standing ?? ""];
          return {
            id: one.id,
            from: mine
              ? { id: OWNER, name: word("arrivals.ownSpace"), bot: false }
              : other,
            at: one.sentAt,
            text: one.body,
            mark: mark && word(mark),
            folded: !!mark,
          };
        });
    },
    earlier: {
      has: (row) => {
        const conversation = conversationOf(row.link);
        return !!conversation && messaging.earlier.has(conversation);
      },
      read: async (row) => {
        const conversation = conversationOf(row.link);
        if (conversation) await messaging.earlier.read(conversation);
      },
    },
    spam:
      calls.spam &&
      (async () => {
        const links = [...read.values()].map((row) => row.link);
        const lines = await call(calls.spam!(links));
        return lines.map(({ org, bot, thread }): InboxRow => {
          const from = thread.with[0];
          const address = from?.address ?? "";
          return {
            id: `${SPAM}${org}/${bot}/${thread.id}`,
            space: { id: org, name: names.get(org) ?? org },
            at: thread.lastAt,
            kind: "mail",
            link: `grn:${org}/iam/bot/${bot}/email-thread/${thread.id}`,
            what: "email",
            from: {
              id: address,
              name: written(from?.name || address),
              bot: false,
              outside: true,
            },
            title: written(thread.subject) || word("email.noSubject"),
            turn: false,
            reply: "none",
            preview: "read",
            read: true,
            done: false,
          };
        });
      }),
    compose: messaging.compose,
    mark: async (ids, marks) => {
      const kept = ids.filter((id) => !id.startsWith(APPLICATION));
      if (kept.length) await call(calls.mark({ ids: kept, ...marks }));
    },
    subscribe: (changed) => {
      const every = setInterval(changed, EVERY);
      return () => clearInterval(every);
    },
  };
}

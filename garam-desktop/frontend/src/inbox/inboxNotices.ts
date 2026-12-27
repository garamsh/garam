import type { ReactNode } from "react";
import type { OrgMail } from "../core/orgMail";
import type {
  Conversation,
  GrantRequest,
  Mail,
  OwnerAsk as Ask,
  Sent,
  SiteAddress,
} from "../core/hub";
import type { AppCard } from "../chat/cardsPort";
import type { Word } from "../messages.en";
import type { SeatView } from "../core/registeredBots";
import type { Application } from "./applications";
import { seatKey } from "./InboxSeat";
import type {
  HeldComment,
  HeldTask,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";

// The messages exchanged with one counterpart, oldest first.
export type Thread = { with: string; mails: Mail[]; unread: number };

// A notification: a choice a bot asks, a request for a grant, a message
// and a task no rule allows, which need the owner, a bot's answer in
// Chat, which points there, what a change to a page tells them, or the
// mail an organization's administrator sent to every member, which only
// informs.
export type Notice =
  | { ask: Ask }
  | { card: AppCard }
  | { grant: GrantRequest }
  | { held: Sent }
  | { heldTask: HeldTask }
  | { heldComment: HeldComment }
  | { address: SiteAddress }
  | { answer: Conversation }
  | { cowork: document.TaskNotice }
  | { orgMail: OrgMail }
  | { seat: SeatView }
  // The organization's skills that wait for the owner of a seat's bot.
  | { skills: SeatView }
  | { application: Application };

export const noticeKey = (notice: Notice) =>
  "ask" in notice
    ? `ask:${notice.ask.id}`
    : "card" in notice
      ? `card:${notice.card.id}`
      : "grant" in notice
        ? `grant:${notice.grant.id}`
        : "held" in notice
          ? `held:${notice.held.id}`
          : "heldTask" in notice
            ? `heldTask:${notice.heldTask.id}`
            : "heldComment" in notice
              ? `heldComment:${notice.heldComment.id}`
              : "address" in notice
                ? `address:${notice.address.host}`
                : "orgMail" in notice
                  ? `orgMail:${notice.orgMail.id}`
                  : "seat" in notice
                    ? `seat:${seatKey(notice.seat)}`
                    : "skills" in notice
                      ? `skills:${seatKey(notice.skills)}`
                      : "application" in notice
                        ? `application:${notice.application.org}/${notice.application.seat.id}`
                        : "cowork" in notice
                          ? `cowork:${notice.cowork.org ?? ""}/${notice.cowork.id}`
                          : `answer:${notice.answer.with}`;

export const needsYou = (notice: Notice) =>
  !("answer" in notice) && !("orgMail" in notice) && !("cowork" in notice);

// Why a notification came, from what it is.
type Reason =
  "ask" | "grant" | "held" | "answer" | "orgMail" | "cowork" | "seat";

// Why a page's notice came, from the kind the Cowork names.
const COWORK_REASONS: Record<string, Word> = {
  mentioned: "inbox.reasonMentioned",
  replied: "inbox.reasonReplied",
  assigned: "inbox.reasonAssigned",
  review: "inbox.reasonReview",
  done: "inbox.reasonDone",
};

const REASONS: Record<Reason, Word> = {
  ask: "inbox.reasonAsk",
  grant: "inbox.reasonGrant",
  held: "inbox.reasonHeld",
  answer: "inbox.reasonAnswer",
  orgMail: "inbox.orgMail",
  cowork: "inbox.reasonCowork",
  seat: "inbox.reasonSeat",
};

const reasonOf = (notice: Notice): Reason =>
  "ask" in notice || "card" in notice
    ? "ask"
    : "grant" in notice
      ? "grant"
      : "held" in notice ||
          "heldTask" in notice ||
          "heldComment" in notice ||
          "address" in notice
        ? "held"
        : "orgMail" in notice
          ? "orgMail"
          : "cowork" in notice
            ? "cowork"
            : "seat" in notice || "skills" in notice || "application" in notice
              ? "seat"
              : "answer";

export const reasonWord = (notice: Notice): Word =>
  ("cowork" in notice && COWORK_REASONS[notice.cowork.kind]) ||
  REASONS[reasonOf(notice)];

// The threads of an Inbox, one for each counterpart, the latest first.
// The core answers the mail in order, so a later mail ends a later
// thread.
export function threadsOf(mails: readonly Mail[], reader: string): Thread[] {
  const byWith = new Map<string, Thread>();
  for (const mail of mails) {
    const other = mail.sender === reader ? mail.recipient : mail.sender;
    const thread = byWith.get(other) ?? { with: other, mails: [], unread: 0 };
    thread.mails.push(mail);
    if (mail.sender !== reader && !mail.read) thread.unread++;
    // Moved to the end: the Map keeps the order threads were last set.
    byWith.delete(other);
    byWith.set(other, thread);
  }
  return [...byWith.values()].reverse();
}

// How the sender of a notification is shown.
export type NoticeFrom = {
  sender?: string;
  organization?: string;
  note?: string;
  avatar: ReactNode;
};

// Who or what a notification is from, by its ID.
export const noticeSender = (one: Notice) =>
  "ask" in one
    ? one.ask.bot
    : "card" in one
      ? one.card.bot
      : "grant" in one
        ? one.grant.principal
        : "held" in one
          ? one.held.sender
          : "heldTask" in one
            ? one.heldTask.bot
            : "heldComment" in one
              ? one.heldComment.bot
              : "address" in one
                ? one.address.host
                : "orgMail" in one
                  ? one.orgMail.organization
                  : "seat" in one
                    ? one.seat.organization
                    : "skills" in one
                      ? one.skills.organization
                      : "application" in one
                        ? one.application.org
                        : "cowork" in one
                          ? one.cowork.by.id
                          : one.answer.with;

// The first line of a text that says something, which titles what has
// no title of its own.
export const firstLine = (text: string) =>
  text.split("\n").find((line) => line.trim() !== "") ?? "";

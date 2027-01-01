// Messages to one person or bot of an organization (ADR-0498), and the
// bots of this PC offered beside them.
import type { Sender } from "@garam/design/arrivals/model";
import type {
  Composing,
  Message,
  Reached,
  Recipient,
} from "@garam/design/arrivals/port";

import type * as directmessage from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/directmessage";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import type { HubCore } from "../core/hub";
import { OWNER } from "../core/hub";
import { type Registration, RegistrationState } from "../core/registeredBots";
import { call } from "../cowork/coworkRefusal";

export interface DirectCalls {
  recipients: (query: string) => Promise<directmessage.Recipients>;
  conversation: (
    org: string,
    withAddress: string,
    older: string,
  ) => Promise<directmessage.Conversation>;
  send: (draft: directmessage.Draft) => Promise<void>;
}

export interface MessagingCalls {
  direct: DirectCalls;
  sendMail: (to: string, body: string, repliedTo: string) => Promise<void>;
  participants: HubCore["participants"];
  exchanged: HubCore["exchanged"];
  // This PC's bots of organizations, which are offered as their
  // organization's and not as the person's own.
  registrations?: () => Promise<Registration[]>;
  // What the person is called.
  ownName?: () => Promise<string>;
}

// A conversation by a row's link, with or without its message's place.
const CONVERSATION =
  /^grn:([^/]+)\/iam\/direct-message\/(user|bot|seat)\/([^/#]+)/;

export interface With {
  key: string;
  org: string;
  address: string;
}

export function conversationOf(link: string): With | undefined {
  const at = CONVERSATION.exec(link);
  if (!at) return undefined;
  const [key, org, kind, id] = at as unknown as [
    string,
    string,
    string,
    string,
  ];
  // A person's address is in no organization.
  const address =
    kind === "user" ? `grn:root/iam/user/${id}` : `grn:${org}/iam/${kind}/${id}`;
  return { key, org, address };
}

// The most a message holds, in bytes of UTF-8.
const LONGEST = 32 * 1024;

// The most pages of one conversation read at once.
const PAGES = 10;

// The IDs of replies that were sent and not known to have arrived, by
// conversation and words, so that one sent again arrives once. Kept
// beyond the screen, as the words written are.
const unanswered = new Map<string, string>();

export function directMessages(
  calls: MessagingCalls,
  word: (key: string) => string,
  botsHere: boolean,
) {
  const send = async (draft: directmessage.Draft) => {
    if (new TextEncoder().encode(draft.body).length > LONGEST)
      throw new Error(word("inbox.message.tooLong"));
    await call(calls.direct.send(draft));
  };

  // The bots of this PC whose name holds query.
  const ownBots = async (
    query: string,
  ): Promise<(Recipient & { lastAt?: string })[]> => {
    if (!botsHere) return [];
    const [participants, registered, mails] = await Promise.all([
      call(calls.participants()),
      calls.registrations?.().catch(() => []) ?? [],
      // Only their order rests on the mail.
      calls.exchanged(OWNER).catch(() => []),
    ]);
    const theirs = new Set(
      registered
        .filter((one) => one.state === RegistrationState.StateActive)
        .map((one) => one.bot),
    );
    const last = new Map<string, string>();
    for (const mail of mails) {
      const other = mail.sender === OWNER ? mail.recipient : mail.sender;
      last.set(other, mail.sentAt);
    }
    const held = query.toLocaleLowerCase();
    return participants
      .filter(
        (one) =>
          one.kind === Kind.KindBot &&
          !theirs.has(one.id) &&
          one.name.toLocaleLowerCase().includes(held),
      )
      .map((one) => ({
        id: one.id,
        name: one.name,
        bot: true,
        space: { id: "", name: word("inbox.row.own_bots"), own: true },
        lastAt: last.get(one.id),
      }));
  };

  // Whom the person wrote to or heard from comes first, the latest
  // first, and the rest by name.
  const order = (
    a: { name: string; lastAt?: string | null },
    b: { name: string; lastAt?: string | null },
  ) =>
    (Date.parse(b.lastAt ?? "") || 0) - (Date.parse(a.lastAt ?? "") || 0) ||
    a.name.localeCompare(b.name);

  const compose: Composing = {
    recipients: async (query): Promise<Reached> => {
      let failed: unknown;
      const [own, there] = await Promise.all([
        ownBots(query),
        call(calls.direct.recipients(query)).catch((error: unknown) => {
          failed = error;
          return undefined;
        }),
      ]);
      const others = (there?.recipients ?? []).map((one) => ({
        id: one.id,
        name: one.name || word("inbox.unknownSender"),
        bot: one.bot,
        look: one.look,
        team: one.team,
        org: one.org,
        space: { id: one.org, name: one.orgName || one.org },
        lastAt: one.lastAt,
      }));
      const unread = (there?.orgs ?? [])
        .filter((one) => one.state !== "read")
        .map((one) => one.name);
      return {
        list: [...own, ...others].sort(order),
        unread,
        failed,
        partial: !!failed || !!there?.truncated || unread.length > 0,
      };
    },
    send: async (to, body, requestId) => {
      if (to.org) await send({ org: to.org, to: to.id, requestId, body });
      else await call(calls.sendMail(to.id, body, ""));
    },
  };

  const reply = async ({ key, org, address }: With, body: string) => {
    const said = `${key}\n${body}`;
    const requestId = unanswered.get(said) ?? crypto.randomUUID();
    unanswered.set(said, requestId);
    await send({ org, to: address, requestId, body });
    unanswered.delete(said);
  };

  // What was read of each conversation, so that reading it again asks
  // only for what came since.
  const read = new Map<string, Map<string, directmessage.Message>>();

  const thread = async (
    { key, org, address }: With,
    from: Sender | undefined,
  ): Promise<Message[]> => {
    const known = read.get(key);
    const messages = new Map(known);
    let older = "";
    let talk: directmessage.Conversation | undefined;
    for (let page = 0; page < PAGES; page++) {
      const next = await call(calls.direct.conversation(org, address, older));
      talk ??= next;
      const found = next.messages ?? [];
      for (const one of found) messages.set(one.id, one);
      older = next.older ?? "";
      if (!older || found.some((one) => known?.has(one.id))) break;
    }
    read.set(key, messages);
    const name =
      (await calls.ownName?.().catch(() => "")) || word("arrivals.ownSpace");
    const other: Sender = {
      id: address,
      name: talk!.deleted
        ? word("inbox.row.left")
        : talk!.name || from?.name || word("inbox.unknownSender"),
      bot: talk!.bot,
      look: talk!.look,
    };
    return [...messages.values()]
      .sort((a, b) => Date.parse(a.at) - Date.parse(b.at))
      .map((one) => ({
        id: one.id,
        from: one.mine ? { id: OWNER, name, bot: false } : other,
        at: one.at,
        text: one.body,
        // A person writes plain text, and a bot Markdown.
        plain: one.mine || !talk!.bot,
      }));
  };

  return { compose, reply, thread };
}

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
  // organization's where the server lists them.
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
  const [key, org = "", kind = "", id = ""] = at;
  // A person's address is in no organization.
  const address =
    kind === "user"
      ? `grn:root/iam/user/${id}`
      : `grn:${org}/iam/${kind}/${id}`;
  return { key, org, address };
}

// The most a message holds, in bytes of UTF-8.
const LONGEST = 32 * 1024;

// The most pages of one conversation read at once.
const PAGES = 10;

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

  // The bots of this PC whose name holds query, and the addresses each
  // is written to at as an organization's.
  const ownBots = async (query: string) => {
    if (!botsHere) return [];
    const [participants, registered, mails] = await Promise.all([
      call(calls.participants()),
      calls.registrations?.().catch(() => []) ?? [],
      // Only their order rests on the mail.
      calls.exchanged(OWNER).catch(() => []),
    ]);
    const seats = new Map<string, string[]>();
    for (const one of registered) {
      if (one.state !== RegistrationState.StateActive || !one.seat) continue;
      const address = `grn:${one.organization}/iam/seat/${one.seat}`;
      seats.set(one.bot, [...(seats.get(one.bot) ?? []), address]);
    }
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
          one.name.toLocaleLowerCase().includes(held),
      )
      .map((one) => ({
        id: one.id,
        name: one.name,
        seats: seats.get(one.id),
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

  // This PC's bots as recipients, said to be the person's own where
  // `space` is given.
  const mineOf = (
    own: Awaited<ReturnType<typeof ownBots>>,
    space?: Recipient["space"],
  ): (Recipient & { lastAt?: string })[] =>
    own.map(({ id, name, lastAt }) => ({
      id,
      name,
      bot: true,
      space,
      lastAt,
    }));

  const compose: Composing = {
    recipients: async (query, early): Promise<Reached> => {
      let failed: unknown;
      let answered = false;
      const bots = ownBots(query);
      const server = call(calls.direct.recipients(query))
        .catch((error: unknown) => {
          failed = error;
          return undefined;
        })
        .finally(() => {
          answered = true;
        });
      // This PC's bots wait for no server to be written to.
      void bots.then(
        (own) => {
          if (!answered && own.length)
            early?.({ list: mineOf(own).sort(order), partial: true });
        },
        () => {},
      );
      const [own, there] = await Promise.all([bots, server]);
      // Against a server with no messages this PC's bots are all
      // written to as they always were, with no organization said.
      const offered = there?.offered ?? false;
      const space = offered
        ? { id: "", name: word("inbox.row.own_bots"), own: true }
        : undefined;
      // One the server lists as an organization's is offered once, as
      // that.
      const listed = new Set((there?.recipients ?? []).map((one) => one.id));
      const mine = mineOf(
        own.filter((one) => !one.seats?.some((seat) => listed.has(seat))),
        space,
      );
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
        list: [...mine, ...others].sort(order),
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

  const reply = (
    { org, address }: With,
    body: string,
    requestId: string = crypto.randomUUID(),
  ) => send({ org, to: address, requestId, body });

  // What was read of each conversation, so that reading it again asks
  // only for what came since.
  const read = new Map<string, Map<string, directmessage.Message>>();
  // Where the part of a conversation older than what was read begins.
  const older = new Map<string, string>();

  const keep = (key: string, found: readonly directmessage.Message[]) => {
    const messages = read.get(key) ?? new Map();
    for (const one of found) messages.set(one.id, one);
    read.set(key, messages);
    return messages;
  };

  const thread = async (
    { key, org, address }: With,
    from: Sender | undefined,
  ): Promise<Message[]> => {
    const known = read.get(key);
    const fresh: directmessage.Message[] = [];
    let next = await call(calls.direct.conversation(org, address, ""));
    const talk = next;
    let met = false;
    for (let page = 1; ; page++) {
      const found = next.messages ?? [];
      fresh.push(...found);
      met = found.some((one) => known?.has(one.id));
      if (met || !next.older || page >= PAGES) break;
      next = await call(
        calls.direct.conversation(org, address, next.older ?? ""),
      );
    }
    // Where what came since does not reach what was read, what was read
    // is let go and reading older starts from here.
    if (!met) {
      read.delete(key);
      older.set(key, next.older ?? "");
    }
    const messages = keep(key, fresh);
    const name =
      (await calls.ownName?.().catch(() => "")) || word("arrivals.ownSpace");
    const other: Sender = {
      id: address,
      name: talk.deleted
        ? word("inbox.row.left")
        : talk.name || from?.name || word("inbox.unknownSender"),
      bot: talk.bot,
      look: talk.look,
    };
    return [...messages.values()]
      .sort((a, b) => Date.parse(a.at) - Date.parse(b.at))
      .map((one) => ({
        id: one.id,
        from: one.mine ? { id: OWNER, name, bot: false } : other,
        mine: one.mine,
        at: one.at,
        text: one.body,
        // A person writes plain text, and a bot Markdown.
        plain: one.mine || !talk.bot,
        mark:
          !one.mine && one.outside ? word("inbox.message.outside") : undefined,
      }));
  };

  const earlier = {
    has: ({ key }: With) => !!older.get(key),
    read: async ({ key, org, address }: With) => {
      const from = older.get(key);
      if (!from) return;
      const page = await call(calls.direct.conversation(org, address, from));
      keep(key, page.messages ?? []);
      older.set(key, page.older ?? "");
    },
  };

  return { compose, reply, thread, earlier };
}

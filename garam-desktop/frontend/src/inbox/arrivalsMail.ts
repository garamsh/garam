import type {
  Composing,
  InboxPort,
  Message,
  Recipient,
} from "@garam/design/arrivals/port";

import type { Mail } from "../core/hub";

// What the shared Inbox's messages are told from: this PC's mail, and
// how the app says who somebody is and what a message is marked with.
export interface ArrivalsMail {
  // The mail the reader exchanged, oldest first.
  exchanged: () => Promise<readonly Mail[]>;
  markRead: (mail: string) => Promise<void>;
  send: (to: string, body: string, repliedTo: string) => Promise<void>;
  // The reader, as the mail names them.
  me: string;
  // Those a new message reaches.
  reached: () => Promise<readonly Recipient[]>;
  who: (id: string) => Recipient;
  standing: (mail: Mail) => Pick<Message, "mark" | "folded">;
  organizations: (mail: string) => readonly string[];
}

export function mailPort(
  mail: ArrivalsMail,
): Pick<InboxPort, "thread"> & { compose: Composing } {
  return {
    thread: async (row) => {
      const other = row.from!.id;
      const mails = (await mail.exchanged()).filter(
        (one) =>
          (one.sender === mail.me ? one.recipient : one.sender) === other,
      );
      // Opening an exchange reads what came in it; a mark that did not
      // take is taken the next time.
      await Promise.all(
        mails
          .filter((one) => one.sender === other && !one.read)
          .map((one) => mail.markRead(one.id).catch(() => {})),
      );
      return mails.map((one) => ({
        id: one.id,
        from: mail.who(one.sender),
        at: one.sentAt,
        text: one.body,
        organizations: mail.organizations(one.id),
        ...mail.standing(one),
      }));
    },
    compose: {
      recipients: mail.reached,
      send: (to, body) => mail.send(to, body, ""),
    },
  };
}

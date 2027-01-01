import type { BoxPort, BoxThread } from "@garam/design/arrivals/bot-box";

import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import { type HubCore, OWNER } from "../core/hub";
import { call } from "../cowork/coworkRefusal";

// How often the mail is read again.
const EVERY = 5_000;

// What one bot of this PC was written and wrote, one thread for each it
// exchanged with. `you` names the reader.
export function boxPort(
  core: Pick<HubCore, "participants" | "exchanged">,
  bot: string,
  you: string,
): BoxPort {
  return {
    read: async () => {
      const [all, mails] = await Promise.all([
        call(core.participants()),
        call(core.exchanged(bot)),
      ]);
      const sender = (id: string) => {
        if (id === OWNER) return { id, name: you, bot: false };
        const found = all.find((one) => one.id === id);
        return {
          id,
          name: found?.name ?? id,
          bot: found?.kind === Kind.KindBot,
        };
      };
      const threads = new Map<string, BoxThread>();
      for (const mail of mails) {
        const other = mail.sender === bot ? mail.recipient : mail.sender;
        const held = threads.get(other);
        const message = {
          id: mail.id,
          from: sender(mail.sender),
          at: mail.sentAt,
          text: mail.body,
        };
        threads.set(other, {
          id: other,
          with: sender(other),
          at: mail.sentAt,
          title: mail.body.split("\n", 1)[0]!,
          unread:
            (held?.unread ?? false) || (mail.recipient === bot && !mail.read),
          messages: [...(held?.messages ?? []), message],
        });
      }
      return [...threads.values()];
    },
    subscribe: (changed) => {
      const every = setInterval(changed, EVERY);
      return () => clearInterval(every);
    },
  };
}

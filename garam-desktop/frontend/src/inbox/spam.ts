import { RegistrationState } from "../core/registeredBots";
import type { Core } from "../core/place";
import type { SpamLine } from "./arrivalsPort";
import { threadOf } from "./EmailThread";

/**
 * Reads what is taken for spam in the email of the bots the person
 * registered, and of those the links are of. garam tells nothing of a bot
 * whose email is not theirs to read. What was read of a bot stays where
 * its folder, or the list of the registered ones, is not read.
 */
export function spamReader(core: Pick<Core, "registrations" | "emailSpam">) {
  let registered: readonly string[][] = [];
  let kept = new Map<string, readonly SpamLine[]>();
  return async (links: readonly string[]): Promise<SpamLine[]> => {
    try {
      registered = (await core.registrations())
        .filter((one) => one.state === RegistrationState.StateActive)
        .map((one) => [one.organization, one.slug]);
    } catch {
      // Those last read are asked about.
    }
    const bots = new Map<string, { org: string; bot: string }>();
    const add = (org: string, bot: string) =>
      bots.set(`${org}/${bot}`, { org, bot });
    for (const [org, bot] of registered) add(org!, bot!);
    for (const link of links) {
      const at = threadOf(link);
      if (at) add(at.org, at.bot);
    }
    const read = await Promise.all(
      [...bots].map(async ([key, { org, bot }]) => {
        const lines = await core.emailSpam(org, bot).then(
          (threads) => threads.map((thread) => ({ org, bot, thread })),
          () => kept.get(key) ?? [],
        );
        return [key, lines] as const;
      }),
    );
    kept = new Map(read);
    return read.flatMap(([, lines]) => lines);
  };
}

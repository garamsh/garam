import { RegistrationState } from "../core/registeredBots";
import type { Core } from "../core/place";
import type { SpamLine } from "./arrivalsPort";
import { threadOf } from "./EmailThread";

/**
 * What is taken for spam in the email of the bots the person registered,
 * and of those the links are of. garam tells nothing of a bot whose email
 * is not theirs to read, and a folder that is not read now is read the
 * next time.
 */
export async function readSpam(
  core: Pick<Core, "registrations" | "emailSpam">,
  links: readonly string[],
): Promise<SpamLine[]> {
  const registered = await core.registrations().catch(() => []);
  const bots = new Map<string, { org: string; bot: string }>();
  const add = (org: string, bot: string) =>
    bots.set(`${org}/${bot}`, { org, bot });
  for (const one of registered)
    if (one.state === RegistrationState.StateActive)
      add(one.organization, one.slug);
  for (const link of links) {
    const at = threadOf(link);
    if (at) add(at.org, at.bot);
  }
  const folders = await Promise.allSettled(
    [...bots.values()].map(async ({ org, bot }) =>
      (await core.emailSpam(org, bot)).map((thread) => ({ org, bot, thread })),
    ),
  );
  return folders.flatMap((one) =>
    one.status === "fulfilled" ? one.value : [],
  );
}

import type { HubCore, Secret } from "../core/hub";
import { keysOf } from "./botModels";

// opencode's model names its provider, so it holds a key of each.
const HOLDS_EACH_PROVIDER = "opencode";

// Has bot, on engine, run on key, or on this PC's account where there
// is none. The new key is given before the ones it replaces are taken
// back, so that the bot is at no moment left on the account.
export async function setBotKey(
  core: Pick<HubCore, "giveSecret" | "takeBackSecret">,
  bot: string,
  engine: string,
  secrets: Secret[],
  key: Secret | undefined,
) {
  const held = keysOf(engine, secrets, bot);
  if (key && !held.some((each) => each.id === key.id)) {
    await core.giveSecret(key.id, bot);
  }
  for (const each of held) {
    const kept =
      key &&
      (each.id === key.id ||
        (engine === HOLDS_EACH_PROVIDER && each.provider !== key.provider));
    if (!kept) await core.takeBackSecret(each.id, bot);
  }
}

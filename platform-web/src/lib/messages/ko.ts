import { botRequestsKo } from "./bot-requests.ko";
import { consoleKo } from "./console.ko";
import type { MessageKey } from "./en";
import { registeredBotsKo } from "./registered-bots.ko";
import { shellKo } from "./shell.ko";

/** Korean for every English word, so a word missing fails the type check. */
export const ko: Record<MessageKey, string> = {
  ...consoleKo,
  ...registeredBotsKo,
  ...botRequestsKo,
  ...shellKo,
};

import { botRequestsEn } from "./bot-requests.en";
import { consoleEn } from "./console.en";
import { registeredBotsEn } from "./registered-bots.en";
import { shellEn } from "./shell.en";

/** Every word of the console that is worded through the catalogue. */
export const en = {
  ...consoleEn,
  ...registeredBotsEn,
  ...botRequestsEn,
  ...shellEn,
} as const;

export type MessageKey = keyof typeof en;

import { BotBox } from "@garam/design/arrivals/bot-box";
import { ArrivalsProvider } from "@garam/design/arrivals/env";
import type { Word } from "@garam/design/arrivals/words";
import { useMemo } from "react";

import type { HubCore } from "../core/hub";
import { useFormat, useLanguage, useT } from "../i18n";
import { arrivalsWhen } from "../lib/arrivalsWhen";
import { message } from "../lib/message";
import { boxPort } from "./boxPort";

// The Inbox tab of a bot's page: read alone, for the bot is the one that
// answers.
export function BotInbox({
  core,
  bot,
  name,
}: {
  core: Pick<HubCore, "participants" | "exchanged">;
  bot: string;
  name: string;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const format = useFormat();
  const port = useMemo(
    () => boxPort(core, bot, t("arrivals.ownSpace")),
    [core, bot, t],
  );
  const env = useMemo(
    () => ({
      t: (word: Word, values?: Record<string, string>) => t(word, values),
      when: arrivalsWhen(format, spoken),
      why: (error: unknown) => message(error, t),
      open: () => {},
      openLink: () => {},
    }),
    [t, format, spoken],
  );
  return (
    <ArrivalsProvider env={env}>
      <BotBox port={port} bot={name} />
    </ArrivalsProvider>
  );
}

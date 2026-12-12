import { Button } from "@garam/design/ui/button";
import { ArrowLeftIcon, ChevronRightIcon } from "lucide-react";
import { useCallback, useState } from "react";

import type { HubCore, Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import type { Names } from "./names";
import { Transcript } from "./Transcript";
import { useT } from "./i18n";
import { usePolled } from "./usePolled";

// A bot's chats with other bots, latest first, and the one opened. The
// owner reads them and writes nothing in them.
export function BotConversations({
  core,
  bot,
  bots,
  names,
  back,
}: {
  core: HubCore;
  bot: Participant;
  // The identifiers of every bot.
  bots: Set<string>;
  names: Names;
  back: () => void;
}) {
  const t = useT();
  const read = useCallback(() => core.conversations(bot.id), [core, bot.id]);
  const { data, failure } = usePolled(read);
  const [open, setOpen] = useState<string>();
  if (open) {
    return (
      <BotConversation
        core={core}
        bot={bot}
        other={open}
        names={names}
        back={() => setOpen(undefined)}
      />
    );
  }

  const withBots = data?.filter((one) => bots.has(one.with));
  return (
    <div className="flex flex-col gap-4">
      <Heading id={bot.id} back={back}>
        {t("botConversations.title", { name: bot.name })}
      </Heading>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("botConversations.readFailed", { reason: failure })}
        </p>
      )}
      {withBots?.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {t("botConversations.none", { name: bot.name })}
        </p>
      )}
      {withBots && withBots.length > 0 && (
        <ul
          aria-label={t("botConversations.list")}
          className="divide-y rounded-xl border bg-card"
        >
          {withBots.map((one) => (
            <li key={one.with}>
              <button
                type="button"
                onClick={() => setOpen(one.with)}
                className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-muted/50"
              >
                <HubAvatar id={one.with} size={36} />
                <span className="block min-w-0 flex-1">
                  <span className="block truncate text-sm font-semibold">
                    {names(one.with)}
                  </span>
                  <span className="block truncate text-xs text-muted-foreground">
                    {names(one.last.sender)}: {one.last.body}
                  </span>
                </span>
                <ChevronRightIcon
                  aria-hidden
                  className="size-4 shrink-0 text-muted-foreground"
                />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function BotConversation({
  core,
  bot,
  other,
  names,
  back,
}: {
  core: HubCore;
  bot: Participant;
  other: string;
  names: Names;
  back: () => void;
}) {
  const t = useT();
  const read = useCallback(
    () => core.conversationBetween(bot.id, other),
    [core, bot.id, other],
  );
  const { data: entries, failure } = usePolled(read);
  return (
    <div className="flex flex-col gap-4">
      <Heading id={bot.id} back={back}>
        {t("botConversations.between", { name: bot.name, other: names(other) })}
      </Heading>
      <p className="text-xs text-muted-foreground">
        {t("botConversations.only", { name: bot.name, other: names(other) })}
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("botConversations.readOneFailed", { reason: failure })}
        </p>
      )}
      {entries && <Transcript entries={entries} left={other} names={names} />}
    </div>
  );
}

function Heading({
  id,
  back,
  children,
}: {
  // The bot whose conversations these are.
  id: string;
  back: () => void;
  children: React.ReactNode;
}) {
  const t = useT();
  return (
    <div className="flex items-center gap-2">
      <Button
        variant="ghost"
        size="icon"
        aria-label={t("bot.back")}
        onClick={back}
      >
        <ArrowLeftIcon aria-hidden />
      </Button>
      <HubAvatar id={id} size={36} />
      <h1 className="min-w-0 truncate text-2xl font-bold tracking-tight">
        {children}
      </h1>
    </div>
  );
}

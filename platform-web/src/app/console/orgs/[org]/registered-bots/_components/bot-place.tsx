"use client";

import { formatTime } from "@/lib/format-time";
import type { Locale } from "@/lib/locale";
import type { Copy } from "@/app/console/orgs/[org]/registered-bots/_components/copy";
import type { RegisteredBot } from "@/features/orgs";

/** Where a bot runs, in words: never the server's own sentence. */
export function placeLabel(copy: Copy, bot: RegisteredBot): string {
  return copy[`runsOn.${bot.runsOn ?? "unset"}`];
}

/** How isolated a bot is, in words. */
export function isolationLabel(copy: Copy, bot: RegisteredBot): string {
  return copy[`isolation.${bot.isolation ?? "unset"}`];
}

/** A moment, in the reader's language and time zone. */
export function LocalTime({
  value,
  locale,
}: {
  value: string;
  locale: Locale;
}) {
  const time = formatTime(value, { locale });
  if (!time) return null;
  return (
    <time
      dateTime={time.iso}
      title={time.absolute}
      suppressHydrationWarning
      className="tabular-nums"
    >
      {time.absolute}
    </time>
  );
}

/**
 * What the organization is told up front about a registered bot: where
 * it runs and who can open it, how isolated it is, and, once it was
 * accepted, that its place has changed since. It states and never
 * refuses: no value of either blocks the bot.
 */
export function BotPlace({
  bot,
  copy,
  locale,
}: {
  bot: RegisteredBot;
  copy: Copy;
  locale: Locale;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1">
        <dt className="text-muted-foreground">{copy.colPlace}</dt>
        <dd>{placeLabel(copy, bot)}</dd>
        <dt className="text-muted-foreground">{copy.colIsolation}</dt>
        <dd>{isolationLabel(copy, bot)}</dd>
      </dl>
      {bot.runsOn !== undefined && (
        <p role="note">{copy[`notice.${bot.runsOn}`]}</p>
      )}
      {bot.placeChangedAt !== undefined && (
        <p role="note">
          {copy.placeChanged}{" "}
          <LocalTime value={bot.placeChangedAt} locale={locale} />.
        </p>
      )}
    </div>
  );
}

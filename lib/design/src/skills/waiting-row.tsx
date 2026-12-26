import { BookOpenIcon } from "lucide-react";

import { InboxListRow, type RowProps } from "../inbox/row";
import { useEnv } from "./env";

// The Inbox's row for a bot with skills to accept: the bot and how many,
// and no skill's name. None where nothing waits.
export function SkillsWaitingRow({
  bot,
  count,
  ...row
}: {
  bot: string;
  count: number;
} & Omit<RowProps, "avatar" | "title" | "sender">) {
  const { t } = useEnv();
  if (count < 1) return null;
  return (
    <InboxListRow
      {...row}
      avatar={
        <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-foreground/8 text-muted-foreground">
          <BookOpenIcon aria-hidden className="size-4" />
        </span>
      }
      title={t("skills.inbox", { count: String(count) })}
      sender={bot}
    />
  );
}

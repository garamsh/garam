import { Button } from "@garam/design/ui/button";
import { ArrowLeftIcon } from "lucide-react";
import { useCallback } from "react";

import type { HubCore, Participant } from "./hub";
import { MailForm } from "./MailForm";
import { MailList } from "./MailList";
import { HubAvatar } from "./HubAvatar";
import type { Names } from "./names";
import { usePolled } from "./usePolled";

// A bot's mail, and the owner's mail to it. Opening one marks nothing:
// whether it is read is the bot's.
export function BotInbox({
  core,
  bot,
  names,
  back,
}: {
  core: HubCore;
  bot: Participant;
  names: Names;
  back: () => void;
}) {
  const read = useCallback(() => core.inbox(bot.id), [core, bot.id]);
  const { data: mails, failure, refresh } = usePolled(read);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-2">
        <Button variant="ghost" size="icon" aria-label="Back" onClick={back}>
          <ArrowLeftIcon aria-hidden />
        </Button>
        <HubAvatar id={bot.id} size={36} />
        <h1 className="min-w-0 truncate text-2xl font-bold tracking-tight">
          {bot.name}’s inbox
        </h1>
      </div>
      <MailForm
        label={`Mail to ${bot.name}`}
        send={(body) => core.sendMail(bot.id, body, "").then(refresh)}
      />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the inbox: {failure}
        </p>
      )}
      {mails?.length === 0 && (
        <p className="text-sm text-muted-foreground">No mail yet.</p>
      )}
      {mails && mails.length > 0 && (
        <MailList label="Mail" mails={mails} names={names} />
      )}
    </div>
  );
}

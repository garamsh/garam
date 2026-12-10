import { useCallback, useState } from "react";

import { type HubCore, type Mail, OWNER } from "./hub";
import { MailForm } from "./MailForm";
import { MailList, Reply } from "./MailList";
import { message } from "./message";
import { nameOf } from "./names";
import { usePolled } from "./usePolled";
import { Waiting } from "./Waiting";

// The owner's inbox: what waits for an answer, and the mail.
export function Inbox({ core }: { core: HubCore }) {
  const names = nameOf(usePolled(core.participants).data);
  const read = useCallback(() => core.inbox(OWNER), [core]);
  const { data: mails, failure, refresh } = usePolled(read);
  const [markFailure, setMarkFailure] = useState<string>();

  const opened = (mail: Mail) => {
    if (mail.read) return;
    setMarkFailure(undefined);
    core
      .markRead(mail.id)
      .then(refresh, (error) =>
        setMarkFailure(`Couldn’t mark the mail read: ${message(error)}`),
      );
  };

  return (
    <div className="flex flex-col gap-4">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">Inbox</h1>
      <Waiting core={core} names={names} />
      <h2 className="text-sm font-semibold">Mail</h2>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the inbox: {failure}
        </p>
      )}
      {markFailure && (
        <p role="alert" className="text-xs text-danger">
          {markFailure}
        </p>
      )}
      {mails?.length === 0 && (
        <p className="text-sm text-muted-foreground">No mail yet.</p>
      )}
      {mails && mails.length > 0 && (
        <MailList
          label="Mail"
          mails={mails}
          names={names}
          opened={opened}
          actions={(mail) => (
            <Reply>
              <MailForm
                label={`Reply to ${names(mail.sender)}`}
                send={(body) => core.sendMail(mail.sender, body, mail.id)}
              />
            </Reply>
          )}
        />
      )}
    </div>
  );
}
